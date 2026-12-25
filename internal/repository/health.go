package repository

import (
	"bytes"
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
)

// HealthSession looks a repository over: what takes space, what is left behind
// and what exists only here. It only reads.
type HealthSession interface {
	// Health is quick, whatever the size of the repository.
	Health(context.Context) (RepositoryHealth, error)
	// LargeFiles lists the largest file versions in the history, the largest
	// first. In a big repository it takes a while.
	LargeFiles(context.Context) ([]LargeFile, error)
}

// StaleStashAge is how old a stash is when it was probably forgotten.
const StaleStashAge = 90 * 24 * time.Hour

const (
	// largeFileSize is the size from which a file version is worth showing.
	largeFileSize = 5_000_000
	// maxLargeFiles bounds how many are.
	maxLargeFiles = 20
	// manyLooseObjects and manyPacks are where Git's own automatic cleanup
	// steps in (gc.auto and gc.autoPackLimit).
	manyLooseObjects = 6700
	manyPacks        = 50
	// muchGarbage is the size of files left by interrupted commands that is
	// worth a line.
	muchGarbage = 1 << 20
)

// HealthCheck is one of the things Health looks at.
type HealthCheck int

const (
	HealthSpace HealthCheck = iota
	HealthUnpushed
	HealthWorktrees
	HealthGoneBranches
	HealthStashes
	HealthPerformance
	healthChecks
)

// RepositoryHealth is what a quick look found.
type RepositoryHealth struct {
	Space RepositorySpace
	// MissingWorktrees are the paths of worktrees whose folder is gone.
	MissingWorktrees []string
	// GoneBranches are local branches whose upstream was deleted.
	GoneBranches []string
	// UnpushedCommits counts the commits of local branches that no remote has,
	// and UnpushedBranches names the branches with them. Remotes says whether
	// there is a remote at all.
	UnpushedCommits  int
	UnpushedBranches []string
	Remotes          bool
	// OldStashes counts the stashes older than StaleStashAge, and OldestStash
	// is when the first of them was made.
	OldStashes  int
	OldestStash time.Time
	Performance RepositoryPerformance
	// Failed are the checks that gave no answer: what they look for is absent
	// above without being known to be.
	Failed []HealthCheck
}

// RepositorySpace is what the repository's objects take, in bytes.
type RepositorySpace struct {
	LooseObjects, PackedObjects, Packs int
	Loose, Packed, Garbage             int64
}

// Total is everything the objects take.
func (s RepositorySpace) Total() int64 { return s.Loose + s.Packed + s.Garbage }

// Untidy reports whether packing the objects again would help.
func (s RepositorySpace) Untidy() bool {
	return s.LooseObjects >= manyLooseObjects || s.Packs >= manyPacks || s.Garbage >= muchGarbage
}

// LargeFile is one version of a file.
type LargeFile struct {
	Hash string
	// Path is a name it has or had, empty when no branch or tag leads to it.
	Path string
	// Size is the size of the file, and Stored what it takes in the
	// repository.
	Size, Stored int64
	// Current says the checked-out commit has this version.
	Current bool
}

func (s *gitSession) Health(ctx context.Context) (RepositoryHealth, error) {
	var health RepositoryHealth
	var errs [healthChecks]error
	reads := s.newReadGroup(4)
	reads.Go(func() {
		output, err := s.quietGit(ctx, nil, "count-objects", "-v")
		health.Space, errs[HealthSpace] = parseCountObjects(output), err
	})
	reads.Go(func() {
		output, err := s.quietGit(ctx, nil, "worktree", "list", "--porcelain")
		health.MissingWorktrees, errs[HealthWorktrees] = parseMissingWorktrees(output), err
	})
	reads.Go(func() {
		output, err := s.quietGit(ctx, nil, "for-each-ref", "--format=%(refname:short) %(upstream:track)", "refs/heads")
		errs[HealthGoneBranches] = err
		for _, line := range nonemptyLines(output) {
			if name, gone := strings.CutSuffix(line, " [gone]"); gone {
				health.GoneBranches = append(health.GoneBranches, name)
			}
		}
	})
	reads.Go(func() { errs[HealthUnpushed] = s.readUnpushed(ctx, &health) })
	reads.Go(func() {
		output, err := s.quietGit(ctx, nil, "stash", "list", "--format=%ct")
		errs[HealthStashes] = err
		before := time.Now().Add(-StaleStashAge)
		for _, line := range nonemptyLines(output) {
			seconds, err := strconv.ParseInt(line, 10, 64)
			if at := time.Unix(seconds, 0); err == nil && at.Before(before) {
				if health.OldStashes++; health.OldStashes == 1 || at.Before(health.OldestStash) {
					health.OldestStash = at
				}
			}
		}
	})
	reads.Go(func() { health.Performance, errs[HealthPerformance] = s.Performance(ctx) })
	if err := reads.Wait(); err != nil {
		return RepositoryHealth{}, err
	}
	if err := ctx.Err(); err != nil {
		return RepositoryHealth{}, err
	}
	var first error
	for check, err := range errs {
		if err != nil {
			health.Failed = append(health.Failed, HealthCheck(check))
			first = cmp.Or(first, err)
		}
	}
	if len(health.Failed) == len(errs) {
		return RepositoryHealth{}, first
	}
	return health, nil
}

func (s *gitSession) readUnpushed(ctx context.Context, health *RepositoryHealth) error {
	remotes, err := s.quietGit(ctx, nil, "remote")
	if err != nil || remotes == "" {
		return err
	}
	health.Remotes = true
	count, err := s.quietGit(ctx, nil, "rev-list", "--count", "--branches", "--not", "--remotes")
	if err != nil {
		return err
	}
	if health.UnpushedCommits, err = strconv.Atoi(count); err != nil || health.UnpushedCommits == 0 {
		return err
	}
	// The branches whose own tip no remote has. Asking for the decorated
	// commits takes one command, however many branches there are.
	output, err := s.quietGit(ctx, nil, "log", "--branches", "--not", "--remotes", "--no-walk=unsorted", "--format=%H")
	if err != nil {
		return err
	}
	tips := map[string]bool{}
	for _, hash := range nonemptyLines(output) {
		tips[hash] = true
	}
	refs, err := s.quietGit(ctx, nil, "for-each-ref", "--format=%(objectname) %(refname:short)", "refs/heads")
	if err != nil {
		return err
	}
	for _, line := range nonemptyLines(refs) {
		if hash, name, ok := strings.Cut(line, " "); ok && tips[hash] {
			health.UnpushedBranches = append(health.UnpushedBranches, name)
		}
	}
	return nil
}

func parseCountObjects(output string) RepositorySpace {
	var space RepositorySpace
	for _, line := range nonemptyLines(output) {
		key, text, _ := strings.Cut(line, ": ")
		n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil {
			continue
		}
		switch key { // sizes are in KiB
		case "count":
			space.LooseObjects = int(n)
		case "size":
			space.Loose = n << 10
		case "in-pack":
			space.PackedObjects = int(n)
		case "packs":
			space.Packs = int(n)
		case "size-pack":
			space.Packed = n << 10
		case "size-garbage":
			space.Garbage = n << 10
		}
	}
	return space
}

func parseMissingWorktrees(output string) []string {
	var missing []string
	path := ""
	for _, line := range nonemptyLines(output) {
		if name, ok := strings.CutPrefix(line, "worktree "); ok {
			path = name
		} else if line == "prunable" || strings.HasPrefix(line, "prunable ") {
			missing = append(missing, path)
		}
	}
	return missing
}

// noLazyFetch keeps a partial clone from downloading what it left out.
var noLazyFetch = []string{"GIT_NO_LAZY_FETCH=1"}

func (s *gitSession) LargeFiles(ctx context.Context) ([]LargeFile, error) {
	// The sizes alone come from the pack indexes, without walking the history:
	// most repositories have no large file, and are done here.
	var files []LargeFile
	sizes := lineWriter{end: '\n', line: func(line string) {
		fields := strings.Fields(line)
		if len(fields) != 4 || fields[1] != "blob" {
			return
		}
		size, _ := strconv.ParseInt(fields[2], 10, 64)
		stored, _ := strconv.ParseInt(fields[3], 10, 64)
		if size >= largeFileSize {
			files = append(files, LargeFile{Hash: fields[0], Size: size, Stored: stored})
			if len(files) >= 4*maxLargeFiles {
				files = largestFiles(files)
			}
		}
	}}
	err := s.streamGitOutput(ctx, "read object sizes", noLazyFetch, "", &sizes, "cat-file", "--batch-all-objects", "--unordered",
		"--batch-check=%(objectname) %(objecttype) %(objectsize) %(objectsize:disk)")
	if err != nil {
		return nil, err
	}
	if files = largestFiles(files); len(files) == 0 {
		return nil, nil
	}
	at := make(map[string]int, len(files))
	for i, file := range files {
		at[file.Hash] = i
	}
	names := lineWriter{end: '\n', line: func(line string) {
		if hash, name, ok := strings.Cut(line, " "); ok {
			if i, found := at[hash]; found && files[i].Path == "" {
				files[i].Path = name
			}
		}
	}}
	reads := s.newReadGroup(2)
	var namesErr error
	reads.Go(func() {
		namesErr = s.streamGitOutput(ctx, "read object names", noLazyFetch, "", &names, "rev-list", "--objects", "--all", "--missing=allow-any")
	})
	current := map[string]string{}
	reads.Go(func() {
		// Without a commit yet there is nothing to list.
		tree := lineWriter{line: func(line string) {
			info, name, _ := strings.Cut(line, "\t")
			if fields := strings.Fields(info); len(fields) == 3 {
				if _, found := at[fields[2]]; found {
					current[fields[2]] = name
				}
			}
		}}
		_ = s.streamGitOutput(ctx, "read the current files", noLazyFetch, "", &tree, "ls-tree", "-r", "-z", "--full-tree", "HEAD")
	})
	if err := reads.Wait(); err != nil {
		return nil, err
	}
	if err := cmp.Or(ctx.Err(), namesErr); err != nil {
		return nil, err
	}
	for hash, name := range current {
		files[at[hash]].Path, files[at[hash]].Current = name, true
	}
	return files, nil
}

// largestFiles sorts files and keeps the first ones.
func largestFiles(files []LargeFile) []LargeFile {
	slices.SortFunc(files, func(a, b LargeFile) int {
		return cmp.Or(cmp.Compare(b.Size, a.Size), strings.Compare(a.Hash, b.Hash))
	})
	return files[:min(len(files), maxLargeFiles)]
}

// lineWriter calls line with each line written to it, without its end.
type lineWriter struct {
	line func(string)
	end  byte
	rest []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	for {
		i := bytes.IndexByte(p, w.end)
		if i < 0 {
			w.rest = append(w.rest, p...)
			return n, nil
		}
		if len(w.rest) > 0 {
			w.rest = append(w.rest, p[:i]...)
			w.line(string(w.rest))
			w.rest = w.rest[:0]
		} else {
			w.line(string(p[:i]))
		}
		p = p[i+1:]
	}
}

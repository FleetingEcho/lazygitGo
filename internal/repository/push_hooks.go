package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/models"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
)

// PushHookRequest says which facts the enabled hooks need beyond the commits.
type PushHookRequest struct {
	// Branch is the local branch to check, "" for the one checked out.
	Branch            string
	Force, FollowTags bool
	Behind, Diff      bool
	// Body asks for each commit's message after the subject; Paths for the
	// files the push changes.
	Body, Paths bool
	// Sizes asks for the size of each of those files.
	Sizes bool
	// Remote and Target, when both are set, are where the push goes, as Git
	// says in its own pre-push hook. Without them they come from the branch's
	// settings, which is where the app's own push sends it.
	Remote, Target string
	// Head is the commit being sent when it is not named by a local branch, as
	// in "git push origin HEAD". Branch is then only what the hooks are scoped
	// by, and Target says where it goes.
	Head string
}

// PushHookSession reads the facts a push is judged by, for the app's own
// pre-push hooks. It is lighter than PushReview: one log of the outgoing
// commits and nothing per file, and the rest only when a hook asks.
type PushHookSession interface {
	PushHookFacts(context.Context, PushHookRequest) (hooks.Facts, error)
}

var (
	// PushHookCommitLimit is the most outgoing commits a hook reads; the push's
	// whole count is still known.
	PushHookCommitLimit = 2000
	// PushHookDiffBytes is the most of the changes a secrets check reads. The
	// read stops there, so a huge push costs no more than a small one.
	PushHookDiffBytes = 4 << 20
)

const pushHookFormat = "--format=%x01%H%x00%P%x00%an%x00%ae%x00%cn%x00%ce%x00%s%x00" +
	"%(trailers:key=Co-authored-by,valueonly,unfold,separator=%x1f)%x00"

// pushHookBodyFormat adds the message body, which only some hooks read.
const pushHookBodyFormat = pushHookFormat + "%b%x00"

func (s *gitSession) PushHookFacts(ctx context.Context, req PushHookRequest) (hooks.Facts, error) {
	var f hooks.Facts
	if err := ctx.Err(); err != nil {
		return f, err
	}
	var branch *models.Branch
	var err error
	if req.Head != "" {
		branch = &models.Branch{Name: req.Branch}
	} else if branch, err = s.hookBranch(req.Branch); err != nil {
		return f, err
	}
	to := pushDestination{remote: req.Remote, target: req.Target}
	if req.Head == "" && (req.Remote == "" || req.Target == "") {
		if to, err = s.pushDestinationOf(branch.Name, branch.PushRemote, branch.PushBranch, branch.UpstreamRemote); err != nil {
			return f, err
		}
	}
	f.Branch, f.Remote, f.Target = branch.Name, to.remote, to.target
	f.Force, f.FollowTags = req.Force, req.FollowTags
	tip := "refs/heads/" + branch.Name
	if req.Head != "" {
		tip = req.Head
	}
	if f.Head, err = s.gitText("rev-parse", "--verify", tip); err != nil {
		return f, errors.New("the branch has no commits yet")
	}
	f.RemoteHead, _ = s.gitText("rev-parse", "--verify", "--quiet", "refs/remotes/"+f.Remote+"/"+f.Target)
	f.NewBranch = f.RemoteHead == ""
	outgoing := []string{f.Head, "^" + f.RemoteHead}
	if f.NewBranch {
		outgoing = []string{f.Head, "--not", "--remotes=" + f.Remote}
	}
	// Who Git would commit as. A missing identity leaves it empty, which the
	// checks that compare against it take as nothing to compare.
	if ident, err := s.gitText("var", "GIT_AUTHOR_IDENT"); err == nil {
		f.User = parseIdent(ident)
	}

	format := pushHookFormat
	if req.Body {
		format = pushHookBodyFormat
	}
	args := append([]string{"git", "log", "--max-count=" + strconv.Itoa(PushHookCommitLimit), "--no-show-signature",
		"--topo-order", format}, outgoing...)
	command, err := s.commandContext(ctx, append(args, "--"))
	if err != nil {
		return f, err
	}
	output, err := s.runWithOutputContext(ctx, command.DontLog())
	if err != nil {
		return f, fmt.Errorf("read the outgoing commits: %w", err)
	}
	var parents []string
	f.Commits, parents = parsePushHookLog(output)
	f.Total = len(f.Commits)
	if f.Total >= PushHookCommitLimit {
		count, err := s.gitText(append(append([]string{"rev-list", "--count"}, outgoing...), "--")...)
		if err == nil {
			f.Total, _ = strconv.Atoi(count)
		}
	}
	if err := ctx.Err(); err != nil {
		return f, err
	}
	if req.Behind && !f.NewBranch {
		if count, err := s.gitText("rev-list", "--count", f.Head+".."+f.RemoteHead, "--"); err == nil {
			f.Behind, _ = strconv.Atoi(count)
		}
	}
	if req.Diff && f.Total > 0 {
		base := emptyTreeHash
		if f.RemoteHead != "" {
			if mb, err := s.gitText("merge-base", f.RemoteHead, f.Head); err == nil && mb != "" {
				base = mb
			}
		} else if n := len(parents); n > 0 && parents[n-1] != "" {
			base = parents[n-1]
		}
		f.Added, f.AddedTruncated = s.addedLines(ctx, base, f.Head)
	}
	if req.Paths && f.Total > 0 {
		base := emptyTreeHash
		if f.RemoteHead != "" {
			if mb, err := s.gitText("merge-base", f.RemoteHead, f.Head); err == nil && mb != "" {
				base = mb
			}
		} else if n := len(parents); n > 0 && parents[n-1] != "" {
			base = parents[n-1]
		}
		f.Paths = s.hookPaths(ctx, base, f.Head)
		if req.Sizes {
			f.Sizes = s.hookSizes(ctx, f.Head, f.Paths)
		}
	}
	return f, ctx.Err()
}

// hookBranch is the branch named, or the one checked out.
func (s *gitSession) hookBranch(name string) (*models.Branch, error) {
	if name == "" {
		branch, err := s.currentBranch()
		if err != nil {
			return nil, err
		}
		if branch.DetachedHead {
			return nil, errors.New("no branch is checked out")
		}
		return branch, nil
	}
	branches, err := s.localBranches()
	if err != nil {
		return nil, err
	}
	for _, branch := range branches {
		if branch.Name == name && !branch.DetachedHead {
			return branch, nil
		}
	}
	return nil, fmt.Errorf("no branch named %s", name)
}

// parsePushHookLog reads the log of pushHookFormat. It also returns the first
// parent of each commit, which the diff base is taken from.
func parsePushHookLog(output string) ([]hooks.Commit, []string) {
	var commits []hooks.Commit
	var parents []string
	for record := range strings.SplitSeq(output, "\x01") {
		fields := strings.Split(record, "\x00")
		if len(fields) < 8 || strings.TrimSpace(fields[0]) == "" {
			continue
		}
		hash := strings.TrimSpace(fields[0])
		first, _, _ := strings.Cut(strings.TrimSpace(fields[1]), " ")
		commit := hooks.Commit{
			Hash: hash, Parents: len(strings.Fields(fields[1])), Subject: fields[6],
			Author:    hooks.Person{Name: fields[2], Email: fields[3]},
			Committer: hooks.Person{Name: fields[4], Email: fields[5]},
		}
		if len(fields) > 8 {
			commit.Body = strings.TrimSpace(fields[8])
		}
		for co := range strings.SplitSeq(fields[7], "\x1f") {
			if person, ok := parsePerson(co); ok {
				commit.CoAuthors = append(commit.CoAuthors, person)
			}
		}
		commits = append(commits, commit)
		parents = append(parents, first)
	}
	return commits, parents
}

// parsePerson reads "Name <email>", the form of a Co-authored-by trailer.
func parsePerson(text string) (hooks.Person, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return hooks.Person{}, false
	}
	open := strings.LastIndex(text, "<")
	close := strings.LastIndex(text, ">")
	if open < 0 || close < open {
		return hooks.Person{Name: text}, true
	}
	return hooks.Person{Name: strings.TrimSpace(text[:open]), Email: strings.TrimSpace(text[open+1 : close])}, true
}

// parseIdent reads the output of git var GIT_AUTHOR_IDENT: Name <email> time zone.
func parseIdent(text string) hooks.Person {
	end := strings.LastIndex(text, ">")
	if end < 0 {
		return hooks.Person{}
	}
	person, _ := parsePerson(text[:end+1])
	return person
}

// addedLines reads the lines the push adds, as "+++ b/path" headers and "+"
// lines, and stops once PushHookDiffBytes have been read, which truncated
// reports. Nothing else of the diff is kept.
func (s *gitSession) addedLines(ctx context.Context, base, head string) (string, bool) {
	return s.addedLinesOf(ctx, base, head)
}

// addedLinesOf is addedLines of the diff that git diff makes of revs: two
// revisions, or --cached for the staged changes.
func (s *gitSession) addedLinesOf(ctx context.Context, revs ...string) (string, bool) {
	args := append([]string{"git", "diff", "--unified=0", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames",
		"--diff-filter=AMT", "--no-show-signature"}, revs...)
	args = append(args, "--")
	command, err := s.commandContext(ctx, args)
	if err != nil {
		return "", false
	}
	var out strings.Builder
	truncated := false
	keep := func(line string) bool {
		switch {
		case strings.HasPrefix(line, "+++ b/"):
			return true
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			return true
		}
		return false
	}
	if s.remote != nil {
		text, err := s.runWithOutputContext(ctx, command.DontLog())
		if err != nil {
			return "", false
		}
		for line := range strings.SplitSeq(text, "\n") {
			if keep(line) {
				if out.Len()+len(line) > PushHookDiffBytes {
					return out.String(), true
				}
				out.WriteString(line + "\n")
			}
		}
		return out.String(), false
	}
	_ = command.DontLog().RunAndProcessLines(func(line string) (bool, error) {
		if ctx.Err() != nil {
			return true, nil
		}
		if keep(line) {
			if out.Len()+len(line) > PushHookDiffBytes {
				truncated = true
				return true, nil
			}
			out.WriteString(line)
			out.WriteByte('\n')
		}
		return false, nil
	})
	return out.String(), truncated
}

// CommitHookRequest is what the hooks that run before a commit need.
type CommitHookRequest struct {
	// Subject is the first line of the message being committed.
	Subject string
	// Body is the rest of the message, for the trailers and rules over it.
	Body string
	// Diff asks for the staged changes' added lines, for a secrets check;
	// Paths for the files they change.
	Diff, Paths bool
	// Sizes asks for the size of each of those files.
	Sizes bool
}

// CommitHookSession reads the facts a commit is judged by, for the app's own
// pre-commit hooks: the branch, who commits, the message and, when a hook asks,
// the lines the staged changes add.
type CommitHookSession interface {
	CommitHookFacts(context.Context, CommitHookRequest) (hooks.Facts, error)
}

func (s *gitSession) CommitHookFacts(ctx context.Context, req CommitHookRequest) (hooks.Facts, error) {
	f := hooks.Facts{Event: hooks.EventPreCommit}
	if err := ctx.Err(); err != nil {
		return f, err
	}
	// A detached HEAD has no branch; the checks that name one then find none.
	if branch, err := s.hookBranch(""); err == nil {
		f.Branch, f.Target = branch.Name, branch.Name
	}
	if ident, err := s.gitText("var", "GIT_AUTHOR_IDENT"); err == nil {
		f.User = parseIdent(ident)
	}
	f.Commits = []hooks.Commit{{Subject: req.Subject, Body: req.Body, Author: f.User, Committer: f.User,
		CoAuthors: hooks.CoAuthorsOf(req.Body)}}
	f.Total = 1
	if req.Diff {
		f.Added, f.AddedTruncated = s.addedLinesOf(ctx, "--cached")
	}
	if req.Paths {
		f.Paths = s.hookPaths(ctx, "--cached")
		if req.Sizes {
			if tree, err := s.gitText("write-tree"); err == nil && tree != "" {
				f.Sizes = s.hookSizes(ctx, tree, f.Paths)
			}
		}
	}
	return f, ctx.Err()
}

// wholeTreeSizesAbove is how many files make one listing of the tree cheaper
// than asking for them in batches.
const wholeTreeSizesAbove = 400

// hookSizes reads the size in bytes of each path as the tree of rev holds it.
// A path the tree lacks, as a deleted file, has none.
func (s *gitSession) hookSizes(ctx context.Context, rev string, paths []string) map[string]int64 {
	sizes := make(map[string]int64, len(paths))
	// Many files: one listing of the whole tree beats a git process for each
	// few hundred of them, and it is the only way that stays fast at 100,000.
	if len(paths) > wholeTreeSizesAbove {
		want := make(map[string]struct{}, len(paths))
		for _, p := range paths {
			want[p] = struct{}{}
		}
		command, err := s.commandContext(ctx, []string{"git", "ls-tree", "-r", "-l", "-z", rev})
		if err != nil {
			return sizes
		}
		output, err := s.runWithOutputContext(ctx, command.DontLog())
		if err != nil {
			return sizes
		}
		for entry := range strings.SplitSeq(output, "\x00") {
			meta, path, ok := strings.Cut(entry, "\t")
			if !ok {
				continue
			}
			if _, ok := want[path]; !ok {
				continue
			}
			if fields := strings.Fields(meta); len(fields) >= 4 {
				if n, err := strconv.ParseInt(fields[3], 10, 64); err == nil {
					sizes[path] = n
				}
			}
		}
		return sizes
	}
	const chunk = 200
	for start := 0; start < len(paths) && ctx.Err() == nil; start += chunk {
		batch := paths[start:min(start+chunk, len(paths))]
		args := []string{"git", "ls-tree", "-r", "-l", "-z", rev, "--"}
		for _, p := range batch {
			args = append(args, ":(literal)"+p)
		}
		command, err := s.commandContext(ctx, args)
		if err != nil {
			return sizes
		}
		output, err := s.runWithOutputContext(ctx, command.DontLog())
		if err != nil {
			return sizes
		}
		for entry := range strings.SplitSeq(output, "\x00") {
			meta, path, ok := strings.Cut(entry, "\t")
			if !ok {
				continue
			}
			fields := strings.Fields(meta)
			if len(fields) < 4 {
				continue
			}
			if n, err := strconv.ParseInt(fields[3], 10, 64); err == nil {
				sizes[path] = n
			}
		}
	}
	return sizes
}

// hookPaths lists the files git diff reports for revs, deletions included.
func (s *gitSession) hookPaths(ctx context.Context, revs ...string) []string {
	args := append([]string{"git", "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff"}, revs...)
	command, err := s.commandContext(ctx, append(args, "--"))
	if err != nil {
		return nil
	}
	output, err := s.runWithOutputContext(ctx, command.DontLog())
	if err != nil {
		return nil
	}
	var paths []string
	for p := range strings.SplitSeq(output, "\x00") {
		if p = strings.TrimSpace(p); p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// BranchHookSession reads the facts of deleting a local branch for the app's
// own pre-delete-branch hooks.
type BranchHookSession interface {
	BranchHookFacts(context.Context, string) (hooks.Facts, error)
}

func (s *gitSession) BranchHookFacts(ctx context.Context, name string) (hooks.Facts, error) {
	f := hooks.Facts{Event: hooks.EventPreDeleteBranch, Branch: name, Target: name}
	if err := ctx.Err(); err != nil {
		return f, err
	}
	if ident, err := s.gitText("var", "GIT_AUTHOR_IDENT"); err == nil {
		f.User = parseIdent(ident)
	}
	// The commits on the branch that no remote has: what a deletion would lose
	// for good unless another branch holds them.
	if count, err := s.gitText("rev-list", "--count", "refs/heads/"+name, "--not", "--remotes", "--"); err == nil {
		f.Unpublished, _ = strconv.Atoi(count)
	}
	f.Total = f.Unpublished
	return f, ctx.Err()
}

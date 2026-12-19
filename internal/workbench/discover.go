package workbench

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Discovery contains one location per common Git directory. Unreadable
// subfolders and invalid Git markers don't hide other results.
type Discovery struct {
	Repos   []Repo
	Skipped int
}

// DiscoverOptions lets a caller follow a scan while it runs.
type DiscoverOptions struct {
	// Found is called, from any goroutine, with each repository as it is
	// confirmed. A repository seen again under a better path (its primary
	// checkout rather than a linked worktree) is reported again with the same ID.
	Found func(Repo)
	// Scanned, when set, counts the folders read so far.
	Scanned *atomic.Int64
}

const (
	// discoverReaders read folders at once: listing a folder waits on the disk,
	// so a few at a time keep it busy without flooding it.
	discoverReaders = 8
	// discoverChecks run `git rev-parse` at once, one process each.
	discoverChecks = 4
)

// discoverSkipped are folders that hold dependencies, caches or build output,
// where no one keeps a repository they work in, and which are by far the most
// of what a big tree holds.
var discoverSkipped = map[string]bool{
	"node_modules": true, ".git": true, ".hg": true, ".svn": true,
	".cache": true, ".npm": true, ".yarn": true, ".pnpm-store": true, ".gradle": true, ".m2": true,
	".cargo": true, ".rustup": true, ".venv": true, "venv": true, "__pycache__": true, ".tox": true,
	".Trash": true, "DerivedData": true, "Pods": true, ".terraform": true, ".next": true, ".nuxt": true,
}

// Discover checks only candidate roots with Git. Continue walking inside
// working trees so nested repositories and submodules are included.
func (g Git) Discover(ctx context.Context, root string) (Discovery, error) {
	return g.DiscoverWith(ctx, root, DiscoverOptions{})
}

// DiscoverWith is Discover that reports what it finds as it goes. Folders are
// read by several workers, so the order repositories are found in is not the
// order of the tree; the result is sorted by path.
func (g Git) DiscoverWith(ctx context.Context, root string, opts DiscoverOptions) (Discovery, error) {
	root = CleanPath(root)
	info, err := os.Stat(root)
	if err != nil {
		return Discovery{}, err
	}
	if !info.IsDir() {
		return Discovery{}, &os.PathError{Op: "scan", Path: root, Err: errors.New("expected a directory")}
	}
	var (
		mu       sync.Mutex
		cond     = sync.NewCond(&mu)
		stack    = []string{root}
		pending  = 1 // folders queued or being read
		fatal    error
		repos    = map[string]int{}
		out      Discovery
		skipped  atomic.Int64
		checking = make(chan struct{}, discoverChecks)
		checks   sync.WaitGroup
	)
	fail := func(err error) {
		mu.Lock()
		if fatal == nil {
			fatal = err
		}
		cond.Broadcast()
		mu.Unlock()
	}
	record := func(repo Repo, primary bool) {
		mu.Lock()
		i, exists := repos[repo.ID]
		switch {
		case !exists:
			repos[repo.ID] = len(out.Repos)
			out.Repos = append(out.Repos, repo)
		case primary:
			// Prefer the primary checkout when a linked worktree was found first.
			out.Repos[i] = repo
		default:
			mu.Unlock()
			return
		}
		mu.Unlock()
		if opts.Found != nil {
			opts.Found(repo)
		}
	}
	// check asks Git about one folder that carries a marker.
	check := func(dir string, bare, primary bool) {
		defer checks.Done()
		checking <- struct{}{}
		defer func() { <-checking }()
		data, e := g.output(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir", "--is-bare-repository")
		if ctx.Err() != nil {
			return
		}
		if errors.Is(e, exec.ErrNotFound) {
			fail(e)
			return
		}
		common, isBare, ok := strings.Cut(strings.TrimSpace(string(data)), "\n")
		if e != nil || !ok || common == "" {
			skipped.Add(1)
			return
		}
		if bare == (strings.TrimSpace(isBare) == "true") {
			record(Repo{ID: cleanGitDir(common), Path: dir, Bare: bare}, primary || bare)
		}
	}
	read := func(dir string) {
		entries, e := os.ReadDir(dir)
		if opts.Scanned != nil {
			opts.Scanned.Add(1)
		}
		if e != nil && len(entries) == 0 {
			skipped.Add(1)
			return
		}
		var subdirs []string
		hasHead, hasObjects := false, false
		for _, entry := range entries {
			name := entry.Name()
			switch name {
			case ".git":
				if entry.IsDir() || entry.Type().IsRegular() {
					checks.Add(1)
					go check(dir, false, entry.IsDir())
				}
			case "HEAD":
				hasHead = entry.Type().IsRegular()
			case "objects":
				hasObjects = entry.IsDir()
			}
			if entry.IsDir() && entry.Type()&fs.ModeSymlink == 0 && !discoverSkipped[name] {
				subdirs = append(subdirs, filepath.Join(dir, name))
			}
		}
		if hasHead && hasObjects {
			// A bare repository: its object database is not walked.
			checks.Add(1)
			go check(dir, true, true)
			return
		}
		if len(subdirs) > 0 {
			mu.Lock()
			stack = append(stack, subdirs...)
			pending += len(subdirs)
			cond.Broadcast()
			mu.Unlock()
		}
	}
	var workers sync.WaitGroup
	for i := 0; i < discoverReaders; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				mu.Lock()
				for len(stack) == 0 && pending > 0 && fatal == nil && ctx.Err() == nil {
					cond.Wait()
				}
				if len(stack) == 0 || fatal != nil || ctx.Err() != nil {
					cond.Broadcast()
					mu.Unlock()
					return
				}
				dir := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				mu.Unlock()
				read(dir)
				mu.Lock()
				pending--
				if pending == 0 {
					cond.Broadcast()
				}
				mu.Unlock()
			}
		}()
	}
	// A cancelled scan must wake workers waiting for work.
	stop := context.AfterFunc(ctx, func() { mu.Lock(); cond.Broadcast(); mu.Unlock() })
	defer stop()
	workers.Wait()
	checks.Wait()
	if err := ctx.Err(); err != nil {
		return Discovery{}, err
	}
	if fatal != nil {
		return Discovery{}, fatal
	}
	out.Skipped = int(skipped.Load())
	sort.Slice(out.Repos, func(i, j int) bool { return out.Repos[i].Path < out.Repos[j].Path })
	return out, nil
}

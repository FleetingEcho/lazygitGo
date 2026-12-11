//go:build !windows

package repository

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fsnotify/fsnotify"
)

func (s *gitSession) watchLocalRepository(ctx context.Context) (<-chan struct{}, error) {
	watcher, err := fsnotify.NewBufferedWatcher(64)
	if err != nil {
		return nil, err
	}

	paths := s.git.RepoPaths
	var modes watchModes
	if runtime.GOOS == "darwin" {
		modes = make(watchModes)
	}
	worktreeGitDir := cleanWatchPath(paths.WorktreeGitDirPath())
	commonGitDir := cleanWatchPath(paths.RepoGitDirPath())
	if worktree := cleanWatchPath(paths.WorktreePath()); worktree != "" {
		err = addWatchTree(ctx, watcher, modes, worktree, func(path string, entry fs.DirEntry) bool {
			clean := filepath.Clean(path)
			// jj takes locks under .jj on every read; its real changes also reach .git.
			return clean == worktreeGitDir || clean == commonGitDir || entry.Name() == ".git" || entry.Name() == ".jj"
		})
	}
	if err == nil && worktreeGitDir != "" {
		err = addWatchTree(ctx, watcher, modes, worktreeGitDir, gitMetadataWatchExcluded(worktreeGitDir))
	}
	if err == nil && commonGitDir != "" && commonGitDir != worktreeGitDir {
		err = addWatchTree(ctx, watcher, modes, commonGitDir, gitMetadataWatchExcluded(commonGitDir))
	}
	if err != nil {
		_ = watcher.Close()
		return nil, err
	}

	changes := make(chan struct{}, 1)
	go runRepositoryWatcher(ctx, watcher, modes, changes, func(path string, entry fs.DirEntry) bool {
		clean := filepath.Clean(path)
		return entry.Name() == ".git" || entry.Name() == ".jj" ||
			(worktreeGitDir != "" && (clean == filepath.Join(worktreeGitDir, "objects") ||
				clean == filepath.Join(worktreeGitDir, fsmonitorDaemonDir))) ||
			(commonGitDir != "" && (clean == filepath.Join(commonGitDir, "objects") ||
				clean == filepath.Join(commonGitDir, fsmonitorDaemonDir)))
	})
	return debounceRepositoryEvents(changes), nil
}

// On macOS kqueue reports access-time changes as Chmod events. Comparing
// modes keeps Git reads from triggering another refresh while still observing
// real permission changes, including Git's executable bit.
type watchModes map[string]fs.FileMode

func (m watchModes) record(path string, info fs.FileInfo) bool {
	previous, known := m[path]
	m[path] = info.Mode()
	return !known || previous != info.Mode()
}

func (m watchModes) remove(path string) {
	if m[path].IsDir() {
		prefix := path + string(filepath.Separator)
		for name := range m {
			if strings.HasPrefix(name, prefix) {
				delete(m, name)
			}
		}
	}
	delete(m, path)
}

// addWatchTree includes existing directories and skips excluded subtrees. New
// directories are added by runRepositoryWatcher as their Create events arrive.
// Checking the context at every entry keeps closing a repository responsive,
// even when its initial walk reaches a large directory tree.
func addWatchTree(
	ctx context.Context,
	watcher *fsnotify.Watcher,
	modes watchModes,
	root string,
	excluded func(string, fs.DirEntry) bool,
) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() && path != root && excluded(path, entry) {
			return filepath.SkipDir
		}
		if modes != nil {
			if info, err := entry.Info(); err == nil {
				modes.record(path, info)
			}
		}
		if !entry.IsDir() {
			return nil
		}
		return watcher.Add(path)
	})
}

func gitMetadataWatchExcluded(root string) func(string, fs.DirEntry) bool {
	objects := filepath.Join(root, "objects")
	daemon := filepath.Join(root, fsmonitorDaemonDir)
	return func(path string, entry fs.DirEntry) bool {
		clean := filepath.Clean(path)
		return entry.IsDir() && (clean == objects || clean == daemon)
	}
}

// runRepositoryWatcher owns watcher after Watch returns. Notification errors
// only lose the immediate path: the app's existing timer remains the fallback.
func runRepositoryWatcher(
	ctx context.Context,
	watcher *fsnotify.Watcher,
	modes watchModes,
	changes chan<- struct{},
	excluded func(string, fs.DirEntry) bool,
) {
	defer close(changes)
	defer watcher.Close()

	events := watcher.Events
	errors := watcher.Errors
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			if modes != nil {
				if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
					modes.remove(event.Name)
				}
				if event.Has(fsnotify.Create) || event.Has(fsnotify.Chmod) {
					if info, err := os.Lstat(event.Name); err == nil {
						changed := modes.record(event.Name, info)
						if event.Op == fsnotify.Chmod && !changed {
							continue
						}
					}
				}
			}
			// Chmod matters too: on filesystems with executable-bit support,
			// it can be the only notification for a change to Git's status.
			if event.Op&(fsnotify.Create|fsnotify.Rename) != 0 {
				// A directory created later, such as the file system monitor's
				// cookie folder, is subject to the same exclusions as the
				// initial walk.
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() &&
					!excluded(event.Name, fs.FileInfoToDirEntry(info)) {
					_ = addWatchTree(ctx, watcher, modes, event.Name, excluded)
				}
			}
			select {
			case changes <- struct{}{}:
			default:
			}
		case _, ok := <-errors:
			if !ok {
				errors = nil
			}
		}
	}
}

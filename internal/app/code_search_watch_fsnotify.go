//go:build !darwin

package app

import (
	"path/filepath"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/fsnotify/fsnotify"
)

func (l *liveFlit) watch(paths []string, ready chan struct{}) {
	if _, _, ok := repository.WSLLocation(l.base.Root); ok {
		l.watchWSL(ready)
		return
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		l.watchFailed()
		close(ready)
		return
	}
	defer w.Close()
	dirs := map[string]bool{}
	add := func(paths []string) {
		for i := -1; i < len(paths); i++ {
			name := "."
			if i >= 0 {
				var ok bool
				name, ok = cleanWorkspaceSearchPath(paths[i])
				if !ok || !filepath.IsLocal(name) {
					continue
				}
			}
			if l.ctx.Err() != nil {
				return
			}
			if !l.included(name) && name != "." {
				continue
			}
			for dir := filepath.Dir(filepath.FromSlash(name)); !dirs[dir]; dir = filepath.Dir(dir) {
				dirs[dir] = true
				if len(dirs) > 16384 {
					l.watchFailed()
					return
				}
				if err := w.Add(filepath.Join(l.base.Root, dir)); err != nil {
					l.watchFailed()
				}
				if dir == "." || filepath.Dir(dir) == dir {
					break
				}
			}
		}
	}
	add(paths)
	close(ready)
	for {
		select {
		case <-l.ctx.Done():
			return
		case more := <-l.watchPaths:
			add(more)
		case _, ok := <-w.Errors:
			if !ok {
				l.watchFailed()
				return
			}
			l.watchFailed()
		case e, ok := <-w.Events:
			if !ok {
				l.watchFailed()
				return
			}
			if !e.Has(fsnotify.Create) && !e.Has(fsnotify.Write) && !e.Has(fsnotify.Remove) && !e.Has(fsnotify.Rename) {
				continue
			}
			rel, err := filepath.Rel(l.base.Root, e.Name)
			if err != nil || !filepath.IsLocal(rel) {
				continue
			}
			name := filepath.ToSlash(rel)
			structural := e.Has(fsnotify.Create) || e.Has(fsnotify.Remove) || e.Has(fsnotify.Rename)
			if dirs[rel] && structural {
				delete(dirs, rel)
			}
			l.fileEvent(name, structural)
		}
	}
}

// watchWSL follows a workspace inside WSL, which Windows cannot watch.
func (l *liveFlit) watchWSL(ready chan struct{}) {
	changes, err := repository.WatchWSLFiles(l.ctx, l.base.Root)
	close(ready)
	if err != nil {
		l.watchFailed()
	}
	for {
		select {
		case <-l.ctx.Done():
			return
		case <-l.watchPaths:
			// Git already reports every file of the workspace.
		case change, ok := <-changes:
			if !ok {
				if l.ctx.Err() != nil {
					return
				}
				changes = nil
				l.watchFailed()
				continue
			}
			l.fileEvent(change.Name, change.Structural)
		}
	}
}

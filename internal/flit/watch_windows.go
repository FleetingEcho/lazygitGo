package flit

import (
	"path/filepath"
	"sync"

	"github.com/FleetingEcho/lazygitGo/internal/dirwatch"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/wsl"
)

// One watch follows the whole tree: a watch for each folder would cost a 64 KiB
// buffer apiece, hundreds of megabytes in a large checkout.
func (l *Live) watch(paths []string, ready chan struct{}) {
	if _, _, ok := wsl.Location(l.base.Root); ok {
		l.watchWSL(ready)
		return
	}
	// Only folders holding a listed file are of interest. Without this, a build
	// writing into an ignored folder would have the files listed over and over.
	var mu sync.RWMutex
	dirs := map[string]bool{".": true}
	add := func(paths []string) {
		mu.Lock()
		defer mu.Unlock()
		for _, path := range paths {
			name, ok := CleanPath(path)
			if !ok || !filepath.IsLocal(name) || !l.included(name) {
				continue
			}
			for dir := filepath.Dir(filepath.FromSlash(name)); !dirs[dir]; dir = filepath.Dir(dir) {
				dirs[dir] = true
			}
		}
	}
	add(paths)

	armed, done := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(done)
		defer safego.Recover()
		err := dirwatch.Follow(l.ctx, l.base.Root, armed, func(name string, structural bool) {
			mu.RLock()
			listed := dirs[filepath.Dir(name)]
			mu.RUnlock()
			if listed {
				l.fileEvent(filepath.ToSlash(name), structural)
			}
		}, l.watchLost)
		if err != nil && l.ctx.Err() == nil {
			l.watchFailed()
		}
	}()
	<-armed
	close(ready)
	// The folder's handle is closed before this returns.
	defer func() { <-done }()
	for {
		select {
		case <-l.ctx.Done():
			return
		case more := <-l.watchPaths:
			add(more)
		}
	}
}

// watchWSL follows a workspace inside WSL, which Windows cannot watch.
func (l *Live) watchWSL(ready chan struct{}) {
	changes, err := wsl.WatchFiles(l.ctx, l.base.Root)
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

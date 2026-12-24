package app

import (
	"maps"
	"path/filepath"
	"strings"
	"time"
)

// Use the workspace's file list as the authority for membership. Never add a
// generated or ignored file to the index just because it emitted an event.
func (l *liveFlit) setPaths(paths []string) {
	l.queue.Lock()
	l.nextPaths = paths
	l.pathsChanged = true
	l.queue.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *liveFlit) fileEvent(name string, structural bool) {
	if name == ".git" || name == ".jj" || strings.HasPrefix(name, ".git/") || strings.HasPrefix(name, ".jj/") || !l.included(name) {
		return
	}
	l.mark(name, structural || filepath.Base(name) == ".gitignore")
}

func (l *liveFlit) watchFailed() {
	l.queue.Lock()
	first := !l.degraded
	l.degraded = true
	l.queue.Unlock()
	if first {
		l.mark("", true)
	}
}

// watchLost is for a watch that dropped some names but goes on: every file is
// compared once, where watchFailed keeps comparing them.
func (l *liveFlit) watchLost() {
	l.queue.Lock()
	l.rescan = true
	l.queue.Unlock()
	l.mark("", true)
}

func (l *liveFlit) included(name string) bool {
	return (workspaceSearchOptions{ExcludedDirectories: l.base.ExcludedDirectories}).pathIncluded(name)
}

func (l *liveFlit) members(paths []string) map[string]bool {
	files := make(map[string]bool, len(paths))
	for _, path := range paths {
		if name, ok := cleanWorkspaceSearchPath(path); ok && l.included(name) {
			files[name] = true
		}
	}
	return files
}

func (l *liveFlit) flush() {
	defer l.scheduleLarge()
	l.queue.Lock()
	paths, changed := l.nextPaths, l.pathsChanged
	l.nextPaths = nil
	l.pathsChanged = false
	pending := maps.Clone(l.pending)
	l.queue.Unlock()
	if changed {
		next := l.members(paths)
		for name := range next {
			if !l.files[name] {
				if _, ok := pending[name]; !ok {
					pending[name] = 0
				}
			}
		}
		for name := range l.files {
			if !next[name] {
				if _, ok := pending[name]; !ok {
					pending[name] = 0
				}
			}
		}
		l.files = next
		select {
		case l.watchPaths <- paths:
		case <-l.ctx.Done():
			return
		default:
			l.watchFailed()
		}
	}
	resolver := newSearchPathResolver(l.base.Root)
	for name, seq := range pending {
		if l.ctx.Err() != nil {
			return
		}
		if l.files[name] {
			l.refresh(resolver, name, true)
		} else if l.entry(name).Present {
			l.mu.Lock()
			l.apply(name, flitChange{})
			l.updated = time.Now().UTC()
			l.mu.Unlock()
			l.noteChange(name)
		}
		l.queue.Lock()
		if l.pending[name] == seq {
			delete(l.pending, name)
		}
		l.queue.Unlock()
	}
}

// The debounce has a hard deadline so continuous AI writes cannot starve it.
func (l *liveFlit) run(notify func(relist, compact bool)) {
	defer l.close()
	var quiet, deadline, save, idle, recheck, verify <-chan time.Time
	var verified time.Time
	if len(l.delta) > 0 {
		if !l.saturated && l.updated.After(l.base.Updated) {
			save = time.After(5 * time.Second)
		}
		idle = time.After(time.Minute)
		if l.saturated {
			idle = time.After(0)
		}
	}
	for {
		select {
		case <-l.ctx.Done():
			return
		case <-l.largeChanged:
			notify(false, false)
			continue
		case <-l.wake:
			quiet = time.After(300 * time.Millisecond)
			if deadline == nil {
				deadline = time.After(2 * time.Second)
			}
			continue
		case <-save:
			save = nil
			if !l.saturated && l.persist() != nil && l.ctx.Err() == nil {
				save = time.After(time.Minute)
			}
			continue
		case <-idle:
			idle = nil
			if l.needsCompaction() {
				notify(false, true)
			}
			continue
		case <-recheck:
			recheck = nil
			l.queue.Lock()
			if l.degraded {
				recheck = time.After(30 * time.Second)
			}
			l.queue.Unlock()
			before := l.updated
			resolver := newSearchPathResolver(l.base.Root)
			for name := range l.files {
				if l.ctx.Err() != nil {
					return
				}
				l.refresh(resolver, name, false)
			}
			l.scheduleLarge()
			if save == nil && !before.Equal(l.updated) {
				idle = time.After(time.Minute)
				save = time.After(5 * time.Second)
			}
			notify(true, false)
			continue
		case <-l.verify:
			if verify == nil {
				verify = time.After(max(0, l.verifyInterval()-time.Since(verified)))
			}
			continue
		case <-verify:
			verify, verified = nil, time.Now()
			before := l.updated
			relist := l.verifyFiles()
			if l.ctx.Err() != nil {
				return
			}
			if !before.Equal(l.updated) {
				l.scheduleLarge()
				idle = time.After(time.Minute)
				if save == nil {
					save = time.After(5 * time.Second)
				}
			}
			if relist || l.rerun.Load() {
				notify(relist, false)
			}
			continue
		case <-quiet:
		case <-deadline:
		}
		quiet, deadline = nil, nil
		l.queue.Lock()
		relist, compare := l.relist, l.rescan || l.degraded && recheck == nil
		l.relist, l.rescan = false, false
		l.queue.Unlock()
		if compare {
			recheck = time.After(0)
		}
		before := l.updated
		l.flush()
		if l.ctx.Err() != nil {
			return
		}
		if !before.Equal(l.updated) {
			idle = time.After(time.Minute)
			if save == nil {
				save = time.After(5 * time.Second)
			}
		}
		damaged := l.damaged.Load()
		if changed := l.unseenChange(); l.awaitingList && changed {
			// The list has files the last search did not know of.
			l.awaitingList = false
			l.rerun.Store(true)
		}
		if relist || damaged || !before.Equal(l.updated) {
			// A continuous checkout must not grow the overlay without bound.
			notify(relist, damaged || l.saturated || l.memory >= flitOverlayLimit)
		}
	}
}

func (l *liveFlit) needsCompaction() bool {
	return l.damaged.Load() || len(l.delta) >= max(32, len(l.base.Files)/10) || l.saturated || l.memory >= flitOverlayLimit
}

package app

import (
	"context"
	"sync"
	"sync/atomic"
)

// One application's cache root has one lifecycle for index publication and
// reclamation. A builder holds a read lease from before any staging file is
// created until its directory has been published or discarded. An explicit
// cache clear takes the write lease, so it cannot race a half-written staging
// directory or a newly published generation.
var codeSearchIndexMaintenance = struct {
	sync.RWMutex
	requested atomic.Bool
}{}

// codeSearchIndexSlot lets one index build at a time, across every tab: a build
// holds the postings of a whole repository in memory.
var codeSearchIndexSlot = make(chan struct{}, 1)

// acquireCodeSearchIndexSlot waits for the turn to build; ok is false when ctx
// ends first.
func acquireCodeSearchIndexSlot(ctx context.Context) (release func(), ok bool) {
	select {
	case codeSearchIndexSlot <- struct{}{}:
		return func() { <-codeSearchIndexSlot }, true
	case <-ctx.Done():
		return nil, false
	}
}

// acquireCodeSearchIndexBuild prevents writers while a generation is built.
// Nil means a cache-clear operation has suspended new index construction.
// The caller must release every non-nil lease on every return path.
func acquireCodeSearchIndexBuild() (release func(), ok bool) {
	codeSearchIndexMaintenance.RLock()
	if !codeSearchIndexMaintenance.requested.Load() {
		return codeSearchIndexMaintenance.RUnlock, true
	}
	codeSearchIndexMaintenance.RUnlock()
	return nil, false
}

// beginCodeSearchIndexMaintenance is a non-blocking, UI-thread-safe way to
// prevent new build leases before cancelling the current builders.
func beginCodeSearchIndexMaintenance() { codeSearchIndexMaintenance.requested.Store(true) }

// withCodeSearchIndexMaintenance waits for existing builders and executes a
// deletion while holding the exclusive write lease. It must run off the UI
// thread. Its cleanup also protects the next build after a failing removal.
func withCodeSearchIndexMaintenance(work func()) {
	codeSearchIndexMaintenance.Lock()
	defer func() {
		codeSearchIndexMaintenance.requested.Store(false)
		codeSearchIndexMaintenance.Unlock()
	}()
	work()
}

// invalidateSearchIndexBeforeCacheClear cancels builders in every tab before
// filesystem removal, rather than only invalidating their state afterwards.
func (a *app) invalidateSearchIndexBeforeCacheClear() {
	beginCodeSearchIndexMaintenance()
	if a.onCachesCleared != nil {
		a.onCachesCleared()
	}
}

package flit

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
var maintenance = struct {
	sync.RWMutex
	requested atomic.Bool
}{}

// buildSlot lets one index build at a time, across every tab: a build
// holds the postings of a whole repository in memory.
var buildSlot = make(chan struct{}, 1)

// AcquireBuildSlot waits for the turn to build; ok is false when ctx
// ends first.
func AcquireBuildSlot(ctx context.Context) (release func(), ok bool) {
	select {
	case buildSlot <- struct{}{}:
		return func() { <-buildSlot }, true
	case <-ctx.Done():
		return nil, false
	}
}

// LeaseBuild prevents writers while a generation is built.
// Nil means a cache-clear operation has suspended new index construction.
// The caller must release every non-nil lease on every return path.
func LeaseBuild() (release func(), ok bool) {
	maintenance.RLock()
	if !maintenance.requested.Load() {
		return maintenance.RUnlock, true
	}
	maintenance.RUnlock()
	return nil, false
}

// BeginMaintenance is a non-blocking, UI-thread-safe way to
// prevent new build leases before cancelling the current builders.
func BeginMaintenance() { maintenance.requested.Store(true) }

// WithMaintenance waits for existing builders and executes a
// deletion while holding the exclusive write lease. It must run off the UI
// thread. Its cleanup also protects the next build after a failing removal.
func WithMaintenance(work func()) {
	maintenance.Lock()
	defer func() {
		maintenance.requested.Store(false)
		maintenance.Unlock()
	}()
	work()
}

package flit

import (
	"context"
	"runtime"
	"sync/atomic"
)

// Progress is what the memory panel can say about an index build
// in progress. The build runs on a background goroutine, so every field is
// atomic. Active is only true while documents are being read and indexed, which
// is the only time the build holds memory of its own.
type Progress struct {
	active   atomic.Bool
	Done     atomic.Int64
	Total    atomic.Int64
	baseline atomic.Uint64
}

type progressKey struct{}

func withProgress(ctx context.Context, progress *Progress) context.Context {
	return context.WithValue(ctx, progressKey{}, progress)
}

func progressFrom(ctx context.Context) *Progress {
	progress, _ := ctx.Value(progressKey{}).(*Progress)
	return progress
}

// Begin marks the start of indexing. It records the live heap first, after a
// collection, so the figure shown later is what the build added to it.
func (p *Progress) Begin(total int) {
	if p == nil {
		return
	}
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	p.baseline.Store(stats.HeapAlloc)
	p.Total.Store(int64(total))
	p.Done.Store(0)
	p.active.Store(true)
}

func (p *Progress) End() {
	if p != nil {
		p.active.Store(false)
	}
}

func (p *Progress) Advance() {
	if p != nil {
		p.Done.Add(1)
	}
}

// Building reports whether an index build is holding memory right now.
func (p *Progress) Building() bool {
	return p != nil && p.active.Load()
}

// Held is the live heap beyond what it was when the build began. Other work in
// the tab can move it a little, so the panel calls it an estimate.
func (p *Progress) Held(liveHeap uint64) uint64 {
	if p == nil {
		return 0
	}
	if baseline := p.baseline.Load(); liveHeap > baseline {
		return liveHeap - baseline
	}
	return 0
}

package flit

import "testing"

func TestIndexBuildMemoryIsTheHeapGrowthSinceItBegan(t *testing.T) {
	var progress *Progress
	if progress.Building() || progress.Held(1<<30) != 0 {
		t.Fatal("no build means no memory held")
	}
	progress = &Progress{}
	if progress.Building() {
		t.Fatal("a build that has not begun is not building")
	}
	progress.Begin(5)
	if !progress.Building() {
		t.Fatal("a begun build is building")
	}
	base := progress.baseline.Load()
	if got := progress.Held(base + 5<<20); got != 5<<20 {
		t.Fatalf("held = %d, want 5 MiB over the baseline", got)
	}
	if progress.Held(base/2) != 0 {
		t.Fatal("a heap below the baseline holds nothing for the build")
	}
	progress.End()
	if progress.Building() {
		t.Fatal("an ended build is not building")
	}
}

package app

import "testing"

// Freed heap goes back at once when there is much of it, and otherwise at a
// quiet moment that follows enough work.
func TestTheHeapIsReleasedOnceQuiet(t *testing.T) {
	var r heapReleaser
	if r.due(10<<20, churnToFree, false) {
		t.Fatal("a busy app gave back a little idle heap")
	}
	if !r.due(10<<20, churnToFree, true) {
		t.Fatal("a quiet app kept what its work left")
	}
	if r.due(10<<20, churnToFree+1<<20, true) {
		t.Fatal("released again with nothing done since")
	}
	if !r.due(idleHeapToFree, churnToFree+1<<20, false) {
		t.Fatal("a lot of idle heap was kept while busy")
	}
}

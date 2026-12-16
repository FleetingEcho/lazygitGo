package app

import (
	"testing"
	"time"
)

// Moving between History and Graph crossfades, then settles on the new one.
func TestCommitModeSwitchCrossfades(t *testing.T) {
	modalMotionEnabled = true
	t.Cleanup(func() { modalMotionEnabled = false })
	h, _ := historyHarness(t)
	h.app.setWorkspaceTab(sectionHistory)
	h.tester.Resize(1600, 900)
	for range 6 {
		h.refresh()
	}
	h.tester.Advance(time.Second)
	h.app.toggleCommitMode()
	h.refresh()
	if !h.tester.Animating() {
		t.Fatal("the switch did not animate")
	}
	h.tester.Advance(commitModeFade * 3)
	h.refresh()
	if h.tester.Animating() {
		t.Fatal("the crossfade did not finish")
	}
	if _, ok := h.tester.AccessNamed("Compact rows"); !ok {
		t.Fatal("the Graph is not showing after the switch")
	}
}

//go:build uiport

// Tests of commit_header_narrow_test.go that wait for views not ported yet.

package app

import (
	"testing"
)

// The Branches title row does the same: view-only buttons go, the rest stay.
func TestBranchListHeaderDropsViewButtonsWhenNarrow(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionBranches
	h.tester.Resize(1600, 900)
	for i := 0; i < 6; i++ {
		h.refresh()
	}
	if _, ok := h.tester.AccessNamed("Select multiple branches"); !ok {
		t.Fatal("a wide list lost its selection button")
	}
	h.tester.Resize(520, 900)
	for i := 0; i < 6; i++ {
		h.refresh()
	}
	if _, ok := h.tester.AccessNamed("Select multiple branches"); ok {
		t.Fatal("a narrow list still draws the selection button")
	}
	if _, ok := h.tester.AccessNamed("Filter commits"); !ok {
		t.Fatal("a narrow list lost its filter button")
	}
}

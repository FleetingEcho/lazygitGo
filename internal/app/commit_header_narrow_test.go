package app

import "testing"

// A commit list's title row keeps its refresh, filter and collapse buttons when
// the pane is narrow, and leaves out the ones that only tune the view, instead
// of running past the pane's edge.
func TestCommitListHeaderDropsViewButtonsWhenNarrow(t *testing.T) {
	for _, section := range []int{sectionHistory, sectionGraph} {
		t.Run(workspaceSectionIDs[section], func(t *testing.T) {
			h, _ := historyHarness(t)
			h.app.workspaceTab = section
			h.tester.SetSize(1600, 900)
			for i := 0; i < 6; i++ {
				h.tester.Frame()
			}
			if _, ok := h.tester.Access("Select multiple commits"); !ok {
				t.Fatal("a wide list lost its selection button")
			}
			h.tester.SetSize(520, 900)
			for i := 0; i < 6; i++ {
				h.tester.Frame()
			}
			if _, ok := h.tester.Access("Select multiple commits"); ok {
				t.Fatal("a narrow list still draws the selection button")
			}
			if _, ok := h.tester.Access("Filter commits"); !ok {
				t.Fatal("a narrow list lost its filter button")
			}
		})
	}
}

// The Branches title row does the same: view-only buttons go, the rest stay.
func TestBranchListHeaderDropsViewButtonsWhenNarrow(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionBranches
	h.tester.SetSize(1600, 900)
	for i := 0; i < 6; i++ {
		h.tester.Frame()
	}
	if _, ok := h.tester.Access("Select multiple branches"); !ok {
		t.Fatal("a wide list lost its selection button")
	}
	h.tester.SetSize(520, 900)
	for i := 0; i < 6; i++ {
		h.tester.Frame()
	}
	if _, ok := h.tester.Access("Select multiple branches"); ok {
		t.Fatal("a narrow list still draws the selection button")
	}
	if _, ok := h.tester.Access("Filter commits"); !ok {
		t.Fatal("a narrow list lost its filter button")
	}
}

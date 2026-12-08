//go:build uiport

// Tests of commit_selection_test.go that wait for views not ported yet.

package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestBatchSelectionHighlightsCheckedCommitsNotDetailCursor(t *testing.T) {
	for _, section := range []int{sectionHistory, sectionGraph} {
		t.Run(workspaceSectionIDs[section], func(t *testing.T) {
			h, _ := historyHarness(t)
			h.app.workspaceTab = section
			h.refresh() // entering a page selects its first commit; choose the second after
			h.app.selectedCommit = 1
			h.tester.MoveTo(ui.Point{X: 0, Y: 0})
			h.tester.Frame()
			h.tester.Frame() // the Graph paints its selection a frame late
			topSubject := h.app.visibleCommits()[0].Subject
			accent := commitRowBackground(t, h, "Initial commit")
			unselected := commitRowBackground(t, h, topSubject)

			h.app.selectedCommit = 0
			h.app.commitSelectionMode = true
			h.app.commitSelection = map[string]bool{"c1c1c1c1": true}
			h.tester.MoveTo(ui.Point{X: 0, Y: 0})
			h.tester.Frame()
			h.tester.Frame() // the Graph paints its selection a frame late
			if h.app.selectedCommit != 0 {
				t.Fatal("batch highlighting moved the commit-detail cursor")
			}
			if got := commitRowBackground(t, h, topSubject); got != unselected {
				t.Fatalf("the unchecked detail-selected row background = %v, want transparent-list background %v (accent %v)", got, unselected, accent)
			}
			top, topOK := h.tester.AccessByRole(ui.RoleListItem, topSubject)
			initial, initialOK := h.tester.AccessByRole(ui.RoleListItem, "Initial commit")
			if !topOK || !initialOK || initial.Bounds.Y-top.Bounds.Y-top.Bounds.H != 4 {
				t.Fatalf("batch rows do not have a 4 DIP gap: top=%+v initial=%+v", top, initial)
			}
			if got := commitRowBackground(t, h, "Initial commit"); got != accent {
				t.Fatalf("checked commit has background %v, want selected background %v", got, accent)
			}

			if err := h.tester.Click("Select multiple commits"); err != nil {
				t.Fatal(err)
			}
			h.tester.Frame()
			h.tester.Frame() // the Graph paints its selection a frame late
			if got := commitRowBackground(t, h, topSubject); got != accent {
				t.Fatal("leaving batch mode did not restore the detail-selected row background")
			}
		})
	}
}

func TestForcePushWithLeaseConfirmAndCancel(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionBranches
	h.refresh()
	h.rightClick(t, "main (local)")
	h.chooseMenuItem(t, "Force push with lease")
	if h.app.confirm == nil || calls.has("force-push-with-lease") {
		t.Fatal("force push bypassed confirmation")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.tester.Frame()
	if calls.has("force-push-with-lease") {
		t.Fatal("cancelled force push ran")
	}
	h.app.confirmForcePushWithLease()
	h.tester.Frame()
	if err := h.tester.Click("Force push with lease"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "force push", func() bool { return calls.has("force-push-with-lease") })
}

func TestForcePushOnCurrentBranchContextMenu(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionBranches
	h.refresh()
	if _, found := h.tester.Find("Push options"); found {
		t.Fatal("the header still shows the rare push-options menu")
	}
	h.rightClick(t, "main (local)")
	h.requireMenuLabels(t, "Force push with lease")
	h.chooseMenuItem(t, "Force push with lease")
	if h.app.confirm == nil {
		t.Fatal("current branch menu did not ask for confirmation")
	}
}

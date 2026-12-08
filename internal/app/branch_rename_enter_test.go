//go:build uiport

package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Enter in the rename field renames the branch, as the Rename button beside it
// does; it used to do nothing.
func TestEnterInTheBranchRenameFieldRenamesTheBranch(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionBranches
	h.tester.Frame()
	h.settle(t)
	if err := h.tester.Click("Rename"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if err := h.tester.Click("New branch name"); err != nil {
		t.Fatal(err)
	}
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.Type("renamed-by-enter")
	h.tester.Key(0, ui.KeyEnter)
	h.tester.Frame()
	h.settle(t)
	found := false
	for _, call := range calls.all() {
		if len(call) > 7 && call[:7] == "rename:" && call[len(call)-len(">renamed-by-enter"):] == ">renamed-by-enter" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Enter did not rename the branch: calls=%v confirm=%v", calls.all(), h.app.confirm != nil)
	}
}

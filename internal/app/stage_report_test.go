package app

import "testing"

// git add can succeed and leave a file unstaged, as with two names that differ
// only in letter case. The fake session's status never changes, which is that.
func TestStageThatLeavesFilesUnstagedDoesNotReportSuccess(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.setWorkspaceTab(sectionChanges)
	h.tester.Frame()
	h.app.stageAllShown()
	h.waitFor(t, "the stage notice", func() bool { return h.tester.HasText("Not staged: 1 files") })
	if h.tester.HasText("Staged all changes") {
		t.Fatalf("a stage that left a file reported success, calls = %v", calls.calls)
	}
}

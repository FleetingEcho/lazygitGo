package app

import (
	"context"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// CheckMerge and MergeCheckFile make the fixture session able to check a
// merge: "feature" conflicts in two files, any other ref merges cleanly.
func (f fakeSession) CheckMerge(_ context.Context, base, compare string) (repository.MergeCheck, error) {
	if compare != "feature" {
		return repository.MergeCheck{Tree: strings.Repeat("a", 40), Clean: true}, nil
	}
	return repository.MergeCheck{Tree: strings.Repeat("b", 40), Conflicts: []repository.MergeConflict{
		{Path: "one.txt", Messages: []string{"CONFLICT (content): Merge conflict in one.txt"}},
		{Path: "dir/two.txt", Messages: []string{"CONFLICT (modify/delete): dir/two.txt deleted in feature"}},
	}}, nil
}

func (f fakeSession) MergeCheckFile(_ context.Context, _, path string) (string, error) {
	return "<<<<<<< ours\nleft of " + path + "\n=======\nright\n>>>>>>> theirs\n", nil
}

// The Conflicts tab checks a merge without changing anything, says so in a
// badge, lists the conflicted files and offers Merge now, which asks first
// which branch goes into which and how many files conflicted.
func TestCompareConflictsChecksAndMergesAfterConfirming(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.press(t, ui.KeyW)
	if err := h.tester.Click("Conflicts"); err != nil {
		t.Fatalf("no Conflicts tab: %v", err)
	}
	if h.app.compare.mode != compareModeConflicts {
		t.Fatal("clicking Conflicts did not change the mode")
	}
	h.app.compare.from, h.app.compare.to = "main", "feature"
	h.app.beginCompare()
	h.waitFor(t, "the conflict check", func() bool { return len(h.app.compare.conflicts.check.Conflicts) == 2 })
	h.refresh()
	h.waitFor(t, "the conflicted file's text", func() bool { return h.app.compare.conflicts.text != "" })
	h.refresh()
	for _, want := range []string{"Read-only", "2 files would conflict merging feature into main", "one.txt", "dir/two.txt", "<<<<<<< ours"} {
		if !h.tester.HasText(want) {
			t.Errorf("the Conflicts view does not show %q: %q", want, h.texts())
		}
	}
	if calls.hasPrefix("merge:") {
		t.Fatal("checking for conflicts merged")
	}

	if err := h.tester.Click("Merge now"); err != nil {
		t.Fatalf("no Merge now button: %v", err)
	}
	h.refresh()
	if h.app.confirm == nil {
		t.Fatal("Merge now did not ask first")
	}
	if got := h.app.confirm.message; got != "Merge feature into main?" {
		t.Errorf("the question is %q", got)
	}
	if !strings.Contains(h.app.confirm.detail, "2 files") {
		t.Errorf("the confirmation does not say how many files conflicted: %q", h.app.confirm.detail)
	}
	if flow := h.app.confirm.flow; flow == nil || flow.source != "feature" || flow.target != "main" {
		t.Errorf("the confirmation does not read \"Merging feature into main\": %+v", flow)
	}
	if calls.hasPrefix("merge:") {
		t.Fatal("the merge ran before it was confirmed")
	}
	h.app.acceptConfirm()
	h.waitFor(t, "the merge", func() bool { return calls.hasPrefix("merge:feature") })
}

// A merge lands in the checked-out branch, so a check of another branch offers
// no Merge now.
func TestCompareConflictsMergeNowNeedsTheCheckedOutBranch(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.KeyW)
	h.app.compare.mode = compareModeConflicts
	h.app.compare.from, h.app.compare.to = "feature", "main"
	h.app.beginCompare()
	h.waitFor(t, "the conflict check", func() bool { return !h.app.compare.filesLoading })
	h.refresh()
	if h.app.mergeTargetIsCheckedOut() {
		t.Fatal("feature is not the checked-out branch")
	}
	if !h.tester.HasText("No conflicts: main merges into feature cleanly") {
		t.Fatalf("the clean result is not shown: %q", h.texts())
	}
	h.app.confirmMergeChecked()
	if h.app.confirm != nil {
		t.Fatal("a merge into a branch that is not checked out was offered")
	}
}

// Fetch and compare again brings the remote refs up to date, then reads the
// applied comparison once more, so a check is made against what the remote
// has now and not what it had at the last fetch.
func TestCompareFetchAndCompareAgain(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.press(t, ui.KeyW)
	h.app.compare.mode = compareModeConflicts
	h.app.compare.from, h.app.compare.to = "main", "origin/feature/menus"
	h.app.beginCompare()
	h.waitFor(t, "the first check", func() bool { return !h.app.compare.filesLoading && h.app.compare.appliedFrom != "" })
	h.refresh()
	token := h.app.compare.token
	if err := h.tester.Click("Fetch and compare again"); err != nil {
		t.Fatalf("no fetch button: %v", err)
	}
	h.waitFor(t, "the fetch", func() bool { return calls.hasPrefix("fetch") })
	h.waitFor(t, "the comparison again", func() bool { return h.app.compare.token > token && !h.app.compare.filesLoading })
}

// The Tags page has a Fetch tags button that downloads every tag at once.
func TestTagsPageFetchTagsButton(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.setWorkspaceTab(sectionTags)
	h.refresh()
	if err := h.tester.Click("Fetch tags"); err != nil {
		t.Fatalf("no Fetch tags button: %v", err)
	}
	h.waitFor(t, "the tag fetch", func() bool { return calls.hasPrefix("fetch-tags") })
}

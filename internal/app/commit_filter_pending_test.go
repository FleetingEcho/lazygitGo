//go:build uiport

// Tests of commit_filter_test.go that wait for views not ported yet.

package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGraphFilterCanIncludeInternalRecoveryRefs(t *testing.T) {
	a := newApp(fakeOpener{})
	a.filterTarget = sectionGraph
	draft := repository.CommitFilter{}
	tt := ui.NewTester(func() { a.commitFilterBody(&draft) }, 600, 820)
	tt.Frame()
	if !tt.HasText("Include internal recovery refs") {
		t.Fatal("the Graph filter has no internal-ref option")
	}
	info, found := tt.Find("About internal recovery refs")
	if !found {
		t.Fatal("the internal-ref option has no information button")
	}
	tooltip := "Off: show only normal branch, tag, remote and HEAD history. On: also show private refs/lazygitgo recovery and safety commits; the graph becomes denser and may load more slowly."
	tt.MoveTo(ui.Point{X: info.X + info.W/2, Y: info.Y + info.H/2})
	tt.Advance(650 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(tooltip) {
		t.Fatalf("the internal-ref information button did not explain on/off behavior: %q", tt.Texts())
	}
	if err := tt.Click("Include internal recovery refs"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !draft.IncludeInternalRefs || !commitFilterNarrows(draft) {
		t.Fatalf("internal refs did not shape the filter: %+v", draft)
	}
	withoutInternal := draft
	withoutInternal.IncludeInternalRefs = false
	if commitFiltersEqual(draft, withoutInternal) {
		t.Fatal("filter equality ignored internal refs")
	}
	if summary := commitFilterSummary(draft); !strings.Contains(summary, "Internal recovery refs") {
		t.Fatalf("filter summary = %q, want internal refs", summary)
	}

	draft.Branch = "main"
	tt.Frame()
	if draft.IncludeInternalRefs {
		t.Fatal("choosing a branch left internal refs selected")
	}
	if _, found := tt.AccessByRole(ui.RoleCheckBox, "Include internal recovery refs"); found {
		t.Fatal("branch-scoped filter still shows the internal refs checkbox")
	}
	if _, found := tt.Find("About internal recovery refs"); found {
		t.Fatal("branch-scoped filter still shows the internal refs information button")
	}
	if normalized := normalizeCommitFilter(draft); normalized.IncludeInternalRefs {
		t.Fatalf("branch-scoped filter kept internal refs: %+v", normalized)
	}
}

// A branch's commit list has the same filter, without a branch choice: the
// branch is already the one on screen.
func TestBranchCommitsFilterHasNoBranchChoice(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key5)
	h.settle(t)
	// The Branches page has two filter buttons: the list's own, which filters
	// branches, and the commit list's. Open the commit list's.
	h.app.openCommitFilter(sectionBranches)
	h.tester.Frame()
	if slices.Contains(h.texts(), "All branches") {
		t.Fatalf("the branch commit filter offers a branch choice: %q", h.texts())
	}
	if !slices.Contains(h.texts(), "Author") {
		t.Fatalf("the branch commit filter has no author field: %q", h.texts())
	}
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message search: %v", err)
	}
	h.tester.Type("Initial")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the branch filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the filtered branch commits", func() bool {
		return !h.app.branchCommitsLoading && len(h.app.branchCommits) == 1
	})
	h.tester.Frame()
	if !h.app.branchFilterActive() {
		t.Fatalf("the branch filter was not applied: %#v", h.app.branchFilter)
	}
	if got := h.app.branchCommits[0].Subject; got != "Initial commit" {
		t.Fatalf("the branch's filtered commits start with %q, want Initial commit", got)
	}

	h.app.openCommitFilter(sectionBranches)
	h.tester.Frame()
	if err := h.tester.Click("Clear filters"); err != nil {
		t.Fatalf("clear the branch filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the branch's whole history", func() bool {
		return !h.app.branchCommitsLoading && len(h.app.branchCommits) == 2
	})
	if h.app.branchFilterActive() {
		t.Fatalf("Clear left the branch filter applied: %#v", h.app.branchFilter)
	}
}

// The dialog keeps one height while the authors are read as it opens, and when
// they arrive or fail: the status line it shows for that has a place of its own.
func TestCommitFilterDialogHeightDoesNotJump(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key4)
	h.app.openCommitFilter(sectionGraph)
	height := func() float32 {
		t.Helper()
		h.tester.Frame()
		panel, ok := h.tester.AccessByRole(ui.RoleDialog, "Filter commits")
		if !ok {
			t.Fatalf("no filter dialog: %q", h.texts())
		}
		return panel.Bounds.H
	}
	h.app.authorsLoading, h.app.authorsError = false, ""
	idle := height()
	h.app.authorsLoading = true
	loading := height()
	h.app.authorsLoading, h.app.authorsError = false, "git failed"
	failed := height()
	if loading != idle || failed != idle {
		t.Fatalf("dialog height changes with the status line: idle=%v loading=%v failed=%v", idle, loading, failed)
	}
}

// While the authors are read, the Author selector says so when it opens; the
// dialog has no status line of its own for it.
func TestAuthorSelectorShowsLoadingWhileAuthorsAreRead(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key4)
	h.app.openCommitFilter(sectionGraph)
	h.app.authorsLoading, h.app.authors = true, nil
	h.tester.Frame()
	if h.tester.HasText("Reading authors…") {
		t.Fatal("the dialog still has a Reading authors line")
	}
	if err := h.tester.Click("Filter by author"); err != nil {
		t.Fatalf("open the author selector: %v", err)
	}
	h.tester.Frame()
	if !h.tester.HasText("Loading…") {
		t.Fatalf("the author selector shows no loading state: %q", h.texts())
	}
}

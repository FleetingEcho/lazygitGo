//go:build uiport

// Tests of commit_filter_test.go that wait for views not ported yet.

package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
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

// The History list's filter icon opens a modal that narrows the list through
// Git. The list opens on the branch checked out, and the Graph keeps its own
// filter while History is narrowed.
func TestHistoryFilterNarrowsTheCommitList(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key3)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the commit filter: %v", err)
	}
	h.tester.Frame()
	for _, want := range []string{"Filter commits", "Message or hash", "Author", "Branch", "Filter by branch"} {
		if !slices.Contains(h.texts(), want) {
			t.Fatalf("the filter modal is missing %q: %q", want, h.texts())
		}
	}
	// The page opens on the branch checked out, so its filter reads that
	// branch from the start rather than every branch.
	if got := h.app.historyFilter.applied.Branch; got != "main" {
		t.Fatalf("the filter reads %q, want the branch checked out", got)
	}
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message search: %v", err)
	}
	h.tester.Type("Initial")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the filtered history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) == 1
	})
	h.tester.Frame()
	if h.app.filterOpen {
		t.Fatal("the filter modal stayed open after Search")
	}
	if !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("the filtered history does not show the match: %q", h.texts())
	}
	if slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("the filtered history still shows a commit the filter left out: %q", h.texts())
	}

	// The Graph keeps its own filter, so narrowing History must not hide a
	// lane there.
	h.press(t, ui.Key4)
	if !slices.Contains(h.texts(), "Second commit") || !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("the Graph lost commits when History was filtered: %q", h.texts())
	}

	// Clear puts every commit back, still from the same filter modal.
	h.press(t, ui.Key3)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("reopen the commit filter: %v", err)
	}
	h.tester.Frame()
	if err := h.tester.Click("Clear filters"); err != nil {
		t.Fatalf("clear the filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	if h.app.historyFilter.narrows() {
		t.Fatalf("Clear left the filter applied: %#v", h.app.historyFilter.applied)
	}
	if !slices.Contains(h.texts(), "Second commit") || !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("clearing the filter did not show every commit: %q", h.texts())
	}
}

// The Graph gives its branch filter the same second line as History.
func TestGraphFilterBranchUsesTheSecondHeaderLine(t *testing.T) {
	a := newApp(fakeOpener{})
	a.workspaceTab = sectionGraph
	a.graphFilter.applied = repository.CommitFilter{Branch: "feature/example-branch"}
	tt := ui.NewTester(a.graphView, 600, 240)
	tt.Frame()
	title, found := tt.Find("Commit graph")
	if !found {
		t.Fatal("the graph title is missing")
	}
	branch, found := tt.Find("feature/example-branch")
	if !found {
		t.Fatal("the graph's branch filter is missing")
	}
	if branch.Y < title.Y+title.H {
		t.Fatalf("the branch begins at y=%.0f, within the title row ending at y=%.0f", branch.Y, title.Y+title.H)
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

// The Graph has the same filter as History and keeps its own: narrowing the
// graph leaves History whole, and the graph stays narrowed until cleared.
func TestGraphFilterNarrowsTheGraph(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key4)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the graph filter: %v", err)
	}
	h.tester.Frame()
	if !slices.Contains(h.texts(), "Narrow the graph by message, hash, author and branch.") {
		t.Fatalf("the graph filter does not name the graph: %q", h.texts())
	}
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message search: %v", err)
	}
	h.tester.Type("Initial")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the graph filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the filtered graph", func() bool {
		return !h.app.graphFilter.loading && len(h.app.graphFilter.matches) == 1
	})
	h.tester.Frame()
	if !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("the filtered graph does not show the match: %q", h.texts())
	}
	if slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("the filtered graph still shows a commit the filter left out: %q", h.texts())
	}

	// History is a different list, so nothing of the graph's narrowing
	// reaches it. It still holds only its own default, the branch checked
	// out.
	h.press(t, ui.Key3)
	got := h.app.historyFilter.applied
	if got.Query != "" || got.Author != "" || got.Branch != "main" {
		t.Fatalf("the graph filter reached History: %#v", got)
	}
	if !slices.Contains(h.texts(), "Second commit") || !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("History lost commits when the Graph was filtered: %q", h.texts())
	}

	// The graph keeps its own filter across a visit to History.
	h.press(t, ui.Key4)
	if !h.app.graphFilter.narrows() {
		t.Fatal("the graph lost its filter on the way back")
	}
	if slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("the graph forgot its filter: %q", h.texts())
	}
}

// Clearing the graph's filter leaves History's alone: each page's empty
// state acts on the list that is empty.
func TestGraphEmptyFilterClearsOnlyTheGraph(t *testing.T) {
	h := menuTestApp(t)

	// Narrow History to one commit.
	h.press(t, ui.Key3)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the History filter: %v", err)
	}
	h.tester.Frame()
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message search: %v", err)
	}
	h.tester.Type("Initial")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the History filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the filtered History", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) == 1
	})

	// A graph filter with no matches shows the empty state.
	h.press(t, ui.Key4)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the graph filter: %v", err)
	}
	h.tester.Frame()
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message search: %v", err)
	}
	h.tester.Type("nothing matches this")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the graph filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the empty graph", func() bool {
		return !h.app.graphFilter.loading && len(h.app.graphFilter.matches) == 0
	})
	h.tester.Frame()
	if !slices.Contains(h.texts(), "No commits match the filter.") {
		t.Fatalf("the empty graph explains nothing: %q", h.texts())
	}

	if err := h.tester.Click("Clear filters"); err != nil {
		t.Fatalf("clear the graph filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	// A cleared Graph goes back to following the branch checked out; All
	// branches is a choice made in the filter's branch field.
	if want := (repository.CommitFilter{Branch: "main"}); h.app.graphFilter.applied != want {
		t.Fatalf("Clear left the graph filter %#v, want it following the checked-out branch", h.app.graphFilter.applied)
	}
	if slices.Contains(h.texts(), "No commits match the filter.") {
		t.Fatalf("the graph stayed empty after clearing: %q", h.texts())
	}

	// History's filter is untouched by the graph's empty state.
	h.press(t, ui.Key3)
	if !h.app.historyFilter.narrows() {
		t.Fatal("clearing the graph filter cleared History's too")
	}
	if slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("History forgot its own filter: %q", h.texts())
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

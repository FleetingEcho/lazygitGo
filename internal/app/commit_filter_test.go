package app

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type commitFilterOrderSession struct {
	fakeSession
	filters chan repository.CommitFilter
}

func (s commitFilterOrderSession) SearchCommits(_ context.Context, filter repository.CommitFilter) ([]repository.Commit, error) {
	s.filters <- filter
	return nil, nil
}

func TestGraphCommitQueriesRequestTopologicalOrder(t *testing.T) {
	for _, test := range []struct {
		name            string
		targets         []int
		includeInternal bool
		wantTopological bool
		wantInternal    bool
	}{
		{name: "graph", targets: []int{sectionGraph}, wantTopological: true},
		{name: "graph internal refs", targets: []int{sectionGraph}, includeInternal: true, wantTopological: true, wantInternal: true},
		{name: "history strips internal refs", targets: []int{sectionHistory}, includeInternal: true},
		{name: "shared history and graph", targets: []int{sectionHistory, sectionGraph}, includeInternal: true, wantTopological: true, wantInternal: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			filters := make(chan repository.CommitFilter, 1)
			a := newApp(fakeOpener{})
			a.session = commitFilterOrderSession{filters: filters}
			a.updateChanged = func(fn func() bool) { fn() }
			query := a.commitQueryFor(test.targets[0])
			query.limit = repository.SnapshotCommitLimit
			query.applied.IncludeInternalRefs = test.includeInternal
			a.runCommitFilterQueries("", true, test.targets...)
			select {
			case filter := <-filters:
				if filter.Topological != test.wantTopological || filter.IncludeInternalRefs != test.wantInternal {
					t.Fatalf("query order/scope = %+v, want topological=%v internal=%v",
						filter, test.wantTopological, test.wantInternal)
				}
			case <-time.After(time.Second):
				t.Fatal("commit query was not sent")
			}
		})
	}
}

func TestCommitFilterTimeRangeDefaultsAndUpdatesState(t *testing.T) {
	a := newApp(fakeOpener{})
	a.filterTarget = sectionHistory
	draft := repository.CommitFilter{}
	tt := ui.NewTester(func() { a.commitFilterBody(&draft) }, 600, 700)
	tt.Frame()
	if !draft.Since.IsZero() || !draft.Until.IsZero() || commitFilterNarrows(draft) {
		t.Fatalf("a new filter has a time window: %+v", draft)
	}
	if err := tt.Click("Set From time"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if draft.Since.IsZero() || draft.Since.Second() != 0 || !commitFilterNarrows(draft) {
		t.Fatalf("opening the start did not set a minute and narrow the draft: %+v", draft)
	}
	if !tt.HasText("To") || !tt.HasText("Any time") {
		t.Fatal("the end of the window should stay open")
	}
	draft.Until = draft.Since.Add(2 * time.Hour)
	tt.Frame()
	withoutUntil := draft
	withoutUntil.Until = time.Time{}
	if commitFiltersEqual(draft, withoutUntil) {
		t.Fatal("filter equality ignored the end time")
	}
	if summary := commitFilterSummary(draft); !strings.Contains(summary, "→") {
		t.Fatalf("window summary = %q, want from → to", summary)
	}
	if err := tt.Click("Clear From time"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !draft.Since.IsZero() || draft.Until.IsZero() {
		t.Fatalf("clearing the start changed the wrong end: %+v", draft)
	}
	a.branchFilter = draft
	before := a.branchCommitsKey("main")
	a.branchFilter.Until = a.branchFilter.Until.Add(time.Hour)
	if after := a.branchCommitsKey("main"); after == before {
		t.Fatal("changing time did not invalidate the branch commit read")
	}
}

// Long branch names belong below the title rather than competing with its
// count and compact controls for room on the first line.
func TestHistoryFilterBranchUsesTheSecondHeaderLine(t *testing.T) {
	a := newApp(fakeOpener{})
	a.historyFilter.applied = repository.CommitFilter{Branch: "feature/example-branch"}
	tt := ui.NewTester(a.historyListHeader, 420, 100)
	tt.Frame()
	title, found := tt.Find("Commits")
	if !found {
		t.Fatal("the commit-list title is missing")
	}
	branch, found := tt.Find("feature/example-branch")
	if !found {
		t.Fatal("the branch filter is missing")
	}
	if branch.Y < title.Y+title.H {
		t.Fatalf("the branch begins at y=%.0f, within the title row ending at y=%.0f", branch.Y, title.Y+title.H)
	}
}

// The same query field finds the abbreviated hash shown in the commit list.
func TestHistoryFilterFindsACommitByHash(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key3)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the commit filter: %v", err)
	}
	h.tester.Frame()
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message or hash search: %v", err)
	}
	h.tester.Type("c1c1c1c")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the hash filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the hash-filtered history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) == 1
	})
	if got := h.app.historyFilter.matches[0].Hash; got != "c1c1c1c1" {
		t.Fatalf("the hash filter selected %q, want c1c1c1c1", got)
	}
	h.tester.Frame()
	if !slices.Contains(h.texts(), "Initial commit") || slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("the hash filter shows the wrong history: %q", h.texts())
	}
}

// checkOut moves the snapshot to another branch, as an action that checks a
// branch out does once its read lands.
func checkOut(h *harness, name string) {
	for i := range h.app.snapshot.Branches {
		branch := &h.app.snapshot.Branches[i]
		branch.Head = branch.Name == name && !branch.DetachedHead
	}
	h.tester.Frame()
}

// Both commit pages open on the branch checked out rather than on the whole
// repository, so History reads what the Branches page shows for the branch
// that is out. Each page holds its own default.
func TestCommitPagesOpenOnTheBranchCheckedOut(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key3)
	h.waitFor(t, "the branch's history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) > 0
	})
	if got := h.app.historyFilter.applied.Branch; got != "main" {
		t.Fatalf("History reads %q, want the branch checked out", got)
	}
	h.press(t, ui.Key4)
	h.waitFor(t, "the graph's history", func() bool {
		return !h.app.graphFilter.loading && len(h.app.graphFilter.matches) > 0
	})
	if got := h.app.graphFilter.applied.Branch; got != "main" {
		t.Fatalf("the Graph reads %q, want the branch checked out", got)
	}
}

// The default follows a checkout: History names the branch that is out, not
// the one that was when the page first opened.
func TestTheDefaultFilterFollowsACheckout(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key3)
	h.waitFor(t, "the branch's history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) > 0
	})
	checkOut(h, "feature")
	h.waitFor(t, "the new branch's history", func() bool {
		return h.app.historyFilter.applied.Branch == "feature" && !h.app.historyFilter.loading
	})
}

// Clearing the filter hands the list back: the branch default is the user's
// to remove and stays removed, even across a checkout.
func TestAClearedFilterStaysCleared(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key3)
	h.waitFor(t, "the branch's history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) > 0
	})
	if err := h.tester.Click("Clear all filters"); err != nil {
		t.Fatalf("clear the filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	if h.app.historyFilter.narrows() {
		t.Fatalf("Clear left the filter applied: %#v", h.app.historyFilter.applied)
	}
	checkOut(h, "feature")
	h.tester.Frame()
	h.settle(t)
	if h.app.historyFilter.narrows() {
		t.Fatalf("the branch default came back after a checkout: %#v", h.app.historyFilter.applied)
	}
}

// The filter button takes the accent while a filter narrows the list and
// gives it back when the list is whole, so the reason a list is short sits
// on screen and not behind a click.
func TestTheFilterButtonTakesTheAccentWhileFiltered(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key3)
	h.waitFor(t, "the branch's history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) > 0
	})
	// Park the pointer on the window's corner before every ink read: a
	// click leaves it where the clear button was, and the button that moves
	// into that seat would sample as hovered.
	h.tester.MoveTo(ui.Point{X: 2, Y: 2})
	narrowed := buttonInk(t, h.tester, "Filter commits", 0.5, 0.5)
	narrowedFill := buttonInk(t, h.tester, "Filter commits", 0.25, 0.25)

	if err := h.tester.Click("Clear all filters"); err != nil {
		t.Fatalf("clear the filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.tester.MoveTo(ui.Point{X: 2, Y: 2})
	whole := buttonInk(t, h.tester, "Filter commits", 0.5, 0.5)
	wholeFill := buttonInk(t, h.tester, "Filter commits", 0.25, 0.25)

	if narrowed == whole {
		t.Fatalf("the filter button's glyph draws the same ink (%v) with and without a filter", narrowed)
	}
	if narrowedFill == wholeFill {
		t.Fatalf("the filter button's face draws the same ink (%v) with and without a filter", narrowedFill)
	}
}

// buttonInk is the colour the frame draws at fx,fy of a button's box, so a
// glyph (½,½) and the face beside it (¼,¼) both read what the button wears.
func buttonInk(t *testing.T, tt *ui.Tester, label string, fx, fy float32) color.RGBA {
	t.Helper()
	tt.Frame()
	rect, ok := tt.Find(label)
	if !ok {
		t.Fatalf("the frame draws no %q", label)
	}
	img := tt.Image()
	x, y := int(rect.X+rect.W*fx), int(rect.Y+rect.H*fy)
	if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
		t.Fatalf("%q sits off the frame at %d,%d", label, x, y)
	}
	return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
}

// A repository can have more authors than fit in the window, so the author
// popup scrolls rather than running off the top of the page where its lower
// rows could not be reached.
func TestCommitFilterAuthorListScrolls(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key3)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the commit filter: %v", err)
	}
	h.settle(t)

	// Stand in for a long history: the modal reads the repository's authors
	// when it opens, and 40 do not fit under one field.
	authors := make([]string, 0, 40)
	for i := range 40 {
		authors = append(authors, fmt.Sprintf("Author %02d", i))
	}
	h.app.authors = authors
	h.app.authorsLoading = false
	h.tester.Frame()

	if err := h.tester.Click("Filter by author"); err != nil {
		t.Fatalf("open the author list: %v", err)
	}
	h.tester.Frame()
	first, ok := h.tester.Find("Author 00")
	if !ok {
		t.Fatalf("the author list does not show its first author: %q", h.texts())
	}
	if !slices.Contains(h.texts(), "Author 39") {
		t.Fatalf("the author list does not build its last author: %q", h.texts())
	}
	// Scroll over the popup itself, as the wheel does, and watch the
	// first row move: rows below the panel are culled and sized later.
	// Move first, so the pointer's highlight settles before the wheel.
	x, y := first.X+first.W/2, first.Y+first.H/2
	h.tester.MoveTo(ui.Point{X: x, Y: y})
	h.tester.Frame()
	h.tester.Scroll(ui.Point{X: x, Y: y}, 0, 300)
	h.tester.Frame()
	scrolled, ok := h.tester.Find("Author 00")
	if !ok {
		t.Fatalf("the author list lost its first author while scrolling")
	}
	if scrolled.Y >= first.Y {
		t.Fatalf("the author list did not scroll: its first row stayed at y=%v", scrolled.Y)
	}
}

// The list header carries a small clear button beside the filter whenever a
// filter narrows the list, so every field can be dropped without reopening
// the modal. The branch the list opens on is a filter like any other, so the
// button is there from the start to drop that default with the rest.
func TestCommitHeaderClearsEveryFilter(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key3)
	if !h.tester.HasText("Clear all filters") {
		t.Fatalf("the header has no clear button beside the default filter: %q", h.texts())
	}
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the commit filter: %v", err)
	}
	h.tester.Frame()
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
	if !h.tester.HasText("Clear all filters") {
		t.Fatalf("the header has no clear button while filtered: %q", h.texts())
	}
	if err := h.tester.Click("Clear all filters"); err != nil {
		t.Fatalf("clear the filter from the header: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	if h.app.historyFilter.narrows() {
		t.Fatalf("the header clear left the filter applied: %#v", h.app.historyFilter.applied)
	}
	if !slices.Contains(h.texts(), "Second commit") || !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("the header clear did not restore every commit: %q", h.texts())
	}
}

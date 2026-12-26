package app

import (
	"image/color"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// recentTestDay is a noon, so that hours before it are the same day.
func recentTestDay(t *testing.T) time.Time {
	t.Helper()
	day := time.Now()
	day = time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.Local)
	previous := timeNow
	timeNow = func() int64 { return day.Unix() }
	t.Cleanup(func() { timeNow = previous })
	return day
}

func TestRecentGroups(t *testing.T) {
	now := time.Date(2026, 3, 10, 9, 0, 0, 0, time.Local)
	for _, test := range []struct {
		at     time.Time
		pinned bool
		want   string
	}{
		{at: now.Add(-9 * time.Hour), want: "today"},
		{at: now.Add(-9*time.Hour - time.Second), want: "week"},
		{at: now.Add(time.Hour), want: "today"},
		{at: time.Date(2026, 3, 4, 0, 0, 0, 0, time.Local), want: "week"},
		{at: time.Date(2026, 3, 3, 23, 59, 59, 0, time.Local), want: "earlier"},
		{at: time.Unix(0, 0), want: "earlier"},
		{at: time.Unix(0, 0), pinned: true, want: "pinned"},
	} {
		if got := recentGroup(recentRepository{LastOpened: test.at.Unix(), Pinned: test.pinned}, now); got != test.want {
			t.Errorf("%v pinned=%t is under %q, want %q", test.at, test.pinned, got, test.want)
		}
	}
}

// The compact view has a title over each group, which the arrows pass over and
// the list has room for; sorted by name, it has none.
func TestRecentCompactViewGroupsByTime(t *testing.T) {
	day := recentTestDay(t)
	ago := func(d time.Duration) int64 { return day.Add(-d).Unix() }
	week, today, old, pinned, more := nativePath("/work/week"), nativePath("/work/today"), nativePath("/work/old"), nativePath("/work/pinned"), nativePath("/work/more")
	// Out of order, as a history merged from two windows may be.
	a, tt, _ := recentTester(t,
		recentRepository{Path: old, LastOpened: ago(60 * 24 * time.Hour)},
		recentRepository{Path: week, LastOpened: ago(48 * time.Hour)},
		recentRepository{Path: today, LastOpened: ago(time.Hour)},
		recentRepository{Path: pinned, LastOpened: ago(90 * 24 * time.Hour), Pinned: true},
		recentRepository{Path: more, LastOpened: ago(time.Hour), InMore: true},
	)
	a.recentCompact, a.recentMoreOpen = true, true
	a.changed()
	tt.Frame()
	group := func(name string) recentHistoryKey { return recentHistoryKey{path: recentGroupPrefix + name} }
	key := func(path string) recentHistoryKey { return recentKey(path, false) }
	want := []recentHistoryKey{group("pinned"), key(pinned), group("today"), key(today), group("week"), key(week),
		group("earlier"), key(old), recentMoreKey, key(more)}
	if got := a.recentRowKeys(); !slices.Equal(got, want) {
		t.Fatalf("rows are %v, want %v", got, want)
	}
	for _, title := range []string{"Pinned", "Today", "This week", "Earlier"} {
		if !tt.HasExactText(title) {
			t.Errorf("no title %q: %q", title, tt.Texts())
		}
	}
	first, _ := tt.Find("Open " + pinned)
	last, ok := tt.Find("Open " + more)
	if list := a.homeListRect; !ok || first.H != recentCompactRowHeight || last.Y+last.H > list.Y+list.H {
		t.Fatalf("the list has no room for its rows and titles: first=%+v last=%+v list=%+v", first, last, list)
	}
	for _, path := range []string{pinned, today, week, old, more} {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
		if got := a.recentRepositories[a.selectedRecent].Path; got != path {
			t.Fatalf("Down chose %q, want %q", got, path)
		}
	}

	a.setRecentSort(true)
	a.changed()
	tt.Frame()
	if tt.HasExactText("Today") {
		t.Fatalf("the list sorted by name has groups: %q", tt.Texts())
	}
}

// The options beside the filter hold what the list's header used to.
func TestRecentListOptions(t *testing.T) {
	a, tt, _ := recentTester(t, recentRepository{Path: nativePath("/work/b"), LastOpened: 2}, recentRepository{Path: nativePath("/work/a"), LastOpened: 1})
	choose := func(item string) {
		t.Helper()
		if err := tt.Click("List options"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		var err error
		if tt.Menu() != nil {
			err = tt.ChooseMenuItem(item)
		} else {
			err = tt.Click(item)
		}
		if err != nil {
			t.Fatalf("%s: %v in %q", item, err, shownMenu(tt))
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	choose("Sort by name")
	if a.syncRecent(); !a.recentSortByName || a.visibleRecent[0] != 1 {
		t.Fatalf("not sorted by name: %v", a.visibleRecent)
	}
	choose("Reverse order")
	if a.syncRecent(); a.visibleRecent[0] != 0 {
		t.Fatalf("not reversed: %v", a.visibleRecent)
	}
	choose("Compact view")
	if row, ok := tt.Find("Open " + nativePath("/work/a")); !ok || row.H != recentCompactRowHeight {
		t.Fatalf("the row is not compact: %+v", row)
	}
	choose("Select multiple folders")
	if !a.recentMulti || !tt.HasText("0 selected") {
		t.Fatalf("no check boxes: %q", tt.Texts())
	}
	if err := tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	if a.recentMulti {
		t.Fatal("Done left the check boxes")
	}
}

// A repository's worktrees and its copy on a server share its color, unless a
// color was chosen.
func TestRecentColorFollowsRepository(t *testing.T) {
	want := recentColor(recentRepository{Path: nativePath("/work/project")})
	if got := recentColor(recentRepository{Path: "ssh://host/srv/project"}); got != want {
		t.Error("the remote copy has another color")
	}
	if got := recentColor(recentRepository{Path: nativePath("/work/fix"), Worktree: true, RepositoryPath: nativePath("/work/project")}); got != want {
		t.Error("the worktree has another color")
	}
	chosen, _ := parseCustomAccent("#123456")
	if got := recentColor(recentRepository{Path: nativePath("/work/project"), TabColor: "#123456"}); got != chosen {
		t.Error("the chosen color is not used")
	}
}

// The row a menu was opened from stays lit, with its buttons in place of its
// time, while the pointer is in the menu.
func TestRecentRowStaysLitUnderItsMenu(t *testing.T) {
	one, two := nativePath("/work/one"), nativePath("/work/two")
	_, tt, _ := recentTester(t, recentRepository{Path: one, LastOpened: 2}, recentRepository{Path: two, LastOpened: 1})
	row, _ := tt.Find("Open " + two)
	at := ui.Point{X: row.X + 4, Y: row.Y + row.H/2}
	face := func() color.Color {
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		img := tt.Image()
		scale := float32(img.Bounds().Dx()) / 1280
		return img.At(int(at.X*scale), int(at.Y*scale))
	}
	rest := face()
	tt.RightClickAt(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	tt.Frame()
	if len(shownMenu(tt)) == 0 {
		t.Fatal("a right click opened no menu")
	}
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	if face() == rest {
		t.Fatal("the row is not lit under its context menu")
	}
	tt.Key(0, ui.KeyEscape)
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	if len(shownMenu(tt)) != 0 {
		t.Fatal("Escape left the menu open")
	}
	if face() != rest {
		t.Fatal("the row is still lit with its menu closed")
	}
}

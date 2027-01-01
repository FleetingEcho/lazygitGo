package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFitTabs(t *testing.T) {
	tabs := []int{1, 2, 3, 4, 5, 6}
	width := func(int) (float32, float32) { return 32, 60 }
	const step = 32 + cardTabGap
	all := 6*step - cardTabGap
	more := iconButtonWidth + cardTabGap
	for _, test := range []struct {
		name               string
		room               float32
		chosen             int
		shown, named, more []int
	}{
		{"everything with its name", all + 360, 1, tabs, tabs, nil},
		{"the first ones with their names", all + 130, 5, tabs, []int{5, 1}, nil},
		{"only the chosen one named", all + 60, 5, tabs, []int{5}, nil},
		{"the last behind More", all + 59, 1, []int{1, 2, 3, 4, 5}, []int{1}, []int{6}},
		{"one more", all + 60 + more - 2*step - 0, 1, []int{1, 2, 3, 4}, []int{1}, []int{5, 6}},
		{"the chosen one stays", all + 60 + more - 2*step, 6, []int{1, 2, 3, 6}, []int{6}, []int{4, 5}},
		{"the name goes before the third tab", 3*step - cardTabGap + more, 2, []int{1, 2, 3}, nil, []int{4, 5, 6}},
		{"next to nothing", 40, 4, []int{4}, nil, []int{1, 2, 3, 5, 6}},
	} {
		got := fitTabs(test.room, tabs, test.chosen, false, width)
		if !slices.Equal(got.shown, test.shown) || !slices.Equal(got.named, test.named) || !slices.Equal(got.more, test.more) {
			t.Errorf("%s: %+v", test.name, got)
		}
	}
	// A More button that is there anyway takes its room from the start.
	if got := fitTabs(all+59+more, tabs, 1, true, width); !slices.Equal(got.more, []int{6}) {
		t.Errorf("with the button: %+v", got)
	}
	if got := fitTabs(all+60+more, tabs, 1, true, width); len(got.more) != 0 || !slices.Equal(got.named, []int{1}) {
		t.Errorf("with the button and room: %+v", got)
	}
}

// runFromPalette runs a command of the palette, which has to be on offer.
func runFromPalette(t *testing.T, s *shell, id commandID) {
	t.Helper()
	ctx := commandContext{Shell: s, App: s.activeApp()}
	for _, spec := range staticCommandSpecs() {
		if spec.ID == id {
			if state := spec.Resolve(ctx); !state.Visible || !state.Enabled {
				t.Fatalf("%s is not on offer: %+v", id, state)
			}
			spec.Run(ctx)
			return
		}
	}
	t.Fatalf("no command %s", id)
}

// The last tabs are behind More until the user says which, and each side has an
// order of its own.
func TestCardTabsArePlaced(t *testing.T) {
	names := func(set appSettings) (bar, more []string) {
		inBar, inMore := set.cardTabGroups()
		for _, section := range inBar {
			bar = append(bar, workspaceSectionIDs[section])
		}
		for _, section := range inMore {
			more = append(more, workspaceSectionIDs[section])
		}
		return bar, more
	}
	id := func(section int) string { return workspaceSectionIDs[section] }
	tags, reflog, compare, requests, issues := id(sectionTags), id(sectionReflog), id(sectionCompare), id(sectionPullRequests), id(sectionIssues)
	var set appSettings
	if bar, more := names(set); len(bar) != 6 || !slices.Equal(more, []string{tags, reflog, compare, requests, issues}) {
		t.Fatalf("at first %v and %v", bar, more)
	}
	set.placeCardTab(issues, tags, true)
	if _, more := names(set); !slices.Equal(more, []string{issues, tags, reflog, compare, requests}) {
		t.Errorf("sorted in More: %v", more)
	}
	set.placeCardTab(compare, id(sectionCode), false)
	if bar, more := names(set); bar[1] != compare || len(bar) != 7 || slices.Contains(more, compare) {
		t.Errorf("dragged out: %v and %v", bar, more)
	}
	set.placeCardTab(id(sectionChanges), "", true)
	if bar, more := names(set); bar[0] != compare || more[len(more)-1] != id(sectionChanges) {
		t.Errorf("put away: %v and %v", bar, more)
	}
	for _, section := range cardSections {
		set.placeCardTab(id(section), "", false)
	}
	// None behind More is a choice too, which the file keeps.
	data, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	var read appSettings
	if err := json.Unmarshal(data, &read); err != nil {
		t.Fatal(err)
	}
	if bar, more := names(read); len(more) != 0 || len(bar) != len(cardSections) {
		t.Errorf("read back: %v and %v", bar, more)
	}
	if data, _ := json.Marshal(appSettings{}); strings.Contains(string(data), "cardTabsMore") {
		t.Error("the settings have the tabs of More before any was chosen")
	}
}

// Tabs are dragged within the list behind More, out to the bar, and back in.
func TestTerminalsCardTabsAreDraggedThroughMore(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	tt.Resize(2200, 800)
	c.setOpen(true)
	wait("the card", a.cardFocused)
	settle := func() {
		for range 3 {
			redraw()
			tt.Frame()
		}
	}
	settle()
	if _, ok := tt.Find("Show Tags"); ok {
		t.Error("Tags is in the bar at first")
	}
	cardShot(t, tt, "card-more-closed")
	runFromPalette(t, s, "folder-panel/more-tabs")
	wait("the list", func() bool { _, ok := tt.Find("Reflog"); return ok })
	cardShot(t, tt, "card-more-list")
	drag := func(from, to string) {
		t.Helper()
		start, end := requireRect(t, tt, from).Center(), requireRect(t, tt, to).Center()
		tt.Press(start, 0)
		tt.MoveTo(ui.Point{X: start.X + 8, Y: start.Y})
		tt.MoveTo(end)
		cardShot(t, tt, "card-more-drag-"+from)
		tt.Release(end)
		settle()
	}
	drag("Issues", "Tags")
	if _, more := a.settings.cardTabGroups(); more[0] != sectionIssues || more[1] != sectionTags {
		t.Fatalf("sorted in More: %v", more)
	}
	if !c.more.Peek() {
		t.Error("the list closed as a tab was dropped in it")
	}
	drag("Reflog", "Show Editor")
	if bar, more := a.settings.cardTabGroups(); bar[1] != sectionReflog || slices.Contains(more, sectionReflog) {
		t.Fatalf("dragged out: %v and %v", bar, more)
	}
	requireRect(t, tt, "Show Reflog")
	cardShot(t, tt, "card-more-dragged-out")
	c.more.Set(false)
	settle()
	drag("Show Graph", "More tabs")
	if _, more := a.settings.cardTabGroups(); more[len(more)-1] != sectionGraph {
		t.Fatalf("put away: %v", more)
	}
	if _, ok := tt.Find("Show Graph"); ok {
		t.Error("the tab that was put away is still in the bar")
	}
	if a.workspaceTab != sectionChanges {
		t.Errorf("a drag turned the card to %d", a.workspaceTab)
	}
	// One from More is in the bar while it shows, and keeps its place.
	c.showMore()
	settle()
	if err := tt.Click("Graph"); err != nil {
		t.Fatal(err)
	}
	wait("the Graph", func() bool { return cardTabOf(a.workspaceTab) == sectionGraph })
	settle()
	if c.more.Peek() {
		t.Error("the list stayed open")
	}
	requireRect(t, tt, "Show Graph")
	saved := loadAppSettings(s.activeApp().pathUserData)
	if !slices.Equal(saved.CardTabsMore, a.settings.CardTabsMore) || len(saved.CardTabsMore) != 5 {
		t.Errorf("saved %v", saved.CardTabsMore)
	}
	// Its menu takes it out for good.
	if err := tt.RightClick("Show Graph"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Move to the bar"); err != nil {
		t.Fatal(err)
	}
	c.show(sectionChanges)
	settle()
	requireRect(t, tt, "Show Graph")
	offered := s.terminalPaletteSpecs()
	for _, id := range []string{"more-tabs", "arrange-tabs"} {
		if !slices.ContainsFunc(offered, func(spec commandSpec) bool { return spec.ID == commandID(terminalCommandPrefix+id) }) {
			t.Errorf("the palette of the terminals has no %s", id)
		}
	}
	runFromPalette(t, s, "folder-panel/arrange-tabs")
	wait("the settings", func() bool { return tt.HasText("Tabs of the folder panel") })
	settle()
	cardShot(t, tt, "card-more-settings")
}

// The card has the tags, the reflog and the comparison. As it gets narrower its
// tabs go behind the More button one by one, from which each can be chosen, and
// all buttons of the bar stay in it.
func TestTerminalsCardTabsGoBehindMore(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	c.setOpen(true)
	wait("the card", a.cardFocused)
	inBar := func() (shown int) {
		t.Helper()
		for range 3 {
			redraw()
			tt.Frame()
		}
		last, _ := tt.Find("Open in its own tab")
		right := float32(0)
		for _, section := range a.cardTabsShown() {
			at, ok := tt.Find("Show " + a.sectionLabel(section))
			if !ok {
				continue
			}
			shown++
			if at.X < right || at.X+at.W > last.X {
				t.Errorf("%s at %+v overlaps: after %.0f, before %.0f", a.sectionLabel(section), at, right, last.X)
			}
			right = at.X + at.W
		}
		more, ok := tt.Find("More tabs")
		if ok != (shown < len(a.cardTabsShown())) {
			t.Errorf("%d of %d tabs, More %v", shown, len(a.cardTabsShown()), ok)
		}
		if ok && (more.X < right || more.X+more.W > last.X) {
			t.Errorf("More is at %+v, after %.0f and before %.0f", more, right, last.X)
		}
		return shown
	}
	before := len(cardSections)
	steps := 0
	for width := 1700; width >= 900; width -= 20 {
		tt.Resize(float32(width), 800)
		now := inBar()
		// The chosen tab's name makes way before the third tab, for one more.
		chosen, _ := tt.Find("Show Changes")
		if now > before && (chosen.W > 60 || now > before+1) {
			t.Errorf("%d tabs at %d, %d in a wider window", now, width, before)
		}
		if now < before {
			steps++
		}
		before = now
		if width == 1700 || width == 1280 || width == 1000 {
			cardShot(t, tt, "card-more-"+strconvCount(width))
		}
	}
	if steps < 4 {
		t.Errorf("the tabs went in %d steps", steps)
	}
	tt.Resize(1280, 800)
	inBar()
	if err := tt.Click("More tabs"); err != nil {
		t.Fatal(err)
	}
	wait("the menu", func() bool { return tt.HasText("Compare refs") })
	cardShot(t, tt, "card-more-menu")
	if err := tt.Click("Compare refs"); err != nil {
		t.Fatal(err)
	}
	wait("the comparison", func() bool { return a.workspaceTab == sectionCompare && a.onCard == c })
	inBar()
	if _, ok := tt.Find("Show Compare refs"); !ok {
		t.Error("the chosen tab is not in the bar")
	}
	cardShot(t, tt, "card-compare")
	for _, section := range []int{sectionTags, sectionReflog} {
		c.show(section)
		wait(a.sectionLabel(section), func() bool { return a.workspaceTab == section && a.onCard == c })
		inBar()
		cardShot(t, tt, "card-"+workspaceSectionIDs[section])
	}
	if a.compareListWidth() != &c.listW || a.sideListWidth() != &c.listW {
		t.Error("the lists in the card have the width of the page's")
	}
	tt.Key(0, ui.KeyEscape)
}

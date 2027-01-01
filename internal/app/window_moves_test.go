package app

import (
	"path/filepath"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// besideSeam makes the windows a test opens without native ones.
func besideSeam(first *shell, opened *[]*shell) {
	first.openBeside = func(near *shell, slot int) *shell {
		if slot < 0 {
			slot = near.freeWindowSlot()
		}
		w := newShellIn(near.sharedState)
		w.windowSlot = slot
		*opened = append(*opened, w)
		return w
	}
}

func TestATabGetsAWindowOfItsOwn(t *testing.T) {
	w := newTwoWindows(t)
	w.second.windowSlot = 1
	var opened []*shell
	besideSeam(w.first, &opened)
	moved := w.first.tabs[1]
	w.first.moveToNewWindow(moved)
	if len(opened) != 1 || len(opened[0].tabs) != 1 || opened[0].activeTab() != moved || !opened[0].isFront() || opened[0].windowSlot != 2 {
		t.Fatalf("opened %d windows", len(opened))
	}

	// Alone in its window it stays.
	opened[0].moveToNewWindow(moved)
	if len(opened) != 1 || opened[0].indexOf(moved) != 0 {
		t.Fatal("a tab that cannot leave got a window")
	}
}

func TestHomeGetsAWindowOfItsOwn(t *testing.T) {
	w := newTwoWindows(t)
	w.second.windowSlot = 1
	var opened []*shell
	besideSeam(w.first, &opened)
	home := w.first.tabs[0]
	if err := w.firstUI.RightClick("Home"); err != nil {
		t.Fatal(err)
	}
	w.settle()
	if w.firstUI.HasText("Move tab to window") {
		t.Error("the menu offers another window, which has a Home")
	}
	if err := w.firstUI.Click("Move tab to new window"); err != nil {
		t.Fatal(err)
	}
	w.settle()
	if len(opened) != 1 || opened[0].activeTab() != home || !opened[0].isFront() || w.first.indexOf(home) >= 0 || len(w.first.tabs) != 2 {
		t.Fatalf("opened %d windows, the first has %q", len(opened), w.first.tabTitles())
	}
	// The first makes itself another as it is asked for one.
	w.first.showHome()
	if len(w.first.tabs) != 3 || !w.first.activeTab().isHome() || w.first.activeTab() == home {
		t.Fatalf("the first window has %q", w.first.tabTitles())
	}
}

func TestTheTabMenuMovesATabToAnotherWindow(t *testing.T) {
	w := newTwoWindows(t)
	tt := w.firstUI
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		w.settle()
	}
	moved := w.first.tabs[1]
	if err := tt.RightClick("one"); err != nil {
		t.Fatal(err)
	}
	w.settle()
	click("Move tab to window")
	click("Home")
	if w.second.indexOf(moved) != 1 || w.second.activeTab() != moved || !w.second.isFront() || w.first.indexOf(moved) >= 0 {
		t.Fatalf("first %q, second %q", w.first.tabTitles(), w.second.tabTitles())
	}
	if name := w.second.windowName(); name != "one and 1 more" {
		t.Fatalf("the window is called %q", name)
	}
}

func TestThePaletteMovesTheTabToTheNextWindow(t *testing.T) {
	w := newTwoWindows(t)
	state := func(id commandID) commandState {
		for _, spec := range staticCommandSpecs() {
			if spec.ID == id {
				return spec.Resolve(commandContext{Shell: w.first, App: w.first.activeApp()})
			}
		}
		t.Fatalf("no command %s", id)
		return commandState{}
	}
	if !state("tabs/new-window").Enabled || !state("tabs/next-window").Enabled {
		t.Fatal("a repository's tab cannot move")
	}
	w.first.activate(0)
	if state("tabs/next-window").Enabled || !state("tabs/new-window").Enabled {
		t.Fatal("the picker goes to a new window, and to no other")
	}
}

func TestEachWindowComesBackWithItsTabs(t *testing.T) {
	dir := quietTempDir(t)
	folder := func(name string) string {
		path := filepath.Join(t.TempDir(), name)
		runGitIn(t, t.TempDir(), "init", path)
		return path
	}
	one, two, three := folder("one"), folder("two"), folder("three")
	start := func() (*shell, updateQueue, *[]*shell) {
		s := newShell(repository.Opener{})
		s.pathUserData = dir
		s.settings.RestoreWorkspace = true
		opened := &[]*shell{}
		besideSeam(s, opened)
		q := queueUpdates(s)
		plain := s.openBeside
		s.openBeside = func(near *shell, slot int) *shell {
			w := plain(near, slot)
			w.update = s.update
			return w
		}
		return s, q, opened
	}
	s, q, _ := start()
	s.tabs = []*tab{s.newTab(one), s.newTab(two)}
	s.active = 1
	other := s.openBeside(s, -1)
	other.tabs = []*tab{other.newTab(three)}
	other.used()
	for _, page := range s.allTabs() {
		page.app.beginOpenWithPolicy(openAllowPlainEditor)
	}
	settleUpdates(t, q)
	s.persistTabs()
	s.quitReady = true
	s.tabs = nil
	s.persistTabs() // as the first window has closed
	settleUpdates(t, q)

	s, q, opened := start()
	s.persistTabs() // as a frame drawn before the tabs are read
	if !s.restoreTabs() {
		t.Fatal("nothing came back")
	}
	if len(*opened) != 1 {
		t.Fatalf("%d more windows came back", len(*opened))
	}
	back := (*opened)[0]
	if len(s.tabs) != 2 || s.active != 1 || len(back.tabs) != 1 || back.windowSlot != 1 || !back.isFront() || !back.awaited {
		t.Fatalf("first %q at %d, second %q", s.tabTitles(), s.active, back.tabTitles())
	}
	if back.tabs[0].app.shell() != back {
		t.Fatal("a tab that came back is in the wrong window")
	}
	settleUpdates(t, q)
	back.shutdown()
	s.shutdown()
	settleUpdates(t, q)
}

func TestWindowsShareThePaletteHistory(t *testing.T) {
	w := newTwoWindows(t)
	a := w.first.activeApp()
	w.first.recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistorySearch, Text: "from the first"})
	b := readyShellTab(w.second, "/work/three")
	w.second.recordPaletteHistory(b.app, paletteHistoryEntry{Kind: paletteHistorySearch, Text: "from the second"})
	entries := w.first.palette.history.Entries
	if len(entries) != 2 || len(w.second.palette.history.Entries) != 2 || entries[0].ID == entries[1].ID {
		t.Fatalf("the first window has %d entries", len(entries))
	}
	// An entry is run where its repository is.
	w.first.openCommandPalette()
	w.first.recallPaletteHistory(entries[1])
	w.settle()
	if w.first.palette.open || !w.second.isFront() || w.second.activeTab() != b || w.second.palette.query != "from the second" {
		t.Fatalf("recalled %q in the second window", w.second.palette.query)
	}
}

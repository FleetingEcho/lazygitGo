package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// newWindowSeam has the new windows of a test run their updates as the first
// one's do, and keeps what they would save.
func newWindowSeam(w *twoWindows, opened *[]*shell) {
	w.second.windowSlot = 1
	w.first.pathUserData = ""
	besideSeam(w.first, opened)
	beside := w.first.openBeside
	w.first.openBeside = func(near *shell, slot int) *shell {
		s := beside(near, slot)
		s.update, s.invalidate = w.first.update, redraw
		return s
	}
}

// Starting the app again brings its window forward; only newWindowArgument, which
// the menu of its icon passes, opens another.
func TestAskingForANewWindow(t *testing.T) {
	w := newTwoWindows(t)
	var opened []*shell
	newWindowSeam(w, &opened)
	tabs := w.first.tabTitles()

	w.first.openSecondInstance(nil, t.TempDir())
	w.first.openSecondInstance([]string{newWindowArgument, "lazygitgo://open?repo=x"}, t.TempDir())
	if len(opened) != 0 {
		t.Fatal("a plain start, or a link, opened a window")
	}

	w.first.openSecondInstance([]string{newWindowArgument}, t.TempDir())
	w.settle()
	if len(opened) != 1 || len(opened[0].tabs) != 1 || !opened[0].activeTab().isHome() || !opened[0].isFront() {
		t.Fatalf("opened %d windows", len(opened))
	}
	if w.first.tabTitles() != tabs {
		t.Errorf("the first window has %q, had %q", w.first.tabTitles(), tabs)
	}

	// With a path the window shows that, unless it is open already.
	folder := filepath.Join(t.TempDir(), "fresh")
	w.first.openSecondInstance([]string{newWindowArgument, folder}, t.TempDir())
	w.settle()
	if len(opened) != 2 || opened[1].indexOf(opened[1].tabForPath(folder, nil)) < 0 {
		t.Fatalf("the path is not in the new window, of %d", len(opened))
	}
	for a := opened[1].activeApp(); a.state != stateReady; {
		w.firstRun.waitForUpdate(t)
	}
	w.first.openSecondInstance([]string{newWindowArgument, folder}, t.TempDir())
	if len(opened) != 2 || opened[1].tabForPath(folder, nil) != opened[1].activeTab() {
		t.Fatalf("an open path got a window, of %d", len(opened))
	}
	// Its own window comes forward, not the one that was asked.
	for _, args := range [][]string{{newWindowArgument, folder}, {folder}} {
		w.first.comeForward()
		w.first.openSecondInstance(args, t.TempDir())
		if !opened[1].isFront() {
			t.Errorf("%q: the window with the path did not come forward", args)
		}
	}
}

func TestTheKeyOfANewWindow(t *testing.T) {
	w := newTwoWindows(t)
	var opened []*shell
	newWindowSeam(w, &opened)
	w.firstUI.Key(ui.Cmd|ui.Shift, ui.KeyN)
	w.settle()
	if len(opened) != 1 || !opened[0].activeTab().isHome() {
		t.Fatalf("the key opened %d windows", len(opened))
	}
	// On the Terminals page it has long been that of a new workspace.
	w.first.showTerminals()
	w.settle()
	before := len(w.first.terminals.spaces)
	w.firstUI.Key(ui.Ctrl|ui.Shift, ui.KeyN)
	w.settle()
	if len(opened) != 1 || len(w.first.terminals.spaces) != before+1 {
		t.Errorf("on the Terminals page: %d windows, %d workspaces more", len(opened), len(w.first.terminals.spaces)-before)
	}
}

func TestANewWindowFromATerminalIsNotForItsFolder(t *testing.T) {
	args := []string{"lazygitgo", newWindowArgument}
	if got := argsWithTerminalDefault(args, true); !slices.Equal(got, args) {
		t.Errorf("got %q", got)
	}
}

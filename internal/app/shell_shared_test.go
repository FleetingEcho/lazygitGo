package app

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// twoWindows are a window with the repositories one and two and another beside
// it, with a picker, both drawn as their own windows would be.
type twoWindows struct {
	first, second       *shell
	firstUI, secondUI   *ui.Tester
	firstRun, secondRun *updates
}

func newTwoWindows(t *testing.T) *twoWindows {
	t.Helper()
	w := &twoWindows{}
	w.first, w.firstUI, w.firstRun = newShellTester(t, repository.Snapshot{Branch: "main"})
	readyShellTab(w.first, "/work/one")
	readyShellTab(w.first, "/work/two")
	w.first.activate(1)

	w.second = newShellIn(w.first.sharedState)
	w.second.setWindowActivity(windowBackground)
	w.secondRun = newUpdates()
	w.second.update = func(fn func()) { w.secondRun.update(func() { fn(); redraw() }) }
	w.second.invalidate = redraw
	home := newSettledShellTab(w.second, "")
	w.second.tabs = []*tab{home}
	w.secondUI = ui.NewTester(w.second.view, 1000, 700)
	t.Cleanup(w.secondUI.Close)
	w.settle()
	return w
}

func (w *twoWindows) settle() {
	for range 3 {
		w.firstRun.flushPending()
		w.secondRun.flushPending()
		redraw()
		w.firstUI.Frame()
		w.secondUI.Frame()
	}
}

func TestMakingAnotherWindowLeavesTheFirstAlive(t *testing.T) {
	w := newTwoWindows(t)
	a := w.first.activeApp()
	a.snapshot.Root = "/work/renamed"
	w.settle()
	if !w.firstUI.HasText("renamed") {
		t.Fatal("the first window no longer follows its state")
	}
	if w.secondUI.HasText("renamed") {
		t.Fatal("the second window shows the first one's tab")
	}
	if len(boundWindowKeys(w.first.context)) == 0 || len(boundWindowKeys(w.second.context)) == 0 {
		t.Fatal("a window has no shortcuts")
	}
	if sinkOf(w.first.context) != a || sinkOf(w.second.context) != w.second.activeApp() {
		t.Fatal("the keys of a window act on the page of another")
	}
}

func TestATabMovesToAnotherWindow(t *testing.T) {
	w := newTwoWindows(t)
	moved := w.first.activeTab()
	a := moved.app
	w.second.takeTab(moved, 1)
	w.settle()

	if w.first.indexOf(moved) >= 0 || w.second.activeTab() != moved || moved.app != a {
		t.Fatalf("first %q, second %q", w.first.tabTitles(), w.second.tabTitles())
	}
	if w.first.activeTab() == nil || w.first.activeTab().title() != "two" {
		t.Fatalf("the first window shows %q", w.first.activeTab().title())
	}
	if a.shell() != w.second || a.keyWindow != w.second.context {
		t.Fatal("the app still belongs to the window it left")
	}
	if !w.secondUI.HasText("one") || w.firstUI.HasText("/work/one") {
		t.Fatal("the page is not in the window it moved to")
	}

	// What the app has under way arrives through its new window.
	ran := false
	a.update(func() { ran = true })
	w.firstRun.flushPending()
	if ran {
		t.Fatal("an update went to the window that the tab left")
	}
	w.secondRun.flushPending()
	if !ran {
		t.Fatal("an update got lost")
	}

	// Its hooks, set when it was made, act on the new window too.
	a.showCommandPalette()
	if !w.second.palette.open || w.first.palette.open {
		t.Fatal("the palette did not open in the tab's window")
	}
	w.second.palette.open = false

	w.first.takeTab(moved, 0)
	w.settle()
	if w.first.tabs[0] != moved || w.first.activeTab() != moved || a.shell() != w.first || len(w.second.tabs) != 1 {
		t.Fatalf("back again: first %q, second %q", w.first.tabTitles(), w.second.tabTitles())
	}
}

func TestAMovedTabKeepsThePinnedInFront(t *testing.T) {
	w := newTwoWindows(t)
	w.first.togglePin(w.first.tabs[1])
	pinned, other := w.first.tabs[0], w.first.tabs[2]
	shown := w.second.tabs[0]
	w.second.takeTab(other, 0)
	w.second.takeTab(pinned, 5)
	if got := []*tab{pinned, other, shown}; len(w.second.tabs) != 3 || w.second.tabs[0] != got[0] || w.second.tabs[1] != got[1] || w.second.tabs[2] != got[2] {
		t.Fatalf("the tabs are %q", w.second.tabTitles())
	}
}

func TestAWindowLeftByItsLastTabCloses(t *testing.T) {
	w := newTwoWindows(t)
	closed := 0
	w.second.closeWindow = func() { closed++ }
	w.first.takeTab(w.second.tabs[0], 0)
	w.settle()
	if len(w.second.tabs) != 1 || !w.second.activeTab().isHome() {
		t.Fatalf("the emptied window has %q", w.second.tabTitles())
	}
	if closed != 1 {
		t.Fatalf("the emptied window was closed %d times", closed)
	}
	// One with a tab left stays.
	w.first.closeWindow = func() { t.Error("a window with tabs was closed") }
	w.second.takeTab(w.first.tabs[0], 0)
}

func TestARepositoryIsOpenOnceInAllWindows(t *testing.T) {
	w := newTwoWindows(t)
	before := w.second.repositoryCount()
	if before != 2 {
		t.Fatalf("the second window counts %d repositories, want both", before)
	}
	w.second.openTab("/work/two")
	if len(w.second.tabs) != 1 || w.first.activeTab().title() != "two" || !w.first.isFront() {
		t.Fatalf("first %q, second %q", w.first.tabTitles(), w.second.tabTitles())
	}
}

func TestSettingsReachTheOtherWindow(t *testing.T) {
	w := newTwoWindows(t)
	one, two := w.first.activeApp(), w.second.activeApp()
	one.settings.DiffWrap = !one.settings.DiffWrap
	want := one.settings.DiffWrap
	w.settle()
	if two.settings.DiffWrap != want || w.first.settings.DiffWrap != want {
		t.Fatal("a choice in the first window did not reach the second")
	}
	two.settings.DiffWrap = !want
	w.settle()
	if one.settings.DiffWrap == want || w.first.settings.DiffWrap == want {
		t.Fatal("a choice in the second window was undone by the first")
	}
}

func TestTheAIChatIsInTheWindowInFront(t *testing.T) {
	w := newTwoWindows(t)
	w.first.openAIChat()
	w.settle()
	shown := func(tt *ui.Tester) bool { _, ok := tt.AccessNamed("New chat"); return ok }
	if !shown(w.firstUI) || shown(w.secondUI) {
		t.Fatalf("shown in the first %t, in the second %t", shown(w.firstUI), shown(w.secondUI))
	}
	w.second.used()
	w.settle()
	if shown(w.firstUI) || !shown(w.secondUI) {
		t.Fatal("the chat did not follow to the window in front")
	}
}

func TestClosingAWindowLeavesTheOther(t *testing.T) {
	w := newTwoWindows(t)
	w.first.showTerminals()
	moved, kept := w.first.tabs[1], w.first.tabs[2]
	w.second.takeTab(kept, 0)
	w.settle()
	w.first.shutdown()
	w.firstUI.Close()

	if moved.app.state != stateEmpty || kept.app.state != stateReady {
		t.Errorf("the closed window's page is in state %v, the other's in %v", moved.app.state, kept.app.state)
	}
	s := w.second
	if !s.isFront() || !s.lastWindow() || s.terminals.shell != s || s.notices.ctx.Err() != nil || s.sleep.closed {
		t.Fatal("the shared parts did not go to the window that stays")
	}
	if w.first.activeTab() != s.activeTab() {
		t.Fatal("what the closed window had under way does not reach the one in front")
	}
	kept.app.snapshot.Root = "/work/after"
	redraw()
	w.secondUI.Frame()
	w.secondUI.Frame()
	if !w.secondUI.HasText("after") {
		t.Fatal("the window that stays no longer follows its state")
	}
	s.showTerminals()
	if !s.activeTab().isTerminals() || s.terminals.shell != s {
		t.Fatal("the Terminals page does not open in the window that stays")
	}
	s.shutdown()
	if s.notices.ctx.Err() == nil || !s.sleep.closed {
		t.Fatal("the last window did not end the shared parts")
	}
}

// The system tells a window that it is closed while an event of it is under way,
// so it is still drawn once more. It must not take the page of the other window,
// whose keys would then ask the closed one what has the focus.
func TestAClosingWindowLeavesThePagesOfTheOther(t *testing.T) {
	w := newTwoWindows(t)
	w.second.takeTab(w.first.tabs[1], 0)
	w.settle()
	kept := w.first.activeApp()
	if kept == nil || kept.keyWindow != w.first.context {
		t.Fatal("the page is not the first window's to begin with")
	}
	w.second.shutdown()
	redraw()
	w.secondUI.Frame()
	if kept.keyWindow != w.first.context {
		t.Error("the closing window took the page of the one that stays")
	}
	w.secondUI.Close()
	redraw()
	w.firstUI.Frame()
	if w.first.activeApp() != kept || kept.keyWindow != w.first.context {
		t.Error("the window that stays lost its page")
	}
}

func TestTheOpenTabsOfAllWindowsAreKept(t *testing.T) {
	w := newTwoWindows(t)
	w.second.takeTab(w.first.tabs[2], 0)
	w.settle()
	data, err := os.ReadFile(w.first.openTabsPath())
	if err != nil {
		t.Fatal(err)
	}
	if text := string(data); strings.Count(text, `"path"`) != 2 || strings.Count(text, `"active"`) != 2 || strings.Count(text, `"front"`) != 1 {
		t.Fatalf("kept %s", text)
	}
}

// A terminal goes on, with what it shows, as its tab moves.
func TestATerminalMovesWithItsTab(t *testing.T) {
	captureTerminalOptions(t)
	w := newTwoWindows(t)
	tab := w.first.activeTab()
	a := tab.app
	a.snapshot.Root = t.TempDir()
	if !a.openTerminal() {
		t.Fatal("no terminal opened")
	}
	for range 200 {
		if w.settle(); len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(a.term.sessions) != 1 || a.term.sessions[0].pane == nil {
		t.Fatal("the terminal did not start")
	}
	id, pane := a.term.sessions[0].id, a.term.sessions[0].pane
	w.second.takeTab(tab, 0)
	w.settle()
	if len(a.term.sessions) != 1 || a.term.sessions[0].id != id || a.term.sessions[0].pane != pane {
		t.Fatal("the tab came with another terminal")
	}
	if _, shown := w.secondUI.Find("New terminal tab"); !shown {
		t.Fatal("the terminal is not on show in the new window")
	}
}

// Quitting asks for all windows at once: one asking after another would call off
// the quit of the one before, without end.
func TestQuittingWithTwoWindowsAsksOnce(t *testing.T) {
	oldTray, ready, quit, onClose := appTray, trayReady, quitting, quitOnClose
	t.Cleanup(func() { appTray, trayReady, quitting, quitOnClose = oldTray, ready, quit, onClose })
	running := fakeRunningTerminals(t)
	w := newTwoWindows(t)
	two := w.first.tabs[2]
	w.second.takeTab(two, 0)
	giveTerminal(t, two.app, running, true, false)
	one, other := &trayLifecycleWindow{}, &trayLifecycleWindow{}
	w.first.bindWindowClose(one)
	w.second.bindWindowClose(other)
	appTray, trayReady, quitting = &recordingTray{}, true, true

	one.Close()
	if two.app.confirm == nil || w.first.quitReady {
		t.Fatal("quitting did not ask about the terminal in the other window")
	}
	two.app.cancelConfirm()
	if w.first.quitReady {
		t.Fatal("calling it off still quit")
	}
	quitting = true
	one.Close()
	two.app.acceptConfirm()
	if !w.first.quitReady {
		t.Fatal("agreeing did not let the windows close")
	}
	quitting = true
	if two.app.confirm != nil {
		t.Fatal("a question is still open")
	}
	other.Close()
	if two.app.confirm != nil {
		t.Fatal("the other window asked again")
	}
}

package app

import (
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// windowStep is how far a new window is from the one it was made from.
const windowStep = 32

// openWindowBeside makes another window of the app near one, not shown yet and
// without tabs. It is called with no window's update running.
func openWindowBeside(near *shell, slot int) *shell {
	s := newShellIn(near.sharedState)
	if slot < 0 {
		slot = near.freeWindowSlot()
	}
	s.windowSlot = slot
	if from := near.window; from != nil && !from.IsMaximized() && !from.IsFullScreen() {
		x, y := from.Position()
		s.windowAt = &mygo.Point{X: x + windowStep, Y: y + windowStep}
	}
	s.openWindow(true)
	s.startAutoRefresh()
	return s
}

// freeWindowSlot is the first number no window has. The first window's is 0; a
// window's place on the screen is remembered by it.
func (s *shell) freeWindowSlot() int {
	for slot := 0; ; slot++ {
		if !slices.ContainsFunc(s.windows, func(w *shell) bool { return w.windowSlot == slot }) {
			return slot
		}
	}
}

// showAwaited shows the windows that were opened with the app and are not on
// screen yet, without taking the focus.
func (s *shell) showAwaited() {
	for _, w := range s.windows {
		if w.awaited && w.window != nil {
			w.awaited = false
			w.window.ShowInactive()
		}
	}
}

// comeForwardRestored shows the other windows of the last session, and turns to
// the one used last. With one window there is nothing to do.
func (s *shell) comeForwardRestored() {
	if !s.lastWindow() {
		s.comeForward()
	}
}

// otherWindows are the windows but this one, beginning with the one after it.
func (s *shell) otherWindows() []*shell {
	at := slices.Index(s.windows, s)
	if at < 0 {
		return nil
	}
	return slices.Concat(s.windows[at+1:], s.windows[:at])
}

// canLeaveForNewWindow says that a tab can go to a window of its own: not the
// picker, which every window has, nor one that is alone already.
func (s *shell) canLeaveForNewWindow(t *tab) bool {
	return s.indexOf(t) >= 0 && !t.isHome() && len(s.tabs) > 1
}

// newWindowArgument asks for another window when the app is started while it
// runs. The menu of its icon passes it: starting the app without it brings the
// window there is forward.
const newWindowArgument = "--new-window"

// asksForNewWindow says that a command line has newWindowArgument. Beside a link
// it came out of the link (launchPathFrom).
func asksForNewWindow(args []string) bool {
	return slices.Contains(args, newWindowArgument) && !slices.ContainsFunc(args, isDeepLink)
}

// newWindow opens another window on Home, and has then run in its update.
func (s *shell) newWindow(then func(w *shell)) {
	s.outside(func() {
		near := s
		if near.gone.Load() {
			near = near.front.Load()
		}
		w := s.openBeside(near, -1)
		w.update(func() {
			w.tabs = []*tab{w.newTab("")}
			w.activate(0)
			w.comeForward()
			if then != nil {
				then(w)
			}
		})
	})
}

// openNewWindow is what commands and menus run.
func (s *shell) openNewWindow() { s.newWindow(nil) }

// moveToNewWindow gives a tab a window of its own.
func (s *shell) moveToNewWindow(t *tab) { s.tearOff(t, nil) }

// tearOff gives a tab a window of its own, at that place if there is one.
func (s *shell) tearOff(t *tab, at *mygo.Point) {
	s.outside(func() {
		from := s.windowOf(t)
		if from == nil || !from.canLeaveForNewWindow(t) {
			return
		}
		w := s.openBeside(from, -1)
		if at != nil {
			w.placeAt(*at)
		}
		w.update(func() {
			w.takeTab(t, 0)
			if len(w.tabs) == 0 {
				// The tab was closed meanwhile.
				w.tabs = []*tab{w.newTab("")}
				w.activate(0)
			}
			w.comeForward()
		})
	})
}

// moveToWindow puts a tab behind those of another window and shows it there.
func (s *shell) moveToWindow(t *tab, to *shell) { to.receiveTab(t, len(to.tabs)) }

// receiveTab takes a tab from another window, before the one now at that place.
func (s *shell) receiveTab(t *tab, at int) {
	s.update(func() {
		if s.gone.Load() || t.isHome() || s.windowOf(t) == nil {
			return
		}
		s.takeTab(t, at)
		s.comeForward()
	})
}

// windowName tells a window from the others by the tab it shows.
func (s *shell) windowName() string {
	t := s.activeTab()
	if t == nil {
		return appName
	}
	if more := len(s.tabs) - 1; more > 0 {
		return trf("%s and %d more", t.title(), more)
	}
	return t.title()
}

// tabWindowItems offers to move a tab to a new window, or to one that is open.
func (s *shell) tabWindowItems(m *ui.Menu, t *tab) {
	m.Item(tr("Move tab to new window")).OnClick(handler(func() { s.moveToNewWindow(t) })).
		Disabled(!s.canLeaveForNewWindow(t))
	others := s.otherWindows()
	if len(others) == 0 {
		return
	}
	m.Submenu(tr("Move tab to window"), func(m *ui.Menu) {
		for _, w := range others {
			m.Item(w.windowName()).OnClick(handler(func() { s.moveToWindow(t, w) }))
		}
	})
}

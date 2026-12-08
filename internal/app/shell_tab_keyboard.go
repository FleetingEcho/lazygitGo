package app

import "github.com/egoist/mygo/ui"

// The window's tab strip joins the page's keyboard travel: Up from the page's
// top row of buttons focuses the open tab's pill, Left and Right move along the
// pills (Enter or Space opens the one focused), and Down goes back to the page
// button Up left.

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// tabHandle is the focus handle of tab t's pill.
func (s *shell) tabHandle(t *tab) *ui.Handle {
	if s.tabFocus == nil {
		s.tabFocus = map[*tab]*ui.Handle{}
	}
	h := s.tabFocus[t]
	if h == nil {
		h = &ui.Handle{}
		s.tabFocus[t] = h
	}
	return h
}

// focusTabPill moves the focus from page a's button up to the open tab's pill.
func (s *shell) focusTabPill(a *app, button int) {
	t := s.activeTab()
	if t == nil || t.app != a {
		return
	}
	s.tabReturn, s.tabReturnApp = button, a
	s.tabRing = true
	s.tabHandle(t).Focus()
	s.invalidate()
}

// tabKeyboard binds a pill to its handle, rings it while the keyboard put the
// focus there, and gives it the strip's arrows.
func (s *shell) tabKeyboard(pill ui.Element, t *tab) {
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	pill.Bind(s.tabHandle(t))
	pill.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown {
			s.tabRing = false
		}
	})
	if s.tabRing && pill.Focused() && !pill.FocusVisible() {
		// Inside the edge, as the page's buttons ring (ringKeyboardFocus).
		pill.DrawOver(func(p *ui.Painter, r ui.Rect) {
			t := p.Theme()
			p.Border(r, t.Focus, 2, pillRadius(t))
		})
	}
	move := func(delta int) func() {
		return func() {
			at := s.indexOf(t)
			if at < 0 || len(s.tabs) == 0 {
				return
			}
			next := s.tabs[(at+delta+len(s.tabs))%len(s.tabs)]
			s.tabRing = true
			s.tabHandle(next).Focus()
			s.invalidate()
		}
	}
	s.onElementShortcut(pill, 0, ui.KeyLeft, shortcut("tabs/focus-previous", "Left", tr("Move to the previous tab")), move(-1))
	s.onElementShortcut(pill, 0, ui.KeyRight, shortcut("tabs/focus-next", "Right", tr("Move to the next tab")), move(1))
	s.onElementShortcut(pill, 0, ui.KeyDown, shortcut("tabs/back-to-page", "Down", tr("Move down into the page")), func() {
		a := s.activeApp()
		if a == nil {
			return
		}
		// The button Up left, unless Enter opened another tab meanwhile.
		if a == s.tabReturnApp && s.tabReturn >= 0 && s.tabReturn < len(a.buttons) {
			a.focusButton(s.tabReturn, 0)
		} else if a == s.tabReturnApp && s.tabReturn < 0 && a.chromeReturnPane != "" {
			a.keyboardFocusVisible = true
			a.keyboardFocus = a.chromeReturnPane
		} else if pane := a.primaryKeyboardPane(); pane != "" {
			a.keyboardFocusVisible = true
			a.keyboardFocus = pane
		}
		s.invalidate()
	})
}

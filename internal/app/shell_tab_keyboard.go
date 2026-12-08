package app

import "github.com/egoist/mygo/ui"

// The window's tab strip joins the page's keyboard travel: Up from the page's
// top row of buttons focuses the open tab's pill, Left and Right move along the
// pills (Enter or Space opens the one focused), and Down goes back to the page
// button Up left.

// tabHandle is the focus handle of tab t's pill.
func (s *shell) tabHandle(t *tab) *ui.Element {
	if s.tabFocus == nil {
		s.tabFocus = map[*tab]*ui.Element{}
	}
	h := s.tabFocus[t]
	if h == nil {
		h = &ui.Element{}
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
	// uiport: stub. Original: git show a64f6cf:internal/app/shell_tab_keyboard.go
}

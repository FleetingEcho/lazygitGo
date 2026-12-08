package app

import (
	"fmt"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// openTerminalSearch reveals and focuses only the active shell's find bar.
// The handle lives in the session, so a split or a drag cannot redirect focus.
func (a *app) openTerminalSearch() {
	if session := a.activeTerminal(); session != nil {
		a.openTerminalSearchByID(session.id)
	}
}

// openTerminalSearchByID makes the clicked card's search independent of which
// shell was active before the pointer reached its toolbar.
func (a *app) openTerminalSearchByID(id uint64) {
	index, session := a.terminalSessionByID(id)
	if session == nil || session.pane == nil {
		return
	}
	a.term.active = index
	session.searchOpen = true
	session.searchHandle.Focus()
}

// closeActiveTerminalSearch ends only the active search and gives the keyboard
// back to its shell. Other cards retain their queries and highlighted matches.
func (a *app) closeActiveTerminalSearch() {
	session := a.activeTerminal()
	if session == nil || !session.searchOpen {
		return
	}
	a.closeTerminalSearch(session.id)
}

func (a *app) closeTerminalSearch(id uint64) {
	index, session := a.terminalSessionByID(id)
	if session == nil || !session.searchOpen {
		return
	}
	a.endTerminalSearch(session)
	a.term.active = index
	if handle := a.keyboardHandles[fmt.Sprintf("terminal-%d", id)]; handle != nil {
		handle.Focus()
	}
}

func (a *app) endTerminalSearch(session *terminalSessionState) {
	if session.pane != nil {
		session.pane.EndSearch()
	}
	session.searchOpen = false
	session.searchText = ""
	session.searchStatus = terminal.SearchStatus{}
	session.searchHandle.CancelFocus()
}

func (a *app) navigateTerminalSearch(direction int) {
	session := a.activeTerminal()
	if session == nil || session.pane == nil || !session.searchOpen {
		return
	}
	if direction < 0 {
		session.pane.SearchPrevious()
	} else {
		session.pane.SearchNext()
	}
}

// terminalSearchView draws one session's find controls above its terminal.
// It reacquires the real session by stable ID because the card intentionally
// renders from a snapshot while a drag queues its move for the next build.
func (a *app) terminalSearchView(id uint64) {
	_, session := a.terminalSessionByID(id)
	if session == nil || !session.searchOpen || session.pane == nil {
		return
	}

	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(2, 4)).Label(tr("Terminal search")).Children(func() {
		ui.Icon(searchIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep session.searchText in a *ui.Signal and pass it
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		input := recordedField(ui.TextInput(&session.searchText)).Bind(&session.searchHandle).
			Label(tr("Search terminal scrollback")).Placeholder(tr("Search scrollback")).Style(s.Grow(1)).AutoFocus()
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if input.Changed() {
			session.pane.Search(session.searchText)
		}
		input.OnSubmit(func() {
			session.pane.SearchNext()
		})
		input.OnShortcut(0, ui.KeyEscape, func() { a.closeTerminalSearch(id) })
		status := session.searchStatus
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case session.searchText == "":
		case status.Searching && status.Total == 0:
			ui.Text(tr("Searching…")).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		case status.Total == 0:
			ui.Text(tr("No matches")).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		default:
			ui.Badge(fmt.Sprintf("%d / %d", status.Selected, status.Total))
		}
		disabled := status.Total == 0
		flatIconButton("Previous terminal search result", "Shift+F3", chevronUpIcon, 13, 3, disabled, func() {
			session.pane.SearchPrevious()
		})
		flatIconButton("Next terminal search result", "F3 / Enter", chevronDownIcon, 13, 3, disabled, func() {
			session.pane.SearchNext()
		})
		flatIconButton("Close terminal search", "Escape", closeIcon, 13, 3, false, func() {
			a.closeTerminalSearch(id)
		})
	})
}

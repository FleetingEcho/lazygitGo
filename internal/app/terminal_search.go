package app

import (
	"fmt"
	"github.com/egoist/mygo/plugins/terminal"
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
	// uiport: stub. Original: git show 6290ff7:internal/app/terminal_search.go
}

package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// What lies over the page that an agent is about to open. A page that changes
// behind a dialog is not seen, so it may not be told as shown.

// shownModals are the overlays on screen in each window, with what says that one
// is still open. The UI runs on one goroutine.
var shownModals = map[*ui.Context]map[*func() bool]bool{}

// countModal counts an overlay for as long as the component that calls it lasts.
func countModal(open func() bool) {
	window, key := ui.Current(), &open
	if shownModals[window] == nil {
		shownModals[window] = map[*func() bool]bool{}
	}
	shownModals[window][key] = true
	ui.OnCleanup(func() {
		if delete(shownModals[window], key); len(shownModals[window]) == 0 {
			delete(shownModals, window)
		}
	})
}

// modalsOpen is how many overlays a window has. One that was just closed is on
// screen until the next frame, and does not count: an agent goes on at once when
// the user has answered its question.
func modalsOpen(window *ui.Context) int {
	count := 0
	for open := range shownModals[window] {
		if (*open)() {
			count++
		}
	}
	return count
}

// historyPlace is a history of a file or, with first, of lines. It lies over the
// page, but where an agent opened it, it is a page of its own: the next one takes
// its place, and the way back leads to it.
type historyPlace struct {
	file        string
	first, last int
	ref         string
}

// agentHistory is the history an agent opened last, and the reading it began.
type agentHistory struct {
	at    historyPlace
	token uint64
}

// openAgentHistory opens a history for an agent.
func (a *app) openAgentHistory(at historyPlace) {
	if at.first > 0 {
		a.openLineHistoryAt(at.file, at.first, at.last, at.ref)
		a.agentHistory = agentHistory{at, a.lineHistory.token}
		return
	}
	a.openFileHistory(at.file)
	a.agentHistory = agentHistory{at, a.fileHistoryToken}
}

// agentHistoryNow is the history an agent opened that is still there, if any.
func (a *app) agentHistoryNow() historyPlace {
	h := a.agentHistory
	if h.at.first > 0 && a.lineHistory.open && a.lineHistory.token == h.token ||
		h.at.first == 0 && a.fileHistoryOpen && a.fileHistoryToken == h.token {
		return h.at
	}
	return historyPlace{}
}

func (a *app) closeAgentHistory() {
	switch now := a.agentHistoryNow(); {
	case now.first > 0:
		a.closeLineHistory()
	case now.file != "":
		a.closeFileHistory()
	}
}

// pagesInFront are the app in front in a window and the one in its folder panel.
func (s *shell) pagesInFront() []*app {
	pages := []*app{s.activeApp(), s.terminals.card.app}
	if pages[0] == pages[1] {
		pages = pages[:1]
	}
	return slices.DeleteFunc(pages, func(a *app) bool { return a == nil })
}

// covered says that something of the user's lies over the pages of a. settings is
// for a page of the settings, over which these may be open.
func (s *shell) covered(a *app, settings bool) bool {
	if a == nil {
		return false
	}
	shown := 0
	if window := s.windowOf(s.tabOf(a)); window == nil || slices.Contains(window.pagesInFront(), a) {
		shown = modalsOpen(a.keyWindow)
		if window != nil {
			for _, page := range window.pagesInFront() {
				if page.agentHistoryNow() != (historyPlace{}) {
					shown--
				}
			}
		}
	}
	if settings && a.settingsUI.open && shown <= 1 {
		return false
	}
	history := a.agentHistoryNow()
	return shown > 0 || a.dialogOpen(true, false) ||
		// What a tab that is not in front would show once it is.
		a.newRequest.open || a.changeRequests.reviewing || a.issues.creating ||
		a.fileHistoryOpen && (history.file == "" || history.first > 0) || a.lineHistory.open && history.first == 0
}

// coveredFor is covered for the page in front and the one a call leads to.
func (c *agentCall) coveredFor(t *tab, page agentPage) bool {
	s := c.frontWindow()
	return s.covered(s.activeApp(), page.settings) || t != nil && s.covered(t.app, page.settings)
}

// uncovered waits until the user has closed what lies over the page.
func (c *agentCall) uncovered(t *tab, page agentPage) error {
	end := time.Now().Add(agentUserWait)
	return c.until(func() (bool, error) {
		if time.Now().After(end) {
			return false, agentFail(agentTimedOut, "the user did not close what is open over the page; nothing was shown")
		}
		return !c.coveredFor(t, page), nil
	})
}

func errAgentCovered() error {
	return agentFail("busy", "a dialog is open in lazygitGo; nothing was shown")
}

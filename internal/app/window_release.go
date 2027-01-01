package app

import "github.com/FleetingEcho/lazygitGo/internal/repository"

// A window of its own shows its tab for as long as it is open, so no other tab
// ever takes that one's place and has it let go of what it read. The window
// being minimized or hidden does instead.

// putPageAway lets go of what the page on show read, as turning to another tab
// does. A page under a dialog stays as it is, and so do the terminals, edits and
// the results of a search.
func (s *shell) putPageAway() {
	a := s.activeApp()
	if a == nil || a.putAway || a.state != stateReady || a.ownDialogOpen(true, true) {
		return
	}
	a.flushEdits()
	a.putAwayFocus = a.focusedKeyboardPane()
	a.putAway = true
	a.forgetGraphLayout()
	a.commitKeys, a.commitKeysFor = nil, nil
	a.releasePages()
	s.invalidate()
}

// bringPageBack builds the page again, which reads what it shows.
func (s *shell) bringPageBack() {
	for _, t := range s.tabs {
		a := t.app
		if a == nil || !a.putAway {
			continue
		}
		a.putAway = false
		if a != s.activeApp() {
			continue
		}
		a.showCodeFiles()
		// The terminals and the sidebar stayed, and have it still.
		if a.putAwayFocus != "" && a.keyboardHandles[a.putAwayFocus] == nil {
			a.focusPane(a.putAwayFocus)
		}
		s.invalidate()
	}
}

// releaseUnseen is for a page still to be seen in a window the user has not been
// in for long: it lets go of what is not on screen, and nothing that is. The
// diffs of other sections went as those were left.
func (a *app) releaseUnseen() {
	if w := a.shell(); a.putAway || w == nil || w.windowActivity != windowBackground || !w.onScreen(a) {
		return
	}
	a.lineHistoryCache, a.lineHistoryOrder = nil, nil
	a.releaseLanguageFiles()
	if a.workspaceTab != sectionCode {
		// The Editor's explorer lists them, and its search is over them.
		a.releaseCodeFiles()
	}
	if isCommitSection(a.workspaceTab) {
		// One read down to where the list would be cut stays whole.
		_, last := a.commitList.Visible()
		safe := commitListKept - repository.SnapshotCommitLimit
		if last < safe && a.selectedCommit < safe && a.commitQueryFor(a.workspaceTab).base == 0 {
			a.hideCommitLists()
			a.changed()
		}
	}
	releaseMemory()
}

// onScreen says that the window shows the page.
func (s *shell) onScreen(a *app) bool {
	return a == s.activeApp() || a.onCard != nil && a.onCard.shell == s
}

// followLanguageServers stops those of the page on show once the user has been in
// other windows for long, and has them start again as the user comes back.
func (s *shell) followLanguageServers() {
	pages := []*app{s.activeApp()}
	if card := &s.terminals.card; card.shell == s && card.app != nil {
		pages = append(pages, card.app)
	}
	for _, a := range pages {
		switch {
		case a == nil:
		case s.windowActivity == windowForeground:
			a.showCodeFiles()
			if a.lsp.idle {
				s.invalidate()
			}
		case a.lsp.cancelIdleStop == nil:
			a.stopLanguageServersLater()
		}
	}
}

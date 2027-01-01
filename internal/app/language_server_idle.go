package app

import "time"

// languageServersIdleAfter is how long a tab keeps its language servers while it
// is hidden or the user is in another window.
// They are programs of hundreds of megabytes and read the whole project again
// when they start, so a short look at another tab does not end them.
const languageServersIdleAfter = 10 * time.Minute

// scheduleLanguageServerStop runs run once the time is up, unless the returned
// function is called first. It is replaced by tests.
var scheduleLanguageServerStop = func(run func()) (cancel func()) {
	timer := safeAfterFunc(languageServersIdleAfter, run)
	return func() { timer.Stop() }
}

// stopLanguageServersLater is called when the tab stops being the one shown, or
// its window the one in use.
func (a *app) stopLanguageServersLater() {
	a.lsp.keepRunning()
	sequence := a.code.releaseSeq
	a.lsp.cancelIdleStop = scheduleLanguageServerStop(func() {
		a.updateChanged(func() bool {
			if sequence == a.code.releaseSeq && a.repositoryWork.Context().Err() == nil {
				a.stopIdleLanguageServers()
				a.releaseUnseen()
			}
			return false
		})
	})
}

// stopIdleLanguageServers ends the servers of a tab not in use. The open files and
// their edits are the Editor's: a server started again is given them anew.
func (a *app) stopIdleLanguageServers() {
	ids := []string{goLanguageServerID}
	for id := range a.lsp.additional {
		ids = append(ids, id)
	}
	a.lsp.resetRepository()
	a.lsp.watches = nil
	a.lsp.idle = true
	if w := a.shell(); w != nil && w.windowActivity == windowBackground && w.onScreen(a) {
		a.lsp.idleServers = ids
		return
	}
	a.clearIdleDiagnostics(ids)
}

// clearIdleDiagnostics drops the problems found by servers that were stopped: one
// started again says nothing of a file without problems, which would leave the
// old ones standing.
func (a *app) clearIdleDiagnostics(ids []string) {
	a.lsp.idleServers = nil
	for _, id := range ids {
		a.clearLanguageServerDiagnostics(id)
	}
}

// resumeLanguageServers lets the Editor start the servers stopped while it was not
// in use. Every window follows each change of the app, so one the user is not in
// must not take that for its own.
func (a *app) resumeLanguageServers() {
	if !a.lsp.idle || a.repositoryWatchActive != nil && !a.repositoryWatchActive() {
		return
	}
	a.clearIdleDiagnostics(a.lsp.idleServers)
	a.lsp.idle = false
}

// keepRunning calls off the stop of a hidden tab's servers.
func (s *languageServerUIState) keepRunning() {
	if s.cancelIdleStop != nil {
		s.cancelIdleStop()
		s.cancelIdleStop = nil
	}
}

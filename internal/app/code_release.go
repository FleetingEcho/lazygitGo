package app

import (
	"runtime/debug"
	"time"
)

// A large repository's file list, explorer rows and open index take tens of
// megabytes. A tab hidden for a while gives them up and reads them again when
// it is shown; open documents, searches and folder choices stay.
const (
	codeReleaseAfter = 30 * time.Second
	// codeReleaseMinFiles leaves small repositories loaded: they cost little and
	// would only be slower to come back to.
	codeReleaseMinFiles = 20000
)

// scheduleCodeRelease is replaced by tests.
var scheduleCodeRelease = func(run func()) { time.AfterFunc(codeReleaseAfter, run) }

// hideCodeFiles is called when the tab stops being the one shown.
func (a *app) hideCodeFiles() {
	a.code.releaseSeq++
	sequence := a.code.releaseSeq
	scheduleCodeRelease(func() {
		a.updateChanged(func() bool {
			if sequence != a.code.releaseSeq || a.repositoryWork.Context().Err() != nil {
				return false
			}
			if a.releaseCodeFiles() {
				return false
			}
			// Busy indexing or searching: look again later.
			if len(a.code.files) >= codeReleaseMinFiles {
				a.hideCodeFiles()
			}
			return false
		})
	})
}

func (a *app) releaseCodeFiles() bool {
	c := &a.code
	if len(c.files) < codeReleaseMinFiles || c.filesLoading || c.searchIndex.busy ||
		c.searchRunning || c.searchReplaceRunning || c.fileOperationBusy {
		return false
	}
	a.resetCodeSearchIndex()
	c.filesToken++
	c.replaceFiles(nil)
	c.visiblePaths, c.rows, c.filterCache = nil, nil, codeFilterCache{}
	c.ignoredFiles, c.ignoredSet, c.ignoredSetOf = nil, nil, nil
	c.filesLoaded, c.released = false, true
	go func() {
		defer recoverBackgroundLog()
		debug.FreeOSMemory()
	}()
	return true
}

// showCodeFiles is called when the tab is shown: it cancels a pending release
// and reads again what one took.
func (a *app) showCodeFiles() {
	a.code.releaseSeq++
	if a.code.released {
		a.code.released = false
		a.requestCodeFiles()
	}
}

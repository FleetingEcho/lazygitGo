package app

import (
	"github.com/egoist/mygo/ui"
)

// indexIcon is a small database drum: the repository's search index.
var indexIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="8" cy="3.8" rx="5" ry="2"/><path d="M3 3.8v8.4c0 1.1 2.2 2 5 2s5-.9 5-2V3.8"/><path d="M3 8c0 1.1 2.2 2 5 2s5-.9 5-2"/></svg>`))

// codeSearchIndexButton shows whether this repository's search index exists, in
// the Code sidebar's header, and builds it when it does not. The icon's color
// is the answer: green for an index that is ready, amber for one that is too
// large, the text color while there is none.
func (a *app) codeSearchIndexButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/code_search_index_button.go
}

// startCodeSearchIndex builds the index now, or checks that the one on disk is
// current: it reads the file list first when that is not done yet.
func (a *app) startCodeSearchIndex() {
	if a.code.filesTruncated || a.code.searchIndexPaused {
		return
	}
	a.code.searchIndexWanted = true
	state := &a.code.searchIndex
	if !a.code.filesLoaded {
		a.requestCodeFiles()
		return
	}
	if state.busy {
		return
	}
	state.requested = false
	if state.status == codeSearchIndexUnavailable {
		state.status = codeSearchIndexMissing
	}
	a.ensureCodeSearchIndex()
}

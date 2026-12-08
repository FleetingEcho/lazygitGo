package app

import (
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitFileFinderQuery is the filter in force: empty while the finder is closed.
func (a *app) commitFileFinderQuery() string {
	if !a.commitFileSearchOpen {
		return ""
	}
	return strings.TrimSpace(a.commitFileSearch)
}

// syncCommitFileRows builds the commit's file rows, narrowed by the finder. A
// narrowed tree is rebuilt from the matching paths, and every file row keeps
// its source index so the diff and the actions still target the right file.
func (a *app) syncCommitFileRows(state commitDetailViewState, files []repository.CommitFile) []fileTreeRow {
	query := a.commitFileFinderQuery()
	if query == "" {
		return a.syncFileTreeRows(state.scope, files, *state.fileRows, state.selectedFileRow, state.selectedFile)
	}
	visible := filteredSourceRows(len(files), query, func(index int) string {
		return files[index].Path + "\n" + files[index].PreviousPath
	})
	paths := make([]string, len(visible))
	for index, source := range visible {
		paths[index] = files[source].Path
	}
	rows := a.fileTreeRows(state.scope, paths)
	for index := range rows {
		if !rows[index].isDirectory() {
			rows[index].source = visible[rows[index].source]
		}
	}
	if directory := selectedFileTreeDirectory(*state.fileRows, *state.selectedFileRow); directory != "" {
		*state.selectedFileRow = fileTreeDirectoryIndex(rows, directory)
		*state.selectedFile = -1
	}
	previous := *state.selectedFile
	syncFileTreeRow(rows, state.selectedFileRow, state.selectedFile)
	if *state.selectedFile != previous && *state.selectedFile >= 0 {
		// The old file was filtered out; the first match takes over.
		state.selectFileRow(*state.selectedFileRow)
	}
	return rows
}

// commitFileFinderButton is the header icon that opens or closes the finder.
func (a *app) commitFileFinderButton() {
	// uiport: stub. Original: git show 6290ff7:internal/app/commit_file_finder.go
}

// commitFileFinderRow is the search field under the header while the finder is
// open, with the match count and a clear action. Escape closes it.
func (a *app) commitFileFinderRow(files []repository.CommitFile) {
	// uiport: stub. Original: git show 6290ff7:internal/app/commit_file_finder.go
}

// commitFileMatchCount is the number of files the filter keeps.
func (a *app) commitFileMatchCount(files []repository.CommitFile) int {
	return len(filteredSourceRows(len(files), a.commitFileFinderQuery(), func(index int) string {
		return files[index].Path + "\n" + files[index].PreviousPath
	}))
}

// fullscreenFileFinderQuery is the filter of the whole-window file list.
func (a *app) fullscreenFileFinderQuery() string {
	if !a.fullscreenFileSearchOpen {
		return ""
	}
	return strings.TrimSpace(a.fullscreenFileSearch)
}

func (a *app) closeFullscreenFileFinder() {
	a.fullscreenFileSearchOpen = false
	a.fullscreenFileSearch = ""
}

// fullscreenFileFinderButton is the search icon of the whole-window file list.
func (a *app) fullscreenFileFinderButton() {
	// uiport: stub. Original: git show 6290ff7:internal/app/commit_file_finder.go
}

func (a *app) fullscreenFileFinderRow(matches, total int) {
	// uiport: stub. Original: git show 6290ff7:internal/app/commit_file_finder.go
}

// fileHistoryVisibleCommits maps the commit list's rows to the commits the
// finder keeps, matching subject, author, and hash.
func (a *app) fileHistoryVisibleCommits() []int {
	query := ""
	if a.fileHistorySearchOpen {
		query = a.fileHistorySearch
	}
	return filteredSourceRows(len(a.fileHistoryCommits), query, func(index int) string {
		commit := a.fileHistoryCommits[index]
		return commit.Subject + "\n" + commit.AuthorName + "\n" + commit.Hash
	})
}

// syncFileHistoryRow places the list's selection on the chosen commit's row,
// or on none while the finder hides it.
func (a *app) syncFileHistoryRow() {
	a.fileHistoryRow = -1
	for row, source := range a.fileHistoryRows {
		if source == a.fileHistorySelected {
			a.fileHistoryRow = row
			return
		}
	}
}

func (a *app) fileHistoryFinderButton() {
	// uiport: stub. Original: git show 6290ff7:internal/app/commit_file_finder.go
}

func (a *app) fileHistoryFinderRow(matches, total int) {
	// uiport: stub. Original: git show 6290ff7:internal/app/commit_file_finder.go
}

// fileHistoryVisibleFiles maps the file column's rows to the files the finder keeps.
func (a *app) fileHistoryVisibleFiles() []int {
	query := ""
	if a.fileHistoryFilesSearchOpen {
		query = a.fileHistoryFilesSearch
	}
	return filteredSourceRows(len(a.fileHistoryFiles), query, func(index int) string {
		return a.fileHistoryFiles[index].Path + "\n" + a.fileHistoryFiles[index].PreviousPath
	})
}

func (a *app) syncFileHistoryFileRow() {
	a.fileHistoryFileRow = -1
	for row, source := range a.fileHistoryFileRows {
		if source == a.fileHistorySelectedFile {
			a.fileHistoryFileRow = row
			return
		}
	}
}

func (a *app) fileHistoryFilesFinderButton() {
	// uiport: stub. Original: git show 6290ff7:internal/app/commit_file_finder.go
}

func (a *app) fileHistoryFilesFinderRow(matches, total int) {
	// uiport: stub. Original: git show 6290ff7:internal/app/commit_file_finder.go
}

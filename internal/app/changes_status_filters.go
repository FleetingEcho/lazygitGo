package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type changesStatusFilter uint8

const (
	changesStatusAll changesStatusFilter = iota
	changesStatusStaged
	changesStatusUnstaged
	changesStatusTracked
	changesStatusUntracked
)

func changesStatusFilters() []changesStatusFilter {
	return []changesStatusFilter{changesStatusStaged, changesStatusUnstaged, changesStatusTracked, changesStatusUntracked, changesStatusAll}
}

func (f changesStatusFilter) label() string {
	switch f {
	case changesStatusStaged:
		return "Show only staged files"
	case changesStatusUnstaged:
		return "Show only unstaged files"
	case changesStatusTracked:
		return "Show only tracked files"
	case changesStatusUntracked:
		return "Show only untracked files"
	default:
		return "No filter"
	}
}

func changesFileMatchesStatus(file repository.File, filter changesStatusFilter) bool {
	switch filter {
	case changesStatusStaged:
		return file.Staged
	case changesStatusUnstaged:
		return file.Unstaged
	case changesStatusTracked:
		return file.Tracked
	case changesStatusUntracked:
		return !file.Tracked
	default:
		return true
	}
}

// changesFilesWithStatus only changes presentation. Working-tree and index
// mutations always retain all files; a filtered list is never a staging set.
func changesFilesWithStatus(files []repository.File, filter changesStatusFilter) []repository.File {
	if filter == changesStatusAll {
		return files
	}
	visible := make([]repository.File, 0, len(files))
	for _, file := range files {
		if changesFileMatchesStatus(file, filter) {
			visible = append(visible, file)
		}
	}
	return visible
}

func (a *app) changesFileFiltersActive() bool {
	return a.ignoreUntracked || a.review.filter || a.fileStatusFilter != changesStatusAll
}

// changesFilterStateChanged rebuilds rows immediately and protects both
// selection and in-flight diff work. Keep a file on the same side when its
// status allows it; otherwise choose the first visible file during rendering.
func (a *app) changesFilterStateChanged() {
	chosen, hadChoice := a.selectedChange()
	a.changeRows = a.changeRowsFrom(a.snapshot.Files)
	if !hadChoice {
		return
	}
	index := changeRowIndex(a.changeRows, chosen.file.Path, chosen.staged)
	if index < 0 {
		a.selectedFile = -1
		a.resetFileDiff()
		return
	}
	a.selectedFile = index
	updated := a.changeRows[index]
	if updated.staged != chosen.staged || updated.merge != chosen.merge {
		a.resetFileDiff()
	}
}

func (a *app) selectChangesStatusFilter(filter changesStatusFilter) {
	a.fileStatusFilter = filter
	a.changesFilterStateChanged()
	a.changesFiltersOpen = false
}

func (a *app) clearChangesFileFilters() {
	a.fileStatusFilter = changesStatusAll
	a.ignoreUntracked = false
	a.review.filter = false
	a.changesFilterStateChanged()
	a.changesFiltersOpen = false
}

// changesFilterPopover keeps quick filters beside the file search, without a
// modal. A status choice closes the menu; checkboxes remain open so they can
// be combined without reopening it.
func (a *app) changesFilterPopover() {
	// uiport: stub. Original: git show 6290ff7:internal/app/changes_status_filters.go
}

func (a *app) emptyChangesFilterResult() {
	// uiport: stub. Original: git show 6290ff7:internal/app/changes_status_filters.go
}

package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	c := ui.Current()
	anchor := flatToggleIconButton("File filters", "Show file filters", filterIcon, 14, 5,
		a.changesFileFiltersActive(), func() {
			a.changesFiltersOpen = !a.changesFiltersOpen
		})
	anchor.HasPopup(ui.PopupDialog).Expanded(a.changesFiltersOpen)
	// TODO(mygo 1.0): ui.Popover takes a signal in 1.0, not a pointer: keep a.changesFiltersOpen in a *ui.Signal and pass it
	ui.Popover(anchor, &a.changesFiltersOpen, func() {
		ui.Column().Style(s.Width(268), s.Gap(10), s.Padding(10)).
			Role(ui.RoleDialog).Label(tr("File filters")).Children(func() {
			// TODO(mygo 1.0): .FontSize(c.Theme().FontSize + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("File filters")).Style(s.FontWeight(s.Bold), s.FontSize(c.Theme().FontSize+1))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, filter := range changesStatusFilters() {
				filter := filter
				label := tr(filter.label())
				active := a.fileStatusFilter == filter
				// TODO(mygo 1.0): .Radius(c.Theme().Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				button := navButtonBase().Style(s.Width(s.Fill), s.Gap(8), s.Padding(5, 7), s.Radius(c.Theme().Radius)).
					Label(label).Role(ui.RoleRadio).Checked(active)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if active {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					button.Background(s.Palette.Accent.Alpha(0.11))
				} else if button.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					button.Background(s.Palette.SurfaceHover)
				}
				button.Children(func() {
					glyph, color := "○", s.Palette.TextMuted
					if active {
						glyph, color = "●", s.Palette.Accent
					}
					ui.Text(glyph).Style(s.FontSize(12), s.TextColor(color))
					ui.Text(label).Style(s.Grow(1))
				})
				button.OnClick(func() {
					a.selectChangesStatusFilter(filter)
				})
			}
			ui.Divider()
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.ignoreUntracked in a *ui.Signal and pass it
			ignored := recordedInput(ui.Checkbox(&a.ignoreUntracked, tr("Ignore untracked files"))).
				Tooltip(tr("Leave untracked files out of the changes"))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if ignored.Changed() {
				a.changesFilterStateChanged()
			}
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.review.filter in a *ui.Signal and pass it
			reviewed := recordedInput(ui.Checkbox(&a.review.filter, tr("Unreviewed"))).
				Tooltip(tr("Show only files whose current content still needs review"))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if reviewed.Changed() {
				a.changesFilterStateChanged()
			}
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				clear := compactTextButton(navButton(tr("Clear filters"))).
					Disabled(!a.changesFileFiltersActive())
				clear.OnClick(func() {
					a.clearChangesFileFilters()
				})
			})
		})
	})
}

func (a *app) emptyChangesFilterResult() {
	message := tr("No files match the current filters")
	if strings.TrimSpace(a.fileSearch) != "" {
		message = tr("No files match your search or filters")
	}
	a.changesEmptyPane(ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(18))).Children(func() {
		ui.Icon(filterIcon).Style(s.FontSize(24), s.TextColor(s.Palette.TextMuted))
		ui.Text(message).Style(s.TextAlign(s.Center), s.FontWeight(s.Bold))
		navButton(tr("Clear filters")).OnClick(func() {
			a.clearChangesFileFilters()
		})
	})
}

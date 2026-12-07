package app

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// changeRow is one row of the Changes list: a section header, or one of the
// section's files.
type changeRow struct {
	// header is the section's title on a header row, "" on file/directory rows.
	header string
	// count is a header's number of files.
	count int
	// directory is a tree row's full path; depth indents files and folders.
	directory string
	// dirName is what a folded row shows: the folders it stands for, joined.
	dirName string
	depth   int
	file    repository.File
	// staged says the row is in the staged section.
	staged bool
	// merge says the row is in the merge-changes section; a conflicted file
	// is resolved there rather than staged or unstaged like an ordinary one.
	merge bool
}

func (r changeRow) isHeader() bool    { return r.header != "" }
func (r changeRow) isDirectory() bool { return r.directory != "" }
func (r changeRow) isFile() bool      { return !r.isHeader() && !r.isDirectory() }

func (r changeRow) fileTreeRow() fileTreeRow {
	item := fileTreeRow{path: r.file.Path, name: r.file.Path, depth: r.depth}
	if r.isDirectory() {
		item.source = -1
		item.path = r.directory
		item.name = changeLabel([]changeRow{r}, 0)
	}
	return item
}

func (r changeRow) sideKey() string {
	switch {
	case r.merge:
		return "merge"
	case r.staged:
		return "staged"
	}
	return "unstaged"
}

// diffFile is the file as its section reads it: the staged section shows the
// index's side of a file that is also changed in the working tree, and the
// changes section the working tree's side. A conflicted file is resolved from
// the working tree, which holds the merge Git wrote.
func (r changeRow) diffFile() repository.File {
	file := r.file
	switch {
	case r.merge:
		file.Staged, file.Unstaged = false, true
	case r.staged:
		file.Staged, file.Unstaged = true, false
	default:
		file.Staged, file.Unstaged = false, true
	}
	return file
}

// pathMatches reports whether path contains query, ignoring case: the exact
// file search this list offers. A fuzzy match turns a two-letter query into
// hundreds of rows, which is not what a file filter should do.
func pathMatches(query, path string) bool {
	if query == "" {
		return true
	}
	return strings.Contains(strings.ToLower(path), strings.ToLower(query))
}

// fileForChangeSide gives each row of a partially staged file the statistics
// of the diff that row opens. The snapshot also keeps their combined total for
// repository-wide operations; it is not the count of either individual side.
func fileForChangeSide(file repository.File, staged bool) repository.File {
	if !file.Staged || !file.Unstaged {
		return file
	}
	if staged {
		file.LinesAdded = file.StagedLinesAdded
		file.LinesDeleted = file.StagedLinesDeleted
	} else {
		file.LinesAdded = file.UnstagedLinesAdded
		file.LinesDeleted = file.UnstagedLinesDeleted
	}
	return file
}

// buildChangeRows lays out the Changes list: the merge changes, then the
// staged and changes sections, each with its header and, while open, its
// files. A conflicted file belongs to the merge changes alone: it is resolved,
// not staged or unstaged. The search filters every section, and ignoreUntracked
// leaves untracked files out of the changes.
func buildChangeRows(files []repository.File, search string, ignoreUntracked, mergeOpen, stagedOpen, changesOpen bool) []changeRow {
	query := strings.TrimSpace(search)
	merge := make([]changeRow, 0, len(files))
	staged := make([]changeRow, 0, len(files))
	changes := make([]changeRow, 0, len(files))
	for _, file := range files {
		if !pathMatches(query, file.Path) && !pathMatches(query, file.PreviousPath) {
			continue
		}
		if file.HasMergeConflicts {
			merge = append(merge, changeRow{file: file, merge: true})
			continue
		}
		if file.Staged {
			staged = append(staged, changeRow{file: fileForChangeSide(file, true), staged: true})
		}
		if file.Unstaged && !(ignoreUntracked && !file.Tracked) {
			changes = append(changes, changeRow{file: fileForChangeSide(file, false)})
		}
	}
	rows := make([]changeRow, 0, len(merge)+len(staged)+len(changes)+3)
	// The section is only there while something is conflicted: a repository
	// between merges has nothing to resolve and no reason to see it.
	if len(merge) > 0 {
		rows = append(rows, changeRow{header: "Merge Changes", count: len(merge), merge: true})
		if mergeOpen {
			rows = append(rows, merge...)
		}
	}
	rows = append(rows, changeRow{header: "Staged Changes", count: len(staged), staged: true})
	if stagedOpen {
		rows = append(rows, staged...)
	}
	rows = append(rows, changeRow{header: "Changes", count: len(changes)})
	if changesOpen {
		rows = append(rows, changes...)
	}
	return rows
}

// buildChangeTreeRows groups each section independently. Directory folds are
// shared across sections, while each file row retains its original staged or
// conflict side and source file.
func buildChangeTreeRows(files []repository.File, search string, ignoreUntracked, mergeOpen, stagedOpen, changesOpen bool, collapsed map[string]bool) []changeRow {
	flat := buildChangeRows(files, search, ignoreUntracked, true, true, true)
	rows := make([]changeRow, 0, len(flat))
	for start := 0; start < len(flat); {
		header := flat[start]
		rows = append(rows, header)
		end := start + 1
		for end < len(flat) && !flat[end].isHeader() {
			end++
		}
		open := changesOpen
		if header.merge {
			open = mergeOpen
		} else if header.staged {
			open = stagedOpen
		}
		if open && end > start+1 {
			section := flat[start+1 : end]
			paths := make([]string, len(section))
			for i, row := range section {
				paths[i] = row.file.Path
			}
			for _, item := range buildFileTreeRows(paths, true, collapsed, fileTreeChangesScope) {
				if item.isDirectory() {
					rows = append(rows, changeRow{
						directory: item.path, dirName: item.name, depth: item.depth,
						staged: header.staged, merge: header.merge,
					})
					continue
				}
				change := section[item.source]
				change.depth = item.depth
				rows = append(rows, change)
			}
		}
		start = end
	}
	return rows
}

// changeRowsFrom filters the snapshot's files with the list's current search,
// untracked setting and folded sections.
func (a *app) changeRowsFrom(files []repository.File) []changeRow {
	// Building the rows walks every changed file (and, as a tree, groups them
	// by directory), which is the bulk of a repaint with thousands of files.
	// Idle frames reuse the rows until one of their inputs changes. The review
	// filter depends on state that is edited in place, so those frames build
	// afresh.
	cacheable := !a.review.filter
	var key changeRowsMemoKey
	if cacheable {
		key = changeRowsMemoKey{
			length: len(files), search: a.fileSearch, status: a.fileStatusFilter,
			ignoreUntracked: a.ignoreUntracked, tree: a.fileTreeMode,
			merge: a.mergeExpanded, staged: a.stagedExpanded, changes: a.changesExpanded,
		}
		if len(files) > 0 {
			key.first = &files[0]
		}
		if a.fileTreeMode {
			key.collapsed = collapsedSignature(a.fileTreeCollapsed)
		}
		if memo := a.changeRowsMemo; memo.valid && memo.key == key {
			return memo.rows
		}
	}
	rows := a.buildChangeRowsFrom(files)
	if cacheable {
		a.changeRowsMemo = changeRowsMemo{valid: true, key: key, rows: rows}
	} else {
		a.changeRowsMemo = changeRowsMemo{}
	}
	return rows
}

// changeRowsMemoKey names everything changeRowsFrom's rows are built from. The
// files are identified by their backing array: a refresh publishes a new one.
type changeRowsMemoKey struct {
	first           *repository.File
	length          int
	search          string
	status          changesStatusFilter
	ignoreUntracked bool
	tree            bool
	merge, staged   bool
	changes         bool
	collapsed       uint64
}

type changeRowsMemo struct {
	valid bool
	key   changeRowsMemoKey
	rows  []changeRow
}

func (a *app) buildChangeRowsFrom(files []repository.File) []changeRow {
	files = a.visibleReviewFiles(files)
	if a.fileTreeMode {
		return buildChangeTreeRows(files, a.fileSearch, a.ignoreUntracked, a.mergeExpanded, a.stagedExpanded, a.changesExpanded, a.fileTreeCollapsed)
	}
	return buildChangeRows(files, a.fileSearch, a.ignoreUntracked, a.mergeExpanded, a.stagedExpanded, a.changesExpanded)
}

// selectedChange is the file row the Changes list has chosen, false when the
// choice is a section header, a resolved placeholder or nothing.
func (a *app) selectedChange() (changeRow, bool) {
	if a.selectedFile < 0 || a.selectedFile >= len(a.changeRows) {
		return changeRow{}, false
	}
	change := a.changeRows[a.selectedFile]
	if !change.isFile() {
		return changeRow{}, false
	}
	return change, true
}

func selectedChangeDirectory(rows []changeRow, selected int) string {
	if selected < 0 || selected >= len(rows) || !rows[selected].isDirectory() {
		return ""
	}
	return rows[selected].directory
}

func changeDirectoryIndex(rows []changeRow, path string) int {
	for i, row := range rows {
		if row.isDirectory() && row.directory == path {
			return i
		}
	}
	return -1
}

// firstChangeFile is the row of the first file in rows, -1 when there is none.
func firstChangeFile(rows []changeRow) int {
	for i, row := range rows {
		if row.isFile() {
			return i
		}
	}
	return -1
}

// changeRowIndex is the row showing path on the staged side when staged is
// true, and on the changes side otherwise, falling back to the other side. It
// is -1 when neither shows the path.
func changeRowIndex(rows []changeRow, path string, staged bool) int {
	other := -1
	for i, row := range rows {
		if !row.isFile() || row.file.Path != path {
			continue
		}
		if row.staged == staged {
			return i
		}
		if other == -1 {
			other = i
		}
	}
	return other
}

// changeKey keys a row of one section list: a section header, or a file and
// the side of the working tree it shows. The local index is enough for the
// header, since a list shows one section's rows only.
func changeKey(rows []changeRow, row int) any {
	if row < 0 || row >= len(rows) {
		return row
	}
	change := rows[row]
	if change.isHeader() {
		return "section:" + change.header
	}
	if change.isDirectory() {
		return "directory\x00" + change.directory + "\x00" + change.sideKey()
	}
	// A file that is both staged and changed shows in both sections.
	return change.file.Path + "\x00" + change.sideKey()
}

func changeLabel(rows []changeRow, row int) string {
	if row < 0 || row >= len(rows) {
		return ""
	}
	change := rows[row]
	if change.isHeader() {
		return change.header
	}
	if change.isDirectory() {
		if change.dirName != "" {
			return change.dirName
		}
		parts := strings.Split(change.directory, "/")
		return parts[len(parts)-1]
	}
	return change.file.Path
}

// changeSections is the flat Changes rows cut by section, with the index of
// each section's first file: -1 for a section the list does not have, such as
// the merge changes while nothing is conflicted.
type changeSections struct {
	merge, staged, changes []changeRow
	mergeBase              int
	stagedBase             int
	changesBase            int
	// Header counts include matching files hidden by folds.
	mergeCount, stagedCount, changesCount int
}

// splitChangeRows cuts the flat Changes rows into their sections. The rows are
// built header-first, so a header starts a section and the rows after it
// belong to it until the next header.
func splitChangeRows(rows []changeRow) changeSections {
	sections := changeSections{mergeBase: -1, stagedBase: -1, changesBase: -1}
	current := -1
	for i, row := range rows {
		if row.isHeader() {
			switch {
			case row.merge:
				sections.mergeBase, current = i+1, 0
				sections.mergeCount = row.count
			case row.staged:
				sections.stagedBase, current = i+1, 1
				sections.stagedCount = row.count
			default:
				sections.changesBase, current = i+1, 2
				sections.changesCount = row.count
			}
			continue
		}
		switch current {
		case 0:
			sections.merge = append(sections.merge, row)
		case 1:
			sections.staged = append(sections.staged, row)
		case 2:
			sections.changes = append(sections.changes, row)
		}
	}
	return sections
}

// filesView is the Changes section, as VS Code's Source Control view: the
// commit message and its buttons, the file filter, then the staged and
// unstaged files. Each section is its own list, so its header stays at the top
// while its files scroll under it, and the two are set apart by a gap.
func (a *app) filesView() {
	c := ui.Current()
	theme := c.Theme()
	a.requestReviewedFiles()
	// Keep the choice on its file when a section folds or unfolds under it:
	// the flat index shifts when rows leave or join the list.
	chosen, hadChoice := a.selectedChange()
	directory := selectedChangeDirectory(a.changeRows, a.selectedFile)
	a.changeRows = a.changeRowsFrom(a.snapshot.Files)
	if hadChoice {
		a.selectedFile = changeRowIndex(a.changeRows, chosen.file.Path, chosen.staged)
	} else if directory != "" {
		a.selectedFile = changeDirectoryIndex(a.changeRows, directory)
	}
	sections := a.changeSectionsOf(a.changeRows)
	a.mergeRows, a.stagedRows, a.changesRows = sections.merge, sections.staged, sections.changes
	if a.selectedFile < 0 || a.selectedFile >= len(a.changeRows) || a.changeRows[a.selectedFile].isHeader() {
		a.selectedFile = firstChangeFile(a.changeRows)
	}
	// Show the chosen file in its own section, and nothing chosen in the
	// others, so the accent does not suggest two live rows.
	a.mergeSelected = sectionSelection(a.selectedFile, sections.mergeBase, len(a.mergeRows))
	a.stagedSelected = sectionSelection(a.selectedFile, sections.stagedBase, len(a.stagedRows))
	a.changesSelected = sectionSelection(a.selectedFile, sections.changesBase, len(a.changesRows))
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
		a.changesHeader()
		a.commitBox()
		a.changesFilter()
		if a.review.mode {
			a.reviewFilterRow()
		}
		if a.snapshot.OperationState != nil {
			a.operationContextView()
		} else if hasConflictedFiles(a.snapshot.Files) {
			a.conflictBanner()
		}
		if len(a.snapshot.Files) > 0 && sections.mergeCount+sections.stagedCount+sections.changesCount == 0 {
			a.emptyChangesFilterResult()
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.snapshot.Files) == 0 {
			a.changesEmptyPane(ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
				ui.Text(tr("Working tree clean")).Style(s.TextColor(s.Palette.TextMuted))
				// The change that emptied this list can usually be taken back; say so
				// here, but only just after it happened. Ctrl+Z keeps working later.
				if record, ok := a.latestUndoableRecord(); ok {
					if remaining := undoHintWindow - time.Since(time.Unix(record.FinishedAt, 0)); record.FinishedAt != 0 && remaining > 0 {
						if a.undoHintTimerFor != record.ID {
							a.undoHintTimerFor = record.ID
							// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
							time.AfterFunc(remaining+100*time.Millisecond, c.Services().Invalidate)
						}
						ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(8, 0, 0, 0)).Children(func() {
							// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Badge(tr("Ctrl+Z")).Style(s.Background(s.Palette.Accent.Alpha(0.14)), s.TextColor(s.Palette.Accent))
							ui.Text(trf("Undo %s", record.Summary)).Style(s.SingleLine(true), s.TextColor(s.Palette.
								TextMuted), s.FontSize(theme.FontSize-1)).Tooltip(record.Summary)
						})
					}
				}
			})
			return
		}
		a.changeSectionsBody(sections)
	})
}

// undoHintWindow is how long after a change the empty list offers its Undo hint.
const undoHintWindow = time.Minute

// changeSectionsBody lays out the sections under the filter: the merge and
// staged lists above the changes, each with a line the user drags to give its
// side more room: one between the merge changes and the staged ones while a
// merge has conflicts, and one between them and the changes. A section with no
// file in it, or one folded shut, leaves the room to the changes: there is
// nothing above them to resize.
func (a *app) changeSectionsBody(sections changeSections) {
	c := ui.Current()
	mergeShown := len(sections.merge) > 0 && a.mergeExpanded
	stagedShown := len(sections.staged) > 0 && a.stagedExpanded
	// A sole expanded section is the workspace the user is actually using.
	// Give it all the room between the other sections' folded headers rather
	// than keeping empty split panes or capping its list at a handful of rows.
	sole := changeSectionChanges
	expanded := 0
	if mergeShown {
		sole, expanded = changeSectionMerge, expanded+1
	}
	if stagedShown {
		sole, expanded = changeSectionStaged, expanded+1
	} else if mergeShown && a.stagedExpanded {
		// An open but empty staged section still sits under the conflicts
		// with the line between them, so it counts as a second section and
		// the split below keeps the divider the user can drag.
		expanded++
	}
	if a.changesExpanded {
		sole, expanded = changeSectionChanges, expanded+1
	}
	if expanded == 1 {
		box := ui.Box().Style(s.Grow(1)).Label(tr("Changes sections"))
		box.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10)).Children(func() {
				a.mergeSectionView(sections, sole == changeSectionMerge)
				a.stagedSectionView(sections, sole == changeSectionStaged)
				a.changesSectionView(sections, sole == changeSectionChanges)
			})
		})
		return
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !a.changesExpanded && (mergeShown || stagedShown) {
		// A folded Changes section must not leave an empty split pane at the
		// bottom. Merge is the active recovery workspace, so it gets the
		// remaining height first; without merge files, staged changes get it.
		box := ui.Box().Style(s.Grow(1)).Label(tr("Changes sections"))
		box.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10)).Children(func() {
				if mergeShown && sections.mergeBase >= 0 {
					// Merge and staged keep the line between them that the
					// expanded Changes layout has, so a conflict list can be
					// resized against the staged files rather than pushing
					// them to the bottom with nothing between.
					top := ui.Box().Style(s.Grow(1))
					top.Children(func() {
						a.mergeSectionSplit(sections, top.Bounds().H, 12)
					})
				} else {
					a.mergeSectionView(sections, mergeShown)
					a.stagedSectionView(sections, !mergeShown && stagedShown)
				}
				a.changesSectionView(sections, false)
			})
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !mergeShown && !stagedShown {
		ui.Column().Style(s.Grow(1), s.Gap(10)).Children(func() {
			a.mergeSectionView(sections, false)
			a.stagedSectionView(sections, false)
			a.changesSectionView(sections, true)
		})
		return
	}
	box := ui.Box().Style(s.Grow(1)).Label(tr("Changes sections"))
	box.Children(func() {
		// The sections above the changes never take the room the changes
		// need for their own header and files: with many conflicts and
		// staged files the auto height would otherwise fill the panel and
		// leave the changes section with no list to scroll.
		limit, known := changeTopLimit(c.Theme(), box.Bounds().H, len(sections.changes))
		if a.changesTopAuto {
			a.changesTopHeight = changeTopHeight(c.Theme(), sections, a.mergeExpanded, a.stagedExpanded)
			if known && a.changesTopHeight > limit {
				a.changesTopHeight = limit
			}
		}
		// The split writes a drag's new height into changesTopHeight: the
		// line moves from the auto height it shows, and the app keeps where
		// the user put it after.
		wasAuto := a.changesTopAuto
		before := a.changesTopHeight
		// All three sections live inside the Changes island card. Use the
		// in-card splitter so the divider's masked ends inherit the card instead
		// of painting two dark backdrop blocks at its left and right edges.
		paneSplitVerticalInCard(&a.changesTopHeight, func() {
			if sections.mergeBase >= 0 {
				a.mergeSectionSplit(sections, a.changesTopHeight, 3)
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10)).Children(func() {
				a.stagedSectionView(sections, stagedShown)
			})
		}, func() {
			a.changesSectionView(sections, true)
		}).Style(s.Width(s.Fill), s.Height(s.Fill))
		// A drag cannot push the line past what the changes keep either, so
		// dragging down shows more of the sections above without hiding the
		// changes.
		if known && a.changesTopHeight > limit {
			a.changesTopHeight = limit
		}
		if wasAuto && a.changesTopHeight != before {
			a.changesTopAuto = false
		}
	})
}

// mergeSectionSplit puts the merge changes above the staged ones with a line
// between them, so each keeps its own height and scrolls on its own. The line
// is only there while a merge has conflicts to show.
//
// maxRows is how many conflicts the section shows before it scrolls: a folded
// Changes section leaves the room, so the conflicts take more of it.
func (a *app) mergeSectionSplit(sections changeSections, available float32, maxRows int) {
	// The staged section keeps its header and, while it shows files, its first
	// row: the line stops above them whether it sits at its automatic height
	// or where the user dragged it, so neither drag nor a shorter window cuts
	// a file out of the section under it.
	c := ui.Current()
	stagedMin := changeHeaderHeight
	if a.stagedExpanded && len(sections.staged) > 0 {
		stagedMin += changeSectionGap + changeRowHeight
	}
	maxMerge := available - changeDividerHeight - stagedMin
	if available <= 0 {
		// The first frame has no measured pane yet; do not clamp to nothing.
		maxMerge = 1e6
	}
	if maxMerge < changeHeaderHeight {
		maxMerge = changeHeaderHeight
	}
	if a.mergeAuto {
		a.mergeHeight = min(changeSectionHeight(c.Theme(), len(sections.merge), maxRows, a.mergeExpanded), maxMerge)
	}
	wasAuto := a.mergeAuto
	before := a.mergeHeight
	paneSplitVerticalInCard(&a.mergeHeight, func() {
		a.mergeSectionView(sections, true)
	}, func() {
		a.stagedSectionView(sections, true)
	}).Style(s.Width(s.Fill), s.Height(s.Fill))
	// A drag writes its height after the layout, so the clamp lands on the
	// next frame, as the line under the sections does.
	if a.mergeHeight > maxMerge {
		a.mergeHeight = maxMerge
	}
	if wasAuto && a.mergeHeight != before {
		a.mergeAuto = false
	}
}

// mergeSectionView is the merge changes section, when the branch has one: it
// is only there while files are conflicted.
func (a *app) mergeSectionView(sections changeSections, fill bool) {
	if sections.mergeBase < 0 {
		return
	}
	merge := a.changeSectionView("Merge Changes", conflictIcon, sections.mergeCount,
		a.mergeRows, &a.mergeList, sections.mergeBase, a.mergeExpanded, changeSectionMerge, fill)
	if a.keyboardListChanged(&a.mergeList, merge) && a.mergeSelected >= 0 {
		a.selectedFile = sections.mergeBase + a.mergeSelected
	}
}

// stagedSectionView is the staged changes section, which always shows its
// header even with no file.
func (a *app) stagedSectionView(sections changeSections, fill bool) {
	staged := a.changeSectionView("Staged Changes", stageIcon, sections.stagedCount,
		a.stagedRows, &a.stagedList, sections.stagedBase, a.stagedExpanded, changeSectionStaged, fill)
	if a.keyboardListChanged(&a.stagedList, staged) && a.stagedSelected >= 0 {
		a.selectedFile = sections.stagedBase + a.stagedSelected
	}
}

// changesSectionView is the changes section, which always shows its header
// even with no file.
func (a *app) changesSectionView(sections changeSections, fill bool) {
	changes := a.changeSectionView("Changes", folderIcon, sections.changesCount,
		a.changesRows, &a.fileList, sections.changesBase, a.changesExpanded, changeSectionChanges, fill)
	if a.keyboardListChanged(&a.fileList, changes) && a.changesSelected >= 0 {
		a.selectedFile = sections.changesBase + a.changesSelected
	}
}

// changeRowHeight is the room a file row is given in a section that does not
// fill its pane. It is the list's measured rows rounded up, so a section
// sized by its rows does not clip the last one.
const changeRowHeight float32 = 36

// changeHeaderHeight is the room a section header takes: its title, badge and
// actions, with the padding around them.
const changeHeaderHeight float32 = 34

// changeSectionGap is the room between a section's header and its list, as
// the column that holds them lays it out.
const changeSectionGap float32 = 4

// changeDividerHeight is the room a line between two of the changes sections
// takes: one DIP, as the split lays it out.
const changeDividerHeight float32 = 1

// changeChangesMinHeight is the least room the Changes section keeps in the
// panel: its header and the placeholder when it has no file, or its first two
// files when it has some. The sections above it stop growing there, so the
// changes always have a list of their own to scroll rather than being
// squeezed out by a long merge or staged list.
func changeChangesMinHeight(theme *ui.Theme, files int) float32 {
	if files == 0 {
		// The empty line is a text with padding around it; the text's height
		// follows the theme's font size.
		return changeHeaderHeight + changeSectionGap + theme.Rem(1.4) + 8
	}
	return changeHeaderHeight + 2*changeRowHeight + 6
}

// changeTopLimit is the tallest the merge and staged sections may be above
// the changes in a panel of the given height, and whether the height is known
// yet: the first frame has no panel to measure.
func changeTopLimit(theme *ui.Theme, panel float32, changes int) (float32, bool) {
	if panel <= 0 {
		return 0, false
	}
	limit := panel - changeChangesMinHeight(theme, changes) - changeDividerHeight
	if limit < 0 {
		limit = 0
	}
	return limit, true
}

// changeSectionHeight is the room one section above the changes asks for: its
// header, the gap under it, and its files up to capRows of them, or the line
// it shows in place of files when it has none and is open.
func changeSectionHeight(theme *ui.Theme, files, capRows int, open bool) float32 {
	if !open {
		return changeHeaderHeight
	}
	height := changeHeaderHeight + changeSectionGap
	if files == 0 {
		// The empty line is a text with padding around it; the text's height
		// follows the theme's font size.
		return height + theme.Rem(1.4) + 8
	}
	return height + float32(min(files, capRows))*changeRowHeight
}

// changeTopHeight is the room the merge and staged sections take when the
// line has not been dragged: their headers, the line between them, and their
// files, capped as the sections showed before they could be resized. The
// heights add up to whole rows, so no section is sized to less than the rows
// it draws.
func changeTopHeight(theme *ui.Theme, sections changeSections, mergeOpen, stagedOpen bool) float32 {
	// With no change left to share the panel, the staged files take the room
	// the (empty) changes section would only fill with a placeholder; the
	// caller's limit still keeps the changes header in view.
	stagedCap := 5
	if len(sections.changes) == 0 {
		stagedCap = len(sections.staged)
	}
	height := changeSectionHeight(theme, len(sections.staged), stagedCap, stagedOpen)
	if len(sections.merge) > 0 {
		height += changeDividerHeight + changeSectionHeight(theme, len(sections.merge), 3, mergeOpen)
	}
	return height
}

// changeSection is which part of the Changes list a section shows, which
// decides its height and the actions its header offers.
type changeSection int

const (
	changeSectionMerge changeSection = iota
	changeSectionStaged
	changeSectionChanges
)

// sectionSelection is the chosen file's index within a section starting at
// base and holding count files, or -1 when the choice is outside it.
func sectionSelection(selected, base, count int) int {
	if base < 0 || selected < base || selected >= base+count {
		return -1
	}
	return selected - base
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// changeSectionView is one collapsible section of the Changes panel: a header
// that never scrolls, then its files in a list of their own. A section that
// fills takes the room its pane gives it, and its list scrolls under its
// header; one that does not takes the height of its rows, up to a limit.
func (a *app) changeSectionView(title string, icon *ui.SVG, count int, rows []changeRow, state *ui.ListState, base int, expanded bool, section changeSection, fill bool) ui.Element {
	c := ui.Current()
	var list ui.Element
	column := ui.Column().Style(s.Gap(changeSectionGap))
	if fill {
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		column.Grow(1)
	}
	column.Children(func() {
		a.changeHeaderRow(title, icon, count, expanded, section)
		if !expanded {
			return
		}
		if len(rows) == 0 {
			empty := func() {
				// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(tr("No files here")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().FontSize-1), s.Padding(4, 8), s.TextAlign(s.Center))
			}
			if fill {
				// A section that takes the pane's spare room shows its note in
				// the middle of it, where it is seen.
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(empty)
			} else {
				// One that does not keeps a short strip of its own, with the note
				// in the middle of it.
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(empty)
			}
			return
		}
		list = a.keyboardList(state, len(rows))
		if fill {
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			list.Grow(1)
		} else {
			// Enough for a handful of rows: past that the section scrolls
			// under its own header instead of taking the room of the list
			// below it.
			visible := min(len(rows), 5)
			if section == changeSectionMerge {
				visible = min(len(rows), 3)
			}
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			list.Height(float32(visible) * changeRowHeight)
		}
		guides := a.changeGuides(section, rows)
		// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
		list.Rows(func(row ui.ListRow) {
			a.changeFileRow(row, rows[row.Index], base+row.Index, guides)
		})
	})
	return list
}

// changeSectionsOf is splitChangeRows for the rows the frame is drawing. The
// cut copies every row, so while the rows are the cached slice it is kept: the
// sections then keep their backing arrays, which changeGuides relies on too.
func (a *app) changeSectionsOf(rows []changeRow) changeSections {
	memo := &a.changeSectionsMemo
	if len(rows) > 0 && memo.first == &rows[0] && memo.length == len(rows) {
		return memo.sections
	}
	sections := splitChangeRows(rows)
	if len(rows) > 0 {
		*memo = changeSectionsMemo{first: &rows[0], length: len(rows), sections: sections}
	}
	return sections
}

type changeSectionsMemo struct {
	first    *changeRow
	length   int
	sections changeSections
}

// changeGuides is the tree guide layout of one section's rows. The rows are
// the cached slice of changeRowsFrom, so their backing array says whether they
// are the ones the layout was last built for.
func (a *app) changeGuides(section changeSection, rows []changeRow) treeGuideLayout {
	memo := &a.changeGuidesMemo[section]
	if memo.first == &rows[0] && memo.length == len(rows) {
		return memo.guides
	}
	treeRows := make([]fileTreeRow, len(rows))
	for index, change := range rows {
		treeRows[index] = change.fileTreeRow()
	}
	*memo = changeGuidesMemo{first: &rows[0], length: len(rows), guides: treeGuideGroups(treeRows)}
	return memo.guides
}

type changeGuidesMemo struct {
	first  *changeRow
	length int
	guides treeGuideLayout
}

// conflictBanner explains an interrupted operation that left conflicts, so
// the resolution actions are findable before Continue can run.
func (a *app) conflictBanner() {
	c := ui.Current()
	theme := c.Theme()
	conflicts := conflictedFileCount(a.snapshot.Files)
	// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	panel := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(s.Palette.
		Danger.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Danger.Alpha(0.5)), s.Radius(theme.Radius)).Label(tr("Operation context"))
	panel.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(10), s.Padding(8, 10)).Children(func() {
			ui.Icon(conflictIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Danger))
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Textf(tr("%d file%s with conflicts"), conflicts, plural(conflicts)).
					Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
				ui.Text(a.operationGuidance()).
					Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true)).
					Tooltip(tr("Continue stays disabled until every conflict is staged"))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.snapshot.Operation != "" {
				ui.Badge(strings.ToUpper(a.snapshot.Operation))
			}
		})
		if a.snapshot.Operation != "" {
			a.operationControls()
		}
	})
}

func plural(n int) string {
	return pluralS(n)
}

// changesHeader is the panel's title row: the count of changed files, then
// the actions of the whole section as flat icons that show their face on
// hover, as VS Code's Source Control view shows them.
func (a *app) changesHeader() {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(tr("Changes")).Style(s.FontSize(15), s.FontWeight(s.Bold))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if files := len(a.snapshot.Files); files > 0 {
			label, tooltip := fmt.Sprintf("%d", files), trf("%d changed files", files)
			if shown := a.shownChangeFiles(); a.changesNarrowed() && shown != files {
				// A search or filter is hiding files: say how many it shows,
				// so a smaller list is never mistaken for a smaller change.
				label = fmt.Sprintf("%d / %d", shown, files)
				tooltip = trf("%d of %d changed files match the search or filters", shown, files)
			}
			ui.Badge(label).Tooltip(tooltip)
		}
		ui.Spacer().Style(s.Grow(1))
		a.fileMutationIndicator()
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("changes-header-actions")
		ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
			listRefreshButton(a.repositoryRefresh("Refresh changes", "Read the changes again (F5)"))
			treeLabel, treeTooltip := "Show files as tree", "Group files by directory"
			if a.fileTreeMode {
				treeLabel, treeTooltip = "Show files as a flat list", "Show every full file path"
			}
			flatToggleIconButton(treeLabel, treeTooltip, folderIcon, 15, 5, a.fileTreeMode, func() {
				a.fileTreeMode = !a.fileTreeMode
			})
			a.safetyJournalHeaderButton()
			flatToggleIconButton("Review mode", "Show review progress and mark files reviewed", markReviewedIcon, 15, 5, a.review.mode, func() {
				a.toggleReviewMode()
				// The sections below are sized from the panel's last measured
				// height, and the review row changes it: draw once more so they
				// settle now rather than at the next unrelated repaint.
				// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
				c.Services().Invalidate()
			})
			flatIconButton("Apply patch", "Preview and apply a patch or diff file (Ctrl+I)", patchImportIcon, 15, 5,
				a.actionBusy || a.session == nil, a.beginPatchImport)
			flatIconButton("Stash changes", "Stash the working tree", stashIcon, 15, 5,
				a.actionBusy || len(a.snapshot.Files) == 0, a.openStashForm)
			// The more button wears the dots itself: the toolbar widget's
			// own overflow wears chevrons, which read as a different action.
			more := navButtonBase().Style(s.Padding(5), s.Radius(theme.Radius))
			more.Label(tr("More actions")).Tooltip(tr("More actions"))
			more.Children(func() {
				ui.Text("⋯").Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
			})
			more.PopoverMenuButton(func(m *ui.Menu) {
				// Undo is a keyboard-first action; the menu is where a mouse user
				// looks for it.
				m.Item(tr("Undo the latest eligible Git operation")).Shortcut(ui.Ctrl, ui.KeyZ).
					Disabled(a.actionBusy || a.session == nil).OnClick(func() {
					a.confirmUndo()
				})
				m.Separator()
				m.Item(tr("Apply patch")).Disabled(a.actionBusy || a.session == nil).OnClick(func() {
					a.beginPatchImport()
				})
				m.Item(tr("Apply mailbox patch")).Disabled(a.actionBusy || a.session == nil).OnClick(func() {
					a.beginMailboxPatchImport()
				})
				m.Separator()
				// TODO(mygo 1.0): this handler changes a.showCommitForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				m.Item(tr("Commit with a description")).Disabled(a.actionBusy || !hasStagedFiles(a.snapshot.Files)).OnClick(func() {
					a.showCommitForm = true
				})
				// TODO(mygo 1.0): this handler changes a.commitAmend, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				m.Item(tr("Commit (amend last)")).Disabled(!a.canCommit()).OnClick(func() {
					a.commitAmend = true
					a.beginCommit()
				})
				m.Item(tr("Stash unstaged changes")).Tooltip(tr("Stash the unstaged changes of tracked files, leaving the staged ones in the index")).
					Disabled(a.actionBusy || !hasStagedFiles(a.snapshot.Files) || !hasUnstagedFiles(a.snapshot.Files)).OnClick(func() {
					a.stashUnstagedChanges()
				})
				m.Item(tr("Stash staged changes")).Tooltip(tr("Stash the staged files, leaving the rest in the tree")).
					Disabled(a.actionBusy || !hasStagedFiles(a.snapshot.Files)).OnClick(func() {
					a.stashStagedChanges()
				})
				m.Item(tr("Stash and keep staged changes")).Tooltip(tr("Stash the changes but leave the staged ones in the index and the working tree")).
					Disabled(a.actionBusy || !hasStagedFiles(a.snapshot.Files)).OnClick(func() {
					a.stashKeepingStaged()
				})
				m.Item(tr("Commit without hooks")).Tooltip(tr("Commit the staged changes without running the pre-commit and commit-msg hooks")).
					Disabled(!a.canCommit()).OnClick(func() {
					a.beginCommitWithoutHooks()
				})
				m.Separator()
				// The clean-up commands: each asks first, and says what it would
				// remove before it does.
				m.Item(tr("Discard unstaged changes")).Disabled(a.actionBusy || a.session == nil).OnClick(func() {
					a.confirmDiscardUnstaged()
				})
				m.Item(tr("Remove untracked files")).Disabled(a.actionBusy || a.session == nil).OnClick(func() {
					a.confirmCleanWorktree(false)
				})
				m.Item(tr("Remove untracked and ignored files")).Disabled(a.actionBusy || a.session == nil).OnClick(func() {
					a.confirmCleanWorktree(true)
				})
				m.Separator()
				// TODO(mygo 1.0): this handler changes a.mergeExpanded, a.stagedExpanded, a.changesExpanded, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				m.Item(tr("Expand all sections")).OnClick(func() {
					a.mergeExpanded, a.stagedExpanded, a.changesExpanded = true, true, true
				})
				m.Item(tr("Collapse all sections")).OnClick(func() {
					a.mergeExpanded, a.stagedExpanded, a.changesExpanded = false, false, false
				})
				m.Separator()
				a.fileTreeMenuItems(m, fileTreeChangesScope, changeFilePaths(a.snapshot.Files))
			})
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if more.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				more.Background(s.Palette.SurfaceHover)
			}
			paneCollapseButton(&a.filePaneCollapsed, "Collapse file list")
		})
	})
}

// commitBox keeps the commit message and action on one line. The destination
// branch stays in the input tooltip instead of spending a second row on text.
func (a *app) commitBox() {
	c := ui.Current()
	a.seedMergeMessage()
	theme := c.Theme()
	on := a.snapshot.Branch
	if on == "" {
		on = "HEAD"
	}
	card := ui.Row().Style(s.Align(s.Center), s.Padding(8), s.Gap(8), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius+2))
	if card.FocusWithin() {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		card.Border(1, s.Palette.Accent)
	}
	card.Children(func() {
		// The expand button sits inside the field's right end, so it is part of
		// the message box and well away from Commit, which it could be mistaken
		// for when the two stood side by side. The frame is drawn here and the
		// input inside it is bare, so the text ends where the button begins.
		field := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(4), s.Padding(0, 4, 0, 10), s.Height(34), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Radius(theme.Radius))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if field.FocusWithin() {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			field.Border(1, s.Palette.Accent)
		} else if field.Hovered() {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			field.Border(1, theme.Border.Mix(theme.Text, 0.25))
		}
		field.Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.commitSummary in a *ui.Signal and pass it
			summaryInput := recordedField(ui.TextInput(&a.commitSummary)).Style(s.Grow(1), s.MinWidth(0), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Padding(0), s.Height(30)).
				Label(tr("Commit message")).
				Placeholder(tr("Commit message"))
			richTooltip(summaryInput, richTip{Title: tr("Commit message"), Body: trf("Commits on '%s'", on), Shortcut: "Ctrl+Enter"})
			flatIconButton("Write a longer commit message", "Open the commit form with a description", expandIcon, 14, 5,
				a.actionBusy, func() { a.showCommitForm = true })
		})
		commit := navPrimaryButton(tr("Commit")).Style(s.NoShrink(true)).Disabled(!a.canCommit())
		if a.commitBlockedByOperation() {
			richTooltip(commit, richTip{Title: tr("Commit is unavailable"),
				Body: trf("A %s is in progress. Use Continue above: it makes the commit for you.", a.snapshot.Operation)})
		} else {
			richTooltip(commit, richTip{Title: tr("Commit the staged changes"), Shortcut: "Ctrl+Enter"})
		}
		commit.OnClick(func() {
			a.beginCommit()
		})
	})
}

// canCommit reports whether there is a message and staged files to commit.
func (a *app) canCommit() bool {
	// A merge with conflicts left cannot be committed, whatever else is staged:
	// Git refuses, so the button says so up front.
	if a.mergeInProgress() && hasConflictedFiles(a.snapshot.Files) {
		return false
	}
	return !a.actionBusy && !a.commitBlockedByOperation() && strings.TrimSpace(a.commitSummary) != "" &&
		(hasStagedFiles(a.snapshot.Files) || a.mergeCommitReady())
}

// changesFilter is the quick file search and the untracked files toggle.
func (a *app) changesFilter() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.fileSearch in a *ui.Signal and pass it
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		recordedField(ui.SearchField(&a.fileSearch)).Bind(&a.sectionSearch[sectionChanges]).
			Label(tr("Search files")).
			Placeholder(tr("Search files")).
			Style(s.Grow(1))
		a.searchNavigationButtons(strings.TrimSpace(a.fileSearch) != "")
		a.changesFilterPopover()
	})
}

// reviewFilterRow holds review progress and traversal outside the crowded
// panel header. Its filter is content-current, not a second staging filter.
func (a *app) reviewFilterRow() {
	c := ui.Current()
	reviewed, total := a.reviewProgress()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(trf("%d/%d reviewed", reviewed, total)).
			Style(s.FontSize(c.Theme().FontSize-1), s.TextColor(s.Palette.TextMuted)).
			Tooltip(tr(reviewLocalStatusMessage) + " " + tr("Changed content automatically becomes unreviewed"))
		ui.Spacer().Style(s.Grow(1))
		flatIconButton("Next unreviewed", "Go to the next unreviewed file (Shift+R)", chevronDownIcon, 14, 4,
			!a.hasUnreviewedFiles(), a.selectNextUnreviewed)
	})
}

// changeHeaderRoomyWidth is the width a section header needs to show the count of
// the chosen files beside the batch menu.
const changeHeaderRoomyWidth = float32(340)

// changeHeaderRow keeps the section chevron, title, file count and actions
// visible while the list scrolls.
func (a *app) changeHeaderRow(title string, icon *ui.SVG, count int, open bool, section changeSection) {
	c := ui.Current()
	theme := c.Theme()
	arrow, toggleLabel := "▾", trf("Collapse %s", tr(title))
	if !open {
		arrow, toggleLabel = "▸", trf("Expand %s", tr(title))
	}
	header := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Background(s.Palette.
		Surface), s.Radius(theme.Radius))
	// A narrow list leaves out what it cannot fit instead of running past the bar.
	roomy := a.headerHasRoom(header, changeHeaderRoomyWidth)
	header.Children(func() {
		toggle := navButtonBase().Style(s.Grow(1), s.Gap(8), s.Align(s.Center), s.Padding(5, 8)).
			Label(toggleLabel).Tooltip(toggleLabel)
		toggle.Children(func() {
			ui.Text(arrow).Style(s.TextColor(s.Palette.TextMuted))
			iconColor := s.Palette.Accent
			if section == changeSectionMerge {
				iconColor = s.Palette.Danger
			}
			ui.Icon(icon).Style(s.FontSize(14), s.TextColor(iconColor))
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
			ui.Spacer().Style(s.Grow(1))
			ui.Badge(fmt.Sprintf("%d", count))
		})
		toggle.OnClick(func() {
			switch section {
			case changeSectionMerge:
				a.mergeExpanded = !a.mergeExpanded
			case changeSectionStaged:
				a.stagedExpanded = !a.stagedExpanded
			default:
				a.changesExpanded = !a.changesExpanded
			}
		})
		// The merge changes are resolved file by file, so their header has
		// no action on them all. Each other section carries the action on
		// its own files, as Source Control does: the staged list offers to
		// unstage them all, and the changes list to stage or throw them all
		// away.
		if section == changeSectionMerge {
			return
		}
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(5, 8, 5, 0)).Children(func() {
			if section == changeSectionChanges {
				a.changeSelectionControls(roomy)
			}
			if section == changeSectionStaged {
				flatIconButton("Stash staged changes", "Stash the staged files, leaving the rest in the tree", stashIcon, 14, 4,
					a.actionBusy || !hasStagedFiles(a.snapshot.Files), a.stashStagedChanges)
				unstageAllTooltip := "Unstage every file"
				_, narrowed := a.shownSectionFiles(true)
				if narrowed {
					unstageAllTooltip = "Unstage the files this filter shows"
				}
				if a.hasRestorableFileRecovery() {
					unstageAllTooltip = "Restore resolved conflicts individually before unstaging all files"
				}
				unstageAllLabel := "Unstage all changes"
				if narrowed {
					unstageAllLabel = "Unstage matching changes"
				}
				flatIconButton(unstageAllLabel, unstageAllTooltip, unstageIcon, 14, 4,
					a.actionBusy || !hasStagedFiles(a.snapshot.Files) || a.hasRestorableFileRecovery(), a.unstageAllShown)
				return
			}
			if section == changeSectionChanges && a.changeSelectionMode {
				// The batch menu stages, stashes and discards the files chosen.
				return
			}
			stageAllTooltip := "Stage every change"
			stageAllLabel := "Stage all changes"
			_, narrowed := a.shownSectionFiles(false)
			if narrowed {
				stageAllTooltip = "Stage the files this filter shows"
				stageAllLabel = "Stage matching changes"
			}
			flatIconButton(stageAllLabel, stageAllTooltip, stageIcon, 14, 4,
				a.actionBusy || !hasUnstagedFiles(a.snapshot.Files), a.stageAllShown)
			discardAllTooltip := "Discard every change"
			if a.changesNarrowed() {
				// Unlike Stage, Discard does not follow the filter: say so.
				discardAllTooltip = "Discard every change, including the files this filter hides"
			}
			flatIconButton("Discard all changes", discardAllTooltip, undoIcon, 14, 4,
				a.actionBusy || count == 0, a.confirmDiscardAllChanges)
		})
	})
}

// changeFileRow is one changed file: its path, the icons that stage, unstage
// or discard it, and its status at the row's end. A conflicted file offers a
// side instead, and staging it marks it resolved. A click on the row opens its
// diff.
func (a *app) changeFileRow(row ui.ListRow, change changeRow, index int, guides treeGuideLayout) {
	theme := row.Context.Theme()
	item := change.fileTreeRow()
	if change.isDirectory() {
		directory := a.fileTreeDirectoryRow(row.Context, fileTreeChangesScope, item, row.Selected(), func() {
			a.selectedFile = index
			a.resetFileDiff()
		})
		guides.decorate(directory, item, row)
		return
	}
	file := change.file
	services := row.Context.Services()
	// The room at the end keeps the list's scroll bar, which shows while the
	// pointer is on the row, off the path and the status letter.
	// TODO(mygo 1.0): .Padding(8 + scrollbarGutter(theme)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	element := ui.Row(row.Context).Style(s.Gap(8), s.Align(s.Center), s.Padding(5, 8+scrollbarGutter(theme), 5, float32(8+16*change.depth)))
	// The row keeps room for its actions at rest: where the font's line is
	// shorter than an action button, as 14pt text on macOS, showing them on
	// hover would otherwise grow the row and jump the list.
	// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
	element.MinHeight(rowIconButtonHeight(theme) + 2*5)
	guides.decorate(element, item, row)
	// The row's actions show on the pointer's row, or the chosen one, so the
	// path keeps its room at rest, as in VS Code's Source Control view.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	reveal := element.Hovered() || row.Selected()
	a.pinDiffTabOnDoubleClick(element, file.Path)
	element.Children(func() {
		a.changeSelectionCheckbox(row.Context, file.Path)
		fileTypeMark(row.Context, file.Path, 13, row.Selected())
		displayPath := file.Path
		if a.fileTreeMode {
			parts := strings.Split(file.Path, "/")
			displayPath = parts[len(parts)-1]
		}
		ui.Column(row.Context).Style(s.Gap(1), s.Grow(1)).Children(func() {
			if directory := path.Dir(file.Path); !a.fileTreeMode && directory != "." {
				// A flat list shows the name first and the folder after it, so
				// a narrow pane cuts the folder, never the name.
				ui.Row(row.Context).Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(row.Context, path.Base(file.Path)).Style(s.SingleLine(true), s.NoShrink(true)).Tooltip(file.Path)
					// TODO(mygo 1.0): .TextColor(secondaryRowColor(theme, row)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(row.Context, directory).Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true), s.FontSize(theme.FontSize-1)).Tooltip(file.Path)
				})
			} else {
				ui.Text(row.Context, displayPath).Style(s.SingleLine(true)).Tooltip(file.Path)
			}
			if file.PreviousPath != "" {
				// TODO(mygo 1.0): .TextColor(secondaryRowColor(theme, row)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(row.Context, tr("from %s"), file.PreviousPath).
					Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true))
			}
		})
		if a.review.mode && row.Selected() {
			reviewLabel := trf("Mark reviewed %s", file.Path)
			reviewIcon := markReviewedIcon
			if a.review.files[file.Path] {
				reviewLabel = trf("Mark unreviewed %s", file.Path)
				reviewIcon = markUnreviewedIcon
			}
			rowIconButton(row.Context, reviewLabel, reviewActionTooltip(), reviewIcon, func() {
				a.setFileReviewed(file, !a.review.files[file.Path])
			})
		} else if a.review.mode && a.review.files[file.Path] {
			// Badge builds its text before TextColor can be chained onto it. Build
			// this small pill directly so its label gets the contrasting
			// foreground instead of inheriting the row's success green.
			// TODO(mygo 1.0): .Padding(theme.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(theme.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row(row.Context).Style(s.Padding(0, theme.Space(1.5)), s.Radius(999), s.Background(theme.Success), s.NoShrink(true)).
				Tooltip(tr(reviewLocalStatusMessage)).Children(func() {
				// TODO(mygo 1.0): .FontSize(theme.FontSize - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(row.Context, tr("Reviewed")).Style(s.FontSize(theme.FontSize-2), s.TextColor(theme.Background), s.SingleLine(true))
			})
		}
		if file.HasMergeConflicts {
			if reveal {
				rowIconButton(row.Context, trf("Use current %s", file.Path), "Resolve with the current side", useCurrentIcon, func() {
					a.resolveConflictFile(file, true)
				})
				rowIconButton(row.Context, trf("Use incoming %s", file.Path), "Resolve with the incoming side", useIncomingIcon, func() {
					a.resolveConflictFile(file, false)
				})
				rowIconButton(row.Context, trf("Mark resolved %s", file.Path), "Mark resolved by staging the file as it is", commitIcon, func() {
					a.beginStageFile(file, true)
				})
			} else {
				// TODO(mygo 1.0): .Background(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Badge(row.Context, tr("Conflict")).Style(s.Background(theme.Danger), s.TextColor(s.Hex("#ffffff")))
			}
		} else {
			// In a narrow list the +/- counts would push the name out; they come
			// back with the pane's width, and the diff header still has them.
			if w := element.Bounds().W; w == 0 || w >= changeRowStatsMinWidth {
				fileDiffStatCounts(row.Context, file.Path, file.LinesAdded, file.LinesDeleted, row.Selected())
			}
			if reveal {
				if change.staged {
					// Whole-file resolution keeps its original unresolved record in
					// the staged context, next to the operation's recovery actions.
					if recovery, ok := a.latestFileRecovery(file.Path, true); ok {
						rowIconButton(row.Context, trf("Restore unresolved %s", file.Path),
							"Restore the original conflict markers and index stages 1/2/3", softResetIcon, func() {
								a.confirmRestoreFileRecovery(recovery)
							})
					}
					// A staged row offers only unstage: discarding there would
					// throw away the index and working tree at once, so the
					// action stays in the row's context menu.
					rowIconButton(row.Context, trf("Unstage %s", file.Path), "Unstage this file", unstageIcon, func() {
						a.beginStageFile(file, false)
					})
				} else {
					rowIconButton(row.Context, trf("Stage %s", file.Path), "Stage this file", stageIcon, func() {
						a.beginStageFile(file, true)
					})
					rowIconButton(row.Context, trf("Discard %s", file.Path), "Discard changes", undoIcon, func() {
						a.confirmDiscardFile(file)
					})
				}
			}
		}
		statusSlot(row.Context, changeStatusLetter(change),
			rowStatusColor(theme, row, statusColor(theme, file)))
	})
	// In batch mode a click anywhere on the row checks it.
	// TODO(mygo 1.0): RowClicked() is gone: use the collection's OnActivate or a row's OnClick
	// TODO(mygo 1.0): RowDoubleClicked is gone: the collection's .OnActivate(func(item T) { … }) runs on a double click and on Enter
	if a.changeSelectionMode && !a.actionBusy && (element.RowClicked() || element.RowDoubleClicked()) {
		a.toggleChangeForBatch(file.Path)
	}
	// A right-click chooses the row first, so the highlight names the file the
	// menu acts on.
	element.ObserveInput(a.rightClickChooses(func() { a.selectedFile = index })).
		PopoverMenu(func(m *ui.Menu) { a.fileRowMenu(m, index, services) })
}

// displayPathFor is the path a file row shows: the file's name in tree mode,
// where its folders are rows of their own.
func displayPathFor(tree bool, path string) string {
	if !tree {
		return path
	}
	parts := strings.Split(path, "/")
	return parts[len(parts)-1]
}

// changeStatusLetter is the one letter a change wears at the row's end. The
// section already says whether the change is staged, so the side's letter of
// Git's two-character code is enough; a file Git does not track yet reads as
// U and a conflict as !, as VS Code does.
func changeStatusLetter(change changeRow) string {
	file := change.file
	if file.HasMergeConflicts {
		return "!"
	}
	status := file.Status
	letter := byte(0)
	switch {
	case change.staged && status != "":
		letter = status[0]
	case !change.staged && len(status) > 1:
		letter = status[1]
	case status != "":
		letter = status[0]
	}
	switch letter {
	case '?':
		return "U"
	case ' ':
		letter = 0
	}
	if letter == 0 {
		switch {
		case file.Added:
			return "A"
		case file.Deleted:
			return "D"
		}
		return "M"
	}
	return string(letter)
}

// resolveConflictFile replaces a conflicted file with one side and stages it,
// which is how Git records that the conflict is resolved.
func (a *app) resolveConflictFile(file repository.File, current bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	side := tr("Use incoming")
	if current {
		side = tr("Use current")
	}
	a.confirmAttention("Resolve conflict", file.Path+"\n"+side, "This replaces the entire conflicted file with the chosen side and stages it. Manual resolutions in the file may be lost.", func() {
		a.beginRepositoryAction(file.Path, func(ctx context.Context, session repository.Session) error {
			return runFileRecoveryMutation(ctx, session, file.Path, func() error {
				return requireChangesSession(session).ResolveConflict(ctx, file, current)
			})
		}, nil)
	})
}

// beginStageFile stages or unstages one file, whichever row asked for it.
func (a *app) beginStageFile(file repository.File, stage bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	// Unstaging a resolved conflict is an ordinary unstage: the file goes back to
	// the Changes list with its resolved content. Getting the original conflict
	// back is the separate Restore unresolved action.
	var mutationSerial uint64
	if stage && file.HasMergeConflicts {
		mutationSerial = a.beginFileMutation()
	}
	generation := a.generation
	a.beginRepositoryAction(file.Path, func(ctx context.Context, session repository.Session) error {
		if stage {
			if file.HasMergeConflicts {
				return runFileRecoveryMutation(ctx, session, file.Path, func() error {
					return requireChangesSession(session).Stage(ctx, file)
				}, func() {
					a.acceptFileMutation(mutationSerial, generation)
				})
			}
			return requireChangesSession(session).Stage(ctx, file)
		}
		return requireChangesSession(session).Unstage(ctx, file)
	}, func() {
		if stage {
			a.notifyUndoable(trf("Staged %s", file.Path))
		} else {
			a.notifyUndoable(trf("Unstaged %s", file.Path))
		}
	})
}

// iconButton is a compact panel button showing an icon, with an accessible
// label and the same Tooltip in enabled and disabled states.
func iconButton(label, tooltip string, icon *ui.SVG, disabled bool, run func()) {
	renderActionControl(actionControl{
		label: label, tooltip: tooltip, icon: icon, disabled: disabled, run: run,
	}, false)
}

// rowIconButton is the small flat icon button of a file row. Its padding and
// glyph are sized to fit the row's line, so revealing it on hover does not
// change the row's height.
// rowIconButtonHeight is how tall rowIconButton draws: its icon and padding.
func rowIconButtonHeight(theme *ui.Theme) float32 {
	return rowActionIconSize(theme) + 2*rowIconButtonPadding
}

const rowIconButtonPadding = 2

func rowIconButton(label, tooltip string, icon *ui.SVG, run func()) {
	c := ui.Current()
	button := navButtonBase().Style(s.Padding(rowIconButtonPadding))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr(label)).Tooltip(tr(tooltip)).Clicked()
	button.Children(func() {
		// TODO(mygo 1.0): .FontSize(rowActionIconSize(c.Theme())) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon).Style(s.FontSize(rowActionIconSize(c.Theme())))
	})
	if clicked {
		run()
	}
}

// changeRowStatsMinWidth is how wide a Changes row must be to keep its +/-
// counts while the pointer is elsewhere.
const changeRowStatsMinWidth = float32(300)

// changesNarrowed reports whether the file search or a filter is on.
func (a *app) changesNarrowed() bool {
	return strings.TrimSpace(a.fileSearch) != "" || a.changesFileFiltersActive()
}

// shownChangeFiles is how many different files the Changes list shows now.
func (a *app) shownChangeFiles() int {
	seen := map[string]bool{}
	for _, row := range a.changeRows {
		if row.isFile() {
			seen[row.file.Path] = true
		}
	}
	return len(seen)
}

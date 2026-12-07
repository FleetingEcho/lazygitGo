package app

import (
	"context"
	"strings"
	"time"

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
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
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
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
}

// mergeSectionSplit puts the merge changes above the staged ones with a line
// between them, so each keeps its own height and scrolls on its own. The line
// is only there while a merge has conflicts to show.
//
// maxRows is how many conflicts the section shows before it scrolls: a folded
// Changes section leaves the room, so the conflicts take more of it.
func (a *app) mergeSectionSplit(sections changeSections, available float32, maxRows int) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
}

// mergeSectionView is the merge changes section, when the branch has one: it
// is only there while files are conflicted.
func (a *app) mergeSectionView(sections changeSections, fill bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
}

// stagedSectionView is the staged changes section, which always shows its
// header even with no file.
func (a *app) stagedSectionView(sections changeSections, fill bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
}

// changesSectionView is the changes section, which always shows its header
// even with no file.
func (a *app) changesSectionView(sections changeSections, fill bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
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

// changeSectionView is one collapsible section of the Changes panel: a header
// that never scrolls, then its files in a list of their own. A section that
// fills takes the room its pane gives it, and its list scrolls under its
// header; one that does not takes the height of its rows, up to a limit.
func (a *app) changeSectionView(title string, icon *ui.SVG, count int, rows []changeRow, state *listState, base int, expanded bool, section changeSection, fill bool) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
	return *new(ui.Element)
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
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
}

func plural(n int) string {
	return pluralS(n)
}

// changesHeader is the panel's title row: the count of changed files, then
// the actions of the whole section as flat icons that show their face on
// hover, as VS Code's Source Control view shows them.
func (a *app) changesHeader() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
}

// commitBox keeps the commit message and action on one line. The destination
// branch stays in the input tooltip instead of spending a second row on text.
func (a *app) commitBox() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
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
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
}

// reviewFilterRow holds review progress and traversal outside the crowded
// panel header. Its filter is content-current, not a second staging filter.
func (a *app) reviewFilterRow() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
}

// changeHeaderRoomyWidth is the width a section header needs to show the count of
// the chosen files beside the batch menu.
const changeHeaderRoomyWidth = float32(340)

// changeHeaderRow keeps the section chevron, title, file count and actions
// visible while the list scrolls.
func (a *app) changeHeaderRow(title string, icon *ui.SVG, count int, open bool, section changeSection) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
}

// changeFileRow is one changed file: its path, the icons that stage, unstage
// or discard it, and its status at the row's end. A conflicted file offers a
// side instead, and staging it marks it resolved. A click on the row opens its
// diff.
func (a *app) changeFileRow(row ui.ListRow, change changeRow, index int, guides treeGuideLayout) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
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
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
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
	// uiport: stub. Original: git show a64f6cf:internal/app/view_changes.go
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

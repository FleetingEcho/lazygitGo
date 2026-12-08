package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type keyboardPane struct {
	id     string
	handle *ui.Element
	seq    int
}

func (a *app) keyboardPane(id string, e ui.Element) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
	return *new(ui.Element)
}

// keyboardPaneRing is keyboardPane; ring says whether the pane draws its own
// focus outline, which a bar leaves to its buttons.
func (a *app) keyboardPaneRing(id string, e ui.Element, ring bool) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
	return *new(ui.Element)
}

func (a *app) keyboardListID(s *listState) string {
	switch s {
	case &a.navList:
		return "sidebar"
	case &a.fileList:
		return "changes"
	case &a.stagedList:
		return "staged"
	case &a.mergeList:
		return "conflicts"
	case &a.commitList:
		return "commits"
	case &a.commitFileList:
		return "commit-files"
	case &a.branchList:
		return "branches"
	case &a.branchCommitList:
		return "branch-commits"
	case &a.branchCommitFileList:
		return "branch-files"
	case &a.remoteList:
		return "remotes"
	case &a.remoteBranches, &a.branchRemoteList:
		return "remote-branches"
	case &a.stashList:
		return "stashes"
	case &a.stashFileList:
		return "stash-files"
	case &a.tagList:
		return "tags"
	case &a.worktreeList:
		return "worktrees"
	case &a.submoduleList:
		return "submodules"
	case &a.reflogList:
		return "reflog"
	case &a.code.list:
		return "code-files"
	case &a.code.searchList:
		return "code-results"
	case &a.fileHistoryList:
		return "file-history"
	case &a.fileHistoryFileList:
		return "file-history-files"
	case &a.compare.list:
		return "comparison-files"
	case &a.compare.commits.list:
		return "comparison-commits"
	case &a.compare.commits.fileList:
		return "comparison-commit-files"
	case &a.diffFullscreenFileList:
		return "fullscreen-files"
	}
	return fmt.Sprintf("list:%p", s)
}

// Register before Rows: a list remains the same widget, with the toolkit's
// arrow-key selection, accessibility, scrolling, Tab and context-menu support.
func (a *app) keyboardList(s *listState, n int) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
	return *new(ui.Element)
}

// paneReturnsToSidebar are the panes at the top of a page: Left from them goes
// back to the workspace sidebar.
var paneReturnsToSidebar = map[string]bool{
	"commits": true, "branches": true, "remotes": true, "stashes": true,
	"tags": true, "worktrees": true, "submodules": true, "reflog": true,
	"overview": true, "changes-empty": true, "changes": true, "staged": true,
	"conflicts": true, "comparison-files": true,
}

// paneChild is the pane Right (and Enter) leads into from a pane: a list into
// its details, the details into the diff.
var paneChild = map[string]string{
	"changes": "diff", "staged": "diff", "conflicts": "diff",
	"commits": "commit-files", "commit-files": "history-diff",
	"branches": "branch-commits", "branch-commits": "branch-files", "branch-files": "branch-diff",
	"remotes": "remote-branches", "remote-branches": "branch-commits",
	"stashes": "stash-files", "stash-files": "stash-diff",
	"file-history": "file-history-files", "file-history-files": "file-history-diff",
	"comparison-files": "comparison-diff",
}

// paneParent is the pane Left (and Escape) goes back to. Where two panes lead
// into one (branch-commits), keyboardOrigin remembers which one did.
var paneParent = map[string]string{
	"diff": "changes", "history-diff": "commit-files", "commit-files": "commits",
	"branch-diff": "branch-files", "branch-files": "branch-commits", "branch-commits": "branches",
	"remote-branches": "remotes", "stash-diff": "stash-files", "stash-files": "stashes",
	"file-history-diff": "file-history-files", "file-history-files": "file-history",
	"comparison-diff": "comparison-files",
}

// keyboardTreePane reports whether the pane's rows can be folders that Left and
// Right close and open.
func keyboardTreePane(id string) bool {
	switch id {
	case "changes", "staged", "conflicts", "commit-files", "branch-files", "stash-files",
		"code-files", "comparison-files", "comparison-commit-files":
		return true
	}
	return false
}

// keyboardPanesLoading reports whether a pane the focus is heading for may
// simply not have been drawn yet because its data is still loading.
func (a *app) keyboardPanesLoading() bool {
	return a.commitFilesLoading || a.branchCommitsLoading || a.branchCommitFilesLoading || a.stashFilesLoading || a.fileHistoryLoading || a.commitDiffLoading || a.branchCommitDiffLoading || a.stashDiffLoading || a.diffLoading || a.compare.filesLoading || a.compare.diffLoading
}

func (a *app) keyboardPaneVisible(id string) bool {
	return slices.ContainsFunc(a.visibleKeyboardPanes(), func(p keyboardPane) bool { return p.id == id })
}

// keyboardParent is the pane to go back to from id, or "" for a page's first
// pane. The pane that led into id wins when it is still on screen.
func (a *app) keyboardParent(id string) string {
	if from := a.keyboardOrigin[id]; from != "" && from != id && a.keyboardPaneVisible(from) {
		return from
	}
	return paneParent[id]
}

// keyboardGo moves the focus from one pane to another and remembers where it
// came from, so going back returns there.
func (a *app) keyboardGo(from, to string) {
	if a.keyboardOrigin == nil {
		a.keyboardOrigin = map[string]string{}
	}
	a.keyboardOrigin[to] = from
	a.keyboardFocusVisible = true
	a.keyboardFocus = to
}

// keyboardRight opens a closed folder; otherwise it goes on into the pane the
// chosen row leads to. An open folder steps onto its first row.
func (a *app) keyboardRight(id string, s *listState, n int) {
	if scope, dir := a.keyboardDirectory(id); dir != "" {
		if a.fileTreeCollapsed[fileTreeCollapseKey(scope, dir)] {
			a.toggleFileTreeDirectory(scope, dir)
		} else if s != nil {
			a.moveKeyboardList(s, n, 1)
		}
		return
	}
	child := paneChild[id]
	if child == "" || !a.keyboardPaneVisible(child) && !a.keyboardPanesLoading() {
		// No pane the row leads into: the region to the right.
		a.regionMove(id, 1, 0, -1)
		return
	}
	if s != nil && s.Selected != nil && *s.Selected < 0 && n > 0 {
		*s.Selected = 0
		if a.keyboardMoved == nil {
			a.keyboardMoved = map[*listState]bool{}
		}
		a.keyboardMoved[s] = true
	}
	a.keyboardGo(id, child)
}

// keyboardLeft closes an open folder; otherwise it goes back to the pane that
// led here, or to the workspace sidebar from a page's first pane.
func (a *app) keyboardLeft(id string) {
	if scope, dir := a.keyboardDirectory(id); dir != "" && !a.fileTreeCollapsed[fileTreeCollapseKey(scope, dir)] {
		a.toggleFileTreeDirectory(scope, dir)
		return
	}
	if parent := a.keyboardParent(id); parent != "" && a.keyboardPaneVisible(parent) {
		a.keyboardGo("", parent)
		return
	}
	if paneReturnsToSidebar[id] && !a.navPaneCollapsed && !a.editorOnlyWorkspace() {
		a.keyboardGo("", "sidebar")
		return
	}
	// No pane that led here: the region to the left.
	a.regionMove(id, -1, 0, -1)
}

// registerPaneSideKeys makes the arrows move between panes: Right goes into
// the page from the sidebar and on into the details, Left goes back.
func (a *app) registerPaneSideKeys(e ui.Element, id string, s *listState, n int) {
	if id == "sidebar" {
		a.onElementShortcut(e, 0, ui.KeyRight, shortcut("sidebar/enter-page", "Right", tr("Move into the page")), a.sidebarIntoPage)
		return
	}
	tree := keyboardTreePane(id)
	if paneChild[id] != "" || tree || a.canRegionMove(id, 1, 0) {
		a.onElementShortcut(e, 0, ui.KeyRight, shortcut("page/into-details", "Right", tr("Open the folder or move into the details")), func() { a.keyboardRight(id, s, n) })
	}
	if paneParent[id] != "" || paneReturnsToSidebar[id] || tree || a.canRegionMove(id, -1, 0) {
		a.onElementShortcut(e, 0, ui.KeyLeft, shortcut("page/back", "Left", tr("Close the folder or move back to the list")), func() { a.keyboardLeft(id) })
	}
}

// sidebarIntoPage is Right from the workspace sidebar: into the page's main
// pane; on a page without one, as Compare refs before a comparison, into the
// page's first region in reading order, its first field or row of buttons;
// and else to the region to the right. Never past the page, to the window's
// toolbar or status bar.
func (a *app) sidebarIntoPage() {
	// The last frame's panes, whole: this runs as the frame is built, when
	// the page's panes, built after the sidebar, are not there yet. Their
	// build order matches the rows', from the same frame.
	panes := a.keyboardPrevious
	if len(panes) == 0 {
		panes = a.keyboardPanes
	}
	if primary := a.primaryKeyboardPane(); primary != "" && primary != "sidebar" &&
		slices.ContainsFunc(panes, func(p keyboardPane) bool { return p.id == primary }) {
		a.keyboardGo("sidebar", primary)
		return
	}
	at := slices.IndexFunc(panes, func(p keyboardPane) bool { return p.id == "sidebar" })
	if at < 0 {
		a.regionMove("sidebar", 1, 0, -1)
		return
	}
	after := panes[at].seq
	frames := []ui.Rect{a.keyboardRectsPrev["toolbar"], a.keyboardRectsPrev["status"]}
	inFrame := func(r ui.Rect) bool {
		for _, f := range frames {
			if f.W > 0 && contains(f, r) {
				return true
			}
		}
		return false
	}
	// The first stop built after the sidebar: the page draws its content
	// after the sidebar and before the status bar.
	first, firstSeq := "", 0
	for _, p := range panes[at+1:] {
		if !frameRegions[p.id] && (first == "" || p.seq < firstSeq) {
			first, firstSeq = p.id, p.seq
		}
	}
	for n, r := range a.buttonRows {
		if r.seq > after && !inFrame(r.rect) && (first == "" || r.seq < firstSeq) {
			first, firstSeq = rowKey(n), r.seq
		}
	}
	switch n, isRow := parseRowKey(first); {
	case isRow:
		a.focusButton(a.rowEntryButton(n, 1), 1)
	case first != "":
		a.keyboardGo("sidebar", first)
	default:
		a.regionMove("sidebar", 1, 0, -1)
	}
}

func (a *app) moveKeyboardList(s *listState, n, delta int) {
	if s.Selected == nil || n == 0 {
		return
	}
	selected := max(0, min(n-1, *s.Selected+delta))
	if selected == *s.Selected {
		return
	}
	*s.Selected = selected
	// Several views derive their row index from a source selection before they
	// build the list. Update that source now, so the next build cannot undo j/k.
	switch s {
	case &a.fileList, &a.stagedList, &a.mergeList:
		sections := splitChangeRows(a.changeRows)
		base := sections.changesBase
		if s == &a.stagedList {
			base = sections.stagedBase
		}
		if s == &a.mergeList {
			base = sections.mergeBase
		}
		if base >= 0 {
			a.selectedFile = base + selected
		}
	case &a.navList:
		if section, ok := a.navRow(selected); ok {
			a.setWorkspaceTab(section)
		}
	case &a.branchList:
		a.selectBranchRow(selected)
	case &a.branchRemoteList:
		a.selectBranchRemoteRow(selected)
	case &a.remoteList:
		a.selectRemoteRow(selected)
	case &a.remoteBranches:
		a.selectRemoteBranchRow(selected)
	case &a.stashList:
		a.selectStashRow(selected)
	case &a.stashFileList:
		a.selectStashFileRow(selected)
	case &a.tagList:
		a.selectTagRow(selected)
	case &a.worktreeList:
		a.selectWorktreeRow(selected)
	case &a.submoduleList:
		a.selectSubmoduleRow(selected)
	case &a.reflogList:
		a.selectReflogRow(selected)
	case &a.code.list:
		a.selectCodeRow(selected)
	case &a.diffFullscreenFileList:
		if selected < len(a.diffFullscreenRows) {
			a.diffFullscreenRows[selected].choose()
		}
	case &a.commitFileList:
		a.selectCommitFileRow(selected)
	case &a.branchCommitFileList:
		a.selectBranchCommitFileRow(selected)
	case &a.compare.list:
		a.selectCompareFileRow(selected)
	}
	s.ScrollIntoView(selected)
	if a.keyboardMoved == nil {
		a.keyboardMoved = map[*listState]bool{}
	}
	a.keyboardMoved[s] = true
}

func (a *app) keyboardListChanged(s *listState, e ui.Element) bool {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
	return *new(bool)
}

func (a *app) visibleKeyboardPanes() []keyboardPane {
	panes := a.keyboardPanes
	if len(panes) == 0 {
		panes = a.keyboardPrevious
	}
	if !a.diffFullscreen && !a.branchFullscreen {
		return panes
	}
	visible := make([]keyboardPane, 0, len(panes))
	for _, pane := range panes {
		shown := false
		switch {
		case a.diffFullscreen:
			shown = strings.HasPrefix(pane.id, "fullscreen-")
		case a.branchFullscreen:
			shown = strings.HasPrefix(pane.id, "branch-")
		}
		if shown {
			visible = append(visible, pane)
		}
	}
	return visible
}

func (a *app) focusedKeyboardPane() string {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
	return *new(string)
}

// cycleKeyboardPane is F6: it moves between the panels, not along their rows
// of buttons, which Tab visits as well.
func (a *app) cycleKeyboardPane(delta int) {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
}

func (a *app) cycleKeyboardPaneFrom(current string, delta int) {
	a.cycleKeyboardStops(current, delta, false)
}

func (a *app) primaryKeyboardPane() string {
	if a.term.panelOpen {
		if active := a.activeTerminal(); active != nil {
			if active.searchOpen {
				return ""
			}
			return fmt.Sprintf("terminal-%d", active.id)
		}
	}
	switch a.workspaceTab {
	case sectionChanges:
		if !slices.ContainsFunc(a.changeRows, func(r changeRow) bool { return r.isFile() }) {
			return "changes-empty"
		}
		if len(a.mergeRows) > 0 && a.mergeExpanded {
			return "conflicts"
		}
		if len(a.stagedRows) > 0 && a.stagedExpanded {
			return "staged"
		}
		return "changes"
	case sectionHistory, sectionGraph:
		return "commits"
	case sectionBranches:
		return "branches"
	case sectionStash:
		return "stashes"
	case sectionTags:
		return "tags"
	case sectionWorktrees:
		return "worktrees"
	case sectionAgents:
		return "agent-tasks"
	case sectionSubmodules:
		return "submodules"
	case sectionReflog:
		return "reflog"
	case sectionCode:
		if a.code.sidebar == codeSidebarSearch {
			return "code-results"
		}
		return "code-files"
	case sectionCompare:
		return "comparison-files"
	case sectionOverview:
		for _, p := range a.visibleKeyboardPanes() {
			if strings.HasPrefix(p.id, "overview-") {
				return p.id
			}
		}
	}
	return "sidebar"
}

func (a *app) finishKeyboardFrame() {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
}

func (a *app) keyboardEnter(id string) {
	a.keyboardFocusVisible = true
	if a.keyboardToggleDirectory(id) {
		return
	}
	switch id {
	case "sidebar":
		if section, ok := a.navRow(a.navSelected); ok {
			a.setWorkspaceTab(section)
			a.keyboardFocus = a.primaryKeyboardPane()
		}
	case "changes", "staged", "conflicts":
		a.keyboardGo(id, "diff")
	case "commit-files":
		a.keyboardFocus = "history-diff"
	case "branch-files":
		a.keyboardFocus = "branch-diff"
	case "stash-files":
		a.keyboardFocus = "stash-diff"
	case "comparison-files":
		a.keyboardFocus = "comparison-diff"
	case "file-history-files":
		a.keyboardFocus = "file-history-diff"
	case "fullscreen-files":
		a.keyboardFocus = "fullscreen-diff"
	case "commits":
		a.keyboardFocus = "commit-files"
	case "branches":
		a.keyboardGo(id, "branch-commits")
	case "branch-commits":
		a.keyboardFocus = "branch-files"
	case "remotes":
		a.keyboardFocus = "remote-branches"
	case "remote-branches":
		a.keyboardGo(id, "branch-commits")
	case "stashes":
		a.keyboardFocus = "stash-files"
	case "file-history":
		a.keyboardFocus = "file-history-files"
	case "code-files":
		a.openSelectedCodeFile()
		a.keyboardFocus = "code-editor"
	case "code-results":
		if a.code.searchSelectedRow < 0 || a.code.searchSelectedRow >= len(a.code.searchRows) {
			return
		}
		item := a.code.searchRows[a.code.searchSelectedRow]
		if item.isFile() {
			a.toggleCodeSearchFile(item.path)
			return
		}
		if item.match >= 0 && item.match < len(a.code.searchResults) {
			a.openCodeSearchMatch(a.code.searchResults[item.match])
			a.keyboardFocus = "code-editor"
		}
	}
}

func (a *app) keyboardDiffViewer(state *editor.DiffState) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
	return *new(ui.Element)
}

// keyboardDiffViewerWithID draws a diff. A diff the pane shows (not the one in
// the full-window or zen view) carries the zen button floating at its top right.
func (a *app) keyboardDiffViewerWithID(state *editor.DiffState, override string) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
	return *new(ui.Element)
}

func (a *app) keyboardDiffViewerBody(state *editor.DiffState, override string) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
	return *new(ui.Element)
}

func keyboardPaneLabel(id string) string {
	switch id {
	case "sidebar":
		return "Workspace"
	case "changes":
		return "Changes"
	case "staged":
		return "Staged Changes"
	case "conflicts":
		return "Merge Changes"
	case "fullscreen-files":
		return "Changed files"
	case "commits", "branch-commits", "file-history", "comparison-commits":
		return "Commits"
	case "commit-files", "branch-files", "stash-files", "comparison-files", "file-history-files", "comparison-commit-files":
		return "Commit files"
	case "branches":
		return "Branches"
	case "remotes":
		return "Remotes"
	case "remote-branches":
		return "Remote branches"
	case "stashes":
		return "Stash"
	case "tags":
		return "Tags"
	case "worktrees":
		return "Worktrees"
	case "submodules":
		return "Submodules"
	case "reflog":
		return "Reflog"
	case "code-files":
		return "Files"
	case "code-results":
		return "Search results"
	case "overview":
		return "Overview"
	case "changes-empty":
		return "Changes"
	}
	return "Workspace"
}

// The list itself owns this menu as well as each row, so Shift+F10 works
// without tabbing into a row's child buttons or needing a mouse first.
func (a *app) keyboardListMenu(s *listState, m *ui.Menu) {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
}

// trackFocusedButton notes the button that has the focus at the end of each
// frame. It reports whether the one that had it at the last frame has gone,
// leaving nothing on the page focused: no button is drawn where it was, so the
// focus did not move away from it but lost its element. lost is where it was.
func (a *app) trackFocusedButton() (vanished bool, lost ui.Rect) {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
	return
}

func (a *app) keyboardBack() {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
}

func (a *app) selectKeyboardDiffLines(state *editor.DiffState, delta int, extend bool) {
	if !state.LineSelection {
		return
	}
	if state != a.diffState && !(state == a.commitDiffState && a.customPatchLineSelectionAvailable()) {
		return
	}
	if !a.lineSelectMode {
		a.startLineSelection()
	}
	selection, ok := state.SelectedLines()
	if delta > 0 {
		state.Run(editor.MoveDown)
	} else if delta < 0 {
		state.Run(editor.MoveUp)
	}
	line, side := state.CursorPos().Line, state.ActiveSide()
	if !extend || !ok || selection.Side != side {
		a.keyboardLineAnchor = line
	}
	selected := editor.DiffLineRange{Side: side, Start: min(a.keyboardLineAnchor, line), End: max(a.keyboardLineAnchor, line)}
	state.SetSelectedLines(selected, true)
	a.lineSelectRanges = []editor.DiffLineRange{selected}
	a.lineSelectRange, a.lineSelectHas = selected, true
}

// keyboardDirectory is the folder the chosen row of a tree pane stands for, and
// the scope that remembers whether it is closed; "" when the row is a file.
func (a *app) keyboardDirectory(id string) (scope, dir string) {
	switch id {
	case "changes", "staged", "conflicts":
		if a.selectedFile >= 0 && a.selectedFile < len(a.changeRows) && a.changeRows[a.selectedFile].isDirectory() {
			return fileTreeChangesScope, a.changeRows[a.selectedFile].directory
		}
	case "commit-files":
		return fileTreeCommitScope, selectedFileTreeDirectory(a.commitFileRows, a.selectedCommitFileRow)
	case "branch-files":
		return fileTreeBranchScope, selectedFileTreeDirectory(a.branchCommitFileRows, a.selectedBranchCommitFileRow)
	case "stash-files":
		return fileTreeStashScope, selectedFileTreeDirectory(a.stashFileRows, a.selectedStashFileRow)
	case "code-files":
		return codeFileTreeScope, selectedFileTreeDirectory(a.code.rows, a.code.selectedRow)
	case "comparison-files":
		return fileTreeCompareScope, selectedFileTreeDirectory(a.compare.fileRows, a.compare.selectedRow)
	case "comparison-commit-files":
		state := &a.compare.commits
		return fileTreeCompareCommitScope, selectedFileTreeDirectory(state.fileRows, state.selectedFileRow)
	}
	return "", ""
}

func (a *app) keyboardToggleDirectory(id string) bool {
	scope, dir := a.keyboardDirectory(id)
	if dir == "" {
		return false
	}
	a.toggleFileTreeDirectory(scope, dir)
	return true
}

// Tab leaves data panels as one unit instead of walking every virtual row's
// checkbox and action button. This is deliberately scoped to lists and
// read-only diffs: toolbars, forms, and editable text retain native Tab behavior.
func (a *app) keyboardPanelTabs(id string, e ui.Element) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
	return *new(ui.Element)
}

func (a *app) otherChangesDiffRow() int {
	change, ok := a.selectedChange()
	if !ok || change.merge {
		return -1
	}
	row := changeRowIndex(a.changeRows, change.file.Path, !change.staged)
	if row < 0 || a.changeRows[row].staged == change.staged {
		return -1
	}
	return row
}

// changesEmptyPane makes the Changes page's empty state a pane of its own, so
// the focus can enter the page by keyboard whether or not there are files.
func (a *app) changesEmptyPane(column ui.Element) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
	return *new(ui.Element)
}

// changesListPanes are the lists of the Changes page, which rows move between
// as files are staged, unstaged or resolved.
func changesListPane(id string) bool {
	return id == "changes" || id == "staged" || id == "conflicts"
}

// restoreChangesListFocus gives the keyboard back to a Changes list that lost
// it to its own rows moving. Stage All empties the changes list, and Unstage All
// the staged one; the list that held the keyboard is then not drawn, and the
// focus is left on nothing, where Down and the page's shortcuts reach no one
// until a click. The list that had it is focused again when it is still there,
// otherwise the page's first one. current is the pane that holds the focus now.
func (a *app) restoreChangesListFocus(current string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/keyboard_navigation.go
}

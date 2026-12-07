package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
type keyboardPane struct {
	id     string
	handle *ui.Handle
	seq    int
}

func (a *app) keyboardPane(id string, e ui.Element) ui.Element {
	return a.keyboardPaneRing(id, e, true)
}

// keyboardPaneRing is keyboardPane; ring says whether the pane draws its own
// focus outline, which a bar leaves to its buttons.
func (a *app) keyboardPaneRing(id string, e ui.Element, ring bool) ui.Element {
	if a.keyboardHandles == nil {
		// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
		a.keyboardHandles = map[string]*ui.Handle{}
	}
	handle := a.keyboardHandles[id]
	if handle == nil {
		handle = &ui.Handle{}
		a.keyboardHandles[id] = handle
	}
	a.keyboardSeq++
	a.keyboardPanes = append(a.keyboardPanes, keyboardPane{id, handle, a.keyboardSeq})
	// FocusWithin also reports pointer focus. Track the modality separately:
	// Handle.Focus does not set MyGo's focus-visible state for F6-style moves.
	focused := handle.FocusWithin()
	accent := style.Palette.Accent
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	out := e.Bind(handle).FocusRing(false).ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputKeyDown:
			a.keyboardFocusVisible = true
		case ui.InputPointerDown:
			a.keyboardFocusVisible = false
		}
		switch ev.Kind {
		case ui.InputPointerDown:
			a.lastInputPointer = true
		case ui.InputKeyDown:
			a.lastInputPointer = false
		}
	})
	if ring {
		out = out.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if focused && a.keyboardFocusVisible {
				p.Border(r, accent.Alpha(0.8), 1, 4)
			}
		})
	}
	if a.keyboardRects == nil {
		a.keyboardRects = map[string]ui.Rect{}
	}
	if r := out.LayoutBounds(); r.W > 0 {
		a.keyboardRects[id] = r
	}
	return out
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
func (a *app) keyboardListID(s *ui.ListState) string {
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

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// Register before Rows: a list remains the same widget, with the toolkit's
// arrow-key selection, accessibility, scrolling, Tab and context-menu support.
func (a *app) keyboardList(s *ui.ListState, n int) ui.Element {
	// Refreshing ordered rows must not dislodge the reader. MyGo keeps the
	// pixel/row offset for stable item keys while identity continues to follow
	// each item. Explicit navigation and dataset changes still call ScrollTo.
	c := ui.Current()
	s.KeepOffset = s.Key != nil
	id := a.keyboardListID(s)
	if a.listPaneIDs == nil {
		a.listPaneIDs = map[string]bool{}
	}
	a.listPaneIDs[id] = true
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key("keyboard-list:" + id)
	e := a.keyboardPanelTabs(id, a.keyboardPane(id, ui.List(s, n)).Label(tr(keyboardPaneLabel(id))))
	if (s == &a.fileList || s == &a.stagedList || s == &a.mergeList) && e.FocusWithin() && a.keyboardLastList != s {
		a.keyboardLastList = s
		if a.keyboardMoved == nil {
			a.keyboardMoved = map[*ui.ListState]bool{}
		}
		a.keyboardMoved[s] = true
	}
	if id != "sidebar" && id != "fullscreen-files" && id != "comparison-files" {
		e.PopoverMenu(func(m *ui.Menu) { a.keyboardListMenu(s, m) })
	}
	if !a.settings.DisableShortcuts {
		a.onElementShortcut(e, 0, ui.KeyJ, shortcut("list/"+id+"/next-j", "j", trf("Move down in %s", tr(keyboardPaneLabel(id)))), func() { a.moveKeyboardList(s, n, 1) })
		a.onElementShortcut(e, 0, ui.KeyK, shortcut("list/"+id+"/previous-k", "k", trf("Move up in %s", tr(keyboardPaneLabel(id)))), func() { a.moveKeyboardList(s, n, -1) })
		a.onElementSubmit(e, shortcut("list/"+id+"/activate", "Enter", trf("Open the chosen item in %s", tr(keyboardPaneLabel(id)))), func() {
			if s.Selected != nil && *s.Selected < 0 && n > 0 {
				*s.Selected = 0
				if a.keyboardMoved == nil {
					a.keyboardMoved = map[*ui.ListState]bool{}
				}
				a.keyboardMoved[s] = true
			}
			a.keyboardEnter(id)
		})
	}
	// The arrows between panes work whether or not the shortcuts are on.
	a.registerPaneSideKeys(e, id, s, n)
	// A list asks for Up and Down itself, so past its first and last rows the
	// key is asked for first, here, where the list has not yet taken it.
	if s.Selected != nil && *s.Selected <= 0 && a.canRegionMove(id, 0, -1) {
		def := shortcut("page/up-to-bar", "Up", tr("Move up to the buttons above"))
		e.DescribeShortcut(ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}, 0, ui.KeyUp)
		// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
		if e.Shortcut(0, ui.KeyUp) {
			a.invokeShortcut(def, shortcutCallback(func() { a.regionMove(id, 0, -1, -1) }))
		}
	}
	if s.Selected != nil && n > 0 && *s.Selected == n-1 && id != "sidebar" && a.canRegionMove(id, 0, 1) {
		def := shortcut("page/down-out", "Down", tr("Move down out of the list"))
		e.DescribeShortcut(ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}, 0, ui.KeyDown)
		if e.Shortcut(0, ui.KeyDown) {
			a.invokeShortcut(def, shortcutCallback(func() { a.regionMove(id, 0, 1, -1) }))
		}
	}
	return e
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

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// keyboardRight opens a closed folder; otherwise it goes on into the pane the
// chosen row leads to. An open folder steps onto its first row.
func (a *app) keyboardRight(id string, s *ui.ListState, n int) {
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
			a.keyboardMoved = map[*ui.ListState]bool{}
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

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// registerPaneSideKeys makes the arrows move between panes: Right goes into
// the page from the sidebar and on into the details, Left goes back.
func (a *app) registerPaneSideKeys(e ui.Element, id string, s *ui.ListState, n int) {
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

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
func (a *app) moveKeyboardList(s *ui.ListState, n, delta int) {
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
		a.keyboardMoved = map[*ui.ListState]bool{}
	}
	a.keyboardMoved[s] = true
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
func (a *app) keyboardListChanged(s *ui.ListState, e ui.Element) bool {
	moved := a.keyboardMoved[s]
	delete(a.keyboardMoved, s)
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	return e.Changed() || moved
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
	panes := a.visibleKeyboardPanes()
	for _, p := range panes {
		if p.handle.FocusWithin() {
			return p.id
		}
	}
	return ""
}

// cycleKeyboardPane is F6: it moves between the panels, not along their rows
// of buttons, which Tab visits as well.
func (a *app) cycleKeyboardPane(delta int) {
	current := a.focusedKeyboardPane()
	if current == "" {
		for i := range a.buttons {
			if a.buttons[i].handle.FocusWithin() {
				if row := a.rowIndexOf(i); row >= 0 {
					current = rowKey(row)
				}
				break
			}
		}
	}
	a.cycleKeyboardStops(current, delta, true)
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
	c := ui.Current()
	a.computeButtonRows()
	vanished, lost := a.trackFocusedButton()
	a.regionFocused = a.focusedRegion()
	paneModal := a.diffFullscreen || a.branchFullscreen
	if a.modalOpen() {
		if !a.keyboardModalWasOpen {
			a.keyboardModalReturn = a.keyboardLastPane
		}
		a.keyboardModalWasOpen = true
		if !paneModal {
			return
		}
	}
	if a.keyboardModalWasOpen && !a.modalOpen() {
		a.keyboardModalWasOpen = false
		if a.keyboardFocus == "" && a.focusedKeyboardPane() == "" {
			a.keyboardFocus = a.keyboardModalReturn
		}
	}
	a.keyboardCurrentGroup = a.keyboardActionGroup()
	current := a.focusedKeyboardPane()
	if current != "" {
		a.keyboardLastPane = current
	}
	if !paneModal && (!a.keyboardSectionKnown || a.keyboardSection != a.workspaceTab) {
		a.keyboardSectionKnown = true
		a.keyboardSection = a.workspaceTab
		if current != "sidebar" {
			a.keyboardFocus = a.primaryKeyboardPane()
		}
	}
	if a.settleButtonFocus() {
		return
	}
	a.restoreChangesListFocus(current)
	if vanished && a.keyboardFocusVisible && a.keyboardFocus == "" && !a.clickPending {
		// Only after a keyboard press: a click leaves the focus to what it
		// opened, as a dialog's field that takes it a frame later.
		// The button that had the focus went away with what it did, as
		// Restore diff view does with the whole-window diff: the stop nearest
		// to where it was takes the focus, so Tab goes on from there rather
		// than from the window's first control.
		a.clickX, a.clickY = lost.X+lost.W/2, lost.Y+lost.H/2
		a.focusNearestToClick()
		if a.keyboardFocus != "" {
			a.keyboardFocusVisible = true
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		}
	}
	if a.clickPending {
		a.clickPending = false
		a.focusNearestToClick()
		if a.keyboardFocus != "" {
			// Tab goes on from where the user clicked, but the click is not a
			// keyboard move: no focus ring is drawn for it.
			a.keyboardFocusVisible = false
		}
	}
	if strings.HasPrefix(a.keyboardFocus, "btn:") {
		// Stepping over a button that could not take the focus asked for the next
		// one; it is focused at the next frame, not treated as a pane here.
		return
	}
	if a.keyboardFocus != "" {
		target := a.keyboardFocus
		a.keyboardFocus = ""
		for _, p := range a.visibleKeyboardPanes() {
			if p.id == target {
				p.handle.Focus()
				return
			}
		}
		if a.keyboardPanesLoading() {
			a.keyboardFocus = target
		} else if !paneModal {
			primary := a.primaryKeyboardPane()
			for _, p := range a.visibleKeyboardPanes() {
				if p.id == primary {
					p.handle.Focus()
					return
				}
			}
		}
	}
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
	return a.keyboardDiffViewerWithID(state, "")
}

// keyboardDiffViewerWithID draws a diff. A diff the pane shows (not the one in
// the full-window or zen view) carries the zen button floating at its top right.
func (a *app) keyboardDiffViewerWithID(state *editor.DiffState, override string) ui.Element {
	target, ok := a.activeDiff()
	if override != "" || a.diffFullscreen || !ok || target.state != state {
		return a.keyboardDiffViewerBody(state, override)
	}
	var e ui.Element
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.MinWidth(0)).Children(func() {
		e = a.keyboardDiffViewerBody(state, override)
		if a.zenInStrip {
			a.zenInStrip = false
		} else {
			a.diffZenButton()
		}
	})
	return e
}

func (a *app) keyboardDiffViewerBody(state *editor.DiffState, override string) ui.Element {
	id := "diff"
	switch state {
	case a.commitDiffState:
		id = "history-diff"
	case a.branchCommitDiffState:
		id = "branch-diff"
	case a.stashDiffState:
		id = "stash-diff"
	case a.fileHistoryDiffState:
		id = "file-history-diff"
	case a.compare.diffState:
		id = "comparison-diff"
	}
	if override != "" {
		id = override
	}
	// A maximized diff scrolls past its last line, so the end stays reachable
	// even when wrapped lines are measured only as they come into view and the
	// height the diff reports is short by a few rows.
	state.ScrollPastEnd = a.diffFullscreen
	state.Theme = a.diffEditorTheme()
	a.fitDiffLayoutToWidth(state)
	diff := editor.DiffView(state).Grow(1)
	a.noteDiffWidth(state, diff)
	if state == a.commitDiffState {
		if target := a.historyDiffTarget; target != nil && target.hash == a.commitDiffHash && target.path == a.commitDiffPath && state.ViewportHeight() > 0 {
			if target.change != nil {
				scrollToHistoryChange(state, *target.change)
			} else if target.line > 0 {
				// The first paint has supplied the viewport and line geometry.
				// Reveal the commit-local blamed line once, on this layout pass.
				state.SetScrollY(state.LineTop(editor.DiffNew, target.line-1))
			}
			a.historyDiffTarget = nil
		}
	}
	e := a.keyboardPanelTabs(id, a.keyboardPane(id, diff).Label(tr("Diff")))

	selectable := (state == a.diffState && state.LineSelection) ||
		(state == a.commitDiffState && a.customPatchLineSelectionAvailable())
	changesHunks := a.workspaceTab == sectionChanges && state == a.diffState
	if e.FocusWithin() {
		a.keyboardDiffCanSelect = selectable
		a.keyboardDiffCanMutateHunks = changesHunks
	}
	// Left goes back to the list only from the first column, where it has
	// no caret move to make; elsewhere it keeps moving the caret.
	if parent := a.keyboardParent(id); parent != "" && state.CursorPos().Col == 0 {
		a.onElementShortcut(e, 0, ui.KeyLeft, shortcut("diff/back-to-list", "Left", tr("Move back to the list")), func() { a.keyboardGo("", parent) })
	}
	if state.CursorPos().Line <= 1 && a.canRegionMove(id, 0, -1) {
		a.onElementShortcut(e, 0, ui.KeyUp, shortcut("diff/up-to-bar", "Up", tr("Move up to the buttons above")), func() { a.regionMove(id, 0, -1, -1) })
	}
	if !a.settings.DisableShortcuts {
		if state == a.commitDiffState && a.customPatchActive() {
			a.onElementShortcut(e, 0, ui.KeyA, shortcut("diff/add-custom-patch-hunk", "A", tr("Add hunk")), a.addCustomPatchCurrentHunk)
			a.onElementShortcut(e, ui.Shift, ui.KeyB, shortcut("diff/review-custom-patch", "Shift+B", tr("Review Custom Patch")), a.openCustomPatchBuilder)
		}
		keys := a.keyResolution()
		for i, command := range diffKeyboardCommands() {
			if command.selection && !selectable || command.changesHunk && !changesHunks {
				continue
			}
			command, ref := command, keyCommandRefs()[keyRefsGit+i]
			for _, b := range keys.byID[ref.id] {
				a.onElementShortcut(e, b.mods, b.key, shortcut("diff/"+command.label, keyDefinitionChord(ref, b), tr(command.label)), func() { command.run(a, state) })
			}
		}
	}

	return e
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

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// The list itself owns this menu as well as each row, so Shift+F10 works
// without tabbing into a row's child buttons or needing a mouse first.
func (a *app) keyboardListMenu(s *ui.ListState, m *ui.Menu) {
	c := ui.Current()
	if s == &a.code.list {
		// Rows carry their own menus, so this one opens on the blank area
		// below them, as a file explorer's does: it acts on the workspace.
		// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
		a.codeWorkspaceMenu(m, c.Services())
		return
	}
	if s.Selected == nil || *s.Selected < 0 {
		return
	}
	index := *s.Selected
	row := ui.ListRow{Context: c, Index: index}
	services := c.Services()
	switch s {
	case &a.commitList:
		if commit, ok := a.selectedVisibleCommit(); ok {
			a.commitRowMenu(m, commit, services)
		}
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
			a.fileRowMenu(m, base+index, services)
		}
	case &a.branchList:
		a.branchRowMenu(m, row, services)
	case &a.branchRemoteList:
		if entry, ok := a.branchRemoteAt(row.Index); ok {
			a.remoteBranchMenu(m, entry, services)
		}
	case &a.remoteList:
		a.remoteRowMenu(m, row, services)
	case &a.remoteBranches:
		if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
			a.remoteBranchRowMenu(m, row, services, remote, branch)
		}
	case &a.stashList:
		a.stashRowMenu(m, row)
	case &a.tagList:
		a.tagRowMenu(m, row, services)
	case &a.worktreeList:
		a.worktreeRowMenu(m, row, services)
	case &a.submoduleList:
		a.submoduleRowMenu(m, row)
	case &a.reflogList:
		if entry, ok := sourceRow(a.visibleReflog(), a.snapshot.Reflog, index); ok {
			a.reflogRowMenu(m, entry, services)
		}
	case &a.commitFileList, &a.branchCommitFileList, &a.fileHistoryFileList:
		if commit, file, ok := a.selectedHistoricalFile(); ok {
			a.commitFileMenu(m, &commit, file, services)
		}
	case &a.branchCommitList:
		if index < len(a.branchCommits) {
			a.commitRowMenuWithHistory(m, a.branchCommits[index], services, a.currentBranchName() == a.branchCommitsBranch)
		}
	case &a.fileHistoryList:
		if index >= 0 && index < len(a.fileHistoryRows) && a.fileHistoryRows[index] < len(a.fileHistoryCommits) {
			a.commitRowMenu(m, a.fileHistoryCommits[a.fileHistoryRows[index]], services)
		}
	case &a.compare.list:
		a.compareFileMenu(m, index, services)
	case &a.compare.commits.fileList:
		state := &a.compare.commits
		if commit, ok := a.compareCommitsSelected(); ok && state.selectedFile >= 0 && state.selectedFile < len(state.files) {
			a.commitFileMenu(m, &commit, state.files[state.selectedFile], services)
		}
	case &a.stashFileList:
		if a.selectedStash >= 0 && a.selectedStash < len(a.snapshot.Stashes) && a.selectedStashFile >= 0 && a.selectedStashFile < len(a.stashFiles) {
			a.stashFileMenu(m, a.snapshot.Stashes[a.selectedStash], a.stashFiles[a.selectedStashFile], services)
		}
	}
}

// trackFocusedButton notes the button that has the focus at the end of each
// frame. It reports whether the one that had it at the last frame has gone,
// leaving nothing on the page focused: no button is drawn where it was, so the
// focus did not move away from it but lost its element. lost is where it was.
func (a *app) trackFocusedButton() (vanished bool, lost ui.Rect) {
	c := ui.Current()
	had, was := a.focusButtonHad, a.focusButtonRect
	a.focusButtonHad = false
	// The innermost: a button inside another, as a repository's actions in
	// its row, is recorded after it.
	for i := len(a.buttons) - 1; i >= 0; i-- {
		if b := a.buttons[i]; b.handle.FocusWithin() {
			a.focusButtonHad, a.focusButtonRect = true, b.rect
			a.rememberRegionButton(i)
			return false, ui.Rect{}
		}
	}
	if !had || c.FocusTakesText() {
		return false, ui.Rect{}
	}
	for _, p := range a.visibleKeyboardPanes() {
		if p.handle.FocusWithin() {
			return false, ui.Rect{}
		}
	}
	for _, b := range a.buttons {
		if b.rect == was {
			return false, ui.Rect{}
		}
	}
	return true, was
}

func (a *app) keyboardBack() {
	a.keyboardFocusVisible = true
	if parent := a.keyboardParent(a.focusedKeyboardPane()); parent != "" {
		a.keyboardFocus = parent
		return
	}
	a.keyboardFocus = a.primaryKeyboardPane()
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
	if a.settings.DisableShortcuts {
		return e
	}
	// Never let a background list claim a dialog's native Tab key.
	if a.modalOpen() {
		if a.confirm != nil || a.settingsUI.open || a.keybindingsOpen || a.commandLogOpen || a.anyFormOpen() {
			return e
		}
		if a.diffFullscreen && !strings.HasPrefix(id, "fullscreen-") {
			return e
		}
		if a.branchFullscreen && !strings.HasPrefix(id, "branch-") {
			return e
		}
	}
	if id == "diff" && a.workspaceTab == sectionChanges && a.diffState != nil && a.otherChangesDiffRow() >= 0 {
		a.onElementShortcut(e, 0, ui.KeyTab, shortcut("diff/toggle-staged-side", "Tab", tr("Switch between staged and unstaged diff")), func() {
			if row := a.otherChangesDiffRow(); row >= 0 && !a.actionBusy {
				a.selectedFile = row
				a.keyboardFocus = id
				a.beginDiff()
			}
		})
	} else {
		e.OnShortcut(0, ui.KeyTab, func() { a.cycleKeyboardPaneFrom(id, 1) })
	}
	e.OnShortcut(ui.Shift, ui.KeyTab, func() { a.cycleKeyboardPaneFrom(id, -1) })
	return e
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
	e := a.keyboardPanelTabs("changes-empty", a.keyboardPane("changes-empty", column.Focusable().Label(tr("Changes"))))
	a.registerPaneSideKeys(e, "changes-empty", nil, 0)
	return e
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
	c := ui.Current()
	had := a.keyboardHadChangesList
	a.keyboardHadChangesList = ""
	if changesListPane(current) {
		a.keyboardHadChangesList = current
	}
	if had == "" || current != "" || a.workspaceTab != sectionChanges {
		return
	}
	if a.keyboardFocus != "" || a.clickPending || a.focusButtonHad || c.FocusTakesText() || c.FocusSelectsText() {
		return
	}
	a.keyboardFocus = had
}

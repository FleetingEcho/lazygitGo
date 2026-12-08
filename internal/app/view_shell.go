package app

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// The workspace sections, in tab order; the indices match a.workspaceTab and
// the digit shortcuts.
const (
	sectionCode = iota
	sectionChanges
	sectionHistory
	sectionGraph
	sectionBranches
	sectionStash
	sectionTags
	sectionWorktrees
	sectionAgents
	sectionSubmodules
	sectionReflog
	sectionCompare
	sectionOverview
	sectionPullRequests
	workspaceSectionCount
)

var workspaceSections = []string{
	"Editor", "Changes", "History", "Graph", "Branches", "Stash", "Tags",
	"Worktrees", "Agent tasks", "Submodules", "Reflog", "Compare refs", "Overview",
	"Pull Request",
}

// workspaceSectionIDs are the stable names of the sections the settings
// store, in the order of workspaceSections. A stored id keeps working if the
// sections are ever reordered.
var workspaceSectionIDs = []string{
	"code", "changes", "history", "graph", "branches", "stash", "tags",
	"worktrees", "agents", "submodules", "reflog", "compare", "overview",
	"pull-requests",
}

// defaultVisibleSections shows every workspace section on a fresh install
// except Agents, a specialist task workbench that Settings turns on. Users can
// still hide other specialist sections in Settings.
var defaultVisibleSections = slices.DeleteFunc(slices.Clone(workspaceSectionIDs),
	func(id string) bool { return id == "agents" })

// defaultSectionOrder places the new Overview first without renumbering or
// rewriting any pre-existing section enum. Non-empty legacy orders append it
// during migration instead of changing the user's established relative order.
func defaultSectionOrder() []string {
	return append([]string{"overview"}, slices.DeleteFunc(slices.Clone(workspaceSectionIDs),
		func(id string) bool { return id == "overview" })...)
}

// navPaneDefault is the section sidebar's width, until its divider moves it.
const navPaneDefault = 172

// uiFaultHook lets a test inject a fault while a frame builds, to prove the
// boundary below contains it. It is nil in the running app.
var uiFaultHook func()

func (a *app) view() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// frame builds one page under a theme whose light or dark base the window
// settled: a tab draws inside the window's chrome, which does the same, so
// the System theme resolves against the desktop rather than against a palette
// the chrome already applied.
func (a *app) frame(systemDark bool, topInset float32) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// bodyView builds the page after the theme and the language are settled.
// topInset is the room the window's own chrome takes above the page, so the
// notifications and macOS's native window controls stay clear of overlays.
func (a *app) bodyView(topInset float32) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// recoverView contains a panic raised while the frame built. It records what
// happened, tells the command log, and asks for another frame, on which the
// safe screen draws. If the safe screen itself fails, the last good frame is
// left alone rather than scheduling a loop.
func (a *app) recoverView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// describeFault turns a recovered value into a line worth showing.
func describeFault(r any) string {
	if err, ok := r.(error); ok {
		return safeError(err)
	}
	return fmt.Sprintf("%v", r)
}

// crashView is the safe screen a build fault falls back to. It keeps the
// window usable: the repository can be put aside and another opened, or the
// frame tried again once the cause has passed.
func (a *app) crashView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// applySettingsFor settles the language and the theme from the stored
// preferences. The System theme asks the window for the desktop's appearance
// rather than the palette this frame already applied, so the window chrome and
// its pages agree on it.
func (a *app) applySettingsFor(systemDark bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// pickerErrorView shows a failed open beside the path form while the recent
// list remains available.
func (a *app) pickerErrorView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// loadingView is the whole picker while a repository opens: the field, the
// history and the shortcuts step aside for one quiet page with the way out.
func (a *app) loadingView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// initPromptView offers to adopt a folder that holds no Git repository yet:
// initialize it here, choose another folder, or leave it as it is.
func (a *app) initPromptView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// appView is the workspace chrome once a repository is open: a compact
// header, the section sidebar beside the active section, and a status bar,
// each an island floating on the window's backdrop with the rest of the panes.
func (a *app) appView(overlayTopInset float32) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// mainArea docks the terminal on any workspace edge. Maximizing temporarily
// gives it the whole content area without changing the size restored later.
func (a *app) mainArea() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// workspaceView is the section sidebar beside the active section, its width
// set by the divider between them.
func (a *app) workspaceView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

func (a *app) headerView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// headerViewWithID gives the full-window diff its own repository toolbar.
// Its distinct keyboard-pane id keeps focus inside the fullscreen view while
// leaving Fetch, Pull, Push and the other repository actions available.
func (a *app) headerViewWithID(keyboardID string) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// editorOnlyWorkspace identifies a plain local folder. It deliberately does
// not alter the saved Git section visibility or order preferences.
func (a *app) editorOnlyWorkspace() bool {
	return a.state == stateReady && a.session == nil
}

// sectionVisible reports whether the sidebar shows a section. A stored id
// that names no section is ignored; normalizeVisibleSections keeps at least
// one, so the workspace never wakes up without a pane.
func (a *app) sectionVisible(section int) bool {
	if section < 0 || section >= len(workspaceSectionIDs) {
		return false
	}
	if a.editorOnlyWorkspace() {
		return section == sectionCode
	}
	if section == sectionHistory && a.overviewCommitTarget.Hash != "" {
		return true
	}
	return slices.Contains(a.settings.VisibleSections, workspaceSectionIDs[section])
}

// orderedSections lists every page in the user's chosen order.
func (a *app) orderedSections() []int {
	sections := make([]int, 0, len(workspaceSectionIDs))
	for _, id := range normalizeSectionOrder(a.settings.SectionOrder) {
		sections = append(sections, slices.Index(workspaceSectionIDs, id))
	}
	return sections
}

// visibleSections lists the sections the sidebar shows, in the user's order.
func (a *app) visibleSections() []int {
	sections := make([]int, 0, len(workspaceSectionIDs))
	for _, section := range a.orderedSections() {
		if a.sectionVisible(section) {
			sections = append(sections, section)
		}
	}
	return sections
}

// moveWorkspaceSection moves a page to the target's position. Visibility is
// independent, so disabled pages can be arranged before they are enabled.
func (a *app) moveWorkspaceSection(source, target string) bool {
	order := normalizeSectionOrder(a.settings.SectionOrder)
	from, to := slices.Index(order, source), slices.Index(order, target)
	if from < 0 || to < 0 || from == to {
		return false
	}
	order = slices.Delete(order, from, from+1)
	order = slices.Insert(order, to, source)
	a.settings.SectionOrder = order
	a.syncNavSelection()
	return true
}

// navRow maps a sidebar row to the section it shows. The row is out of range
// while a settings change has just removed it.
func (a *app) navRow(row int) (int, bool) {
	visible := a.visibleSections()
	if row < 0 || row >= len(visible) {
		return 0, false
	}
	return visible[row], true
}

// syncNavSelection points the sidebar list at the row of the active section,
// so a change to the visible sections does not leave it on another one.
func (a *app) syncNavSelection() {
	for row, section := range a.visibleSections() {
		if section == a.workspaceTab {
			a.navSelected = row
			return
		}
	}
	a.navSelected = 0
}

// setSectionVisible hides or shows a sidebar section. The last visible one
// cannot be hidden, so the workspace always has a pane to show.
func (a *app) setSectionVisible(section int, visible bool) {
	if section < 0 || section >= len(workspaceSectionIDs) {
		return
	}
	id := workspaceSectionIDs[section]
	shown := slices.DeleteFunc(slices.Clone(a.settings.VisibleSections),
		func(shown string) bool { return shown == id })
	if visible {
		shown = append(shown, id)
	} else if len(a.visibleSections()) <= 1 {
		return
	}
	a.settings.VisibleSections = normalizeVisibleSections(shown)
	a.ensureVisibleSection()
}

// ensureVisibleSection switches away from a section the settings hide, as
// when a stored file or a reset takes the active one out of the sidebar.
func (a *app) ensureVisibleSection() {
	if a.sectionVisible(a.workspaceTab) {
		a.syncNavSelection()
		return
	}
	if visible := a.visibleSections(); len(visible) > 0 {
		a.setWorkspaceTab(visible[0])
	}
}

// navView is the section sidebar: a keyboard-navigable list that switches the
// workspace pane.
func (a *app) navView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// setWorkspaceTab switches the active section, closes the commit form, and
// loads on-demand details the new section shows. History and Graph read the
// chosen commit's details as the pane draws, so they need nothing here.
func (a *app) setWorkspaceTab(tab int) {
	if tab < 0 || tab >= len(workspaceSectionIDs) || !a.sectionVisible(tab) {
		return
	}
	previous := a.workspaceTab
	if tab != previous && (previous == sectionWorktrees || previous == sectionAgents) {
		a.clearWorktreeStatuses()
	}
	// History may show a filtered list while the Graph shows every commit,
	// so the same index names different commits in the two sections. Carry
	// the chosen commit across by hash rather than by position.
	selectedHash := commitHashAt(a.visibleCommits(), a.selectedCommit)
	a.workspaceTab = tab
	if tab == sectionAgents && a.agents.loadedRepo != a.agentRepositoryID() && !a.agents.loading {
		a.refreshAgentTasks()
	}
	if tab == sectionOverview && previous != sectionOverview {
		a.prepareCockpit()
	}
	if tab == sectionPullRequests && !a.changeRequests.loaded && !a.changeRequests.loading {
		a.showChangeRequests()
	}
	a.syncNavSelection()
	a.showCommitForm = false
	a.showCommitPattern = false
	if isCommitSection(tab) {
		commits := a.visibleCommits()
		// The first page can finish loading while another section is open.
		// Select its first commit if there is no valid choice to carry over.
		if isCommitSection(previous) || a.selectedCommit < 0 || a.selectedCommit >= len(commits) {
			a.commitList.Choose(selectedCommitIndex(commits, selectedHash))
		}
	}
}

// isCommitSection reports whether a workspace section lists commits.
func isCommitSection(tab int) bool {
	return tab == sectionHistory || tab == sectionGraph
}

// sectionCount is the badge a sidebar section shows, 0 for none. History and
// Pull Request keep their counts on their list headers, where filters and paging give
// the number its proper context.
func (a *app) sectionCount(section int) int {
	switch section {
	case sectionChanges:
		return len(a.snapshot.Files)
	case sectionBranches:
		return len(a.snapshot.Branches)
	case sectionStash:
		return len(a.snapshot.Stashes)
	case sectionTags:
		return len(a.snapshot.Tags)
	case sectionWorktrees:
		return len(a.snapshot.Worktrees)
	case sectionAgents:
		count := 0
		for _, task := range a.agents.tasks {
			if agentTaskActive(task) {
				count++
			}
		}
		return count
	case sectionSubmodules:
		return len(a.snapshot.Submodules)
	}
	return 0
}

func (a *app) contentView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

func (a *app) workspaceContentView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// pathCopiedFor is how long the status bar shows "Copied" in place of the
// repository path after a double click copies it.
const pathCopiedFor = 500 * time.Millisecond

// repositoryPathView shows the path of the open repository at the bar's left,
// with a copy icon after it. A click on either the icon or the path copies
// the path and puts "Copied" in its place for half a second, then the path
// again, so it can go to a terminal or another app without a menu.
func (a *app) repositoryPathView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

func (a *app) statusBar() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// statusErrorLine picks the one line an action's error shows in the status
// bar: Git's own fatal or error line when it has one, else the first line
// that says anything. The whole message waits in the command log.
func statusErrorLine(text string) string {
	first := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if first == "" {
			first = line
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "fatal:") || strings.HasPrefix(lower, "error:") {
			return shorten(line, 140)
		}
	}
	return shorten(first, 140)
}

// recentRenameModal names a repository of the window: the picker's card and
// the page's tab share the one name. The folder, and the repository in it,
// keep theirs, so what is typed here only changes the label.
func (a *app) recentRenameModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_shell.go
}

// noRemoteTip explains a disabled Pull or Push: with no remote there is
// nothing to pull from or push to.
func noRemoteTip(a *app, tip string) string {
	if len(a.snapshot.Remotes) == 0 {
		return tr("This repository has no remote yet. Add one in Remotes first.")
	}
	return tip
}

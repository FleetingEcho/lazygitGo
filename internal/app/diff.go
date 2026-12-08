package app

import (
	"fmt"
	"hash/fnv"
	"strings"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// buildDiffState turns a diff into the editor's viewer state, laid out the
// way the diff toggles choose: unified or side by side, and long lines
// wrapped or scrolled sideways.
func buildDiffState(layout editor.DiffLayout, wrap bool, file repository.File, diff repository.Diff, options repository.DiffOptions) (*editor.DiffState, error) {
	state := &editor.DiffState{
		Layout:       layout,
		ContextLines: options.ContextLines,
		Wrap:         wrap,
		Inline:       editor.DiffInlineWordAlt,
		Connectors:   diffConnectors.Load(),
	}
	if diff.Patch != "" {
		patches, err := editor.ParsePatch(diff.Patch)
		if err != nil {
			return nil, fmt.Errorf("parse file diff: %w", err)
		}
		if len(patches) == 0 {
			// A submodule entry or a bare mode change has a line of text from Git
			// but no hunk to draw: that is not a failure, only nothing to show.
			return nil, nil
		}
		// Git prints no lines of a binary change, so there is no viewer for
		// it; the pane says there is no text to show instead of drawing an
		// empty one.
		if patches[0].Binary {
			return nil, nil
		}
		state.SetPatch(patches[0])
		// The notes are always worked out and kept on the state, so the toolbar
		// button can show or hide them at once; they draw only while it is on.
		state.Annotations = movedLineAnnotations(patches[0])
		if diffMovedLines.Load() && len(state.Annotations) > 0 {
			state.RenderAnnotation = renderMovedLine
		}
	} else {
		state.Old = editor.NewBuffer(diff.OldText)
		state.New = editor.NewBuffer(diff.NewText)
	}

	language := editor.LanguageFor(file.Path)
	state.Old.SetLanguage(language)
	state.New.SetLanguage(language)
	return state, nil
}

// diffLayout is how every diff viewer lays its two texts out: side by side
// when the layout toggle is on, unified otherwise.
func (a *app) diffLayout() editor.DiffLayout {
	if a.diffSplit {
		return editor.DiffSplit
	}
	return editor.DiffUnified
}

// toggleDiffLayout switches every diff on screen between unified and side by
// side, and the diffs read from now on stay with it.
func (a *app) toggleDiffLayout() {
	a.diffSplit = !a.diffSplit
	a.settings.DiffSplit = a.diffSplit
	a.applyDiffOptions()
	a.saveSettings()
}

// diffConnectors is whether side-by-side diffs draw bands joining each
// change on the old side to the new; diff states read it as they are built.
var diffConnectors atomic.Bool

// diffMovedLines is whether diffs annotate lines that moved within the file.
// It is off by default; Settings turns it on, and diffs built from then on
// carry the notes.
var diffMovedLines atomic.Bool

// The bands show by default, until the settings say otherwise.
func init() { diffConnectors.Store(true) }

// toggleDiffConnectors turns the connecting bands between the sides of a
// side-by-side diff on or off, and the diffs read from now on stay with it.
func (a *app) toggleDiffConnectors() {
	on := !diffConnectors.Load()
	diffConnectors.Store(on)
	a.settings.DiffConnectorsOff = !on
	a.applyDiffOptions()
	a.saveSettings()
}

// toggleDiffMovedLines shows or hides the "Moved to line N" notes under lines
// that moved within a file, on every diff on screen and on those opened later.
func (a *app) toggleDiffMovedLines() {
	on := !diffMovedLines.Load()
	diffMovedLines.Store(on)
	a.settings.ShowMovedLines = on
	a.applyDiffOptions()
	a.saveSettings()
}

// diffMovedLinesButton is the icon beside the wrap toggle that shows or hides
// the moved-line notes; filled while they show. They are off by default.
func (a *app) diffMovedLinesButton() {
	tooltip := "Mark lines that moved within the file (if any)"
	var button ui.Element
	if diffMovedLines.Load() {
		tooltip = "Hide the moved-line notes"
		button = compactIconButton(navPrimaryButton(""))
	} else {
		button = compactIconButton(navButton(""))
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr("Toggle moved-line notes")).Tooltip(tr(tooltip)).Clicked()
	button.Children(func() {
		ui.Icon(diffMovedLinesIcon).Style(s.FontSize(14))
	})
	if clicked {
		a.toggleDiffMovedLines()
	}
}

// diffConnectorsButton is the icon beside the layout toggle that shows or
// hides the bands of a side-by-side diff; filled while they show.
func (a *app) diffConnectorsButton() {
	tooltip := "Show connecting bands between the sides"
	var button ui.Element
	if diffConnectors.Load() {
		tooltip = "Hide connecting bands between the sides"
		button = compactIconButton(navPrimaryButton(""))
	} else {
		button = compactIconButton(navButton(""))
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr("Toggle diff connectors")).Tooltip(tr(tooltip)).Clicked()
	button.Children(func() {
		ui.Icon(diffConnectorsIcon).Style(s.FontSize(14))
	})
	if clicked {
		a.toggleDiffConnectors()
	}
}

// toggleDiffWrap switches every diff on screen between wrapping long lines
// and scrolling them sideways, and the diffs read from now on stay with it.
func (a *app) toggleDiffWrap() {
	a.diffWrap = !a.diffWrap
	a.settings.DiffWrap = a.diffWrap
	a.settings.DiffWrapConfigured = true
	a.applyDiffOptions()
	a.saveSettings()
}

// selectedBufferFont leaves the family empty for System, so MyGo uses the
// platform's monospaced family. Size and line spacing stay independent of the
// interface theme's font size and layout spacing.
func selectedBufferFont(family string, fontSize float64) ui.Font {
	family = strings.TrimSpace(family)
	if family == "System" {
		family = ""
	}
	return ui.Font{Family: family, Size: float32(fontSize)}
}

// applyBufferFonts updates buffers already on screen as well as those a later
// pane chooses. New states loaded in the background receive the same setting
// on the frame that publishes them.
func (a *app) applyBufferFonts() {
	font := selectedBufferFont(a.settings.BufferFont, a.settings.BufferFontSize)
	lineHeight := float32(a.settings.BufferLineHeight)
	for _, state := range a.liveDiffs() {
		if state != nil {
			state.Font = font
			state.LineHeight = lineHeight
		}
	}
	states := []*editor.State{a.fileEditState, a.conflictView, a.blameState}
	states = append(states, a.conflictStageViews[:]...)
	for _, document := range a.code.documents {
		if document != nil {
			states = append(states, document.state)
		}
	}
	if a.conflictSides != nil {
		states = append(states, a.conflictSides.view)
	}
	for _, state := range states {
		if state != nil {
			state.Font = font
			state.LineHeight = lineHeight
		}
	}
}

// applyDiffOptions gives every diff the app already holds the current layout
// and wrapping, so a toggle shows at once in the pane on screen.
func (a *app) applyDiffOptions() {
	for _, state := range a.liveDiffs() {
		if state != nil {
			state.Layout = a.diffLayout()
			state.Wrap = a.diffWrap
			state.Connectors = diffConnectors.Load()
			if diffMovedLines.Load() && len(state.Annotations) > 0 {
				state.RenderAnnotation = renderMovedLine
			} else {
				state.RenderAnnotation = nil
			}
		}
	}
	// The markers of a conflicted file are not a diff, but they wrap with
	// them: the header's wrap control sits beside the review of the sides.
	if a.conflictView != nil {
		a.conflictView.SoftWrap = a.diffWrap
	}
}

// liveDiffs are the diff viewers the app keeps, one per section that shows a
// diff, plus the file-history drawer's.
func (a *app) liveDiffs() []*editor.DiffState {
	states := []*editor.DiffState{
		a.diffState,
		a.stashDiffState,
		a.commitDiffState,
		a.branchCommitDiffState,
		a.fileHistoryDiffState,
		a.worktreeChanges.diffState,
		a.conflictDiffState,
		a.conflictResolver,
		a.compare.diffState,
		a.compare.commits.diffState,
		a.agents.review.diffState,
		a.changeRequests.diffState,
	}
	for _, entry := range a.changeRequests.diffCache {
		states = append(states, entry.state)
	}
	return states
}

// diffLayoutButton is the icon above a diff that toggles its layout. As the
// wrap toggle beside it, it shows the state on screen: the side-by-side icon,
// filled with the accent, while the diff is split, and the unified icon on a
// plain button otherwise. Its tooltip names the layout a click gives.
func (a *app) diffLayoutButton() {
	tooltip := "Switch to side-by-side diff"
	icon := diffUnifiedIcon
	// One button only: the constructor appends the node, so choose the
	// look before building it.
	var button ui.Element
	if a.diffSplit {
		tooltip = "Switch to unified diff"
		icon = diffSplitIcon
		button = compactIconButton(navPrimaryButton(""))
	} else {
		button = compactIconButton(navButton(""))
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr("Toggle diff layout")).Tooltip(tr(tooltip)).Clicked()
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14))
	})
	if clicked {
		a.toggleDiffLayout()
	}
	if a.diffSplit {
		a.diffConnectorsButton()
	}
}

// diffWrapButton is the icon above a diff that toggles wrapping, for reading
// long lines without scrolling sideways. It sits beside the layout toggle and,
// as that one, shows the state on and the other state in its tooltip.
func (a *app) diffWrapButton() {
	tooltip := "Long lines scroll sideways — click to wrap them"
	icon := diffWrapIcon
	// One button only: the constructor appends the node, so choose the
	// look before building it.
	var button ui.Element
	if a.diffWrap {
		tooltip = "Long lines are wrapped — click to scroll them sideways"
		button = compactIconButton(navPrimaryButton(""))
	} else {
		button = compactIconButton(navButton(""))
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr("Toggle diff line wrapping")).Tooltip(tr(tooltip)).Clicked()
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14))
	})
	if clicked {
		a.toggleDiffWrap()
	}
	a.diffMovedLinesButton()
}

// shownDiff is the diff a pane is showing, with what the full-window view
// calls it.
type shownDiff struct {
	title    string
	subtitle string
	// path is the file the diff changes, as the download names its file, and
	// patch is the diff itself, as it was read, for saving.
	path  string
	patch string
	state *editor.DiffState
	media *mediaReview
}

// activeDiff is the diff the active section shows, so the expand button and
// the full-window view follow the pane the user is looking at. It names the
// file even while the diff is being read, so the full-window header stays put
// as another file is chosen; state is nil until that read lands.
func (a *app) activeDiff() (shownDiff, bool) {
	if a.fileHistoryOpen {
		if a.fileHistoryDiffPath == "" {
			return shownDiff{}, false
		}
		return shownDiff{
			title:    a.fileHistoryDiffPath,
			subtitle: fileHistorySubtitle(a.fileHistoryCommits, a.fileHistoryFilesHash),
			path:     a.fileHistoryDiffPath,
			patch:    a.fileHistoryDiffPatch,
			state:    a.fileHistoryDiffState,
			media:    a.fileHistoryDiffMedia,
		}, true
	}
	switch a.workspaceTab {
	case sectionAgents:
		path := a.agentReviewFileLabel()
		if !a.agents.review.open || path == "" {
			return shownDiff{}, false
		}
		return shownDiff{
			title:    path,
			subtitle: a.agents.review.title + " · " + agentShortHash(a.agents.review.base),
			path:     path,
			patch:    a.agents.review.diffPatch,
			state:    a.agents.review.diffState,
		}, true
	case sectionChanges:
		change, ok := a.selectedChange()
		if !ok {
			return shownDiff{}, false
		}
		if change.file.HasMergeConflicts {
			// A conflicted file is reviewed as the two sides of its merge:
			// the current branch's version against the incoming one.
			if a.conflictDiffState == nil {
				return shownDiff{}, false
			}
			return shownDiff{
				title:    change.file.Path,
				subtitle: tr("Merge conflict"),
				path:     change.file.Path,
				patch:    a.conflictDiffPatch,
				state:    a.conflictDiffState,
			}, true
		}
		subtitle := trf("%s changes", tr(a.diffKind))
		if a.diffKind == "" {
			// The diff is still being read: say which side of the file
			// this is from the section it sits in.
			side := tr("Unstaged")
			if change.staged {
				side = tr("Staged")
			}
			subtitle = trf("%s changes", side)
		}
		return shownDiff{
			title:    change.file.Path,
			subtitle: subtitle,
			path:     change.file.Path,
			patch:    a.diffPatch,
			state:    a.diffState,
			media:    a.diffMedia,
		}, true
	case sectionHistory, sectionGraph, sectionTags:
		if a.commitDiffPath == "" {
			return shownDiff{}, false
		}
		subject := a.commitSubject(a.selectedCommit)
		if a.workspaceTab == sectionTags {
			if detail := a.tagDetails.detail; detail.Name != "" {
				subject = detail.Commit.Subject
			}
		}
		return shownDiff{
			title:    a.commitDiffPath,
			subtitle: subject,
			path:     a.commitDiffPath,
			patch:    a.commitDiffPatch,
			state:    a.commitDiffState,
			media:    a.commitDiffMedia,
		}, true
	case sectionReflog:
		// A reflog entry is a commit, shown with the History detail's own reads.
		if a.commitDiffPath == "" || a.selectedReflog < 0 || a.selectedReflog >= len(a.snapshot.Reflog) {
			return shownDiff{}, false
		}
		return shownDiff{
			title:    a.commitDiffPath,
			subtitle: a.snapshot.Reflog[a.selectedReflog].Subject,
			path:     a.commitDiffPath,
			patch:    a.commitDiffPatch,
			state:    a.commitDiffState,
			media:    a.commitDiffMedia,
		}, true
	case sectionWorktrees:
		state := &a.worktreeChanges
		if state.diffPath == "" || a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
			return shownDiff{}, false
		}
		return shownDiff{
			title:    state.diffPath,
			subtitle: a.snapshot.Worktrees[a.selectedWorktree].Name,
			path:     state.diffPath,
			patch:    state.diffPatch,
			state:    state.diffState,
			media:    state.diffMedia,
		}, true
	case sectionBranches:
		if a.branchCommitDiffPath == "" {
			return shownDiff{}, false
		}
		subject := ""
		if a.selectedBranchCommit >= 0 && a.selectedBranchCommit < len(a.branchCommits) {
			subject = a.branchCommits[a.selectedBranchCommit].Subject
		}
		return shownDiff{
			title:    a.branchCommitDiffPath,
			subtitle: subject,
			path:     a.branchCommitDiffPath,
			patch:    a.branchCommitDiffPatch,
			state:    a.branchCommitDiffState,
			media:    a.branchCommitDiffMedia,
		}, true
	case sectionCompare:
		return a.compareShownDiff()
	case sectionStash:
		if a.selectedStash < 0 || a.selectedStash >= len(a.snapshot.Stashes) ||
			a.selectedStashFile < 0 || a.selectedStashFile >= len(a.stashFiles) {
			return shownDiff{}, false
		}
		return shownDiff{
			title:    a.snapshot.Stashes[a.selectedStash].Name,
			subtitle: a.stashFiles[a.selectedStashFile].Path,
			path:     a.stashFiles[a.selectedStashFile].Path,
			patch:    a.stashDiffPatch,
			state:    a.stashDiffState,
			media:    a.stashDiffMedia,
		}, true
	}
	return shownDiff{}, false
}

// activeDiffLoading reports whether the section on screen is still reading
// the diff the full-window view shows.
func (a *app) activeDiffLoading() bool {
	if a.fileHistoryOpen {
		return a.fileHistoryDiffLoading
	}
	switch a.workspaceTab {
	case sectionAgents:
		return a.agents.review.diffLoading
	case sectionChanges:
		return a.diffLoading
	case sectionHistory, sectionGraph, sectionTags, sectionReflog:
		return a.commitDiffLoading
	case sectionWorktrees:
		return a.worktreeChanges.diffLoading
	case sectionBranches:
		return a.branchCommitDiffLoading
	case sectionStash:
		return a.stashDiffLoading
	case sectionCompare:
		if a.compareEffectiveTab() != compareTabFiles {
			return a.compare.commits.diffLoading
		}
		return a.compare.diffLoading
	}
	return false
}

// activeDiffError is why the section on screen has no diff to show, "" when
// the read has not failed.
func (a *app) activeDiffError() string {
	if a.fileHistoryOpen {
		return a.fileHistoryDiffError
	}
	switch a.workspaceTab {
	case sectionAgents:
		return a.agents.review.diffError
	case sectionChanges:
		return a.diffError
	case sectionHistory, sectionGraph, sectionTags, sectionReflog:
		return a.commitDiffError
	case sectionWorktrees:
		return a.worktreeChanges.diffError
	case sectionBranches:
		return a.branchCommitDiffError
	case sectionStash:
		return a.stashDiffError
	case sectionCompare:
		if a.compareEffectiveTab() != compareTabFiles {
			return a.compare.commits.diffError
		}
		return a.compare.diffError
	}
	return ""
}

func (a *app) commitSubject(index int) string {
	commits := a.visibleCommits()
	if index < 0 || index >= len(commits) {
		return ""
	}
	commit := commits[index]
	subject := commit.ShortHash
	if commit.Subject != "" {
		subject += " · " + commit.Subject
	}
	return subject
}

const (
	diffFullscreenDetailsMinHeight  = float32(60)
	diffFullscreenDetailsSplitInset = float32(2)
	diffRegionMinHeight             = float32(236) // 200 for the diff plus the tab strip above it
)

// openDiffFullscreen shows the active diff over the whole window, for reading
// a large change without the panes around it.
func (a *app) openDiffFullscreen() {
	if _, ok := a.activeDiff(); !ok {
		return
	}
	a.diffFullscreenDetailsHeight = diffFullscreenDetailsMinHeight
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	a.diffFullscreenDetailsScroll = ui.ScrollState{}
	a.diffFullscreenMessageScroll = ui.ScrollState{}
	a.diffFullscreenMessageHeight = 0
	a.diffFullscreen = true
}

// expandDiffButton is the icon every diff header carries to review the diff
// full size; it is disabled while the pane shows no diff.
func (a *app) expandDiffButton() {
	a.maximizePaneButton()
}

// paneMaximize remembers what maximizing the details pane folded away, so the
// same panes come back when it is restored.
type paneMaximize struct {
	on      bool
	section int
	nav     bool // the sidebar was already collapsed
	list    bool // the section's list pane was already collapsed
	// commits is the Branches page's second list, the branch's commits, which
	// was already collapsed.
	commits bool
	// drawer is set when the file history drawer was open: then only the
	// drawer's own commit and file columns folded, and these two remember
	// whether each was already collapsed.
	drawer                     bool
	drawerCommits, drawerFiles bool
}

// paneMaximizes says which sections fold their list column away when the
// details pane is maximized; the others fold only the sidebar.
func paneMaximizes(section int) bool {
	switch section {
	case sectionChanges, sectionHistory, sectionGraph, sectionBranches, sectionStash, sectionTags,
		sectionReflog, sectionWorktrees:
		return true
	}
	return false
}

// listPaneCollapsed is the flag that folds a section's list column: Changes
// keeps its own, as its list is the file list.
func (a *app) listPaneCollapsed(section int) *bool {
	if section == sectionChanges {
		return &a.filePaneCollapsed
	}
	return &a.workspacePaneCollapsed[section]
}

// toggleMaximizePane gives the details pane the whole content area by folding
// away the sidebar and the section's list column, and puts them back.
func (a *app) toggleMaximizePane() {
	m := &a.paneMax
	if m.on {
		a.restoreMaximizedPane()
		return
	}
	if a.fileHistoryOpen {
		// The drawer sits over the page: maximizing its diff folds the drawer's
		// own columns, and leaves the sidebar and the page's lists alone.
		*m = paneMaximize{on: true, section: a.workspaceTab, drawer: true,
			drawerCommits: a.fileHistoryCommitsCollapsed, drawerFiles: a.fileHistoryFilesCollapsed}
		a.fileHistoryCommitsCollapsed, a.fileHistoryFilesCollapsed = true, true
		return
	}
	*m = paneMaximize{on: true, section: a.workspaceTab, nav: a.navPaneCollapsed}
	a.navPaneCollapsed = true
	if paneMaximizes(a.workspaceTab) {
		flag := a.listPaneCollapsed(a.workspaceTab)
		m.list, *flag = *flag, true
	}
	if a.workspaceTab == sectionBranches {
		m.commits, a.branchCommitsCollapsed = a.branchCommitsCollapsed, true
	}
}

func (a *app) restoreMaximizedPane() {
	m := &a.paneMax
	if !m.on {
		return
	}
	if m.drawer {
		a.fileHistoryCommitsCollapsed, a.fileHistoryFilesCollapsed = m.drawerCommits, m.drawerFiles
		*m = paneMaximize{}
		return
	}
	a.navPaneCollapsed = m.nav
	if paneMaximizes(m.section) {
		*a.listPaneCollapsed(m.section) = m.list
	}
	if m.section == sectionBranches {
		a.branchCommitsCollapsed = m.commits
	}
	*m = paneMaximize{}
}

func (a *app) maximizePaneButton() {
	// The layout changes around the button, so the toolkit draws it anew and
	// the focus would be lost with the old one: after a press, by keyboard or
	// pointer, the focus goes on to the button in its other state, where it
	// now sits, so it stays in the panel. A click leaves it without a ring.
	toggle := func() {
		a.paneMaxRefocus, a.paneMaxRing = true, a.keyboardFocusVisible
		// The click is answered here: the focus is not left to the stop
		// nearest the spot the button moved away from.
		a.clickPending = false
		a.toggleMaximizePane()
	}
	// Read before the button runs its click: the press asks for the frame
	// after this one, which draws the new layout.
	refocus := a.paneMaxRefocus
	recorded := len(a.buttons)
	if a.paneMax.on {
		iconButton("Restore panel", "Show the side panes again", narrowIcon, false, toggle)
	} else {
		iconButton("Maximize panel", "Give this panel the whole window", widenIcon, false, toggle)
	}
	if refocus && len(a.buttons) > recorded {
		a.paneMaxRefocus = false
		a.focusButton(recorded, 0)
		a.keyboardFocusVisible = a.paneMaxRing
	}
}

// diffViewOptions draws the diff-wide controls on the row a pane shows above
// its diff: the layout and wrapping toggles and the expand control. Keeping
// them with the diff they change, instead of the window's top bar, puts them
// where the user looks while reading the diff.
func (a *app) diffViewOptions() {
	a.diffViewOptionsWith(nil, true)
}

// diffViewOptionsWith adds pane-specific controls before the ordinary diff
// actions and optionally includes their expand control. Commit details lead
// with the file/diff orientation switch; their resizable message/file panes
// use middle dividers instead of a maximize control.
func (a *app) diffViewOptionsWith(leading func(), includeExpand bool) {
	// Own the gap here rather than inheriting each pane's header spacing. Text
	// buttons keep their natural width, so translations never collide with the
	// fixed-width icon controls beside them.
	a.keyboardBar("options", ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)), func() {
		if leading != nil {
			leading()
		}
		a.diffWhitespaceButton()
		a.diffContextButton()
		a.diffLayoutButton()
		a.diffWrapButton()
		a.exportDiffButton()
		if includeExpand {
			a.expandDiffButton()
		}
	})
}

// compareDiffControlsActive says the diff options on screen are Compare's own:
// its file diffs read with them. A commit chosen on the commit tabs is an
// ordinary commit diff, read with the options every other commit shares.
func (a *app) compareDiffControlsActive() bool {
	return a.workspaceTab == sectionCompare && !a.fileHistoryOpen && a.compareEffectiveTab() == compareTabFiles
}

// toggleDiffWhitespace changes the patch, rather than just its presentation.
// Compare owns independent options; every ordinary diff shares the others.
func (a *app) toggleDiffWhitespace() {
	if a.compareDiffControlsActive() {
		a.compare.options.IgnoreWhitespace = !a.compare.options.IgnoreWhitespace
		a.refreshAppliedCompare()
		return
	}
	a.diffOptions.IgnoreWhitespace = !a.diffOptions.IgnoreWhitespace
	a.reloadOrdinaryDiffs()
}

// cycleDiffContext keeps the control compact in six diff headers while
// offering the useful no-context, narrow, default and generous readings.
func (a *app) cycleDiffContext() {
	choices := []int{0, 1, 3, 5, 10}
	current := a.diffOptions.ContextLines
	if a.compareDiffControlsActive() {
		current = a.compare.options.ContextLines
	}
	next := 3
	for i, choice := range choices {
		if current == choice {
			next = choices[(i+1)%len(choices)]
			break
		}
	}
	if a.compareDiffControlsActive() {
		a.compare.options.ContextLines = next
		a.compare.context = fmt.Sprintf("%d", next)
		a.refreshAppliedCompare()
		return
	}
	a.diffOptions.ContextLines = next
	a.reloadOrdinaryDiffs()
}

func canonicalDiffOptions(options repository.DiffOptions) bool {
	return !options.IgnoreWhitespace && options.ContextLines == 3
}

// reloadOrdinaryDiffs drops only patches, never the file/commit lists around
// them. Existing identity checks and tokens reject every superseded response.
func (a *app) reloadOrdinaryDiffs() {
	a.lineSelectMode = false
	if change, ok := a.selectedChange(); !ok || !change.file.HasMergeConflicts {
		a.beginDiff()
	}
	a.commitDiffHash, a.commitDiffPath = "", ""
	a.commitDiffPatch, a.commitDiffError = "", ""
	a.commitDiffState = nil
	a.commitDiffMedia = nil
	a.commitDiffLoading = false

	a.branchCommitToken++
	a.branchCommitDiffHash, a.branchCommitDiffPath = "", ""
	a.branchCommitDiffPatch, a.branchCommitDiffError = "", ""
	a.branchCommitDiffState = nil
	a.branchCommitDiffMedia = nil
	a.branchCommitDiffLoading = false

	a.resetCompareCommitDiff()

	a.stashDiffHash, a.stashDiffPath = "", ""
	a.stashDiffPatch, a.stashDiffError = "", ""
	a.stashDiffState = nil
	a.stashDiffMedia = nil
	a.stashDiffLoading = false

	if a.fileHistoryOpen && a.fileHistorySelected >= 0 &&
		a.fileHistorySelected < len(a.fileHistoryCommits) &&
		a.fileHistorySelectedFile >= 0 && a.fileHistorySelectedFile < len(a.fileHistoryFiles) {
		a.loadFileHistoryDiff(a.fileHistoryCommits[a.fileHistorySelected],
			a.fileHistoryFiles[a.fileHistorySelectedFile], true)
	}
}

func (a *app) diffWhitespaceButton() {
	// A constructor appends its button, so choose the active look before
	// building it rather than replacing a plain button with a primary one.
	options := a.diffOptions
	if a.compareDiffControlsActive() {
		options = a.compare.options
	}
	var button ui.Element
	if options.IgnoreWhitespace {
		button = compactIconButton(navPrimaryButton(""))
	} else {
		button = compactIconButton(navButton(""))
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr("Toggle whitespace-only diff changes")).
		Tooltip(tr("Alt+W · Hide or show whitespace-only changes")).Clicked()
	button.Children(func() {
		ui.Icon(diffWhitespaceIcon).Style(s.FontSize(14))
	})
	if clicked {
		a.toggleDiffWhitespace()
	}
}

func (a *app) diffContextButton() {
	c := ui.Current()
	options := a.diffOptions
	if a.compareDiffControlsActive() {
		options = a.compare.options
	}
	button := compactIconButton(navButton(""))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr("Change diff context lines")).
		Tooltip(tr("Alt+U · Cycle through 0, 1, 3, 5, and 10 context lines")).Clicked()
	button.Children(func() {
		// Keep the current count visible without a long text-only button in
		// the icon toolbar.
		ui.Row().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
			ui.Icon(diffContextIcon).Style(s.FontSize(14))
			// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d", options.ContextLines).Style(s.FontSize(c.Theme().FontSize - 2))
		})
	})
	if clicked {
		a.cycleDiffContext()
	}
}

// fullscreenCommitDetail returns the selected commit and its existing
// detail state for the metadata pane above a commit's whole-window diff.
func (a *app) fullscreenCommitDetail() (repository.Commit, commitDetailViewState, bool) {
	if a.fileHistoryOpen {
		return repository.Commit{}, commitDetailViewState{}, false
	}
	switch a.workspaceTab {
	case sectionHistory, sectionGraph, sectionReflog:
		commit, ok := a.selectedVisibleCommit()
		return commit, a.historyCommitDetailViewState(), ok
	case sectionTags:
		if detail := a.tagDetails.detail; detail.Name != "" {
			return detail.Commit, a.historyCommitDetailViewState(), true
		}
		return repository.Commit{}, commitDetailViewState{}, false
	case sectionBranches:
		if a.selectedBranchCommit < 0 || a.selectedBranchCommit >= len(a.branchCommits) {
			return repository.Commit{}, commitDetailViewState{}, false
		}
		return a.branchCommits[a.selectedBranchCommit], a.branchCommitDetailViewState(), true
	case sectionCompare:
		if commit, ok := a.compareCommitsSelected(); ok {
			return commit, a.compareCommitDetailViewState(), true
		}
		return repository.Commit{}, commitDetailViewState{}, false
	default:
		return repository.Commit{}, commitDetailViewState{}, false
	}
}

// diffFullscreenView draws the active diff over the workspace, with the way
// back at its top right and, beside the diff, the files it can switch between.
// Commit diffs also have a compact details card above a draggable middle
// divider; pulling it down reveals the shared metadata/Markdown renderer.
func (a *app) diffFullscreenView(overlayTopInset float32) {
	c := ui.Current()
	if !a.diffFullscreen {
		return
	}
	theme := c.Theme()
	target, ok := a.activeDiff()
	if a.diffZen {
		a.diffZenView(theme, target, ok)
		return
	}
	ui.Overlay(func() {
		panel := ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Top(overlayTopInset), s.Right(0), s.Bottom(0), s.Padding(islandGap/2), s.Gap(0), s.Background(islandBackdrop(theme))).Modal()
		modalEnterGrow(panel)
		a.registerTerminalModalShortcuts(panel)
		if !a.settings.DisableShortcuts {
			panel.OnShortcut(0, ui.KeyF6, func() { a.cycleKeyboardPane(1) })
			panel.OnShortcut(ui.Shift, ui.KeyF6, func() { a.cycleKeyboardPane(-1) })
		}
		panel.Children(func() {
			a.headerViewWithID("fullscreen-toolbar")
			commit, detailState, hasCommitDetails := a.fullscreenCommitDetail()
			showCommitDetails := ok && hasCommitDetails
			if showCommitDetails && a.diffFullscreenDetailsHeight < diffFullscreenDetailsMinHeight {
				a.diffFullscreenDetailsHeight = diffFullscreenDetailsMinHeight
			}
			renderHeader := func(details func()) {
				card := ui.Column().Style(s.Gap(10), s.Padding(10, 14))
				if showCommitDetails {
					// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
					card.Grow(1)
				}
				islandCard(card).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
						ui.Icon(diffSplitIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text(target.title).Style(s.FontSize(17), s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(target.title)
								if path := target.path; path != "" {
									// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
									services := c.Services()
									flatIconButton("Copy file path", "Copy the file path", copyIcon, 14, 3, false,
										func() { a.notifyCopied(services, "relative path", path) })
								}
							})
							if target.subtitle != "" {
								ui.Text(target.subtitle).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true))
							}
						})
						if a.compareDiffControlsActive() {
							a.compareDiffViewOptions(true)
						} else {
							a.diffWhitespaceButton()
							a.diffContextButton()
							a.diffLayoutButton()
							a.diffWrapButton()
							a.exportDiffButton()
							iconButton("Restore diff view", "Restore diff view", shrinkIcon, false, a.closeDiffFullscreen)
						}
					})
					if details != nil {
						detailsScroll := ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Label(tr("Commit details"))
						if a.diffFullscreenDetailsScroll.MaxY > 0 {
							detailsScroll.KeepScrollbars(true)
						}
						detailsScroll.TrackScroll(&a.diffFullscreenDetailsScroll)
						detailsScroll.Children(details)
					}
				})
			}
			renderDiff := func() {
				if !ok {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(tr("There is no diff to show.")).Style(s.TextColor(s.Palette.TextMuted))
					})
					return
				}
				files := a.fullscreenDiffFiles()
				a.diffFullscreenRows = files
				if len(files) == 0 {
					a.diffFullscreenDiff(theme, target)
					return
				}
				a.diffFullscreenFilesView(theme, target, files)
			}
			if showCommitDetails {
				paneSplitVerticalReserve(&a.diffFullscreenDetailsHeight, diffRegionMinHeight, diffFullscreenDetailsSplitInset, func() {
					if a.diffFullscreenDetailsHeight <= diffFullscreenDetailsMinHeight+1 {
						renderHeader(nil)
						return
					}
					renderHeader(func() {
						a.commitDetailMetadataBody(&commit, detailState, &a.diffFullscreenMessageScroll)
					})
				}, renderDiff).Style(s.Grow(1))
				return
			}
			renderHeader(nil)
			// The file actions sit in an island of their own rather than on
			// the drawer's bare backdrop, matching the island language
			// every other pane uses.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.workspaceTab == sectionChanges {
				islandCard(ui.Column().Style(s.Padding(8, 10), s.Gap(4))).Children(func() {
					if !a.selectionToolsAvailable() {
						return
					}
					if a.hunkMode {
						selectionToolGroup().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
							a.hunkModeButton()
							a.hunkActionControls()
						})
					} else {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
							a.hunkModeButton()
						})
					}
					if a.lineSelectionAvailable() {
						a.syncLineSelection()
						a.lineSelectionControls(false)
					}
				})
			}
			renderDiff()
		})
		panel.OverlayShortcut(0, ui.KeyEscape, func() {
			a.closeDiffFullscreen()
		})
	})
}

// fullscreenFile is one row of the whole-window diff's file list: what the row
// shows and what choosing it does. id tells apart the same path on both sides
// of a file, which the Changes section lists twice.
type fullscreenFile struct {
	id       string
	label    string
	status   string
	previous string
	staged   bool
	current  bool
	choose   func()
}

// fullscreenDiffFiles are the files the whole-window diff can switch between:
// the ones the pane it reads lists, with the choice that shows each. Choosing
// a row moves that pane's own selection, so reading another file there and
// here is the same act.
func (a *app) fullscreenDiffFiles() []fullscreenFile {
	if a.fileHistoryOpen {
		if a.fileHistorySelected < 0 || a.fileHistorySelected >= len(a.fileHistoryCommits) {
			return nil
		}
		commit := a.fileHistoryCommits[a.fileHistorySelected]
		files := make([]fullscreenFile, 0, len(a.fileHistoryFiles))
		for i, file := range a.fileHistoryFiles {
			files = append(files, fullscreenFile{
				id:       "file-history\x00" + file.Path,
				label:    file.Path,
				status:   file.Status,
				previous: file.PreviousPath,
				current:  i == a.fileHistorySelectedFile,
				choose: func() {
					a.fileHistorySelectedFile = i
					a.loadFileHistoryDiff(commit, file, false)
				},
			})
		}
		return files
	}
	switch a.workspaceTab {
	case sectionChanges:
		files := make([]fullscreenFile, 0, len(a.changeRows))
		for i, row := range a.changeRows {
			if !row.isFile() {
				continue
			}
			files = append(files, fullscreenFile{
				id:       row.sideKey() + "\x00" + row.file.Path,
				label:    row.file.Path,
				status:   row.file.Status,
				previous: row.file.PreviousPath,
				staged:   row.staged,
				current:  i == a.selectedFile,
				choose:   func() { a.selectedFile = i },
			})
		}
		return files
	case sectionWorktrees:
		state := &a.worktreeChanges
		files := make([]fullscreenFile, 0, len(state.files))
		for i, file := range state.files {
			files = append(files, fullscreenFile{
				id:       "worktree\x00" + file.Path,
				label:    file.Path,
				status:   file.Status,
				previous: file.PreviousPath,
				current:  i == state.selected,
				choose:   func() { state.selected = i },
			})
		}
		return files
	case sectionHistory, sectionGraph, sectionTags, sectionReflog:
		files := make([]fullscreenFile, 0, len(a.commitFiles))
		for i, file := range a.commitFiles {
			files = append(files, fullscreenFile{
				id:      "commit\x00" + file.Path,
				label:   file.Path,
				status:  file.Status,
				current: i == a.selectedCommitFile,
				choose:  func() { a.selectedCommitFile = i },
			})
		}
		return files
	case sectionBranches:
		files := make([]fullscreenFile, 0, len(a.branchCommitFiles))
		for i, file := range a.branchCommitFiles {
			files = append(files, fullscreenFile{
				id:      "branch-commit\x00" + file.Path,
				label:   file.Path,
				status:  file.Status,
				current: i == a.selectedBranchCommitFile,
				choose:  func() { a.selectedBranchCommitFile = i },
			})
		}
		return files
	case sectionCompare:
		if a.compareEffectiveTab() != compareTabFiles {
			state := &a.compare.commits
			files := make([]fullscreenFile, 0, len(state.files))
			for i, file := range state.files {
				files = append(files, fullscreenFile{
					id:      "compare-commit\x00" + file.Path,
					label:   file.Path,
					status:  file.Status,
					current: i == state.selectedFile,
					choose:  func() { state.selectedFile = i },
				})
			}
			return files
		}
		files := make([]fullscreenFile, 0, len(a.compare.files))
		for i, file := range a.compare.files {
			files = append(files, fullscreenFile{
				id:       "compare\x00" + file.Path,
				label:    file.Path,
				status:   file.Status,
				previous: file.PreviousPath,
				current:  i == a.compare.selected,
				choose:   func() { a.selectCompareSource(i) },
			})
		}
		return files
	case sectionStash:
		files := make([]fullscreenFile, 0, len(a.stashFiles))
		for i, file := range a.stashFiles {
			files = append(files, fullscreenFile{
				id:       "stash\x00" + file.Path,
				label:    file.Path,
				status:   file.Status,
				previous: file.PreviousPath,
				current:  i == a.selectedStashFile,
				choose:   func() { a.selectedStashFile = i },
			})
		}
		return files
	}
	return nil
}

// diffFullscreenFilesView draws the whole-window diff beside the files it
// reads: the pane's files on the left, the diff on the right, and a line
// between them the user drags to give one more room than the other.
func (a *app) diffFullscreenFilesView(theme *ui.Theme, target shownDiff, all []fullscreenFile) {
	files := all
	if query := a.fullscreenFileFinderQuery(); query != "" {
		files = make([]fullscreenFile, 0, len(all))
		for _, file := range all {
			if strings.Contains(strings.ToLower(file.label+"\n"+file.previous), strings.ToLower(query)) {
				files = append(files, file)
			}
		}
	}
	current := -1
	for i, file := range files {
		if file.current {
			current = i
		}
	}
	collapsiblePaneSplit(&a.diffFullscreenFilesWidth, &a.diffFullscreenFilesCollapsed,
		"Expand changed files", func() {
			islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(10))).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(folderIcon).Style(s.FontSize(13), s.TextColor(theme.TextMuted))
					ui.Text(tr("Changed files")).Style(s.FontWeight(s.Bold), s.Grow(1))
					ui.Badge(fmt.Sprintf("%d", len(all)))
					a.fullscreenFileFinderButton()
					paneCollapseButton(&a.diffFullscreenFilesCollapsed, "Collapse changed files")
				})
				a.fullscreenFileFinderRow(len(files), len(all))
				if len(files) == 0 && len(all) > 0 {
					listSearchEmpty("No files match this filter")
					return
				}
				// The list's choice follows the file the diff shows, so the
				// accent marks the one being read.
				a.diffFullscreenFile = current
				// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
				list := a.keyboardList(&a.diffFullscreenFileList, len(files)).Style(s.Grow(1)).Rows(func(row ui.ListRow) {
					file := files[row.Index]
					style := diffFileStyle(theme, file.status)
					ui.Row(row.Context).Style(s.Gap(8), s.Align(s.Center), s.Padding(6, 8)).Children(func() {
						fileTypeMark(row.Context, file.label, 13, row.Selected())
						ui.Text(row.Context, file.label).Style(s.Grow(1), s.SingleLine(true)).Tooltip(file.label)
						switch {
						case file.staged:
							// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(row.Context, tr("Staged")).Style(s.TextColor(secondaryRowColor(theme, row)), s.FontSize(theme.FontSize-1))
						case file.previous != "":
							// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(row.Context, "← "+file.previous).
								Style(s.TextColor(secondaryRowColor(theme, row)), s.FontSize(theme.FontSize-1), s.SingleLine(true))
						}
						statusSlot(row.Context, statusLetter(file.status), rowStatusColor(theme, row, style))
					}).OnClick(func() {
						a.diffFullscreenFile = row.Index
						file.choose()
					})
				})
				// The keys move the list too, and the row they land on is the
				// file to read.
				if a.keyboardListChanged(&a.diffFullscreenFileList, list) && a.diffFullscreenFile >= 0 && a.diffFullscreenFile < len(files) {
					files[a.diffFullscreenFile].choose()
				}
			})
		}, func() {
			islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(10))).Children(func() {
				a.diffFullscreenDiff(theme, target)
			})
		})
}

// diffFullscreenDiff is the body of the whole-window diff: the file, the
// spinner of a read still running, why the read failed, or the word that there
// is no text.
func (a *app) diffFullscreenDiff(theme *ui.Theme, target shownDiff) {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case target.state != nil:
		// Scroll bars of a diff appear only while the pointer is over it, which
		// leaves a whole-window diff of thousands of lines with no sign of its
		// length or position. Keep them showing here.
		target.state.KeepScrollbars = true
		a.keyboardDiffViewerWithID(target.state, "fullscreen-diff")
	case target.media != nil:
		mediaReviewView(target.media, target.path)
	case a.activeDiffLoading():
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner().Label(tr("Loading diff"))
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Loading diff…")).Style(s.TextColor(theme.TextMuted))
		})
	case a.activeDiffError() != "":
		// TODO(mygo 1.0): .TextColor(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(a.activeDiffError()).Style(s.TextColor(theme.Danger)).Selectable()
	default:
		// In the middle of the pane, as the in-window view puts it.
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("There is no diff to show.")).Style(s.TextColor(theme.TextMuted))
		})
	}
}

func (a *app) closeDiffFullscreen() {
	a.diffFullscreen = false
	a.diffZen = false
}

// openDiffZen opens the diff the pane shows as a focused modal, for reading it
// with nothing else on screen.
func (a *app) openDiffZen() {
	if _, ok := a.activeDiff(); !ok {
		return
	}
	a.openDiffFullscreen()
	a.diffZen = true
	// The file list starts folded; the icon at the tabs' left opens it.
	a.diffZenFiles = false
	a.closeFullscreenFileFinder()
}

// diffZenButton floats at the top right of an in-pane diff, above its content
// and clear of its scrollbar, so one click enters zen mode.
func (a *app) diffZenButton() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.88)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	button := navButtonBase().Style(s.Position(s.Absolute), s.Top(6), s.Right(18), s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.Radius), s.Background(s.Palette.
		Surface.Alpha(0.88)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border)).
		Label(tr("Zen mode")).Tooltip(tr("Read this diff on its own in a large window"))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Clicked()
	button.Children(func() {
		ui.Icon(zenIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
	})
	if clicked {
		a.openDiffZen()
	}
}

// diffZenView is the zen modal: a large panel with the diff alone and the X
// that closes it at its top right.
func (a *app) diffZenView(theme *ui.Theme, target shownDiff, ok bool) {
	c := ui.Current()
	ui.Overlay(func() {
		// Zen mode takes the whole window: no margin, so no backdrop shows
		// around the diff.
		// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		back := ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(theme.Background)).Modal()
		modalEnterGrow(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			panel := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8), s.Gap(6), s.Background(theme.Background)).
				Role(ui.RoleDialog).Label(tr("Zen mode"))
			panel.Children(func() {
				// The tabs name the file, so the close button rides at their right
				// end; with no files there is no strip and the button has a row.
				closeButton := func() {
					iconButton("Close zen mode", "Escape", closeIcon, false, a.closeDiffFullscreen)
				}
				src, found := a.diffFileSource()
				hasFiles := found && src.count > 0
				// Zen mode covers the title bar, but on macOS AppKit still
				// draws its traffic lights above it: the top row starts clear
				// of them, as the title bar's own row does.
				lights := func() {
					if systemWindowControls {
						// TODO(mygo 1.0): .Width(max(c.TitleBar().Left-8, 0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(max(c.TitleBar().Left-8, 0)), s.NoShrink(true))
					}
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if hasFiles {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(6), s.NoShrink(true)).Children(func() {
						lights()
						a.diffZenFilesToggle()
						ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							a.drawDiffTabStripWith(closeButton)
						})
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.NoShrink(true)).Children(closeButton)
					ui.Divider()
				}
				ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Gap(6), s.Align(s.Stretch)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if hasFiles && a.diffZenFiles {
						a.diffZenFileList(theme, src)
						// TODO(mygo 1.0): .Background(theme.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(theme.Border), s.NoShrink(true))
					}
					ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0)).Children(func() {
						if ok {
							a.diffFullscreenDiff(theme, target)
						}
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeDiffFullscreen()
			}
		})
	})
}

// diffEditorTheme tunes what a changed line is tinted with under the high
// contrast themes, whose grounds are pure black and pure white. The toolkit
// tints a line by mixing a fifth of the added or deleted color into the ground:
// on black that is too dark to see with the usual colors, so the dark one gets
// brighter greens and reds and its lines show clearly; on white the usual
// colors are vivid enough to be heavy, so the light one takes them halfway to
// the ground. Other themes keep the defaults.
func (a *app) diffEditorTheme() *editor.Theme {
	c := ui.Current()
	dark := a.settings.Theme == "High Contrast"
	theme := c.Theme()
	highContrast := dark || a.settings.Theme == "High Contrast Light"
	if !highContrast && theme.Dark {
		return nil
	}
	key := a.settings.Theme + fmt.Sprint(s.Palette.Background)
	if a.diffTheme != nil && a.diffThemeFor == key {
		return a.diffTheme
	}
	var added, deleted, modified s.Color
	if !highContrast {
		// The editor tints a changed line with a small share of these colors, so
		// the toolkit's bright light-theme greens and reds all but vanish on a
		// pale page. Deeper hues keep the same share clearly visible.
		added, deleted, modified = s.Hex("#118c3f"), s.Hex("#d01d33"), s.Hex("#0a6fd6")
	} else if dark {
		added, deleted, modified = s.Hex("#6dffa8"), s.Hex("#ff8a8a"), s.Hex("#9fe0ff")
	} else {
		base := editor.DefaultTheme(theme)
		toward := func(color s.Color) s.Color {
			mix := func(from, to uint8) uint8 { return uint8((int(from) + int(to)) / 2) }
			return s.RGB(mix(s.Palette.Background.R, color.R), mix(s.Palette.Background.G, color.G), mix(s.Palette.Background.B, color.B))
		}
		added, deleted, modified = toward(base.Added), toward(base.Deleted), toward(base.Modified)
	}
	a.diffThemeFor = key
	a.diffTheme = &editor.Theme{Added: added, Deleted: deleted, Modified: modified}
	if dark {
		// Changed lines are the page mixed with a fixed share of the change color,
		// so on pure black they stay almost black. A page one step above black
		// lifts every tint, connector and gutter while text keeps full contrast.
		a.diffTheme.Background = s.Hex("#161616")
	}
	return a.diffTheme
}

// diffZenFilesToggle is the icon at the left of zen mode's tab strip that opens
// and closes the list of the page's files beside the diff.
func (a *app) diffZenFilesToggle() {
	label, tip, icon := "Show files", "Show the list of files on the left", paneCollapsedIcon
	if a.diffZenFiles {
		label, tip, icon = "Hide files", "Hide the list of files", paneExpandedIcon
	}
	button := paneToggle(navButtonBase()).Label(tr(label)).Tooltip(tr(tip)).Style(s.NoShrink(true), s.Margin(5, 0, 0, 0))
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
	})
	// TODO(mygo 1.0): this handler changes a.diffZenFiles, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	button.OnClick(func() {
		a.diffZenFiles = !a.diffZenFiles
	})
}

// zenTreeMemo keeps the tree rows of the file list beside a diff while the
// paths, the folds and the layout stay as they were, so a frame of scrolling
// the diff does not build the tree again.
type zenTreeMemo struct {
	scope     string
	sum       uint64
	count     int
	mode      bool
	collapsed uint64
	rows      []fileTreeRow
	valid     bool
}

func (m *zenTreeMemo) get(a *app, scope string, paths []string) []fileTreeRow {
	h := fnv.New64a()
	for _, p := range paths {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
	}
	sum, collapsed := h.Sum64(), collapsedSignature(a.fileTreeCollapsed)
	if m.valid && m.scope == scope && m.sum == sum && m.count == len(paths) && m.mode == a.fileTreeMode && m.collapsed == collapsed {
		return m.rows
	}
	*m = zenTreeMemo{scope: scope, sum: sum, count: len(paths), mode: a.fileTreeMode, collapsed: collapsed,
		rows: a.fileTreeRows(scope, paths), valid: true}
	return m.rows
}

// diffZenFileList lists the files of the page the diff belongs to as the same
// folder tree the Commit files pane draws; choosing a file shows its diff, as
// choosing its tab does.
func (a *app) diffZenFileList(theme *ui.Theme, src diffFileSource) {
	scope := "zen\x00" + src.scope
	var paths []string
	var origin []int
	total := 0
	for i := 0; i < src.count; i++ {
		if src.label(i) != "" {
			total++
		}
	}
	// The finder narrows the list by path, as in the Commit files pane.
	visible := filteredSourceRows(src.count, a.fullscreenFileFinderQuery(), src.label)
	for _, i := range visible {
		if label := src.label(i); label != "" {
			paths = append(paths, label)
			origin = append(origin, i)
		}
	}
	rows := a.diffZenTreeMemo.get(a, scope, paths)
	// A commit's files carry their line counts and status, as the Commit files
	// pane shows them.
	var files []repository.CommitFile
	title := "Files"
	if _, state, ok := a.fullscreenCommitDetail(); ok && state.files != nil && len(*state.files) == src.count {
		files, title = *state.files, "Commit files"
	}
	ui.Column().Style(s.Width(300), s.NoShrink(true), s.Height(s.Fill), s.Gap(6), s.Padding(4, 6, 0, 2)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(folderIcon).Style(s.FontSize(13), s.TextColor(theme.Accent))
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.Grow(1))
			ui.Badge(fmt.Sprintf("%d", total))
			a.fullscreenFileFinderButton()
			a.fileTreeModeButton()
		})
		a.fullscreenFileFinderRow(len(paths), total)
		// Only the rows in view are built: a commit of hundreds of files
		// would otherwise lay out every row on each frame of a scroll.
		// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
		// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
		ui.List(&a.diffZenFileTree, len(rows)).Style(s.Grow(1), s.MinHeight(0)).Label(tr(title)).Rows(func(r ui.ListRow) {
			item := rows[r.Index]
			c := r.Context
			if item.isDirectory() {
				a.fileTreeDirectoryRow(c, scope, item, false, func() {})
				return
			}
			source := origin[item.source]
			selected := source == src.current
			// TODO(mygo 1.0): .Padding(float32(8 + treeIndentStep*item.depth)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(theme.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			row := navButtonBase(c).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(6, 8, 6, float32(8+treeIndentStep*item.depth)), s.Radius(theme.Radius)).
				Label(item.path)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case selected:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Background(theme.Accent)
			case row.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Background(theme.SurfaceHover)
			}
			row.Children(func() {
				fileTypeMark(c, item.path, 13, selected)
				text := ui.Text(c, item.name).Style(s.Grow(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(item.path)
				if selected {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					text.TextColor(theme.AccentText)
				}
				if files != nil {
					file := files[source]
					commitFileDiffStat(c, file, selected)
					color := fileStatusColor(theme, file.Status)
					if selected {
						color = theme.AccentText
					}
					statusSlot(c, statusLetter(file.Status), color)
				}
			})
			row.OnClick(func() {
				src.choose(source)
			})
			// As in the other file lists, a double click keeps the tab.
			// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
			if row.DoubleClicked() {
				path := item.path
				a.queueDiffTab(func() { a.diffTabs.setPinned(path, true) })
			}
		})
	})
}

// zenTabStrip is the open-files strip of a pane with the zen icon at its right
// end. The icon stands in for the one that floats over the diff, which then
// stays out of the diff's corner.
func (a *app) zenTabStrip() {
	a.diffTabStripWith(func() {
		a.zenInStrip = true

		button := paneToggle(navButtonBase()).Style(s.NoShrink(true)).
			Label(tr("Zen mode")).Tooltip(tr("Read this diff on its own in a large window"))
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		clicked := button.Clicked()
		button.Children(func() {
			ui.Icon(zenIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
		})
		if clicked {
			a.openDiffZen()
		}
	})
}

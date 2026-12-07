package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
	c := ui.Current()
	a.frame(c.Theme().Dark, 0)
}

// frame builds one page under a theme whose light or dark base the window
// settled: a tab draws inside the window's chrome, which does the same, so
// the System theme resolves against the desktop rather than against a palette
// the chrome already applied.
func (a *app) frame(systemDark bool, topInset float32) {
	// A fault while building a frame must not close the window: it is caught,
	// remembered, and the next pass draws the safe screen. The handler returns
	// without building another element, because MyGo restores the frame's
	// parent only on a normal return, and the next pass starts from the root.
	defer a.recoverView()
	if a.crash != "" {
		a.crashView()
		return
	}
	if uiFaultHook != nil {
		uiFaultHook()
	}
	// The theme is settled before anything builds, so every pane, menu and
	// tooltip of the frame takes its colors and metrics.
	a.applySettingsFor(systemDark)
	a.bodyView(topInset)
}

// bodyView builds the page after the theme and the language are settled.
// topInset is the room the window's own chrome takes above the page, so the
// notifications and macOS's native window controls stay clear of overlays.
func (a *app) bodyView(topInset float32) {
	c := ui.Current()
	a.keyboardPrevious = append(a.keyboardPrevious[:0], a.keyboardPanes...)
	a.keyboardPanes = a.keyboardPanes[:0]
	a.keyboardRectsPrev, a.keyboardRects = a.keyboardRects, a.keyboardRectsPrev
	if a.keyboardRects == nil {
		a.keyboardRects = map[string]ui.Rect{}
	}
	clear(a.keyboardRects)
	a.buttons, a.keyboardSeq = a.buttons[:0], 0
	if a.buttonArea == nil {
		a.buttonArea = map[int]ui.Rect{}
	}
	clear(a.buttonArea)
	clear(a.buttonSeen)
	a.buttonEnterPrev, a.buttonEnter = a.buttonEnter, a.buttonEnterPrev
	a.buttonReturnPrev, a.buttonReturn = a.buttonReturn, a.buttonReturnPrev
	if a.buttonEnter == nil {
		a.buttonEnter, a.buttonReturn = map[int]int{}, map[int]int{}
	}
	clear(a.buttonEnter)
	clear(a.buttonReturn)
	a.homeRowStop = -1
	buttonSink = a
	defer func() { buttonSink = nil }()
	a.applyPendingRecent()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	a.services = c.Services()
	a.installShortcutObserver()
	a.registerShortcuts()
	overlayTopInset := float32(0)
	if systemWindowControls {
		// AppKit keeps its traffic lights above window-relative overlays.
		// Leave them the title bar and its divider; other platforms draw
		// their controls in the overlay-free chrome and keep the old layout.
		overlayTopInset = topInset
	}
	if a.state == stateReady {
		a.flushEdits()
		a.appView(overlayTopInset)
	} else if a.overview != nil {
		a.overviewView()
	} else {
		a.welcomeView(topInset)
	}
	a.branchFullscreenView(overlayTopInset)
	a.diffFullscreenView(overlayTopInset)
	a.requestDiffFullscreen(overlayTopInset)
	a.commitActionModals()
	a.rebasePlanModal()
	a.branchFormModal()
	a.backupBranchModal()
	a.backupStashedModal()
	a.stackSyncModal()
	a.repositoryPerformanceModal()
	a.moveCommitsModal()
	a.recoveryModal()
	a.stashFormModal()
	a.stashRenameModal()
	a.reflogFilterModal()
	a.listFilterModals()
	a.remoteFormModal()
	a.forkRemoteModal()
	a.remoteWebURLFormModal()
	a.commitFormModal()
	a.commitPatternModal()
	a.tagFormModal()
	a.worktreeFormModal()
	a.agentTaskFormModal()
	a.worktreeMoveFormModal()
	a.worktreeLockFormModal()
	a.worktreeRepairFormModal()
	a.worktreePruneFormModal()
	a.submoduleFormModal()
	a.submoduleEditModal()
	a.homeWorktreesModal()
	a.overviewPickerModal()
	a.overviewSetupModal(a.pickerEdit)
	a.recentRenameModal()
	a.codeFileFormModal()
	a.codeWorkspaceFolderModal()
	a.codeLanguageDialogView()
	a.terminalRenameModal()
	a.cloneModal()
	a.bisectFormModal()
	a.exportPatchFormModal()
	a.sshWorkspaceModal()
	a.hostingAccessModal()
	a.hostingToolPathsModal()
	a.changeRequestFilterModal()
	a.changeRequestDisplayOptions()
	a.patchPreviewModal()
	a.customPatchModal()
	a.customPatchHistoryModal()
	a.changeCourierModal()
	a.commandLogModal()
	a.commandPromptModal()
	a.settingsModal()
	a.themeEditorModal()
	a.keybindingsModal()
	a.commitFilterModal()
	a.branchListFilterModal()
	a.historyChangesModal()
	a.confirmModal()
	a.sshHostKeyModal()
	// Last of the dialogs: the switch that raises it sits in Settings and in
	// the recovery dialog, and the notice must show above both.
	a.safetyJournalWarningModal()
	a.keyboardTextFocus = c.FocusTakesText()
	a.finishKeyboardFrame()
	// Notifications are queued by the actions this pass ran, so they are
	// added after everything else and drawn over it.
	a.flushToasts()
	a.toastViewport(topInset)
}

// recoverView contains a panic raised while the frame built. It records what
// happened, tells the command log, and asks for another frame, on which the
// safe screen draws. If the safe screen itself fails, the last good frame is
// left alone rather than scheduling a loop.
func (a *app) recoverView() {
	c := ui.Current()
	r := recover()
	if r == nil || a.crash != "" {
		return
	}
	a.crash = describeFault(r)
	if a.commandLog != nil {
		a.commandLog.Note("Unexpected UI failure: " + a.crash)
	}
	if c != nil {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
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
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(14), s.Padding(28)).Children(func() {
		// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(52), s.Height(52), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
			Danger.Alpha(0.14))).Children(func() {
			ui.Icon(conflictIcon).Style(s.FontSize(26), s.TextColor(s.Palette.Danger))
		})
		ui.Text(tr("This window hit an unexpected problem")).Style(s.FontSize(21), s.FontWeight(s.Bold), s.TextAlign(s.Center))
		ui.Text(tr("The fault was contained, and the repository was not changed by it. "+
			"Go back to the picker, or try drawing the window again.")).
			Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(560))
		ui.Text(a.crash).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center), s.MaxWidth(560)).Selectable()
		ui.Row().Style(s.Gap(8)).Children(func() {
			// TODO(mygo 1.0): this handler changes a.crash, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			navPrimaryButton(tr("Back to repositories")).OnClick(func() {
				a.crash = ""
				a.closeRepository()
			})
			navButton(tr("Try again")).OnClick(func() {
				a.crash = ""
			})
		})
	})
}

// applySettingsFor settles the language and the theme from the stored
// preferences. The System theme asks the window for the desktop's appearance
// rather than the palette this frame already applied, so the window chrome and
// its pages agree on it.
func (a *app) applySettingsFor(systemDark bool) {
	c := ui.Current()
	currentLanguage = normalizeLanguage(a.settings.Language)
	quitOnClose = a.settings.QuitOnClose
	c.SetTheme(themeForSettingsCached(a.settings, systemDark))
	a.applyBufferFonts()
	a.syncHomeBackground()
}

// pickerErrorView shows a failed open beside the path form while the recent
// list remains available.
func (a *app) pickerErrorView() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.MaxWidth(720), s.Width(s.Fill), s.AlignSelf(s.Center), s.Gap(6), s.Padding(16, 18), s.Background(s.Palette.
		Danger.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Danger.Alpha(0.45)), s.Radius(theme.Radius+4)).
		Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(abortIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Danger))
				ui.Text(tr("Could not open repository")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.
					Danger))
			})
			ui.Text(a.errMessage).Style(s.TextColor(s.Palette.TextMuted))
		})
}

// loadingView is the whole picker while a repository opens: the field, the
// history and the shortcuts step aside for one quiet page with the way out.
func (a *app) loadingView() {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		a.homeBackgroundView()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(16), s.Padding(28)).Children(func() {
			ui.Box().Style(s.Width(80), s.Height(80), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				appLogo(80)
			})
			ui.Text(tr("Opening repository")).Style(s.FontSize(22), s.FontWeight(s.Bold))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.path != "" {
				ui.Text(a.path).Style(s.TextColor(s.Palette.TextMuted), s.MaxWidth(660), s.TextAlign(s.Center), s.SingleLine(true)).Tooltip(a.path)
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Spinner().Label(tr("Opening repository"))
				ui.Text(tr("Reading branches, changes and history…")).Style(s.TextColor(s.Palette.TextMuted))
			})
			navButton(tr("Cancel")).Tooltip(tr("Cancel (Escape) — stop opening and go back to the picker")).OnClick(func() {
				a.cancelLoading()
			})
		})
	})
}

// initPromptView offers to adopt a folder that holds no Git repository yet:
// initialize it here, choose another folder, or leave it as it is.
func (a *app) initPromptView() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(s.Palette.Warning.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(s.Palette.Warning.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.MaxWidth(720), s.Width(s.Fill), s.AlignSelf(s.Center), s.Gap(10), s.Padding(18), s.Background(s.Palette.
		Warning.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Warning.Alpha(0.5)), s.Radius(theme.Radius+4)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(conflictIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Warning))
			ui.Text(tr("This folder is not a Git repository")).Style(s.FontSize(16), s.FontWeight(s.Bold))
		})
		ui.Text(trf("%s has no Git repository yet. Initialize one here to manage its changes, or pick another folder.",
			a.offerInitPath)).Style(s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			iconTextButton("Initialize repository", "Create a Git repository in this folder",
				initRepoIcon, true, a.initializeRepository)
			iconTextButton("Choose another folder", "Pick a different folder",
				folderOpenIcon, false, a.chooseAnotherFolder)
			iconTextButton("Not now", "Leave the folder alone and stay on the picker",
				closeIcon, false, a.dismissInitOffer)
		})
	})
}

// appView is the workspace chrome once a repository is open: a compact
// header, the section sidebar beside the active section, and a status bar,
// each an island floating on the window's backdrop with the rest of the panes.
func (a *app) appView(overlayTopInset float32) {
	c := ui.Current()
	if a.paneMax.on && (a.paneMax.section != a.workspaceTab || a.paneMax.drawer != a.fileHistoryOpen) {
		// Another section was opened: its panes were never folded.
		a.restoreMaximizedPane()
	}
	a.zenInStrip = false
	// TODO(mygo 1.0): .Background(islandBackdrop(c.Theme())) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	a.observeClicks(ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(islandBackdrop(c.Theme())))).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(islandGap/2)).Children(func() {
			if !a.diffFullscreen || a.diffZen {
				a.headerView()
			}
			a.mainArea()
			a.statusBar()
		})
	})
	a.fileHistoryDrawer(overlayTopInset)
}

// mainArea docks the terminal on any workspace edge. Maximizing temporarily
// gives it the whole content area without changing the size restored later.
func (a *app) mainArea() {
	if !a.term.panelOpen {
		a.workspaceView()
		return
	}
	if a.term.panelMaximized {
		a.terminalPaneView()
		return
	}

	// Mount the real split at its final size, including while a shell starts,
	// so the workspace doesn't reflow through an empty intermediate dock.
	dock := a.terminalDock()
	terminalFirst := dock == terminalDockTop || dock == terminalDockLeft
	workspace := func() { a.workspaceView() }
	terminal := func() { a.terminalPaneView() }
	first, second := workspace, terminal
	a.term.shown = 100 - a.term.percent
	if terminalFirst {
		first, second = terminal, workspace
		a.term.shown = a.term.percent
	}
	if dock == terminalDockLeft || dock == terminalDockRight {
		paneSplitPercent(&a.term.shown, first, second).Style(s.Grow(1))
	} else {
		paneSplitVerticalPercent(&a.term.shown, first, second).Style(s.Grow(1))
	}
	if terminalFirst {
		a.term.percent = a.term.shown
	} else {
		a.term.percent = 100 - a.term.shown
	}
}

// workspaceView is the section sidebar beside the active section, its width
// set by the divider between them.
func (a *app) workspaceView() {
	// A plain folder has one section, so a sidebar listing it only costs width.
	// It appears as soon as the folder becomes a repository.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.editorOnlyWorkspace() {
		ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			a.contentView()
		})
		return
	}
	collapsiblePaneSplitLane(&a.navPaneWidth, &a.navPaneCollapsed,
		"Expand workspace sidebar", func() {
			a.navView()
		}, func() {
			ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
				a.contentView()
			})
		})
}

func (a *app) headerView() {
	a.headerViewWithID("toolbar")
}

// headerViewWithID gives the full-window diff its own repository toolbar.
// Its distinct keyboard-pane id keeps focus inside the fullscreen view while
// leaving Fetch, Pull, Push and the other repository actions available.
func (a *app) headerViewWithID(keyboardID string) {
	c := ui.Current()
	theme := c.Theme()
	// A service callback is safe to keep for this window's lifetime. This one
	// deliberately targets the user's desktop, never a remote SSH browser.
	if a.openExternalURL == nil {
		// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
		a.openExternalURL = c.Services().OpenURL
	}
	header := a.keyboardPane(keyboardID, islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(6, 14))).Focusable()).Label(tr("Repository header"))
	header.Children(func() {
		if keyboardID == "fullscreen-toolbar" {
			// The full-window diff offers the way back where the eye starts.
			iconButton("Restore diff view", "Restore diff view", chevronLeftIcon, false, a.closeDiffFullscreen)
		}
		base := filepath.Base(a.snapshot.Root)
		if base == "." || base == string(filepath.Separator) || base == "" {
			base = a.snapshot.Root
		}
		ui.Text(base).Style(s.FontSize(16), s.FontWeight(s.Bold)).Tooltip(a.snapshot.Root)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !a.editorOnlyWorkspace() {
			if a.openedLinkedWorktree() {
				ui.Badge(tr("Linked worktree")).Tooltip(a.snapshot.Root)
				if ownerPath := a.openedMainWorktreePath(); ownerPath != "" {
					owner := tr("Main worktree") + " · " + repoName(ownerPath)
					ownerBadge := ui.Badge(owner).Style(s.SingleLine(true), s.MaxWidth(240), s.MinWidth(0)).
						Label(tr("Main worktree") + ": " + ownerPath)
					richTooltip(ownerBadge, richTip{Title: owner, Mono: []string{ownerPath}, Font: a.settings.BufferFont})
				}
			}

			branch := a.snapshot.Branch
			branchTooltip := ""
			// Git calls a detached HEAD "(no branch)". Name the checkout's actual
			// kind instead, and keep its commit visible rather than losing detachment.
			if a.snapshot.Head != "" && (branch == "" || branch == "(no branch)") {
				shortHead := a.snapshot.Head
				if len(shortHead) > 7 {
					shortHead = shortHead[:7]
				}
				branch = trf("detached %s", shortHead)
				branchTooltip = trf("detached %s", a.snapshot.Head)
				if a.openedLinkedWorktree() {
					branch = tr("Worktree") + " · " + branch
				}
			} else if branch == "" && a.openedLinkedWorktree() {
				branch = tr("Worktree")
			}
			ui.Text(tr("●")).Style(s.TextColor(s.Palette.Success))
			ui.Text(branch).Style(s.FontWeight(s.Bold)).Tooltip(branchTooltip)
			if a.snapshot.ChangeCount() == 0 {
				ui.Badge(tr("Clean"))
			} else {
				ui.Badge(trf("%d changed", a.snapshot.ChangeCount()))
			}
			if a.snapshot.Operation != "" {
				ui.Badge(strings.ToUpper(a.snapshot.Operation))
			}
			headBranches := a.snapshot.Branches
			if a.snapshot.HeadBranch != nil {
				// The core snapshot is read with every refresh and knows the current
				// branch's counts long before (and no staler than) the branch list.
				headBranches = []repository.Branch{*a.snapshot.HeadBranch}
			}
			for _, b := range headBranches {
				if !b.Head {
					continue
				}
				ahead, behind, known := aheadBehind(b)
				if !known {
					continue
				}
				if n, show := count(ahead); show {
					aheadCountView(n, b, s.Palette.Success, theme.FontSize-1)
				}
				if n, show := count(behind); show {
					behindCountView(n, b, s.Palette.Warning, theme.FontSize-1)
				}
			}
		}

		ui.Row().Style(s.Grow(1), s.Justify(s.End), s.Gap(6)).Children(func() {
			// The command palette leads the toolbar, then repository, workspace and
			// application actions.
			editorOnly := a.editorOnlyWorkspace()
			repositoryActions := !editorOnly && a.anyHeaderActionVisible("fetch", "pull", "push")
			editorVisible := a.headerActionVisible("editor") && a.snapshot.Root != "" &&
				(!a.location.IsRemote() || effectiveEditorCommand(a.settings.EditorCommand) == builtInEditorCommand)
			refreshVisible := !editorOnly && a.headerActionVisible("refresh")
			workspaceActions := refreshVisible || editorVisible
			paletteVisible := a.showCommandPalette != nil && a.headerActionVisible("palette")
			themeSettings := a.anyHeaderActionVisible("theme", "settings")
			// The palette leads the toolbar; each non-empty group after it is
			// divided from the previous one.
			groupsDrawn := 0
			startGroup := func(visible bool) {
				if !visible {
					return
				}
				if groupsDrawn > 0 {
					toolbarSeparator()
				}
				groupsDrawn++
			}
			// A plain folder leads with the one-click way to turn Git on.
			gitInitVisible := editorOnly && !a.location.IsRemote()
			startGroup(gitInitVisible)
			if gitInitVisible {
				iconButton("Initialize Git", "Not a Git repository yet. Click to initialize Git here and unlock the Git features.",
					gitInitIcon, false, a.confirmInitGit)
			}
			startGroup(paletteVisible)
			if paletteVisible {
				iconButton("Command Palette", "Search commands ("+cmdShortcutChord()+"+Shift+P)", searchIcon, false, a.showCommandPalette)
			}
			startGroup(repositoryActions)
			if !editorOnly && a.headerActionVisible("fetch") {
				iconButton("Fetch", "Fetch from the remotes", fetchIcon,
					a.actionBusy || len(a.snapshot.Remotes) == 0, a.beginFetch)
			}
			if !editorOnly && a.headerActionVisible("pull") {
				iconButton("Pull", noRemoteTip(a, "Pull from the upstream branch"), pullIcon,
					a.actionBusy || len(a.snapshot.Remotes) == 0, func() {
						a.confirmPull()
					})
			}
			if !editorOnly && a.headerActionVisible("push") {
				iconButton("Push", noRemoteTip(a, "Push to the remote"), pushIcon,
					a.actionBusy || len(a.snapshot.Remotes) == 0, func() {
						a.confirmPush()
					})
			}
			startGroup(workspaceActions)
			if refreshVisible {
				iconButton("Refresh", "Refresh (F5)", refreshIcon, a.actionBusy, a.beginRefresh)
			}
			if editorVisible {
				a.editorButton()
			}
			startGroup(themeSettings)
			if a.headerActionVisible("theme") {
				a.themeButton()
			}
			if a.headerActionVisible("settings") {
				iconButton("Settings", "Settings (Ctrl+,)", settingsIcon, false, a.openSettings)
			}
		})
	})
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
	a.syncNavSelection()
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(2), s.Padding(10, 6))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Padding(2, 8)).Children(func() {
			ui.Text(tr("Workspace")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
			paneCollapseButton(&a.navPaneCollapsed, "Collapse workspace sidebar")
		})
		// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
		list := a.keyboardList(&a.navList, len(a.visibleSections())).Style(s.Grow(1)).Rows(func(row ui.ListRow) {
			section, ok := a.navRow(row.Index)
			if !ok {
				return
			}
			ui.Row(row.Context).Style(s.Gap(8), s.Padding(7, 10)).Children(func() {
				iconColor := s.Palette.TextMuted
				if row.Selected() {
					iconColor = s.Palette.AccentText
				}
				ui.Icon(row.Context, sectionIcons[section]).Style(s.FontSize(14), s.TextColor(iconColor))
				ui.Text(row.Context, tr(workspaceSections[section])).Style(s.Grow(1), s.SingleLine(true))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if count := a.sectionCount(section); count > 0 {
					ui.Badge(row.Context, fmt.Sprintf("%d", count))
				}
			})
		})
		if a.keyboardListChanged(&a.navList, list) {
			if section, ok := a.navRow(a.navSelected); ok {
				a.setWorkspaceTab(section)
			}
		}
	})
}

// setWorkspaceTab switches the active section, closes the commit form, and
// loads on-demand details the new section shows. History and Graph read the
// chosen commit's details as the pane draws, so they need nothing here.
func (a *app) setWorkspaceTab(tab int) {
	if tab < 0 || tab >= len(workspaceSectionIDs) || !a.sectionVisible(tab) {
		return
	}
	previous := a.workspaceTab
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
		a.refreshChangeRequests()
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if isCommitSection(a.workspaceTab) && a.snapshot.Bisect != nil && a.snapshot.Bisect.Active {
		ui.Column().Style(s.Grow(1), s.Gap(10)).Children(func() {
			a.bisectBanner()
			a.workspaceContentView()
		})
		return
	}
	a.workspaceContentView()
}

func (a *app) workspaceContentView() {
	switch a.workspaceTab {
	case sectionChanges:
		a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.filePaneCollapsed,
			"Expand file list", func() {
				a.filesView()
			}, func() {
				a.fileDetailsView()
			})
	case sectionHistory:
		a.historyView()
	case sectionGraph:
		a.graphView()
	case sectionBranches:
		a.branchesView()
	case sectionStash:
		a.stashView()
	case sectionTags:
		a.tagsView()
	case sectionWorktrees:
		a.worktreesView()
	case sectionAgents:
		a.agentsView()
	case sectionSubmodules:
		a.submodulesView()
	case sectionReflog:
		a.reflogView()
	case sectionCode:
		a.codeView()
	case sectionCompare:
		a.comparePage()
	case sectionOverview:
		a.cockpitView()
	case sectionPullRequests:
		a.changeRequestsView()
	}
}

// pathCopiedFor is how long the status bar shows "Copied" in place of the
// repository path after a double click copies it.
const pathCopiedFor = 500 * time.Millisecond

// repositoryPathView shows the path of the open repository at the bar's left,
// with a copy icon after it. A click on either the icon or the path copies
// the path and puts "Copied" in its place for half a second, then the path
// again, so it can go to a terminal or another app without a menu.
func (a *app) repositoryPathView() {
	c := ui.Current()
	path := a.snapshot.Root
	if path == "" {
		return
	}
	text, tooltip := path, path
	if !a.pathCopiedAt.IsZero() {
		if c.Now().Sub(a.pathCopiedAt) < pathCopiedFor {
			text = tr("Copied")
			tooltip = tr("Copied repository path")
		} else {
			a.pathCopiedAt = time.Time{}
		}
	}
	copyPath := func() {
		c.WriteClipboard(path)
		a.pathCopiedAt = c.Now()
		// This frame was drawn with the path; the next one shows the copy,
		// and the one after half a second puts the path back.
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(pathCopiedFor)
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
		label := ui.Text(text).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MaxWidth(380)).Tooltip(tooltip)
		// A single click copies as a double click does: the path is one piece
		// of text, so both are the same act and neither needs a menu.
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
		if label.Clicked() || label.DoubleClicked() {
			copyPath()
		}
		button := navButtonBase().Style(s.Padding(1))
		button.Label(tr("Copy repository path")).Tooltip(tr("Copy the repository path to the clipboard"))
		button.Children(func() {
			ui.Icon(copyIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if button.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			button.Background(s.Palette.SurfaceHover)
		}
		button.OnClick(func() {
			copyPath()
		})
	})
}

func (a *app) statusBar() {
	c := ui.Current()
	theme := c.Theme()
	islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 12))).PopoverMenu(a.statusBarMenu).Children(func() {
		a.repositoryPathView()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.actionError != "" {
			// The error is one line here, whatever Git printed: a long
			// message left the bar to wrap, and its height pushed the
			// workspace off the top of the window. The whole message is
			// in the command log, which the button beside it opens.
			line := statusErrorLine(a.actionError)
			errorButton := navButtonBase().Style(s.Padding(1, 3), s.Radius(theme.Radius)).
				Label(tr("Command log") + ": " + line)
			richTooltip(errorButton, richTip{Title: tr("Command log"), Body: shorten(a.actionError, 400)})
			errorButton.Children(func() {
				ui.Text(line).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true), s.MaxWidth(520))
			})
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if errorButton.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				errorButton.Background(s.Palette.Danger.Alpha(0.08))
			}
			errorButton.OnClick(func() {
				a.openFailedCommand(a.actionFailure)
			})
		}
		a.keyboardPane("status", ui.Row().Style(s.Grow(1), s.Justify(s.End), s.Gap(8)).Focusable()).Children(func() {
			working := a.customCommandRunning || a.actionBusy && a.fileMutation.phase != fileMutationChecking
			// The clock of the tooltip follows what the bar shows, whichever
			// code started the work.
			if !working {
				a.actionStarted = time.Time{}
			} else if a.actionStarted.IsZero() {
				a.actionStarted = time.Now()
			}
			a.resourceUsageView()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if working {
				// The island's ordinary text is muted by design. Ongoing work must
				// not disappear into it: use a quiet but clearly tinted patch for
				// both the shape and the high-contrast text/spinner.
				// TODO(mygo 1.0): .Background(s.Palette.Warning.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				badge := ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(2, 6), s.Radius(theme.Radius), s.Background(s.Palette.
					Warning.Alpha(0.14))).Children(func() {
					ui.Spinner().Style(s.TextColor(s.Palette.Warning)).Label(tr("Working"))
					ui.Text(tr("Working…")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Warning))
				})
				// What is running is read only while the pointer rests here: the
				// command log is copied for it, which a frame need not pay.
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if badge.Hovered() {
					richTooltip(badge, a.workingTip())
				}
			}
			if !a.editorOnlyWorkspace() && a.statusActionVisible("pull-requests") {
				a.hostingSettingsButton()
			}
			if a.statusActionVisible("terminal") {
				a.terminalButton()
			}
			if a.statusActionVisible("keyboard-shortcuts") {
				iconButton("Keyboard shortcuts", "Keyboard shortcuts (F1)", keyboardIcon,
					false, a.openKeybindings)
			}
			if !a.editorOnlyWorkspace() && a.statusActionVisible("activity") {
				iconButton("Activity & recovery", "Review repository operations and safely restore supported actions",
					historyIcon, false, a.openActivityRecovery)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !a.editorOnlyWorkspace() && a.statusActionVisible("command-log") {
				button := navButtonBase().Style(s.Align(s.Center), s.Gap(5), s.Padding(2, 7), s.Radius(theme.Radius)).Label(tr("Command log")).
					Tooltip(tr("Every Git command and its output (Ctrl+L)"))
				button.Children(func() {
					ui.Icon(logIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("Command log")).Style(s.FontSize(theme.FontSize - 1))
				})
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if button.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					button.Background(s.Palette.SurfaceHover)
				}
				button.OnClick(func() {
					a.openCommandLog()
				})
			}
		})
	})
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
	c := ui.Current()
	if !a.showRenameRecent {
		return
	}
	theme := c.Theme()
	titleKey := "Rename repository"
	subtitleKey := "Give this card a name of its own."
	fieldKey := "Card name"
	noteKey := "This name is only the card's label; the folder and the repository are not renamed."
	if a.renameRecentFromTab {
		titleKey = "Rename tab"
		subtitleKey = "Give this tab a name of its own."
		fieldKey = "Tab name"
		noteKey = "This name labels the repository in its tab and in the recent list; the folder is not renamed."
	}
	closeModal := func() {
		a.showRenameRecent = false
		a.renameRecentFromTab = false
		a.renameRecentPath = ""
		a.renameRecentName = ""
	}
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(500), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr(titleKey)).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.14))).Children(func() {
							ui.Icon(editIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(tr(titleKey)).Style(s.FontSize(17), s.FontWeight(s.Bold))
							ui.Text(tr(subtitleKey)).
								Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						})
						iconButton("Close rename form", "Escape", closeIcon, false, closeModal)
					})
					ui.Column().Style(s.Gap(4)).Children(func() {
						ui.Text(tr(fieldKey)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.renameRecentName in a *ui.Signal and pass it
						input := recordedField(ui.TextInput(&a.renameRecentName)).
							Label(tr(fieldKey)).
							Placeholder(repoName(a.renameRecentPath)).
							AutoFocus()
						input.OnSubmit(func() {
							a.beginRenameRecent()
						})
					})
					ui.Text(tr(noteKey)).
						Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
						ui.Text(trf("Up to %d characters. Leave it empty to show the folder name again.", recentNameLimit)).
							Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1))
						dialogSecondaryButton(tr("Cancel")).OnClick(func() {
							closeModal()
						})
						navPrimaryButton(tr("Save name")).OnClick(func() {
							a.beginRenameRecent()
						})
					})
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				closeModal()
			}
		})
	})
}

// noRemoteTip explains a disabled Pull or Push: with no remote there is
// nothing to pull from or push to.
func noRemoteTip(a *app, tip string) string {
	if len(a.snapshot.Remotes) == 0 {
		return tr("This repository has no remote yet. Add one in Remotes first.")
	}
	return tip
}

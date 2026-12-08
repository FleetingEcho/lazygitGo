package app

import (
	"context"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// sectionKeys are the digit shortcuts that switch sections, in the order of
// workspaceSections: 1 to 9, then 0 for the last.
var sectionKeys = []ui.Key{
	ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5,
	ui.Key6, ui.Key7, ui.Key8, ui.Key9, ui.Key0,
}

// registerTerminalModalShortcuts keeps the terminal toggle in the active
// dialog's focus scope. MyGo deliberately suspends window shortcuts built
// behind a Modal, so the root registrations alone cannot provide a global
// toggle while a dialog is open.
func (a *app) registerPaletteModalShortcuts(panel ui.Element) {
	if a.settings.DisableShortcuts || a.paletteBlocked() || a.showCommandPalette == nil || a.showFileSearch == nil {
		return
	}
	a.onElementShortcut(panel, ui.Cmd|ui.Shift, ui.KeyP, shortcut("commands/palette-maximized", cmdShortcutChord()+"+Shift+P", tr("Open Command Palette")), a.showCommandPalette)
	a.onElementShortcut(panel, ui.Cmd, ui.KeyP, shortcut("commands/find-file-maximized", cmdShortcutChord()+"+P", tr("Search files")), a.showFileSearch)
}

func (a *app) registerTerminalModalShortcuts(back ui.Element) {
	if a.state != stateReady {
		return
	}
	a.onElementShortcut(back, ui.Ctrl, ui.KeyBackquote, shortcut("terminal/modal-toggle", "Ctrl+`", tr("Toggle terminal")), a.toggleTerminal)
	a.onElementShortcut(back, ui.Ctrl|ui.Shift, ui.KeyBackquote, shortcut("terminal/modal-toggle-shifted", "Ctrl+~", tr("Toggle terminal")), a.toggleTerminal)
}

// registerShortcuts installs the page's action shortcuts and the terminal's
// window-wide exception. The app view is nested in the tabbed shell, so the
// terminal must use OnWindowShortcut rather than the app container's scope.
//
// While a form is open its ordinary action shortcuts stay unregistered so
// text input and type-ahead receive those keys. The terminal toggle is the
// exception: it is registered before every modal and preference early return.
func (a *app) registerShortcuts() {
	// uiport: stub. Original: git show 6290ff7:internal/app/shortcuts.go
}

// focusActiveSearch makes / the common keyboard entry to filtering. History
// and Graph use their structured Git-backed filter; every list panel focuses
// its local search without moving the current selection.
func (a *app) focusActiveSearch() {
	count := 1 // Changes always draws its search, even with a clean tree.
	switch a.workspaceTab {
	case sectionCode:
		if a.code.sidebar == codeSidebarSearch {
			a.focusCodeSearch()
		} else {
			a.focusCodeQuickOpen()
		}
		return
	case sectionHistory, sectionGraph:
		a.openCommitFilter(a.workspaceTab)
		return
	case sectionBranches:
		count = len(a.snapshot.Branches)
	case sectionStash:
		count = len(a.snapshot.Stashes)
	case sectionTags:
		count = len(a.snapshot.Tags)
	case sectionWorktrees:
		count = len(a.snapshot.Worktrees)
	case sectionSubmodules:
		count = len(a.snapshot.Submodules)
	case sectionReflog:
		count = len(a.snapshot.Reflog)
	case sectionCompare:
		count = len(a.compare.files)
	}
	if count == 0 {
		return
	}
	a.workspacePaneCollapsed[a.workspaceTab] = false
	a.sectionSearch[a.workspaceTab].Focus()
}

func (a *app) checkoutSelectedBranch() {
	if a.selectedBranch < 0 || a.selectedBranch >= len(a.snapshot.Branches) {
		return
	}
	if branch := a.snapshot.Branches[a.selectedBranch]; !branch.Head {
		a.checkoutBranch(branch.Name)
	}
}

func (a *app) beginNewBranch() {
	a.openBranchForm("")
}

func (a *app) applySelectedStash() {
	if a.selectedStash < 0 || a.selectedStash >= len(a.snapshot.Stashes) {
		return
	}
	a.applyStash(a.snapshot.Stashes[a.selectedStash])
}

func (a *app) beginPushSelectedTag() {
	if a.selectedTag < 0 || a.selectedTag >= len(a.snapshot.Tags) || len(a.snapshot.Remotes) == 0 {
		return
	}
	if a.tagRemote == "" {
		a.tagRemote = a.snapshot.Remotes[0].Name
	}
	a.showTagPushForm = true
}

func (a *app) openTagForm() {
	a.showTagForm = true
	a.tagRef = "HEAD"
}

func (a *app) beginNewWorktree() {
	a.showWorktreeForm = true
	a.worktreeBase = "HEAD"
}

func (a *app) updateSelectedSubmodule() {
	if a.selectedSubmodule < 0 || a.selectedSubmodule >= len(a.snapshot.Submodules) {
		return
	}
	submodule := a.snapshot.Submodules[a.selectedSubmodule]
	a.confirmAttention("Update", submodule.Path, "This updates submodule working trees to their recorded commits. Review local submodule changes before continuing.", func() {
		a.beginRepositoryActionMessage(trf("Updated %s", submodule.Name), "",
			func(ctx context.Context, session repository.Session) error {
				return session.UpdateSubmodule(ctx, submodule.Path)
			}, nil)
	})
}

// cycleWorkspaceSection moves to the next or previous section that shows,
// wrapping around, for the sections beyond the ten that have a digit.
func (a *app) cycleWorkspaceSection(delta int) {
	visible := a.visibleSections()
	if len(visible) == 0 {
		return
	}
	at := slices.Index(visible, a.workspaceTab)
	if at < 0 {
		at = 0
	}
	a.setWorkspaceTab(visible[(at+delta+len(visible))%len(visible)])
}

// toggleListPane collapses or expands the list of the section on screen, as
// its collapse button does.
func (a *app) toggleListPane() {
	if a.workspaceTab == sectionChanges {
		a.filePaneCollapsed = !a.filePaneCollapsed
		return
	}
	if a.workspaceTab >= 0 && a.workspaceTab < len(a.workspacePaneCollapsed) {
		a.workspacePaneCollapsed[a.workspaceTab] = !a.workspacePaneCollapsed[a.workspaceTab]
	}
}

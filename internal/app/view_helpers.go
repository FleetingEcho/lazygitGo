package app

import (
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// timeNow is a seam so relative-time formatting is testable.
var timeNow = func() int64 { return time.Now().Unix() }

// hasStagedFiles reports whether the index holds a change that can be
// committed or stashed. A conflicted file is staged while Git records the
// merge, but it is resolved first, so it does not count as a staged change.
func hasStagedFiles(files []repository.File) bool {
	for _, file := range files {
		if file.Staged && !file.HasMergeConflicts {
			return true
		}
	}
	return false
}

// hasUnstagedFiles reports whether a file can be staged as a whole. A
// conflicted file is resolved in its own section instead.
func hasUnstagedFiles(files []repository.File) bool {
	for _, file := range files {
		if file.Unstaged && !file.HasMergeConflicts {
			return true
		}
	}
	return false
}

func conflictedFileCount(files []repository.File) int {
	count := 0
	for _, file := range files {
		if file.HasMergeConflicts {
			count++
		}
	}
	return count
}

func hasConflictedFiles(files []repository.File) bool {
	return conflictedFileCount(files) > 0
}

func statusColor(theme *ui.Theme, file repository.File) s.Color {
	if file.HasMergeConflicts {
		return theme.Danger
	}
	if file.Added {
		return theme.Success
	}
	if file.Deleted {
		return theme.Danger
	}
	return theme.Warning
}

// aheadBehind returns the counts of a branch when Git could determine them.
// Git hands lazygit the placeholder "?" instead of a count when the
// remote-tracking ref is not local yet or the upstream is gone, and that
// placeholder must never appear as a number beside "ahead" or "behind".
func aheadBehind(branch repository.Branch) (ahead string, behind string, known bool) {
	ahead, behind, known = branch.Ahead, branch.Behind, false
	if ahead == "" || ahead == "?" || behind == "" || behind == "?" {
		return "", "", false
	}
	return ahead, behind, true
}

// upstreamName is a branch's upstream as Git writes it, "origin/main", or ""
// when the branch tracks none.
func upstreamName(branch repository.Branch) string {
	if branch.UpstreamRemote == "" {
		return ""
	}
	if branch.UpstreamBranch != "" {
		return branch.UpstreamRemote + "/" + branch.UpstreamBranch
	}
	return branch.UpstreamRemote
}

// upstreamUnknown explains a missing count for the detail pane: why Git has
// no ahead/behind for a branch that does track a remote.
func upstreamUnknown(branch repository.Branch) string {
	upstream := upstreamName(branch)
	if upstream == "" {
		return ""
	}
	if branch.UpstreamGone {
		return trf("Upstream %s no longer exists.", upstream)
	}
	return trf("Git cannot tell ahead or behind until %s is fetched.", upstream)
}

// aheadTooltip explains the up arrow beside a branch: the commits are on
// this branch and not on the branch it tracks, until a push publishes them.
func aheadTooltip(branch repository.Branch) string {
	if upstream := upstreamName(branch); upstream != "" {
		return trf("Commits here are not on %s yet. Push to publish them.", upstream)
	}
	return tr("Commits here are not on the upstream yet. Push to publish them.")
}

// behindTooltip explains the down arrow beside a branch: the tracked branch
// has commits this one does not, until a pull brings them in.
func behindTooltip(branch repository.Branch) string {
	if upstream := upstreamName(branch); upstream != "" {
		return trf("%s has commits this branch does not. Pull to bring them in.", upstream)
	}
	return tr("The upstream has commits this branch does not. Pull to bring them in.")
}

// aheadCountView draws a count ahead of the tracked branch: an up arrow, the
// commits it stands for, and the tooltip that explains them.
func aheadCountView(n string, branch repository.Branch, color s.Color, size float32) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// behindCountView draws a count behind the tracked branch: a down arrow, the
// commits it stands for, and the tooltip that explains them.
func behindCountView(n string, branch repository.Branch, color s.Color, size float32) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// countView is one ahead or behind count, the arrow before the number so the
// pair reads as one mark.
func countView(icon *ui.SVG, n, tooltip string, color s.Color, size float32) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// statusLetter is the one letter a changed file wears at the end of its row:
// the first letter of Git's status, with an untracked file's "?" read as U.
// A name-status entry that carries a score, "R100", reads as its R.
func statusLetter(status string) string {
	if status == "" {
		return ""
	}
	if status[0] == '?' {
		return "U"
	}
	return status[:1]
}

// rowStatusColor keeps a status letter's own color at rest, and takes the
// selection's text color on a chosen row, where the accent fill would leave
// the letter hard to read, as the path does.
func rowStatusColor(theme *ui.Theme, row ui.ListRow, color s.Color) s.Color {
	if row.Selected() {
		return theme.AccentText
	}
	return color
}

// statusSlot draws a status letter at the end of a list row, right-aligned so
// the letters of a list keep one edge however wide their glyphs are.
func statusSlot(letter string, color s.Color) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// scrollbarGutter is the room a scrollable row keeps at its end for the
// list's scroll bar: the bar floats over the rows at the list's right edge
// while the pointer is on them, and without the room it covers the status
// letter at the row's end.
func scrollbarGutter(theme *ui.Theme) float32 {
	width := theme.ScrollbarWidth
	if width <= 0 {
		width = 6
	}
	// The thumb sits three DIPs in from the edge, and dragging widens it.
	return width + 5
}

// count is one branch count for a row: the value and whether it is worth
// showing, that is known and not zero.
func count(value string) (string, bool) {
	if value == "" || value == "?" || value == "0" {
		return "", false
	}
	return value, true
}

// toolbarSeparator groups related icon actions without adding another face.
func toolbarSeparator() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// primaryIconButton is iconButton with the theme's primary look, for the
// action a pane leads with.
func primaryIconButton(label, tooltip string, icon *ui.SVG, disabled bool, run func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// compactIconButton gives toolbar glyphs a smaller, consistent frame without
// changing their labels, tooltips, keyboard behavior or button semantics.
func compactIconButton(button ui.Element) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// compactTextButton gives labeled actions the same height and vertical rhythm
// as compactIconButton while letting their translated text choose the width.
func compactTextButton(button ui.Element) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// smallIconButton and smallTextButton are one size below the compact pair, for
// a dense strip such as the conflict toolbar.
func smallIconButton(button ui.Element) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

func smallTextButton(button ui.Element) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// flatToggleIconButton keeps a view mode's active state visible and exposes
// it as a pressed toggle to assistive technology.
func flatToggleIconButton(label, tooltip string, icon *ui.SVG, size, pad float32, active bool, run func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// flatIconButton is a borderless icon button for a pane's header and its
// section bars: it takes no face until hovered, and stays out of the way
// while its action cannot run.
func flatIconButton(label, tooltip string, icon *ui.SVG, size, pad float32, disabled bool, run func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

const (
	paneToggleSize     float32 = 24
	paneToggleHeight   float32 = 20
	paneToggleTopInset float32 = 16
)

// collapsiblePaneSplit is a draggable horizontal split with an always-visible
// pane-state button at its top-right. Hiding the first pane leaves a slim rail
// for its restore button, so the control never covers the remaining content.
func collapsiblePaneSplit(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// collapsibleContentPaneSplit is collapsiblePaneSplit for a workspace page,
// whose panes are island cards: its rail spans what those cards do.
func (a *app) collapsibleContentPaneSplit(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

func collapsiblePaneSplitLane(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// collapsiblePaneSplitNested is collapsiblePaneSplit for a split inside an
// island card: its divider's masked ends take the card's color, not the
// darker backdrop that shows between cards.
func collapsiblePaneSplitNested(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// paneSplitter draws a collapsible split. extent is the first pane's full width
// for a host of the given width (nil when the split does not animate); draw
// builds the split, with the first pane at width, or at its own size when width
// is negative, so that a drag still changes it.
type paneSplitter struct {
	extent func(hostWidth float32) float32
	draw   func(width, hostWidth float32)
}

// pixelSplitter is a split whose first pane has a size in DIPs.
func pixelSplitter(size *float32, build func(size *float32)) paneSplitter {
	return paneSplitter{
		extent: func(float32) float32 { return *size },
		draw: func(width, _ float32) {
			if width < 0 {
				build(size)
				return
			}
			build(&width)
		},
	}
}

// percentSplitter is a split whose first pane has a share of the host.
func percentSplitter(percent *float32, build func(percent *float32)) paneSplitter {
	return paneSplitter{
		extent: func(hostWidth float32) float32 { return *percent / 100 * hostWidth },
		draw: func(width, hostWidth float32) {
			if width < 0 || hostWidth <= 0 {
				build(percent)
				return
			}
			share := width / hostWidth * 100
			build(&share)
		},
	}
}

// collapsiblePaneSplitPercent keeps a responsive percentage split while using
// the same slim restore rail as pixel-sized workspace panes.
func collapsiblePaneSplitPercent(percent *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

func (a *app) collapsibleContentPaneSplitPercent(percent *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

func collapsiblePaneSplitPercentLane(percent *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

const (
	// paneRailWidth is a collapsed pane's rail: its toggle and its gap.
	paneRailWidth = paneToggleSize + islandGap
	// paneRailShowsBelow is how far open a sliding pane is when it turns into its
	// rail: the part of the slide in which its content is too squeezed to read.
	paneRailShowsBelow float32 = 0.4
)

// paneCollapseDuration is how long a pane takes to slide shut or open. It is a
// variable so tests, which assert the settled layout, can turn the motion off.
var paneCollapseDuration = 200 * time.Millisecond

func b2f(on bool) float32 {
	if on {
		return 1
	}
	return 0
}

const (
	paneResizeGripWidth  float32 = 12
	paneResizeGripLength float32 = 32
	paneResizeLineInset  float32 = 12
)

// paneSplit keeps MyGo's accessible split control and adds the small,
// centered sash grip used throughout the island workspace. The grip owns the
// pointer over its visible area, so it mirrors the split's drag into size.
func paneSplit(size *float32, first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

func paneSplitPercent(percent *float32, first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

func paneSplitVertical(size *float32, first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// paneSplitVerticalReserve keeps a structural minimum height for the second
// pane while the user drags, independently of either pane's content.
func paneSplitVerticalReserve(size *float32, secondMin, inset float32, first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

func paneSplitVerticalPercent(percent *float32, first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

func paneSplitWithGrip(value *float32, vertical, percent bool,
	first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// paneSecondMinWidth is the room a side-by-side split always leaves its second
// pane when the window can spare it, so a wide first pane cannot squeeze the
// details beside it into an unusable strip on a narrow window.
const paneSecondMinWidth float32 = 200

func paneSplitWithGripReserve(value *float32, vertical, percent bool, secondMin float32,
	first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// paneSplitInCard is paneSplit for a split inside an island card, where the
// divider's masked ends take the card's color.
func paneSplitInCard(size *float32, first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// paneSplitVerticalInCard is paneSplitVertical for a split inside an island
// card, where the divider's ends are masked in the card's own color rather than
// the darker backdrop that shows between cards.
func paneSplitVerticalInCard(size *float32, first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// paneSplitCore is the split every paneSplit* builds; inCard says the split
// sits inside a card, so its divider's masked ends take the card's color.
func paneSplitCore(value *float32, vertical, percent bool, secondMin float32,
	inCard bool, first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

func collapsiblePaneSplitWith(collapsed *bool,
	expandLabel string, first, second func(), split paneSplitter) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// collapsiblePaneSplitWithInset leaves inset of room above and below the
// collapsed rail: a workspace page's cards carry that margin, so their rail
// matches them, while the panes nested inside a card are plain content that
// the rail should span fully.
func collapsiblePaneSplitWithInset(collapsed *bool,
	expandLabel string, inset float32, first, second func(), split paneSplitter) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// railInset places a collapsed pane's rail against its host: side is the room
// at the rail's outer edge, top and bottom the room above and below. A negative
// top lets the rail climb into the gap above the host.
type railInset struct{ side, top, bottom float32 }

const (
	// cardRailGap is the room a rail inside a card keeps from the card's border
	// and from the divider above it, enough for its rounded corners to show.
	cardRailGap float32 = 6
	// cardPanePadding is the card's own padding, which such a pane now carries
	// itself so that its rail can run out to the card's edge.
	cardPanePadding float32 = 16
)

// collapsiblePaneSplitInCard is collapsiblePaneSplit for panes that fill the
// bottom of an island card whose padding stops at its bottom edge. The panes
// carry that padding themselves, so the rail beside them runs the card's whole
// remaining height, leaving cardRailGap above and below, instead of stopping at
// the padding.
func collapsiblePaneSplitInCard(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

func collapsiblePaneSplitVertical(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

func collapsiblePaneSplitWithAxis(collapsed *bool,
	expandLabel string, vertical bool, inset railInset, first, second func(), split paneSplitter) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// paneCollapseButton is part of the pane's own header action row, not an
// overlay: it cannot cover the filter, create, or overflow actions beside it.
func paneCollapseButton(collapsed *bool, label string) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// paneToggle is a quiet header action that lives inside the island card. Its
// rectangular hit target appears only on hover, like the neighbouring icons.
func paneToggle(button ui.Element) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// iconTextButton is a button with an icon and its label, for the picker,
// where the action deserves a word beside its glyph.
func iconTextButton(label, tooltip string, icon *ui.SVG, primary bool, run func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

func iconTextButtonState(label, tooltip string, icon *ui.SVG, primary, disabled bool, run func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// closeAllForms drops every text-entry form the sections open, so leaving a
// repository never leaves one behind for the next.
func (a *app) closeAllForms() {
	a.ssh.reset()
	a.respondSSHHostKey(false)
	a.showCommitForm = false
	a.showCommitPattern = false
	a.showBranchForm = false
	a.showRenameForm = false
	a.showBackupForm = false
	a.backupStashed = backupStashNotice{}
	a.showSafetyJournalWarning = false
	a.showRemoteForm = false
	a.showForkRemote = false
	a.showRemoteWebURLForm = false
	a.showRemoteCheckoutForm = false
	a.showRecoveryModal = false
	a.showStashForm = false
	a.showStashRenameForm = false
	a.showTagForm = false
	a.showTagPushForm = false
	a.showWorktreeForm = false
	a.showWorktreeMoveForm = false
	a.showWorktreeLockForm = false
	a.showWorktreeRepairForm = false
	a.showWorktreePruneForm = false
	a.worktreePruneToken++
	a.agents.formOpen = false
	a.showSubmoduleForm = false
	a.showSubmoduleEdit = false
	a.showCommitTagForm = false
	a.showCommitBranchForm = false
	a.closeCommitRewordForm()
	a.showRenameRecent = false
	a.closeHomeWorktrees()
	a.closeCodeFileForm()
	a.closeCodeWorkspaceFolderForm()
	a.closeTerminalRename()
	a.cancelCloneOperation()
	a.closeCloneForm()
	a.closePatchPreview()
	a.closeCustomPatchBuilder()
	a.resetChangeCourier()
	a.closeCodeBlameDetails()
	a.filterOpen = false
	a.closeHistoryChanges()
	a.closeCompare()
	a.showTagRemoteDeleteForm = false
	a.showMoveCommitsForm = false
	a.showBisectForm = false
	a.bisectFormError = ""
	a.showExportPatchForm = false
	a.exportPatchCommits = nil
	a.commandPromptOpen = false
	a.settingsUI.closeCustomCommandForm()
}

// anyFormOpen reports whether a text-entry form is showing. Plain-letter
// shortcuts are registered only while it returns false, so they can never
// swallow keystrokes meant for a text input.
func (a *app) anyFormOpen() bool { return a.formOpen(false) }

// formOpen is anyFormOpen; with inline true it leaves out the surfaces that sit
// in a page rather than over it: the commit message box and the list filter.
func (a *app) formOpen(inline bool) bool { return a.openFormName(inline) != "" }

// openFormName names the form that is open, "" when none is: the field it is
// kept in, so a form that stays open by mistake can be found.
func (a *app) openFormName(inline bool) string {
	for _, form := range []struct {
		on   bool
		name string
	}{
		{!inline && a.filterOpen, "filterOpen"},
		{a.historyChanges.open, "historyChanges"},
		{!inline && a.showCommitForm, "showCommitForm"},
		{a.showCommitPattern, "showCommitPattern"},
		{a.showBranchForm, "showBranchForm"},
		{a.showRenameForm, "showRenameForm"},
		{a.showBackupForm, "showBackupForm"},
		{a.backupStashed.open, "backupStashed"},
		{a.showSafetyJournalWarning, "safetyJournalWarning"},
		{a.showRemoteForm, "showRemoteForm"},
		{a.showForkRemote, "showForkRemote"},
		{a.showRemoteWebURLForm, "showRemoteWebURLForm"},
		{a.showRemoteCheckoutForm, "showRemoteCheckoutForm"},
		{a.showRecoveryModal, "showRecoveryModal"},
		{a.showStashForm, "showStashForm"},
		{a.reflogFilterOpen, "reflogFilterOpen"},
		{a.listFilterOpen(), "listFilterOpen"},
		{a.showStashRenameForm, "showStashRenameForm"},
		{a.showTagForm, "showTagForm"},
		{a.showTagPushForm, "showTagPushForm"},
		{a.showTagRemoteDeleteForm, "showTagRemoteDeleteForm"},
		{a.showWorktreeForm, "showWorktreeForm"},
		{a.showWorktreeMoveForm, "showWorktreeMoveForm"},
		{a.showWorktreeLockForm, "showWorktreeLockForm"},
		{a.showWorktreeRepairForm, "showWorktreeRepairForm"},
		{a.showWorktreePruneForm, "showWorktreePruneForm"},
		{a.agents.formOpen, "agent task form"},
		{a.showSubmoduleForm, "showSubmoduleForm"},
		{a.showSubmoduleEdit, "showSubmoduleEdit"},
		{a.showCommitTagForm, "showCommitTagForm"},
		{a.showCommitBranchForm, "showCommitBranchForm"},
		{a.showCommitRewordForm, "showCommitRewordForm"},
		{a.commitAttribute.open, "commitAttribute"},
		{a.rebasePlanEditorOpen || a.rebaseModalOpen, "rebase modal"},
		{a.showRenameRecent, "showRenameRecent"},
		{a.homeWorktrees.open && !a.homeWorktrees.dropdown, "homeWorktrees"},
		{a.ssh.profileFormOpen, "ssh profile form"},
		{a.cloneOpen, "cloneOpen"},
		{a.code.fileForm != codeFileFormNone, "code file form"},
		{a.code.workspaceFormOpen, "code workspace form"},
		{a.code.languageDialog != codeLanguageDialogNone, "language dialog"},
		{a.term.renameID != 0 || a.term.renameGroup != 0, "terminal rename"},
		{a.settingsUI.open && a.settingsUI.customCommandFormOpen, "custom command form"},
		{a.commandPromptOpen, "commandPromptOpen"},
		{a.showBisectForm, "showBisectForm"},
		{a.showExportPatchForm, "showExportPatchForm"},
	} {
		if form.on {
			return form.name
		}
	}
	return ""
}

// modalOpen reports whether a dialog or a full-window view owns the keyboard,
// so the window's tab shortcuts stand aside while it does.
func (a *app) modalOpen() bool {
	return a.modalOpenIncludingDiffFullscreen(true)
}

// modalOpenExceptDiffFullscreen lets a read-only maximized diff follow new
// commits while preserving the refresh protection every actual dialog has.
func (a *app) modalOpenExceptDiffFullscreen() bool {
	return a.modalOpenIncludingDiffFullscreen(false)
}

func (a *app) modalOpenIncludingDiffFullscreen(includeDiffFullscreen bool) bool {
	return a.dialogOpen(includeDiffFullscreen, false)
}

// paletteBlocked reports whether something that owns the whole window is open,
// so the Command Palette must not open over it. The commit message box, the
// list filter, a line selection and a maximized diff or branch view are part of
// a page, and the palette opens over them.
func (a *app) paletteBlocked() bool { return a.dialogOpen(false, true) }

// paletteBlockReason names what stops the Command Palette opening, for the
// message that says so.
func (a *app) paletteBlockReason() string {
	for _, item := range []struct {
		on   bool
		name string
	}{
		{a.confirm != nil, tr("a confirmation")},
		{a.settingsUI.open, tr("Settings")},
		{a.keybindingsOpen, tr("the keyboard shortcuts")},
		{a.commandLogOpen, tr("the command log")},
		{a.commandPromptOpen, tr("the command line")},
		{a.patchPreviewOpen, tr("the patch preview")},
		{a.stackSync.open, tr("the stack sync")},
		{a.performance.open, tr("Repository performance")},
		{a.customPatch.open, tr("the custom patch")},
		{a.courier.open, tr("the change courier")},
		{a.ssh.workspaceOpen || a.ssh.hostKeyPrompt != nil, tr("the SSH dialog")},
		{a.state == stateCloning, tr("the clone in progress")},
		{a.crash != "", tr("an error report")},
		{a.formOpen(true), tr("a form") + " (" + a.openFormName(true) + ")"},
	} {
		if item.on {
			return item.name
		}
	}
	return ""
}

func (a *app) dialogOpen(includeDiffFullscreen, inline bool) bool {
	return a.confirm != nil ||
		a.settingsUI.open ||
		a.keybindingsOpen ||
		a.commandLogOpen ||
		a.commandPromptOpen ||
		a.patchPreviewOpen ||
		a.stackSync.open ||
		a.performance.open ||
		a.customPatch.open ||
		a.courier.open ||
		a.ssh.workspaceOpen ||
		a.ssh.hostKeyPrompt != nil ||
		a.state == stateCloning ||
		(includeDiffFullscreen && a.diffFullscreen) ||
		(!inline && a.branchFullscreen) ||
		a.formOpen(inline) ||
		(!inline && a.lineSelectMode) ||
		a.crash != ""
}

// commitHeaderButton is a compact icon-only button in a commit list header.
// Its small padding and glyph keep it within the title's line, and only the
// icon shows, so the label and tooltip carry its meaning.
func commitHeaderButton(label, tooltip string, icon *ui.SVG, run func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// commitHeaderRoomyWidth is the width a commit list's title row needs to carry
// every button; narrower, the buttons that only tune the view are left out and
// the refresh, filter and collapse buttons stay.
const commitHeaderRoomyWidth = float32(330)

// headerHasRoom reports whether row, once laid out, is at least need wide. Until
// it has been measured it says yes, and the next frame corrects it.
func (a *app) headerHasRoom(row ui.Element, need float32) bool {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(bool)
}

// commitFilterButton opens a commit list's filter. While a filter narrows the
// list it is filled with the accent, so a short list says why it is short at a
// glance, without the filter having to be opened first.
func commitFilterButton(tooltip string, active bool, run func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// commitCountBadge shows how many commits a list holds. When another page is
// waiting below, its tooltip says so, since the number is how far the list has
// loaded, not how many commits there are.
func commitCountBadge(count int, more bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// clearFilterButton clears every field of a commit list's filter. A list shows
// it beside the filter button only while a filter narrows it.
func clearFilterButton(tooltip string, run func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// listRefresh describes the refresh button of a list header. The zero value
// draws none.
type listRefresh struct {
	label   string
	tooltip string
	busy    bool
	run     func()
}

// listRefreshButton is the one refresh control every list page carries. It is an
// icon only, the same size everywhere, and the first button of the header's
// action cluster, so it is where the eye expects it on every page.
func listRefreshButton(r listRefresh) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// repositoryRefresh is the refresh of a list read from the repository
// snapshot: it re-reads the repository and rests while that read runs.
func (a *app) repositoryRefresh(label, tooltip string) listRefresh {
	return listRefresh{label: label, tooltip: tooltip, busy: a.actionBusy, run: a.beginRefresh}
}

// commitRefreshButton puts the repository refresh the header offers where the
// commits are, so a list that looks stale can be re-read in place. It rests
// while that refresh runs, like the header button.
func (a *app) commitRefreshButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// loadingPane centers one spinner and its message in the pane's remaining
// space. Inline progress in toolbars, forms, and footers deliberately stays
// compact instead of using this full-pane placeholder.
func loadingPane(label, message string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// paneTitle is a section column's heading: its icon and its name.
func paneTitle(icon *ui.SVG, title string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// paneTitleAction adds a compact create action to a list pane's own heading.
// Its wordy label stays in accessibility and the tooltip; the pane only shows
// the plus glyph so the action does not consume a separate toolbar row. Extra
// actions, such as the pane's collapse control, follow it in the same row.
func paneTitleAction(icon *ui.SVG, title string, refresh listRefresh, actionLabel, tooltip string,
	disabled bool, run func(), extra ...func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// dialogSecondaryButton keeps dismissal and alternative actions quiet while
// keeping their button border, hit target, and keyboard focus ring.
func dialogSecondaryButton(label string) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
	return *new(ui.Element)
}

// repositoryFormModal gives repository-creation forms one shared dialog
// frame: a recognizable action header, background input blocking, and
// Escape/outside-click dismissal. The caller builds only its specific body.
func (a *app) repositoryFormModal(open *bool, width float32, title, subtitle string,
	icon *ui.SVG, body func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// repositoryFormModalWith is repositoryFormModal with a hook that sees the
// modal's backdrop, for a shortcut the form needs while it is open.
func (a *app) repositoryFormModalWith(open *bool, width float32, title, subtitle string,
	icon *ui.SVG, body func(), onBackdrop func(back ui.Element)) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_helpers.go
}

// repoName is the last element of a repository path, which the picker's cards
// show as their title.
func repoName(path string) string {
	if location, err := workspace.Parse(path); err == nil && location.IsRemote() {
		return location.Base()
	}
	clean := strings.TrimRight(path, string(filepath.Separator))
	name := filepath.Base(clean)
	if name == "." || name == string(filepath.Separator) || name == "" {
		return clean
	}
	return name
}

// relTime renders a Unix timestamp as a compact age like "3h ago".
func relTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	age := int64(0)
	if now := timeNow(); now > unix {
		age = now - unix
	}
	switch {
	case age < 60:
		return tr("just now")
	case age < 3600:
		return humanizeCount(age/60, "min")
	case age < 86400:
		return humanizeCount(age/3600, "h")
	case age < 7*86400:
		return humanizeCount(age/86400, "d")
	case age < 30*86400:
		return humanizeCount(age/(7*86400), "w")
	case age < 365*86400:
		return humanizeCount(age/(30*86400), "mo")
	default:
		return humanizeCount(age/(365*86400), "y")
	}
}

func humanizeCount(value int64, unit string) string {
	// Keep the compact English abbreviations used in dense repository lists.
	// Other languages need complete units and, for Spanish and French, real
	// singular/plural agreement instead of an English-style suffix.
	if currentLanguage == defaultLanguage {
		return trf("%d%s ago", value, tr(unit))
	}
	singular := value == 1
	switch unit {
	case "min":
		if singular {
			return trf("%d minute ago", value)
		}
		return trf("%d minutes ago", value)
	case "h":
		if singular {
			return trf("%d hour ago", value)
		}
		return trf("%d hours ago", value)
	case "d":
		if singular {
			return trf("%d day ago", value)
		}
		return trf("%d days ago", value)
	case "w":
		if singular {
			return trf("%d week ago", value)
		}
		return trf("%d weeks ago", value)
	case "mo":
		if singular {
			return trf("%d month ago", value)
		}
		return trf("%d months ago", value)
	case "y":
		if singular {
			return trf("%d year ago", value)
		}
		return trf("%d years ago", value)
	default:
		return trf("%d%s ago", value, tr(unit))
	}
}

// secondaryRowColor picks the secondary-text color for a list row: dimmed
// normally, and opaque against the accent fill when the row is selected.
func secondaryRowColor(theme *ui.Theme, row ui.ListRow) s.Color {
	if row.Selected() {
		return theme.AccentText
	}
	return theme.TextMuted
}

// rowActionIconSize sizes a row's action glyphs to fit within a line of text.
// The glyphs appear on hover, so one taller than the line would grow the row
// the moment the pointer landed on it, and shrink it again on the way out.
// Scaling with the font keeps every row the same height at any font size the
// settings offer.
func rowActionIconSize(theme *ui.Theme) float32 {
	return min(max(theme.FontSize-1, 8), 13)
}

// rowActionIconSizeCompact is rowActionIconSize for the commit rows, whose
// action bar is denser and sits on the subject's line.
func rowActionIconSizeCompact(theme *ui.Theme) float32 {
	return min(max(theme.FontSize-2, 7), 12)
}

// collapsedRailBackground is the face of the slim rail a collapsed pane leaves
// behind. In a dark theme the islands' backdrop is half black, which made the
// rail read as a hole in the window; here it stays nearer the theme's own color.
func collapsedRailBackground(theme *ui.Theme) s.Color {
	if theme.Dark {
		return theme.Background.Mix(black, 0.15)
	}
	return islandBackdrop(theme)
}

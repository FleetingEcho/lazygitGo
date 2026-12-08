package app

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) beginCommit() { a.commitStaged(false) }

// beginCommitWithoutHooks commits like beginCommit but skips the pre-commit and
// commit-msg hooks. It asks first, because a hook usually guards something
// the team agreed on, and it is never reached from the ordinary Commit button.
func (a *app) beginCommitWithoutHooks() { a.commitStaged(true) }

func (a *app) commitStaged(skipHooks bool) {
	if a.commitBlockedByOperation() {
		a.notifyToast(appToast{
			kind:        "warning",
			title:       trf("Continue the %s instead", a.snapshot.Operation),
			description: tr("While it is in progress, Continue makes the commit. Resolve and stage the files, then click Continue."),
			timeout:     8 * time.Second,
		})
		return
	}
	if strings.TrimSpace(a.commitSummary) == "" || (!hasStagedFiles(a.snapshot.Files) && !a.mergeCommitReady()) {
		return
	}
	summary := strings.TrimSpace(a.commitSummary)
	body := strings.TrimSpace(a.commitBody)
	amend := a.commitAmend && !skipHooks
	message := trf("Committed %s", summary)
	if amend {
		message = trf("Amended %s", summary)
	}
	run := func() {
		a.beginRepositoryActionMessage(message, "", func(ctx context.Context, session repository.Session) error {
			if skipHooks {
				return requireChangesSession(session).CommitWithoutHooks(ctx, summary, body)
			}
			return requireChangesSession(session).Commit(ctx, summary, body, amend)
		}, func() {
			a.commitSummary = ""
			a.commitBody = ""
			a.commitAmend = false
			a.showCommitForm = false
		})
	}
	if skipHooks {
		a.confirmAttention("Commit without hooks", summary, "This skips the pre-commit and commit-msg hooks, so the checks they run will not run for this commit.", run)
	} else if amend {
		a.confirmAttention("Amend commit", summary, "This rewrites the latest commit with the staged changes and the entered message. Published history will require a force push.", run)
	} else {
		run()
	}
}

// toggleStageSelected stages the selected file when it has unstaged changes,
// and unstages it otherwise, as Space does in the Lazygit TUI. A selection of
// lines in the pane's diff acts on those lines instead, leaving the rest of
// the file where it is.
func (a *app) toggleStageSelected() {
	if _, selected := a.selectedLineCount(); selected {
		a.beginLineAction()
		return
	}
	change, ok := a.selectedChange()
	if !ok {
		return
	}
	if change.staged {
		a.beginStageFile(change.file, false)
	} else {
		a.beginStageFile(change.file, true)
	}
}

// lineSelectionAvailable reports whether the pane's diff can stage or unstage
// a selection of its lines.
func (a *app) lineSelectionAvailable() bool {
	return a.diffState != nil && a.diffState.LineSelection && a.diffPatch != ""
}

// currentLineSelections returns the independent ranges picked in multiple-line
// mode, or the viewer's one range during an ordinary selection.
func (a *app) currentLineSelections() []editor.DiffLineRange {
	if a.lineSelectMode && len(a.lineSelectRanges) > 0 {
		return a.lineSelectRanges
	}
	state := a.diffState
	if a.customPatchLineSelectionAvailable() {
		state = a.commitDiffState
	}
	if state == nil {
		return nil
	}
	selection, ok := state.SelectedLines()
	if !ok || selection.End < selection.Start {
		return nil
	}
	return []editor.DiffLineRange{selection}
}

// selectedLineCount is how many lines the pane's diff has selected, and
// whether it has any. Disjoint lines count individually, not as their bounds.
func (a *app) selectedLineCount() (int, bool) {
	if !a.lineSelectionAvailable() {
		return 0, false
	}
	selections := a.currentLineSelections()
	count := 0
	for _, selection := range selections {
		count += selection.End - selection.Start + 1
	}
	return count, count > 0
}

// selectedLinesLabel says how many lines are selected, in the singular for one.
func selectedLinesLabel(count int) string {
	if count == 1 {
		return tr("1 line selected")
	}
	return trf("%d lines selected", count)
}

func (a *app) clearMultipleLineSelection() {
	a.lineSelectRange, a.lineSelectHas = editor.DiffLineRange{}, false
	a.lineSelectRanges = nil
}

// startLineSelection enters the mode where each plain click adds one line and
// Shift-click adds a contiguous range. It starts afresh, so the button never
// adds to a selection the user has forgotten.
func (a *app) startLineSelection() {
	if !a.lineSelectionAvailable() && !a.customPatchLineSelectionAvailable() {
		return
	}
	a.lineSelectMode = true
	a.clearMultipleLineSelection()
	a.clearExtraSelectedLines()
	state := a.diffState
	if a.customPatchLineSelectionAvailable() {
		state = a.commitDiffState
	}
	if state != nil {
		state.SetSelectedLines(editor.DiffLineRange{}, false)
	}
}

// stopLineSelection leaves the mode and drops the selection, which is what its
// Cancel button and Escape do.
func (a *app) stopLineSelection() {
	a.lineSelectMode = false
	a.clearMultipleLineSelection()
	a.clearExtraSelectedLines()
	state := a.diffState
	if a.customPatchActive() && a.commitDiffState != nil {
		state = a.commitDiffState
	}
	if state != nil {
		state.SetSelectedLines(editor.DiffLineRange{}, false)
	}
}

// syncLineSelection preserves independent selections across frames. The native
// viewer range remains the Shift-click anchor, not a replacement for the model.
func (a *app) syncLineSelection() {
	state := a.diffState
	if a.customPatchActive() && a.commitDiffState != nil {
		state = a.commitDiffState
	}
	if !a.lineSelectMode || state == nil {
		a.clearMultipleLineSelection()
		if state != nil {
			state.SetExtraSelectedLines(nil)
		}
		return
	}
	if len(a.lineSelectRanges) == 0 {
		if selection, ok := state.SelectedLines(); ok {
			a.lineSelectRanges = []editor.DiffLineRange{selection}
			a.lineSelectRange, a.lineSelectHas = selection, true
		}
	}
	// The viewer extends one range; every independent selection is painted
	// through the extra ranges so the lines counted are the lines shown.
	if len(a.lineSelectRanges) > 1 {
		state.SetExtraSelectedLines(a.lineSelectRanges)
	} else {
		state.SetExtraSelectedLines(nil)
	}
}

// mergeLineSelections coalesces adjacent clicks into one range while retaining
// gaps between independent clicks. Patch construction and the displayed count
// therefore operate on precisely the chosen lines.
func mergeLineSelections(ranges []editor.DiffLineRange) []editor.DiffLineRange {
	ordered := append([]editor.DiffLineRange(nil), ranges...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Side != ordered[j].Side {
			return ordered[i].Side < ordered[j].Side
		}
		return ordered[i].Start < ordered[j].Start
	})
	merged := make([]editor.DiffLineRange, 0, len(ordered))
	for _, next := range ordered {
		if next.End < next.Start {
			continue
		}
		if len(merged) > 0 {
			last := &merged[len(merged)-1]
			if last.Side == next.Side && next.Start <= last.End+1 {
				last.End = max(last.End, next.End)
				if next.Start < last.Start {
					last.Start = next.Start
				}
				continue
			}
		}
		merged = append(merged, next)
	}
	return merged
}

// extendLineSelection enters multiple-line mode on the first line-number
// click. A plain click adds just that line; only an actual Shift/drag range
// adds the unchanged lines between its endpoints.
func (a *app) extendLineSelection(state *editor.DiffState, clicked editor.DiffLineRange) {
	ordinary := state != nil && state == a.diffState && a.lineSelectionAvailable()
	custom := state != nil && state == a.commitDiffState && a.customPatchLineSelectionAvailable()
	if (!ordinary && !custom) || clicked.End < clicked.Start {
		return
	}
	if !a.lineSelectMode {
		a.clearMultipleLineSelection()
		a.lineSelectMode = true
	}
	a.lineSelectRanges = mergeLineSelections(append(a.currentLineSelections(), clicked))
	a.lineSelectRange, a.lineSelectHas = clicked, true
	// MyGo paints one range. Keep the latest click/range as its Shift anchor
	// without highlighting the gaps between independent selections.
	state.SetSelectedLines(clicked, true)
	if len(a.lineSelectRanges) == 1 {
		state.SetSelectedLines(a.lineSelectRanges[0], true)
	}
}

// lineSelectionControls draws what the pane says and offers about staging
// lines: how many are picked and the action when there are some, the way into
// the click-to-extend mode, and the way back out of it.
func (a *app) lineSelectionControls(withHint bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// diffLineButton offers staging/unstaging and stashing for exactly the lines
// selected in the pane. Stashing belongs only to the working-tree side.
func (a *app) diffLineButton() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// confirmDiscardSelectedLines removes just the selected lines' working-tree
// changes after asking, the way Discard hunk does for a hunk: the index is left
// alone and a recovery copy is kept.
func (a *app) confirmDiscardSelectedLines() {
	change, ok := a.selectedChange()
	if a.actionBusy || a.session == nil || !ok || a.diffKind == "Staged" || !a.lineSelectionAvailable() {
		return
	}
	file := change.diffFile()
	count, _ := a.selectedLineCount()
	patchText, wholeFile, err := partialPatchSelections(a.diffPatch, file, a.currentLineSelections(), true)
	if err != nil {
		a.notifyError(err)
		return
	}
	if patchText == "" && !wholeFile {
		a.notify("", tr("Nothing to discard"), tr("Select changed lines, not unchanged ones."))
		return
	}
	if wholeFile {
		// A whole-file selection keeps the original patch, so discard reverses
		// only the working tree and never resets the index.
		patchText = a.diffPatch
	}
	a.askConfirm(confirmRequest{
		title:   "Discard Lines",
		message: trf("Discard the %d selected lines in %s?", count, file.Path),
		detail: discardDetail("Only these lines' working-tree changes are removed; the index and staged changes stay untouched. A recovery copy is kept for 7 days in Saved work.",
			"Only these lines' working-tree changes are removed; the index and staged changes stay untouched. A copy of the file is saved, so Ctrl+Z can bring the lines back."),
		confirmLabel: "Discard lines",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Discarded selected lines in %s", file.Path), file.Path,
				func(ctx context.Context, session repository.Session) error {
					return previewAndApplyPatch(ctx, session, repository.PatchRequest{
						Text: patchText, Target: repository.PatchWorktree, Reverse: true,
					})
				}, a.stopLineSelection)
		},
	})
}

// copySelectedLines puts the selected lines on the clipboard as the patch that
// would stage them.
func (a *app) copySelectedLines() {
	change, ok := a.selectedChange()
	if !ok || !a.lineSelectionAvailable() {
		return
	}
	patchText, _, ok := a.selectedLinePatch(change.diffFile(), a.diffKind == "Staged")
	if !ok {
		return
	}
	if patchText == "" {
		patchText = a.diffPatch
	}
	count, _ := a.selectedLineCount()
	a.services.WriteClipboard(patchText)
	a.notify("success", tr("Copied selected lines"), selectedLinesLabel(count))
}

// selectedLinePatch builds the patch shared by selected-line stage and stash.
func (a *app) selectedLinePatch(file repository.File, reverse bool) (string, bool, bool) {
	selections := a.currentLineSelections()
	if len(selections) == 0 {
		return "", false, false
	}
	patchText, wholeFile, err := partialPatchSelections(a.diffPatch, file, selections, reverse)
	if err != nil {
		a.notifyError(err)
		return "", false, false
	}
	if patchText == "" && !wholeFile {
		// Only context lines were selected: there is no change to move.
		a.notify("", tr("Nothing to move"), tr("Select changed lines, not unchanged ones."))
		return "", false, false
	}
	return patchText, wholeFile, true
}

// openLineStash saves a selection from the unstaged diff. Even when the
// selection covers the entire diff, the file can also have staged changes.
func (a *app) openLineStash() {
	change, ok := a.selectedChange()
	if a.actionBusy || a.session == nil || !ok || a.diffKind == "Staged" || !a.lineSelectionAvailable() {
		return
	}
	file := change.diffFile()
	patchText, wholeFile, ok := a.selectedLinePatch(file, false)
	if !ok {
		return
	}
	if wholeFile {
		a.openSelectedLinesStash(file, a.diffPatch, a.diffPatch)
		return
	}
	// Creating the stash starts from the index version of this path. Removal
	// must match the actual working tree, including its unselected edits.
	removalPatch, _, err := partialPatchSelections(a.diffPatch, file, a.currentLineSelections(), true)
	if err != nil {
		a.notifyError(err)
		return
	}
	a.openSelectedLinesStash(file, patchText, removalPatch)
}

// beginLineAction stages or unstages the lines selected in the pane's diff,
// building from them the partial patch the index takes. A selection covering
// every change of the file is the file itself, and is staged or unstaged as a
// whole: a file that is wholly added or deleted is described by its diff, not
// by taking its lines one way or the other.
func (a *app) beginLineAction() {
	change, ok := a.selectedChange()
	if a.actionBusy || a.session == nil || !ok || !a.lineSelectionAvailable() {
		return
	}
	file := change.diffFile()
	reverse := a.diffKind == "Staged"
	patchText, wholeFile, ok := a.selectedLinePatch(file, reverse)
	if !ok {
		return
	}
	if wholeFile {
		a.beginStageFile(file, !reverse)
		return
	}
	a.beginRepositoryAction(file.Path, func(ctx context.Context, session repository.Session) error {
		return previewAndApplyPatch(ctx, session, repository.PatchRequest{
			Text: patchText, Target: repository.PatchIndex, Reverse: reverse,
		})
	}, nil)
}

// discardDetail is the confirmation's explanation: a whole-file discard only
// keeps a recovery copy while the Safety Journal is on.
func discardDetail(withJournal, withoutJournal string) string {
	if repository.SafetyJournalEnabled() {
		return withJournal
	}
	return withoutJournal
}

func (a *app) confirmDiscardFile(file repository.File) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Discard Changes",
		message:      trf("Discard all changes to %s?", file.Path),
		detail:       discardDetail("A recovery copy is kept for 7 days in Saved work. The current changes will be removed.", "No recovery copy is kept because the Safety Journal is off. The current changes will be removed and cannot be restored."),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Discarded changes to %s", file.Path), file.Path,
				func(ctx context.Context, session repository.Session) error {
					return requireChangesSession(session).Discard(ctx, file)
				}, func() { a.syncDiscardedCodeFiles([]repository.File{file}) })
		},
	})
}

func (a *app) confirmDiscardSelected() {
	change, ok := a.selectedChange()
	if !ok {
		return
	}
	a.confirmDiscardFile(change.file)
}

// confirmDiscardAllChanges asks before throwing away every change in the
// working tree, staged ones included, since the section's discard action
// cannot be undone.
func (a *app) confirmDiscardAllChanges() {
	if a.actionBusy || a.session == nil {
		return
	}
	files := append([]repository.File(nil), a.snapshot.Files...)
	if len(files) == 0 {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Discard All Changes",
		message:      trf("Discard all %d changes?", len(files)),
		detail:       discardDetail("Staged and unstaged changes are removed. One recovery copy is kept for 7 days in Saved work.", "Staged and unstaged changes are removed. No recovery copy is kept because the Safety Journal is off."),
		confirmLabel: "Discard all",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(tr("Discarded all changes"), "",
				func(ctx context.Context, session repository.Session) error {
					return requireChangesSession(session).DiscardFiles(ctx, files)
				}, func() { a.syncDiscardedCodeFiles(files) })
		},
	})
}

// fileRowMenu gives a working-tree row the actions its file supports, as a
// right-click menu. Actions run on the clicked row, whether or not it is
// selected, and every file offers both of its paths to copy.
func (a *app) fileRowMenu(m *ui.Menu, index int, services uiServices) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// copyPathItems adds the two ways to copy a file's path: the relative one Git
// shows, and the absolute one a terminal or editor can open.
func (a *app) copyPathItems(m *ui.Menu, services uiServices, path string) {
	m.Item(tr("Copy relative path")).OnClick(func() {
		a.notifyCopied(services, "relative path", path)
	})
	m.Item(tr("Copy absolute path")).OnClick(func() {
		a.notifyCopied(services, "absolute path", a.repositoryPath(path))
	})
}

// repositoryPath turns a path relative to the repository root into the
// absolute one the user can paste elsewhere.
func (a *app) repositoryPath(path string) string {
	if a.snapshot.Root == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(a.snapshot.Root, path)
}

// commitFormModal is the larger commit editor: a summary line and a free-form
// description, opened from the commit box's maximize button or the More menu.
// It shares the box's summary, so what was typed there carries over and back.
func (a *app) commitFormModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

func (a *app) fileDetailsView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// fileActionsMenu puts the file-wide actions behind the detail header's ⋯
// button, at the end of the row: staging, blaming and discarding change the
// file whole, while the icons beside it change only what the pane shows.
func (a *app) fileActionsMenu(theme *ui.Theme, file repository.File) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// conflictPane resolves a conflicted file in place. The toolbar keeps one hunk
// of the current conflict, writes the file and walks the conflicts that are
// left; the editor shows the whole file with its markers tinted, scrolls to the
// conflict the toolbar acts on, and takes hand edits that are written as typed.
func (a *app) conflictPane(theme *ui.Theme) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// conflictReviewPane shows the two sides of the conflict as a diff, laid out
// the way every diff is and with the same controls above it. The conflict is
// still resolved by the toolbar; this is the view that shows what each side
// changes.
func (a *app) conflictReviewPane(theme *ui.Theme) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// conflictReviewButton switches the conflicted file between editing its
// markers and reviewing the two sides of its merge as a diff.
func (a *app) conflictReviewButton() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// conflictSidesPane shows a conflict Git wrote without markers: one side
// deleted the file, so Git kept the other side in the working tree. It names
// the side that has no version and shows the one that was kept, and its
// buttons resolve the whole file rather than one hunk.
func (a *app) conflictSidesPane(theme *ui.Theme) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// conflictSuccessBadgeText chooses a label color with enough contrast over
// the success fill, rather than assuming the theme's ordinary text is legible.
func conflictSuccessBadgeText(theme *ui.Theme) s.Color {
	return accentText(theme.Success)
}

// conflictToolbarGroup builds one titled action group shared by inline and
// whole-file conflicts, so Deleted can never fall back to a different toolbar.
func conflictToolbarGroup(theme *ui.Theme, label string, content func()) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// conflictSidesToolbar resolves a conflict that has no textual hunks. Its
// status badge describes a whole-file resolution; Use both and initial-hunk
// Restore would have no meaning, so they do not consume slots here.
func (a *app) conflictSidesToolbar(theme *ui.Theme) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// conflictCompactViewActions is the Popover form of the same stage selector
// used by the full View group. A compact frame constructs only
// these menu actions; switching back rebuilds the ordinary tab buttons.
func (a *app) conflictCompactViewActions() []actionControl {
	actions := make([]actionControl, 0, 5)
	tabs := []string{"Base", "Current", "Incoming", "Result"}
	if a.conflictLeftTabs() {
		tabs = []string{"Base", "HEAD", "Incoming"}
	}
	for tab, label := range tabs {
		tab, label := tab, label
		actions = append(actions, actionControl{
			label: label, description: conflictStageTooltip(tab),
			run: func() { a.conflictStageTab = tab },
		})
	}
	return actions
}

// conflictToolbar is the row above a conflicted file: which conflict is
// selected, the hunk to keep from it, the undo of the last pick, and the way
// to mark the file resolved once its markers are gone. The file's own
// controls, editing and the review, sit beside its name.
func (a *app) conflictToolbar(theme *ui.Theme) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_files.go
}

// selectedLinesSummary names the picked lines by number, 1-based, as
// "2, 6, 11–12"; lines of the old side carry a minus sign. The tooltip always
// holds the full text when the visible one is cut short by the pane's width.
func selectedLinesSummary(ranges []editor.DiffLineRange) string {
	parts := make([]string, 0, len(ranges))
	for _, r := range ranges {
		prefix := ""
		if r.Side == editor.DiffOld {
			prefix = "−"
		}
		if r.Start == r.End {
			parts = append(parts, fmt.Sprintf("%s%d", prefix, r.Start+1))
		} else {
			parts = append(parts, fmt.Sprintf("%s%d–%d", prefix, r.Start+1, r.End+1))
		}
	}
	return strings.Join(parts, ", ")
}

// clearExtraSelectedLines drops the viewer's extra highlighted ranges right
// away, on both viewers, so ending a selection never leaves lines painted
// until some later frame happens to rebuild the pane that syncs them.
func (a *app) clearExtraSelectedLines() {
	if a.diffState != nil {
		a.diffState.SetExtraSelectedLines(nil)
	}
	if a.commitDiffState != nil {
		a.commitDiffState.SetExtraSelectedLines(nil)
	}
}

package app

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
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
	c := ui.Current()
	theme := c.Theme()
	count, selected := a.selectedLineCount()
	// One selection mode serves hunks and lines: its row exists only after
	// the toolbar's Select changes button, a line-number click or a selection.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !a.hunkMode && !a.lineSelectMode && !selected {
		// An empty placeholder keeps the viewer's position in the column, so
		// the row appearing never makes MyGo see a new diff viewer and drop its
		// keyboard focus.
		ui.Column()
		return
	}
	// TODO(mygo 1.0): .Border(s.Palette.Accent.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(3, 8), s.Radius(theme.Radius+2), s.BorderWidth(1), s.BorderColor(s.Palette.
		Accent.Alpha(0.35)), s.Background(s.Palette.
		Accent.Alpha(0.05))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
				label := "Select lines to stage"
				if a.lineSelectMode {
					label = "Selecting multiple lines"
				}
				ui.Icon(selectLinesIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true)).Label(tr(label)).Tooltip(tr(label))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if selected {
					summary := selectedLinesSummary(a.currentLineSelections())
					ui.Text(selectedLinesLabel(count)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.SingleLine(true), s.NoShrink(true)).Tooltip(summary)
					if summary != "" {
						ui.Text("("+summary+")").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.SingleLine(true), s.Shrink(1), s.MinWidth(0)).Tooltip(summary)
					}
					a.diffLineButton()
				} else if withHint {
					var hint string
					switch {
					case a.hunkMode && a.lineSelectMode:
						hint = tr("Click line numbers to pick lines (Shift-click for a range), or use the hunk actions above.")
					case a.hunkMode:
						hint = tr("Click line numbers to pick lines, or use the hunk actions above.")
					case a.lineSelectMode:
						hint = tr("Click line numbers to pick lines (Shift-click for a range).")
					default:
						hint = tr("Click line numbers to pick lines.")
					}
					ui.Text(hint).
						Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.SingleLine(true), s.Width(0), s.Grow(1)).Tooltip(hint)
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.lineSelectMode {
				button := navButtonBase().Style(s.Width(22), s.Height(22), s.Padding(3), s.Radius(4)).
					Label(tr("Cancel")).Tooltip(tr("Leave the selection alone and stop choosing lines"))
				button.Children(func() {
					ui.Icon(closeIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				// TODO(mygo 1.0): this handler changes a.hunkMode, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				button.OnClick(func() {
					a.stopLineSelection()
					a.hunkMode = false
				})
			}
		})
	})
}

// diffLineButton offers staging/unstaging and stashing for exactly the lines
// selected in the pane. Stashing belongs only to the working-tree side.
func (a *app) diffLineButton() {
	c := ui.Current()
	label, caption := tr("Stage selected lines"), tr("Stage")
	tooltip := tr("Stage only the selected lines, leaving the rest of the file in the working tree")
	if a.diffKind == "Staged" {
		label, caption = tr("Unstage selected lines"), tr("Unstage")
		tooltip = tr("Take only the selected lines out of the index, leaving them in the working tree")
	}
	compact := func(button ui.Element) ui.Element {
		// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		return button.Height(22).Padding(2, 7).FontSize(c.Theme().FontSize - 2).Shrink(0).Center()
	}
	if compact(navPrimaryButton(caption)).Label(label).
		Tooltip(tooltip).Disabled(a.actionBusy).Clicked() {
		a.beginLineAction()
	}
	if a.diffKind != "Staged" {
		if compact(navButton(tr("Stash"))).Label(tr("Stash selected lines")).
			Tooltip(tr("Save only the selected lines in a stash")).Disabled(a.actionBusy).Clicked() {
			a.openLineStash()
		}
		if compact(navButton(tr("Discard"))).Label(tr("Discard selected lines")).
			Tooltip(tr("Remove only the selected lines from the working tree after confirmation")).Disabled(a.actionBusy).Clicked() {
			a.confirmDiscardSelectedLines()
		}
	}
	if compact(navButton(tr("Copy"))).Label(tr("Copy selected lines")).
		Tooltip(tr("Copy the selected lines as a patch")).Clicked() {
		a.copySelectedLines()
	}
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

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// fileRowMenu gives a working-tree row the actions its file supports, as a
// right-click menu. Actions run on the clicked row, whether or not it is
// selected, and every file offers both of its paths to copy.
func (a *app) fileRowMenu(m *ui.Menu, index int, services ui.Services) {
	if index < 0 || index >= len(a.changeRows) || !a.changeRows[index].isFile() {
		return
	}
	change := a.changeRows[index]
	file := change.file
	root := a.snapshot.Root
	m.Item(tr("Open in built-in editor")).OnClick(func() {
		a.openGitFileInBuiltInEditor(root, file.Path)
	})
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if file.Tracked && !file.Deleted && m.Item(tr("Blame in built-in editor")).Chosen() {
		a.openGitFileBlameInBuiltInEditor(root, file.Path)
	}
	m.Separator()
	// A right-click selects the row it acts on, as VS Code's Source Control
	// view does, so the details pane follows what the menu changes.
	a.selectedFile = index

	reviewLabel := "Mark reviewed"
	if a.review.files[file.Path] {
		reviewLabel = "Mark unreviewed"
	}
	m.Item(tr(reviewLabel)).Shortcut(a.menuKey("Changes", 0, ui.KeyR)).Disabled(a.actionBusy).OnClick(func() {
		a.setFileReviewed(file, !a.review.files[file.Path])
	})
	m.Separator()
	if !file.HasMergeConflicts {
		// A conflicted file has no courier item, so it gets no second rule.
		m.Item(tr("Send file to worktree")).Disabled(a.actionBusy || len(courierDestinations(a.snapshot)) == 0).OnClick(func() {
			a.beginWorkingTreeCourier(file, nil, trf("File · %s", file.Path))
		})
		m.Separator()
	}
	if file.HasMergeConflicts {
		m.Item(tr("Keep HEAD")).Disabled(a.actionBusy).OnClick(func() {
			a.resolveConflictFile(file, true)
		})
		m.Item(tr("Take Incoming")).Disabled(a.actionBusy).OnClick(func() {
			a.resolveConflictFile(file, false)
		})
		m.Separator()
		m.Item(tr("Mark resolved (stage as is)")).Disabled(a.actionBusy).OnClick(func() {
			a.beginStageFile(file, true)
		})
	} else {
		if change.staged {
			m.Item(tr("Unstage")).Shortcut(a.menuKey("Changes", 0, ui.KeySpace)).Disabled(a.actionBusy).OnClick(func() {
				a.beginStageFile(file, false)
			})
		} else {
			m.Item(tr("Stage")).Shortcut(a.menuKey("Changes", 0, ui.KeySpace)).Disabled(a.actionBusy).OnClick(func() {
				a.beginStageFile(file, true)
			})
		}
		if !file.Deleted {
			m.Item(tr("Blame")).Shortcut(a.menuKey("Changes", 0, ui.KeyB)).Disabled(a.actionBusy).OnClick(func() {
				a.beginBlame()
			})
		}
		m.Separator()
		if !file.Tracked && !file.Staged {
			m.Item(tr("Add to .gitignore")).Shortcut(a.menuKey("Changes", 0, ui.KeyI)).Disabled(a.actionBusy).OnClick(func() {
				a.ignoreFile(file, false)
			})
			m.Item(tr("Add to .git/info/exclude")).Shortcut(a.menuKey("Changes", ui.Shift, ui.KeyI)).Disabled(a.actionBusy).OnClick(func() {
				a.ignoreFile(file, true)
			})
			m.Separator()
		}
		m.Item(tr("Stash selected file")).Disabled(a.actionBusy).OnClick(func() {
			a.openSelectedFileStash(file)
		})
		m.Item(tr("Discard changes")).Shortcut(a.menuKey("Changes", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(func() {
			a.confirmDiscardFile(file)
		})
	}
	m.Separator()
	m.Item(tr("Find file histories")).Disabled(a.actionBusy || a.session == nil).OnClick(func() {
		a.findFileHistories(file.Path)
	})
	m.Separator()
	a.copyPathItems(m, services, file.Path)
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// copyPathItems adds the two ways to copy a file's path: the relative one Git
// shows, and the absolute one a terminal or editor can open.
func (a *app) copyPathItems(m *ui.Menu, services ui.Services, path string) {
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
	c := ui.Current()
	if a.workspaceTab != sectionChanges {
		return
	}
	theme := c.Theme()
	a.repositoryFormModalWith(&a.showCommitForm, 680, "Create commit",
		"A summary line and an optional description.", commitIcon, func() {
			a.commitTypeChips()
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.commitSummary in a *ui.Signal and pass it
			summary := recordedField(ui.TextInput(&a.commitSummary)).Label(tr("Summary")).Placeholder(tr("Describe the change")).AutoFocus()
			summary.DescribeShortcut(ui.ShortcutDescriptor{ID: "changes/commit-staged", Label: tr("Commit the staged changes")}, 0, ui.KeyEnter)
			summary.OnSubmit(a.beginCommit)
			a.commitSummaryCounter()
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.commitBody in a *ui.Signal and pass it
			ui.TextArea(&a.commitBody).Placeholder(tr("Optional details")).Label(tr("Description")).Style(s.Height(240))
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(tr("Esc closes this form")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
				ui.Spacer().Style(s.Grow(1))
				// TODO(mygo 1.0): this handler changes a.showCommitForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
					a.showCommitForm = false
				})
				navPrimaryButton(tr("Commit")).Disabled(!a.canCommit()).OnClick(func() {
					a.beginCommit()
				})
			})
		}, func(back ui.Element) {
			if !a.settings.DisableShortcuts && back.OverlayShortcut(ui.Ctrl, ui.KeyEnter) {
				a.beginCommit()
			}
		})
}

func (a *app) fileDetailsView() {
	c := ui.Current()
	theme := c.Theme()
	// The editor handled the clicks of the last frame, so what it holds now is
	// what the next click extends.
	a.syncLineSelection()
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(10), s.Padding(16))).Label(tr("File details")).Children(func() {
		change, ok := a.selectedChange()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !ok {
			a.resetFileDiff()
			a.emptyRegion("empty-file-details", tr("Select a changed file"), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
				ui.Text(tr("Select a changed file")).Style(s.TextColor(s.Palette.TextMuted))
			})
			return
		}

		// The expand button rides on the tab strip's right end when there is one.
		a.diffTabStripWith(func() {
			if !a.fileEditing {
				a.expandDiffButton()
			}
		})
		file := change.file
		// The pane's editor works on the working tree, so only the row of a
		// file in the Changes section has text here to edit: the staged row
		// shows what the index holds, not what is on disk.
		side := change.diffFile()
		a.syncFileEdit(side)
		// The tab above names the file (its path shows on hover), so the title
		// repeats it only when there are no tabs.
		tabbed := a.diffTabsVisible()
		title := func() {
			if !tabbed {
				fileTypeMark(file.Path, 18, false)
			}
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				if !tabbed {
					ui.Text(file.Path).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(file.Path)
				}
				if file.PreviousPath != "" {
					ui.Textf(tr("Renamed from %s"), file.PreviousPath).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}
			})
		}
		controls := func() {
			if a.fileEditing {
				// The editor owns the file whole: while it shows, the header
				// keeps only the way back to the diff, so a click meant for
				// the file cannot stage or discard it half edited.
				iconButton("Done", "Close the editor and return to the diff", commitIcon, false, a.closeFileEdit)
			} else if file.HasMergeConflicts {
				// The markers are edited in place, and the whole file is
				// edited here as any changed file is; the review of the
				// sides is a diff, so it brings the layout toggle with it.
				a.fileEditorButton(file)
				a.conflictReviewButton()
				if !a.conflictReview {
					a.conflictResolverButton()
				}
				if a.conflictReview {
					a.diffLayoutButton()
				}
				a.diffWrapButton()
				a.exportDiffButton()
				a.fileActionsMenu(theme, file)
			} else {
				// A file the working tree no longer holds has nothing for an
				// editor to open.
				if !file.Deleted {
					a.fileEditorButton(file)
				}
				a.diffViewOptionsWith(nil, false)
				a.fileActionsMenu(theme, file)
			}
		}
		// A conflicted file carries the same bar as a changed one, with the
		// way to review its sides beside the action that opens it in Code.
		// The way to mark it resolved is a resolution, so it sits on the
		// conflict toolbar below rather than beside the name: the extra
		// button would leave the name no room in the default window and make
		// the conflict's bar taller than a changed file's. Expansion stays in
		// the title's top-right corner; the other controls wrap on their own row
		// rather than let one fall past the edge in a narrow window.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tabbed {
			if file.PreviousPath != "" {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(title)
			}
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				title()
				if !a.fileEditing {
					a.expandDiffButton()
				}
			})
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			controls()
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): .TextColor(statusColor(theme, file)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(file.Status).Style(s.TextColor(statusColor(theme, file)), s.FontWeight(s.Bold), s.Width(30))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !file.HasMergeConflicts {
				if file.Staged {
					ui.Badge(tr("Staged"))
				}
				if file.Unstaged {
					ui.Badge(tr("Unstaged"))
				}
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if file.HasMergeConflicts {
				ui.Badge(tr("Conflict")).Style(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")))
			}
			if file.LinesAdded > 0 || file.LinesDeleted > 0 {
				fileDiffStatCounts(file.Path, file.LinesAdded, file.LinesDeleted, false)
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if file.HasMergeConflicts {
			// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(7, 9), s.Background(s.Palette.
				Danger.Alpha(0.12)), s.Radius(theme.Radius)).Children(func() {
				ui.Icon(conflictIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Danger))
				ui.Text(tr(conflictExplanation(file))).
					Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1))
			})
		}
		if a.fileEditing {
			a.fileEditPane(theme)
			return
		}
		a.requestFileDiff()
		a.followBlame()
		a.changedFileAndHunkNavigationControls()
		if file.HasMergeConflicts {
			a.conflictPane(theme)
			return
		}
		if a.blameLoading {
			loadingPane("Loading blame", "Loading blame…")
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.blameError != "" {
			ui.Text(a.blameError).Style(s.TextColor(s.Palette.Danger))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.blameState != nil {
			ui.Row().Style(s.Align(s.Center)).Children(func() {
				title := tr("Blame at HEAD")
				if a.blameNewFile {
					title = tr("Blame · new file, not committed yet")
				}
				ui.Text(title).Style(s.FontWeight(s.Bold), s.Grow(1))
				iconButton("Close blame", "Close blame", closeIcon, false, a.closeBlame)
			})
			// The close button can clear the editor during this build.
			if a.blameState != nil {
				// Blame is read-only, as a diff is: a click keeps the keyboard
				// where it is rather than putting a caret in its text.
				pane := a.keyboardPane("blame", editor.View(a.blameState).Grow(1)).Label(tr("Blame"))
				// The focused editor takes Escape itself, so the pane claims it
				// to close the report, as a dialog does.
				a.onElementShortcut(pane, 0, ui.KeyEscape, shortcutDefinition{
					id: "git/Changes/Close blame", chord: "Esc", label: tr("Close blame"),
				}, a.closeBlame)
			}
			return
		}
		if a.diffLoading {
			loadingPane("Loading diff", "Loading diff…")
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.diffError != "" {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(a.diffError).Style(s.TextColor(s.Palette.Danger))
			})
			return
		}
		if a.diffState == nil {
			noTextualDiffOrMedia(a.diffMedia, change.file.Path)
			return
		}
		// Selecting lines turns this row into the stage or unstage action for
		// just those lines. The section and row above already name the side.
		if a.lineSelectionAvailable() {
			a.lineSelectionControls(true)
		}
		a.keyboardDiffViewer(a.diffState)
	})
}

// fileActionsMenu puts the file-wide actions behind the detail header's ⋯
// button, at the end of the row: staging, blaming and discarding change the
// file whole, while the icons beside it change only what the pane shows.
func (a *app) fileActionsMenu(theme *ui.Theme, file repository.File) {
	c := ui.Current()
	// TODO(mygo 1.0): .Radius(theme.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	more := navButtonBase().Style(s.Padding(5), s.Radius(theme.Radius))
	more.Label(tr("File actions")).Tooltip(tr("File actions"))
	more.Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("⋯").Style(s.FontSize(16), s.TextColor(theme.TextMuted))
	})
	more.PopoverMenuButton(func(m *ui.Menu) {
		if file.HasMergeConflicts {
			// A conflicted file is resolved rather than staged or blamed:
			// the menu offers the two picks and marking it resolved, as its
			// row's menu does, then the two ways to copy its path.
			m.Item(tr("Keep HEAD")).Disabled(a.actionBusy).OnClick(func() {
				a.resolveConflictFile(file, true)
			})
			m.Item(tr("Take Incoming")).Disabled(a.actionBusy).OnClick(func() {
				a.resolveConflictFile(file, false)
			})
			m.Separator()
			m.Item(tr("Mark resolved (stage as is)")).Disabled(a.actionBusy).OnClick(func() {
				a.beginStageFile(file, true)
			})
			m.Separator()
			// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
			a.copyPathItems(m, c.Services(), file.Path)
			return
		}
		if file.Unstaged {
			m.Item(tr("Stage")).Shortcut(a.menuKey("Changes", 0, ui.KeySpace)).Disabled(a.actionBusy).OnClick(func() {
				a.beginFileAction(true)
			})
		}
		if file.Staged {
			m.Item(tr("Unstage")).Shortcut(a.menuKey("Changes", 0, ui.KeySpace)).Disabled(a.actionBusy).OnClick(func() {
				a.beginFileAction(false)
			})
		}
		if !file.Deleted {
			m.Item(tr("Blame")).Shortcut(a.menuKey("Changes", 0, ui.KeyB)).Disabled(a.actionBusy).OnClick(func() {
				a.beginBlame()
			})
		}
		m.Separator()
		if !file.Tracked && !file.Staged {
			m.Item(tr("Add to .gitignore")).Shortcut(a.menuKey("Changes", 0, ui.KeyI)).Disabled(a.actionBusy).OnClick(func() {
				a.ignoreFile(file, false)
			})
			m.Item(tr("Add to .git/info/exclude")).Shortcut(a.menuKey("Changes", ui.Shift, ui.KeyI)).Disabled(a.actionBusy).OnClick(func() {
				a.ignoreFile(file, true)
			})
			m.Separator()
		}
		m.Item(tr("Stash selected file")).Disabled(a.actionBusy).OnClick(func() {
			a.openSelectedFileStash(file)
		})
		m.Item(tr("Discard changes")).Shortcut(a.menuKey("Changes", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(func() {
			a.confirmDiscardSelected()
		})
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if more.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		more.Background(theme.SurfaceHover)
	}
}

// conflictPane resolves a conflicted file in place. The toolbar keeps one hunk
// of the current conflict, writes the file and walks the conflicts that are
// left; the editor shows the whole file with its markers tinted, scrolls to the
// conflict the toolbar acts on, and takes hand edits that are written as typed.
func (a *app) conflictPane(theme *ui.Theme) {
	if a.diffLoading {
		loadingPane("Loading conflict", "Loading conflict…")
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.diffError != "" {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(conflictIcon).Style(s.FontSize(24), s.TextColor(theme.Danger))
			ui.Text(tr("The conflicted file could not be read.")).Style(s.FontWeight(s.Bold))
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(a.diffError).Style(s.TextColor(theme.TextMuted), s.TextAlign(s.Center))
			navButton(tr("Try again")).OnClick(func() {
				a.beginDiff()
			})
		})
		return
	}
	// Every view of an inline conflict shares the same toolbar. Selecting an
	// immutable Base/Current/Incoming stage replaces only the content below;
	// it must not collapse the Hunk and Apply groups back to a bare selector.
	hasConflictToolbar := a.conflictSides != nil || (a.conflictState != nil && a.conflictView != nil)
	if hasConflictToolbar {
		a.conflictToolbar(theme)
	} else {
		a.conflictStageSelector()
	}
	if normalizeConflictActionStyle(a.settings.ConflictActionStyle) == conflictActionStyleGuided {
		a.guidedConflictStageGuide()
	}
	if a.conflictResolverActive() {
		a.conflictResolverPane(theme)
		return
	}
	if a.conflictSides != nil && a.conflictLeftTabs() {
		a.conflictSidesPane(theme)
		return
	}
	if a.conflictStagePane(theme) {
		return
	}
	if a.conflictSides != nil {
		a.conflictSidesPane(theme)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.conflictState == nil || a.conflictView == nil {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("No textual conflict")).Style(s.TextColor(theme.TextMuted))
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.conflictSaveError != "" {
		// TODO(mygo 1.0): .TextColor(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(trf("Could not save the file: %s", a.conflictSaveError)).
			Style(s.TextColor(theme.Danger), s.FontSize(theme.FontSize-1))
	}
	if a.conflictReview {
		a.conflictReviewPane(theme)
		return
	}
	a.conflictView.LineBackgrounds = a.conflictState.lineBackgrounds(theme)
	if a.conflictScrollTo >= 0 {
		a.conflictView.ScrollTo(a.conflictScrollTo)
		a.conflictScrollTo = -1
	}
	a.keyboardPane("conflict-editor", editor.View(a.conflictView).Grow(1)).Label(tr("Conflict content"))
}

// conflictReviewPane shows the two sides of the conflict as a diff, laid out
// the way every diff is and with the same controls above it. The conflict is
// still resolved by the toolbar; this is the view that shows what each side
// changes.
func (a *app) conflictReviewPane(theme *ui.Theme) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.conflictDiffState == nil {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("No textual diff")).Style(s.TextColor(theme.TextMuted))
		})
		return
	}
	a.keyboardDiffViewer(a.conflictDiffState)
}

// conflictReviewButton switches the conflicted file between editing its
// markers and reviewing the two sides of its merge as a diff.
func (a *app) conflictReviewButton() {
	c := ui.Current()
	ready := a.conflictState != nil || a.conflictSides != nil
	label := "Review both sides"
	tooltip := "Compare the current and incoming versions of this file"
	icon := diffSplitIcon
	if a.conflictReview {
		// Back to the file, not to editing: the pane edits it either way,
		// and the Code action beside this one opens the whole file.
		label = "Show conflict markers"
		tooltip = "Show the file with its conflict markers"
		icon = conflictIcon
	}
	iconButton(label, tooltip, icon, !ready, func() {
		a.conflictReview = !a.conflictReview
		if a.conflictReview {
			a.refreshConflictDiff()
		}
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	})
}

// conflictSidesPane shows a conflict Git wrote without markers: one side
// deleted the file, so Git kept the other side in the working tree. It names
// the side that has no version and shows the one that was kept, and its
// buttons resolve the whole file rather than one hunk.
func (a *app) conflictSidesPane(theme *ui.Theme) {
	sides := a.conflictSides
	// Resolution belongs to conflictToolbar above the content, exactly as it
	// is for inline files. This pane only explains and displays the kept side.
	ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if note := conflictSidesNote(sides.file.Status, !sides.current); note != "" {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr(note)).Style(s.TextColor(theme.TextMuted), s.FontSize(theme.FontSize-1))
		}
		if a.conflictLeftTabs() {
			a.conflictSidesDiff(theme)
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.conflictReview {
			if a.conflictDiffState == nil {
				// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(tr("No textual diff")).Style(s.TextColor(theme.TextMuted))
				return
			}
			a.keyboardDiffViewer(a.conflictDiffState)
			return
		}
		if sides.content != "" {
			view := sides.viewState()
			view.Font = selectedBufferFont(a.settings.BufferFont, a.settings.BufferFontSize)
			view.LineHeight = float32(a.settings.BufferLineHeight)
			a.keyboardPane("conflict-sides", editor.View(view).Grow(1))
		}
	})
}

// conflictSuccessBadgeText chooses a label color with enough contrast over
// the success fill, rather than assuming the theme's ordinary text is legible.
func conflictSuccessBadgeText(theme *ui.Theme) s.Color {
	return accentText(theme.Success)
}

// conflictToolbarGroup builds one titled action group shared by inline and
// whole-file conflicts, so Deleted can never fall back to a different toolbar.
func conflictToolbarGroup(theme *ui.Theme, label string, content func()) {
	ui.Column().Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Gap(5)).Label(tr(label) + " group").Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(tr(label)).Style(s.TextColor(theme.TextMuted), s.FontSize(theme.FontSize-1))
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(content)
	})
}

// conflictSidesToolbar resolves a conflict that has no textual hunks. Its
// status badge describes a whole-file resolution; Use both and initial-hunk
// Restore would have no meaning, so they do not consume slots here.
func (a *app) conflictSidesToolbar(theme *ui.Theme) {
	a.smallToolbarActions = true
	defer func() { a.smallToolbarActions = false }()
	sides := a.conflictSides
	reason := a.conflictMutationReason()
	disabled := reason != ""
	applyActions := []actionControl{
		{label: "Use current", description: "Resolve with the current side", icon: useCurrentIcon,
			disabled: disabled, disabledReason: reason, run: func() { a.resolveConflictFile(sides.file, true) }},
		{label: "Use incoming", description: "Resolve with the incoming side", icon: useIncomingIcon,
			disabled: disabled, disabledReason: reason, run: func() { a.resolveConflictFile(sides.file, false) }},
	}
	if a.conflictLeftTabs() {
		// As in the resolver, the buttons say what they keep.
		applyActions[0].visibleLabel, applyActions[0].textOnly = "Keep HEAD", true
		applyActions[1].visibleLabel, applyActions[1].textOnly = "Take Incoming", true
	}
	busyReason := ""
	if a.actionBusy {
		busyReason = "Wait for the current Git action to finish."
	}
	markResolved := actionControl{
		label: "Mark resolved", description: "Stage the file as it is", primary: true, textOnly: true,
		disabled: a.actionBusy, disabledReason: busyReason, run: func() { a.beginStageFile(sides.file, true) },
	}
	row, compact, tiny := a.conflictToolbarRow()
	row.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if compact {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Label(tr("Hunk") + " group").Children(func() {
				ui.Text(tr("Hunk")).Style(s.SingleLine(true))
				// TODO(mygo 1.0): .Background(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Badge(tr(conflictStatusLabel(sides.file.Status))).Style(s.Background(theme.Danger), s.TextColor(s.Hex("#ffffff")))
			})
			a.conflictCompactActionGroup("View", diffSplitIcon, a.conflictCompactViewActions(), nil, !tiny)
			a.conflictCompactApplyGroup(applyActions, tiny)
			// Mark resolved closes the toolbar at its right edge, as it does
			// in the wide layout.
			ui.Spacer().Style(s.Grow(1))
			a.conflictActionButton(markResolved)
			return
		}
		conflictToolbarGroup(theme, "Hunk", func() {
			// TODO(mygo 1.0): .Background(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Badge(tr(conflictStatusLabel(sides.file.Status))).Style(s.Background(theme.Danger), s.TextColor(s.Hex("#ffffff")))
		})
		conflictToolbarGroup(theme, a.conflictViewGroupLabel(), func() {
			a.conflictStageSelector()
		})
		conflictToolbarGroup(theme, "Resolve", func() {
			a.conflictActionToolbar("Whole-file conflict actions", applyActions)
		})
		ui.Spacer().Style(s.Grow(1))
		// A group of its own, with its caption above, so Mark resolved sits on
		// the same line as the buttons of the groups beside it.
		conflictToolbarGroup(theme, "Action", func() {
			a.conflictActionButton(markResolved)
		})
	})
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
	if a.conflictSides != nil {
		a.conflictSidesToolbar(theme)
		return
	}
	a.smallToolbarActions = true
	defer func() { a.smallToolbarActions = false }()
	state := a.conflictState
	count := len(state.regions)
	region, hasRegion := state.current()
	var navigation []actionControl
	if count > 0 {
		navigation = []actionControl{
			{label: "Previous conflict", shortcut: "Shift+F7", description: "Select the conflict above", icon: chevronUpIcon,
				disabled: state.selected == 0, disabledReason: "Already at the first conflict.", run: func() { a.moveConflictSelection(-1) }},
			{label: "Next conflict", shortcut: "F7", description: "Select the conflict below", icon: chevronDownIcon,
				disabled: state.selected == count-1, disabledReason: "Already at the last conflict.", run: func() { a.moveConflictSelection(1) }},
		}
	}
	applyActions := a.inlineConflictApplyActions(state, region, hasRegion)
	// The picks act on the selected conflict only, and the group says which.
	resolveGroupLabel := "Resolve"
	if a.conflictResolverActive() && count > 0 {
		resolveGroupLabel = trf("Resolve hunk %d / %d", state.selected+1, count)
	}
	busyReason := ""
	if a.actionBusy {
		busyReason = "Wait for the current Git action to finish."
	}
	markResolved := a.markResolvedAction()
	markResolved.disabledReason = busyReason
	statusBadge := func() {
		if count == 0 {
			// TODO(mygo 1.0): .Padding(theme.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(theme.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Padding(0, theme.Space(1.5)), s.Radius(999), s.Background(theme.Success), s.NoShrink(true)).Children(func() {
				// TODO(mygo 1.0): .FontSize(theme.FontSize - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(conflictSuccessBadgeText(theme)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(tr("No conflict markers")).Style(s.FontSize(theme.FontSize-2), s.TextColor(conflictSuccessBadgeText(theme)), s.SingleLine(true))
			})
		} else {
			// TODO(mygo 1.0): .Background(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Badge(trf("%d / %d", state.selected+1, count)).
				Label(trf("Conflict %d of %d", state.selected+1, count)).
				Tooltip(trf("Conflict %d of %d", state.selected+1, count)).
				Style(s.Background(theme.Danger), s.TextColor(s.Hex("#ffffff")))
		}
	}
	row, compact, tiny := a.conflictToolbarRow()
	row.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if compact {
			if count == 0 {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Label(tr("Hunk") + " group").Children(func() {
					ui.Text(tr("Hunk")).Style(s.SingleLine(true))
					statusBadge()
				})
			} else {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Label(tr("Hunk") + " group").Children(func() {
					renderActionControl(actionControl{
						label: "Hunk", visibleLabel: "Hunk", icon: historyIcon, small: true,
						description: "Show this action group with labels and unavailable reasons", menu: navigation,
					}, !tiny)
					statusBadge()
				})
			}
			a.conflictCompactActionGroup("View", diffSplitIcon, a.conflictCompactViewActions(), nil, !tiny)
			compactActions := applyActions
			if len(state.undo) == 0 && !a.conflictResolverActive() {
				compactActions = append(slices.Clone(applyActions), a.conflictRevertAction(state))
			}
			a.conflictCompactApplyGroup(compactActions, tiny)
			// Mark resolved closes the toolbar at its right edge, as it does
			// in the wide layout.
			ui.Spacer().Style(s.Grow(1))
			a.conflictActionButton(markResolved)
			if a.conflictResolverActive() {
				a.conflictActionButtonWithLabels(a.conflictResetAction(state), false)
			}
			return
		}
		conflictToolbarGroup(theme, "Hunk", func() {
			statusBadge()
			if count > 0 {
				a.conflictActionToolbar("Conflict navigation", navigation)
			}
		})
		conflictToolbarGroup(theme, a.conflictViewGroupLabel(), func() {
			a.conflictStageSelector()
		})
		conflictToolbarGroup(theme, resolveGroupLabel, func() {
			a.conflictActionToolbar("Conflict apply actions", applyActions)
		})
		ui.Spacer().Style(s.Grow(1))
		conflictToolbarGroup(theme, "Action", func() {
			a.conflictActionButton(markResolved)
			if a.conflictResolverActive() {
				a.conflictActionButtonWithLabels(a.conflictResetAction(state), false)
			}
		})
	})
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

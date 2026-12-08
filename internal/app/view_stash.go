package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) beginStashChanges() {
	message := strings.TrimSpace(a.stashMessage)
	if message == "" {
		message = a.defaultStashMessage()
	}
	includeUntracked := a.stashIncludeUntracked
	selection := append([]repository.File(nil), a.stashSelection...)
	patchText := a.stashPatch
	removalPatch := a.stashRemovalPatch
	detail := "This saves changes in a stash and removes them from the working tree or index."
	success := "Stashed changes"
	if patchText != "" {
		detail = "Only the selected lines are saved and removed. The rest of this file and the index stay unchanged."
		success = "Stashed selected lines"
	} else if len(selection) > 0 {
		detail = "Only the selected file is saved and removed. Other changed files stay exactly as they are."
		success = "Stashed selected file"
	}
	a.confirmAttention("Stash", message, detail, func() {
		a.beginRepositoryActionMessage(tr(success), "",
			func(ctx context.Context, session repository.Session) error {
				switch {
				case patchText != "":
					return requireStashSession(session).StashPatch(ctx, message, selection[0].Path, patchText, removalPatch)
				case len(selection) > 0:
					return requireStashSession(session).StashSelectedFiles(ctx, message, selection, includeUntracked)
				default:
					return requireStashSession(session).StashChanges(ctx, message, includeUntracked)
				}
			}, nil)
		// The work runs in the background and the Working card reports it, so
		// the form closes now rather than sitting disabled until it finishes.
		// The action holds its own copy of everything it needs. If it could
		// not start, the form stays open with what the user typed.
		if a.actionBusy {
			a.stashMessage = ""
			a.stashIncludeUntracked = false
			a.stashSelection = nil
			a.stashPatch = ""
			a.stashRemovalPatch = ""
			a.showStashForm = false
		}
	})
}

// stashStagedChanges saves only the index away. The unstaged work stays in
// the tree, so the staged files leave the panel and the rest remains to be
// reviewed. The stash is named like an unnamed one from the form: the branch
// and the moment it was taken.
func (a *app) stashStagedChanges() {
	if a.actionBusy || !hasStagedFiles(a.snapshot.Files) {
		return
	}
	message := a.defaultStashMessage()
	a.confirmAttention("Stash", message, "This saves changes in a stash and removes them from the working tree or index.", func() {
		a.beginRepositoryActionMessage(tr("Stashed staged changes"), "",
			func(ctx context.Context, session repository.Session) error {
				return requireStashSession(session).StashStagedChanges(ctx, message)
			}, nil)
	})
}

// stashUnstagedChanges saves only the unstaged work. It needs both kinds of
// change: with nothing staged every change is unstaged, which is a plain stash.
func (a *app) stashUnstagedChanges() {
	if a.actionBusy || !hasStagedFiles(a.snapshot.Files) || !hasUnstagedFiles(a.snapshot.Files) {
		return
	}
	message := a.defaultStashMessage()
	a.confirmAttention("Stash", message, "Only the unstaged changes are saved and removed. The staged changes stay in the index.", func() {
		a.beginRepositoryActionMessage(tr("Stashed unstaged changes"), "",
			func(ctx context.Context, session repository.Session) error {
				return requireStashSession(session).StashUnstagedChanges(ctx, message)
			}, nil)
	})
}

// stashKeepingStaged saves the tracked changes and leaves the staged ones in
// the tree and the index, to be tested or committed on their own.
func (a *app) stashKeepingStaged() {
	if a.actionBusy || !hasStagedFiles(a.snapshot.Files) {
		return
	}
	message := a.defaultStashMessage()
	a.confirmAttention("Stash", message, "The changes are saved to a stash, but the staged changes also stay in the index and the working tree.", func() {
		a.beginRepositoryActionMessage(tr("Stashed, keeping staged changes"), "",
			func(ctx context.Context, session repository.Session) error {
				return requireStashSession(session).StashKeepingIndex(ctx, message)
			}, nil)
	})
}

// defaultStashMessage names a stash the user left unnamed: the branch it was
// taken on and the moment, so the Saved work list tells one from another.
func (a *app) defaultStashMessage() string {
	branch := a.snapshot.Branch
	if branch == "" {
		branch = "HEAD"
	}
	return "WIP on " + branch + " at " + time.Now().Format("2006-01-02 15:04:05")
}

// openStashForm opens the modal that saves the working tree away. With
// nothing changed there is nothing to save, so it says so instead.
func (a *app) openStashForm() {
	if a.actionBusy {
		return
	}
	if len(a.snapshot.Files) == 0 {
		a.notify("", "Nothing to stash", "The working tree has no changes to save.")
		return
	}
	a.stashMessage = ""
	a.stashIncludeUntracked = false
	a.stashSelection = nil
	a.stashPatch = ""
	a.stashRemovalPatch = ""
	a.showStashForm = true
}

func (a *app) openSelectedFileStash(file repository.File) {
	if a.actionBusy || a.session == nil || file.HasMergeConflicts {
		return
	}
	a.stashMessage = ""
	a.stashIncludeUntracked = !file.Tracked
	a.stashSelection = []repository.File{file}
	a.stashPatch = ""
	a.stashRemovalPatch = ""
	a.showStashForm = true
}

func (a *app) openSelectedLinesStash(file repository.File, patchText, removalPatch string) {
	if a.actionBusy || a.session == nil || file.HasMergeConflicts || patchText == "" || removalPatch == "" {
		return
	}
	a.stashMessage = ""
	a.stashIncludeUntracked = false
	a.stashSelection = []repository.File{file}
	a.stashPatch = patchText
	a.stashRemovalPatch = removalPatch
	a.showStashForm = true
}

// stashFormDescription keeps scope explicit before the confirmation dialog.
func (a *app) stashFormDescription() string {
	if a.stashPatch != "" {
		return "Save only the selected lines to restore them later."
	}
	if len(a.stashSelection) > 0 {
		return "Save only the selected file to restore it later."
	}
	return "Save the working tree away to restore it later."
}

// stashFormModal names the stash the working tree is saved as. The form is
// the confirmation: its button saves the changes, and Escape or a press
// outside closes it.
func (a *app) stashFormModal() {
	c := ui.Current()
	if !a.showStashForm || a.confirm != nil {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(480), s.MaxWidth(s.Percent(92)), s.Padding(20), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Stash Changes")).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.14))).Children(func() {
							ui.Icon(stashIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(tr("Stash Changes")).Style(s.FontSize(17), s.FontWeight(s.Bold))
							ui.Text(tr(a.stashFormDescription())).
								Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						})
						iconButton("Close stash form", "Escape", closeIcon, false,
							func() { a.showStashForm = false })
					})
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.stashMessage in a *ui.Signal and pass it
					input := recordedField(ui.TextInput(&a.stashMessage)).
						Label(tr("Stash message")).
						Placeholder(tr("Optional — a timestamped message is used")).
						AutoFocus()
					input.OnSubmit(func() {
						a.beginStashChanges()
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.stashPatch == "" {
						// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.stashIncludeUntracked in a *ui.Signal and pass it
						recordedInput(ui.Checkbox(&a.stashIncludeUntracked, tr("Include untracked")))
					}
					ui.Text(tr("Leave the message empty for a timestamped name.")).
						Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
						// TODO(mygo 1.0): this handler changes a.showStashForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
							a.showStashForm = false
						})
						navPrimaryButton(tr("Stash changes")).Disabled(a.actionBusy).OnClick(func() {
							a.beginStashChanges()
						})
					})
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.showStashForm = false
			}
		})
	})
}

// stashRenameModal asks for the new name of the chosen saved work, as the
// stash form does for a new one.
func (a *app) stashRenameModal() {
	c := ui.Current()
	if !a.showStashRenameForm || a.confirm != nil {
		return
	}
	theme := c.Theme()
	cancel := func() { a.showStashRenameForm = false }
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(480), s.MaxWidth(s.Percent(92)), s.Padding(20), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Rename stash")).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.14))).Children(func() {
							ui.Icon(editIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(tr("Rename stash")).Style(s.FontSize(17), s.FontWeight(s.Bold))
						})
						iconButton("Close rename form", "Escape", closeIcon, false, cancel)
					})
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.stashRename in a *ui.Signal and pass it
					input := recordedField(ui.TextInput(&a.stashRename)).
						Label(tr("New stash name")).AutoFocus()
					ready := !a.actionBusy && strings.TrimSpace(a.stashRename) != ""
					// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
					if input.Submitted() && ready {
						a.beginRenameStash()
					}
					ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
						dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
							cancel()
						})
						navPrimaryButton(tr("Rename")).Disabled(!ready).OnClick(func() {
							a.beginRenameStash()
						})
					})
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				cancel()
			}
		})
	})
}

func (a *app) beginRenameStash() {
	if a.selectedStash < 0 || a.selectedStash >= len(a.snapshot.Stashes) {
		return
	}
	index := a.snapshot.Stashes[a.selectedStash].Index
	name := strings.TrimSpace(a.stashRename)
	a.beginRepositoryActionMessage(trf("Renamed stash to %s", name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireStashSession(session).RenameStash(ctx, index, name)
		}, func() {
			a.stashRename = ""
			a.showStashRenameForm = false
			// A rename keeps the stash's commit, so the details read that
			// follows an action can come back with the old name: read the
			// list again once it has finished.
			a.requestQuietRefresh()
		})
}

// stashKey names the stash a detail read is for. Stashes are numbered from
// the newest, so the number moves when another one is dropped or added; the
// commit hash stays with the saved work.
func stashKey(stash repository.Stash) string {
	if stash.Hash != "" {
		return stash.Hash
	}
	return fmt.Sprintf("index:%d", stash.Index)
}

// resetStashDetails drops what the saved-work pane read, so the next frame
// reads the chosen stash again after an action changed it.
func (a *app) resetStashDetails() {
	a.stashFiles = nil
	a.stashFilesHash = ""
	a.stashFilesLoading = false
	a.stashFilesError = ""
	a.selectedStashFileRow = -1
	a.selectedStashFile = -1
	a.stashDiffHash = ""
	a.stashDiffPath = ""
	a.stashDiffPatch = ""
	a.stashDiffState = nil
	a.stashDiffMedia = nil
	a.stashDiffLoading = false
	a.stashDiffError = ""
}

func (a *app) selectStashFileRow(row int) {
	selectFileTreeRow(a.stashFileRows, row, &a.selectedStashFileRow, &a.selectedStashFile)
	if a.selectedStashFile >= 0 {
		return
	}
	a.stashDiffHash = ""
	a.stashDiffPath = ""
	a.stashDiffPatch = ""
	a.stashDiffState = nil
	a.stashDiffMedia = nil
	a.stashDiffLoading = false
	a.stashDiffError = ""
}

// requestStashDetails lists the files a stash saved, unless the pane already
// holds them. It is asked for while the pane draws, so a read an action
// dropped, or a newer stash replaced, starts again on the next frame.
func (a *app) requestStashDetails(stash repository.Stash) {
	key := stashKey(stash)
	if a.session == nil || a.stashFilesHash == key {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	a.stashFilesHash = key
	a.stashFilesLoading = true
	a.stashFilesError = ""
	a.stashFiles = nil
	a.selectedStashFileRow = -1
	a.selectedStashFile = -1
	a.stashDiffHash = ""
	a.stashDiffPath = ""
	a.stashDiffPatch = ""
	a.stashDiffState = nil
	a.stashDiffMedia = nil
	a.stashDiffLoading = false
	a.stashDiffError = ""

	go func() {
		defer a.recoverBackground()
		files, err := requireStashSession(session).StashFiles(ctx, stash.Index)
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation {
				// An action rewrote the repository: drop the request so the
				// next frame reads the stash again.
				if a.stashFilesHash != key {
					return false
				}
				a.stashFilesHash = ""
				a.stashFilesLoading = false
				return a.workspaceTab == sectionStash
			}
			if a.stashFilesHash != key {
				return false
			}
			a.stashFilesLoading = false
			if err != nil {
				a.stashFilesError = safeError(err)
				return a.workspaceTab == sectionStash
			}
			a.stashFiles = files
			if len(files) == 0 {
				a.selectedStashFileRow = -1
				a.selectedStashFile = -1
				return a.workspaceTab == sectionStash
			}
			a.selectedStashFile = 0
			return a.workspaceTab == sectionStash
		})
	}()
}

// requestStashFileDiff reads the diff of the file chosen in a stash, unless
// it is already the one the pane shows.
func (a *app) requestStashFileDiff(stash repository.Stash, file repository.CommitFile) {
	key := stashKey(stash)
	if a.session == nil || (a.stashDiffHash == key && a.stashDiffPath == file.Path &&
		a.stashDiffOptions == a.diffOptions) {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	a.stashDiffHash = key
	a.stashDiffPath = file.Path
	a.stashDiffOptions = a.diffOptions
	a.stashDiffLoading = true
	a.stashDiffError = ""
	a.stashDiffPatch = ""
	a.stashDiffState = nil
	a.stashDiffMedia = nil

	layout, wrap := a.diffLayout(), a.diffWrap
	options := a.diffOptions
	go func() {
		defer a.recoverBackground()
		diff, err := requireStashSession(session).StashFileDiff(ctx, stash.Index, file, options)
		var state *editor.DiffState
		var media *mediaReview
		if err == nil {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, options)
			if err == nil && state == nil && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{
					Source: repository.MediaStash, StashIndex: stash.Index, CommitFile: file,
				})
			}
		}
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation {
				if a.stashDiffHash != key || a.stashDiffPath != file.Path ||
					a.stashDiffOptions != options {
					return false
				}
				a.stashDiffHash = ""
				a.stashDiffPath = ""
				a.stashDiffPatch = ""
				a.stashDiffLoading = false
				return a.workspaceTab == sectionStash
			}
			if a.stashDiffHash != key || a.stashDiffPath != file.Path ||
				a.stashDiffOptions != options {
				return false
			}
			a.stashDiffLoading = false
			if err != nil {
				a.stashDiffError = safeError(err)
				return a.workspaceTab == sectionStash
			}
			a.stashDiffPatch = diff.Patch
			a.stashDiffState = state
			a.stashDiffMedia = media
			return a.workspaceTab == sectionStash
		})
	}()
}

func (a *app) confirmStashMutation(pop bool) {
	if a.selectedStash < 0 || a.selectedStash >= len(a.snapshot.Stashes) {
		return
	}
	a.confirmStashMutationFor(a.snapshot.Stashes[a.selectedStash], pop)
}

// confirmStashMutationFor previews a pop or drop of stash before running it.
func (a *app) confirmStashMutationFor(stash repository.Stash, pop bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	title := "Drop Stash"
	message := trf("Drop %s?", stash.Name)
	detail := "The saved changes will be removed. This operation cannot be undone from the app."
	button := "Drop"
	if pop {
		title = "Pop Stash"
		message = trf("Apply and remove %s?", stash.Name)
		detail = "The changes will be applied to the working tree and removed from the stash list."
		button = "Pop"
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      message,
		detail:       detail,
		confirmLabel: button,
		destructive:  true,
		run: func() {
			message := trf("Dropped %s", stash.Name)
			if pop {
				message = trf("Popped %s", stash.Name)
			}
			a.beginRepositoryActionMessage(message, "",
				func(ctx context.Context, session repository.Session) error {
					if pop {
						return requireStashSession(session).ApplyStash(ctx, stash.Index, true)
					}
					return requireStashSession(session).DropStash(ctx, stash.Index)
				}, nil)
		},
	})
}

func (a *app) applyStash(stash repository.Stash) {
	a.confirmAttention("Apply", stash.Name, "This applies saved changes to the working tree and may cause conflicts. Applying one stash file can replace its current working-tree contents.", func() {
		a.beginRepositoryActionMessage(trf("Applied %s", stash.Name), "",
			func(ctx context.Context, session repository.Session) error {
				return requireStashSession(session).ApplyStash(ctx, stash.Index, false)
			}, nil)
	})
}

// applyStashFile writes one saved file's version into the working tree,
// leaving the saved work itself in the stash.
func (a *app) applyStashFile(stash repository.Stash, file repository.CommitFile) {
	a.confirmAttention("Apply", file.Path+"\n"+stash.Name, "This applies saved changes to the working tree and may cause conflicts. Applying one stash file can replace its current working-tree contents.", func() {
		a.beginRepositoryActionMessage(trf("Applied %s", file.Path), file.Path,
			func(ctx context.Context, session repository.Session) error {
				return requireStashSession(session).ApplyStashFile(ctx, stash.Index, file)
			}, nil)
	})
}

// confirmDiscardStashFile asks before rewriting the saved work without one
// file's change: what the stash held is gone for good once dropped.
func (a *app) confirmDiscardStashFile(stash repository.Stash, file repository.CommitFile) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Discard Saved File",
		message:      trf("Discard %s from %s?", file.Path, stash.Name),
		detail:       "The file's change will be removed from the saved work. This operation cannot be undone.",
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Discarded %s from %s", file.Path, stash.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return requireStashSession(session).DiscardStashFile(ctx, stash.Index, file, stash.Name)
				}, nil)
		},
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// stashFileMenu is the right-click menu of one saved file: the row's own
// apply and drop in front of the actions any changed file carries. Applying
// runs at once; discarding rewrites the saved work without the file, so it
// joins every discard path in asking first.
func (a *app) stashFileMenu(m *ui.Menu, stash repository.Stash, file repository.CommitFile, services ui.Services) {
	m.Item(tr("Apply this file")).Shortcut(a.menuKey("Historical files", 0, ui.KeySpace)).Disabled(a.actionBusy).OnClick(func() {
		a.applyStashFile(stash, file)
	})
	m.Item(tr("Discard this file")).Shortcut(a.menuKey("Historical files", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(func() {
		a.confirmDiscardStashFile(stash, file)
	})
	m.Separator()
	a.commitFileMenu(m, nil, file, services)
}

func (a *app) visibleStashes() []int {
	rows := filteredSourceRows(len(a.snapshot.Stashes), a.stashFilter, func(source int) string {
		stash := a.snapshot.Stashes[source]
		return strings.Join([]string{stash.Name, stash.Hash, stash.Recency,
			fmt.Sprintf("stash@{%d}", stash.Index)}, "\x00")
	})
	if !a.stashFilterState.applied.active() {
		return rows
	}
	return slicesKeep(rows, func(source int) bool {
		return stashPasses(a.snapshot.Stashes[source], a.stashFilterState.applied)
	})
}

func (a *app) stashAt(row int) (repository.Stash, bool) {
	return sourceRow(a.visibleStashes(), a.snapshot.Stashes, row)
}

func (a *app) selectStashRow(row int) {
	selectFilteredRow(a.visibleStashes(), row, &a.selectedStashRow, &a.selectedStash)
	a.resetStashDetails()
	a.showStashRenameForm = false
}

func (a *app) syncStashRow() {
	syncFilteredRow(a.visibleStashes(), &a.selectedStashRow, &a.selectedStash)
}

// stashRowMenu is the right-click menu for a saved-work row.
func (a *app) stashRowMenu(m *ui.Menu, row ui.ListRow) {
	stash, ok := a.stashAt(row.Index)
	if !ok {
		return
	}
	m.Item(tr("Apply to working tree")).Shortcut(a.menuKey("Stash", 0, ui.KeySpace)).Disabled(a.actionBusy).OnClick(func() {
		a.selectStashRow(row.Index)
		a.applyStash(stash)
	})
	m.Item(tr("Pop (apply and drop)")).Shortcut(a.menuKey("Stash", 0, ui.KeyG)).Disabled(a.actionBusy).OnClick(func() {
		a.selectStashRow(row.Index)
		a.confirmStashMutationFor(stash, true)
	})
	m.Item(tr("Download patch")).Disabled(a.session == nil).OnClick(func() {
		a.downloadStashPatch(stash)
	})
	m.Separator()
	// TODO(mygo 1.0): this handler changes a.stashRename, a.showStashRenameForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(tr("Rename")).Disabled(a.actionBusy).OnClick(func() {
		a.selectStashRow(row.Index)
		a.stashRename = stash.Name
		a.showStashRenameForm = true
	})
	m.Item(tr("Drop")).Shortcut(a.menuKey("Stash", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(func() {
		a.selectStashRow(row.Index)
		a.confirmStashMutationFor(stash, false)
	})
}

func (a *app) stashView() {
	c := ui.Current()
	theme := c.Theme()
	if a.pendingStashSelect != "" && a.selectStashNamed(a.pendingStashSelect) {
		a.pendingStashSelect = ""
	}
	ui.Column().Style(s.Grow(1), s.Gap(0)).Children(func() {
		a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionStash],
			"Expand list pane", func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).
					Role(ui.RoleRegion).Label(tr("Saved work")).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
						ui.Icon(stashIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
						ui.Text(tr("Saved work")).Style(s.FontWeight(s.Bold), s.Grow(1))
						listRefreshButton(a.repositoryRefresh("Refresh stashes", "Read the stashes again (F5)"))
						rowIconButton("Recovery & checkpoints", "Recovery & checkpoints", softResetIcon, func() {
							a.showRecoveryModal = true
						})
						rowIconButton("Stash changes", "Save the working tree away",
							stashIcon, a.openStashForm)
						a.listFilterButton(&a.stashFilterState, a.stashFilterSpec())
						paneCollapseButton(&a.workspacePaneCollapsed[sectionStash], "Collapse list pane")
					})
					a.listFilterChip(&a.stashFilterState, a.stashFilterSpec())
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(a.snapshot.Stashes) == 0 {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Text(tr("No stashes")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					visible := a.visibleStashes()
					listSearchField(&a.sectionSearch[sectionStash], &a.stashFilter,
						"Search saved work", "Filter by message, hash, or stash name",
						len(visible), len(a.snapshot.Stashes), func() { a.selectStashRow(0) })
					visible = a.visibleStashes()
					if len(visible) == 0 {
						listSearchEmpty("No stashes match this search")
						return
					}
					// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
					list := a.keyboardList(&a.stashList, len(visible)).Style(s.Grow(1)).Rows(func(row ui.ListRow) {
						stash, _ := sourceRow(visible, a.snapshot.Stashes, row.Index)
						commit := stashCommit(stash)
						// The row is a History commit row: avatar, subject, then the hash, author
						// and age. Its actions show on the pointer's row, or the chosen one, so the
						// subject keeps its room at rest.
						element := ui.Row(row.Context).Style(s.Gap(8), s.Align(s.Center), s.Padding(6, 8+scrollbarGutter(theme), 6, 8))
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						reveal := element.Hovered() || row.Selected()
						element.Children(func() {
							a.authorAvatar(row.Context, commit, 18)
							ui.Column(row.Context).Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text(row.Context, stash.Name).Style(s.SingleLine(true)).Tooltip(stash.Name)
								ui.Row(row.Context).Style(s.Gap(8), s.MinWidth(0)).Children(func() {
									ui.Text(row.Context, fmt.Sprintf("stash@{%d}", stash.Index)).
										Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true), s.MinWidth(0))
									// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
									if stash.AuthorName != "" {
										ui.Text(row.Context, stash.AuthorName).
											Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true), s.MinWidth(0)).Tooltip(stash.AuthorName)
									}
									// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
									if rel := relTime(stash.UnixTimestamp); rel != "" {
										ui.Text(row.Context, rel).Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true), s.MinWidth(0)).Tooltip(rel)
									} else if stash.Recency != "" {
										ui.Text(row.Context, stash.Recency).Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true), s.MinWidth(0))
									}
								})
							})
							if reveal {
								rowIconButton(row.Context, "Apply "+stash.Name, "Apply this saved work to the working tree", cherryPickIcon, func() {
									a.selectStashRow(row.Index)
									a.applyStash(stash)
								})
								rowIconButton(row.Context, "Discard "+stash.Name, "Discard this saved work", undoIcon, func() {
									a.selectStashRow(row.Index)
									a.confirmStashMutationFor(stash, false)
								})
							}
						}).ObserveInput(a.rightClickChooses(func() {
							if a.selectedStashRow != row.Index {
								a.selectStashRow(row.Index)
							}
						})).PopoverMenu(func(m *ui.Menu) { a.stashRowMenu(m, row) })
					})
					if a.keyboardListChanged(&a.stashList, list) {
						a.selectStashRow(a.selectedStashRow)
					}
					normalizeFilteredRow(visible, &a.selectedStashRow, &a.selectedStash)
				})
			}, func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(10), s.Padding(16))).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.selectedStash < 0 || a.selectedStash >= len(a.snapshot.Stashes) {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Text(tr("Select saved work")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					stash := a.snapshot.Stashes[a.selectedStash]
					commit := stashCommit(stash)
					// The saved work is a commit, so it reads as one: the same title, hash,
					// author, message, and files with their diff.
					a.commitDetailBody(&commit, "Select saved work", func(_ repository.Commit) {
						iconButton("Rename", "Rename this saved work", editIcon, a.actionBusy, func() {
							a.showStashRenameForm = true
							a.stashRename = stash.Name
						})
						iconButton("Apply", "Apply this saved work and keep it", cherryPickIcon, a.actionBusy, func() {
							a.applyStash(stash)
						})
						iconButton("Pop", "Apply this saved work and remove it", arrowUpIcon, a.actionBusy, func() {
							a.confirmStashMutation(true)
						})
						iconButton("Drop", "Discard this saved work", undoIcon, a.actionBusy, func() {
							a.confirmStashMutation(false)
						})
					}, a.stashDetailViewState())
				})
			})
	})
}

// stashCommit presents saved work as the commit Git stores it as, so it can be
// drawn with the commit rows and details History uses.
func stashCommit(stash repository.Stash) repository.Commit {
	short := stash.Hash
	if len(short) > 8 {
		short = short[:8]
	}
	return repository.Commit{
		Hash:          stash.Hash,
		ShortHash:     short,
		Subject:       stash.Name,
		AuthorName:    stash.AuthorName,
		AuthorEmail:   stash.AuthorEmail,
		UnixTimestamp: stash.UnixTimestamp,
	}
}

func (a *app) stashByHash(hash string) (repository.Stash, bool) {
	for _, stash := range a.snapshot.Stashes {
		if stash.Hash == hash {
			return stash, true
		}
	}
	return repository.Stash{}, false
}

// stashDetailViewState binds the shared commit detail to the Stash page's own
// selection, reads and pane sizes, apart from History's.
func (a *app) stashDetailViewState() commitDetailViewState {
	// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	return commitDetailViewState{
		scope:   fileTreeStashScope,
		message: &a.stashDetailMessage,
		requestMessage: func(commit repository.Commit) {
			a.requestCommitMessage(&a.stashDetailMessage, commit, func() bool { return a.workspaceTab == sectionStash })
		},
		filesHash: &a.stashFilesHash, filesLoading: &a.stashFilesLoading, filesError: &a.stashFilesError,
		files: &a.stashFiles, fileRows: &a.stashFileRows, fileList: &a.stashFileList,
		selectedFileRow: &a.selectedStashFileRow, selectedFile: &a.selectedStashFile,
		filesHeight: &a.stashFilesHeight, filesWidth: &a.stashFilesWidth, filesCollapsed: &a.stashFilesCollapsed,
		diffLoading: &a.stashDiffLoading, diffError: &a.stashDiffError, diffPath: &a.stashDiffPath,
		diffState: &a.stashDiffState, diffMedia: &a.stashDiffMedia,
		requestDetails: func(commit repository.Commit) {
			if stash, ok := a.stashByHash(commit.Hash); ok {
				a.requestStashDetails(stash)
			}
		},
		requestDiff: func(commit repository.Commit, file repository.CommitFile) {
			if stash, ok := a.stashByHash(commit.Hash); ok {
				a.requestStashFileDiff(stash, file)
			}
		},
		selectFileRow: a.selectStashFileRow,
		// Saved files keep their own apply and discard, which the shared file
		// list would otherwise leave out.
		fileMenu: func(m *ui.Menu, commit repository.Commit, file repository.CommitFile, services ui.Services) {
			if stash, ok := a.stashByHash(commit.Hash); ok {
				a.stashFileMenu(m, stash, file, services)
			}
		},
		fileActions: func(commit repository.Commit, file repository.CommitFile) {
			stash, ok := a.stashByHash(commit.Hash)
			if !ok {
				return
			}
			rowIconButton("Apply "+file.Path, "Apply this file", cherryPickIcon, func() { a.applyStashFile(stash, file) })
			rowIconButton("Discard "+file.Path, "Discard this file", undoIcon, func() { a.confirmDiscardStashFile(stash, file) })
		},
	}
}

type stashPatchSession interface {
	StashDiffPatch(context.Context, int) (string, error)
}

// downloadStashPatch saves everything one stash saved, named after the stash.
func (a *app) downloadStashPatch(stash repository.Stash) {
	reader, ok := a.session.(stashPatchSession)
	if !ok {
		a.notify("error", "Could not save the patch", tr("this repository cannot export patches"))
		return
	}
	a.downloadWholePatch(stash.Name, func(ctx context.Context) (string, error) {
		return reader.StashDiffPatch(ctx, stash.Index)
	})
}

// downloadWholePatch asks where to save first, so cancelling costs nothing, then
// reads the patch and stores it as a .patch file named after title. Both steps
// run off the UI goroutine.
func (a *app) downloadWholePatch(title string, read func(context.Context) (string, error)) {
	name := sanitizeOverviewFileName(title)
	if name == "" {
		name = "changes"
	}
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Save patch"),
		DefaultPath: a.patchDialogDefaultPath(name + ".patch"),
		ButtonLabel: tr("Save"),
		Filters:     []mygo.FileFilter{{Name: tr("Patch files"), Extensions: []string{"patch", "diff"}}},
	}
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		target, err := chooseSavePath(opts)
		if err != nil {
			a.update(func() { a.notify("error", "Could not save the patch", safeError(err)) })
			return
		}
		if target == "" {
			return
		}
		patch, err := read(ctx)
		if err == nil {
			err = os.WriteFile(target, []byte(patch), 0o644)
		}
		a.update(func() {
			if err != nil {
				a.notify("error", "Could not save the patch", safeError(err))
				return
			}
			a.notifySaved("Saved the patch", target)
		})
	}()
}

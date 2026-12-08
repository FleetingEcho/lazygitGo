package app

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Changes page can check several files and act on them together. Checking
// is only a set of paths: nothing is read from Git and no row is rebuilt for
// it, and the files are looked up in the snapshot when an action runs, so a
// path that has since gone is simply skipped.

// cancelChangeSelection leaves the mode and forgets every checked file.
func (a *app) cancelChangeSelection() {
	a.changeSelectionMode = false
	a.changeSelection = nil
}

// selectedChangeFiles are the checked files that still have changes, in the
// order the snapshot lists them.
func (a *app) selectedChangeFiles() []repository.File {
	if !a.changeSelectionMode || len(a.changeSelection) == 0 {
		return nil
	}
	var files []repository.File
	for _, file := range a.snapshot.Files {
		if a.changeSelection[file.Path] {
			files = append(files, file)
		}
	}
	return files
}

// changeSelectionCheckbox is the check at the start of a file row while the
// mode is on.
func (a *app) changeSelectionCheckbox(path string) {
	c := ui.Current()
	if !a.changeSelectionMode {
		return
	}
	checked := a.changeSelection[path]
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key("pick:" + path)
	// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep checked in a *ui.Signal and pass it
	recordedInput(ui.Checkbox(&checked, "")).Label(tr("Select file for batch actions")).Disabled(a.actionBusy).OnClick(func() {
		a.toggleChangeForBatch(path)
	})
}

// toggleChangeForBatch checks or unchecks one file of the batch.
func (a *app) toggleChangeForBatch(path string) {
	if a.changeSelection == nil {
		a.changeSelection = map[string]bool{}
	}
	a.changeSelection[path] = !a.changeSelection[path]
}

// changeSelectionControls are the header's button that turns the mode on and,
// while it is on, the count and the menu of actions.
func (a *app) changeSelectionControls(roomy bool) {
	button := navButton("").Style(style.Padding(3, 5))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr("Select multiple files")).Tooltip(tr("Show or hide file selection checkboxes")).Disabled(a.actionBusy).Clicked()
	button.Children(func() {
		// While the mode is on, the button leaves it: an X says so.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.changeSelectionMode {
			ui.Icon(closeIcon).Style(style.FontSize(13), style.TextColor(style.Palette.Accent))
			return
		}
		ui.Icon(selectCommitsIcon).Style(style.FontSize(13))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if a.changeSelectionMode {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.Accent.Alpha(0.14))
	} else if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.SurfaceHover)
	}
	if clicked {
		if a.changeSelectionMode {
			a.cancelChangeSelection()
		} else {
			a.changeSelectionMode = true
		}
	}
	if !a.changeSelectionMode {
		return
	}
	selected := a.selectedChangeFiles()
	if roomy {
		ui.Text(trf("%d selected", len(selected))).Style(style.SingleLine(true), style.TextColor(style.Palette.TextMuted))
	}
	batch := compactTextButton(navButton(tr("Batch actions")))
	if !roomy {
		batch.Tooltip(trf("%d selected", len(selected)))
	}
	batch.PopoverMenuButton(func(m *ui.Menu) { a.changeBatchMenu(m) })
	batch.Disabled(a.actionBusy || len(selected) == 0)
}

func (a *app) changeBatchMenu(m *ui.Menu) {
	selected := a.selectedChangeFiles()
	if len(selected) == 0 {
		return
	}
	var stageable, unstageable, ignorable bool
	for _, file := range selected {
		stageable = stageable || file.Unstaged || !file.Tracked
		unstageable = unstageable || file.Staged
		ignorable = ignorable || (!file.Tracked && !file.Staged)
	}
	m.Item(tr("Stage selected files")).Disabled(a.actionBusy || !stageable).OnClick(func() {
		a.beginBatchStage(selected, true)
	})
	m.Item(tr("Unstage selected files")).Disabled(a.actionBusy || !unstageable).OnClick(func() {
		a.beginBatchStage(selected, false)
	})
	m.Separator()
	m.Item(tr("Stash selected files")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmBatchStash(selected)
	})
	m.Item(tr("Discard selected files")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmBatchDiscard(selected)
	})
	m.Separator()
	m.Item(tr("Add selected files to .gitignore")).Disabled(a.actionBusy || !ignorable).OnClick(func() {
		a.beginBatchIgnore(selected, false)
	})
	m.Item(tr("Add selected files to .git/info/exclude")).Disabled(a.actionBusy || !ignorable).OnClick(func() {
		a.beginBatchIgnore(selected, true)
	})
}

func (a *app) beginBatchStage(files []repository.File, stage bool) {
	if a.actionBusy || a.session == nil || len(files) == 0 {
		return
	}
	message := tr("Unstaged the selected files")
	if stage {
		message = tr("Staged the selected files")
	}
	a.beginRepositoryActionMessage(message, "", func(ctx context.Context, s repository.Session) error {
		if stage {
			return requireChangesSession(s).StageFiles(ctx, files)
		}
		return requireChangesSession(s).UnstageFiles(ctx, files)
	}, a.cancelChangeSelection)
}

func (a *app) confirmBatchStash(files []repository.File) {
	if a.actionBusy || a.session == nil || len(files) == 0 {
		return
	}
	message := a.defaultStashMessage()
	a.confirmAttention("Stash", message, "Only the selected files are saved and removed. Other changed files stay exactly as they are.", func() {
		a.beginRepositoryActionMessage(trf("Stashed %d files", len(files)), "", func(ctx context.Context, s repository.Session) error {
			return requireStashSession(s).StashSelectedFiles(ctx, message, files, true)
		}, a.cancelChangeSelection)
	})
}

func (a *app) confirmBatchDiscard(files []repository.File) {
	if a.actionBusy || a.session == nil || len(files) == 0 {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Discard Changes",
		message:      trf("Discard all changes to %d selected files?", len(files)),
		detail:       discardDetail("One recovery copy is kept for 7 days in Saved work. The current changes will be removed.", "No recovery copy is kept because the Safety Journal is off. The current changes will be removed and cannot be restored."),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Discarded changes to %d files", len(files)), "", func(ctx context.Context, s repository.Session) error {
				return requireChangesSession(s).DiscardFiles(ctx, files)
			}, func() {
				a.syncDiscardedCodeFiles(files)
				a.cancelChangeSelection()
			})
		},
	})
}

func (a *app) beginBatchIgnore(files []repository.File, local bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	var targets []repository.File
	for _, file := range files {
		if !file.Tracked && !file.Staged {
			targets = append(targets, file)
		}
	}
	if len(targets) == 0 {
		return
	}
	message := trf("Added %d files to .gitignore", len(targets))
	if local {
		message = trf("Added %d files to .git/info/exclude", len(targets))
	}
	a.beginRepositoryActionMessage(message, "", func(ctx context.Context, s repository.Session) error {
		changes := requireChangesSession(s)
		var failed []string
		for _, file := range targets {
			var err error
			if local {
				err = changes.ExcludeFile(ctx, file)
			} else {
				err = changes.IgnoreFile(ctx, file)
			}
			if err != nil {
				failed = append(failed, file.Path+": "+err.Error())
			}
		}
		if len(failed) > 0 {
			return &batchIgnoreError{lines: failed}
		}
		return nil
	}, a.cancelChangeSelection)
}

type batchIgnoreError struct{ lines []string }

func (e *batchIgnoreError) Error() string { return strings.Join(e.lines, "; ") }

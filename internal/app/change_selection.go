package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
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
	ui.Show(live(func() bool { return a.changeSelectionMode }), func() {
		checked := bindFunc(func() bool { return a.changeSelection[path] }, func(value bool) {
			if a.changeSelection[path] != value {
				a.toggleChangeForBatch(path)
			}
		})
		recordedInput(ui.Checkbox(checked, "")).Label(tr("Select file for batch actions")).
			Disabled(live(func() bool { return a.actionBusy }))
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
	on := live(func() bool { return a.changeSelectionMode })
	navButton("").Label(tr("Select multiple files")).Tooltip(tr("Show or hide file selection checkboxes")).Checked(on).
		Disabled(live(func() bool { return a.actionBusy })).Style(s.Padding(3, 5),
		s.Checked(s.Background(s.Palette.Accent.Alpha(0.14))), s.Hover(s.Background(s.Palette.SurfaceHover))).
		OnClick(handler(func() {
			if a.changeSelectionMode {
				a.cancelChangeSelection()
			} else {
				a.changeSelectionMode = true
			}
		})).Children(func() {
		ui.Icon(func() *ui.SVG {
			if on() {
				return closeIcon
			}
			return selectCommitsIcon
		}).Style(s.FontSize(13))
	})
	ui.Show(on, func() {
		count := func() int { return len(a.selectedChangeFiles()) }
		label := live(func() string { return trf("%d selected", count()) })
		if roomy {
			ui.Text(label).Style(s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
		}
		batch := compactTextButton(navButton(tr("Batch actions")))
		if !roomy {
			batch.Tooltip(label)
		}
		batch.Disabled(live(func() bool { return a.actionBusy || count() == 0 })).PopoverMenuButton(a.changeBatchMenu)
		keepStopArrows(batch)
	})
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
	m.Item(tr("Stage selected files")).Disabled(a.actionBusy || !stageable).OnClick(handler(func() {
		a.beginBatchStage(selected, true)
	}))
	m.Item(tr("Unstage selected files")).Disabled(a.actionBusy || !unstageable).OnClick(handler(func() {
		a.beginBatchStage(selected, false)
	}))
	m.Separator()
	m.Item(tr("Stash selected files")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmBatchStash(selected)
	}))
	m.Item(tr("Discard selected files")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmBatchDiscard(selected)
	}))
	m.Separator()
	m.Item(tr("Add selected files to .gitignore")).Disabled(a.actionBusy || !ignorable).OnClick(handler(func() {
		a.beginBatchIgnore(selected, false)
	}))
	m.Item(tr("Add selected files to .git/info/exclude")).Disabled(a.actionBusy || !ignorable).OnClick(handler(func() {
		a.beginBatchIgnore(selected, true)
	}))
}

func (a *app) beginBatchStage(files []repository.File, stage bool) {
	if a.actionBusy || a.session == nil || len(files) == 0 {
		return
	}
	if stage {
		a.beforeStaging(files, func() { a.stageBatch(files, true) })
		return
	}
	a.stageBatch(files, false)
}

func (a *app) stageBatch(files []repository.File, stage bool) {
	if a.actionBusy || a.session == nil {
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
		detail:       a.discardWarning(files, discardDetail("One recovery copy is kept for 7 days in Saved work. The current changes will be removed.", "No recovery copy is kept because the Safety Journal is off. The current changes will be removed and cannot be restored.")),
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

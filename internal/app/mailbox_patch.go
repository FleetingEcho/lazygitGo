package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// openExportPatchForm prepares one mailbox patch per selected commit. It
// writes normal files to a local folder rather than inventing a second patch
// transport for SSH workspaces.
func (a *app) openExportPatchForm(commits []repository.Commit) {
	if a.actionBusy || a.session == nil || len(commits) == 0 {
		return
	}
	if a.location.IsRemote() {
		a.notify("warning", tr("Export to a local folder"), tr("Mailbox patch export is available for local repositories; SSH workspaces can apply patches."))
		return
	}
	a.exportPatchCommits = append([]repository.Commit(nil), commits...)
	a.exportPatchDir = filepath.Join(a.snapshot.Root, "patches")
	a.showExportPatchForm = true
}

func (a *app) chooseExportPatchFolder() {
	options := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Choose patch export folder"),
		DefaultPath: a.exportPatchDir,
		Directory:   true,
		ButtonLabel: tr("Choose"),
	}
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		a.update(func() {
			if err != nil || len(paths) == 0 || !a.showExportPatchForm {
				return
			}
			a.exportPatchDir = paths[0]
		})
	}()
}

func (a *app) beginExportPatches() {
	directory := strings.TrimSpace(a.exportPatchDir)
	commits := append([]repository.Commit(nil), a.exportPatchCommits...)
	if directory == "" || a.actionBusy || a.session == nil {
		return
	}
	a.showExportPatchForm = false
	var paths []string
	// The success callback reports the count and where the files went, so the
	// action's own generic message would only stack a second toast on top.
	a.beginRepositoryActionMessage("", "",
		func(ctx context.Context, session repository.Session) error {
			var err error
			paths, err = requireHistorySession(session).ExportPatches(ctx, commits, directory)
			return err
		}, func() {
			if len(paths) > 0 {
				a.notifySaved(trf("Exported %d patch%s", len(paths), pluralS(len(paths))), paths[0])
			}
			a.exportPatchCommits = nil
		})
}

func (a *app) exportPatchFormModal() {
	c := ui.Current()
	if !a.showExportPatchForm {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(580), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Export patches")).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(downloadIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr("Export mailbox patches")).Style(s.FontSize(17), s.FontWeight(s.Bold))
						ui.Text(trf("%d commit%s, oldest first", len(a.exportPatchCommits), pluralS(len(a.exportPatchCommits)))).
							Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					})
					iconButton("Close patch export", "Escape", closeIcon, false,
						func() { a.showExportPatchForm = false })
				})
				ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.exportPatchDir in a *ui.Signal and pass it
					recordedField(ui.TextInput(&a.exportPatchDir)).Label(tr("Target folder")).
						Placeholder(tr("Local output folder")).Style(s.Grow(1))
					navButton(tr("Browse")).OnClick(func() {
						a.chooseExportPatchFolder()
					})
				})
				ui.Text(tr("Creates a format-patch .patch file per commit and leaves existing files untouched.")).
					Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					// TODO(mygo 1.0): this handler changes a.showExportPatchForm, a.exportPatchCommits, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					dialogSecondaryButton(tr("Cancel")).OnClick(func() {
						a.showExportPatchForm = false
						a.exportPatchCommits = nil
					})
					navPrimaryButton(tr("Export patches")).Disabled(a.actionBusy || strings.TrimSpace(a.exportPatchDir) == "").OnClick(func() {
						a.beginExportPatches()
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.showExportPatchForm = false
			}
		})
	})
}

// beginMailboxPatchImport picks a mailbox-format series produced by tools
// such as git format-patch. Plain one-file diffs without mail headers belong
// to the existing .patch/.diff preview workflow.
func (a *app) beginMailboxPatchImport() {
	if a.actionBusy || a.session == nil {
		return
	}
	options := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Apply mailbox patch"),
		DefaultPath: a.patchDialogDefaultPath(""),
		ButtonLabel: tr("Apply"),
		Filters: []mygo.FileFilter{
			{Name: tr("Mailbox patches"), Extensions: []string{"patch", "mbox"}},
		},
	}
	go func() {
		defer a.recoverBackground()
		paths, err := choosePatchPath(options)
		if err != nil || len(paths) == 0 {
			a.update(func() {
				if err != nil {
					a.notifyError(err)
				}
			})
			return
		}
		content, err := os.ReadFile(paths[0])
		name := filepath.Base(paths[0])
		a.update(func() {
			if err != nil {
				a.notifyError(err)
				return
			}
			a.confirmMailboxPatchImport(name, content)
		})
	}()
}

func (a *app) confirmMailboxPatchImport(name string, content []byte) {
	if a.actionBusy || a.session == nil || len(content) == 0 {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Apply Mailbox Patch",
		message:      trf("Apply %s to the current branch?", name),
		detail:       tr("Creates commits with original authors and messages, like git am --3way. A three-way fallback handles context drift; conflicts can be resolved and continued."),
		confirmLabel: "Apply patch",
		run: func() {
			a.beginRepositoryActionMessage(trf("Applied %s", name), "",
				func(ctx context.Context, session repository.Session) error {
					return requireHistorySession(session).AmPatch(ctx, name, content)
				}, nil)
		},
	})
}

// mailboxPatchToolbarButton exposes mailbox import from Changes, next to
// the ordinary .patch/.diff workflow.
func (a *app) mailboxPatchToolbarButton() {
	flatIconButton("Apply mailbox patch", "Apply mailbox patches with a three-way fallback", patchImportIcon, 15, 5,
		a.actionBusy, a.beginMailboxPatchImport)
}

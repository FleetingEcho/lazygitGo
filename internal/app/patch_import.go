package app

import (
	"context"
	"os"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// choosePatchPath is the native, single-file patch picker. Keeping the dialog
// behind a variable lets tests answer it without driving the desktop.
var choosePatchPath = func(opts mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(opts)
}

// beginPatchImport picks and validates a patch away from the UI goroutine.
// Validation is read-only; only beginPatchApply is allowed to change Git.
func (a *app) beginPatchImport() {
	if a.actionBusy || a.session == nil {
		return
	}
	a.patchPreviewToken++
	token := a.patchPreviewToken
	generation := a.generation
	remote := a.location.IsRemote()
	session := a.session
	ctx := a.repositoryWork.Context()
	parent := a.window
	options := mygo.OpenDialogOptions{
		Parent:      parent,
		Title:       tr("Open patch"),
		DefaultPath: a.patchDialogDefaultPath(""),
		ButtonLabel: tr("Preview patch"),
		Filters: []mygo.FileFilter{
			{Name: tr("Patch files"), Extensions: []string{"patch", "diff"}},
		},
	}
	a.patchPreviewOpen = true
	a.patchPreviewLoading = true
	a.patchPreview = nil
	a.patchPreviewError = ""

	go func() {
		defer a.recoverBackground()
		paths, err := choosePatchPath(options)
		if err != nil || len(paths) == 0 {
			a.update(func() {
				if token != a.patchPreviewToken || generation != a.generation {
					return
				}
				a.patchPreviewLoading = false
				if err != nil {
					a.patchPreviewError = safeError(err)
					return
				}
				a.closePatchPreview()
			})
			return
		}

		var preview repository.PatchPreview
		var previewErr error
		if remote {
			var data []byte
			data, previewErr = os.ReadFile(paths[0])
			if previewErr == nil {
				preview, previewErr = requireChangesSession(session).PreviewPatchText(ctx, string(data))
			}
		} else {
			preview, previewErr = requireChangesSession(session).PreviewPatch(ctx, paths[0])
		}
		a.update(func() {
			if token != a.patchPreviewToken || generation != a.generation {
				return
			}
			a.patchPreviewLoading = false
			if previewErr != nil {
				a.patchPreviewError = safeError(previewErr)
				return
			}
			a.patchPreview = &preview
		})
	}()
}

// closePatchPreview discards only the in-memory preview. The picked file is
// external input and is never removed or rewritten by this workflow.
func (a *app) closePatchPreview() {
	a.patchPreviewToken++
	a.patchPreviewOpen = false
	a.patchPreviewLoading = false
	a.patchPreview = nil
	a.patchPreviewError = ""
}

func (a *app) discardPatchPreview() {
	// Do not let Escape race an Apply click in the following rebuild. Closing
	// during Apply is harmless to Git, but keeping the dialog makes its busy
	// state and eventual result unambiguous.
	if a.actionBusy {
		return
	}
	a.closePatchPreview()
}

// beginPatchApply passes back the exact preview, including its private Git
// validation token. The repository checks the file and worktree again before
// applying anything, so repository changes while this dialog is open stop it.
func (a *app) beginPatchApply() {
	if a.actionBusy || a.session == nil || a.patchPreview == nil || !a.patchPreview.Clean {
		return
	}
	preview := *a.patchPreview
	a.beginRepositoryActionMessage(tr("Applied patch to the working tree"), "",
		func(ctx context.Context, session repository.Session) error {
			return requireChangesSession(session).ApplyPatch(ctx, preview)
		}, a.closePatchPreview)
}

func patchFileLabel(file repository.PatchFile) string {
	if file.OldPath != "" && file.OldPath != file.Path {
		return file.OldPath + " → " + file.Path
	}
	return file.Path
}

// patchPreviewModal gives the user the complete decision before mutation:
// affected files, diagnostics and patch text in a scrollable body, with only
// safe dismissal available when Git reports a conflict or an invalid patch.
func (a *app) patchPreviewModal() {
	c := ui.Current()
	if !a.patchPreviewOpen {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("patch-preview-modal")
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(880), s.Height(680), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Apply Patch/Diff")).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.14))).Children(func() {
							ui.Icon(patchImportIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(tr("Apply Patch/Diff")).Style(s.FontSize(18), s.FontWeight(s.Bold))
							ui.Text(tr("Review every change before applying it to the working tree.")).
								Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						})
						iconButton("Close patch preview", "Escape", closeIcon, a.actionBusy, a.discardPatchPreview)
					})
					ui.Divider()
					ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Label(tr("Patch preview")).Children(func() {
						a.patchPreviewBody()
					})
					ui.Divider()
					a.patchPreviewFooter()
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.discardPatchPreview()
			}
		})
	})
}

func (a *app) patchPreviewBody() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.patchPreviewLoading {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(30)).Children(func() {
			ui.Text(tr("Checking patch without changing the repository…")).Style(s.FontWeight(s.Bold))
			ui.Text(tr("Git is validating the files and hunks. Your index and working tree stay untouched.")).
				Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.patchPreviewError != "" {
		ui.Column().Style(s.Gap(8), s.Padding(12)).Children(func() {
			ui.Text(tr("Could not preview patch")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
			ui.Text(a.patchPreviewError).Selectable()
		})
		return
	}
	preview := a.patchPreview
	if preview == nil {
		return
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Text(preview.Path).Style(s.SingleLine(true)).Tooltip(preview.Path)
		statusColor := s.Palette.Success
		status := tr("Patch applies cleanly")
		detail := tr("Apply changes the working tree only; nothing will be staged.")
		if !preview.Clean {
			statusColor = s.Palette.Danger
			status = tr("Patch cannot be applied")
			detail = tr("Resolve the reported conflicts or edit the source files, then preview the patch again. Nothing was changed.")
		}
		// TODO(mygo 1.0): .Background(statusColor.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(statusColor.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Gap(5), s.Padding(10), s.Background(statusColor.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(statusColor.Alpha(0.45)), s.Radius(theme.Radius)).Children(func() {
			ui.Text(status).Style(s.FontWeight(s.Bold), s.TextColor(statusColor))
			ui.Text(detail).Style(s.FontSize(theme.FontSize - 1))
			ui.Text(trf("%d files · +%d · −%d", len(preview.Files), preview.Additions, preview.Deletions)).
				Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if preview.Diagnostic != "" {
			ui.Column().Style(s.Gap(5)).Children(func() {
				ui.Text(tr("Git diagnostics")).Style(s.FontWeight(s.Bold))
				ui.Text(preview.Diagnostic).Selectable().Style(s.TextColor(s.Palette.Danger))
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(preview.Files) > 0 {
			ui.Column().Style(s.Gap(5)).Children(func() {
				ui.Text(tr("Affected files")).Style(s.FontWeight(s.Bold))
				for _, file := range preview.Files {
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(6, 8), s.Background(s.Palette.
						Surface), s.Radius(theme.Radius)).Children(func() {
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(patchFileLabel(file)).Tooltip(patchFileLabel(file))
							if file.Summary != "" {
								ui.Text(file.Summary).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted))
							}
						})
						switch {
						case file.Binary:
							ui.Badge(tr("Binary"))
						case file.Additions != 0 || file.Deletions != 0:
							fileDiffStatCounts(file.Path, file.Additions, file.Deletions, false)
						}
					})
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if preview.Text != "" {
			ui.Column().Style(s.Gap(5)).Children(func() {
				ui.Text(tr("Patch text")).Style(s.FontWeight(s.Bold))
				ui.Text(preview.Text).Selectable().Style(s.FontSize(theme.FontSize - 1))
				if preview.TextTruncated {
					ui.Text(tr("Patch text is truncated here; Apply still validates and uses the complete file.")).
						Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
				}
			})
		}
	})
}

func (a *app) patchPreviewFooter() {
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
			a.discardPatchPreview()
		})
		dialogSecondaryButton(tr("Discard Patch")).Tooltip(tr("Close this preview without changing or deleting the patch file")).
			Disabled(a.actionBusy).OnClick(func() {
			a.discardPatchPreview()
		})
		if a.patchPreview != nil && a.patchPreview.Clean {
			navPrimaryButton(tr("Apply Patch")).Tooltip(tr("Apply all changes atomically to the working tree, leaving them unstaged")).
				Disabled(a.actionBusy || a.patchPreviewLoading).OnClick(func() {
				a.beginPatchApply()
			})
		}
	})
}

package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// codeFileFormModal names a new file/folder or renames an existing entry. It
// stays open on an OS error so the chosen name is not lost.
func (a *app) codeFileFormModal() {
	c := ui.Current()
	if a.code.fileForm == codeFileFormNone {
		return
	}
	theme := c.Theme()
	title, field, submit, icon := "New File", "File name", "Create", newFileIcon
	if a.code.fileForm == codeFileFormNewFolder {
		title, field, icon = "New Folder", "Folder name", newFolderIcon
	} else if a.code.fileForm == codeFileFormRename {
		title, field, submit, icon = "Rename", "Name", "Rename", editIcon
	}
	location := a.code.fileFormDirectory
	if location == "" {
		location = tr("Repository root")
	}
	ui.Overlay(func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("code-file-form-modal")
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(460), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr(title))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
						Accent.Alpha(0.14))).Children(func() {
						ui.Icon(icon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold))
						ui.Text(location).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true)).Tooltip(location)
					})
					iconButton("Close file form", "Escape", closeIcon, a.code.fileOperationBusy, a.cancelCodeFileForm)
				})
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text(tr(field)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.code.fileFormName in a *ui.Signal and pass it
					input := recordedField(ui.TextInput(&a.code.fileFormName)).
						Label(tr(field)).Placeholder(tr(field)).AutoFocus()
					input.OnSubmit(func() {
						a.submitCodeFileForm()
					})
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.code.fileFormError != "" {
					ui.Text(a.code.fileFormError).Style(s.TextColor(s.Palette.Danger))
				} else {
					ui.Text(tr("Use a single name, without / or \\. Existing entries are never overwritten.")).
						Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.code.fileOperationBusy {
						ui.Spinner().Label(tr("Working"))
						ui.Text(tr("Working…")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					}
					ui.Spacer()
					dialogSecondaryButton(tr("Cancel")).Disabled(a.code.fileOperationBusy).OnClick(func() {
						a.cancelCodeFileForm()
					})
					navPrimaryButton(tr(submit)).Disabled(a.code.fileOperationBusy).OnClick(func() {
						a.submitCodeFileForm()
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if !a.code.fileOperationBusy && (panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape)) {
				a.cancelCodeFileForm()
			}
		})
	})
}

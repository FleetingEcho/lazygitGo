package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// codeWorkspaceFolderModal keeps draft path edits out of the sidebar header.
	// Invalid paths stay in the dialog; a valid path updates both Explorer and Search.
)

func (a *app) codeWorkspaceFolderModal() {
	c := ui.Current()
	if !a.code.workspaceFormOpen {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("code-workspace-folder-modal")
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(460), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Change workspace folder"))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
						Accent.Alpha(0.14))).Children(func() {
						ui.Icon(folderOpenIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr("Change workspace folder")).Style(s.FontSize(17), s.FontWeight(s.Bold))
						ui.Text(a.snapshot.Root).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(a.snapshot.Root)
					})
				})
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text(tr("Workspace folder")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.code.searchFolderDraft in a *ui.Signal and pass it
					input := recordedField(ui.TextInput(&a.code.searchFolderDraft)).
						Label(tr("Workspace folder")).Placeholder(tr("Repository root")).AutoFocus()
					input.OnSubmit(func() {
						a.submitCodeWorkspaceFolderForm()
					})
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.code.workspaceFormError != "" {
					ui.Text(a.code.workspaceFormError).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
				} else {
					ui.Text(tr("Enter a repository-relative folder, or leave it empty to use the repository root.")).
						Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					navButton(tr("Browse")).OnClick(func() {
						a.browseCodeSearchFolder()
					})
					ui.Spacer()
					dialogSecondaryButton(tr("Cancel")).OnClick(func() {
						a.cancelCodeWorkspaceFolderForm()
					})
					navPrimaryButton(tr("Open folder")).OnClick(func() {
						a.submitCodeWorkspaceFolderForm()
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.cancelCodeWorkspaceFolderForm()
			}
		})
	})
}

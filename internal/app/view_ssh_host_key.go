package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// sshHostKeyModal is shown only for a previously unknown key. Changed keys are
	// rejected by the transport and never reach this acceptance flow.
)

func (a *app) sshHostKeyModal() {
	c := ui.Current()
	prompt := a.ssh.hostKeyPrompt
	if prompt == nil {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.42))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(560), s.MaxWidth(s.Percent(92)), s.Padding(24), s.Gap(15), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Warning), s.Radius(theme.Radius+8)).
				Role(ui.RoleDialog).Label(tr("Verify SSH host key"))
			panel.Children(func() {
				ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					// TODO(mygo 1.0): .Background(s.Palette.Warning.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(38), s.Height(38), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Warning.Alpha(0.14))).Children(func() {
						ui.Icon(conflictIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Warning))
					})
					ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
						ui.Text(tr("Verify SSH host key")).Style(s.FontSize(19), s.FontWeight(s.Bold))
						ui.Text(tr("This host is not in your known hosts yet")).Style(s.TextColor(s.Palette.TextMuted))
					})
				})
				ui.Text(prompt.info.Address).Style(s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(prompt.info.Address)
				ui.Column().Style(s.Gap(5), s.Padding(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(theme.Radius)).Children(func() {
					ui.Text(tr("SHA-256 fingerprint")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					ui.Text(prompt.info.FingerprintSHA256).Style(s.SingleLine(true)).Tooltip(prompt.info.FingerprintSHA256)
				})
				ui.Text(tr("Verify this fingerprint through a trusted channel before connecting. A different key for a known host is always rejected.")).
					Style(s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Cancel connection")).OnClick(func() {
						a.respondSSHHostKey(false)
					})
					navPrimaryButton(tr("Trust new host")).OnClick(func() {
						a.respondSSHHostKey(true)
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.respondSSHHostKey(false)
			}
		})
	})
}

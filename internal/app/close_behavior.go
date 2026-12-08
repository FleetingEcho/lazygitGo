package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// closeBehaviorSetting lets the user choose what the window's close button does:
	// keep lazygitGo running in the tray, or quit. The stored flag is the quit
	// choice, so existing settings files keep the tray behavior.
)

func (a *app) closeBehaviorSetting() {
	c := ui.Current()
	theme := c.Theme()
	keep := !a.settings.QuitOnClose
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(tr("Closing the window")).Style(s.FontWeight(s.Bold))
		changed := settingsSwitch("Keep running in the tray when the window is closed",
			"Turn this off to quit lazygitGo when you click the close button.", &keep)
		if changed {
			a.settings.QuitOnClose = !keep
			a.settingsChanged()
		}
		note := "The close button hides the window. Open it again from the tray icon, or choose Quit there."
		if !keep {
			note = "The close button quits lazygitGo."
		} else if !trayReady {
			note = "This system has no tray, so the close button always quits."
		}
		ui.Text(tr(note)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.MaxWidth(480))
	})
}

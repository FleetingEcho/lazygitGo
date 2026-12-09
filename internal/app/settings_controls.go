package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsChanged stores a change and shows it with the new theme or metrics.
func (a *app) settingsChanged() {
	a.saveSettings()
	currentLanguage = normalizeLanguage(a.settings.Language)
	quitOnClose = a.settings.QuitOnClose
	setResourceReadoutVisible(a.statusActionVisible("resource-usage"))
	refreshTrayMenu()
	a.changed()
}

// settingsSwitchControl is a switch with its label beside it. value is a signal
// (bind, or bindFunc to run the preference's own work on the user's change).
func settingsSwitchControl(label, tooltip string, value *ui.Signal[bool]) {
	if tooltip == "" {
		tooltip = label
	}
	recordedInput(ui.Switch(value, "")).Label(tr(label)).Tooltip(tr(tooltip))
	ui.Text(tr(label)).Style(s.SingleLine(true), smallText(1)).OnClick(handler(func() {
		value.Set(!value.Peek())
	}))
}

// settingsSwitch keeps every boolean preference in the same compact form: the
// switch itself first, then its readable label.
func settingsSwitch(label, tooltip string, value *ui.Signal[bool]) {
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
		settingsSwitchControl(label, tooltip, value)
	})
}

// settingRow is one labelled control, with its label and hint on the left and
// the control on the right.
func settingRow(label, hint string, control func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.MinHeight(48)).Children(func() {
		ui.Column().Style(s.Gap(3), s.Width(154)).Children(func() {
			ui.Text(tr(label)).Style(s.FontWeight(s.Bold))
			if hint != "" {
				ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			}
		})
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(control)
	})
}

package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// themeEditorNewThemeButton appears only for a saved theme. While a draft is
// unsaved its Create/Cancel actions own the row, with no second Add button.
func (a *app) themeEditorNewThemeButton() {
	if a.settingsUI.themeEditorIndex < 0 {
		return
	}
	flatIconButton("New theme", "Start another custom theme from the colors on screen",
		plusIcon, 15, 5, false, func() { a.beginNewCustomTheme() })
}

// selectThemeEditorName loads a saved theme for editing. In Visual mode it
// also becomes the active theme; JSON mode keeps its preview independent.
func (a *app) selectThemeEditorName(name string) {
	state := &a.settingsUI
	for index, saved := range a.settings.CustomThemes {
		if !strings.EqualFold(name, saved.Name) {
			continue
		}
		state.themeEditorName = saved.Name
		state.themeEditorNameErr = ""
		if index == state.themeEditorIndex {
			return
		}
		a.editCustomTheme(index)
		a.seedThemeJSON()
		if state.themeEditorMode == themeEditorVisual {
			a.settings.Theme = customThemeValue(saved.Name)
			a.settings.Accent = ""
			a.settingsChanged()
		}
		return
	}
}

// beginNewCustomTheme starts a separate draft from the palette on screen and
// puts its name field first, rather than overloading the saved-theme selector.
func (a *app) beginNewCustomTheme() {
	c := ui.Current()
	a.startNewCustomTheme()
	state := &a.settingsUI
	state.themeEditorDraft.customThemeSetting = customThemeFromTheme(c.Theme())
	a.seedThemeJSON()
	state.themeEditorNameInput.Focus()
}

// saveThemeEditorName applies the name form's single explicit action.
func (a *app) saveThemeEditorName() {
	if a.settingsUI.themeEditorIndex >= 0 {
		a.renameSelectedTheme()
		return
	}
	a.createCustomTheme()
}

func (a *app) createCustomTheme() {
	c := ui.Current()
	state := &a.settingsUI
	if len(state.themeEditorDraft.Colors) == 0 {
		state.themeEditorDraft.customThemeSetting = customThemeFromTheme(c.Theme())
	}
	a.useCustomTheme()
	if state.themeEditorIndex >= 0 {
		a.seedThemeJSON()
	}
}

func (a *app) renameSelectedTheme() {
	state := &a.settingsUI
	name := strings.TrimSpace(state.themeEditorName)
	if problem := a.themeNameProblem(name, state.themeEditorIndex); problem != "" {
		state.themeEditorNameErr = problem
		return
	}
	theme := a.editedTheme()
	if a.settings.Theme == customThemeValue(theme.Name) {
		a.settings.Theme = customThemeValue(name)
	}
	theme.Name = name
	state.themeEditorName = name
	state.themeEditorNameErr = ""
	state.themeEditorRenaming = false
	a.seedThemeJSON()
	a.settingsChanged()
}

// cancelThemeEditorName discards an unfinished rename or draft. Cancelling a
// new draft returns to the previous saved theme, or the first saved theme, so
// theme switching stays inside the dialog.
func (a *app) cancelThemeEditorName() {
	state := &a.settingsUI
	state.themeEditorNameErr = ""
	if state.themeEditorIndex >= 0 {
		state.themeEditorName = a.editedTheme().Name
		state.themeEditorRenaming = false
		return
	}
	index := customThemeIndex(a.settings.CustomThemes, state.themeEditorPrevious)
	if index < 0 && len(a.settings.CustomThemes) > 0 {
		index = 0
	}
	if index >= 0 {
		a.editCustomTheme(index)
		a.seedThemeJSON()
		if state.themeEditorMode == themeEditorVisual {
			a.settings.Theme = customThemeValue(a.editedTheme().Name)
			a.settings.Accent = ""
			a.settingsChanged()
		}
		return
	}
	state.themeEditorOpen = false
	state.themeEditorJSON = themeJSONDraft{}
}

// themeEditorNamePicker is either a saved-theme selector and its actions, or
// a name form for a new theme / rename. It never infers navigation from typing.
func (a *app) themeEditorNamePicker() {
	c := ui.Current()
	state := &a.settingsUI
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if state.themeEditorIndex >= 0 && !state.themeEditorRenaming {
			current := a.editedTheme().Name
			chosen := current
			names := make([]string, len(a.settings.CustomThemes))
			for index, saved := range a.settings.CustomThemes {
				names[index] = saved.Name
			}
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
				recordedInput(ui.Select(&chosen, names).Key("saved-theme-picker")).Style(s.Grow(1)).
					Label(tr("Custom theme")).Tooltip(tr("Switch to another saved theme"))
				if chosen != current {
					state.themeEditorName = chosen
					a.selectThemeEditorName(chosen)
				}
				if state.themeEditorMode == themeEditorJSONMode {
					a.themeEditorNewThemeButton()
				}
				flatIconButton("Rename theme", "Rename theme", editIcon, 15, 5, false, func() {
					state.themeEditorRenaming = true
					state.themeEditorName = a.editedTheme().Name
					state.themeEditorNameErr = ""
					state.themeEditorNameInput.Focus()
				})
				flatIconButton("Delete this custom theme", "Delete this custom theme", trashIcon, 15, 5, false, func() {
					a.confirmDeleteCustomTheme(a.editedTheme().Name)
				})
			})
			return
		}

		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep state.themeEditorName in a *ui.Signal and pass it
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			input := recordedField(ui.TextInput(&state.themeEditorName).Key("theme-name-input")).
				Bind(&state.themeEditorNameInput).Label(tr("Theme name")).
				Placeholder(tr("Theme name")).Style(s.Width(s.Fill), s.MinWidth(0))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if input.Changed() {
				state.themeEditorNameErr = ""
			}
			input.OnSubmit(func() { a.saveThemeEditorName() })
			action, tooltip := "Create theme", "Create theme"
			if state.themeEditorIndex >= 0 {
				action, tooltip = "Rename theme", "Rename theme"
			}
			primaryIconButton(action, tooltip, commitIcon, false, func() { a.saveThemeEditorName() })
			flatIconButton("Cancel", "Cancel", closeIcon, 15, 5, false, func() {
				a.cancelThemeEditorName()
			})
			if state.themeEditorMode == themeEditorJSONMode {
				a.themeEditorNewThemeButton()
			}
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if state.themeEditorIndex < 0 {
		// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(tr("Save or reset the current new theme before adding another.")).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().FontSize-1))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if state.themeEditorNameErr != "" {
		// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(state.themeEditorNameErr).Style(s.TextColor(s.Palette.Danger), s.FontSize(c.Theme().FontSize-1))
	}
}

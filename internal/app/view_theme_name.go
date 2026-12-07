package app

import ()

// themeEditorNewThemeButton appears only for a saved theme. While a draft is
// unsaved its Create/Cancel actions own the row, with no second Add button.
func (a *app) themeEditorNewThemeButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_name.go
}

// selectThemeEditorName loads a saved theme for editing. In Visual mode it
// also becomes the active theme; JSON mode keeps its preview independent.
func (a *app) selectThemeEditorName(name string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_name.go
}

// beginNewCustomTheme starts a separate draft from the palette on screen and
// puts its name field first, rather than overloading the saved-theme selector.
func (a *app) beginNewCustomTheme() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_name.go
}

// saveThemeEditorName applies the name form's single explicit action.
func (a *app) saveThemeEditorName() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_name.go
}

func (a *app) createCustomTheme() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_name.go
}

func (a *app) renameSelectedTheme() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_name.go
}

// cancelThemeEditorName discards an unfinished rename or draft. Cancelling a
// new draft returns to the previous saved theme, or the first saved theme, so
// theme switching stays inside the dialog.
func (a *app) cancelThemeEditorName() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_name.go
}

// themeEditorNamePicker is either a saved-theme selector and its actions, or
// a name form for a new theme / rename. It never infers navigation from typing.
func (a *app) themeEditorNamePicker() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_name.go
}

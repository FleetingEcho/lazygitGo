package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const maxCustomThemeNameLength = 40

// uniqueCustomThemeName finds a name no saved theme uses yet.
func (a *app) uniqueCustomThemeName(base string) string {
	taken := func(name string) bool { return a.themeNameProblem(name, -1) != "" }
	if !taken(base) {
		return base
	}
	for n := 2; ; n++ {
		if name := fmt.Sprintf("%s %d", base, n); !taken(name) {
			return name
		}
	}
}

// openThemeEditor edits the active custom theme, or starts a new one from the
// palette on screen when the active theme is a built-in. A new theme is only
// saved by its first edit, so opening the editor never leaves one behind.
func (a *app) openThemeEditor() {
	if i := customThemeIndex(a.settings.CustomThemes, a.settings.Theme); i >= 0 {
		a.editCustomTheme(i)
		a.settingsUI.themeEditorPrevious = ""
	} else {
		a.startNewCustomTheme()
	}
	a.settingsUI.themeEditorMode = themeEditorVisual
	a.settingsUI.themeEditorOpen = true
}

func (a *app) editCustomTheme(index int) {
	a.settingsUI.themeEditorJSON = themeJSONDraft{}
	a.settingsUI.themeEditorIndex = index
	a.settingsUI.themeEditorName = a.settings.CustomThemes[index].Name
	a.settingsUI.themeEditorNameErr = ""
	a.settingsUI.themeEditorCreated = false
	a.settingsUI.themeEditorRenaming = false
}

// startNewCustomTheme prepares an unsaved theme; the first editor frame seeds
// its colors from what is on screen.
func (a *app) startNewCustomTheme() {
	a.settingsUI.themeEditorJSON = themeJSONDraft{}
	a.settingsUI.themeEditorPrevious = a.settings.Theme
	name := a.uniqueCustomThemeName(tr("My theme"))
	a.settingsUI.themeEditorIndex = -1
	a.settingsUI.themeEditorDraft = namedCustomTheme{Name: name}
	a.settingsUI.themeEditorName = name
	a.settingsUI.themeEditorNameErr = ""
	a.settingsUI.themeEditorCreated = false
	a.settingsUI.themeEditorRenaming = false
}

func (a *app) closeThemeEditor() {
	// Theme creation and renaming have explicit actions. Closing only closes;
	// it never turns a draft name into a theme or applies an unfinished rename.
	a.settingsUI.themeEditorOpen = false
	a.saveSettings()
}

// editedTheme is the theme the editor changes: a saved one, or the unsaved draft.
func (a *app) editedTheme() *namedCustomTheme {
	if i := a.settingsUI.themeEditorIndex; i >= 0 && i < len(a.settings.CustomThemes) {
		return &a.settings.CustomThemes[i]
	}
	return &a.settingsUI.themeEditorDraft
}

// useCustomTheme saves the edited theme if it is still a draft and makes it
// the window's theme. A separately chosen accent would paint over the custom
// accent, so it is cleared.
func (a *app) useCustomTheme() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_editor.go
}

// themeNameProblem says why name cannot name the theme at index (-1 for a
// theme not saved yet), or "" when it can. Names are compared without regard
// to case, and the built-in theme names are reserved.
func (a *app) themeNameProblem(name string, index int) string {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > maxCustomThemeNameLength {
		return trf("Use 1 to %d characters.", maxCustomThemeNameLength)
	}
	for builtin := range themeChoices {
		if strings.EqualFold(builtin, name) {
			return tr("This name is already used by a built-in theme.")
		}
	}
	for i, other := range a.settings.CustomThemes {
		if i != index && strings.EqualFold(other.Name, name) {
			return tr("Another custom theme already has this name.")
		}
	}
	return ""
}

// removeCustomTheme deletes a saved theme, returning the window to the theme
// it replaced (or the default) when that theme was in use.
func (a *app) removeCustomTheme(index int, fallback string) {
	if index < 0 || index >= len(a.settings.CustomThemes) {
		return
	}
	value := customThemeValue(a.settings.CustomThemes[index].Name)
	a.settings.CustomThemes = slices.Delete(a.settings.CustomThemes, index, index+1)
	if a.settings.Theme == value {
		a.settings.Theme = fallback
	}
	if customThemeIndex(a.settings.CustomThemes, a.settings.Theme) < 0 {
		if _, builtin := themeChoices[a.settings.Theme]; !builtin {
			a.settings.Theme = defaultTheme
		}
	}
}

// confirmDeleteCustomTheme asks before deleting the saved theme called name,
// from the theme menu or the editor. The window returns to the theme the
// editor replaced, or to the default, when the deleted theme was in use.
func (a *app) confirmDeleteCustomTheme(name string) {
	if customThemeIndex(a.settings.CustomThemes, customThemeValue(name)) < 0 {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete custom theme",
		message:      trf("Delete the custom theme “%s”?", name),
		detail:       tr("The colors you chose are removed. Built-in themes are not affected."),
		confirmLabel: "Delete theme",
		destructive:  true,
		run: func() {
			index := customThemeIndex(a.settings.CustomThemes, customThemeValue(name))
			if index < 0 {
				return
			}
			fallback := a.settingsUI.themeEditorPrevious
			if fallback == "" {
				fallback = defaultTheme
			}
			a.removeCustomTheme(index, fallback)
			a.notify("success", "Deleted custom theme", name)
			// The editor's index may now point at another theme.
			a.settingsUI.themeEditorOpen = false
			a.settingsChanged()
		},
	})
}

func (a *app) themeEditorModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_editor.go
}

func (a *app) themeEditorHeader() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_editor.go
}

// themeEditorBase groups theme selection, creation and palette actions. The
// selector is for saved themes only; entering text never switches a theme.
func (a *app) themeEditorBase() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_editor.go
}

func (a *app) themeEditorFields() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_editor.go
}

// themeEditorRow is one color: its name, its hex value, the color well that
// opens the picker, and the way back to Auto for a derived shade.
func (a *app) themeEditorRow(index int, resolved *ui.Theme) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_editor.go
}

// themeEditorPreview is a small sample of the window drawn with the palette
// being edited, so a color can be judged without closing the dialog.
func (a *app) themeEditorPreview() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_editor.go
}

// frameTheme is the frame's theme, as a short alias for the preview's metrics.
func frameTheme() *ui.Theme {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_editor.go
	return *new(*ui.Theme)
}

func previewPill(label string, fill, text, border s.Color) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_editor.go
}

func previewRow(t *ui.Theme, label string, fill, text s.Color) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_editor.go
}

func (a *app) themeEditorFooter() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_editor.go
}

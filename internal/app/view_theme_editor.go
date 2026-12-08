package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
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
	state := &a.settingsUI
	if state.themeEditorIndex < 0 {
		name := strings.TrimSpace(state.themeEditorName)
		if problem := a.themeNameProblem(name, -1); problem != "" {
			state.themeEditorNameErr = problem
			return
		}
		state.themeEditorDraft.Name = name
		state.themeEditorName = name
		a.settings.CustomThemes = append(a.settings.CustomThemes, state.themeEditorDraft)
		state.themeEditorIndex = len(a.settings.CustomThemes) - 1
		state.themeEditorCreated = true
		a.notify("success", "Saved custom theme", a.editedTheme().Name)
	}
	state.themeEditorNameErr = ""
	a.settings.Theme = customThemeValue(a.editedTheme().Name)
	a.settings.Accent = ""
	a.settingsChanged()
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
			a.settingsChanged(nil)
		},
	})
}

func (a *app) themeEditorModal() {
	c := ui.Current()
	if !a.settingsUI.themeEditorOpen {
		return
	}
	if draft := &a.settingsUI.themeEditorDraft; a.settingsUI.themeEditorIndex < 0 && len(draft.Colors) == 0 {
		draft.customThemeSetting = customThemeFromTheme(c.Theme())
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			ui.Column().Style(s.Width(940), s.Height(660), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+10), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 64, Spread: 0, Color: s.RGBA(0, 0, 0, 0.3)}), s.Overflow(s.Clip)).
				Role(ui.RoleDialog).Label(tr("Customize theme")).
				Children(func() {
					a.themeEditorHeader()
					// TODO(mygo 1.0): ui.Segmented takes a signal in 1.0, not a pointer: keep a.settingsUI.themeEditorMode in a *ui.Signal and pass it
					mode := recordedInput(ui.Segmented(&a.settingsUI.themeEditorMode, tr("Visual"), tr("JSON"))).
						Style(s.AlignSelf(s.Start)).Label(tr("Theme editing mode"))
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					if mode.Changed() && a.settingsUI.themeEditorMode == themeEditorJSONMode {
						a.seedThemeJSON()
					}
					ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(18)).Children(func() {
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if a.settingsUI.themeEditorMode == themeEditorJSONMode {
							a.themeEditorJSONView()
						} else {
							ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Height(s.Fill)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(2, 10, 8, 2)).Children(func() {
									a.themeEditorBase()
									a.themeEditorFields()
								})
							})
						}
						ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
						a.themeEditorPreview()
					})
					ui.Divider()
					a.themeEditorFooter()
				})
			back.OverlayShortcut(0, ui.KeyEscape, func() {
				a.closeThemeEditor()
			})
		})
	})
}

func (a *app) themeEditorHeader() {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(38), s.Height(38), s.Radius(theme.Radius+4), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
			Accent.Alpha(0.12))).Children(func() {
			ui.Icon(themeIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(tr("Customize theme")).Style(s.FontSize(21), s.FontWeight(s.Bold))
			hint := "Pick any color. Every change applies to the whole window and is saved automatically."
			if a.settingsUI.themeEditorMode == themeEditorJSONMode {
				hint = "Apply JSON to preview it. Save theme to use it in the window."
			}
			ui.Text(tr(hint)).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		})
		iconButton("Close theme editor", "Escape", closeIcon, false, a.closeThemeEditor)
	})
}

// themeEditorBase groups theme selection, creation and palette actions. The
// selector is for saved themes only; entering text never switches a theme.
func (a *app) themeEditorBase() {
	c := ui.Current()
	theme := c.Theme()
	islandCard(ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(14))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr("Your themes")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Each custom theme is saved under its own name")).
					Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
			})
			a.themeEditorNewThemeButton()
		})
		ui.Divider()
		a.themeEditorNamePicker()
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(tr("Colors")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1))
			copyFrom := navButton("").Label(tr("Copy colors from a built-in theme")).
				Tooltip(tr("Replace your colors with a built-in palette")).Style(s.Gap(6))
			copyFrom.Children(func() {
				ui.Icon(themeIcon).Style(s.FontSize(14))
				ui.Text(tr("Copy from"))
			})
			copyFrom.PopoverMenuButton(func(m *ui.Menu) {
				light, dark := themeNamesByBrightness()
				for _, group := range []struct {
					label string
					names []string
				}{{"Light themes", light}, {"Dark themes", dark}} {
					group := group
					m.Submenu(tr(group.label), func(sub *ui.Menu) {
						for _, name := range group.names {
							sub.Item(name).OnClick(func() {
								source := themeForSettings(appSettings{Theme: name}, theme.Dark)
								a.editedTheme().customThemeSetting = customThemeFromTheme(source)
								a.useCustomTheme()
							})
						}
					})
				}
			})
		})
	})
}

func (a *app) themeEditorFields() {
	c := ui.Current()
	theme := c.Theme()
	resolved := buildCustomTheme(a.editedTheme().customThemeSetting)
	lastGroup := ""
	var groupBody []int
	flush := func() {
		if lastGroup == "" {
			return
		}
		title, indices := lastGroup, groupBody
		settingsChoiceCard(title, "", func() {
			for _, i := range indices {
				a.themeEditorRow(i, resolved)
			}
		})
	}
	for i, field := range themeColorFields {
		if field.group != lastGroup {
			flush()
			lastGroup, groupBody = field.group, nil
		}
		groupBody = append(groupBody, i)
	}
	flush()
	ui.Text(tr("Shades marked Auto follow the colors above them until you set them yourself.")).
		Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
}

// themeEditorRow is one color: its name, its hex value, the color well that
// opens the picker, and the way back to Auto for a derived shade.
func (a *app) themeEditorRow(index int, resolved *ui.Theme) {
	c := ui.Current()
	theme := c.Theme()
	field := themeColorFields[index]
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key("theme-color:" + field.key)
	current := themeFieldColor(resolved, field.key)
	current = s.RGB(current.R, current.G, current.B)
	if a.settingsUI.themeEditorColors[index] != current {
		a.settingsUI.themeEditorColors[index] = current
	}
	_, set := a.editedTheme().Colors[field.key]
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.MinHeight(44)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(tr(field.label)).Style(s.FontWeight(s.Bold))
			ui.Text(tr(field.hint)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if field.derived && !set {
			ui.Badge(tr("Auto"))
		}
		ui.Text(formatCustomAccent(current)).Style(s.TextColor(s.Palette.TextMuted)).Selectable()
		// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
		services := c.Services()
		hex := formatCustomAccent(current)
		flatIconButton("Copy color", "Copy the hex value", copyIcon, 14, 5, false,
			func() { a.notifyCopied(services, "color", hex) })
		// TODO(mygo 1.0): ui.ColorWell takes a signal in 1.0, not a pointer: keep a.settingsUI.themeEditorColors[index] in a *ui.Signal and pass it
		well := recordedInput(ui.ColorWell(&a.settingsUI.themeEditorColors[index])).
			Label(trf("%s color", tr(field.label))).Tooltip(tr("Choose a color"))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if well.Changed() {
			picked := a.settingsUI.themeEditorColors[index]
			edited := a.editedTheme()
			if edited.Colors == nil {
				edited.Colors = map[string]string{}
			}
			edited.Colors[field.key] = formatCustomAccent(s.RGB(picked.R, picked.G, picked.B))
			a.useCustomTheme()
		}
		if field.derived && set {
			flatIconButton("Auto", "Follow the colors above again", revertIcon, 15, 6, false, func() {
				delete(a.editedTheme().Colors, field.key)
				a.useCustomTheme()
			})
		}
	})
}

// themeEditorPreview is a small sample of the window drawn with the palette
// being edited, so a color can be judged without closing the dialog.
func (a *app) themeEditorPreview() {
	c := ui.Current()
	palette := a.editedTheme().customThemeSetting
	if preview := a.settingsUI.themeEditorJSON.preview; a.settingsUI.themeEditorMode == themeEditorJSONMode && preview != nil {
		palette = preview.customThemeSetting
	}
	t := buildCustomTheme(palette)
	// TODO(mygo 1.0): .Background(t.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(frameTheme().Radius + 6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(290), s.Height(s.Fill), s.Gap(10), s.Padding(14), s.Background(t.Background), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(frameTheme().Radius+6)).Children(func() {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(tr("Preview")).Style(s.FontWeight(s.Bold), s.TextColor(t.TextMuted), s.FontSize(c.Theme().FontSize-2))
		// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(frameTheme().Radius + 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12), s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(frameTheme().Radius+4)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Commit message")).Style(s.FontWeight(s.Bold), s.TextColor(t.Text))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Muted text")).Style(s.TextColor(t.TextMuted), s.FontSize(c.Theme().FontSize-1))
			ui.Row().Style(s.Gap(6)).Children(func() {
				primary := tr("Primary")
				if currentLanguage != defaultLanguage {
					primary = tr("Primary theme button")
				}
				previewPill(primary, t.Accent, t.AccentText, t.Accent)
				previewPill(tr("Hover"), t.AccentHover, t.AccentText, t.AccentHover)
				previewPill(tr("Pressed"), t.AccentPressed, t.AccentText, t.AccentPressed)
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			previewRow(t, tr("Selected row"), t.Selection, t.Text)
			previewRow(t, tr("Surface hover"), t.SurfaceHover, t.Text)
			previewRow(t, tr("Surface pressed"), t.SurfacePressed, t.Text)
			previewRow(t, tr("Plain row"), t.Background, t.TextMuted)
		})
		ui.Row().Style(s.Gap(6)).Children(func() {
			previewPill("+12", t.Success.Alpha(0.18), t.Success, t.Success)
			// The letter is Git's own status mark, the one the Changes list shows.
			previewPill(changeStatusLetter(changeRow{file: repository.File{Status: " M"}}), t.Warning.Alpha(0.18), t.Warning, t.Warning)
			previewPill("−4", t.Danger.Alpha(0.18), t.Danger, t.Danger)
		})
	})
}

// frameTheme is the frame's theme, as a short alias for the preview's metrics.
func frameTheme() *ui.Theme { c := ui.Current(); return c.Theme() }

func previewPill(label string, fill, text, border s.Color) {
	// TODO(mygo 1.0): .Radius(frameTheme().Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(border.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Padding(3, 9), s.Radius(frameTheme().Radius), s.Background(fill), s.BorderWidth(1), s.BorderColor(border.Alpha(0.5))).Children(func() {
		// TODO(mygo 1.0): .FontSize(frameTheme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.TextColor(text), s.FontSize(frameTheme().FontSize-1), s.SingleLine(true))
	})
}

func previewRow(t *ui.Theme, label string, fill, text s.Color) {
	// TODO(mygo 1.0): .Radius(frameTheme().Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Width(s.Fill), s.Padding(6, 10), s.Radius(frameTheme().Radius), s.Background(fill)).Children(func() {
		ui.Text(label).Style(s.TextColor(text), s.SingleLine(true))
	})
}

func (a *app) themeEditorFooter() {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		previous := a.settingsUI.themeEditorPrevious
		if a.settingsUI.themeEditorMode == themeEditorVisual && a.settingsUI.themeEditorCreated && previous != "" {
			flatIconButton("Discard and go back", trf("Remove this theme and switch back to %s", previous), backIcon, 17, 8, false, func() {
				a.removeCustomTheme(a.settingsUI.themeEditorIndex, previous)
				a.settingsChanged()
				a.closeThemeEditor()
			})
		}
		ui.Text(tr("Your custom themes are remembered the next time you open the app")).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1))
		navPrimaryButton(tr("Done")).OnClick(func() {
			a.closeThemeEditor()
		})
	})
}

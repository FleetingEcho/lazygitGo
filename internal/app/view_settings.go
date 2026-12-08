package app

import (
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsChanged stores a change and asks for the frame that shows it with
// the new theme or metrics.
func (a *app) settingsChanged() {
	c := ui.Current()
	a.saveSettings()
	currentLanguage = normalizeLanguage(a.settings.Language)
	quitOnClose = a.settings.QuitOnClose
	setResourceReadoutVisible(a.statusActionVisible("resource-usage"))
	refreshTrayMenu()
	if c != nil {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
}

const (
	settingsPageAppearance = iota
	settingsPageTypography
	settingsPageBehavior
	settingsPageEditor
	settingsPageWorkspace
	settingsPageCommands
	settingsPageUpdates
	settingsPageSSHProfiles
	settingsPageCodeEditor
	settingsPageLSP
	settingsPageCache
)

func (a *app) openSettings() {
	a.loadGoLanguageServerDraft()
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.settingsUI.autoFetchChoice = a.settings.AutoFetchInterval
	if backgroundFetchCustomInterval(a.settingsUI.autoFetchChoice) {
		a.settingsUI.autoFetchChoice = backgroundFetchCustomChoice
	}
	a.settingsUI.open = true
}

// openSettingsSection opens settings on a specific page, used by the
// commands menu's way into the custom command editor.
func (a *app) openSettingsSection(page int) {
	a.loadGoLanguageServerDraft()
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.settingsUI.autoFetchChoice = a.settings.AutoFetchInterval
	if backgroundFetchCustomInterval(a.settingsUI.autoFetchChoice) {
		a.settingsUI.autoFetchChoice = backgroundFetchCustomChoice
	}
	if page != a.settingsUI.page {
		a.stopEditorShortcutRecording()
	}
	a.settingsUI.page = page
	a.settingsUI.searchQuery = ""
	a.settingsUI.revealShortcuts = page == settingsPageCodeEditor
	a.settingsUI.open = true
}

// themeButton is the header's theme control. Its icon shows the appearance in
// use — a sun on a light theme, a moon on a dark one — and a click opens the
// list of themes to choose from, with the current one marked.
func (a *app) themeButton() {
	a.themeMenuButton(compactIconButton(navButton("")))
}

func (a *app) themeMenuButton(button ui.Element) {
	c := ui.Current()
	icon := sunIcon
	if c.Theme().Dark {
		icon = moonIcon
	}
	button.Label(tr("Theme")).
		Tooltip(trf("Choose a theme (currently %s)", a.settings.Theme))
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14))
	})
	button.PopoverMenuButton(func(m *ui.Menu) {
		a.themeMenuItems(m)
	})
}

// themeMenuItems writes the theme catalog into a menu, marking the chosen
// theme, and applies a pick. The picker's theme button and the workspace
// header's share it, so both list the same themes.
func (a *app) themeMenuItems(m *ui.Menu) {
	c := ui.Current()
	choose := func(name string) {
		a.settings.Theme = name
		a.saveSettings()
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	// Not a radio item: a radio mark reserves a wide column that the group
	// entries below cannot use. The active entry carries the same small dot.
	system := m.Item(tr("System"))
	if a.settings.Theme == "System" {
		system.Icon(activeGroupDot())
	}
	if system.Chosen() {
		choose("System")
	}
	m.Separator()
	light, dark := themeNamesByBrightness()
	custom := make([]string, 0, len(a.settings.CustomThemes))
	for _, t := range a.settings.CustomThemes {
		custom = append(custom, t.Name)
	}
	groups := []struct {
		label  string
		names  []string
		prefix string
	}{{"Light themes", light, ""}, {"Dark themes", dark, ""}, {"Custom themes", custom, customThemePrefix}}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, group := range groups {
		group := group
		if len(group.names) == 0 {
			continue
		}
		// The group that holds the active theme carries a dot, since the
		// submenu hides which entry is chosen.
		holdsActive := slices.Contains(group.names, strings.TrimPrefix(a.settings.Theme, group.prefix)) &&
			isCustomThemeValue(a.settings.Theme) == (group.prefix != "")
		item := m.Submenu(tr(group.label), func(sub *ui.Menu) {
			for _, name := range group.names {
				value := group.prefix + name
				item := sub.Item(name).Radio(a.settings.Theme == value)
				if group.prefix != "" {
					name := name
					// A saved theme carries its own delete button at the right
					// of its name; the button takes its press, so choosing the
					// row still applies the theme.
					item.ID(value).Content(func(x ui.MenuItemContent) {
						ui.Row(x.Context).Style(s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Text(x.Context, name).Style(s.Grow(1), s.SingleLine(true))
							// TODO(mygo 1.0): .Radius(x.Context.Theme().Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							button := ui.ButtonBase(x.Context).Style(s.Padding(3), s.Radius(x.Context.Theme().Radius))
							// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
							clicked := button.Label(trf("Delete %s", name)).Tooltip(tr("Delete this custom theme")).Clicked()
							button.Children(func() {
								// TODO(mygo 1.0): .TextColor(x.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(x.Context, trashIcon).Style(s.FontSize(13), s.TextColor(x.Muted))
							})
							if clicked {
								a.confirmDeleteCustomTheme(name)
							}
						})
					})
				}
				if item.Chosen() {
					choose(value)
				}
			}
		})
		if holdsActive {
			item.Icon(activeGroupDot())
		}
	}
	m.Separator()
	m.Item(tr("Customize theme")).OnClick(func() {
		a.openThemeEditor()
	})
}

// themeNamesByBrightness splits the built-in palettes, in menu order, into
// those with a light page and those with a dark one. System is left out: it
// follows the desktop and has its own entry.
func themeNamesByBrightness() (light, dark []string) {
	for _, name := range themeNames {
		if name == "System" {
			continue
		}
		if themeChoices[name].build().Dark {
			dark = append(dark, name)
		} else {
			light = append(light, name)
		}
	}
	return light, dark
}

func (a *app) closeSettings() {
	a.stopEditorShortcutRecording()
	a.cacheRepositories.close()
	a.settingsUI.close()
	a.closeSSHProfileForm()
	a.saveSettings()
}

// settingsModal is the preferences dialog: it sits over whatever page is
// showing, applies every change to the next frame, and stores it at once.
func (a *app) settingsModal() {
	c := ui.Current()
	if !a.settingsUI.open {
		return
	}
	// The theme editor, like cache management, is a child modal: Settings
	// stays mounted but does not compete for input.
	if a.settingsUI.themeEditorOpen {
		return
	}
	// Keep cache management as a child modal without competing parent input.
	if a.cacheRepositories.open {
		a.cacheRepositoriesModal()
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(960), s.Height(660), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(18), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+10), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 64, Spread: 0, Color: s.RGBA(0, 0, 0, 0.3)}), s.Overflow(s.Clip)).
				Role(ui.RoleDialog).Label(tr("Settings")).
				Children(func() {
					a.settingsHeader()
					a.settingsBody()
					ui.Divider()
					a.settingsFooter()
				})
			// Help belongs to the workspace underneath Settings. Opening it here
			// closes Settings first so two modal overlays never compete for input.
			if a.confirm == nil && !a.settings.DisableShortcuts && !c.FocusTakesText() && a.code.shortcutRecording == "" {
				for _, b := range a.keysOf("global/shortcuts-page") {
					if a.onOverlayShortcut(back, b.mods, b.key, shortcut("settings/modal-current-shortcuts", boundKeyLabel(b), tr("Show shortcuts for the current page")), nil) {
						a.closeSettings()
						a.openCurrentKeybindings()
					}
				}
				for _, b := range a.keysOf("global/shortcuts-all") {
					if a.onOverlayShortcut(back, b.mods, b.key, shortcut("settings/modal-all-shortcuts", boundKeyLabel(b), tr("Open the complete shortcut list")), nil) {
						a.closeSettings()
						a.openKeybindings()
					}
				}
			}
			// Confirmation and host-key prompts are child overlays. While either
			// is present, Settings must not interpret its click or Escape as an
			// outside dismissal of the parent dialog as well.
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if a.confirm == nil && a.ssh.hostKeyPrompt == nil && (panel.PressedOutside() || a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("settings/modal-close", "Escape", tr("Close settings")), nil)) {
				if a.code.shortcutRecording != "" {
					a.stopEditorShortcutRecording()
				} else {
					a.closeSettings()
				}
			}
		})
	})
}

func (a *app) settingsHeader() {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
		// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(38), s.Height(38), s.Radius(theme.Radius+4), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
			Accent.Alpha(0.12))).Children(func() {
			ui.Icon(settingsIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(tr("Settings")).Style(s.FontSize(21), s.FontWeight(s.Bold))
			ui.Text(tr("Make lazygitGo look and work the way you do")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		})
		a.settingsSearchInput()
		iconButton("Close settings", "Escape", closeIcon, false, a.closeSettings)
	})
}

// settingsGroup titles a block of related settings.
func settingsGroup(icon *ui.SVG, title, hint string, actions ...func()) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Padding(0, 0, 5).Children(func() {
		// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(30), s.Height(30), s.Radius(theme.Radius+2), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
			Accent.Alpha(0.1))).Children(func() {
			ui.Icon(icon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold))
			if hint != "" {
				ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
			}
		})
		if len(actions) > 0 {
			ui.Box().Style(s.Grow(1))
			for _, action := range actions {
				action()
			}
		}
	})
}

// settingsSwitchControl renders a switch and its label without a wrapping
// row, so related preferences can also share a row without changing layout.
func settingsSwitchControl(label, tooltip string, value *bool) bool {
	c := ui.Current()
	// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
	toggle := recordedInput(ui.Switch(value)).Label(tr(label))
	if tooltip == "" {
		tooltip = label
	}
	toggle.Tooltip(tr(tooltip))
	// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(tr(label)).Style(s.FontSize(c.Theme().FontSize-1), s.SingleLine(true))
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	return toggle.Changed()
}

// settingsSwitch keeps every boolean preference in the same compact form:
// the switch itself first, then its readable label. Returning Changed lets
// callers preserve their existing persistence or confirmation behavior.
func settingsSwitch(label, tooltip string, value *bool) bool {
	changed := false
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
		changed = settingsSwitchControl(label, tooltip, value)
	})
	return changed
}

// settingRow is one labelled control, with its label and hint on the left and
// the control on the right.
func settingRow(label, hint string, control func()) {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.MinHeight(48)).Children(func() {
		ui.Column().Style(s.Gap(3), s.Width(154)).Children(func() {
			ui.Text(tr(label)).Style(s.FontWeight(s.Bold))
			if hint != "" {
				ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
			}
		})
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(control)
	})
}

// settingsBody is a small master/detail dialog: one stable category rail and
// one focused page. It replaces the old all-sections scroll, where controls
// became hard to scan and the footer disappeared below a long form.
func (a *app) settingsBody() {
	c := ui.Current()
	theme := c.Theme()
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(12)).Children(func() {
		query := strings.TrimSpace(a.settingsUI.searchQuery)
		if query != "" {
			a.settingsSearchResults()
			return
		}
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(18)).Children(func() {
			// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(158), s.Gap(4), s.Padding(7), s.Background(s.Palette.
				Surface.Alpha(0.55)), s.Radius(theme.Radius+6)).
				Children(func() {
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					ui.Text(tr("PREFERENCES")).Style(s.FontSize(theme.FontSize-3), s.FontWeight(s.Bold), s.TextColor(s.Palette.
						TextMuted)).Padding(4, 8, 9)
					a.settingsPageButton(settingsPageAppearance, themeIcon, "Appearance")
					a.settingsPageButton(settingsPageTypography, fontIcon, "Typography")
					a.settingsPageButton(settingsPageBehavior, commitIcon, "Behavior")
					a.settingsPageButton(settingsPageEditor, fileCodeIcon, "Editor")
					a.settingsPageButton(settingsPageLSP, terminalIcon, "LSP")
					a.settingsPageButton(settingsPageWorkspace, worktreesIcon, "Workspace")
					a.settingsPageButton(settingsPageCache, trashIcon, "Cache")
					a.settingsPageButton(settingsPageCommands, commandIcon, "Commands")
					a.settingsPageButton(settingsPageSSHProfiles, remotesIcon, "SSH profiles")
					a.settingsPageButton(settingsPageUpdates, updateIcon, "Updates")
				})
			ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(3, 8, 12, 4)).Children(func() {
					switch a.settingsUI.page {
					case settingsPageTypography:
						a.typographySettings()
					case settingsPageBehavior:
						a.behaviorSettings()
					case settingsPageEditor, settingsPageCodeEditor:
						a.codeEditorSettings()
					case settingsPageLSP:
						settingsSection(func() { a.languageServerCatalog() })
					case settingsPageWorkspace:
						a.workspaceSettings()
					case settingsPageCommands:
						a.commandsSettings()
					case settingsPageSSHProfiles:
						a.sshProfileSettings()
					case settingsPageUpdates:
						settingsSection(func() { a.updatesSettings() })
					case settingsPageCache:
						settingsSection(func() { a.cacheSettings() })
					default:
						a.appearanceSettings()
					}
				})
			})
		})
	})
}

func (a *app) settingsPageButton(page int, icon *ui.SVG, label string) {
	c := ui.Current()
	theme := c.Theme()
	selected := a.settingsUI.page == page || page == settingsPageEditor && a.settingsUI.page == settingsPageCodeEditor
	button := navButtonBase().Style(s.Width(s.Fill), s.Height(40), s.Padding(9, 10), s.Gap(10), s.Radius(theme.Radius+2)).Label(trf("%s settings", tr(label)))
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(16))
		ui.Text(tr(label)).Style(s.Grow(1), s.SingleLine(true))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if selected {
			ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(s.Palette.Accent))
		}
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case selected:
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.Accent.Alpha(0.13)).TextColor(s.Palette.Accent)
	case button.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	// TODO(mygo 1.0): this handler changes a.settingsUI.revealShortcuts, a.settingsUI.page, a.settingsUI.searchQuery, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	button.OnClick(func() {
		if a.settingsUI.page != page {
			a.stopEditorShortcutRecording()
		}
		a.settingsUI.revealShortcuts = false
		a.settingsUI.page = page
		a.settingsUI.searchQuery = ""
	})
}

func (a *app) cacheSettings() {
	c := ui.Current()
	a.ensureCacheUsage()
	theme := c.Theme()
	totalDescription := "Disk space used by Zoekt code-search indexes and downloaded commit-author avatars."
	indexDescription := "Indexes built and queried by Zoekt. They speed up full-text Code Search across local repository files without rescanning every file for every query."
	avatarDescription := "Commit-author images shown next to commits. Caching avoids repeated downloads from Git hosting services."
	settingsSection(func() {
		settingsGroup(trashIcon, "Cache", "Storage used by Zoekt code-search indexes and downloaded author avatars", func() {
			iconButton("Manage repositories", "Choose which recent repository's search index to clear",
				searchIcon, a.cacheCleanupBusy, a.openRepositoryCaches)
		}, func() {
			iconButton("Refresh cache size", "Remeasure the disk space used by Zoekt indexes and cached author avatars", refreshIcon,
				a.cacheUsage.loading || a.cacheCleanupBusy, a.refreshCacheUsage)
		}, func() {
			iconButton("Clear cache", "Delete ALL Zoekt code-search indexes and cached author avatars across every project. They are recreated when needed.",
				trashIcon, a.cacheCleanupBusy, a.openCacheCleaner)
		})
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case a.cacheCleanupBusy:
			ui.Text(tr("Clearing cache…")).Style(s.TextColor(s.Palette.TextMuted))
		case !a.cacheUsage.loaded:
			ui.Text(tr("Measuring cache…")).Style(s.TextColor(s.Palette.TextMuted))
		default:
			cacheUsageRow := func(label, description string, size int64) {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinHeight(36)).Children(func() {
					ui.Text(tr(label)).Style(s.FontWeight(s.Bold))
					cacheInfoBadge(label, description)
					ui.Box().Style(s.Grow(1))
					ui.Text(formatRemoteTransferBytes(size)).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent)).
						Tooltip(tr(description))
				})
			}
			cacheUsageRow("Total cache", totalDescription, a.cacheUsage.totalBytes())
			cacheUsageRow("Zoekt search indexes", indexDescription, a.cacheUsage.indexBytes)
			cacheUsageRow("Cached avatars", avatarDescription, a.cacheUsage.avatarBytes)
		}
		a.indexLimitSelect()
		ui.Text(tr("Only Zoekt indexes and downloaded avatars are included. Unsaved editor recovery and Git safety journals are never cleared.")).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
	})
}

// codeSearchIndexLimitChoicesGiB are the per-repository budgets Settings offers.
var codeSearchIndexLimitChoicesGiB = []int{0, 1, 2, 5, 10, 20, 50}

func indexLimitLabel(gib int) string {
	if gib == 0 {
		gib = defaultCodeSearchIndexLimitGiB
	}
	return trf("%d GiB", gib)
}

// indexLimitSelect chooses how much source one repository may put into its
// Zoekt index. Repositories over it use ripgrep and the native search instead.
// Choosing again lets a repository that was too large try its index again.
func (a *app) indexLimitSelect() {
	options := make([]string, 0, len(codeSearchIndexLimitChoicesGiB))
	for _, gib := range codeSearchIndexLimitChoicesGiB {
		if gib == 0 {
			continue
		}
		options = append(options, indexLimitLabel(gib))
	}
	if a.settingsUI.indexLimitChoice == "" || !slices.Contains(options, a.settingsUI.indexLimitChoice) {
		a.settingsUI.indexLimitChoice = indexLimitLabel(a.settings.CodeSearchIndexLimitGiB)
	}
	before := a.settingsUI.indexLimitChoice
	// The same row as the usage figures above: the title, an info badge that
	// carries the explanation, and the control at the end.
	const label = "Index size limit"
	const description = "The most source content one repository may put into its search index. Larger repositories use ripgrep instead. The index on disk is several times bigger than the source it covers."
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinHeight(36)).Children(func() {
		ui.Text(tr(label)).Style(s.FontWeight(s.Bold))
		cacheInfoBadge(label, description)
		ui.Box().Style(s.Grow(1))
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep a.settingsUI.indexLimitChoice in a *ui.Signal and pass it
		recordedInput(ui.Select(&a.settingsUI.indexLimitChoice, options)).Label(tr("Index size limit per repository")).Style(s.Width(130))
	})
	if a.settingsUI.indexLimitChoice == before {
		return
	}
	a.applyIndexLimitChoice(a.settingsUI.indexLimitChoice)
}

// applyIndexLimitChoice makes a chosen size the budget and stores it.
func (a *app) applyIndexLimitChoice(label string) {
	gib := -1
	for _, choice := range codeSearchIndexLimitChoicesGiB {
		if choice != 0 && indexLimitLabel(choice) == label {
			gib = choice
		}
	}
	if gib < 0 {
		return
	}
	if gib == defaultCodeSearchIndexLimitGiB {
		gib = 0
	}
	a.settings.CodeSearchIndexLimitGiB = gib
	setCodeSearchIndexLimitGiB(gib)
	a.settingsChanged()
	// A repository that was over the old budget may fit this one: look again.
	if state := &a.code.searchIndex; state.status == codeSearchIndexUnavailable {
		state.status = codeSearchIndexMissing
		state.requested = false
		a.ensureCodeSearchIndex()
	}
}

func cacheInfoBadge(label, description string) {
	// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Width(20), s.Height(20), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.08))).
		Role(ui.RoleImage).Label(trf("%s information", tr(label))).Tooltip(tr(description)).Children(func() {
		ui.Icon(infoIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
	})
}

func (a *app) appearanceSettings() {
	settingsSection(func() {
		settingsGroup(themeIcon, "Appearance", "Color, language, and your Home screen")
		settingRow("Language", "Language of the interface", func() {
			a.languageSelect()
		})
		settingRow("Theme", "Palettes for the whole window", func() {
			a.themeSelectButton()
			iconTextButton("Customize", "Build your own theme with a color picker", themeIcon, false, a.openThemeEditor)
		})
		a.themePreview()
		settingRow("Accent color", "Buttons and highlights", func() {
			a.accentPicker()
		})
		ui.Divider()
		settingRow("Home background", "An image behind the repository picker", func() {
			enabled := !a.settings.HomeBackgroundDisabled
			toggle := func() {
				if settingsSwitch("Enable Home background", "Show or hide the chosen image without removing it", &enabled) {
					a.settings.HomeBackgroundDisabled = !enabled
					a.settingsChanged()
				}
			}
			choose := func() {
				iconTextButton("Choose image", "Choose a PNG, JPEG, GIF, WebP, or BMP image, up to 10 MiB",
					fileImageIcon, false, a.browseHomeBackground)
			}
			if a.settings.HomeBackgroundPath == "" {
				toggle()
				choose()
				return
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				a.homeBackgroundPreview()
				ui.Column().Style(s.Gap(8)).Children(func() {
					toggle()
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
						choose()
						iconTextButton("Remove", "Remove the Home background", trashIcon, false,
							a.removeHomeBackground)
					})
				})
			})
		})
		settingRow("Recent repositories", "Show the recently opened list on Home", func() {
			shown := !a.settings.HomeRecentHidden
			if settingsSwitch("Show recent repositories", "Hide the list to see the whole Home image", &shown) {
				a.settings.HomeRecentHidden = !shown
				a.settingsChanged()
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.settings.HomeBackgroundPath != "" {
			settingRow("Background opacity", "How strongly the Home image shows", func() {
				ui.Textf("%.0f%%", a.settings.HomeBackgroundOpacity*100).
					Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
				// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep a.settings.HomeBackgroundOpacity in a *ui.Signal and pass it
				slider := recordedInput(ui.Slider(&a.settings.HomeBackgroundOpacity, 0.05, 1)).
					Step(0.01).Style(s.Width(180)).Label(tr("Home image opacity")).
					Tooltip(tr("Adjust the Home image's opacity"))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if slider.Changed() {
					a.settingsChanged()
				}
			})
			settingRow("Panel opacity", "How solid the Home panels are over the image", func() {
				ui.Textf("%.0f%%", normalizeHomePanelOpacity(a.settings.HomePanelOpacity)*100).
					Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
				// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep a.settings.HomePanelOpacity in a *ui.Signal and pass it
				slider := recordedInput(ui.Slider(&a.settings.HomePanelOpacity, 0.1, 1)).
					Step(0.01).Style(s.Width(180)).Label(tr("Home panel opacity")).
					Tooltip(tr("Adjust the Home panels' opacity"))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if slider.Changed() {
					a.settingsChanged()
				}
			})
		}
	})
}

// homeBackgroundPreview reuses Home's decoded bitmap rather than reading the
// selected file again while the dialog repaints. Its compact size leaves the
// whole Appearance page visible; Wrap on the setting row handles narrow windows.
func (a *app) homeBackgroundPreview() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.settingsUI.homeBackground != nil && a.settingsUI.homeBackgroundPath == a.settings.HomeBackgroundPath {
		ui.Image(a.settingsUI.homeBackground).Fit(ui.Cover).Style(s.Width(138), s.Height(62), s.Radius(theme.Radius+2)).Role(ui.RoleImage).Label(tr("Home background preview")).
			Tooltip(a.settings.HomeBackgroundPath)
		return
	}
	// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(138), s.Height(62), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Background(s.Palette.
		Surface.Alpha(0.6)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.BorderStyle(s.Dashed), s.Radius(theme.Radius+2)).Children(func() {
		ui.Icon(fileImageIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
		ui.Text(tr("Preparing preview…")).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.
			TextMuted))
	})
}

// typographyGroup keeps one typography domain inside its own card. The small
// inner indent makes the controls belong to the heading without flattening
// interface, code, and shared layout into one long form.
func typographyGroup(title, hint string, content func()) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Gap(12), s.Padding(14), s.Background(s.Palette.Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius+5)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
			ui.Text(tr(hint)).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted))
		})
		ui.Column().Style(s.Gap(12), s.Padding(0, 4)).Children(content)
	})
}

func (a *app) typographySettings() {
	settingsSection(func() {
		settingsGroup(fontIcon, "Typography and layout", "Comfortable text and spacing, everywhere")
		typographyGroup("Interface", "Menus, labels, and controls", func() {
			settingRow("Interface font size", "Text size in controls and panes", func() {
				// TODO(mygo 1.0): ui.NumberInput takes a signal in 1.0, not a pointer: keep a.settings.FontSize in a *ui.Signal and pass it
				input := recordedInput(ui.NumberInput(&a.settings.FontSize, 9, 26, 1)).Label(trf("%s settings", tr("Interface font size")))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if input.Changed() {
					a.settingsChanged()
				}
			})
			settingRow("Interface font", "System is the desktop's font", func() {
				// TODO(mygo 1.0): ui.Combobox takes a signal in 1.0, not a pointer: keep a.settings.Font in a *ui.Signal and pass it
				selects := recordedInput(ui.Combobox(&a.settings.Font, fontChoices(a.settings.Font))).Style(s.Grow(1)).
					Label(tr("Search interface fonts"))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if selects.Changed() {
					a.settingsChanged()
				}
			})
			settingRow("Interface spacing", "Padding inside and between controls", func() {
				// TODO(mygo 1.0): ui.NumberInput takes a signal in 1.0, not a pointer: keep a.settings.Spacing in a *ui.Signal and pass it
				input := recordedInput(ui.NumberInput(&a.settings.Spacing, 2, 10, 1)).Label(trf("%s settings", tr("Interface spacing")))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if input.Changed() {
					a.settingsChanged()
				}
			})
		})
		typographyGroup("Code buffers", "Diffs, source files, conflicts, and blame", func() {
			settingRow("Buffer font size", "Text size in diffs and code buffers", func() {
				// TODO(mygo 1.0): ui.NumberInput takes a signal in 1.0, not a pointer: keep a.settings.BufferFontSize in a *ui.Signal and pass it
				input := recordedInput(ui.NumberInput(&a.settings.BufferFontSize, 9, 26, 1)).Label(trf("%s settings", tr("Buffer font size")))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if input.Changed() {
					a.settingsChanged()
				}
			})
			settingRow("Buffer font", "Diffs and code buffers; System is monospaced", func() {
				// TODO(mygo 1.0): ui.Combobox takes a signal in 1.0, not a pointer: keep a.settings.BufferFont in a *ui.Signal and pass it
				selects := recordedInput(ui.Combobox(&a.settings.BufferFont, fontChoices(a.settings.BufferFont))).Style(s.Grow(1)).
					Label(tr("Search buffer fonts"))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if selects.Changed() {
					a.settingsChanged()
				}
			})
			settingRow("Buffer line spacing", "Line height as a multiple of font size", func() {
				// TODO(mygo 1.0): ui.NumberInput takes a signal in 1.0, not a pointer: keep a.settings.BufferLineHeight in a *ui.Signal and pass it
				input := recordedInput(ui.NumberInput(&a.settings.BufferLineHeight, 1, 2.5, 0.1)).Label(trf("%s settings", tr("Buffer line spacing")))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if input.Changed() {
					a.settingsChanged()
				}
			})
		})
		typographyGroup("Layout", "Button and panel rounding", func() {
			settingRow("Corner radius", "Button and panel rounding", func() {
				// TODO(mygo 1.0): ui.NumberInput takes a signal in 1.0, not a pointer: keep a.settings.Radius in a *ui.Signal and pass it
				input := recordedInput(ui.NumberInput(&a.settings.Radius, 0, 20, 1)).Label(trf("%s settings", tr("Corner radius")))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if input.Changed() {
					a.settingsChanged()
				}
			})
		})
	})
}

var backgroundFetchIntervals = []int{1, 5, 15, 30, 60}

const backgroundFetchCustomChoice = -1

func backgroundFetchCustomInterval(minutes int) bool {
	if minutes <= 0 {
		return false
	}
	for _, preset := range backgroundFetchIntervals {
		if minutes == preset {
			return false
		}
	}
	return true
}

func (a *app) behaviorSettings() {
	c := ui.Current()
	settingsSection(func() {
		settingsGroup(commitIcon, "Behavior", "Diff reading, files, and keyboard controls")
		// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(c.Theme().Radius + 5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Gap(12), s.Padding(15), s.Background(s.Palette.Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Radius(c.Theme().Radius+5)).Children(func() {
			settingRow("Conflict and hunk buttons", "Choose icons, icons with labels, or guided conflict resolution", func() {
				// TODO(mygo 1.0): ui.Segmented takes a signal in 1.0, not a pointer: keep a.settingsUI.conflictActionStyleChoice in a *ui.Signal and pass it
				choice := recordedInput(ui.Segmented(&a.settingsUI.conflictActionStyleChoice, tr("Icons"), tr("Icons + labels"), tr("Guided"))).
					Label(tr("Conflict and hunk button style")).
					Tooltip(tr("Show conflict and Changes hunk actions as icons, icons with labels, or labeled actions with step-by-step guidance"))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if choice.Changed() {
					a.settings.ConflictActionStyle = conflictActionStyleForChoice(a.settingsUI.conflictActionStyleChoice)
					a.settingsChanged()
				}
			})
			ui.Divider()
			rows := settingsSwitch("Show diffs side by side", "", &a.settings.DiffSplit)
			if rows {
				a.applySettingsChange()
				// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
				c.Invalidate()
			}
			wrap := settingsSwitch("Wrap long diff lines", "", &a.settings.DiffWrap)
			if wrap {
				a.settings.DiffWrapConfigured = true
				a.applySettingsChange()
				c.Invalidate()
			}
			if settingsSwitch("Mark moved lines in diffs", "", &a.settings.ShowMovedLines) {
				a.applySettingsChange()
				c.Invalidate()
			}
			highlightChanges := !a.settings.NoHighlightChanges
			if settingsSwitch("Highlight changed files and folders", "Color the names of uncommitted files, and the folders that hold them, in the Code file tree", &highlightChanges) {
				a.settings.NoHighlightChanges = !highlightChanges
				a.applySettingsChange()
				c.Invalidate()
			}
			foldFolders := !a.settings.NoFoldSingleFolders
			if settingsSwitch("Fold folders that hold only one folder", "", &foldFolders) {
				a.settings.NoFoldSingleFolders = !foldFolders
				a.applySettingsChange()
				c.Invalidate()
			}
			untracked := settingsSwitch("Ignore untracked files", "", &a.settings.IgnoreUntracked)
			if untracked {
				a.applySettingsChange()
				c.Invalidate()
			}
			a.hotkeysSwitch()
			if settingsSwitch("Reopen my repositories when the app starts", "Remember the open repository tabs, and open them all again the next time the app starts", &a.settings.RestoreTabs) {
				a.applySettingsChange()
				c.Invalidate()
			}
			ui.Divider()
			a.closeBehaviorSetting()
			ui.Divider()
			a.safetyJournalSetting()
			ui.Divider()
			ui.Text(tr("Background fetch")).Style(s.FontWeight(s.Bold))
			// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Fetches every remote while the window is open so branches, ahead/behind counts and tags stay current. Your working tree is not touched.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().FontSize-1), s.MaxWidth(480))
			fetchOn := a.settings.AutoFetchInterval > 0
			if settingsSwitch("Fetch remotes in the background", "", &fetchOn) {
				if fetchOn {
					a.settings.AutoFetchInterval = 5
					a.settingsUI.autoFetchChoice = 5
				} else {
					a.settings.AutoFetchInterval = 0
				}
				a.settings.AutoFetchConfigured = true
				a.applySettingsChange()
				c.Invalidate()
			}
			if fetchOn {
				a.backgroundFetchIntervalChoice()
			}
			if settingsSwitch("Prune stale remote-tracking branches on fetch", "", &a.settings.FetchPrune) {
				a.applySettingsChange()
				c.Invalidate()
			}
		})
	})
}

// backgroundFetchIntervalChoice replaces a column of preset buttons with one
// selector. Custom keeps the persisted interval in minutes and exposes a
// bounded numeric editor, so a user's existing non-preset value round-trips.
func (a *app) backgroundFetchIntervalChoice() {
	labels := make([]string, 0, len(backgroundFetchIntervals)+1)
	for _, minutes := range backgroundFetchIntervals {
		labels = append(labels, trf("%d min", minutes))
	}
	custom := tr("Custom")
	labels = append(labels, custom)
	current := custom
	if a.settingsUI.autoFetchChoice != backgroundFetchCustomChoice {
		current = trf("%d min", a.settings.AutoFetchInterval)
	}
	chosen := current
	// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
	recordedInput(ui.Select(&chosen, labels)).Style(s.Width(170)).
		Label(tr("Background fetch interval")).
		Tooltip(tr("Choose a preset or enter a custom interval in minutes"))
	if chosen != current {
		if chosen == custom {
			a.settingsUI.autoFetchChoice = backgroundFetchCustomChoice
		} else {
			for _, minutes := range backgroundFetchIntervals {
				if trf("%d min", minutes) == chosen {
					a.settingsUI.autoFetchChoice = minutes
					a.settings.AutoFetchInterval = minutes
				}
			}
		}
		a.settings.AutoFetchConfigured = true
		a.settingsChanged()
	}

	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		// The trigger and menu were built above so their change is applied
		// before deciding whether the custom field belongs in this frame.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.settingsUI.autoFetchChoice == backgroundFetchCustomChoice {
			minutes := float64(a.settings.AutoFetchInterval)
			// TODO(mygo 1.0): ui.NumberInput takes a signal in 1.0, not a pointer: keep minutes in a *ui.Signal and pass it
			input := recordedInput(ui.NumberInput(&minutes, 1, 24*60, 1)).Style(s.Width(140)).
				Label(tr("Custom fetch interval in minutes"))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if input.Changed() {
				a.settings.AutoFetchInterval = int(minutes)
				a.settings.AutoFetchConfigured = true
				a.settingsChanged()
			}
			ui.Text(tr("min")).Style(s.TextColor(s.Palette.TextMuted))
		}
	})
}

func (a *app) openCustomEditorForm() {
	a.settingsUI.customEditorFormOpen = true
	a.settingsUI.customEditorFormName = ""
	a.settingsUI.customEditorFormCommand = ""
	a.settingsUI.customEditorFormError = ""
}

func (a *app) closeCustomEditorForm() {
	a.settingsUI.closeCustomEditorForm()
}

func (a *app) submitCustomEditorForm() {
	editor := editorPreset{
		Name:    strings.TrimSpace(a.settingsUI.customEditorFormName),
		Command: strings.TrimSpace(a.settingsUI.customEditorFormCommand),
	}
	if editor.Name == "" || editor.Command == "" {
		a.settingsUI.customEditorFormError = tr("Enter an editor name and command line.")
		return
	}
	for _, preset := range a.allEditorPresets() {
		if strings.EqualFold(editor.Name, preset.Name) {
			a.settingsUI.customEditorFormError = tr("Enter a unique editor name.")
			return
		}
	}
	if !validExternalEditor(editor) {
		a.settingsUI.customEditorFormError = tr("Enter a valid single-line command.")
		return
	}
	a.settings.ExternalEditors = append(a.settings.ExternalEditors, editor)
	a.closeCustomEditorForm()
	a.settingsChanged()
}

func (a *app) customEditorForm() {
	c := ui.Current()
	if !a.settingsUI.customEditorFormOpen {
		return
	}
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Gap(12), s.Padding(15), s.Background(s.Palette.Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius+5)).Children(func() {
		ui.Text(tr("New external editor")).Style(s.FontWeight(s.Bold))
		settingRow("Editor name", "Shown in the external-editor menu", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.settingsUI.customEditorFormName in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.settingsUI.customEditorFormName)).Label(tr("Custom editor name")).
				Placeholder(tr("Editor name")).Style(s.Grow(1)).AutoFocus()
		})
		settingRow("Command line", "Command and arguments", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.settingsUI.customEditorFormCommand in a *ui.Signal and pass it
			input := recordedField(ui.TextInput(&a.settingsUI.customEditorFormCommand)).Label(tr("Custom editor command line")).
				Placeholder("my-editor --wait {{filename}}").Style(s.Grow(1))
			input.OnSubmit(func() {
				a.submitCustomEditorForm()
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.settingsUI.customEditorFormError != "" {
			ui.Text(a.settingsUI.customEditorFormError).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
		} else {
			ui.Text(tr("Use {{filename}} for the repository path and {{line}} for a line number.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		}
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(func() {
				a.closeCustomEditorForm()
			})
			navPrimaryButton(tr("Add editor")).OnClick(func() {
				a.submitCustomEditorForm()
			})
		})
	})
}

func (a *app) editorSettings() {
	c := ui.Current()
	settingsSection(func() {
		settingsGroup(fileCodeIcon, "Editor", "Built-in Code or an external program")
		builtIn := effectiveEditorCommand(a.settings.EditorCommand) == builtInEditorCommand
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !builtIn {
			settingRow("Editor command", "Fills in {{filename}} and {{line}}", func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.settings.EditorCommand in a *ui.Signal and pass it
				input := recordedField(ui.TextInput(&a.settings.EditorCommand)).
					Label(tr("Editor command")).
					Placeholder(vsCodeEditorCommand).Style(s.Grow(1))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if input.Changed() {
					a.settingsChanged()
				}
			})
		}
		settingRow("Presets", "Choose the editor buttons' destination", func() {
			for _, preset := range a.allEditorPresets() {
				chosen := effectiveEditorCommand(a.settings.EditorCommand) == preset.Command
				var button ui.Element
				if chosen {
					button = navPrimaryButton(tr(preset.Name))
				} else {
					button = navButton(tr(preset.Name))
				}
				// TODO(mygo 1.0): this handler changes a.settings.EditorCommand, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				button.Tooltip(preset.Command).OnClick(func() {
					a.settings.EditorCommand = preset.Command
					a.settingsChanged()
				})
			}
			flatIconButton("Add custom editor", "Add a custom external editor", plusIcon, 14, 4,
				a.settingsUI.customEditorFormOpen, a.openCustomEditorForm)
		})
		a.customEditorForm()
		explanation := "Repository cards and file actions use this command without changing your open repository."
		if builtIn {
			explanation = "Editor buttons open the Code page; file actions also open and reveal the selected file."
		}
		// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(tr(explanation)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().FontSize-1), s.MaxWidth(480))
		ui.Divider()
		a.searchExclusionSettings()
	})
}

func (a *app) codeEditorSettings() {
	a.ensureBuiltInEditorPreferences()
	settingsSection(func() {
		a.editorSettings()
		ui.Divider()
		a.builtInEditorPreferenceSettings()
		ui.Divider()
		a.editorShortcutSettings()
	})
}

func (a *app) builtInEditorPreferenceSettings() {
	c := ui.Current()
	// TODO(mygo 1.0): .FontSize(c.Theme().FontSize + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(tr("Built-in editor preferences")).Style(s.FontWeight(s.Bold), s.FontSize(c.Theme().FontSize+1))
	settingRow("Line numbers", "Absolute, relative, or hidden", func() {
		// TODO(mygo 1.0): ui.Combobox takes a signal in 1.0, not a pointer: keep a.settings.EditorLineNumbers in a *ui.Signal and pass it
		choice := recordedInput(ui.Combobox(&a.settings.EditorLineNumbers, []string{"on", "relative", "off"})).Label(tr("Line numbers"))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if choice.Changed() {
			a.settingsChanged()
		}
	})
	settingRow("Whitespace", "Choose which spaces and tabs are visible", func() {
		// TODO(mygo 1.0): ui.Combobox takes a signal in 1.0, not a pointer: keep a.settings.EditorWhitespace in a *ui.Signal and pass it
		choice := recordedInput(ui.Combobox(&a.settings.EditorWhitespace, []string{"selection", "none", "all", "trailing", "boundary"})).Label(tr("Whitespace"))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if choice.Changed() {
			a.settingsChanged()
		}
	})
	for _, item := range []struct {
		label string
		value *bool
	}{
		{"Wrap long lines", &a.settings.EditorWordWrap},
		{"Auto-close brackets and quotes", &a.settings.EditorAutoClose},
		{"Inlay hints", &a.settings.EditorInlayHints},
		{"Semantic highlighting", &a.settings.EditorSemanticHighlighting},
		{"Minimap", &a.settings.EditorMinimap},
		{"Sticky symbol header", &a.settings.EditorStickyScroll},
	} {
		if settingsSwitch(item.label, "", item.value) {
			a.settingsChanged()
		}
	}
	a.zoektSearchSettings()
}

// zoektSearchSettings is the per-repository opt-out for indexed search.
// It shares the Settings switch layout; only disabling asks for confirmation
// because that action also deletes this repository's index cache.
func (a *app) zoektSearchSettings() {
	if a.currentZoektRepositoryRoot() == "" {
		settingRow("Code search", tr("Open a repository to choose whether it uses Zoekt."), func() {})
		return
	}
	enabled := a.zoektCodeSearchEnabled()
	if settingsSwitch("Use Zoekt code search",
		"Zoekt builds a local full-text index of repository files to speed up Code Search. Disable it to use ripgrep or the built-in search and save disk space.", &enabled) {
		if enabled {
			a.enableZoekt()
		} else {
			a.confirmDisableZoekt()
		}
	}
}

// searchExclusionSettings edits one durable list shared by content search.
// Entries are folder names rather than globs, which makes their behavior
// consistent at every repository depth and across both backends.
func (a *app) searchExclusionSettings() {
	c := ui.Current()
	theme := c.Theme()
	ui.Text(tr("Search exclusions")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize+1))
	ui.Text(tr("Folders skipped by content search and by the search index")).
		Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.MaxWidth(480))
	// Folders of other people's code and generated files, recognized by their
	// names and by what they contain, so unknown ones are covered too.
	smart := !a.settings.SmartSearchSkipDisabled
	if settingsSwitch("Skip dependencies and generated folders automatically",
		"Leaves out folders such as third_party and generated, folders marked linguist-vendored or linguist-generated in .gitattributes, and whole upstream projects copied into the repository (a folder with its own license and configure or Kconfig step, such as a Linux kernel tree). Searching and indexing are faster; turn the switch off to search them.", &smart) {
		a.settings.SmartSearchSkipDisabled = !smart
		a.searchExclusionsChanged()
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(a.code.smartSkips) > 0 && smart {
		ui.Text(trf("Skipped in this repository: %s", strings.Join(a.code.smartSkips, ", "))).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.MaxWidth(560)).Selectable()
	}
	settingRow("Excluded folder", "A folder name matches at any depth; a path such as docs/archive matches one folder", func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.settingsUI.searchExcludedDirectoryDraft in a *ui.Signal and pass it
		input := recordedField(ui.TextInput(&a.settingsUI.searchExcludedDirectoryDraft)).
			Label(tr("New excluded folder")).Placeholder("node_modules").Style(s.Grow(1))
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		submitted := input.Submitted()
		added := false
		iconTextButtonState("Add", "Add this folder to the search exclusions", plusIcon, false,
			len(normalizeWorkspaceSearchExcludedDirectories([]string{a.settingsUI.searchExcludedDirectoryDraft})) == 0,
			func() { added = true })
		if !submitted && !added {
			return
		}
		name := normalizeWorkspaceSearchExcludedDirectories([]string{a.settingsUI.searchExcludedDirectoryDraft})
		if len(name) == 0 {
			return
		}
		a.settings.SearchExcludedDirectories = normalizeWorkspaceSearchExcludedDirectories(
			append(a.settings.SearchExcludedDirectories, name[0]))
		a.settingsUI.searchExcludedDirectoryDraft = ""
		a.searchExclusionsChanged()
	})
	settingsChoiceCard("Excluded folders", "Applied before searching", func() {
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(a.settings.SearchExcludedDirectories) == 0 {
				ui.Text(tr("No excluded folders")).Style(s.TextColor(s.Palette.TextMuted))
				return
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, directory := range a.settings.SearchExcludedDirectories {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				c.Key("search-exclusion:" + directory)
				button := navButtonBase().Style(s.Height(28), s.Padding(3, 8), s.Gap(6), s.Radius(theme.Radius), s.Background(s.Palette.
					Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border)).
					Label(trf("Remove excluded folder %s", directory)).
					Tooltip(trf("Stop excluding %s from content search", directory))
				button.Children(func() {
					ui.Text(directory).Style(s.SingleLine(true))
					ui.Icon(closeIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if button.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					button.Background(s.Palette.SurfaceHover)
				}
				// TODO(mygo 1.0): this handler changes a.settings.SearchExcludedDirectories, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				button.OnClick(func() {
					kept := make([]string, 0, len(a.settings.SearchExcludedDirectories)-1)
					for _, candidate := range a.settings.SearchExcludedDirectories {
						if candidate != directory {
							kept = append(kept, candidate)
						}
					}
					a.settings.SearchExcludedDirectories = kept
					a.searchExclusionsChanged()
				})
			}
		})
	})
	ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
		if len(a.settings.SearchExcludedDirectories) > 0 {
			iconTextButton("Clear list", "Allow content search in every folder", closeIcon, false, func() {
				a.settings.SearchExcludedDirectories = []string{}
				a.searchExclusionsChanged()
			})
		}
		iconTextButton("Restore defaults", "Restore the common generated and dependency folder exclusions", refreshIcon, false, func() {
			a.settings.SearchExcludedDirectories = defaultWorkspaceSearchExcludedDirectories()
			a.searchExclusionsChanged()
		})
	})
}

// settingsChoiceChip is the common enabled/disabled button used by Workspace
// selectors. A checkbox role preserves its accessible state without drawing a
// second, visually unrelated checkbox control beside the label.
func settingsChoiceChip(label, tooltip string, shown bool) ui.Element {
	c := ui.Current()
	theme := c.Theme()
	chip := navButtonBase().Style(s.Height(28), s.Padding(3, 8), s.Gap(6), s.Radius(theme.Radius), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.TextColor(s.Palette.
		TextMuted)).Role(ui.RoleCheckBox).Checked(shown).
		Label(label).Tooltip(tooltip)
	if shown {
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		chip.Background(s.Palette.Accent.Alpha(0.16)).Border(1, s.Palette.Accent.Alpha(0.45)).TextColor(s.Palette.Accent)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if chip.Hovered() {
		if shown {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			chip.Background(s.Palette.Accent.Alpha(0.24))
		} else {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			chip.Background(s.Palette.SurfaceHover)
		}
	}
	return chip
}

// settingsChoiceCard gives each related group of choices its own visual
// boundary and enough room to scan its heading independently.
func settingsChoiceCard(title, hint string, build func()) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(14), s.Background(s.Palette.
		Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius+4)).
		Children(func() {
			ui.Column().Style(s.Gap(3)).Children(func() {
				ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
				ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
			})
			build()
		})
}

// toolbarActionChoices edits one toolbar without requiring a visible action.
// Every button defaults on, including when older settings have no saved list.
func (a *app) toolbarActionChoices(actions []toolbarAction, hidden []string, labelFormat string, update func([]string)) {
	c := ui.Current()
	ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
		for _, action := range actions {
			action := action
			visible := toolbarActionVisible(hidden, action.id)
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			c.Key("toolbar-action:" + action.id)
			chip := settingsChoiceChip(trf(labelFormat, tr(action.label)), trf(labelFormat, tr(action.label)), visible)
			chip.Children(func() {
				ui.Icon(toolbarActionIcon(action.id)).Style(s.FontSize(14))
				ui.Text(tr(action.label)).Style(s.SingleLine(true))
			})
			chip.OnClick(func() {
				update(setToolbarActionVisible(hidden, actions, action.id, !visible))
				a.settingsChanged()
			})
		}
	})
}

func toolbarActionIcon(id string) *ui.SVG {
	switch id {
	case "palette":
		return searchIcon
	case "fetch":
		return fetchIcon
	case "pull":
		return pullIcon
	case "push":
		return pushIcon
	case "refresh":
		return refreshIcon
	case "editor":
		return fileCodeIcon
	case "theme":
		return themeIcon
	case "settings":
		return settingsIcon
	case "pull-requests":
		return pullRequestIcon
	case "activity":
		return historyIcon
	case "terminal":
		return terminalIcon
	case "keyboard-shortcuts":
		return keyboardIcon
	case "command-log":
		return logIcon
	default:
		return settingsIcon
	}
}

func (a *app) workspaceSettings() {
	c := ui.Current()
	settingsSection(func() {
		settingsGroup(worktreesIcon, "Workspace sections", "The tabs the sidebar lists")
		settingsChoiceCard("Sidebar tabs", "Click to toggle; drag to reorder", func() {
			ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
				a.workspaceSectionChips()
			})
			// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Keep the tools you use close at hand. At least one section always stays visible.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().FontSize-1), s.MaxWidth(480))
		})
		ui.Divider()
		settingsGroup(settingsIcon, "Toolbar buttons", "Choose which global actions stay visible")
		ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
			settingsChoiceCard("Header toolbar", "Repository, editor, and application actions", func() {
				a.toolbarActionChoices(headerToolbarActions, a.settings.HiddenHeaderActions, "Show %s in header", func(hidden []string) {
					a.settings.HiddenHeaderActions = hidden
				})
			})
			settingsChoiceCard("Status bar", "Command, pull request, terminal, and help actions", func() {
				a.toolbarActionChoices(statusToolbarActions, a.settings.HiddenStatusActions, "Show %s in status bar", func(hidden []string) {
					a.settings.HiddenStatusActions = hidden
				})
			})
		})
		ui.Divider()
		settingsGroup(terminalIcon, "Terminal", "Default layout for new terminal docks")
		settingRow("Default terminal position", "Where new terminal docks open", func() {
			for _, dock := range terminalDockChoices {
				dock := dock
				var button ui.Element
				if normalizeTerminalDock(a.settings.TerminalDock) == dock {
					button = navPrimaryButton(terminalDockName(dock))
				} else {
					button = navButton(terminalDockName(dock))
				}
				// TODO(mygo 1.0): this handler changes a.term.dock, a.settings.TerminalDock, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				button.Label(tr("Default terminal position") + ": " + terminalDockName(dock)).OnClick(func() {
					// A Settings default must not unexpectedly relocate an existing
					// dock. Freeze that tab's current edge before saving the default.
					if len(a.term.sessions) > 0 && a.term.dock == "" {
						a.term.dock = a.terminalDock()
					}
					a.settings.TerminalDock = dock
					a.settingsChanged()
				})
			}
		})
		alwaysDark := a.settings.TerminalAlwaysDark
		if settingsSwitch("Always use a dark terminal", "Keep the terminal dark when you switch to a light theme", &alwaysDark) {
			a.settings.TerminalAlwaysDark = alwaysDark
			a.settingsChanged()
		}
		ui.Divider()
		settingsGroup(appIcon, "Repository start", "Choose the first page for newly opened repositories")
		a.startSectionSelect()
	})
}

// startSectionSelect chooses the page a newly opened repository starts on, among
// the pages the sidebar shows.
func (a *app) startSectionSelect() {
	sections := a.visibleSections()
	labels := make([]string, 0, len(sections))
	current := a.repositoryStartSection()
	for _, section := range sections {
		labels = append(labels, tr(workspaceSections[section]))
	}
	if label := tr(workspaceSections[current]); slices.Contains(labels, label) {
		a.startSectionChoice = label
	} else if len(labels) > 0 {
		a.startSectionChoice = labels[0]
	}
	before := a.startSectionChoice
	settingRow("Start page", "The first page of a repository you open", func() {
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep a.startSectionChoice in a *ui.Signal and pass it
		recordedInput(ui.Select(&a.startSectionChoice, labels)).Label(tr("Start page")).Style(s.Grow(1))
	})
	if a.startSectionChoice == before {
		return
	}
	index := slices.Index(labels, a.startSectionChoice)
	if index < 0 {
		return
	}
	section := sections[index]
	a.settings.StartSection = workspaceSectionIDs[section]
	a.settings.OpenRepositoriesOnOverview = section == sectionOverview
	a.settings.OverviewStartConfigured = true
	a.settingsChanged()
}

func (a *app) updatesSettings() {
	c := ui.Current()
	info := a.updateInfo()
	settingRow("Version", "", func() {
		ui.Text(currentAppVersion()).Style(s.TextColor(s.Palette.TextMuted))
	})
	settingRow("Update status", "", func() {
		text, color := tr("Waiting for the first update check"), s.Palette.TextMuted
		switch {
		case info.AvailableVersion != "":
			text = trf("Version %s is available", info.AvailableVersion)
			color = s.Palette.Warning
		case !info.Enabled:
			text = tr("Updates are unavailable for this build")
		case !info.LastCheck.IsZero():
			text = trf("Up to date · checked %s", relTime(info.LastCheck.Unix()))
			color = s.Palette.Success
		}
		ui.Text(text).Style(s.TextColor(color))
	})
	settingRow("Repository", "", func() {
		ui.Link(projectRepositoryURL, "").OnClick(func() {
			if a.openExternalURL != nil {
				a.openExternalURL(projectRepositoryURL)
				return
			}
			// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
			c.Services().OpenURL(projectRepositoryURL)
		})
	})
}

// workspaceSectionChips toggles sidebar pages directly, keeping their state
// visible while users choose which pages to keep.
type workspaceSectionDrag struct{ id string }

func (a *app) workspaceSectionChips() {
	c := ui.Current()
	visible := a.visibleSections()
	var moveSource, moveTarget string
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, section := range a.orderedSections() {
		id := workspaceSectionIDs[section]
		shown := a.sectionVisible(section)
		last := shown && len(visible) == 1
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("workspace-section:" + id)
		chip := settingsChoiceChip(trf("Show %s", tr(workspaceSections[section])),
			tr("Click to toggle; drag to reorder"), shown).Drag(workspaceSectionDrag{id: id})
		if last {
			chip.Tooltip(tr("The workspace keeps at least one section"))
		}
		// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
		if dragged, over := ui.DragOver[workspaceSectionDrag](chip); over && dragged.id != id {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			chip.Background(s.Palette.Accent.Alpha(0.3)).Border(2, s.Palette.Accent)
		}
		// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
		if dragged, dropped := ui.Drop[workspaceSectionDrag](chip); dropped {
			moveSource, moveTarget = dragged.id, id
		}
		chip.Children(func() {
			ui.Icon(sectionIcons[section]).Style(s.FontSize(14))
			ui.Text(tr(workspaceSections[section])).Style(s.SingleLine(true))
		})
		chip.OnClick(func() {
			if last {
				return
			}
			a.setSectionVisible(section, !shown)
			a.settingsChanged()
		})
	}
	if moveSource != "" && a.moveWorkspaceSection(moveSource, moveTarget) {
		a.settingsChanged()
	}
}

// settingsSection groups the heading and rows of one settings part, so the
// modal can space the parts further apart than the rows inside them.
func settingsSection(build func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(build)
}

// languageSelect is the interface language drop-down: every supported
// language is listed by its own name, and the stored code follows the choice.
func (a *app) languageSelect() {
	names := make([]string, len(languageChoices))
	for index, choice := range languageChoices {
		names[index] = choice.Name
	}
	current := languageName(a.settings.Language)
	chosen := current
	// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
	recordedInput(ui.Select(&chosen, names)).Style(s.Grow(1))
	if chosen == current {
		return
	}
	for _, choice := range languageChoices {
		if choice.Name == chosen {
			a.settings.Language = choice.Code
			a.settingsChanged()
			return
		}
	}
}

// accentPicker starts with the palette's own color, then the colors that can
// replace it. One wrapping row lets the dialog's width choose the line breaks.
// Each swatch carries a check when it is the one in use, so the row answers
// without a name to read.
func (a *app) accentPicker() {
	c := ui.Current()
	theme := c.Theme()
	palette := themeForSettingsCached(appSettings{Theme: a.settings.Theme}, theme.Dark).Accent
	ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Wrap(true)).Children(func() {
		a.accentThemeSwatch(palette)
		for _, name := range accentNames {
			a.accentSwatch(name)
		}
		color := palette
		if chosen, ok := accentColor(a.settings.Accent); ok {
			color = chosen
		}
		if a.settingsUI.customAccent != color {
			a.settingsUI.customAccent = color
		}
		// TODO(mygo 1.0): ui.ColorWell takes a signal in 1.0, not a pointer: keep a.settingsUI.customAccent in a *ui.Signal and pass it
		well := recordedInput(ui.ColorWell(&a.settingsUI.customAccent)).
			Label(tr("Custom accent color")).Tooltip(tr("Choose a custom accent color"))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if well.Changed() {
			a.settingsUI.customAccent = s.RGB(a.settingsUI.customAccent.R, a.settingsUI.customAccent.G, a.settingsUI.customAccent.B)
			a.settings.Accent = formatCustomAccent(a.settingsUI.customAccent)
			a.settingsChanged()
		}
	})
}

// accentThemeSwatch is the way back to the palette's own accent: a dot of that
// color on the surface, since it is a rule rather than a color of our own.
func (a *app) accentThemeSwatch(color s.Color) {
	c := ui.Current()
	theme := c.Theme()
	chosen := a.settings.Accent == ""
	button := navButtonBase().Style(s.Width(26), s.Height(26), s.Radius(theme.Radius+4), s.Align(s.Center), s.Justify(s.Center))
	button.Label(tr("Theme color")).Tooltip(tr("Keep the palette's own accent"))
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	button.Background(s.Palette.Surface).Border(1, s.Palette.Border)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	if chosen {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		button.Border(2, s.Palette.Text)
	}
	button.Children(func() {
		ui.Box().Style(s.Width(11), s.Height(11), s.Radius(6), s.Background(color))
	})
	// TODO(mygo 1.0): this handler changes a.settings.Accent, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	button.OnClick(func() {
		a.settings.Accent = ""
		a.settingsChanged()
	})
}

// accentSwatch is one color of the accent row: the fill of buttons once it is
// chosen, with a check on it and a ring under the pointer.
func (a *app) accentSwatch(name string) {
	c := ui.Current()
	theme := c.Theme()
	color := accentChoices[name]
	chosen := a.settings.Accent == name
	button := navButtonBase().Style(s.Width(26), s.Height(26), s.Radius(theme.Radius+4), s.Align(s.Center), s.Justify(s.Center))
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	button.Label(tr(name)).Tooltip(tr(name)).Background(color)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() && !chosen {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		button.Border(2, s.Palette.Text.Alpha(0.5))
	}
	if chosen {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		button.Border(2, s.Palette.Text)
	}
	button.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if chosen {
			// TODO(mygo 1.0): .TextColor(accentText(color)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(commitIcon).Style(s.FontSize(14), s.TextColor(accentText(color)))
		}
	})
	// TODO(mygo 1.0): this handler changes a.settings.Accent, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	button.OnClick(func() {
		a.settings.Accent = name
		a.settingsChanged()
	})
}

// themePreview draws the chosen palette's own colors, so a theme can be
// judged without leaving the dialog.
func (a *app) themePreview() {
	c := ui.Current()
	preview := themeForSettingsCached(a.settings, c.Theme().Dark)
	settingRow("Palette", "The theme's own colors", func() {
		a.themeSwatch(preview.Background, "Background")
		a.themeSwatch(preview.Surface, "Surface")
		a.themeSwatch(preview.Border, "Border")
		a.themeSwatch(preview.Text, "Text")
		a.themeSwatch(preview.Accent, "Accent")
		a.themeSwatch(preview.Success, "Success")
		a.themeSwatch(preview.Warning, "Warning")
		a.themeSwatch(preview.Danger, "Danger")
	})
}

func (a *app) themeSwatch(color s.Color, label string) {
	c := ui.Current()
	theme := c.Theme()
	ui.Box().Style(s.Width(26), s.Height(20), s.Radius(theme.Radius), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(color)).Tooltip(tr(label))
}

func (a *app) confirmResetSettingsToDefaults() {
	if a.languageServerLifecycleBusy() {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Reset settings to defaults",
		message:      tr("Reset every setting to its default?"),
		detail:       tr("Custom themes, custom commands and SSH profiles are removed. Repository files and Git history are not changed."),
		confirmLabel: "Reset to defaults",
		destructive:  true,
		run:          a.resetSettingsToDefaults,
	})
}

func (a *app) resetSettingsToDefaults() {
	if a.languageServerLifecycleBusy() {
		return
	}
	a.invalidateHomeBackgroundWork()
	a.clearSSHProfileSecrets()
	a.closeSSHProfileForm()
	a.settings = defaultSettings()
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.loadGoLanguageServerDraft()
	a.applySettingsChange()
}

func (a *app) settingsFooter() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		iconButton("Reset to defaults", "Restore every setting", revertIcon,
			a.languageServerLifecycleBusy(), a.confirmResetSettingsToDefaults)
		ui.Box().Style(s.Grow(1))
		navPrimaryButton(tr("Done")).OnClick(func() {
			a.closeSettings()
		})
	})
}

// themeSelectButton is the Settings page's theme control: the same menu as the
// header's, with System, the light and dark themes in submenus and the custom
// ones, rather than one flat list of every palette.
func (a *app) themeSelectButton() {
	current := strings.TrimPrefix(a.settings.Theme, customThemePrefix)
	if current == "System" {
		current = tr("System")
	}
	button := navButton("").Style(s.Grow(1), s.Gap(8), s.Align(s.Center), s.Padding(6, 10))
	button.Label(tr("Theme")).Tooltip(trf("Choose a theme (currently %s)", a.settings.Theme))
	button.Children(func() {
		ui.Text(current).Style(s.Grow(1), s.SingleLine(true))
		ui.Icon(chevronDownIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	})
	button.PopoverMenuButton(func(m *ui.Menu) {
		a.themeMenuItems(m)
	})
}

var (
	activeGroupDotOnce sync.Once
	activeGroupDotIcon *mygo.MenuIcon
)

// activeGroupDot is the small dot shown at the left of a theme group that
// holds the active theme: the same mark a radio item gets, which a submenu
// item cannot show. It is made once, as menu icons are meant to be.
func activeGroupDot() ui.MenuIcon {
	activeGroupDotOnce.Do(func() {
		dot := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><circle cx="8" cy="8" r="2.4" fill="#000"/></svg>`))
		activeGroupDotIcon, _ = mygo.NewMenuIconSVG(dot, true)
	})
	if activeGroupDotIcon == nil {
		return nil
	}
	return activeGroupDotIcon
}

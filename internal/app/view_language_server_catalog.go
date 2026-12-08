package app

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) languageServerCatalog() {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		ui.Text(tr("Language Server Catalog")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize+1), s.Grow(1))
		flatIconButton("Add custom language server", "Add a custom language server", plusIcon, 15, 4,
			false, func() { a.openCustomLanguageServerForm("") })
	})
	ui.Text(tr("Search, download, update, and configure language servers managed by lazygitGo.")).
		Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.MaxWidth(560))
	// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.lsp.catalogQuery in a *ui.Signal and pass it
	recordedField(ui.SearchField(&a.lsp.catalogQuery)).Label(tr("Search language servers")).
		Placeholder(tr("Search by language, server, or command")).Style(s.MaxWidth(560))
	if a.lsp.customForm.Open {
		a.customLanguageServerEditor()
	}
	// Keep the search field fixed while the complete catalog scrolls on its own.
	// Filtered lists shrink to their contents instead of leaving a tall empty box.
	ui.ScrollView().Label(tr("Language server results")).Style(s.MaxHeight(420), s.Width(s.Fill)).Children(func() {
		for _, category := range []struct{ id, label string }{{"core", "CORE — Daily development"}, {"optional", "OPTIONAL — Enable per project"}, {"custom", "CUSTOM — User defined"}} {
			profiles := make([]languageServerProfile, 0)
			for _, profile := range languageServerProfilesWithSettings(a.settings.LanguageServers) {
				if profile.Category == category.id && languageServerCatalogMatches(profile, a.lsp.catalogQuery) {
					profiles = append(profiles, profile)
				}
			}
			if len(profiles) == 0 {
				continue
			}
			a.sortLanguageServerCatalogProfiles(profiles)
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Text(tr(category.label)).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted)).Margin(8, 0, 2)
			for _, profile := range profiles {
				a.languageServerCatalogRow(profile)
			}
		}
	})
}

func (a *app) toggleLanguageServerProfile(profile languageServerProfile, enabled bool) {
	if a.lsp.installing[profile.ID] || a.lsp.uninstalling[profile.ID] {
		return
	}
	a.invalidateLanguageServerTest()
	if enabled && !profile.Custom && !a.languageServerExecutableAvailable(profile) {
		// Expanded checkboxes are bound to their draft and have already changed
		// by the time they reach this shared guard. Roll those bindings back too.
		if profile.ID == goLanguageServerID {
			a.lsp.goEnabled = false
		} else if draft := a.lsp.drafts[profile.ID]; draft != nil {
			draft.Enabled = false
		}
		a.notify("warning", tr("Download required"), trf("Download %s first, or configure an installed executable.", profile.Name))
		return
	}
	if profile.ID == goLanguageServerID {
		a.lsp.goEnabled = enabled
		a.storeGoLanguageServerDraft()
		return
	}
	draft := a.lsp.drafts[profile.ID]
	if draft == nil {
		return
	}
	draft.Enabled = enabled
	a.storeAdditionalLanguageServerDraft(profile.ID)
}

func (a *app) customLanguageServerEditor() {
	c := ui.Current()
	theme := c.Theme()
	form := &a.lsp.customForm
	title := "Add custom language server"
	if form.ID != "" {
		title = "Edit custom language server"
	}
	ui.Column().Key("custom-language-server-form").Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(theme.Radius), s.Padding(10), s.Gap(8), s.MaxWidth(600)).Children(func() {
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep form.Name in a *ui.Signal and pass it
		recordedField(ui.TextInput(&form.Name)).Label(tr("Custom server name")).Placeholder("ty")
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep form.Description in a *ui.Signal and pass it
		recordedField(ui.TextInput(&form.Description)).Label(tr("Custom server description")).
			Placeholder(tr("Python type checking, navigation, and completion"))
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep form.Path in a *ui.Signal and pass it
		recordedField(ui.TextInput(&form.Path)).Label(tr("Custom server executables")).Placeholder("ty, /path/to/ty").
			Tooltip(tr("Comma-separated executables, tried in order"))
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep form.Arguments in a *ui.Signal and pass it
		ui.TextArea(&form.Arguments).Placeholder("server").Lines(2, 4).Label(tr("Custom server arguments"))
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep form.Probe in a *ui.Signal and pass it
		ui.TextArea(&form.Probe).Placeholder("--version").Lines(2, 4).Label(tr("Custom server version probe"))
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep form.Extensions in a *ui.Signal and pass it
		ui.TextArea(&form.Extensions).
			Placeholder(".py=python, .pyi=python").Lines(2, 4).Label(tr("Custom server file extensions"))

		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep form.DownloadURL in a *ui.Signal and pass it
		recordedField(ui.TextInput(&form.DownloadURL)).Label(tr("Custom server download URL")).
			Placeholder("https://pypi.org/project/ty/")
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep form.Enabled in a *ui.Signal and pass it
		recordedInput(ui.Checkbox(&form.Enabled, tr("Enable custom language server"))).Label(tr("Enable custom language server"))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if form.Error != "" {
			ui.Text(form.Error).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
		}
		ui.Row().Style(s.Gap(8)).Children(func() {
			save := navPrimaryButton(tr("Save custom language server")).Label(tr("Save custom language server"))
			save.OnClick(func() {
				a.saveCustomLanguageServer()
			})
			// TODO(mygo 1.0): this handler changes form.Open, form.Error, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			dialogSecondaryButton(tr("Cancel custom language server")).Label(tr("Cancel")).OnClick(func() {
				form.Open = false
				form.Error = ""
			})
		})
	})
}

func (a *app) languageServerCatalogProfileEnabled(profile languageServerProfile) bool {
	if profile.ID == goLanguageServerID {
		return a.lsp.goEnabled
	}
	draft := a.lsp.drafts[profile.ID]
	return draft != nil && draft.Enabled
}

func (a *app) sortLanguageServerCatalogProfiles(profiles []languageServerProfile) {
	slices.SortStableFunc(profiles, func(left, right languageServerProfile) int {
		leftEnabled := a.languageServerCatalogProfileEnabled(left)
		rightEnabled := a.languageServerCatalogProfileEnabled(right)
		if leftEnabled != rightEnabled {
			if leftEnabled {
				return -1
			}
			return 1
		}
		if order := strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)); order != 0 {
			return order
		}
		return strings.Compare(left.ID, right.ID)
	})
}

func languageServerCatalogMatches(profile languageServerProfile, query string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	values := []string{profile.ID, profile.Name, profile.Program, profile.Description}
	for extension, language := range profile.Extensions {
		values = append(values, extension, language)
	}
	for filename, language := range profile.Filenames {
		values = append(values, filename, language)
	}
	return slices.ContainsFunc(values, func(value string) bool { return strings.Contains(strings.ToLower(value), query) })
}

func (a *app) languageServerCatalogRow(profile languageServerProfile) {
	c := ui.Current()
	theme := c.Theme()
	enabled := a.languageServerCatalogProfileEnabled(profile)
	installing := a.lsp.installing[profile.ID]
	uninstalling := a.lsp.uninstalling[profile.ID]
	busy := installing || uninstalling
	owned := a.ownedManagedLanguageServer(profile.ID)
	selected := a.lsp.catalogSelected == profile.ID
	ui.Column().Key("lsp-catalog-"+profile.ID).Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(theme.Radius), s.Padding(10), s.Gap(8), s.Margin(0, 0, 10, 0), s.MaxWidth(600)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(profile.Name).Style(s.FontWeight(s.Bold))
					status := tr("Not configured")
					color := s.Palette.TextMuted
					if uninstalling {
						status, color = tr("Removing…"), s.Palette.Warning
					} else if installing {
						status, color = tr("Installing…"), s.Palette.Warning
					} else if enabled {
						status, color = tr("Enabled"), s.Palette.Success
					}
					ui.Text(status).Style(s.TextColor(color), s.FontSize(theme.FontSize-1))
				})
				ui.Text(languageServerProfileDescription(profile)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
				source := languageServerDownloadURLs[profile.ID]
				if profile.Custom {
					source = profile.DownloadURL
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if source != "" {
					label := strings.TrimPrefix(strings.TrimPrefix(source, "https://"), "www.")
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(tr("Download source:")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2))
						recordedInput(ui.Link(label, source)).Style(s.FontSize(theme.FontSize - 2)).
							Label(tr("Open download source") + ": " + profile.Name).Tooltip(source)
					})
				}
				ui.Text(strings.TrimSpace(profile.Program+" "+strings.Join(profile.Arguments, " "))).
					Style(s.Font("monospace"), s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if uninstalling {
				ui.Spinner().Label(trf("Removing %s", profile.Name))
			} else if installing {
				ui.Spinner().Label(trf("Installing %s", profile.Name))
			}
			toggleLabel, toggleIcon := trf("Enable %s", profile.Name), switchIcon
			if enabled {
				toggleLabel, toggleIcon = trf("Disable %s", profile.Name), switchOnIcon
			}
			flatToggleIconButton(toggleLabel, toggleLabel, toggleIcon, 16, 4, enabled, func() {
				a.toggleLanguageServerProfile(profile, !enabled)
			})
			if !profile.Custom {
				installLabel, installIcon := "Download", downloadIcon
				if enabled && a.languageServerExecutableAvailable(profile) {
					installLabel, installIcon = "Update", updateIcon
				}
				flatIconButton(installLabel+" "+profile.Name, installLabel+" "+profile.Name, installIcon, 14, 6,
					busy, func() { a.installLanguageServer(profile.ID) })
			}
			removeLabel := trf("Remove managed %s", profile.Name)
			flatIconButton(removeLabel, removeLabel, trashIcon, 14, 6,
				busy || !owned, func() { a.removeManagedLanguageServer(profile.ID) })
			flatIconButton("Configure "+profile.Name, "Configure "+profile.Name, settingsIcon, 14, 6,
				busy, func() {
					if selected {
						a.lsp.catalogSelected = ""
					} else {
						a.lsp.catalogSelected = profile.ID
					}
				})
		})
		if selected {
			a.languageServerCatalogConfiguration(profile)
		}
	})
}

func (a *app) languageServerCatalogConfiguration(profile languageServerProfile) {
	c := ui.Current()
	if a.lsp.installing[profile.ID] || a.lsp.uninstalling[profile.ID] {
		return
	}
	if profile.Custom {
		ui.Row().Style(s.Gap(8)).Children(func() {
			iconTextButtonState("Edit custom definition", "Edit custom definition", editIcon, false, false, func() {
				a.openCustomLanguageServerForm(profile.ID)
			})
			iconTextButtonState("Remove custom server", "Remove custom server", trashIcon, false, false, func() {
				a.removeCustomLanguageServer(profile.ID)
			})
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if profile.ID == goLanguageServerID {
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.lsp.goEnabled in a *ui.Signal and pass it
		toggle := recordedInput(ui.Checkbox(&a.lsp.goEnabled, tr("Enable gopls"))).Label(tr("Enable Go (gopls)"))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if toggle.Changed() {
			a.toggleLanguageServerProfile(profile, a.lsp.goEnabled)
		}
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.lsp.goPath in a *ui.Signal and pass it
		path := recordedField(ui.TextInput(&a.lsp.goPath)).Label(trf("%s executable path", profile.Name)).
			Placeholder("gopls, /path/to/gopls").
			Tooltip(tr("Comma-separated executables, tried in order")).Style(s.Grow(1))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if path.Changed() {
			a.storeGoLanguageServerDraft()
		}
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.lsp.goArgs in a *ui.Signal and pass it
		arguments := ui.TextArea(&a.lsp.goArgs).
			Placeholder("-remote=auto").Lines(2, 5).Label(trf("%s arguments", profile.Name)).
			Style(s.Grow(1))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if arguments.Changed() {
			a.storeGoLanguageServerDraft()
		}
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.lsp.goFormatterCommand in a *ui.Signal and pass it
		formatter := recordedField(ui.TextInput(&a.lsp.goFormatterCommand)).Label(trf("%s formatter command", profile.Name)).
			Placeholder(tr("gofmt")).Tooltip(tr("Formatter reads source from stdin and writes formatted source to stdout; {{file}} is the current path."))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if formatter.Changed() {
			a.storeGoLanguageServerDraft()
		}
		testLabel := trf("Test %s", profile.Name)
		iconTextButtonState(testLabel, testLabel, terminalIcon, false,
			a.lsp.testBusy && a.lsp.testID == profile.ID, a.testGoLanguageServer)
		if a.lsp.testBusy && a.lsp.testID == profile.ID {
			ui.Spinner().Label(tr("Testing language server"))
		}
		if a.lsp.testResult != "" && a.lsp.testID == profile.ID {
			color := s.Palette.Danger
			if a.lsp.testOK {
				color = s.Palette.Success
			}
			// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(a.lsp.testResult).Style(s.TextColor(color), s.FontSize(c.Theme().FontSize-1))
		}
		return
	}
	draft := a.lsp.drafts[profile.ID]
	if draft == nil {
		return
	}
	// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep draft.Enabled in a *ui.Signal and pass it
	toggle := recordedInput(ui.Checkbox(&draft.Enabled, trf("Enable %s", profile.Name))).Label(trf("Enable %s", profile.Name))
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if toggle.Changed() {
		a.toggleLanguageServerProfile(profile, draft.Enabled)
	}
	// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep draft.Path in a *ui.Signal and pass it
	path := recordedField(ui.TextInput(&draft.Path)).Label(trf("%s executable path", profile.Name)).
		Placeholder(profile.Program + ", /path/to/" + profile.Program).
		Tooltip(tr("Comma-separated executables, tried in order")).Style(s.Grow(1))
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if path.Changed() {
		a.storeAdditionalLanguageServerDraft(profile.ID)
	}
	// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep draft.Arguments in a *ui.Signal and pass it
	arguments := ui.TextArea(&draft.Arguments).
		Placeholder(strings.Join(profile.Arguments, "\n")).Lines(2, 5).Label(trf("%s arguments", profile.Name)).
		Style(s.Grow(1))
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if arguments.Changed() {
		a.storeAdditionalLanguageServerDraft(profile.ID)
	}
	// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep draft.Formatter in a *ui.Signal and pass it
	formatter := recordedField(ui.TextInput(&draft.Formatter)).Label(trf("%s formatter command", profile.Name)).
		Placeholder(tr("prettier --stdin-filepath {{file}}")).Tooltip(tr("Formatter reads source from stdin and writes formatted source to stdout; {{file}} is the current path."))
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if formatter.Changed() {
		a.storeAdditionalLanguageServerDraft(profile.ID)
	}
	testLabel := trf("Test %s", profile.Name)
	iconTextButtonState(testLabel, testLabel, terminalIcon, false,
		a.lsp.testBusy && a.lsp.testID == profile.ID, func() { a.testLanguageServerProfile(profile.ID) })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.lsp.testResult != "" && a.lsp.testID == profile.ID {
		color := s.Palette.Danger
		if a.lsp.testOK {
			color = s.Palette.Success
		}
		// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(a.lsp.testResult).Style(s.TextColor(color), s.FontSize(c.Theme().FontSize-1))
	}
}

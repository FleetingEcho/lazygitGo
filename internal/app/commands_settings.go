package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// commandsSettings is the settings page for user-defined shell commands.
// Commands run from the repository root with the user's shell; the listed
// placeholders expand to the current selection.
func (a *app) commandsSettings() {
	c := ui.Current()
	theme := c.Theme()
	settingsSection(func() {
		settingsGroup(commandIcon, "Custom commands", "Your own keys for shell commands in this repository", func() {
			flatIconButton("Add command", "Add a custom command", plusIcon, 15, 5,
				a.settingsUI.customCommandFormOpen, func() { a.openCustomCommandForm(-1) })
		})
		a.customCommandForm()

		// Placeholders are small chips; what they stand for is in each tooltip.
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			ui.Text(tr("Placeholders")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, placeholder := range customCommandPlaceholderHelp() {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				c.Key("placeholder:" + placeholder.name)
				// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("{{"+placeholder.name+"}}").Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.Accent), s.SingleLine(true), s.Padding(1, 8), s.Radius(999), s.Background(s.Palette.
					Accent.Alpha(0.12))).
					Tooltip(placeholder.help)
			}
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.settings.CustomCommands) == 0 {
			// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(28), s.Align(s.Center), s.Background(s.Palette.
				Surface.Alpha(0.4)), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).Children(func() {
				ui.Icon(commandIcon).Style(s.FontSize(24), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("No commands yet")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Run a command from the palette with !, then save it, or add one here.")).
					Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.TextAlign(s.Center), s.MaxWidth(380))
				ui.Row().Style(s.Gap(8)).Children(func() {
					iconTextButton("Add command", "Add a custom command", plusIcon, false, func() { a.openCustomCommandForm(-1) })
				})
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := range a.settings.CustomCommands {
				i := i
				command := a.settings.CustomCommands[i]
				c.Key(fmt.Sprintf("custom-command:%d", i))
				// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(12), s.Align(s.Center), s.Padding(9, 12), s.Background(s.Palette.
					Surface.Alpha(0.5)), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border), s.Radius(theme.Radius+2)).Children(func() {
					ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
							ui.Text(command.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
							if key := customCommandDisplayKey(command.Key); key != "" {
								ui.Text(key).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Padding(0, 7), s.Radius(4), s.Background(s.Palette.
									SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Palette.
									Border), s.NoShrink(true))
							}
							for _, label := range customCommandContextLabels(command) {
								// TODO(mygo 1.0): .Background(s.Palette.TextMuted.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(label).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Padding(0, 7), s.Radius(999), s.Background(s.Palette.
									TextMuted.Alpha(0.12)), s.NoShrink(true))
							}
						})
						ui.Text(command.Command).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true)).Tooltip(command.Command)
					})
					flatIconButton("Edit command", "Edit this command", editIcon, 14, 5, false, func() {
						a.openCustomCommandForm(i)
					})
					flatIconButton("Remove command", "Remove this command", trashIcon, 14, 5, false, func() {
						a.settings.CustomCommands = append(a.settings.CustomCommands[:i], a.settings.CustomCommands[i+1:]...)
						a.settingsChanged()
					})
				})
			}
		})
		ui.Text(tr("Commands run in the repository root with your shell, never through a remote. Press : anywhere for a one-off command; its output goes to the command log (Ctrl+L).")).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.MaxWidth(620))
	})
}

// customCommandPlaceholderHelp is what each placeholder stands for; every
// value is shell-quoted when it is put into a command.
func customCommandPlaceholderHelp() []struct{ name, help string } {
	return []struct{ name, help string }{
		{"branch", tr("The current branch")},
		{"commit", tr("The selected commit, else HEAD")},
		{"file", tr("The selected changed file")},
		{"tag", tr("The selected tag")},
		{"stash", tr("The selected stash")},
		{"remote", tr("The selected remote")},
		{"root", tr("The repository root")},
	}
}

// customCommandContextLabels names where a command is active, nothing for the
// usual "everywhere".
func customCommandContextLabels(command customCommandSetting) []string {
	var labels []string
	for _, id := range command.Contexts {
		if id == "everywhere" {
			return nil
		}
		for _, context := range customCommandContexts {
			if context.id == id {
				labels = append(labels, tr(context.name))
			}
		}
	}
	return labels
}

func keyCapsule(key string) {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Height(22), s.Padding(0, 8), s.Align(s.Center), s.Background(s.Palette.
		SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(4), s.Width(54), s.Justify(s.Center)).Children(func() {
		ui.Text(key).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.Text))
	})
}

func (a *app) openCustomCommandForm(index int) {
	a.settingsUI.customCommandFormEdit = index
	a.settingsUI.customCommandFormError = ""
	if index < 0 || index >= len(a.settings.CustomCommands) {
		a.settingsUI.customCommandFormEdit = -1
		a.settingsUI.customCommandFormName = ""
		a.settingsUI.customCommandFormCommand = ""
		a.settingsUI.customCommandFormKey = ""
		a.settingsUI.customCommandFormContexts = []string{"everywhere"}
	} else {
		command := a.settings.CustomCommands[index]
		a.settingsUI.customCommandFormName = command.Name
		a.settingsUI.customCommandFormCommand = command.Command
		a.settingsUI.customCommandFormKey = command.Key
		a.settingsUI.customCommandFormContexts = append([]string{}, command.Contexts...)
	}
	a.settingsUI.customCommandFormOpen = true
}

func (a *app) closeCustomCommandForm() {
	a.settingsUI.closeCustomCommandForm()
}

func (a *app) customCommandFormContextChecked(id string) bool {
	for _, contextID := range a.settingsUI.customCommandFormContexts {
		if contextID == id {
			return true
		}
	}
	return false
}

func (a *app) toggleCustomCommandFormContext(id string, on bool) {
	if id == "everywhere" {
		if on {
			a.settingsUI.customCommandFormContexts = []string{"everywhere"}
			return
		}
		a.settingsUI.customCommandFormContexts = nil
		return
	}
	contexts := make([]string, 0, len(a.settingsUI.customCommandFormContexts)+1)
	for _, contextID := range a.settingsUI.customCommandFormContexts {
		if contextID != "everywhere" && contextID != id {
			contexts = append(contexts, contextID)
		}
	}
	if on {
		contexts = append(contexts, id)
	}
	if len(contexts) == 0 {
		contexts = []string{"everywhere"}
	}
	a.settingsUI.customCommandFormContexts = contexts
}

func (a *app) submitCustomCommandForm() {
	name := strings.TrimSpace(a.settingsUI.customCommandFormName)
	command := strings.TrimSpace(a.settingsUI.customCommandFormCommand)
	key := strings.ToLower(strings.TrimSpace(a.settingsUI.customCommandFormKey))
	if command == "" {
		a.settingsUI.customCommandFormError = tr("Enter the command to run.")
		return
	}
	if key != "" {
		if _, _, ok := parseCustomCommandKey(key); !ok {
			a.settingsUI.customCommandFormError = tr("That shortcut is not recognized. Use keys like ctrl+g, shift+f2, or f9.")
			return
		}
	}
	if name == "" {
		name = firstLine(command)
	}
	for index, other := range a.settings.CustomCommands {
		if index != a.settingsUI.customCommandFormEdit && strings.EqualFold(strings.TrimSpace(other.Name), name) {
			a.settingsUI.customCommandFormError = trf("A command named “%s” already exists. Choose another name.", other.Name)
			return
		}
	}
	contexts := a.settingsUI.customCommandFormContexts
	if len(contexts) == 0 {
		contexts = []string{"everywhere"}
	}
	draft := customCommandSetting{Name: name, Command: command, Key: key, Contexts: contexts}
	if a.settingsUI.customCommandFormEdit >= 0 && a.settingsUI.customCommandFormEdit < len(a.settings.CustomCommands) {
		a.settings.CustomCommands[a.settingsUI.customCommandFormEdit] = draft
	} else {
		a.settings.CustomCommands = append(a.settings.CustomCommands, draft)
	}
	a.settings.CustomCommands = normalizeCustomCommands(a.settings.CustomCommands)
	a.closeCustomCommandForm()
	a.settingsChanged()
}

func (a *app) customCommandForm() {
	c := ui.Current()
	if !a.settingsUI.customCommandFormOpen {
		return
	}
	theme := c.Theme()
	title := "Add command"
	if a.settingsUI.customCommandFormEdit >= 0 {
		title = "Edit command"
	}
	// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Gap(10), s.Padding(15), s.Background(s.Palette.Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius+5)).Children(func() {
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
		settingRow("Name", "Shown in the commands menu and the shortcut list", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.settingsUI.customCommandFormName in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.settingsUI.customCommandFormName)).Label(tr("Name")).
				Placeholder(tr("Deploy preview")).Style(s.Grow(1))
		})
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, warning := range a.customCommandFormConflicts() {
			ui.Text(warning).Style(s.TextColor(s.Palette.Warning), s.FontSize(theme.FontSize-1), s.MaxWidth(560))
		}
		settingRow("Command", "Run with your shell in the repository root", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.settingsUI.customCommandFormCommand in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.settingsUI.customCommandFormCommand)).Label(tr("Command")).
				Placeholder(tr("git push origin HEAD:refs/for/main")).Style(s.Grow(1)).AutoFocus()
		})
		settingRow("Shortcut", "Optional. A key like ctrl+g, shift+f2 or f9", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.settingsUI.customCommandFormKey in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.settingsUI.customCommandFormKey)).Label(tr("Shortcut")).
				Placeholder(tr("ctrl+g")).Style(s.Grow(1))
		})
		ui.Text(tr("Active in")).Style(s.FontWeight(s.Bold))
		// The same chips as the sidebar's page choices, Everywhere first.
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, ctx := range customCommandContexts {
				ctx := ctx
				checked := a.customCommandFormContextChecked(ctx.id)
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				c.Key("command-context:" + ctx.id)
				chip := settingsChoiceChip(tr(ctx.name), tr("Click to toggle"), checked)
				chip.Children(func() {
					ui.Icon(customCommandContextIcon(ctx.id)).Style(s.FontSize(14))
					ui.Text(tr(ctx.name)).Style(s.SingleLine(true))
				})
				chip.OnClick(func() { a.toggleCustomCommandFormContext(ctx.id, !checked) })
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.settingsUI.customCommandFormError != "" {
			ui.Text(a.settingsUI.customCommandFormError).Style(s.TextColor(s.Palette.Danger))
		}
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(func() {
				a.closeCustomCommandForm()
			})
			label := "Add command"
			if a.settingsUI.customCommandFormEdit >= 0 {
				label = "Save command"
			}
			navPrimaryButton(tr(label)).OnClick(func() {
				a.submitCustomCommandForm()
			})
		})
	})
}

// customCommandFormConflicts lists what the command being edited clashes with:
// another command of the same name, one with the same shortcut, or the very
// same command line saved under another name.
func (a *app) customCommandFormConflicts() []string {
	name := strings.ToLower(strings.TrimSpace(a.settingsUI.customCommandFormName))
	command := strings.TrimSpace(a.settingsUI.customCommandFormCommand)
	key := strings.ToLower(strings.TrimSpace(a.settingsUI.customCommandFormKey))
	var warnings []string
	for index, other := range a.settings.CustomCommands {
		if index == a.settingsUI.customCommandFormEdit {
			continue
		}
		switch {
		case name != "" && strings.ToLower(strings.TrimSpace(other.Name)) == name:
			warnings = append(warnings, trf("A command named “%s” already exists. Choose another name.", other.Name))
		case key != "" && strings.ToLower(strings.TrimSpace(other.Key)) == key:
			warnings = append(warnings, trf("The shortcut %s is already used by “%s”.", key, other.Name))
		case command != "" && strings.TrimSpace(other.Command) == command:
			warnings = append(warnings, trf("The same command is already saved as “%s”.", other.Name))
		}
	}
	return warnings
}

// customCommandContextIcon is the icon of a place a command can be active in:
// the page's own icon, as the sidebar shows it.
func customCommandContextIcon(id string) *ui.SVG {
	switch id {
	case "everywhere":
		return appIcon
	case "diff":
		return diffUnifiedIcon
	}
	if section := slices.Index(workspaceSectionIDs, id); section >= 0 {
		return sectionIcons[section]
	}
	return appIcon
}

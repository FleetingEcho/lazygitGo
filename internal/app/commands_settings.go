package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// commandsSettings is the settings page for user-defined shell commands.
// Commands run from the repository root with the user's shell; the listed
// placeholders expand to the current selection.
func (a *app) commandsSettings() {
	// uiport: stub. Original: git show 6290ff7:internal/app/commands_settings.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/commands_settings.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/commands_settings.go
}

func (a *app) customCommandForm() {
	// uiport: stub. Original: git show 6290ff7:internal/app/commands_settings.go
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

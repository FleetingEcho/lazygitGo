package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// keyBinding is one line of the shortcut reference: the keys to press and
// what they do. keys is display text, so a combination and a pair of
// alternatives both fit in the single key chip beside the description.
type keyBinding struct {
	keys  string
	label string
	// id names a customizable action (see keyCommandRefs); it is empty for
	// the keys the window keeps for itself.
	id string
}

// keyBindingGroup keeps the reference readable by naming the part of the
// window each shortcut acts on: the same letter does different things in
// different sections.
type keyBindingGroup struct {
	title    string
	icon     *ui.SVG
	bindings []keyBinding
}

// keyBindingGroups is the shortcut reference in the order the app presents
// its parts: the gestures that work everywhere, the window-wide navigation,
// then each workspace section, and finally the forms.
func keyBindingGroups(customCommands ...customCommandSetting) []keyBindingGroup {
	return keyBindingGroupsFor(defaultKeyResolution(), customCommands)
}

// keyBindingGroupsFor is keyBindingGroups with the keys the user chose.
func keyBindingGroupsFor(keys keyResolution, customCommands []customCommandSetting) []keyBindingGroup {
	groups := []keyBindingGroup{
		{
			title: "Everywhere",
			icon:  keyboardIcon,
			bindings: []keyBinding{
				{keys: "Cmd/Ctrl+Shift+P", label: "Open Command Palette"},
				{keys: "Cmd/Ctrl+Shift+A", label: "Open Activity Center"},
				{keys: "Ctrl+` / Ctrl+~", label: "Toggle the terminal"},
				{keys: "Ctrl+F", label: "Search the active terminal"},
				{keys: "Tab / Shift+Tab", label: "Move between panels"},
				{keys: "j / k", label: "Move through a list"},
				{keys: "Shift+F10", label: "Open the selected item’s context menu"},
				{keys: "Escape", label: "Close a dialog or cancel the current step"},
			},
		},
		{
			title: "Tabs",
			icon:  newWindowIcon,
			bindings: []keyBinding{
				{keys: "Cmd/Ctrl+T", label: "Open a new tab or the picker"},
				{keys: "Cmd/Ctrl+W", label: "Close the active tab"},
				{keys: "Ctrl+Tab", label: "Switch to the next tab"},
				{keys: "Ctrl+Shift+Tab", label: "Switch to the previous tab"},
			},
		},
		{
			title: "Home",
			icon:  folderOpenIcon,
			bindings: []keyBinding{
				{keys: "C", label: "Clone a remote repository"},
				{keys: "Escape", label: "Cancel cloning or close the clone form"},
			},
		},
		{
			title: "Workspace",
			icon:  folderIcon,
			bindings: []keyBinding{
				{keys: "1 – 9", label: "Switch to a workspace section"},
				{keys: "0", label: "Switch to the last section"},
				{keys: "Up / Down", label: "Move through a list"},
				{keys: "Home / End", label: "Jump to the first or last item"},
				{keys: "PageUp / PageDown", label: "Move a page at a time"},
				{keys: "Enter", label: "Open the chosen item"},
			},
		},
		{title: "Changes", icon: stageIcon, bindings: []keyBinding{
			{keys: "F7 / Shift+F7", label: "Move to the next / previous conflict"},
			{keys: "Alt+1 / Alt+2", label: "Keep the current / ancestor conflict hunk"},
			{keys: "Alt+3 / Alt+4", label: "Keep the incoming conflict hunk / both hunks"},
			{keys: "Alt+Z", label: "Undo the last conflict resolution"},
		}},
		{title: "History and graph", icon: historyIcon},
		{title: "Branches", icon: branchesIcon},
		{title: "Remotes", icon: remotesIcon},
		{title: "Stash", icon: stashIcon},
		{title: "Tags", icon: tagsIcon},
		{title: "Worktrees", icon: worktreesIcon},
		{title: "Agent tasks", icon: fileBracesIcon},
		{title: "Submodules", icon: submodulesIcon},

		{
			title: "Forms",
			icon:  commitIcon,
			bindings: []keyBinding{
				{keys: "Tab / Shift+Tab", label: "Move focus between controls"},
				{keys: "Enter", label: "Submit the form"},
				{keys: "Escape", label: "Cancel the form"},
			},
		},
	}
	// Operation keys come from the same definitions that dispatch them.
	replacements := map[string][]keyBinding{}
	refs := keyCommandRefs()
	for i, command := range keyboardCommands() {
		replacements[command.group] = append(replacements[command.group],
			keyBinding{keys: keys.keys(refs[i]), label: command.label, id: refs[i].id})
	}
	// Window-wide actions come from their own table, in the Everywhere group.
	for _, ref := range refs[keyRefsGit+len(diffKeyboardCommands()):] {
		replacements["Everywhere"] = append(replacements["Everywhere"],
			keyBinding{keys: keys.keys(ref), label: ref.label, id: ref.id})
	}
	for i := range groups {
		if bindings, ok := replacements[groups[i].title]; ok {
			if groups[i].title == "Everywhere" {
				groups[i].bindings = append(groups[i].bindings, bindings...)
			} else {
				if groups[i].title == "Changes" {
					bindings = append(bindings, groups[i].bindings...)
				}
				groups[i].bindings = bindings
			}
			delete(replacements, groups[i].title)
		}
	}
	// Diff selection has its own focused-pane scope. Current-page help changes
	// Space's label for Custom Patch and hides its commands elsewhere.
	diffBindings := make([]keyBinding, 0, len(diffKeyboardCommands())+2)
	for i, command := range diffKeyboardCommands() {
		ref := refs[keyRefsGit+i]
		diffBindings = append(diffBindings, keyBinding{keys: keys.keys(ref), label: command.label, id: ref.id})
	}
	diffBindings = append(diffBindings, keyBinding{keys: "A", label: "Add hunk"}, keyBinding{keys: "B", label: "Review Custom Patch"})
	// Remote branches have their own scope rather than acting on the selected remote.
	groups = append(groups,
		keyBindingGroup{title: "Remote branches", icon: remotesIcon, bindings: replacements["Remote branches"]},
		keyBindingGroup{title: "Historical files", icon: historyIcon, bindings: replacements["Historical files"]},
		keyBindingGroup{title: "Diff review", icon: selectLinesIcon, bindings: diffBindings},
	)
	if len(customCommands) > 0 {
		bindings := make([]keyBinding, 0, len(customCommands))
		for _, command := range customCommands {
			keys := customCommandDisplayKey(command.Key)
			if keys == "" {
				keys = "menu"
			}
			bindings = append(bindings, keyBinding{keys: keys, label: command.Name})
		}
		groups = append(groups, keyBindingGroup{title: "Custom commands", icon: commandIcon, bindings: bindings})
	}
	return groups

}

func (a *app) openKeybindings() {
	a.keybindingsCurrentOnly = false
	a.keybindingsOpen = true
}

func (a *app) openCurrentKeybindings() {
	a.keybindingFilter = ""
	a.keybindingsCurrentOnly = true
	a.keybindingsScope = ""
	if a.state == stateReady {
		a.keybindingsScope = a.keyboardCurrentGroup
	}
	a.keybindingsOpen = true
}

func (a *app) closeKeybindings() {
	a.stopKeyRecording()
	a.keyEdit.editing = false
	a.keyEdit.searchByKey, a.keyEdit.searchChord, a.keyEdit.searchLabel = false, "", ""
	a.keybindingsOpen = false
	a.keybindingsCurrentOnly = false
	a.keybindingFilter = ""
}

// keybindingsModal is the shortcut reference: the gestures the app answers
// to, grouped by where they act, a field to narrow them, and the switch that
// turns every shortcut off for users who would rather click.
func (a *app) keybindingsModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

func (a *app) keybindingsHeader() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

func (a *app) keybindingsFilterField() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

// visibleKeyBindingGroups keeps ? focused on the current page. Navigation and
// global commands remain visible because they work alongside its row actions;
// F1 bypasses this filter and still lists every section.
func (a *app) visibleKeyBindingGroups() []keyBindingGroup {
	groups := append(keyBindingGroupsFor(a.keyResolution(), a.settings.CustomCommands), a.editorShortcutHelpGroup())
	if !a.keybindingsCurrentOnly {
		return groups
	}
	active := ""
	if a.state == stateReady {
		switch a.workspaceTab {
		case sectionHistory, sectionGraph:
			active = "History and graph"
		case sectionReflog:
			active = "Reflog"
		default:
			active = workspaceSections[a.workspaceTab]
		}
	}
	if a.keybindingsScope != "" {
		active = a.keybindingsScope
	}
	visible := make([]keyBindingGroup, 0, 4)
	for i, group := range groups {
		if group.title == "Custom commands" {
			// Custom commands can fire on any page; keep them visible in the
			// current-page view too.
			visible = append(visible, group)
			continue
		}
		editorActive := group.title == "Code editor" && a.state == stateReady &&
			a.workspaceTab == sectionCode
		if i < 2 || (a.state != stateReady && group.title == "Home") ||
			(a.state == stateReady && (group.title == "Workspace" || group.title == active)) || editorActive {
			if group.title == "Everywhere" && a.inlineConflictResultActive() {
				bindings := group.bindings[:0]
				for _, binding := range group.bindings {
					switch {
					case binding.id == "global/undo":
						binding.label = "Undo unsaved Result text, or the last hunk resolution when Result has no unsaved edits"
					case binding.id == "global/redo", binding.id == "git/Everywhere/Pull from the upstream branch",
						binding.id == "git/Everywhere/Push to the remote",
						binding.id == "git/Everywhere/Undo the latest eligible Git operation",
						binding.id == "git/Everywhere/Redo the latest undone Git operation":
						// Result owns its text/hunk history here; Git Operation Redo
						// and the Git actions on their own keys are not registered.
						continue
					}
					bindings = append(bindings, binding)
				}
				group.bindings = bindings
			}
			if group.title == "Changes" {
				group.bindings = a.contextualChangesBindings(group.bindings)
				group.bindings = append(group.bindings, a.changesActionHelp()...)
			}
			if group.title == "Diff review" {
				custom := a.customPatchActive()
				group.bindings = nil
				keys := a.keyResolution()
				for i, command := range diffKeyboardCommands() {
					if command.selection && !a.keyboardDiffCanSelect || command.changesHunk && !a.keyboardDiffCanMutateHunks {
						continue
					}
					label := command.label
					if custom && command.key == ui.KeySpace {
						label = "Add selected lines"
					}
					ref := keyCommandRefs()[keyRefsGit+i]
					group.bindings = append(group.bindings, keyBinding{keys: keys.keys(ref), label: label, id: ref.id})
				}
				if a.workspaceTab == sectionChanges && a.keyboardDiffCanMutateHunks && !a.diffFullscreen {
					if a.otherChangesDiffRow() >= 0 {
						group.bindings = append(group.bindings, keyBinding{keys: "Tab", label: "Switch between staged and unstaged diff"})
					}
					for i, command := range keyboardCommands() {
						if command.opensChangesCommitForm() {
							ref := keyCommandRefs()[i]
							group.bindings = append(group.bindings, keyBinding{keys: keys.keys(ref), label: command.label, id: ref.id})
						}
					}
				}
				if custom {
					group.bindings = append(group.bindings, keyBinding{keys: "A", label: "Add hunk"}, keyBinding{keys: "B", label: "Review Custom Patch"})
				}
			}
			visible = append(visible, group)
		}
	}
	return visible
}

// keybindingsBody draws the groups that still have a matching shortcut, and a
// quiet line when the filter matches nothing.
func (a *app) keybindingsBody() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

func (a *app) inlineConflictResultActive() bool {
	return a.state == stateReady && a.workspaceTab == sectionChanges && a.conflictSides == nil &&
		a.conflictState != nil && (a.conflictStageTab == 3 || a.conflictResolverActive())
}

// contextualChangesBindings lists only shortcuts registered by the active
// editor scope. Ordinary Changes commands do not leak into Result's modified
// conflict shortcuts, and ordinary files do not advertise unavailable Alt+1…4.
func (a *app) contextualChangesBindings(bindings []keyBinding) []keyBinding {
	conflictKeys := map[string]bool{
		"F7 / Shift+F7": true, "Alt+1 / Alt+2": true, "Alt+3 / Alt+4": true, "Alt+Z": true,
	}
	active := a.inlineConflictResultActive()
	kept := make([]keyBinding, 0, len(bindings))
	for _, binding := range bindings {
		if conflictKeys[binding.keys] == active {
			kept = append(kept, binding)
		}
	}
	return kept
}

// changesActionHelp explains action scope without inventing keyboard
// shortcuts. Empty keys render as explanatory rows, not as key chips.
func (a *app) changesActionHelp() []keyBinding {
	if a.conflictSides != nil {
		return []keyBinding{
			{label: "Mark resolved stages the file exactly as it is. Combined conflict diffs cannot use Stage hunk or Discard hunk; resolve the conflict or choose a whole-file action instead."},
		}
	}
	if a.conflictState != nil {
		return []keyBinding{
			{label: "Undo resolution restores Result to before the last hunk pick. It does not change the index or Git operation history; Undo can also reverse Restore initial conflict."},
			{label: "Restore initial conflict resets Result to the conflict first opened, including markers removed by earlier picks. It does not reset a branch, index, or commit."},
			{label: "Mark resolved stages the file exactly as it is. Combined conflict diffs cannot use Stage hunk or Discard hunk; resolve the conflict or choose a whole-file action instead."},
		}
	}
	return []keyBinding{
		{label: "Stage hunk applies only the current hunk to the index. Unstage hunk reverses only that index hunk and leaves its content in the working tree."},
		{label: "Discard hunk asks for confirmation, removes only the current working-tree hunk, leaves the index untouched, and can be undone with Ctrl+Z."},
	}
}

func matchingKeyBindings(group keyBindingGroup, filter string) []keyBinding {
	if filter == "" {
		return group.bindings
	}
	matches := make([]keyBinding, 0, len(group.bindings))
	for _, binding := range group.bindings {
		haystack := strings.ToLower(tr(group.title) + " " + binding.keys + " " + tr(binding.label))
		if strings.Contains(haystack, filter) {
			matches = append(matches, binding)
		}
	}
	return matches
}

// keyBindingRow is one shortcut: its keys in a chip, then what they do.
func (a *app) keyBindingRow(binding keyBinding) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

func (a *app) keybindingsFooter() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

// keyBindingEditRow is one customizable action while the dialog is in its
// customizing mode. The key to record sits where the chip does, so the
// descriptions stay in one column; the small buttons follow the description.
func (a *app) keyBindingEditRow(ref keyCommandRef, binding keyBinding) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

// keySwitchColumns is the room the select box and the on/off switch take at
// the start of a customizable row, kept empty on the rows that cannot change.
const keySwitchColumns = 70

// keySlotWidth fits the longest chord and the recording prompt.
const keySlotWidth = 150

func (a *app) keySlotRecorder(ref keyCommandRef, slot int, refused bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

// keyChipText draws a key in its chip. A single letter is easy to misread at
// the usual size, so it is drawn larger, and a capital (Shift and the letter)
// in bold, so p and P cannot be mistaken for each other.
func keyChipText(text string) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
	return *new(ui.Element)
}

func keyChipTextColor(text string, color s.Color) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
	return *new(ui.Element)
}

// keyActionCell gives a row's small buttons a fixed width, so the key boxes of
// rows with and without them line up.
func keyActionCell(content func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

// keyEditToggle is the header button that turns customizing on and off, so a
// key is never changed by an accidental click while reading the list.
func (a *app) keyEditToggle() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

// keySearchRecorder is the filter while it waits for a key press: the keys
// pressed become the filter, so a shortcut can be found by its keys and not
// only by its words.
func (a *app) keySearchRecorder() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

// normalizeChord puts a key's spelling in one form, so the keys pressed can be
// compared with the ones the list shows: a letter keeps its case (p and P are
// different keys), Shift and a letter is the capital, and the rest ignores case.
func normalizeChord(text string) string {
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, "Cmd/Ctrl", "Ctrl")
	text = strings.ReplaceAll(text, "Cmd", "Ctrl")
	if len(text) == 1 {
		return text
	}
	if rest, ok := strings.CutPrefix(text, "Shift+"); ok && len(rest) == 1 && rest[0] >= 'A' && rest[0] <= 'Z' {
		return rest
	}
	lower := strings.ToLower(text)
	if lower == "esc" {
		return "escape"
	}
	return lower
}

// bindingHasChord reports whether one of the keys a binding is shown with is
// the chord pressed; a binding lists alternatives separated by " / ".
func bindingHasChord(keys, chord string) bool {
	for _, alternative := range strings.Split(keys, " / ") {
		if normalizeChord(alternative) == chord {
			return true
		}
	}
	return false
}

// visibleShortcutIDs are the actions the dialog lists now, after the filter.
func (a *app) visibleShortcutIDs() []string {
	filter := strings.ToLower(strings.TrimSpace(a.keybindingFilter))
	seen := map[string]bool{}
	var ids []string
	for _, group := range a.visibleKeyBindingGroups() {
		for _, binding := range matchingKeyBindings(group, filter) {
			if _, ok := keyCommandRefByID(binding.id); ok && !seen[binding.id] {
				seen[binding.id] = true
				ids = append(ids, binding.id)
			}
		}
	}
	return ids
}

// keybindingsBulkBar switches several shortcuts on or off at once: tick rows
// (or take every row the filter leaves), then enable or disable the ticked.
func (a *app) keybindingsBulkBar() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_keybindings.go
}

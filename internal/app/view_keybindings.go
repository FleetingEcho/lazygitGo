package app

import (
	"fmt"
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
	c := ui.Current()
	if !a.keybindingsOpen {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(760), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(96)), s.Padding(22), s.Gap(14), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Keyboard shortcuts")).
				Children(func() {
					a.keybindingsHeader()
					ui.Divider()
					a.keybindingsFilterField()
					ui.Divider()
					ui.ScrollView().Style(s.Grow(1)).Children(func() {
						a.keybindingsBody()
					})
					ui.Divider()
					a.keybindingsFooter()
				})
			// Overlay commands, unlike the window registrations, keep working in
			// the modal's focus scope. This makes ? and F1 respond immediately
			// after the dialog's switch re-enables the keyboard.
			if !a.settings.DisableShortcuts && !c.FocusTakesText() && a.keyEdit.idle() {
				for _, b := range a.keysOf("global/shortcuts-page") {
					if a.onOverlayShortcut(back, b.mods, b.key, shortcut("keybindings/modal-current", boundKeyLabel(b), tr("Show shortcuts for the current page")), nil) {
						a.openCurrentKeybindings()
					}
				}
				for _, b := range a.keysOf("global/shortcuts-all") {
					if a.onOverlayShortcut(back, b.mods, b.key, shortcut("keybindings/modal-all", boundKeyLabel(b), tr("Open the complete shortcut list")), nil) {
						a.openKeybindings()
					}
				}
			}
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if (a.keyEdit.idle() && panel.PressedOutside()) || a.keyEdit.idle() && a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("keybindings/modal-close", "Escape", tr("Close a dialog or cancel the current step")), nil) {
				a.closeKeybindings()
			}
		})
	})
}

func (a *app) keybindingsHeader() {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Icon(keyboardIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Accent))
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(tr("Keyboard shortcuts")).Style(s.FontSize(19), s.FontWeight(s.Bold))
			subtitle := tr("Every action has a key. Type below to find the one you want.")
			if a.keybindingsCurrentOnly && a.state == stateReady {
				subtitle = trf("Shortcuts for %s and the actions available everywhere.", tr(workspaceSections[a.workspaceTab]))
			}
			ui.Text(subtitle).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		})
		a.keyEditToggle()
		iconButton("Close keyboard shortcuts", "Escape", closeIcon, false, a.closeKeybindings)
	})
}

func (a *app) keybindingsFilterField() {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Icon(searchIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.keyEdit.searchByKey {
			a.keySearchRecorder()
		} else {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.keybindingFilter in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.keybindingFilter)).
				Label(tr("Filter shortcuts")).
				Placeholder(tr("Type to filter shortcuts")).
				Style(s.Grow(1))
		}
		toggle := navButtonBase().Style(s.Padding(6), s.Radius(theme.Radius)).
			Label(tr("Find a shortcut by pressing it")).Tooltip(tr("Find a shortcut by pressing it"))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if a.keyEdit.searchByKey {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			toggle.Background(s.Palette.Accent.Alpha(0.18))
		} else if toggle.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			toggle.Background(s.Palette.SurfaceHover)
		}
		toggle.Children(func() { ui.Icon(keyboardIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent)) })
		// TODO(mygo 1.0): this handler changes a.keyEdit.searchByKey, a.keyEdit.searchChord, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		toggle.OnClick(func() {
			a.keyEdit.searchByKey = !a.keyEdit.searchByKey
			a.keyEdit.searchChord = ""
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.keyEdit.editing {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(infoIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(tr("Click a key to change it; the new key works at once. Backspace clears it, Escape cancels, and a key already in use is refused.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		})
	}
	if a.keyEdit.editing {
		a.keybindingsBulkBar()
	}
	issue := a.keyResolution().issue
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if issue != nil {
		ui.Text(trf("Some stored shortcuts were ignored: %s", issue.Error())).
			Style(s.TextColor(s.Palette.Warning), s.FontSize(theme.FontSize-1))
	}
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
	filter := strings.ToLower(strings.TrimSpace(a.keybindingFilter))
	shown := 0
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, group := range a.visibleKeyBindingGroups() {
			matches := matchingKeyBindings(group, filter)
			if a.keyEdit.searchByKey && a.keyEdit.searchChord != "" {
				pressed := make([]keyBinding, 0, len(matches))
				for _, binding := range matches {
					if bindingHasChord(binding.keys, a.keyEdit.searchChord) {
						pressed = append(pressed, binding)
					}
				}
				matches = pressed
			}
			if len(matches) == 0 {
				continue
			}
			shown += len(matches)
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
					ui.Icon(group.icon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
					ui.Text(tr(group.title)).Style(s.FontWeight(s.Bold), s.Grow(1))
					ui.Badge(fmt.Sprintf("%d", len(matches)))
				})
				for _, binding := range matches {
					a.keyBindingRow(binding)
				}
			})
		}
		if shown == 0 {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(24), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("No shortcut matches ") + strings.TrimSpace(a.keybindingFilter)).
					Style(s.TextColor(s.Palette.TextMuted))
			})
		}
	})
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
	c := ui.Current()
	theme := c.Theme()
	if ref, ok := keyCommandRefByID(binding.id); ok && a.keyEdit.editing {
		a.keyBindingEditRow(ref, binding)
		return
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Padding(4, 6)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.keyEdit.editing {
			ui.Box().Style(s.Width(keySwitchColumns), s.MinWidth(keySwitchColumns), s.Height(28))
		}
		if binding.keys == "" {
			ui.Icon(questionIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			ui.Text(tr(binding.label)).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
			return
		}
		// While customizing, the keys the window still keeps for itself are
		// dimmed, and spaced like the rows that can change.
		fixed := a.keyEdit.editing && binding.id == ""
		chip := ui.Box().Style(s.Width(150), s.Padding(3, 8), s.Radius(theme.Radius-1), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border))
		if fixed {
			chip.Tooltip(tr("This key is built in and cannot be changed yet"))
		}
		chip.Children(func() {
			if fixed {
				keyChipTextColor(binding.keys, s.Palette.TextMuted)
			} else {
				keyChipText(binding.keys)
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.keyEdit.editing {
			ui.Box().Style(s.Width(2*28), s.MinWidth(2*28), s.Height(28))
		}
		ui.Text(tr(binding.label)).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
	})
}

func (a *app) keybindingsFooter() {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		a.hotkeysSwitch()
		ui.Box().Style(s.Grow(1))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.keyEdit.editing {
			restore := navButton("").Style(s.Gap(6)).Label(tr("Restore all defaults")).
				Tooltip(tr("Remove every customized key and use the defaults again")).
				Disabled(len(a.settings.KeyBindings) == 0)
			restore.Children(func() {
				ui.Icon(revertIcon).Style(s.FontSize(14))
				ui.Text(tr("Restore defaults"))
			})
			restore.OnClick(func() {
				a.restoreCommandKeys()
			})
		}
		navPrimaryButton(tr("Done")).OnClick(func() {
			a.closeKeybindings()
		})
	})
}

// keyBindingEditRow is one customizable action while the dialog is in its
// customizing mode. The key to record sits where the chip does, so the
// descriptions stay in one column; the small buttons follow the description.
func (a *app) keyBindingEditRow(ref keyCommandRef, binding keyBinding) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key("key-edit:" + ref.id)
	bound := a.keysOf(ref.id)
	refused := a.keyEdit.errID == ref.id && a.keyEdit.err != ""
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(2, 6)).Children(func() {
			// Tick several actions to switch their shortcuts on or off together,
			// or use the switch to change just this one.
			selected := a.keyEdit.selected[ref.id]
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep selected in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if recordedInput(ui.Checkbox(&selected, "")).Label(trf("Select %s", tr(ref.label))).Tooltip(tr("Select for a bulk change")).Changed() {
				if a.keyEdit.selected == nil {
					a.keyEdit.selected = map[string]bool{}
				}
				if selected {
					a.keyEdit.selected[ref.id] = true
				} else {
					delete(a.keyEdit.selected, ref.id)
				}
			}
			enabled := !a.shortcutDisabled(ref.id)
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep enabled in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if recordedInput(ui.Switch(&enabled)).Label(trf("Enable %s", tr(ref.label))).Tooltip(tr("Turn this shortcut on or off")).Changed() {
				a.setShortcutsDisabled([]string{ref.id}, !enabled)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.keyEdit.recording == ref.id {
				a.keySlotRecorder(ref, 0, refused)
			} else {
				text := tr("Not set")
				if len(bound) > 0 {
					text = keyDefinitionChord(ref, bound[0])
				}
				borderColor := s.Palette.Border
				if refused {
					borderColor = s.Palette.Danger
				}
				button := navButtonBase().Style(s.Width(keySlotWidth), s.MinWidth(keySlotWidth), s.Height(30), s.Gap(6), s.Padding(3, 8), s.Radius(theme.Radius-1), s.Background(s.Palette.
					Surface), s.BorderWidth(1), s.BorderColor(borderColor)).
					Label(trf("Record shortcut for %s", tr(ref.label))).Tooltip(tr("Click, then press a shortcut"))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if button.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					button.Background(s.Palette.SurfaceHover)
				}
				button.Children(func() {
					ui.Icon(keyboardIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					keyChipText(text).Style(s.Ellipsis("…"), s.Grow(1))
				})
				button.OnClick(func() {
					a.beginKeyRecording(ref, 0)
				})
			}
			keyActionCell(func() {
				flatIconButton(trf("Clear %s shortcut", tr(ref.label)), "Remove this key so the action has none", trashIcon, 13, 4,
					len(bound) == 0, func() { a.setCommandKey(ref, 0, nil) })
			})
			keyActionCell(func() {
				if _, customized := a.settings.KeyBindings[ref.id]; customized {
					flatIconButton(trf("Reset %s shortcuts", tr(ref.label)), "Restore this action's default shortcuts", revertIcon, 13, 4, false, func() {
						a.resetCommandKey(ref)
					})
				}
			})
			ui.Text(tr(binding.label)).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if refused {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Text(a.keyEdit.err).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1)).Padding(0, 6, 4)
		}
	})
}

// keySwitchColumns is the room the select box and the on/off switch take at
// the start of a customizable row, kept empty on the rows that cannot change.
const keySwitchColumns = 70

// keySlotWidth fits the longest chord and the recording prompt.
const keySlotWidth = 150

func (a *app) keySlotRecorder(ref keyCommandRef, slot int, refused bool) {
	c := ui.Current()
	theme := c.Theme()
	border := s.Palette.Accent
	if refused {
		border = s.Palette.Danger
	}
	// TODO(mygo 1.0): .Background(border.Alpha(0.09)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	input := navButtonBase().Style(s.Width(keySlotWidth), s.MinWidth(keySlotWidth), s.Height(30), s.Gap(5), s.Padding(2, 7), s.BorderWidth(1), s.BorderColor(border), s.Radius(theme.Radius), s.Background(border.Alpha(0.09))).AutoFocus().
		Label(trf("Record shortcut for %s", tr(ref.label))).
		Tooltip(tr("Escape cancels; Backspace clears this shortcut"))
	input.Children(func() {
		ui.Icon(keyboardIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
		ui.Text(tr("Press a shortcut")).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
	})
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	input.HandleInput(func(event ui.InputEvent) bool {
		return a.keyCaptureEvent(ref, slot, event)
	})
}

// keyChipText draws a key in its chip. A single letter is easy to misread at
// the usual size, so it is drawn larger, and a capital (Shift and the letter)
// in bold, so p and P cannot be mistaken for each other.
func keyChipText(text string) ui.Element {
	return keyChipTextColor(text, s.Palette.Accent)
}

func keyChipTextColor(text string, color s.Color) ui.Element {
	c := ui.Current()
	theme := c.Theme()
	size := theme.FontSize - 1
	letter := len(text) == 1 && (text[0] >= 'a' && text[0] <= 'z' || text[0] >= 'A' && text[0] <= 'Z')
	if letter {
		size = theme.FontSize + 1
	}
	e := ui.Text(text).Style(s.FontSize(size), s.TextColor(color), s.SingleLine(true))
	if letter && text[0] <= 'Z' {
		// TODO(mygo 1.0): .Bold is an attribute now: put s.FontWeight(s.Bold) in the element's Style, given a signal or a function of the state
		e.Bold()
	}
	return e
}

// keyActionCell gives a row's small buttons a fixed width, so the key boxes of
// rows with and without them line up.
func keyActionCell(content func()) {
	ui.Row().Style(s.Width(28), s.MinWidth(28), s.Height(28), s.Justify(s.Center), s.Align(s.Center)).Children(content)
}

// keyEditToggle is the header button that turns customizing on and off, so a
// key is never changed by an accidental click while reading the list.
func (a *app) keyEditToggle() {
	c := ui.Current()
	theme := c.Theme()
	label := tr("Customize keys")
	if a.keyEdit.editing {
		label = tr("Finish customizing")
	}
	button := navButtonBase().Style(s.Padding(6), s.Radius(theme.Radius)).Label(label).Tooltip(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if a.keyEdit.editing {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.Accent.Alpha(0.18))
	} else if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.Children(func() {
		ui.Icon(editIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
	})
	// TODO(mygo 1.0): this handler changes a.keyEdit.editing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	button.OnClick(func() {
		a.keyEdit.editing = !a.keyEdit.editing
		a.stopKeyRecording()
	})
}

// keySearchRecorder is the filter while it waits for a key press: the keys
// pressed become the filter, so a shortcut can be found by its keys and not
// only by its words.
func (a *app) keySearchRecorder() {
	c := ui.Current()
	theme := c.Theme()
	text := tr("Press the shortcut you are looking for")
	color := s.Palette.TextMuted
	if a.keyEdit.searchLabel != "" {
		text, color = a.keyEdit.searchLabel, s.Palette.Accent
	}
	// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.09)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	input := navButtonBase().Style(s.Height(32), s.Gap(6), s.Padding(3, 10), s.Grow(1), s.BorderWidth(1), s.BorderColor(s.Palette.
		Accent), s.Radius(theme.Radius), s.Background(s.Palette.
		Accent.Alpha(0.09))).AutoFocus().
		Label(tr("Find a shortcut by pressing it")).Tooltip(tr("Escape stops searching by key; Backspace clears the keys"))
	input.Children(func() {
		ui.Icon(keyboardIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
		ui.Text(text).Style(s.TextColor(color), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
	})
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	input.HandleInput(func(event ui.InputEvent) bool {
		if event.Kind == ui.InputText || event.Kind == ui.InputCompose || event.Kind == ui.InputCommand {
			return true
		}
		if event.Kind != ui.InputKeyDown {
			return false
		}
		if event.Repeat {
			return true
		}
		key := event.Key
		if key == ui.KeyUnknown {
			key = event.PhysicalKey
		}
		switch {
		case key == ui.KeyUnknown:
			return true
		case key == ui.KeyEscape && event.Mods == 0:
			a.keyEdit.searchByKey, a.keyEdit.searchChord, a.keyEdit.searchLabel = false, "", ""
			return true
		case key == ui.KeyBackspace && event.Mods == 0:
			a.keyEdit.searchChord, a.keyEdit.searchLabel = "", ""
			return true
		case key == ui.KeyTab && event.Mods == 0:
			return false
		}
		b := boundKey{event.Mods, key}
		a.keyEdit.searchChord, a.keyEdit.searchLabel = normalizeChord(boundKeyLabel(b)), boundKeyLabel(b)
		return true
	})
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
	c := ui.Current()
	theme := c.Theme()
	chosen := make([]string, 0, len(a.keyEdit.selected))
	for id := range a.keyEdit.selected {
		chosen = append(chosen, id)
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Text(trf("%d selected", len(chosen))).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		// With every shown shortcut ticked, the same button unticks them.
		shown := a.visibleShortcutIDs()
		allShown := len(shown) > 0
		for _, id := range shown {
			if !a.keyEdit.selected[id] {
				allShown = false
				break
			}
		}
		toggleLabel, toggleTip := tr("Select all shown"), tr("Tick every shortcut the filter shows")
		if allShown {
			toggleLabel, toggleTip = tr("Unselect all"), tr("Untick every shortcut the filter shows")
		}
		// TODO(mygo 1.0): this handler changes a.keyEdit.selected, a.keyEdit.selected[id], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		navButton(toggleLabel).Tooltip(toggleTip).Disabled(len(shown) == 0).OnClick(func() {
			if a.keyEdit.selected == nil {
				a.keyEdit.selected = map[string]bool{}
			}
			for _, id := range shown {
				if allShown {
					delete(a.keyEdit.selected, id)
				} else {
					a.keyEdit.selected[id] = true
				}
			}
		})
		navButton(tr("Clear selection")).Disabled(len(chosen) == 0).OnClick(func() {
			a.keyEdit.selected = nil
		})
		navButton(tr("Enable selected")).Disabled(len(chosen) == 0).OnClick(func() {
			a.setShortcutsDisabled(chosen, false)
		})
		navButton(tr("Disable selected")).Disabled(len(chosen) == 0).OnClick(func() {
			a.setShortcutsDisabled(chosen, true)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if n := len(a.settings.DisabledKeys); n > 0 {
			ui.Text(trf("%d shortcuts are off", n)).Style(s.TextColor(s.Palette.Warning), s.FontSize(theme.FontSize-1))
		}
	})
}

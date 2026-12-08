package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// editorShortcutColumnWidth leaves room for the icon, spacing and the full
// recording prompt at the default theme size without wrapping it.
const editorShortcutColumnWidth = 168

func editorShortcutRecordLabel(action editorShortcutAction, slot int) string {
	if slot == 0 {
		return trf("Record primary shortcut for %s", tr(action.label))
	}
	return trf("Record secondary shortcut for %s", tr(action.label))
}

func (a *app) beginEditorShortcutRecording(action editorShortcutAction, slot int) {
	a.code.shortcutRecording = action.id
	a.code.shortcutSlot = slot
	a.code.shortcutError = ""
}

func (a *app) stopEditorShortcutRecording() {
	a.code.shortcutRecording = ""
	a.code.shortcutError = ""
}

func (a *app) setEditorShortcutBinding(action editorShortcutAction, slot int, binding *editor.Binding) {
	draft := cloneEditorShortcutOverrides(a.settings.EditorKeyBindings)
	if draft == nil {
		draft = make(map[string][]string)
	}
	_, customized := draft[action.id]
	raw := append([]string{}, draft[action.id]...)
	if !customized {
		raw = nil
		for _, fallback := range editorShortcutDefaults(action) {
			if text := editorShortcutChord(fallback); text != "" {
				raw = append(raw, text)
			}
		}
	}
	for len(raw) <= slot {
		raw = append(raw, "")
	}
	if binding == nil {
		raw = append(raw[:slot], raw[slot+1:]...)
	} else {
		text := editorShortcutChord(*binding)
		if text == "" {
			a.code.shortcutError = tr("This key cannot be used as a shortcut")
			return
		}
		previous := raw[slot]
		raw[slot] = text
		// Assigning an existing alternative to the other slot swaps the
		// bindings instead of duplicating or losing either alternative.
		for other := range raw {
			if other != slot && raw[other] == text && previous != "" {
				raw[other] = previous
				break
			}
		}
	}
	draft[action.id] = raw
	resolution := resolveEditorShortcutOverrides(draft)
	if resolution.issue != nil {
		a.code.shortcutError = resolution.issue.Error()
		return
	}
	a.code.shortcutRecording = ""
	a.code.shortcutError = ""
	a.settings.EditorKeyBindings = draft
	a.settingsChanged()
}

func (a *app) resetEditorShortcut(action editorShortcutAction) {
	draft := cloneEditorShortcutOverrides(a.settings.EditorKeyBindings)
	delete(draft, action.id)
	if resolution := resolveEditorShortcutOverrides(draft); resolution.issue != nil {
		a.code.shortcutError = resolution.issue.Error()
		return
	}
	a.settings.EditorKeyBindings = draft
	a.stopEditorShortcutRecording()
	a.settingsChanged()
}

func (a *app) restoreEditorShortcutDefaults() {
	a.settings.EditorKeyBindings = nil
	a.stopEditorShortcutRecording()
	a.settingsChanged()
}

func (a *app) editorShortcutCaptureEvent(action editorShortcutAction, slot int, event ui.InputEvent) bool {
	if a.code.shortcutRecording != action.id || a.code.shortcutSlot != slot {
		return false
	}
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
	if key == ui.KeyUnknown {
		return true
	}
	if key == ui.KeyEscape && event.Mods == 0 {
		a.stopEditorShortcutRecording()
		return true
	}
	if key == ui.KeyTab && event.Mods == 0 {
		a.stopEditorShortcutRecording()
		return false
	}
	if key == ui.KeyBackspace && event.Mods == 0 {
		a.setEditorShortcutBinding(action, slot, nil)
		return true
	}
	if key == ui.KeyEnter && event.Mods == 0 {
		return true
	}
	binding, err := parseEditorShortcut(editorShortcutChord(editor.Binding{Mods: event.Mods, Key: key}))
	if err != nil {
		a.code.shortcutError = err.Error()
		return true
	}
	a.setEditorShortcutBinding(action, slot, &binding)
	return true
}

func (a *app) editorShortcutSettings() {
	c := ui.Current()
	theme := c.Theme()
	resolution := resolveEditorShortcutOverrides(a.settings.EditorKeyBindings)
	title := ui.Text(tr("Keyboard shortcuts")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize+1))
	if a.settingsUI.revealShortcuts {
		title.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
		a.settingsUI.revealShortcuts = false
	}
	ui.Text(tr("Customize shortcuts for the focused code editor. Click a key, then press a new combination.")).
		Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
	// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(12), s.Background(s.Palette.Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius+5)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Icon(keyboardIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(tr("Editor key bindings")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Up to two shortcuts per action")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
			})
			reset := compactTextButton(navButton(tr("Restore defaults"))).
				Label(tr("Restore default editor shortcuts")).Tooltip(tr("Remove all customized editor shortcuts")).
				Disabled(len(a.settings.EditorKeyBindings) == 0)
			reset.OnClick(func() {
				a.restoreEditorShortcutDefaults()
			})
		})
		// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.code.shortcutQuery in a *ui.Signal and pass it
		filter := recordedField(ui.SearchField(&a.code.shortcutQuery)).Label(tr("Filter editor shortcuts")).
			Placeholder(tr("Filter editor shortcuts")).Style(s.Grow(1))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if filter.Changed() {
			a.code.shortcutRecording = ""
			a.code.shortcutError = ""
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if resolution.issue != nil {
			ui.Text(trf("Some stored shortcuts were ignored: %s", resolution.issue.Error())).
				Style(s.TextColor(s.Palette.Warning), s.FontSize(theme.FontSize-1))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.code.shortcutError != "" {
			ui.Text(a.code.shortcutError).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
		}
		a.editorShortcutHeader()
		query := strings.ToLower(strings.TrimSpace(a.code.shortcutQuery))
		visible := 0
		for _, action := range editorShortcutActions() {
			if query != "" && !strings.Contains(strings.ToLower(tr(action.label)), query) {
				continue
			}
			visible++
			a.editorShortcutSettingRow(action, resolution.byID[action.id])
		}
		if visible == 0 {
			ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(7), s.Padding(22)).Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(20), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("No editor shortcuts match this filter")).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
		}
	})
}

func (a *app) editorShortcutHeader() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Padding(0, 2, 3).Children(func() {
		ui.Text(tr("Action")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.Grow(1))
		ui.Text(tr("Primary")).Style(s.Width(editorShortcutColumnWidth), s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2))
		ui.Text(tr("Secondary")).Style(s.Width(editorShortcutColumnWidth), s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2))
		ui.Box().Style(s.Width(24))
	})
}

func (a *app) editorShortcutSettingRow(action editorShortcutAction, bindings []editor.Binding) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key("editor-shortcut-row:" + action.id)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(3, 2)).Children(func() {
		ui.Text(tr(action.label)).Style(s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
		for slot := 0; slot < 2; slot++ {
			bindingText := tr("Not set")
			if slot < len(bindings) {
				bindingText = editorShortcutDisplay(bindings[slot])
			}
			if slot == 1 && slot >= len(bindings) && len(bindings) == 0 {
				ui.Box().Style(s.Width(editorShortcutColumnWidth), s.MinWidth(editorShortcutColumnWidth), s.Height(30))
				continue
			}
			c.Key(fmt.Sprintf("editor-shortcut:%d", slot))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.code.shortcutRecording == action.id && a.code.shortcutSlot == slot {
				a.editorShortcutRecorder(action, slot)
			} else {
				button := navButtonBase().Style(s.Width(editorShortcutColumnWidth), s.MinWidth(editorShortcutColumnWidth), s.Height(30), s.Gap(5), s.Padding(3, 7), s.Radius(theme.Radius), s.Background(s.Palette.
					Background), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border)).
					Label(editorShortcutRecordLabel(action, slot)).Tooltip(tr("Click, then press a shortcut"))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if button.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					button.Background(s.Palette.SurfaceHover)
				}
				button.Children(func() {
					ui.Icon(keyboardIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(bindingText).Style(s.FontSize(theme.FontSize-1), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.TextAlign(s.End))
				})
				button.OnClick(func() {
					a.beginEditorShortcutRecording(action, slot)
				})
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if _, customized := a.settings.EditorKeyBindings[action.id]; customized {
			action := action
			flatIconButton(trf("Reset %s shortcuts", tr(action.label)), "Restore this action's default shortcuts", revertIcon, 13, 4, false, func() {
				a.resetEditorShortcut(action)
			})
		} else {
			ui.Box().Style(s.Width(24), s.Height(24))
		}
	})
}

func (a *app) editorShortcutRecorder(action editorShortcutAction, slot int) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.09)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	input := navButtonBase().Style(s.Width(editorShortcutColumnWidth), s.MinWidth(editorShortcutColumnWidth), s.Height(30), s.Gap(5), s.Padding(2, 7), s.BorderWidth(1), s.BorderColor(s.Palette.
		Accent), s.Radius(theme.Radius), s.Background(s.Palette.
		Accent.Alpha(0.09))).AutoFocus().
		Label(editorShortcutRecordLabel(action, slot)).Tooltip(tr("Escape cancels; Backspace clears this shortcut"))
	input.Children(func() {
		ui.Icon(keyboardIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
		ui.Text(tr("Press a shortcut")).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"), s.TextAlign(s.End))
	})
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	input.HandleInput(func(event ui.InputEvent) bool {
		return a.editorShortcutCaptureEvent(action, slot, event)
	})
}

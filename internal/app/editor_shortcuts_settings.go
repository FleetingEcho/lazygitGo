package app

import (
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
	// uiport: stub. Original: git show 6290ff7:internal/app/editor_shortcuts_settings.go
}

func (a *app) resetEditorShortcut(action editorShortcutAction) {
	// uiport: stub. Original: git show 6290ff7:internal/app/editor_shortcuts_settings.go
}

func (a *app) restoreEditorShortcutDefaults() {
	// uiport: stub. Original: git show 6290ff7:internal/app/editor_shortcuts_settings.go
}

func (a *app) editorShortcutCaptureEvent(action editorShortcutAction, slot int, event ui.InputEvent) bool {
	// uiport: stub. Original: git show 6290ff7:internal/app/editor_shortcuts_settings.go
	return *new(bool)
}

func (a *app) editorShortcutSettings() {
	// uiport: stub. Original: git show 6290ff7:internal/app/editor_shortcuts_settings.go
}

func (a *app) editorShortcutHeader() {
	// uiport: stub. Original: git show 6290ff7:internal/app/editor_shortcuts_settings.go
}

func (a *app) editorShortcutSettingRow(action editorShortcutAction, bindings []editor.Binding) {
	// uiport: stub. Original: git show 6290ff7:internal/app/editor_shortcuts_settings.go
}

func (a *app) editorShortcutRecorder(action editorShortcutAction, slot int) {
	// uiport: stub. Original: git show 6290ff7:internal/app/editor_shortcuts_settings.go
}

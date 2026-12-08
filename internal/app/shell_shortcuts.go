package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// shortcutApp resolves at invocation time, not when a tab was built. Global
// tab commands therefore belong to the repository the user is actually
// looking at, including after a switch created another tab's view.
func (s *shell) shortcutApp() *app {
	if s == nil {
		return nil
	}
	return s.activeApp()
}

// onShortcut is a window shortcut of the shell, credited to the active tab's
// app, for as long as the component calling it lasts.
func (s *shell) onShortcut(mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
	ui.DescribeShortcut(ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}, mods, key)
	ui.Shortcut(mods, key, s.shortcutHandler(def, run))
}

func (s *shell) onElementShortcut(e ui.Element, mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
	e.DescribeShortcut(ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}, mods, key)
	e.OnShortcut(mods, key, s.shortcutHandler(def, run))
}

func (s *shell) shortcutHandler(def shortcutDefinition, run func()) func() {
	return handler(func() {
		if current := s.shortcutApp(); current != nil {
			current.invokeShortcut(def, func(_ repository.ShortcutInvocation) { run() })
			return
		}
		run()
	})
}

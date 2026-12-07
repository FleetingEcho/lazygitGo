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

func (s *shell) onShortcut(mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
	c := ui.Current()
	// TODO(mygo 1.0): c.DescribeShortcut is not in 1.0's *ui.Context
	c.DescribeShortcut(ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}, mods, key)
	// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
	c.OnShortcut(mods, key, func() {
		if current := s.shortcutApp(); current != nil {
			current.invokeShortcut(def, func(_ repository.ShortcutInvocation) { run() })
			return
		}
		run()
	})
}

func (s *shell) onElementShortcut(e ui.Element, mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
	e.DescribeShortcut(ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}, mods, key)
	e.OnShortcut(mods, key, func() {
		if current := s.shortcutApp(); current != nil {
			current.invokeShortcut(def, func(_ repository.ShortcutInvocation) { run() })
			return
		}
		run()
	})
}

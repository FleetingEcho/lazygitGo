package app

import "github.com/egoist/mygo/legacy/ui"

// tabMiddleClicked reports one completed click on a keyed tab, including on
// its children. A captured release can land outside the tab or be canceled.
func tabMiddleClicked(c *ui.Context, tab ui.Element, enabled bool) bool {
	type gesture struct {
		pressed, released bool
		x, y              float32
	}
	state := ui.Local(tab, "middle-click", func() gesture { return gesture{} })
	tab.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Button != 2 {
			return false
		}
		switch ev.Kind {
		case ui.InputPointerDown:
			state.pressed = enabled
			return state.pressed
		case ui.InputPointerUp:
			if state.pressed {
				state.pressed = false
				state.released = !ev.Canceled
				state.x, state.y = ev.X, ev.Y
				return true
			}
		}
		return false
	})
	if !state.released {
		return false
	}
	state.released = false
	// LayoutBounds is the box from the frame that received the release.
	bounds := tab.LayoutBounds()
	if enabled && (ui.Rect{W: bounds.W, H: bounds.H}).Contains(state.x, state.y) {
		// The strip finishes drawing its tabs before it applies the close.
		c.Invalidate()
		return true
	}
	return false
}

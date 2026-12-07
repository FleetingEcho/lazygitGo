package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// modalFadeIn is how long a modal takes to come in.
const modalFadeIn = 300 * time.Millisecond

// modalMotionEnabled turns the fade off; tests that read a modal's pixels in the
// frame that builds it need it fully drawn at once.
var modalMotionEnabled = true

// modalEnter makes a modal's backdrop, and the panel on it, fade in instead of
// appearing at once. It poses the element transparent in the frame that first
// builds it, asks for the next frame, and poses it opaque there; the toolkit
// runs the fade in paint-only frames and skips it when the desktop asks for
// less motion. The element keeps its place and its input: only its opacity
// moves, so nothing under it is covered later than before.
func modalEnter(backdrop ui.Element) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/modal_motion.go
	return *new(ui.Element)
}

// modalEnterGrow is modalEnter for a modal that covers the whole window with its
// own opaque ground, as zen mode does: a fade alone shows as the page behind it
// dimming, so it also grows from a little smaller, which reads as opening.
func modalEnterGrow(backdrop ui.Element) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/modal_motion.go
	return *new(ui.Element)
}

func modalEnterFrom(backdrop ui.Element, from s.Transform) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/modal_motion.go
	return *new(ui.Element)
}

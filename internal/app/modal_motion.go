package app

import (
	"time"

	"github.com/egoist/mygo/legacy/ui"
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
func modalEnter(c *ui.Context, backdrop ui.Element) ui.Element {
	return modalEnterFrom(c, backdrop, ui.Pose{Fade: 1})
}

// modalEnterGrow is modalEnter for a modal that covers the whole window with its
// own opaque ground, as zen mode does: a fade alone shows as the page behind it
// dimming, so it also grows from a little smaller, which reads as opening.
func modalEnterGrow(c *ui.Context, backdrop ui.Element) ui.Element {
	return modalEnterFrom(c, backdrop, ui.Pose{Fade: 1, Scale: 0.94})
}

func modalEnterFrom(c *ui.Context, backdrop ui.Element, from ui.Pose) ui.Element {
	if !modalMotionEnabled {
		return backdrop
	}
	entered := ui.Local(backdrop, "modal-entered", func() bool { return false })
	pose := ui.Pose{}
	if !*entered {
		*entered = true
		pose = from
		c.Invalidate()
	}
	return backdrop.AnimatePose(pose, ui.Animation{Duration: modalFadeIn, Ease: ui.EaseOut})
}

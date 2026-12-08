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
	// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
	return modalEnterFrom(backdrop, s.Transform{})
}

// modalEnterGrow is modalEnter for a modal that covers the whole window with its
// own opaque ground, as zen mode does: a fade alone shows as the page behind it
// dimming, so it also grows from a little smaller, which reads as opening.
func modalEnterGrow(backdrop ui.Element) ui.Element {
	// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
	return modalEnterFrom(backdrop, s.Transform{Scale: 0.94})
}

func modalEnterFrom(backdrop ui.Element, from s.Transform) ui.Element {
	c := ui.Current()
	if !modalMotionEnabled {
		return backdrop
	}
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	entered := ui.Local(backdrop, "modal-entered", func() bool { return false })
	pose := s.Transform{}
	if !*entered {
		*entered = true
		pose = from
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	return backdrop.AnimatePose(pose, ui.Animation{Duration: modalFadeIn, Ease: ui.EaseOut})
}

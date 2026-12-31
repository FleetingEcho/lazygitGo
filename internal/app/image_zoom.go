package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"
)

const (
	// maxImageScale is how many times its own size a picture can be shown.
	maxImageScale = 16
	// maxZoomScroll limits one turn of the wheel, which some systems tell as
	// several lines at once, to a quarter larger or smaller.
	maxZoomScroll = 22
)

// imageZoom is how large a picture shows and which part of it. The zero value
// fits the whole picture in its pane.
type imageZoom struct {
	// scale is the size shown against the picture's own, 0 to fit the pane.
	scale float32
	// x and y are the point in the middle of the pane, as fractions of the
	// picture, which two versions of different sizes can share.
	x, y float32
}

// fitScale is the scale at which a picture just fits in box.
func fitScale(box ui.Rect, width, height int) float32 {
	return min(box.W/float32(width), box.H/float32(height))
}

// place returns where the picture shows for a pane at box. No side of a picture
// larger than the pane leaves a gap, and a smaller one is centered.
func (z imageZoom) place(box ui.Rect, width, height int) ui.Rect {
	scale, x, y := z.scale, z.x, z.y
	if scale == 0 {
		scale, x, y = fitScale(box, width, height), 0.5, 0.5
	}
	w, h := float32(width)*scale, float32(height)*scale
	along := func(start, room, size, at float32) float32 {
		if size <= room {
			return start + (room-size)/2
		}
		return start + min(0, max(room-size, room/2-at*size))
	}
	return ui.Rect{X: along(box.X, box.W, w, x), Y: along(box.Y, box.H, h, y), W: w, H: h}
}

// centered returns z with the picture shown at r, for a pane at box.
func (z imageZoom) centered(box, r ui.Rect) imageZoom {
	z.x, z.y = (box.X+box.W/2-r.X)/r.W, (box.Y+box.H/2-r.Y)/r.H
	return z
}

// scaled returns z at another scale, with the point of the picture at (x, y)
// staying where it is.
func (z imageZoom) scaled(box ui.Rect, width, height int, x, y, scale float32) imageZoom {
	fit := fitScale(box, width, height)
	scale = min(max(scale, min(fit, 1)), max(fit, maxImageScale))
	if math.Abs(float64(scale/fit-1)) < 0.001 {
		return imageZoom{}
	}
	was := z.place(box, width, height)
	grown := scale * float32(width) / was.W
	r := ui.Rect{X: x - (x-was.X)*grown, Y: y - (y-was.Y)*grown, W: was.W * grown, H: was.H * grown}
	next := imageZoom{scale: scale}.centered(box, r)
	// Keep the point that shows, not one past an edge, so that going the other
	// way starts to move at once.
	return next.centered(box, next.place(box, width, height))
}

// moved returns z with the picture moved by (dx, dy).
func (z imageZoom) moved(box ui.Rect, width, height int, dx, dy float32) imageZoom {
	if z.scale == 0 {
		return z
	}
	r := z.place(box, width, height)
	r.X, r.Y = r.X+dx, r.Y+dy
	next := z.centered(box, r)
	return next.centered(box, next.place(box, width, height))
}

// imageZoomer lets the panes that show one zoom follow it: both sides of a
// comparison move together.
type imageZoomer struct {
	zoom    *imageZoom
	changes *ui.Signal[int]
}

func newImageZoomer(zoom *imageZoom) imageZoomer {
	return imageZoomer{zoom: zoom, changes: ui.NewSignal(0)}
}

func (v imageZoomer) set(zoom imageZoom) {
	if zoom != *v.zoom {
		*v.zoom = zoom
		v.changes.Set(v.changes.Peek() + 1)
	}
}

// zoomed reports whether the picture shows at a size of its own.
func (v imageZoomer) zoomed() bool {
	v.changes.Get()
	return v.zoom.scale != 0
}

// image shows a decoded picture. Ctrl or Cmd with the wheel and a pinch zoom at
// the pointer, the wheel and a drag move a zoomed one, and a double click goes
// between the whole picture and its own size.
func (v imageZoomer) image(preview *mediaPreview, label string) {
	width, height := preview.width, preview.height
	picture := ui.Box().Role(ui.RoleImage).Label(label).Style(mediaPaneStyle, s.MinWidth(0), s.MinHeight(0), s.Dynamic(func() s.Attr {
		if v.zoomed() {
			return s.Cursor(s.CursorGrab)
		}
		return s.Cursor(s.CursorDefault)
	}))
	// Events tell where they are within the element.
	pane := func() (ui.Rect, bool) {
		bounds := picture.Bounds()
		return ui.Rect{W: bounds.W, H: bounds.H}, bounds.W > 0 && bounds.H > 0
	}
	zoomTo := func(x, y float32, scale func(now, fit float32) float32) {
		if box, ok := pane(); ok {
			fit := fitScale(box, width, height)
			now := v.zoom.scale
			if now == 0 {
				now = fit
			}
			v.set(v.zoom.scaled(box, width, height, x, y, scale(now, fit)))
		}
	}
	move := func(dx, dy float32) {
		if box, ok := pane(); ok {
			v.set(v.zoom.moved(box, width, height, dx, dy))
		}
	}
	picture.Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		p.Clip(r, 0, func() { p.Image(preview.bitmap, v.zoom.place(r, width, height), ui.FillBox) })
	}))
	ui.Watch(v.changes.Get, func(int, int) { picture.Repaint() })
	picture.OnPinch(safeEvent(func(event ui.Pinch) {
		zoomTo(event.X, event.Y, func(now, _ float32) float32 { return now * event.Scale })
	})).OnScroll(safeEventBool(func(event ui.ScrollEvent) bool {
		if event.Mods&(ui.Ctrl|ui.Super) != 0 {
			turn := min(max(event.DY, -maxZoomScroll), maxZoomScroll)
			zoomTo(event.X, event.Y, func(now, _ float32) float32 { return now * float32(math.Exp(float64(-turn)/100)) })
			return true
		}
		if v.zoom.scale == 0 {
			return false
		}
		dx, dy := event.DX, event.DY
		if event.Mods&ui.Shift != 0 && dx == 0 {
			dx, dy = dy, 0
		}
		move(-dx, -dy)
		return true
	}))
	var from ui.Point
	held := false
	picture.OnPointer(safeEvent(func(event ui.PointerEvent) {
		switch event.Kind {
		case ui.PointerPress:
			if event.Button != 0 {
				return
			}
			if event.Clicks == 2 {
				held = false
				if v.zoom.scale != 0 {
					v.set(imageZoom{})
					return
				}
				zoomTo(event.X, event.Y, func(_, fit float32) float32 {
					if fit > 0.9 && fit < 1.1 {
						return 2 // its own size would hardly be a change
					}
					return 1
				})
				return
			}
			held, from = true, event.Window
		case ui.PointerMove:
			if held {
				move(event.Window.X-from.X, event.Window.Y-from.Y)
				from = event.Window
			}
		case ui.PointerRelease, ui.PointerCancel:
			held = false
		}
	}))
}

// size tells the picture's dimensions, and while it is zoomed how much, with a
// way back. The row keeps its height, so the picture stays where it is.
func (v imageZoomer) size(preview *mediaPreview) {
	ui.Row().Style(s.Height(26), s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
		muted := s.Of(s.TextColor(s.Palette.TextMuted), smallText(1))
		ui.Textf("%d × %d", preview.width, preview.height).Style(muted)
		ui.Show(live(v.zoomed), func() {
			ui.Text(live(func() string {
				v.changes.Get()
				return fmt.Sprintf("%.0f%%", v.zoom.scale*100)
			})).Style(muted)
			smallTextButton(navButton(tr("Fit image"))).Tooltip(tr("Show the whole image")).OnClick(handler(func() { v.set(imageZoom{}) }))
		})
	})
}

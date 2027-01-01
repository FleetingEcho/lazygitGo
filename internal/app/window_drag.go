package app

import (
	"os"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// A tab is dragged along its strip, into another window, or out of all of them
// into a window of its own. The system drags it, as only it goes past the
// window's edge.

// tabFormat names a dragged tab to the system. No other program takes it.
const tabFormat transfer.Format = "application/x-lazygitgo-tab"

// tabDrag is what a dragged tab pill carries.
type tabDrag struct{ tab *tab }

// tabDrop is where a tab was let go: before the tab at a place in a window.
type tabDrop struct {
	tab *tab
	in  *shell
	at  int
}

// tornOffX and tornOffY are where in a new window the pointer is that let its
// tab go: on the tab.
const (
	tornOffX = 60
	tornOffY = 22
)

// dragsTab makes a pill the handle its tab is dragged by.
func (s *shell) dragsTab(pill ui.Element, t *tab, dragging *ui.Signal[bool]) {
	pill.OnDragging(safeEvent(dragging.Set))
	// Letting a tab go outside the windows gives it one. The system would take
	// that for a failure: Windows shows the "not allowed" cursor, and macOS
	// slides the tab's picture back before it tells of the end.
	pill.Drag(tabDrag{tab: t}).DragDataFrom(func() transfer.Data {
		s.tabDrop = tabDrop{}
		return transfer.New(transfer.NewItem(transfer.Bytes(tabFormat, []byte("tab"))))
	}, transfer.DragOptions{Operations: transfer.Copy | transfer.Move, DropAnywhere: true, Done: safeEvent(func(r transfer.Result) {
		drop := s.tabDrop
		s.tabDrop = tabDrop{}
		// The drag is still being taken down, and the move may close the window
		// it came from.
		s.outside(func() { s.tabLetGo(t, drop, r) })
	})})
}

// tabLetGo does what the end of a drag asks for.
func (s *shell) tabLetGo(t *tab, drop tabDrop, r transfer.Result) {
	from := s.windowOf(t)
	switch {
	case from == nil || r.Escaped || r.Err != nil:
	case drop.tab == t && drop.in == from:
		from.update(func() { from.placeTab(t, drop.at) })
	case drop.tab == t && drop.in != nil:
		drop.in.receiveTab(t, drop.at)
	case !r.Canceled:
		// Let go on a page.
	default:
		at := mygo.Point{X: r.Point.X, Y: r.Point.Y}
		if windowPlacesKnown() && from.covers(at) {
			return
		}
		at.X, at.Y = at.X-tornOffX, at.Y-tornOffY
		if len(from.tabs) == 1 {
			// Its window goes along with it.
			from.placeAt(at)
			return
		}
		from.tearOff(t, &at)
	}
}

// windowPlacesKnown says that the system tells where windows and the pointer are
// on the screen. Wayland does not.
func windowPlacesKnown() bool {
	return os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("GDK_BACKEND") == "x11"
}

// covers says that a point of the screen is in the window.
func (s *shell) covers(at mygo.Point) bool {
	if s.window == nil {
		return false
	}
	b := s.window.Bounds()
	return at.X >= b.X && at.X < b.X+b.Width && at.Y >= b.Y && at.Y < b.Y+b.Height
}

// placeAt puts the window's corner at a point of the screen, as far as the
// system lets it.
func (s *shell) placeAt(at mygo.Point) {
	if s.window == nil || !windowPlacesKnown() {
		return
	}
	if s.window.IsFullScreen() {
		s.window.SetFullScreen(false)
	}
	if s.window.IsMaximized() {
		s.window.Unmaximize()
	}
	s.window.SetPosition(at.X, at.Y)
}

// takesTabs makes the window's surface a place to let tabs go, line showing
// where in the strip: before the tab the pointer is nearest to, or, from another
// window on the page below, behind the last.
func (s *shell) takesTabs(surface ui.Element, line *ui.Signal[float32]) {
	window := ui.Current()
	place := func(t *tab, at ui.Point) (index int, x float32) {
		left := ui.Untrack(window.TitleBar().Get).Left
		return s.tabDropPlace(t, at, tabStripRoom(ui.Untrack(window.Size().Get).Width, left), left)
	}
	surface.OnDragMove(safeEvent2(func(dragged tabDrag, at ui.Point) {
		_, x := place(dragged.tab, at)
		line.Set(x)
	}))
	surface.OnDragOver(safeEvent2(func(_ tabDrag, over bool) {
		if !over {
			line.Set(-1)
		}
	}))
	surface.OnDrop(safeEvent2(func(dragged tabDrag, at ui.Point) {
		line.Set(-1)
		if index, _ := place(dragged.tab, at); index >= 0 {
			s.tabDrop = tabDrop{tab: dragged.tab, in: s, at: index}
		}
	}))
}

// tabDropPlace is the tab that one let go at a point would come before, and where
// the line between them is, below 0 for none: where it is already, or for what
// cannot go there. room is that of the strip and controls the window's own at the
// left.
func (s *shell) tabDropPlace(t *tab, at ui.Point, room, controls float32) (index int, x float32) {
	own := s.indexOf(t)
	below := at.Y > titleBarHeight
	if own < 0 && t.isHome() || own >= 0 && below {
		return -1, -1
	}
	l := s.tabLayout(room)
	// The bar's padding, and the room of the controls with the gap after it.
	edge := float32(10)
	if systemWindowControls {
		edge = max(controls, 10) + 8
	}
	pinned := 0
	for _, other := range s.tabs {
		if other.pinned {
			pinned++
		}
	}
	low, high := pinned, len(s.tabs)
	if t.pinned {
		low, high = 0, pinned
	}
	scrolls := edge + float32(l.fixed)*(pinnedTabWidth+tabStripGap)
	scrolled := float32(0)
	if s.tabScroll != nil {
		scrolled = s.tabScroll.X()
	}
	best, bestX, near := high, float32(-1), float32(-1)
	next := edge
	for i := 0; i <= len(s.tabs); i++ {
		if i == l.fixed {
			next = scrolls - scrolled
		}
		shown := next - tabStripGap/2
		if i >= l.fixed {
			// One scrolled out of sight is not pointed at.
			shown = min(max(shown, scrolls-tabStripGap/2), scrolls+l.strip+tabStripGap/2)
		}
		if i >= low && i <= high {
			away := max(at.X-shown, shown-at.X)
			if below {
				away = float32(high - i)
			}
			if near < 0 || away < near {
				best, bestX, near = i, shown, away
			}
		}
		if i < len(s.tabs) {
			width := l.width
			if s.tabs[i].pinned {
				width = pinnedTabWidth
			}
			next += width + tabStripGap
		}
	}
	if own >= 0 && (best == own || best == own+1) {
		return -1, -1
	}
	return best, max(bestX, 0)
}

// tabDropLine shows in the title bar where a dragged tab would go. The picture of
// the tab that follows the pointer lies over it, so it is higher than that and
// has wide ends.
func tabDropLine(at *ui.Signal[float32]) {
	const wide, thin = float32(11), float32(3)
	accent := st.Background(st.Palette.Accent)
	ui.Column().PassThrough(true).Hidden(func() bool { return at.Get() < 0 }).
		Style(st.Position(st.Absolute), st.Width(wide), st.Top(1), st.Bottom(1), st.Align(st.Center),
			st.Dynamic(func() st.Attr { return st.Left(max(at.Get()-wide/2, 1)) })).
		Children(func() {
			ui.Box().Style(st.Width(wide), st.Height(4), st.NoShrink(true), cornerRadius(2), accent)
			ui.Box().Style(st.Width(thin), st.Grow(1), accent)
			ui.Box().Style(st.Width(wide), st.Height(4), st.NoShrink(true), cornerRadius(2), accent)
		})
}

// placeTab moves a tab of this window before the one now at that place. Pinned
// tabs stay in front of the others, and the page on show stays on show.
func (s *shell) placeTab(t *tab, at int) {
	from := s.indexOf(t)
	if from < 0 {
		return
	}
	if at > from {
		at-- // it leaves its own place
	}
	s.pullSettings()
	shown := s.activeTab()
	rest := make([]*tab, 0, len(s.tabs))
	pinned := 0
	for _, other := range s.tabs {
		if other == t {
			continue
		}
		if other.pinned {
			pinned++
		}
		rest = append(rest, other)
	}
	low, high := pinned, len(rest)
	if t.pinned {
		low, high = 0, pinned
	}
	at = min(max(at, low), high)
	s.tabs = append(rest[:at:at], append([]*tab{t}, rest[at:]...)...)
	s.active = max(s.indexOf(shown), 0)
	s.invalidate()
}

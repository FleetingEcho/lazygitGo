package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// terminalLayoutNode is either a shell leaf or a local split. Splitting turns
	// only the active leaf into a node, retaining every other leaf and boundary.
)

type terminalLayoutNode struct {
	sessionID uint64
	below     bool
	percent   float32
	first     *terminalLayoutNode
	second    *terminalLayoutNode
}

// split replaces sessionID's leaf with two shells in the requested direction.
func (n *terminalLayoutNode) split(sessionID, newID uint64, below bool) bool {
	if n == nil {
		return false
	}
	if n.sessionID != 0 {
		if n.sessionID != sessionID {
			return false
		}
		n.first = &terminalLayoutNode{sessionID: sessionID}
		n.second = &terminalLayoutNode{sessionID: newID}
		n.sessionID = 0
		n.below = below
		n.percent = 50
		return true
	}
	return n.first.split(sessionID, newID, below) || n.second.split(sessionID, newID, below)
}

// removeTerminalLayout collapses a split when one of its shells closes.
func removeTerminalLayout(n *terminalLayoutNode, sessionID uint64) *terminalLayoutNode {
	if n == nil {
		return nil
	}
	if n.sessionID != 0 {
		if n.sessionID == sessionID {
			return nil
		}
		return n
	}
	n.first = removeTerminalLayout(n.first, sessionID)
	n.second = removeTerminalLayout(n.second, sessionID)
	if n.first == nil {
		return n.second
	}
	if n.second == nil {
		return n.first
	}
	return n
}

// orderTerminalLayoutLeaves applies a drag's insertion to the active tab's
// leaves without disturbing another tab or any existing split ratio.
func (a *app) orderTerminalLayoutLeaves() {
	group := a.activeTerminalGroup()
	var leaves []*terminalLayoutNode
	var collect func(*terminalLayoutNode)
	collect = func(n *terminalLayoutNode) {
		if n == nil {
			return
		}
		if n.sessionID != 0 {
			leaves = append(leaves, n)
			return
		}
		collect(n.first)
		collect(n.second)
	}
	collect(a.term.layout)
	ids := make([]uint64, 0, len(leaves))
	for _, session := range a.term.sessions {
		if session.groupID == group {
			ids = append(ids, session.id)
		}
	}
	if len(leaves) != len(ids) {
		return
	}
	for i, leaf := range leaves {
		leaf.sessionID = ids[i]
	}
	a.storeTerminalLayout()
}

// terminalSessionsView renders the persistent local split tree. Each new
// horizontal or vertical split subdivides the active card and nothing else.
func (a *app) terminalSessionsView() {
	a.terminalLayoutNodeView(a.term.layout, 0)
}

func (a *app) terminalLayoutNodeView(layout *terminalLayoutNode, node int) {
	if layout == nil {
		return
	}
	if layout.sessionID != 0 {
		if index, _ := a.terminalSessionByID(layout.sessionID); index >= 0 {
			a.terminalSessionView(index)
		}
		return
	}
	if layout.first == nil {
		a.terminalLayoutNodeView(layout.second, node)
		return
	}
	if layout.second == nil {
		a.terminalLayoutNodeView(layout.first, node)
		return
	}
	if layout.percent <= 0 || layout.percent >= 100 {
		layout.percent = 50
	}
	first := func() { a.terminalLayoutNodeView(layout.first, node*2+1) }
	second := func() { a.terminalLayoutNodeView(layout.second, node*2+2) }
	terminalSplitWithGrip(&layout.percent, layout.below, 50, node, first, second)
}

// terminalSplitWithGrip keeps MyGo's accessible splitter and percentages, but
// gives the seam the terminal's quiet presentation: its line stops short of
// the island corners and appears with an ellipsis only over the central grip.
// The transparent grip retains its pointer area while nothing is painted.
func terminalSplitWithGrip(value *float32, vertical bool, reset float32,
	node int, first, second func()) ui.Element {
	c := ui.Current()
	theme := c.Theme()
	host := ui.Box().Style(s.Grow(1))
	if vertical {
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
		host.FillWidth()
	} else {
		// TODO(mygo 1.0): .FillHeight is an attribute now: put s.Height(s.Fill) in the element's Style, given a signal or a function of the state
		host.FillHeight()
	}
	host.Children(func() {
		if vertical {
			// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
			ui.SplitVerticalPercent(value, first, second).Style(s.Width(s.Fill), s.Height(s.Fill)).SplitReset(reset)
		} else {
			ui.SplitPercent(value, first, second).Style(s.Width(s.Fill), s.Height(s.Fill)).SplitReset(reset)
		}

		bounds := host.Bounds()
		total := bounds.W
		if vertical {
			total = bounds.H
		}
		shown := min(max(*value, 0), 100)
		if total > 1 {
			shown = shown * (total - 1) / 100
		}
		if total > 0 {
			minPane := theme.Space(10)
			shown = min(max(shown, minPane), max(total-1-minPane, minPane))
		}

		// Keep the native divider clear of the rounded island corners.
		var centerMask ui.Element
		if vertical {
			// TODO(mygo 1.0): .Top(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Top(shown), s.Left(0), s.Width(paneResizeLineInset), s.Height(1), s.Background(islandBackdrop(theme))).PassThrough(true)
			// TODO(mygo 1.0): .Top(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Top(shown), s.Right(0), s.Width(paneResizeLineInset), s.Height(1), s.Background(islandBackdrop(theme))).PassThrough(true)
			// TODO(mygo 1.0): .Top(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			centerMask = ui.Box().Style(s.Position(s.Absolute), s.Top(shown), s.Left(paneResizeLineInset), s.Right(paneResizeLineInset), s.Height(1), s.Background(islandBackdrop(theme))).PassThrough(true)
		} else {
			// TODO(mygo 1.0): .Left(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(shown), s.Top(0), s.Height(paneResizeLineInset), s.Width(1), s.Background(islandBackdrop(theme))).PassThrough(true)
			// TODO(mygo 1.0): .Left(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(shown), s.Bottom(0), s.Height(paneResizeLineInset), s.Width(1), s.Background(islandBackdrop(theme))).PassThrough(true)
			// TODO(mygo 1.0): .Left(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			centerMask = ui.Box().Style(s.Position(s.Absolute), s.Left(shown), s.Top(paneResizeLineInset), s.Bottom(paneResizeLineInset), s.Width(1), s.Background(islandBackdrop(theme))).PassThrough(true)
		}

		grip := ui.Box().Style(s.Position(s.Absolute), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.Radius)).
			Label(trf("%s %d", tr("Resize terminal split"), node+1)).Tooltip(tr("Drag to resize"))
		if vertical {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .LeftPercent is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			grip.LeftPercent(50).Top(shown-paneResizeGripWidth/2).
				Size(paneResizeGripLength, paneResizeGripWidth).
				Translate(-paneResizeGripLength/2, 0).Cursor(s.CursorResizeNS)
		} else {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .TopPercent is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			grip.Left(shown-paneResizeGripWidth/2).TopPercent(50).
				Size(paneResizeGripWidth, paneResizeGripLength).
				Translate(0, -paneResizeGripLength/2).Cursor(s.CursorResizeEW)
		}
		// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
		dx, dy, held := grip.Dragged()
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		hovered := grip.Hovered() || held
		if hovered {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			grip.Background(s.Palette.SurfaceHover)
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			centerMask.Style(ui.LiveOpacity(0))
		} else {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			grip.Style(ui.LiveOpacity(0))
		}
		grip.Children(func() {
			icon := ui.Icon(moreIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			if !vertical {
				icon.Rotate(90)
			}
		})

		// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
		if grip.DoubleClicked() {
			*value = reset
			return
		}
		delta := dx
		if vertical {
			delta = dy
		}
		if held && delta != 0 {
			next := shown + delta
			if total > 0 {
				minPane := theme.Space(10)
				next = min(max(next, minPane), max(total-1-minPane, minPane))
			}
			if total > 1 {
				*value = next * 100 / (total - 1)
			}
		}
	})
	return host
}

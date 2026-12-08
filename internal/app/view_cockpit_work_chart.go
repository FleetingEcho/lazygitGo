package app

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type cockpitWorkPart struct {
	count int
	label string
	color s.Color
}

// The Working tree card is narrow below cockpitWorkNarrowWidth: the total then
// takes only the room its text needs, so the chart keeps the rest. The pie box
// never goes under the two minimums.
const (
	cockpitWorkNarrowWidth = 460
	cockpitWorkPieMinWidth = 72
	cockpitWorkPieMinSize  = 96
)

// cockpitWorkChart shows how many changed files stand in each state, as bars or
// as a pie with its legend. A state with nothing in it is drawn quiet.
func cockpitWorkChart(parts []cockpitWorkPart, total int, pie bool) {
	c := ui.Current()
	theme := c.Theme()
	quiet := func(part cockpitWorkPart) (dot, text s.Color) {
		if part.count == 0 {
			return s.Palette.TextMuted.Alpha(0.35), s.Palette.TextMuted.Alpha(0.7)
		}
		return part.color, s.Palette.Text
	}
	if pie {
		ui.Row().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Align(s.Stretch), s.Gap(12)).Children(func() {
			ui.Box().Style(s.Width(0), s.Grow(1), s.MinWidth(cockpitWorkPieMinWidth), s.MinHeight(cockpitWorkPieMinSize)).Label(tr("Working tree")).Draw(func(p *ui.Painter, r ui.Rect) {
				cx, cy := float64(r.X+r.W/2), float64(r.Y+r.H/2)
				outer := float64(min(r.W, r.H))/2 - 4
				angle := 0.0
				for _, part := range parts {
					if part.count == 0 {
						continue
					}
					sweep := 2 * math.Pi * float64(part.count) / float64(total)
					gap := math.Min(0.02, sweep/4)
					p.FillPath(wedgePath(cx, cy, outer, outer*0.58, angle, angle+sweep-gap), part.color)
					angle += sweep
				}
			})
			// A long legend gives way before the pie does: its names are cut short.
			ui.Column().Style(s.Gap(6), s.Justify(s.Center), s.MinWidth(0), s.Padding(0, 8, 0, 0)).Children(func() {
				for index, part := range parts {
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					c.Key(fmt.Sprintf("work-part:%d", index))
					dot, text := quiet(part)
					ui.Row().Style(s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
						// TODO(mygo 1.0): .Background(dot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dot), s.NoShrink(true))
						// TODO(mygo 1.0): .TextColor(text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(part.label).Style(s.FontSize(theme.FontSize-1), s.TextColor(text), s.SingleLine(true), s.MinWidth(0))
						// TODO(mygo 1.0): .TextColor(text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d", part.count).Style(s.FontSize(theme.FontSize-1), s.FontWeight(s.Bold), s.TextColor(text), s.SingleLine(true), s.NoShrink(true))
					})
				}
			})
		})
		return
	}
	// Horizontal bars: the label, then a bar as long as its share of the longest,
	// with the count right at its end. The rows share the card's height.
	most := 1
	for _, part := range parts {
		most = max(most, part.count)
	}
	ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Justify(s.SpaceEvenly), s.Gap(4), s.Padding(0, 10)).Children(func() {
		for index, part := range parts {
			c.Key(fmt.Sprintf("work-part:%d", index))
			dot, text := quiet(part)
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.MinHeight(26), s.MaxHeight(64), s.Align(s.Center), s.Gap(10)).Children(func() {
				// TODO(mygo 1.0): .TextColor(text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(part.label).Style(s.FontSize(theme.FontSize-1), s.TextColor(text), s.SingleLine(true), s.Width(84), s.NoShrink(true))
				ui.Box().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Label(part.label).Draw(func(p *ui.Painter, r ui.Rect) {
					number := fmt.Sprintf("%d", part.count)
					size := theme.FontSize - 1
					// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
					numberWidth, numberHeight := p.MeasureText(0, ui.Span{Text: number, Style: s.FontSize(size)})
					thickness := min(r.H*0.6, 26)
					length := float32(3)
					if part.count > 0 {
						length = max(4, (r.W-numberWidth-8)*float32(part.count)/float32(most))
					}
					y := r.Y + (r.H-thickness)/2
					p.Fill(ui.Rect{X: r.X, Y: y, W: length, H: thickness}, dot.Alpha(0.4), 3)
					p.Text(r.X+length+8, r.Y+(r.H-numberHeight)/2, number, size, text)
				})
			})
		}
	})
}

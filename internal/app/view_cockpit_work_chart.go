package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/legacy/ui"
)

type cockpitWorkPart struct {
	count int
	label string
	color ui.Color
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
func cockpitWorkChart(c *ui.Context, parts []cockpitWorkPart, total int, pie bool) {
	theme := c.Theme()
	quiet := func(part cockpitWorkPart) (dot, text ui.Color) {
		if part.count == 0 {
			return theme.TextMuted.Alpha(0.35), theme.TextMuted.Alpha(0.7)
		}
		return part.color, theme.Text
	}
	if pie {
		ui.Row(c).Grow(1).Width(0).MinWidth(0).AlignItems(ui.Stretch).Gap(12).Children(func() {
			ui.Box(c).Width(0).Grow(1).MinWidth(cockpitWorkPieMinWidth).MinHeight(cockpitWorkPieMinSize).Label(tr("Working tree")).Draw(func(p *ui.Painter, r ui.Rect) {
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
			ui.Column(c).Gap(6).Justify(ui.Center).MinWidth(0).Padding(0, 8, 0, 0).Children(func() {
				for index, part := range parts {
					c.Key(fmt.Sprintf("work-part:%d", index))
					dot, text := quiet(part)
					ui.Row(c).MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Box(c).Width(8).Height(8).Radius(4).Background(dot).Shrink(0)
						ui.Text(c, part.label).FontSize(theme.FontSize - 1).TextColor(text).SingleLine().MinWidth(0)
						ui.Text(c, fmt.Sprintf("%d", part.count)).FontSize(theme.FontSize - 1).Bold().TextColor(text).SingleLine().Shrink(0)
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
	ui.Column(c).Grow(1).Width(0).MinWidth(0).Justify(ui.SpaceEvenly).Gap(4).Padding(0, 10).Children(func() {
		for index, part := range parts {
			c.Key(fmt.Sprintf("work-part:%d", index))
			dot, text := quiet(part)
			ui.Row(c).FillWidth().MinWidth(0).Grow(1).MinHeight(26).MaxHeight(64).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, part.label).FontSize(theme.FontSize - 1).TextColor(text).SingleLine().Width(84).Shrink(0)
				ui.Box(c).Width(0).Grow(1).MinWidth(0).FillHeight().Label(part.label).Draw(func(p *ui.Painter, r ui.Rect) {
					number := fmt.Sprintf("%d", part.count)
					size := theme.FontSize - 1
					numberWidth, numberHeight := p.MeasureText(0, ui.Span{Text: number, Size: size})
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

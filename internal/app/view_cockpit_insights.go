package app

import (
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// groupedNumber writes n with thousands separators: 12,345.
func groupedNumber(n int) string {
	text := strconv.Itoa(max(n, -n))
	for index := len(text) - 3; index > 0; index -= 3 {
		text = text[:index] + "," + text[index:]
	}
	if n < 0 {
		text = "-" + text
	}
	return text
}

// heatColor is the shade of one heat-map square.
func heatColor(theme *ui.Theme, level int) s.Color {
	switch level {
	case 0:
		return theme.Border.Alpha(0.45)
	case 1:
		return theme.Accent.Alpha(0.30)
	case 2:
		return theme.Accent.Alpha(0.50)
	case 3:
		return theme.Accent.Alpha(0.75)
	}
	return theme.Accent
}

func (a *app) cockpitHeatmapVisible() bool {
	insights := &a.cockpit.insights
	return !a.cockpit.contributors.unavailable && insights.heatErr == "" &&
		(!insights.heatLoaded || insights.heatTotal > 0 && len(insights.heatmap.Weeks) > 0)
}

// cockpitHeatmapCard draws the commits of the last weeks as one square per day,
// a week to a column, with the busiest day and the longest streak beside it.
func (a *app) cockpitHeatmapCard(width func() float32) {
	// The page's arrangement key determines whether this card is mounted.
	if !a.cockpitHeatmapVisible() {
		return
	}
	insights := &a.cockpit.insights
	loaded := live(func() bool { return insights.heatLoaded })
	line := func() bool { return insights.heatmapLine }
	a.cockpitCardWithActions("heatmap", "Commit activity", historyIcon, func() {
		ui.Show(loaded, func() {
			a.cockpitFlatPicker(branchPickerSpec{
				shown: func() string { return insights.heatSelLabel },
				label: tr("Branch for Commit activity"), placeholder: tr("All branches"),
				choices: a.contributorBranchChoices, choose: a.selectHeatBranch,
			})
			cockpitToggleGroup(func() {
				cockpitViewToggle("Show commits as a grid of days", heatGridIcon, func() bool { return !line() },
					func() { insights.heatmapLine = false })
				cockpitViewToggle("Show commits as a line over the weeks", lineChartIcon, line,
					func() { insights.heatmapLine = true })
			})
		})
	}, func() {
		ui.Show(loaded, func() {
			type chartState struct {
				version time.Time
				fit     int
				line    bool
			}
			ui.DynamicOn(live(func() chartState {
				return chartState{insights.heatLoadedAt, max(13, int((width()-120)/heatCellStep)), line()}
			}), func(chart chartState) {
				heat := insights.heatmap
				weeks := heat.Weeks[max(len(heat.Weeks)-chart.fit, 0):]
				if chart.line {
					a.cockpitHeatLine(weeks, heatCellStep)
				} else {
					a.cockpitHeatGrid(weeks, heat.Max)
				}
				ui.Box().Style(s.Height(cockpitActivityRowExtra), s.NoShrink(true))
				a.cockpitHeatSummary(heat, chart.line)
			})
		}, func() {
			cockpitLoading(tr("Reading the history…"), 130)
		})
	})
}

const (
	heatCell     = 11
	heatCellGap  = 3
	heatCellStep = heatCell + heatCellGap
)

func (a *app) cockpitHeatGrid(weeks [][7]heatDay, most int) {
	dayNames := []string{tr("Mon"), "", tr("Wed"), "", tr("Fri"), "", ""}
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.NoShrink(true), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Column().Style(s.Gap(heatCellGap), s.Padding(15, 0, 0, 0), s.NoShrink(true)).Children(func() {
			for _, name := range dayNames {
				ui.Box().Style(s.Height(heatCell), s.Width(26)).Children(func() {
					if name != "" {
						ui.Text(name).Style(smallText(3), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					}
				})
			}
		})
		ui.Column().Style(s.Gap(3)).Children(func() {
			cockpitHeatMonths(len(weeks), func(i int) time.Time { return weeks[i][0].Date }, heatCellStep)
			ui.Row().Style(s.Gap(heatCellGap)).Label(tr("Commits per day")).Children(func() {
				for _, week := range weeks {
					ui.Column().Style(s.Gap(heatCellGap)).Children(func() {
						for _, day := range week {
							box := ui.Box().Style(s.Width(heatCell), s.Height(heatCell), s.Radius(2))
							if !day.InRange {
								continue
							}
							box.Style(themed(func(t *ui.Theme) s.Attr {
								return s.Background(heatColor(t, heatLevel(day.Count, most)))
							})).Tooltip(day.Date.Format("2006-01-02") + " · " + contributorCountLabel(day.Count))
							if day.Count > 0 {
								box.OnClick(handler(func() { a.openHeatDay(day.Date) }))
							}
						}
					})
				}
			})
		})
	})
}

func cockpitHeatMonths(count int, date func(int) time.Time, step float32) {
	ui.Row().Style(s.Height(12)).Children(func() {
		for start := 0; start < count; {
			day := date(start)
			end := start + 1
			for end < count && date(end).Month() == day.Month() {
				end++
			}
			ui.Box().Style(s.Width(float32(end-start)*step), s.Height(12), s.Overflow(s.Clip)).Children(func() {
				if end-start >= 2 {
					ui.Text(i18n.MonthLabel(day, currentLanguage)).Style(smallText(3), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}
			})
			start = end
		}
	})
}

func (a *app) cockpitHeatSummary(heat commitHeatmap, line bool) {
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
		cockpitChip(trf("%s commits in the last year", groupedNumber(heat.Total)), s.Palette.Success, nil)
		cockpitChip(trf("%d active days", heat.ActiveDays), s.Palette.TextMuted, nil)
		if heat.LongestStreak > 1 {
			cockpitChip(trf("longest streak %d days", heat.LongestStreak), s.Palette.TextMuted, nil)
		}
		if heat.Busiest.Count > 0 {
			busiest := heat.Busiest.Date
			cockpitChipButton(trf("busiest day %s · %d commits", busiest.Format("2006-01-02"), heat.Busiest.Count),
				s.Palette.TextMuted, func() { a.openHeatDay(busiest) })
		}
		if line {
			return
		}
		ui.Spacer()
		ui.Text(tr("Less")).Style(smallText(2), s.TextColor(s.Palette.TextMuted))
		for level := 0; level <= 4; level++ {
			ui.Box().Style(s.Width(heatCell), s.Height(heatCell), s.Radius(2),
				themed(func(t *ui.Theme) s.Attr { return s.Background(heatColor(t, level)) }))
		}
		ui.Text(tr("More")).Style(smallText(2), s.TextColor(s.Palette.TextMuted))
	})
}

// cockpitActivityRowExtra is the height added to the Commit activity and
// Languages row. cockpitActivityRowMinHeight keeps the row tall enough for the
// grid, its header and the chips whatever share of the window it is dealt.
const cockpitActivityRowMinHeight = 215
const cockpitActivityRowExtra = 24

// cockpitBranchHealthCard lists the branches that may need care: merged ones
// that can go, stale ones and ones far behind the default branch.
func (a *app) cockpitBranchHealthCard() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit_insights.go
}

func (a *app) localBranch(name string) (repository.Branch, bool) {
	for _, branch := range a.snapshot.Branches {
		if branch.Name == name {
			return branch, true
		}
	}
	return repository.Branch{}, false
}

// cockpitBranchAge says how long ago a branch's newest commit was.
func cockpitBranchAge(unix int64, now time.Time) string {
	if unix <= 0 {
		return ""
	}
	days := int(now.Sub(time.Unix(unix, 0)).Hours() / 24)
	switch {
	case days < 1:
		return tr("today")
	case days < 60:
		return trf("%d days ago", days)
	case days < 730:
		return trf("%d months ago", days/30)
	}
	return trf("%d years ago", days/365)
}

// cockpitToggleGroup frames a card's view toggles as one group, like the
// layout switch in the header, so it is clear they choose between views.
func cockpitToggleGroup(body func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Padding(2), s.NoShrink(true),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(7)).Children(body)
}

// cockpitViewToggle is a small icon button choosing between views of a card;
// the shown one is marked.
func cockpitViewToggle(label string, icon *ui.SVG, active func() bool, run func()) {
	flatToggleIconButton(label, label, icon, 15, 4, liveBool(active), run)
}

// heatLineDailyWeeks is how many weeks or fewer a zoomed line shows a point
// per day for.
const heatLineDailyWeeks = 12

// cockpitHeatLine draws the commits of each week as an area under a line, one
// point per week, lined up with the month names the grid would have.
func (a *app) cockpitHeatLine(weeks [][7]heatDay, step float32) {
	if len(weeks) == 0 {
		return
	}
	insights := &a.cockpit.insights
	type weekRange struct{ first, end int }
	ui.DynamicOn(live(func() weekRange {
		if insights.lineZoomed && insights.lineFirst >= 0 && insights.lineFirst < insights.lineLast && insights.lineLast < len(weeks) {
			return weekRange{insights.lineFirst, insights.lineLast + 1}
		}
		return weekRange{0, len(weeks)}
	}), func(shown weekRange) {
		daily := shown.end-shown.first != len(weeks) && shown.end-shown.first <= heatLineDailyWeeks
		points := heatLinePoints(weeks[shown.first:shown.end], daily)
		if len(points) > 0 {
			a.cockpitHeatPlot(points, len(weeks), float32(len(weeks))*step, daily)
		}
	})
}

type heatLinePoint struct {
	date  time.Time
	count int
}

func heatLinePoints(weeks [][7]heatDay, daily bool) []heatLinePoint {
	var points []heatLinePoint
	for _, week := range weeks {
		if daily {
			for _, day := range week {
				if day.InRange {
					points = append(points, heatLinePoint{day.Date, day.Count})
				}
			}
			continue
		}
		total := 0
		for _, day := range week {
			total += day.Count
		}
		points = append(points, heatLinePoint{week[0].Date, total})
	}
	return points
}

func (a *app) cockpitHeatPlot(points []heatLinePoint, weekCount int, width float32, daily bool) {
	const height = 98
	maxCount := 1
	for _, point := range points {
		maxCount = max(maxCount, point.count)
	}
	periodDays := 7
	if daily {
		periodDays = 1
	}
	step := width / float32(len(points))
	insights := &a.cockpit.insights
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Justify(s.Center), s.Align(s.Start), s.Gap(6)).Children(func() {
		ui.Column().Style(s.Width(26), s.Height(height), s.Padding(15, 0, 0, 0), s.Justify(s.SpaceBetween), s.NoShrink(true)).Children(func() {
			for _, label := range []string{groupedNumber(maxCount), "0"} {
				ui.Text(label).Style(smallText(3), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			}
		})
		ui.Column().Style(s.Gap(3)).Children(func() {
			cockpitHeatMonths(len(points), func(i int) time.Time { return points[i].date }, step)
			plot := ui.Row().Style(s.Width(width), s.Height(height)).Label(tr("Commits per week"))
			hovered := -1
			zoom := func(x, scale float32) {
				if insights.lineLast >= weekCount {
					insights.lineZoomed = false
				}
				insights.zoomHeatLine(weekCount, x/width, scale)
				redraw()
			}
			plot.OnPinch(func(event ui.Pinch) {
				if event.Scale != 1 {
					zoom(event.X, event.Scale)
				}
			}).OnScroll(func(event ui.ScrollEvent) bool {
				if event.Mods&(ui.Ctrl|ui.Super) != 0 && event.DY != 0 {
					zoom(event.X, float32(math.Exp(float64(-event.DY)/100)))
					return true
				}
				if insights.lineZoomed && insights.lineLast < weekCount && math.Abs(float64(event.DX)) > math.Abs(float64(event.DY)) {
					insights.panHeatLine(weekCount, event.DX/step*float32(periodDays)/7)
					redraw()
					return true
				}
				return false
			}).Draw(func(p *ui.Painter, r ui.Rect) {
				drawCockpitHeatPlot(p, r, points, maxCount, hovered)
			})
			plot.Children(func() {
				for i, point := range points {
					tip := point.date.Format("2006-01-02") + " · " + contributorCountLabel(point.count)
					column := ui.Box().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Tooltip(tip)
					column.OnHover(func(in bool) {
						if in {
							hovered = i
						} else if hovered == i {
							hovered = -1
						}
						plot.Repaint()
					})
					if point.count > 0 {
						column.OnClick(handler(func() { a.openHeatRange(point.date, periodDays) }))
					}
				}
			})
		})
	})
}

func drawCockpitHeatPlot(p *ui.Painter, r ui.Rect, points []heatLinePoint, most, hovered int) {
	base, height := r.Y+r.H-3, r.H-9
	point := func(index int) (float32, float32) {
		x := r.X + (float32(index)+0.5)*r.W/float32(len(points))
		return x, base - height*float32(points[index].count)/float32(most)
	}
	for _, share := range []float32{0, 0.5, 1} {
		var grid ui.Path
		y := base - height*share
		grid.MoveTo(r.X, y).LineTo(r.X+r.W, y)
		p.StrokePath(&grid, 1, s.Palette.Border.Alpha(0.5))
	}

	var area, stroke ui.Path
	firstX, firstY := point(0)
	lastX, _ := point(len(points) - 1)
	area.MoveTo(firstX, base).LineTo(firstX, firstY)
	stroke.MoveTo(firstX, firstY)
	for i := 1; i < len(points); i++ {
		x, y := point(i)
		area.LineTo(x, y)
		stroke.LineTo(x, y)
	}
	area.LineTo(lastX, base).Close()
	p.FillPath(&area, s.Palette.Accent.Alpha(0.2))
	p.StrokePath(stroke.Join(ui.RoundJoin), 1.75, s.Palette.Accent)
	if hovered >= 0 && hovered < len(points) {
		x, y := point(hovered)
		var rule, dot ui.Path
		rule.MoveTo(x, r.Y).LineTo(x, r.Y+r.H).Dash(0, 4, 3)
		p.StrokePath(&rule, 1, s.Palette.TextMuted.Alpha(0.8))
		p.FillPath(dot.Circle(x, y, 3.5), s.Palette.Accent)
	}
	for i, sample := range points {
		if sample.count == most {
			x, y := point(i)
			var dot ui.Path
			p.FillPath(dot.Circle(x, y, 3), s.Palette.Accent)
		}
	}
}

// zoomHeatLine shows 1/scale of the weeks it showed, around the fraction at of
// the plot's width, never fewer than four and back to all of them when it
// reaches the whole.
func (in *cockpitInsights) zoomHeatLine(total int, at, scale float32) {
	if scale <= 0 || total < 2 {
		return
	}
	first, last := 0, total-1
	if in.lineZoomed {
		first, last = in.lineFirst, in.lineLast
	}
	shown := last - first + 1
	next := int(math.Round(float64(float32(shown) / scale)))
	if next == shown {
		// A small pinch still moves by one week.
		if scale > 1 {
			next--
		} else if scale < 1 {
			next++
		}
	}
	next = max(4, min(next, total))
	if next >= total {
		in.lineZoomed = false
		return
	}
	at = max(0, min(at, 1))
	centre := float32(first) + at*float32(shown)
	start := int(math.Round(float64(centre - at*float32(next))))
	start = max(0, min(start, total-next))
	in.lineFirst, in.lineLast, in.lineZoomed = start, start+next-1, true
}

// panHeatLine moves the zoomed window by weeks, which may be a fraction.
func (in *cockpitInsights) panHeatLine(total int, weeks float32) {
	if !in.lineZoomed {
		return
	}
	shift := int(math.Round(float64(weeks)))
	if shift == 0 && weeks != 0 {
		shift = 1
		if weeks < 0 {
			shift = -1
		}
	}
	shown := in.lineLast - in.lineFirst + 1
	start := max(0, min(in.lineFirst+shift, total-shown))
	in.lineFirst, in.lineLast = start, start+shown-1
}

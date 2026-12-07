package app

import (
	"fmt"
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
func (a *app) cockpitHeatmapCard(width float32) {
	c := ui.Current()
	if !a.cockpitHeatmapVisible() {
		return
	}
	insights := a.cockpit.insights
	if !insights.heatLoaded {
		a.cockpitCard("heatmap", "Commit activity", historyIcon, func() {
			cockpitLoading(tr("Reading the history…"), 130)
		})
		return
	}
	heat := insights.heatmap
	line := a.cockpit.insights.heatmapLine
	actions := func() {
		// This card's own branch: choosing it never moves another card.
		a.cockpitFlatPicker(branchPickerSpec{
			input: &a.cockpit.insights.heatBranchInput, editing: &a.cockpit.insights.heatBranchEditing,
			shown: a.cockpit.insights.heatSelLabel,
			label: tr("Branch for Commit activity"), placeholder: tr("All branches"),
			choices: a.contributorBranchChoices, choose: a.selectHeatBranch,
		})
		cockpitToggleGroup(func() {
			if flat := cockpitViewToggle("Show commits as a grid of days", heatGridIcon, !line); flat {
				a.cockpit.insights.heatmapLine = false
			}
			if flat := cockpitViewToggle("Show commits as a line over the weeks", lineChartIcon, line); flat {
				a.cockpit.insights.heatmapLine = true
			}
		})
	}
	a.cockpitCardWithActions("heatmap", "Commit activity", historyIcon, actions, func() {
		theme := c.Theme()
		const cell, gap = 11, 3
		// As many weeks as fit, at least a quarter of a year.
		fit := int((width - 120) / (cell + gap))
		weeks := heat.Weeks
		if shown := min(max(fit, 13), len(weeks)); shown < len(weeks) {
			weeks = weeks[len(weeks)-shown:]
		}
		grid := func() {
			dayNames := []string{tr("Mon"), "", tr("Wed"), "", tr("Fri"), "", ""}
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
				ui.Column().Style(s.Gap(gap), s.Padding(15, 0, 0, 0), s.NoShrink(true)).Children(func() {
					for _, name := range dayNames {
						ui.Box().Style(s.Height(cell), s.Width(26)).Children(func() {
							if name != "" {
								ui.Text(name).Style(s.FontSize(theme.FontSize-3), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							}
						})
					}
				})
				ui.Column().Style(s.Gap(3)).Children(func() {
					// Month names, each over the weeks that start in it.
					ui.Row().Style(s.Gap(0), s.Height(12)).Children(func() {
						for start := 0; start < len(weeks); {
							month := weeks[start][0].Date.Month()
							end := start
							for end < len(weeks) && weeks[end][0].Date.Month() == month {
								end++
							}
							span := float32(end-start) * (cell + gap)
							// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
							c.Key(fmt.Sprintf("heat-month:%d", start))
							// TODO(mygo 1.0): .Width(span) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Width(span), s.Height(12), s.Overflow(s.Clip)).Children(func() {
								if end-start >= 2 {
									ui.Text(i18n.MonthLabel(weeks[start][0].Date, currentLanguage)).Style(s.FontSize(theme.FontSize-3), s.TextColor(s.Palette.
										TextMuted), s.SingleLine(true))
								}
							})
							start = end
						}
					})
					ui.Row().Style(s.Gap(gap)).Label(tr("Commits per day")).Children(func() {
						for weekIndex, week := range weeks {
							c.Key(fmt.Sprintf("heat-week:%d", weekIndex))
							ui.Column().Style(s.Gap(gap)).Children(func() {
								for dayIndex, day := range week {
									c.Key(fmt.Sprintf("heat-day:%d", dayIndex))
									box := ui.Box().Style(s.Width(cell), s.Height(cell), s.Radius(2))
									if !day.InRange {
										continue
									}
									// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
									box.Background(heatColor(theme, heatLevel(day.Count, heat.Max)))
									box.Tooltip(day.Date.Format("2006-01-02") + " · " + contributorCountLabel(day.Count))
									if day.Count > 0 {
										// Only days with commits answer a click, and no per-cell
										// button is built, so the grid stays one plain box a day.
										date := day.Date
										box.OnClick(func() { a.openHeatDay(date) })
									}
								}
							})
						}
					})
				})
			})
		}
		if line {
			a.cockpitHeatLine(weeks, cell+gap)
		} else {
			grid()
		}
		// The row is a little taller than its content asks for; the room goes
		// above the chips, which stay at the card's bottom edge, and the
		// Languages tile beside it stretches to the same height.
		ui.Box().Style(s.Height(cockpitActivityRowExtra), s.NoShrink(true))
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			cockpitChip(trf("%s commits in the last year", groupedNumber(heat.Total)), s.Palette.Success, nil)
			cockpitChip(trf("%d active days", heat.ActiveDays), s.Palette.TextMuted, nil)
			if heat.LongestStreak > 1 {
				cockpitChip(trf("longest streak %d days", heat.LongestStreak), s.Palette.TextMuted, nil)
			}
			if heat.Busiest.Count > 0 {
				busiest := heat.Busiest.Date
				if cockpitChipButton(trf("busiest day %s · %d commits", busiest.Format("2006-01-02"), heat.Busiest.Count), s.Palette.TextMuted) {
					a.openHeatDay(busiest)
				}
			}
			if line {
				return
			}
			ui.Spacer().Style(s.Grow(1))
			ui.Text(tr("Less")).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted))
			for level := 0; level <= 4; level++ {
				c.Key(fmt.Sprintf("heat-legend:%d", level))
				// TODO(mygo 1.0): .Background(heatColor(theme, level)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(cell), s.Height(cell), s.Radius(2), s.Background(heatColor(theme, level)))
			}
			ui.Text(tr("More")).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted))
		})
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
	c := ui.Current()
	insights := a.cockpit.insights
	if insights.healthUnavailable {
		return
	}
	actions := func() {
		if cockpitTextLink(tr("All"), tr("Open Branches"), tr("Open the Branches page")) {
			a.setWorkspaceTab(sectionBranches)
		}
	}
	a.cockpitCardWithActions("branch-health", "Branch health", branchesIcon, actions, func() {
		theme := c.Theme()
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case insights.healthErr != "":
			ui.Text(tr("Could not read the branches")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
			ui.Text(insights.healthErr).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
			return
		case !insights.healthLoaded:
			cockpitLoading(tr("Reading the branches…"), 130)
			return
		}
		health := insights.health
		// Three short tabs: the number and one word. What each group means (and
		// its threshold) is in its tooltip, so the card stays quiet when nothing
		// needs care.
		categories := []struct {
			name    string
			meaning string
			color   s.Color
		}{
			{tr("Merged"), tr("merged — safe to delete"), s.Palette.Success},
			{tr("Stale"), trf("stale (%d+ days)", branchStaleDays), s.Palette.Warning},
			{tr("Far behind"), trf("far behind (%d+ commits)", branchFarBehindAfter), s.Palette.Danger},
		}
		// A group with nothing in it cannot be chosen, and the list never opens on
		// an empty one while another has branches.
		selected := min(max(insights.healthCategory, 0), len(categories)-1)
		first := -1
		for index := range categories {
			if len(health.Groups[index]) > 0 {
				first = index
				break
			}
		}
		if first < 0 {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
				ui.Icon(commitIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Success))
				ui.Text(tr("All branches are healthy")).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		if len(health.Groups[selected]) == 0 {
			selected = first
		}
		// Left: the groups as a vertical tab list. Right: the chosen group's
		// branches, each opening in Branches. A row says only what matters for its
		// group: how old, or how far behind.
		now := time.Now()
		cockpitCentered(false, func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Align(s.Stretch), s.Gap(10)).Children(func() {
				ui.Column().Style(s.Width(150), s.NoShrink(true), s.Gap(2), s.Justify(s.SpaceEvenly)).Label(tr("Branch groups")).Children(func() {
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for index, category := range categories {
						index, category := index, category
						count := len(health.Groups[index])
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						c.Key(fmt.Sprintf("branch-group:%d", index))
						active := selected == index
						// Every tab has the same layout: dot, name, then the count at the
						// right edge, so the three line up whatever their state.
						tab := navButtonBase().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(32), s.Gap(8), s.Padding(0, 10), s.Align(s.Center), s.Radius(theme.Radius)).Label(fmt.Sprintf("%d %s", count, category.name)).
							Tooltip(category.meaning).Selected(active).Disabled(count == 0)
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						switch {
						case active:
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							tab.Background(category.color.Alpha(0.14))
						case count > 0 && tab.Hovered():
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							tab.Background(s.Palette.SurfaceHover)
						}
						tab.Children(func() {
							dot, label, number := category.color, s.Palette.Text, s.Palette.TextMuted
							if count == 0 {
								dot, label = s.Palette.TextMuted.Alpha(0.35), s.Palette.TextMuted.Alpha(0.6)
							}
							if active {
								number = category.color
							}
							// TODO(mygo 1.0): .Background(dot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dot), s.NoShrink(true))
							ui.Text(category.name).Style(s.FontSize(theme.FontSize-1), s.TextColor(label), s.SingleLine(true), s.Width(0), s.Grow(1), s.MinWidth(0))
							ui.Textf("%d", count).Style(s.FontSize(theme.FontSize-1), s.FontWeight(s.Bold), s.TextColor(number), s.SingleLine(true), s.NoShrink(true))
						})
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
						if tab.Clicked() && count > 0 {
							a.cockpit.insights.healthCategory = index
						}
					}
				})
				// TODO(mygo 1.0): .Background(s.Palette.Border.Alpha(0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(1), s.AlignSelf(s.Stretch), s.Background(s.Palette.Border.Alpha(0.6)), s.NoShrink(true))
				// The list scrolls when there are many.
				ui.ScrollView().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MaxHeight(158)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(0)).Children(func() {
						// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						for _, branch := range health.Groups[selected] {
							branch := branch
							c.Key("health-branch:" + branch.Name)
							row := navButtonBase().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Padding(4, 6), s.Align(s.Center), s.Radius(theme.Radius)).Role(ui.RoleOption).Label(branch.Name)
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if row.Hovered() {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								row.Background(s.Palette.SurfaceHover)
							}
							row.Children(func() {
								ui.Icon(branchIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
								ui.Text(branch.Name).Style(s.SingleLine(true), s.Width(0), s.Grow(1), s.MinWidth(0)).Tooltip(branch.Name)
								detail := cockpitBranchAge(branch.LastCommit, now)
								behind := selected == branchCategoryBehind && branch.Behind > 0
								if behind {
									detail = health.Default
								}
								ui.Text(detail).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
								if behind {
									countView(arrowDownIcon, strconv.Itoa(branch.Behind),
										trf("Commits on %s that this branch does not have.", health.Default), s.Palette.Warning, theme.FontSize-1)
								}
							})
							row.OnClick(func() {
								a.revealBranch(branch.Name)
							})
						}
					})
				})
			})
		})
	})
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
	ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Padding(2), s.NoShrink(true), s.Background(s.Palette.
		Background), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(7)).Children(body)
}

// cockpitViewToggle is a small icon button choosing between views of a card;
// the shown one is marked. It returns true when it is pressed.
func cockpitViewToggle(label string, icon *ui.SVG, active bool) bool {
	pressed := false
	flatToggleIconButton(label, label, icon, 15, 4, active, func() { pressed = true })
	return pressed
}

// heatLineDailyWeeks is how many weeks or fewer a zoomed line shows a point
// per day for.
const heatLineDailyWeeks = 12

// cockpitHeatLine draws the commits of each week as an area under a line, one
// point per week, lined up with the month names the grid would have.
func (a *app) cockpitHeatLine(weeks [][7]heatDay, step float32) {
	c := ui.Current()
	theme := c.Theme()
	// The plot keeps its width; zooming shows fewer weeks across it.
	insights := &a.cockpit.insights
	all := weeks
	width := step * float32(len(all))
	if insights.lineZoomed && insights.lineFirst >= 0 && insights.lineFirst < insights.lineLast && insights.lineLast < len(all) {
		weeks = all[insights.lineFirst : insights.lineLast+1]
	} else {
		insights.lineZoomed = false
	}
	// Zoomed in far enough, each point is a day, not a week.
	daily := insights.lineZoomed && len(weeks) <= heatLineDailyWeeks
	type linePoint struct {
		date  time.Time
		count int
	}
	var points []linePoint
	for _, week := range weeks {
		if daily {
			for _, day := range week {
				if day.InRange {
					points = append(points, linePoint{day.Date, day.Count})
				}
			}
			continue
		}
		total := 0
		for _, day := range week {
			total += day.Count
		}
		points = append(points, linePoint{week[0].Date, total})
	}
	step = width / float32(len(points))
	weeksPerPoint := float32(1)
	if daily {
		weeksPerPoint = 1.0 / 7
	}
	totals := make([]int, len(points))
	most := 1
	for index, point := range points {
		totals[index] = point.count
		most = max(most, point.count)
	}
	const height = 98
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Justify(s.Center), s.Align(s.Start), s.Gap(6)).Children(func() {
		ui.Column().Style(s.Width(26), s.Height(height), s.Padding(15, 0, 0, 0), s.Justify(s.SpaceBetween), s.NoShrink(true)).Children(func() {
			ui.Text(groupedNumber(most)).Style(s.FontSize(theme.FontSize-3), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			ui.Text("0").Style(s.FontSize(theme.FontSize-3), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Row().Style(s.Gap(0), s.Height(12)).Children(func() {
				for start := 0; start < len(points); {
					month := points[start].date.Month()
					end := start
					for end < len(points) && points[end].date.Month() == month {
						end++
					}
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					c.Key(fmt.Sprintf("heat-line-month:%d", start))
					// TODO(mygo 1.0): .Width(float32(end-start) * step) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(float32(end-start)*step), s.Height(12), s.Overflow(s.Clip)).Children(func() {
						if end-start >= 2 {
							ui.Text(i18n.MonthLabel(points[start].date, currentLanguage)).Style(s.FontSize(theme.FontSize-3), s.TextColor(s.Palette.
								TextMuted), s.SingleLine(true))
						}
					})
					start = end
				}
			})
			// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			plot := ui.Row().Style(s.Width(width), s.Height(height)).Label(tr("Commits per week"))
			// hovered is the week under the pointer, found as the frame is built
			// and drawn right after, with a dashed rule through it.
			hovered := -1
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			plot.HandleInput(func(event ui.InputEvent) bool {
				// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
				switch event.Kind {
				case ui.InputZoom:
					insights.zoomHeatLine(len(all), event.X/width, event.Scale)
					return true
				case ui.InputScroll:
					if event.Mods&(ui.Ctrl|ui.Super) != 0 && event.DY != 0 {
						insights.zoomHeatLine(len(all), event.X/width, float32(math.Exp(float64(-event.DY)/100)))
						return true
					}
					if insights.lineZoomed && math.Abs(float64(event.DX)) > math.Abs(float64(event.DY)) {
						insights.panHeatLine(len(all), event.DX/step*weeksPerPoint)
						return true
					}
				}
				return false
			})
			plot.Draw(func(p *ui.Painter, r ui.Rect) {
				point := func(index int) (float32, float32) {
					x := r.X + (float32(index)+0.5)*r.W/float32(len(totals))
					y := r.Y + r.H - 3 - (r.H-9)*float32(totals[index])/float32(most)
					return x, y
				}
				for _, share := range []float32{0, 0.5, 1} {
					var grid ui.Path
					y := r.Y + r.H - 3 - (r.H-9)*share
					grid.MoveTo(r.X, y).LineTo(r.X+r.W, y)
					p.StrokePath(&grid, 1, s.Palette.Border.Alpha(0.5))
				}
				var area, stroke ui.Path
				firstX, _ := point(0)
				lastX, _ := point(len(totals) - 1)
				area.MoveTo(firstX, r.Y+r.H-3)
				for index := range totals {
					x, y := point(index)
					area.LineTo(x, y)
					if index == 0 {
						stroke.MoveTo(x, y)
					} else {
						stroke.LineTo(x, y)
					}
				}
				area.LineTo(lastX, r.Y+r.H-3).Close()
				p.FillPath(&area, s.Palette.Accent.Alpha(0.2))
				p.StrokePath(stroke.Join(ui.RoundJoin), 1.75, s.Palette.Accent)
				if hovered >= 0 && hovered < len(totals) {
					x, y := point(hovered)
					var rule ui.Path
					rule.MoveTo(x, r.Y).LineTo(x, r.Y+r.H)
					rule.Dash(0, 4, 3)
					p.StrokePath(&rule, 1, s.Palette.TextMuted.Alpha(0.8))
					var dot ui.Path
					p.FillPath(dot.Circle(x, y, 3.5), s.Palette.Accent)
				}
				for index := range totals {
					if totals[index] == most {
						x, y := point(index)
						var dot ui.Path
						p.FillPath(dot.Circle(x, y, 3), s.Palette.Accent)
					}
				}
			})
			plot.Children(func() {
				for index, point := range points {
					c.Key(fmt.Sprintf("heat-line-week:%d", index))
					tip := point.date.Format("2006-01-02") + " · " + contributorCountLabel(totals[index])
					column := ui.Box().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Tooltip(tip)
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if column.Hovered() {
						hovered = index
					}
					if totals[index] > 0 {
						first := point.date
						days := 7
						if daily {
							days = 1
						}
						column.OnClick(func() { a.openHeatRange(first, days) })
					}
				}
			})
		})
	})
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

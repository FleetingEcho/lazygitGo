package app

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/legacy/ui"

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
func heatColor(theme *ui.Theme, level int) ui.Color {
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
func (a *app) cockpitHeatmapCard(c *ui.Context, width float32) {
	if !a.cockpitHeatmapVisible() {
		return
	}
	insights := a.cockpit.insights
	if !insights.heatLoaded {
		a.cockpitCard(c, "heatmap", "Commit activity", historyIcon, func() {
			cockpitLoading(c, tr("Reading the history…"), 130)
		})
		return
	}
	heat := insights.heatmap
	line := a.cockpit.insights.heatmapLine
	actions := func() {
		// This card's own branch: choosing it never moves another card.
		a.cockpitFlatPicker(c, branchPickerSpec{
			input: &a.cockpit.insights.heatBranchInput, editing: &a.cockpit.insights.heatBranchEditing,
			shown: a.cockpit.insights.heatSelLabel,
			label: tr("Branch for Commit activity"), placeholder: tr("All branches"),
			choices: a.contributorBranchChoices, choose: a.selectHeatBranch,
		})
		cockpitToggleGroup(c, func() {
			if flat := cockpitViewToggle(c, "Show commits as a grid of days", heatGridIcon, !line); flat {
				a.cockpit.insights.heatmapLine = false
			}
			if flat := cockpitViewToggle(c, "Show commits as a line over the weeks", lineChartIcon, line); flat {
				a.cockpit.insights.heatmapLine = true
			}
		})
	}
	a.cockpitCardWithActions(c, "heatmap", "Commit activity", historyIcon, actions, func() {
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
			ui.Row(c).FillWidth().MinWidth(0).Grow(1).Shrink(0).Center().Gap(6).Children(func() {
				ui.Column(c).Gap(gap).Padding(15, 0, 0, 0).Shrink(0).Children(func() {
					for _, name := range dayNames {
						ui.Box(c).Height(cell).Width(26).Children(func() {
							if name != "" {
								ui.Text(c, name).FontSize(theme.FontSize - 3).TextColor(theme.TextMuted).SingleLine()
							}
						})
					}
				})
				ui.Column(c).Gap(3).Children(func() {
					// Month names, each over the weeks that start in it.
					ui.Row(c).Gap(0).Height(12).Children(func() {
						for start := 0; start < len(weeks); {
							month := weeks[start][0].Date.Month()
							end := start
							for end < len(weeks) && weeks[end][0].Date.Month() == month {
								end++
							}
							span := float32(end-start) * (cell + gap)
							c.Key(fmt.Sprintf("heat-month:%d", start))
							ui.Box(c).Width(span).Height(12).Clip().Children(func() {
								if end-start >= 2 {
									ui.Text(c, i18n.MonthLabel(weeks[start][0].Date, currentLanguage)).FontSize(theme.FontSize - 3).
										TextColor(theme.TextMuted).SingleLine()
								}
							})
							start = end
						}
					})
					ui.Row(c).Gap(gap).Label(tr("Commits per day")).Children(func() {
						for weekIndex, week := range weeks {
							c.Key(fmt.Sprintf("heat-week:%d", weekIndex))
							ui.Column(c).Gap(gap).Children(func() {
								for dayIndex, day := range week {
									c.Key(fmt.Sprintf("heat-day:%d", dayIndex))
									box := ui.Box(c).Width(cell).Height(cell).Radius(2)
									if !day.InRange {
										continue
									}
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
			a.cockpitHeatLine(c, weeks, cell+gap)
		} else {
			grid()
		}
		// The row is a little taller than its content asks for; the room goes
		// above the chips, which stay at the card's bottom edge, and the
		// Languages tile beside it stretches to the same height.
		ui.Box(c).Height(cockpitActivityRowExtra).Shrink(0)
		ui.Row(c).AlignItems(ui.Center).Gap(6).Wrap().Children(func() {
			cockpitChip(c, trf("%s commits in the last year", groupedNumber(heat.Total)), theme.Success, nil)
			cockpitChip(c, trf("%d active days", heat.ActiveDays), theme.TextMuted, nil)
			if heat.LongestStreak > 1 {
				cockpitChip(c, trf("longest streak %d days", heat.LongestStreak), theme.TextMuted, nil)
			}
			if heat.Busiest.Count > 0 {
				busiest := heat.Busiest.Date
				if cockpitChipButton(c, trf("busiest day %s · %d commits", busiest.Format("2006-01-02"), heat.Busiest.Count), theme.TextMuted) {
					a.openHeatDay(busiest)
				}
			}
			if line {
				return
			}
			ui.Spacer(c).Grow(1)
			ui.Text(c, tr("Less")).FontSize(theme.FontSize - 2).TextColor(theme.TextMuted)
			for level := 0; level <= 4; level++ {
				c.Key(fmt.Sprintf("heat-legend:%d", level))
				ui.Box(c).Width(cell).Height(cell).Radius(2).Background(heatColor(theme, level))
			}
			ui.Text(c, tr("More")).FontSize(theme.FontSize - 2).TextColor(theme.TextMuted)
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
func (a *app) cockpitBranchHealthCard(c *ui.Context) {
	insights := a.cockpit.insights
	if insights.healthUnavailable {
		return
	}
	actions := func() {
		if cockpitTextLink(c, tr("All"), tr("Open Branches"), tr("Open the Branches page")) {
			a.setWorkspaceTab(sectionBranches)
		}
	}
	a.cockpitCardWithActions(c, "branch-health", "Branch health", branchesIcon, actions, func() {
		theme := c.Theme()
		switch {
		case insights.healthErr != "":
			ui.Text(c, tr("Could not read the branches")).Bold().FontSize(theme.FontSize - 1)
			ui.Text(c, insights.healthErr).TextColor(theme.Danger).FontSize(theme.FontSize - 1)
			return
		case !insights.healthLoaded:
			cockpitLoading(c, tr("Reading the branches…"), 130)
			return
		}
		health := insights.health
		// Three short tabs: the number and one word. What each group means (and
		// its threshold) is in its tooltip, so the card stays quiet when nothing
		// needs care.
		categories := []struct {
			name    string
			meaning string
			color   ui.Color
		}{
			{tr("Merged"), tr("merged — safe to delete"), theme.Success},
			{tr("Stale"), trf("stale (%d+ days)", branchStaleDays), theme.Warning},
			{tr("Far behind"), trf("far behind (%d+ commits)", branchFarBehindAfter), theme.Danger},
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
			ui.Row(c).FillWidth().MinWidth(0).Grow(1).Center().Gap(6).Children(func() {
				ui.Icon(c, commitIcon).FontSize(14).TextColor(theme.Success)
				ui.Text(c, tr("All branches are healthy")).FontSize(theme.FontSize - 1).TextColor(theme.TextMuted)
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
		cockpitCentered(c, false, func() {
			ui.Row(c).FillWidth().MinWidth(0).Grow(1).AlignItems(ui.Stretch).Gap(10).Children(func() {
				ui.Column(c).Width(150).Shrink(0).Gap(2).Justify(ui.SpaceEvenly).Label(tr("Branch groups")).Children(func() {
					for index, category := range categories {
						index, category := index, category
						count := len(health.Groups[index])
						c.Key(fmt.Sprintf("branch-group:%d", index))
						active := selected == index
						// Every tab has the same layout: dot, name, then the count at the
						// right edge, so the three line up whatever their state.
						tab := navButtonBase(c).FillWidth().MinWidth(0).Height(32).Gap(8).Padding(0, 10).AlignItems(ui.Center).
							Radius(theme.Radius).Label(fmt.Sprintf("%d %s", count, category.name)).
							Tooltip(category.meaning).Selected(active).Disabled(count == 0)
						switch {
						case active:
							tab.Background(category.color.Alpha(0.14))
						case count > 0 && tab.Hovered():
							tab.Background(theme.SurfaceHover)
						}
						tab.Children(func() {
							dot, label, number := category.color, theme.Text, theme.TextMuted
							if count == 0 {
								dot, label = theme.TextMuted.Alpha(0.35), theme.TextMuted.Alpha(0.6)
							}
							if active {
								number = category.color
							}
							ui.Box(c).Width(8).Height(8).Radius(4).Background(dot).Shrink(0)
							ui.Text(c, category.name).FontSize(theme.FontSize - 1).TextColor(label).SingleLine().Width(0).Grow(1).MinWidth(0)
							ui.Text(c, fmt.Sprintf("%d", count)).FontSize(theme.FontSize - 1).Bold().TextColor(number).SingleLine().Shrink(0)
						})
						if tab.Clicked() && count > 0 {
							a.cockpit.insights.healthCategory = index
						}
					}
				})
				ui.Box(c).Width(1).AlignSelf(ui.Stretch).Background(theme.Border.Alpha(0.6)).Shrink(0)
				// The list scrolls when there are many.
				ui.Scroll(c).Grow(1).Basis(0).MinWidth(0).MaxHeight(158).Children(func() {
					ui.Column(c).FillWidth().MinWidth(0).Gap(0).Children(func() {
						for _, branch := range health.Groups[selected] {
							branch := branch
							c.Key("health-branch:" + branch.Name)
							row := navButtonBase(c).FillWidth().MinWidth(0).Gap(8).Padding(4, 6).AlignItems(ui.Center).
								Radius(theme.Radius).Role(ui.RoleOption).Label(branch.Name)
							if row.Hovered() {
								row.Background(theme.SurfaceHover)
							}
							row.Children(func() {
								ui.Icon(c, branchIcon).FontSize(13).TextColor(theme.TextMuted).Shrink(0)
								ui.Text(c, branch.Name).SingleLine().Width(0).Grow(1).MinWidth(0).Tooltip(branch.Name)
								detail := cockpitBranchAge(branch.LastCommit, now)
								behind := selected == branchCategoryBehind && branch.Behind > 0
								if behind {
									detail = health.Default
								}
								ui.Text(c, detail).FontSize(theme.FontSize - 2).TextColor(theme.TextMuted).SingleLine().Shrink(0)
								if behind {
									countView(c, arrowDownIcon, strconv.Itoa(branch.Behind),
										trf("Commits on %s that this branch does not have.", health.Default), theme.Warning, theme.FontSize-1)
								}
							})
							if row.Clicked() {
								a.revealBranch(branch.Name)
							}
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
func cockpitToggleGroup(c *ui.Context, body func()) {
	theme := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(2).Padding(2).Shrink(0).
		Background(theme.Background).Border(1, theme.Border).Radius(7).Children(body)
}

// cockpitViewToggle is a small icon button choosing between views of a card;
// the shown one is marked. It returns true when it is pressed.
func cockpitViewToggle(c *ui.Context, label string, icon *ui.SVG, active bool) bool {
	pressed := false
	flatToggleIconButton(c, label, label, icon, 15, 4, active, func() { pressed = true })
	return pressed
}

// heatLineDailyWeeks is how many weeks or fewer a zoomed line shows a point
// per day for.
const heatLineDailyWeeks = 12

// cockpitHeatLine draws the commits of each week as an area under a line, one
// point per week, lined up with the month names the grid would have.
func (a *app) cockpitHeatLine(c *ui.Context, weeks [][7]heatDay, step float32) {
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
	ui.Row(c).FillWidth().MinWidth(0).Justify(ui.Center).AlignItems(ui.Start).Gap(6).Children(func() {
		ui.Column(c).Width(26).Height(height).Padding(15, 0, 0, 0).Justify(ui.SpaceBetween).Shrink(0).Children(func() {
			ui.Text(c, groupedNumber(most)).FontSize(theme.FontSize - 3).TextColor(theme.TextMuted).SingleLine()
			ui.Text(c, "0").FontSize(theme.FontSize - 3).TextColor(theme.TextMuted).SingleLine()
		})
		ui.Column(c).Gap(3).Children(func() {
			ui.Row(c).Gap(0).Height(12).Children(func() {
				for start := 0; start < len(points); {
					month := points[start].date.Month()
					end := start
					for end < len(points) && points[end].date.Month() == month {
						end++
					}
					c.Key(fmt.Sprintf("heat-line-month:%d", start))
					ui.Box(c).Width(float32(end-start) * step).Height(12).Clip().Children(func() {
						if end-start >= 2 {
							ui.Text(c, i18n.MonthLabel(points[start].date, currentLanguage)).FontSize(theme.FontSize - 3).
								TextColor(theme.TextMuted).SingleLine()
						}
					})
					start = end
				}
			})
			plot := ui.Row(c).Width(width).Height(height).Label(tr("Commits per week"))
			// hovered is the week under the pointer, found as the frame is built
			// and drawn right after, with a dashed rule through it.
			hovered := -1
			plot.HandleInput(func(event ui.InputEvent) bool {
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
					p.StrokePath(&grid, 1, theme.Border.Alpha(0.5))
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
				p.FillPath(&area, theme.Accent.Alpha(0.2))
				p.StrokePath(stroke.Join(ui.RoundJoin), 1.75, theme.Accent)
				if hovered >= 0 && hovered < len(totals) {
					x, y := point(hovered)
					var rule ui.Path
					rule.MoveTo(x, r.Y).LineTo(x, r.Y+r.H)
					rule.Dash(0, 4, 3)
					p.StrokePath(&rule, 1, theme.TextMuted.Alpha(0.8))
					var dot ui.Path
					p.FillPath(dot.Circle(x, y, 3.5), theme.Accent)
				}
				for index := range totals {
					if totals[index] == most {
						x, y := point(index)
						var dot ui.Path
						p.FillPath(dot.Circle(x, y, 3), theme.Accent)
					}
				}
			})
			plot.Children(func() {
				for index, point := range points {
					c.Key(fmt.Sprintf("heat-line-week:%d", index))
					tip := point.date.Format("2006-01-02") + " · " + contributorCountLabel(totals[index])
					column := ui.Box(c).Width(0).Grow(1).MinWidth(0).FillHeight().Tooltip(tip)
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

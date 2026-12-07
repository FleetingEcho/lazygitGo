package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Activity Center is the one place that lists what has happened across
// every open repository: commands, Safety Journal records, Agent task
// activity, transfers and notices. It only reads the existing activity
// projection; opening a row goes through activityFeed.Open, the same
// stable-ID navigation the Overview uses.

const activityCenterResultLimit = 200

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type activityCenterState struct {
	open    bool
	query   string
	search  ui.Handle
	scroll  ui.ScrollState
	reveal  bool
	notice  string
	restore focusRestoreTarget

	selected int
	// sources limits the list to some activity sources; empty means all.
	sources map[activitySource]bool
	// attention limits the list to warnings and errors.
	attention bool
	// repository limits the list to one open repository's location; "" is all.
	repository string
	// view is the feed of activity or the list of contributors.
	view         int
	contributors contributorsState
}

var activityCenterSources = []activitySource{
	activitySourceCommand, activitySourceJournal, activitySourceAgent, activitySourceTransfer, activitySourceNotice,
}

// activityInputs gathers the activity of every open repository tab.
func (s *shell) activityInputs() activityInputs {
	var inputs activityInputs
	for _, tab := range s.tabs {
		if tab == nil {
			continue
		}
		if input, ok := tab.app.activityInput(); ok {
			inputs.Apps = append(inputs.Apps, input)
		}
	}
	return inputs
}

func (s *shell) activityCenterQuery() activityQuery {
	query := activityQuery{
		Repository: s.activity.repository, Text: s.activity.query, Limit: activityCenterResultLimit,
	}
	if len(s.activity.sources) > 0 {
		query.Sources = make(map[activitySource]bool, len(s.activity.sources))
		for source := range s.activity.sources {
			query.Sources[source] = true
		}
	}
	if s.activity.attention {
		query.Severities = map[activitySeverity]bool{activitySeverityWarning: true, activitySeverityError: true}
	}
	return query
}

func (s *shell) activityCenterItems() []activityItem {
	return (activityFeed{}).Project(s.activityInputs(), s.activityCenterQuery())
}

// activityRepositories lists the open repositories by their tab title, keyed
// by the location activity targets use.
func (s *shell) activityRepositories() []struct{ location, title string } {
	var repositories []struct{ location, title string }
	seen := map[string]bool{}
	for _, tab := range s.tabs {
		if tab == nil || tab.app == nil {
			continue
		}
		location := activityLocation(tab.app)
		if location == "" || seen[location] {
			continue
		}
		if _, ok := tab.app.activityInput(); !ok {
			continue
		}
		seen[location] = true
		repositories = append(repositories, struct{ location, title string }{location, tab.title()})
	}
	return repositories
}

func (s *shell) openActivityCenter() { s.openActivityCenterView(activityViewFeed) }

// openActivityCenterView opens the center on its activity feed or its list of
// contributors.
func (s *shell) openActivityCenterView(view int) {
	if s == nil || s.activity.open {
		return
	}
	a := s.activeApp()
	if a != nil && a.modalOpen() {
		return
	}
	if s.palette.open {
		s.closeCommandPalette(false)
	}
	s.activity = activityCenterState{open: true, reveal: true, view: view}
	if a != nil {
		s.activity.restore = focusRestoreTarget{app: a, pane: a.keyboardLastPane}
	}
	s.activity.search.CancelFocus()
	s.invalidate()
}

func (s *shell) closeActivityCenter(restore bool) {
	if s == nil || !s.activity.open {
		return
	}
	target := s.activity.restore
	s.activity.open = false
	s.activity.query = ""
	s.activity.notice = ""
	s.activity.restore = focusRestoreTarget{}
	s.activity.search.CancelFocus()
	if restore && target.app != nil && !target.app.modalOpen() && s.activeApp() == target.app && target.pane != "" {
		target.app.keyboardFocus = target.pane
	}
	s.invalidate()
}

// openActivityItem navigates to what a row describes and leaves the center, so
// the destination is what the user sees.
func (s *shell) openActivityItem(item activityItem) {
	result := (activityFeed{}).Open(s.commandContext(), item.Target)
	if !result.Opened {
		s.activity.notice = tr(result.Reason)
		if s.activity.notice == "" {
			s.activity.notice = tr("This activity has no available navigation target")
		}
		return
	}
	s.closeActivityCenter(false)
}

func activitySeverityGlyph(theme *ui.Theme, severity activitySeverity) (*ui.SVG, style.Color) {
	switch severity {
	case activitySeverityError:
		return conflictIcon, theme.Danger
	case activitySeverityWarning:
		return conflictIcon, theme.Warning
	case activitySeveritySuccess:
		return commandSuccessIcon, theme.Success
	default:
		return historyIcon, theme.TextMuted
	}
}

// activityTimeLabel is the clock time for today's activity and the date with
// the time for older activity.
func activityTimeLabel(at, now time.Time) string {
	if at.IsZero() {
		return ""
	}
	at = at.Local()
	now = now.Local()
	if at.Year() == now.Year() && at.YearDay() == now.YearDay() {
		return at.Format("15:04")
	}
	return i18n.DateTimeLabel(at, currentLanguage)
}

func (s *shell) activityCenterView() {
	c := ui.Current()
	if !s.activity.open {
		return
	}
	theme := c.Theme()
	contributorsView := s.activity.view == activityViewContributors
	var items []activityItem
	if contributorsView {
		s.ensureContributors()
	} else {
		items = s.activityCenterItems()
	}
	switch {
	case len(items) == 0:
		s.activity.selected = 0
	case s.activity.selected >= len(items):
		s.activity.selected = len(items) - 1
	case s.activity.selected < 0:
		s.activity.selected = 0
	}
	move := func(delta int) {
		if contributorsView {
			s.moveContributor(delta)
			return
		}
		if len(items) == 0 {
			return
		}
		s.activity.selected = (s.activity.selected + delta + len(items)) % len(items)
		s.activity.reveal = true
		s.activity.notice = ""
	}
	openSelected := func() {
		if contributorsView {
			s.toggleSelectedContributor()
			return
		}
		if len(items) > 0 {
			s.openActivityItem(items[s.activity.selected])
		}
	}
	repositories := s.activityRepositories()
	titleOf := func(location string) string {
		for _, repository := range repositories {
			if repository.location == location {
				return repository.title
			}
		}
		return ""
	}
	chip := func(label string, active bool, toggle func()) {
		button := navButtonBase().Style(style.Padding(3, 10), style.Radius(999), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
			Label(label).Selected(active)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case active:
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			button.Background(style.Palette.Accent.Alpha(0.18)).Border(1, style.Palette.Accent.Alpha(0.6))
		case button.Hovered():
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			button.Background(style.Palette.SurfaceHover)
		}
		button.Children(func() {
			color := style.Palette.TextMuted
			if active {
				color = style.Palette.Accent
			}
			ui.Text(label).Style(style.FontSize(theme.FontSize-1), style.TextColor(color), style.SingleLine(true))
		})
		// TODO(mygo 1.0): this handler changes s.activity.selected, s.activity.reveal, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		button.OnClick(func() {
			toggle()
			s.activity.selected = 0
			s.activity.reveal = true
		})
	}

	ui.Overlay(func() {
		back := ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		back.Children(func() {
			panel := ui.Column().Style(style.Width(820), style.MaxWidth(style.Percent(94)), style.Height(620), style.MaxHeight(style.Percent(90)), style.Padding(18), style.Gap(12), style.Background(style.Palette.
				Background), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border), style.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Activity Center"))
			panel.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Icon(historyIcon).Style(style.FontSize(20), style.TextColor(style.Palette.Accent))
					ui.Column().Style(style.Gap(2), style.Grow(1), style.MinWidth(0)).Children(func() {
						ui.Text(tr("Activity Center")).Style(style.FontSize(19), style.FontWeight(style.Bold))
						subtitle := tr("Commands, Safety Journal, Agent tasks, transfers and notices across open repositories")
						if contributorsView {
							subtitle = tr("Who contributed to the active repository, how much, and what they committed")
						}
						ui.Text(subtitle).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true))
					})
					iconButton("Close Activity Center", "Escape", closeIcon, false, func() { s.closeActivityCenter(true) })
				})
				ui.Row().Style(style.Align(style.Center), style.Gap(6)).Label(tr("Activity views")).Children(func() {
					chip(tr("Activity"), !contributorsView, func() { s.activity.view = activityViewFeed })
					chip(tr("Contributors"), contributorsView, func() { s.activity.view = activityViewContributors })
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if contributorsView {
						if a := s.activeApp(); a != nil {
							a.contributorBranchPicker(190)
						}
						ui.Text("·").Style(style.TextColor(style.Palette.TextMuted))
						nameLabel := tr("Name")
						if currentLanguage != defaultLanguage {
							nameLabel = tr("Contributor name")
						}
						for _, order := range []struct {
							label string
							sort  int
						}{{tr("Most commits"), contributorSortCommits}, {tr("Most recent"), contributorSortRecent}, {nameLabel, contributorSortName}} {
							order := order
							chip(order.label, s.activity.contributors.sortBy == order.sort, func() {
								s.activity.contributors.sortBy = order.sort
								s.activity.contributors.limit = 0
							})
						}
					}
				})
				placeholder := tr("Search activity by title, repository or state")
				if contributorsView {
					placeholder = tr("Search contributors by name or email")
				}
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep s.activity.query in a *ui.Signal and pass it
				// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
				search := recordedField(ui.TextInput(&s.activity.query)).Bind(&s.activity.search).
					Label(tr("Search activity")).Placeholder(placeholder).Search().AutoFocus()
				s.activity.search.OnShortcut(0, ui.KeyEscape, func() { s.closeActivityCenter(true) })
				s.activity.search.OnShortcut(0, ui.KeyUp, func() { move(-1) })
				s.activity.search.OnShortcut(0, ui.KeyDown, func() { move(1) })
				search.OnSubmit(openSelected)
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if search.Changed() {
					s.activity.contributors.limit = 0
					s.activity.contributors.selected = 0
					s.activity.selected = 0
					s.activity.reveal = true
					s.activity.notice = ""
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !contributorsView {
					ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Wrap(true)).Label(tr("Activity filters")).Children(func() {
						chip(tr("Needs attention"), s.activity.attention, func() { s.activity.attention = !s.activity.attention })
						for _, source := range activityCenterSources {
							source := source
							chip(activitySourceLabel(source), s.activity.sources[source], func() {
								if s.activity.sources == nil {
									s.activity.sources = map[activitySource]bool{}
								}
								if s.activity.sources[source] {
									delete(s.activity.sources, source)
								} else {
									s.activity.sources[source] = true
								}
							})
						}
					})
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !contributorsView && len(repositories) > 1 {
					ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Wrap(true)).Label(tr("Repository filter")).Children(func() {
						chip(tr("All repositories"), s.activity.repository == "", func() { s.activity.repository = "" })
						for _, repository := range repositories {
							repository := repository
							chip(repository.title, s.activity.repository == repository.location, func() {
								if s.activity.repository == repository.location {
									s.activity.repository = ""
								} else {
									s.activity.repository = repository.location
								}
							})
						}
					})
				}
				ui.Divider()
				ui.ScrollView().Style(style.Grow(1)).TrackScroll(&s.activity.scroll).Children(func() {
					if contributorsView {
						s.contributorsList(theme)
						return
					}
					if len(items) == 0 {
						ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(24)).Children(func() {
							ui.Icon(historyIcon).Style(style.FontSize(25), style.TextColor(style.Palette.TextMuted))
							ui.Text(tr("No activity matches")).Style(style.FontWeight(style.Bold))
							ui.Text(tr("Activity appears here as you run commands, change history, run Agent tasks and transfer files. Clear a filter to see more.")).
								Style(style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center), style.MaxWidth(460))
						})
						return
					}
					now := time.Now()
					ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Role(ui.RoleListBox).Label(tr("Activity")).Children(func() {
						for index, item := range items {
							index, item := index, item
							// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
							c.Key("activity-center:" + item.ID.String())
							s.activityCenterRow(item, titleOf(item.Target.RepositoryID), now,
								index == s.activity.selected, s.activity.reveal, len(repositories) > 1, func() {
									s.activity.selected = index
									s.openActivityItem(item)
								})
						}
						s.activity.reveal = false
					})
				})
				ui.Divider()
				ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Text(tr("↑↓ Navigate · Enter Open · Escape Close")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.Grow(1))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if s.activity.notice != "" {
						ui.Text(s.activity.notice).Style(style.TextColor(style.Palette.Warning), style.FontSize(theme.FontSize-1), style.MaxWidth(420), style.SingleLine(true)).Tooltip(s.activity.notice)
					} else {
						count := activityCountLabel(len(items))
						if contributorsView {
							count = contributorsCountLabel(len(s.visibleContributors()))
							if shown := len(s.shownContributors()); shown < len(s.visibleContributors()) {
								count = trf("Showing %d of %d contributors", shown, len(s.visibleContributors()))
							}
						}
						ui.Text(count).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
					}
				})
			})
			back.OverlayShortcut(0, ui.KeyUp, func() {
				move(-1)
			})
			back.OverlayShortcut(0, ui.KeyDown, func() {
				move(1)
			})
			back.OverlayShortcut(0, ui.KeyEnter, func() {
				openSelected()
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				s.closeActivityCenter(true)
			}
		})
	})
}

func activityCountLabel(count int) string {
	if count == 1 {
		return tr("1 item")
	}
	if count >= activityCenterResultLimit {
		return fmt.Sprintf(tr("Showing the latest %d items"), count)
	}
	return fmt.Sprintf(tr("%d items"), count)
}

func (s *shell) activityCenterRow(item activityItem, repositoryTitle string, now time.Time, selected, reveal, showRepository bool, open func()) {
	c := ui.Current()
	theme := c.Theme()
	label := item.Title + " — " + activityStateLabel(item.State)
	row := navButtonBase().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(10), style.Padding(8, 10), style.Radius(theme.Radius)).Role(ui.RoleOption).Label(label).Selected(selected)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if selected {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(style.Palette.Accent.Alpha(0.12)).Border(1, style.Palette.Accent.Alpha(0.55))
		if reveal {
			// TODO(mygo 1.0): ui.ScrollNearest is gone: leave ScrollIntoViewOptions' Align unset, which scrolls as little as shows the element
			row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: ui.ScrollNearest})
		}
	} else if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(style.Palette.SurfaceHover)
	}
	row.Children(func() {
		glyph, color := activitySeverityGlyph(theme, item.Severity)
		// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(glyph).Style(style.FontSize(16), style.TextColor(color), style.NoShrink(true))
		ui.Column().Style(style.Gap(2), style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Text(item.Title).Style(style.FontWeight(style.Bold), style.SingleLine(true), style.TextColor(style.Palette.Text))
			if item.Description != "" {
				ui.Text(item.Description).Style(style.FontSize(theme.FontSize-1), style.SingleLine(true), style.MinWidth(0), style.TextColor(style.Palette.
					TextMuted)).Tooltip(item.Description)
			}
			meta := []string{activitySourceLabel(item.Source), activityPersistenceLabel(item.Persistence)}
			if showRepository && repositoryTitle != "" {
				meta = append([]string{repositoryTitle}, meta...)
			}
			ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(theme.FontSize-2), style.SingleLine(true), style.TextColor(style.Palette.TextMuted))
		})
		ui.Column().Style(style.Gap(2), style.NoShrink(true), style.Align(style.End)).Children(func() {
			// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(activityStateLabel(item.State)).Style(style.FontSize(theme.FontSize-2), style.TextColor(color), style.SingleLine(true))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if when := activityTimeLabel(activityTimestamp(item.OccurredAt, item.UpdatedAt), now); when != "" {
				ui.Text(when).Style(style.FontSize(theme.FontSize-2), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			}
		})
		ui.Icon(chevronRightIcon).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
	})
	row.OnClick(func() {
		open()
	})
}

func contributorsCountLabel(count int) string {
	if count == 1 {
		return tr("1 contributor")
	}
	return trf("%d contributors", count)
}

package app

import (
	"fmt"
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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type activityCenterState struct {
	open    bool
	query   string
	search  ui.Element
	scroll  *ui.ScrollState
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
	// uiport: stub. Original: git show a64f6cf:internal/app/activity_center.go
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
	// uiport: stub. Original: git show a64f6cf:internal/app/activity_center.go
}

func contributorsCountLabel(count int) string {
	if count == 1 {
		return tr("1 contributor")
	}
	return trf("%d contributors", count)
}

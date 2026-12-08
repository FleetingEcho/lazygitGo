package app

import (
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit_insights.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit_insights.go
}

// cockpitViewToggle is a small icon button choosing between views of a card;
// the shown one is marked. It returns true when it is pressed.
func cockpitViewToggle(label string, icon *ui.SVG, active bool) bool {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit_insights.go
	return *new(bool)
}

// heatLineDailyWeeks is how many weeks or fewer a zoomed line shows a point
// per day for.
const heatLineDailyWeeks = 12

// cockpitHeatLine draws the commits of each week as an area under a line, one
// point per week, lined up with the month names the grid would have.
func (a *app) cockpitHeatLine(weeks [][7]heatDay, step float32) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit_insights.go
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

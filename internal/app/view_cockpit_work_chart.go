package app

import (
	s "github.com/egoist/mygo/style"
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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_cockpit_work_chart.go
}

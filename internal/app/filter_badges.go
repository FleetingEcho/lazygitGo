package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// filterBadgeSeparator joins badge texts into one comparable value, so a row
// is made again only when a badge changes.
const filterBadgeSeparator = "\x00"

// filterBadgeRow draws what a filter in force narrows to on a line of its own:
// one badge for each thing it asks for, side by side, wrapping onto the next
// line instead of cutting any of them short. trailing, when given, ends the
// row (a clear button). It draws nothing while no badge is named.
func filterBadgeRow(parts func() []string, trailing func()) {
	ui.DynamicOn(live(func() string { return strings.Join(parts(), filterBadgeSeparator) }), func(joined string) {
		filterBadgesOf(joined, trailing)
	})
}

// filterBadgesOf draws the row for badges already joined with the separator.
func filterBadgesOf(joined string, trailing func()) {
	if joined == "" {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
		for _, text := range strings.Split(joined, filterBadgeSeparator) {
			ui.Badge(text).Tooltip(text).Style(s.MaxWidth(s.Percent(100)))
		}
		if trailing != nil {
			ui.Spacer()
			trailing()
		}
	})
}

// joinFilterBadges joins badge texts for a value that must stay comparable.
func joinFilterBadges(parts []string) string {
	return strings.Join(parts, filterBadgeSeparator)
}

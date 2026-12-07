package app

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitRefBadges draws the branches, remote branches, tags and HEAD that point
// at a commit, as small colored labels before its subject: the checked-out
// branch in green, other branches blue, remote ones purple, tags amber. A
// commit with more than three shows three and how many more.
func (a *app) commitRefBadges(theme *ui.Theme, commit repository.Commit, selected bool) {
	const shown = 3
	refs := commit.Refs
	for index, ref := range refs {
		if index == shown {
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("+"+strconv.Itoa(len(refs)-shown)).Style(s.FontSize(theme.FontSize-2), s.TextColor(theme.TextMuted), s.NoShrink(true))
			return
		}
		color := theme.Accent
		switch {
		case ref.Head:
			color = theme.Success
		case ref.Kind == repository.CommitRefRemote:
			color = s.Hex("#a78bfa")
		case ref.Kind == repository.CommitRefTag:
			color = theme.Warning
		}
		label := ref.Name
		if ref.Head && ref.Kind == repository.CommitRefBranch {
			label = "HEAD · " + ref.Name
		}
		fill, border, text := color.Alpha(0.2), color.Alpha(0.55), color
		if selected {
			// On the chosen row's accent fill, the label's own color would melt
			// into it: the text color the row itself uses reads on any accent.
			fill, border, text = theme.AccentText.Alpha(0.16), theme.AccentText.Alpha(0.75), theme.AccentText
		}
		// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		badge := ui.Row().Style(s.Padding(0, 6), s.Radius(4), s.NoShrink(true), s.Align(s.Center), s.Background(fill), s.BorderWidth(1), s.BorderColor(border)).Tooltip(ref.Name)
		badge.Children(func() {
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(s.FontSize(theme.FontSize-2), s.TextColor(text), s.SingleLine(true), s.FontWeight(s.Bold))
		})
	}
}

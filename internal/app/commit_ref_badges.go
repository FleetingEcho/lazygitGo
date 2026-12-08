package app

import (
	"strconv"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitRefBadges draws the branches, remote branches, tags and HEAD that point
// at a commit, as small colored labels before its subject: the checked-out
// branch in green, other branches blue, remote ones purple, tags amber. A
// commit with more than three shows three and how many more.
func (a *app) commitRefBadges(c *ui.Context, theme *ui.Theme, commit repository.Commit, selected bool) {
	const shown = 3
	refs := commit.Refs
	for index, ref := range refs {
		if index == shown {
			ui.Text(c, "+"+strconv.Itoa(len(refs)-shown)).FontSize(theme.FontSize - 2).TextColor(theme.TextMuted).Shrink(0)
			return
		}
		color := theme.Accent
		switch {
		case ref.Head:
			color = theme.Success
		case ref.Kind == repository.CommitRefRemote:
			color = ui.Hex("#a78bfa")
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
		badge := ui.Row(c).Padding(0, 6).Radius(4).Shrink(0).AlignItems(ui.Center).
			Background(fill).Border(1, border).Tooltip(ref.Name)
		badge.Children(func() {
			ui.Text(c, label).FontSize(theme.FontSize - 2).TextColor(text).SingleLine().Bold()
		})
	}
}

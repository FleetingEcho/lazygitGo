package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// heatDayCommitLimit bounds the one Git read behind a day's list. The window it
// reads is two days wide, so a repository that commits this much in two days is
// far past what the list is for.
const heatDayCommitLimit = 1000

// heatDayDetail is the modal that lists the commits of one day of the Commit
// activity grid. Nothing is read until a day is chosen, and then one bounded
// `git log` serves it, so the grid itself stays as cheap as it was.
type heatDayDetail struct {
	open bool
	// date is the first day listed and days how many follow it: one for a grid
	// cell, seven for a point of the weekly line.
	date    time.Time
	days    int
	commits []repository.Commit
	loading bool
	err     string
	token   uint64
	scroll  ui.ScrollState
}

// openHeatDay opens the list for one local day of the branch the grid follows.
func (a *app) openHeatDay(day time.Time) { a.openHeatRange(day, 1) }

// openHeatRange lists the commits of days local days from first.
func (a *app) openHeatRange(day time.Time, days int) {
	detail := &a.cockpit.insights.day
	*detail = heatDayDetail{open: true, date: day, days: days, token: detail.token + 1}
	if a.session == nil {
		return
	}
	detail.loading = true
	token, generation := detail.token, a.generation
	session := a.session
	ctx := a.repositoryWork.Context()
	// Git can only narrow by committer time, which is never before the author
	// time the grid counts, so the window starts at the day and runs two days on
	// to take in a commit that was committed a little after it was written. The
	// exact day is then picked from the author time, as the grid counted it.
	filter := repository.CommitFilter{
		Branch: a.cockpit.insights.heatBranch,
		Since:  day,
		Until:  day.AddDate(0, 0, days+2).Add(-time.Minute),
		Limit:  heatDayCommitLimit,
	}
	go func() {
		defer a.recoverBackground()
		commits, err := requireCommitSearchSession(session).SearchCommits(ctx, filter)
		a.update(func() {
			current := &a.cockpit.insights.day
			if generation != a.generation || current.token != token {
				return
			}
			current.loading = false
			if err != nil {
				current.err = safeError(err)
				return
			}
			current.commits = commitsInDays(commits, day, days)
		})
	}()
}

// commitsInDays keeps the commits written on days local days from first, in
// the order given.
func commitsInDays(commits []repository.Commit, first time.Time, days int) []repository.Commit {
	end := first.AddDate(0, 0, days)
	kept := make([]repository.Commit, 0, len(commits))
	for _, commit := range commits {
		written := time.Unix(commit.UnixTimestamp, 0).In(first.Location())
		if !written.Before(first) && written.Before(end) {
			kept = append(kept, commit)
		}
	}
	return kept
}

// cockpitHeatDayModal draws the open day's commits; choosing one shows it in
// History.
func (a *app) cockpitHeatDayModal(c *ui.Context) {
	detail := &a.cockpit.insights.day
	if !detail.open {
		return
	}
	theme := c.Theme()
	subtitle := detail.date.Format("2006-01-02")
	if detail.days > 1 {
		subtitle += " – " + detail.date.AddDate(0, 0, detail.days-1).Format("2006-01-02")
	}
	if !detail.loading && detail.err == "" {
		subtitle += " · " + contributorCountLabel(len(detail.commits))
	}
	a.repositoryFormModalWith(c, &detail.open, 600, "Commit activity", subtitle, historyIcon, func() {
		switch {
		case detail.loading:
			cockpitLoading(c, tr("Reading the history…"), 120)
		case detail.err != "":
			ui.Text(c, detail.err).TextColor(theme.Danger)
		default:
			// Only the rows in view are built by the scroll's own clipping; the
			// list is already bounded to one day.
			ui.Scroll(c).FillWidth().MinWidth(0).MaxHeight(420).TrackScroll(&detail.scroll).Children(func() {
				ui.Column(c).FillWidth().MinWidth(0).Padding(0, scrollbarGutter(theme), 0, 0).Children(func() {
					for index, commit := range detail.commits {
						commit := commit
						c.Key(fmt.Sprintf("heat-day-commit:%d:%s", index, commit.Hash))
						subject := strings.TrimSpace(commit.Subject)
						if subject == "" {
							subject = commit.ShortHash
						}
						row := navButtonBase(c).FillWidth().MinWidth(0).Gap(12).Padding(8, 8).
							AlignItems(ui.Center).Clip().Radius(theme.Radius).Role(ui.RoleOption).Label(subject)
						if row.Hovered() {
							row.Background(theme.SurfaceHover)
						}
						timeFormat := "15:04"
						if detail.days > 1 {
							timeFormat = "01-02 15:04"
						}
						row.Children(func() {
							a.authorAvatar(c, commit, 32)
							ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
								ui.Text(c, subject).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
								// Hash, author and the time of day: the day is the modal's own.
								meta := commit.ShortHash + "  " + authorLabel(commit.AuthorName, commit.AuthorEmail) + "  " +
									time.Unix(commit.UnixTimestamp, 0).In(detail.date.Location()).Format(timeFormat)
								ui.Text(c, meta).SingleLine().Ellipsis("…").MinWidth(0).
									TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
							})
						})
						if row.Clicked() {
							detail.open = false
							a.showCommitInHistory(commit.Hash)
						}
					}
				})
			})
		}
	}, nil)
}

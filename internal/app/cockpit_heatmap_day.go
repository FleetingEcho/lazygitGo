package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// heatDayCommitLimit bounds the one Git read behind a day's list. The window it
// reads is two days wide, so a repository that commits this much in two days is
// far past what the list is for.
const heatDayCommitLimit = 1000

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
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
func (a *app) cockpitHeatDayModal() {
	c := ui.Current()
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
	a.repositoryFormModalWith(&detail.open, 600, "Commit activity", subtitle, historyIcon, func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case detail.loading:
			cockpitLoading(tr("Reading the history…"), 120)
		case detail.err != "":
			ui.Text(detail.err).Style(s.TextColor(s.Palette.Danger))
		default:
			// Only the rows in view are built by the scroll's own clipping; the
			// list is already bounded to one day.
			ui.ScrollView().Style(s.Width(s.Fill), s.MinWidth(0), s.MaxHeight(420)).TrackScroll(&detail.scroll).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(0, scrollbarGutter(theme), 0, 0)).Children(func() {
					for index, commit := range detail.commits {
						commit := commit
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						c.Key(fmt.Sprintf("heat-day-commit:%d:%s", index, commit.Hash))
						subject := strings.TrimSpace(commit.Subject)
						if subject == "" {
							subject = commit.ShortHash
						}
						row := navButtonBase().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(12), s.Padding(8, 8), s.Align(s.Center), s.Overflow(s.Clip), s.Radius(theme.Radius)).Role(ui.RoleOption).Label(subject)
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if row.Hovered() {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							row.Background(s.Palette.SurfaceHover)
						}
						timeFormat := "15:04"
						if detail.days > 1 {
							timeFormat = "01-02 15:04"
						}
						row.Children(func() {
							a.authorAvatar(commit, 32)
							ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text(subject).Style(s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
								// Hash, author and the time of day: the day is the modal's own.
								meta := commit.ShortHash + "  " + authorLabel(commit.AuthorName, commit.AuthorEmail) + "  " +
									time.Unix(commit.UnixTimestamp, 0).In(detail.date.Location()).Format(timeFormat)
								ui.Text(meta).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.TextColor(s.Palette.
									TextMuted), s.FontSize(theme.FontSize-1))
							})
						})
						// TODO(mygo 1.0): this handler changes detail.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						row.OnClick(func() {
							detail.open = false
							a.showCommitInHistory(commit.Hash)
						})
					}
				})
			})
		}
	}, nil)
}

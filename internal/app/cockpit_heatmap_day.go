package app

import (
	"time"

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
	scroll  *ui.ScrollState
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
	// uiport: stub. Original: git show 6290ff7:internal/app/cockpit_heatmap_day.go
}

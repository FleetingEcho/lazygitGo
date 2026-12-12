package app

import (
	"context"
	"fmt"
	st "github.com/egoist/mygo/style"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Activity Center's second view lists the people behind the repository's
// history: who contributed, how much, and when they last did. Choosing one
// shows what they committed most recently; a commit opens its action list in
// the command palette, and the whole history can be narrowed to them.

const (
	activityViewFeed = iota
	activityViewContributors

	// contributorRecentLimit is how many of a contributor's commits are read at
	// first, and how many more each "show more" adds.
	contributorRecentLimit = 50

	// contributorPageSize is how many contributors are drawn at first and how
	// many each "show more" adds.
	contributorPageSize = 50
)

// How the contributor list is ordered.
const (
	contributorSortCommits = 0
	contributorSortRecent  = 1
	contributorSortName    = 2
)

// contributorSession is the optional capability behind the contributor list;
// sessions without it show a notice instead of failing.
type contributorSession interface {
	Contributors(context.Context) ([]repository.Contributor, error)
}

type contributorsState struct {
	app *app
	// branch is the branch the list was read for, "" for every branch.
	branch      string
	loading     bool
	err         string
	unavailable bool
	list        []repository.Contributor
	token       uint64

	selected int
	// period is how far back commits count, an index of contributorRanges: the
	// list shows each person's commits in it, and leaves out those with none.
	period int
	// sortBy orders the list; limit is how many rows are drawn (0 is one page),
	// so a repository with hundreds of contributors stays quick to draw.
	sortBy int
	limit  int
	// The filtered, sorted list is kept until the search, order or data change.
	cache       []repository.Contributor
	cacheQuery  string
	cacheSort   int
	cachePeriod int
	cacheToken  uint64
	cacheValid  bool
	// expanded is the key of the contributor whose recent commits are shown.
	expanded       string
	commits        []repository.Commit
	commitsLoading bool
	commitsErr     string
	commitsToken   uint64
	// commitsLimit is how many of their commits were asked for.
	commitsLimit int
}

func contributorKey(c repository.Contributor) string {
	if email := strings.ToLower(strings.TrimSpace(c.Email)); email != "" {
		return email
	}
	return "name:" + strings.ToLower(strings.TrimSpace(c.Name))
}

// contributorAuthorFilter is what Git's author filter takes for a contributor:
// the email when there is one, which is exact, else the name.
func contributorAuthorFilter(c repository.Contributor) string {
	if strings.TrimSpace(c.Email) != "" {
		return c.Email
	}
	return c.Name
}

// ensureContributors reads the active repository's contributors when the view
// is first shown or the active tab changed.
func (s *shell) ensureContributors() {
	state := &s.activity.contributors
	a := s.activeApp()
	if a == nil || a.session == nil {
		*state = contributorsState{token: state.token, unavailable: true}
		return
	}
	// The list follows the branch chosen on the Overview's card.
	branch := a.cockpit.contributors.branch
	if state.app == a && state.branch == branch && (state.loading || state.list != nil || state.err != "" || state.unavailable) {
		return
	}
	token := state.token + 1
	*state = contributorsState{app: a, token: token, branch: branch, period: state.period}
	var read func(context.Context) ([]repository.Contributor, error)
	switch session := a.session.(type) {
	case contributorSummarySession:
		read = func(ctx context.Context) ([]repository.Contributor, error) {
			summary, err := session.ContributorSummary(ctx, branch)
			return summary.Contributors, err
		}
	case contributorSession:
		if branch == "" {
			read = session.Contributors
		}
	}
	if read == nil {
		state.unavailable = true
		return
	}
	state.loading = true
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		list, err := read(ctx)
		a.update(func() {
			current := &s.activity.contributors
			if generation != a.generation || current.token != token {
				return
			}
			current.loading = false
			if err != nil {
				current.err = safeError(err)
				return
			}
			if list == nil {
				list = []repository.Contributor{}
			}
			current.list = list
			current.cacheValid = false
		})
	}()
}

// visibleContributors is the whole list matching the search, in the chosen
// order. It is computed once and reused until the search, order or data change.
func (s *shell) visibleContributors() []repository.Contributor {
	state := &s.activity.contributors
	needle := strings.ToLower(strings.TrimSpace(s.activity.query))
	if state.cacheValid && state.cacheQuery == needle && state.cacheSort == state.sortBy && state.cacheToken == state.token &&
		state.cachePeriod == state.period {
		return state.cache
	}
	matched := make([]repository.Contributor, 0, len(state.list))
	for _, contributor := range contributorsInPeriod(state.list, state.period, time.Now()) {
		if needle == "" || strings.Contains(strings.ToLower(contributor.Name), needle) ||
			strings.Contains(strings.ToLower(contributor.Email), needle) {
			matched = append(matched, contributor)
		}
	}
	switch state.sortBy {
	case contributorSortRecent:
		sort.SliceStable(matched, func(i, j int) bool { return matched[i].LastCommit > matched[j].LastCommit })
	case contributorSortName:
		sort.SliceStable(matched, func(i, j int) bool {
			return strings.ToLower(authorLabel(matched[i].Name, matched[i].Email)) < strings.ToLower(authorLabel(matched[j].Name, matched[j].Email))
		})
	}
	state.cache, state.cacheQuery, state.cacheSort, state.cacheToken, state.cachePeriod, state.cacheValid = matched, needle, state.sortBy, state.token, state.period, true
	return matched
}

// contributorsInPeriod counts each person's commits within the period ending
// at now, and leaves out those with none. A list read without the times of the
// commits cannot be narrowed, and stays whole.
func contributorsInPeriod(list []repository.Contributor, period int, now time.Time) []repository.Contributor {
	if period < 0 || period >= len(contributorRanges) || contributorRanges[period].days == 0 {
		return list
	}
	spec := contributorRanges[period]
	end := now.Unix() + 1
	start := end - int64(spec.buckets)*spec.bucketSeconds
	narrowed := make([]repository.Contributor, 0, len(list))
	for _, contributor := range list {
		if len(contributor.CommitTimes) == 0 {
			narrowed = append(narrowed, contributor)
			continue
		}
		inPeriod := countTimesBetween(contributor.CommitTimes, start, end)
		if inPeriod == 0 {
			continue
		}
		contributor.Commits = inPeriod
		for i := len(contributor.CommitTimes) - 1; i >= 0; i-- {
			if contributor.CommitTimes[i] < end {
				contributor.LastCommit = contributor.CommitTimes[i]
				break
			}
		}
		narrowed = append(narrowed, contributor)
	}
	return narrowed
}

// shownContributors is the part of the list that is drawn: one page, and as
// many more as "show more" has added.
func (s *shell) shownContributors() []repository.Contributor {
	list := s.visibleContributors()
	limit := s.activity.contributors.limit
	if limit <= 0 {
		limit = contributorPageSize
	}
	if len(list) > limit {
		return list[:limit]
	}
	return list
}

// toggleContributor shows or hides a contributor's recent commits, reading
// them from Git when they are shown.
func (s *shell) toggleContributor(contributor repository.Contributor) {
	state := &s.activity.contributors
	key := contributorKey(contributor)
	if state.expanded == key {
		state.expanded = ""
		return
	}
	state.expanded, state.commits, state.commitsErr = key, nil, ""
	s.loadContributorCommits(contributor, contributorRecentLimit)
}

// loadContributorCommits reads limit of a contributor's commits, within the
// chosen period and branch, newest first.
func (s *shell) loadContributorCommits(contributor repository.Contributor, limit int) {
	state := &s.activity.contributors
	a := state.app
	state.commitsLimit = limit
	state.commitsToken++
	token := state.commitsToken
	if a == nil || a.session == nil {
		return
	}
	state.commitsLoading = true
	session := a.session
	generation := a.generation
	ctx := a.repositoryWork.Context()
	filter := repository.CommitFilter{Author: contributorAuthorFilter(contributor), Branch: state.branch, Limit: limit}
	if state.period >= 0 && state.period < len(contributorRanges) {
		if spec := contributorRanges[state.period]; spec.days != 0 {
			filter.Since = time.Now().Add(-time.Duration(spec.buckets) * time.Duration(spec.bucketSeconds) * time.Second)
		}
	}
	go func() {
		defer a.recoverBackground()
		commits, err := requireCommitSearchSession(session).SearchCommits(ctx, filter)
		a.update(func() {
			current := &s.activity.contributors
			if generation != a.generation || current.commitsToken != token {
				return
			}
			current.commitsLoading = false
			if err != nil {
				current.commitsErr = safeError(err)
				return
			}
			current.commits = commits
		})
	}()
}

func (s *shell) moveContributor(delta int) {
	list := s.shownContributors()
	if len(list) == 0 {
		return
	}
	state := &s.activity.contributors
	state.selected = (state.selected + delta + len(list)) % len(list)
	s.activity.reveal = true
}

func (s *shell) toggleSelectedContributor() {
	list := s.shownContributors()
	state := &s.activity.contributors
	if state.selected >= 0 && state.selected < len(list) {
		s.toggleContributor(list[state.selected])
	}
}

// filterHistoryByAuthor narrows History to one author and shows it. branch is
// the one the contributor was counted on, "" for every branch, so History
// lists the same commits the count came from.
func (a *app) filterHistoryByAuthor(author, branch string) {
	a.setWorkspaceTab(sectionHistory)
	query := a.commitQueryFor(sectionHistory)
	selected := commitHashAt(a.visibleCommits(), a.selectedCommit)
	query.applied = normalizeCommitFilter(repository.CommitFilter{Author: author, Branch: branch})
	query.draft = query.applied
	query.defaulted = false
	query.limit = repository.SnapshotCommitLimit
	query.more = false
	query.matches = nil
	a.runCommitFilter(sectionHistory, selected)
}

// openContributorCommit closes the center and lists the commit's actions in the
// palette.
func (s *shell) openContributorCommit(commit repository.Commit) {
	a := s.activity.contributors.app
	s.closeActivityCenter(false)
	if a == nil {
		return
	}
	s.openCommandPalette()
	if s.palette.open {
		s.openCommitActions(a, commit)
	}
}

func contributorDate(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).Local().Format("2006-01-02")
}

func contributorCountLabel(count int) string {
	if count == 1 {
		return tr("1 commit")
	}
	return trf("%d commits", count)
}

// contributorsList draws the contributor view inside the center's scroll area.
func (s *shell) contributorsList() {
	state := &s.activity.contributors
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if list := s.shownContributors(); state.selected >= len(list) && state.selected != 0 {
			state.selected = max(len(list)-1, 0)
			redraw()
		}
	})
	ui.DynamicOn(live(func() string {
		return fmt.Sprintf("%t %t %q %d %d %d %d %q %t %q %d %d %q %d", state.unavailable, state.loading, state.err,
			state.selected, len(s.visibleContributors()), len(s.shownContributors()), state.sortBy, state.expanded,
			state.commitsLoading, state.commitsErr, len(state.commits), state.token, s.activity.query, state.period)
	}), func(string) {
		message := func(title, detail string) {
			ui.Column().Style(st.Grow(1), st.Align(st.Center), st.Justify(st.Center), st.Gap(8), st.Padding(24)).Children(func() {
				ui.Icon(personIcon).Style(st.FontSize(25), st.TextColor(st.Palette.TextMuted))
				ui.Text(title).Style(st.FontWeight(st.Bold))
				if detail != "" {
					ui.Text(detail).Style(st.TextColor(st.Palette.TextMuted), st.TextAlign(st.Center), st.MaxWidth(460))
				}
			})
		}
		all, list := s.visibleContributors(), s.shownContributors()
		switch {
		case state.unavailable:
			message(tr("Contributors are not available here"), tr("Open a Git repository in the active tab to see who contributed."))
			return
		case state.loading:
			message(tr("Reading the history…"), "")
			return
		case state.err != "":
			message(tr("Could not read the contributors"), state.err)
			return
		case len(list) == 0:
			message(tr("No contributors match"), tr("Clear the search to see everyone."))
			return
		}
		top := 1
		for _, contributor := range state.list {
			top = max(top, contributor.Commits)
		}
		reveal := s.activity.reveal
		s.activity.reveal = false
		ui.Column().Role(ui.RoleList).Label(tr("Contributors")).Style(st.Width(st.Fill), st.Gap(4)).Children(func() {
			for index, contributor := range list {
				expanded := state.expanded == contributorKey(contributor)
				s.contributorRow(contributor, top, index == state.selected, expanded, reveal, func() {
					state.selected = index
					s.toggleContributor(contributor)
				})
				if expanded {
					s.contributorCommits(contributor)
				}
			}
			if len(all) > len(list) {
				navButton(trf("Show %d more", min(contributorPageSize, len(all)-len(list)))).
					Tooltip(trf("%d of %d contributors are shown", len(list), len(all))).
					OnClick(handler(func() { state.limit = len(list) + contributorPageSize }))
			}
		})
	})
}

// contributorAvatar draws a contributor's photo from the repository's host,
// by their email, and their initial until it arrives or where there is none.
func (s *shell) contributorAvatar(contributor repository.Contributor, size float32) {
	if a := s.activity.contributors.app; a != nil {
		a.authorAvatar(repository.Commit{AuthorName: contributor.Name, AuthorEmail: contributor.Email}, size)
		return
	}
	drawAuthorAvatar(contributor.Name, contributor.Email, size, nil)
}

func (s *shell) contributorRow(contributor repository.Contributor, top int, selected, expanded, reveal bool, toggle func()) {
	label := authorLabel(contributor.Name, contributor.Email) + " — " + contributorCountLabel(contributor.Commits)
	row := activityOptionRow(label, selected, reveal)
	muted := st.TextColor(st.Palette.TextMuted)
	row.Children(func() {
		s.contributorAvatar(contributor, 28)
		ui.Column().Style(st.Gap(2), st.Grow(1), st.MinWidth(0)).Children(func() {
			ui.Text(authorLabel(contributor.Name, contributor.Email)).Style(st.FontWeight(st.Bold), st.SingleLine(true))
			if contributor.Email != "" && contributor.Name != "" {
				ui.Text(contributor.Email).Style(smallText(1), st.SingleLine(true), st.MinWidth(0), muted)
			}
			// A bar against the top contributor, so the spread reads at a glance.
			ui.Box().Style(st.Height(3), st.Width(float32(max(4, 200*contributor.Commits/top))), st.Radius(2),
				st.Background(st.Palette.Accent.Alpha(0.55)))
		})
		ui.Column().Style(st.Gap(2), st.NoShrink(true), st.Align(st.End)).Children(func() {
			ui.Text(contributorCountLabel(contributor.Commits)).Style(smallText(1), st.SingleLine(true))
			if last := contributorDate(contributor.LastCommit); last != "" {
				ui.Text(trf("Last commit %s", last)).Style(smallText(2), st.SingleLine(true), muted)
			}
		})
		icon := chevronRightIcon
		if expanded {
			icon = chevronDownIcon
		}
		ui.Icon(icon).Style(st.FontSize(12), muted, st.NoShrink(true))
	})
	row.OnClick(handler(toggle))
}

// contributorCommits is the expanded part of a contributor's row: their
// recent commits, and the ways to go on from them.
func (s *shell) contributorCommits(contributor repository.Contributor) {
	state := &s.activity.contributors
	small := smallText(1)
	muted := st.TextColor(st.Palette.TextMuted)
	ui.Column().Style(st.Width(st.Fill), st.Gap(2), st.Padding(0, 0, 6, 38), st.NoShrink(true)).Children(func() {
		ui.Row().Style(st.Align(st.Center), st.Gap(8), st.Padding(2, 0)).Children(func() {
			ui.Text(trf("Recent commits by %s", authorLabel(contributor.Name, contributor.Email))).
				Style(small, muted, st.Grow(1), st.SingleLine(true), st.MinWidth(0))
			author := contributorAuthorFilter(contributor)
			navButton(tr("Show in History")).Label(tr("Show this author's commits in History")).
				Tooltip(tr("Narrow History to this author")).OnClick(handler(func() {
				a := state.app
				s.closeActivityCenter(false)
				if a != nil {
					a.filterHistoryByAuthor(author, state.branch)
				}
			}))
			navButton(tr("Search in palette")).Label(tr("Search this author's commits in the palette")).
				Tooltip(tr("Search every commit by this author in the command palette")).OnClick(handler(func() {
				name := authorLabel(contributor.Name, contributor.Email)
				s.closeActivityCenter(false)
				s.openCommandPalette()
				if s.palette.open {
					s.palette.query = "#by:" + quoteSearchWord(name) + " "
				}
			}))
		})
		switch {
		case state.commitsLoading:
			ui.Text(tr("Reading their commits…")).Style(small, muted)
		case state.commitsErr != "":
			ui.Text(state.commitsErr).Style(small, st.TextColor(st.Palette.Danger))
		case len(state.commits) == 0:
			ui.Text(tr("No commits found")).Style(small, muted)
		}
		for _, commit := range state.commits {
			item := navButtonBase().Role(ui.RoleListItem).Label(commit.ShortHash + " " + commit.Subject)
			item.Style(st.Direction(st.Horizontal), st.Width(st.Fill), st.MinWidth(0), st.Align(st.Center), st.Gap(8),
				st.Padding(5, 8), themed(func(t *ui.Theme) st.Attr { return st.Radius(t.Radius) }),
				st.Hover(st.Background(st.Palette.SurfaceHover)))
			item.Children(func() {
				ui.Text(commit.ShortHash).Style(small, st.TextColor(st.Palette.Accent), st.SingleLine(true), st.NoShrink(true))
				ui.Text(commit.Subject).Style(st.SingleLine(true), st.Grow(1), st.MinWidth(0))
				if commit.UnixTimestamp > 0 {
					ui.Text(contributorDate(commit.UnixTimestamp)).Style(smallText(2), st.SingleLine(true), muted, st.NoShrink(true))
				}
			})
			item.OnClick(handler(func() { s.openContributorCommit(commit) }))
		}
		// A full page means there may be more: ask for the next page.
		if !state.commitsLoading && len(state.commits) >= state.commitsLimit && len(state.commits) < contributor.Commits {
			navButton(trf("Show more (%d of %d)", len(state.commits), contributor.Commits)).
				Label(tr("Show more of this author's commits")).OnClick(handler(func() {
				s.loadContributorCommits(contributor, state.commitsLimit+contributorRecentLimit)
			}))
		}
	})
}

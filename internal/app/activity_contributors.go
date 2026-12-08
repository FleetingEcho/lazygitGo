package app

import (
	"context"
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

	contributorRecentLimit = 20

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
	// sortBy orders the list; limit is how many rows are drawn (0 is one page),
	// so a repository with hundreds of contributors stays quick to draw.
	sortBy int
	limit  int
	// The filtered, sorted list is kept until the search, order or data change.
	cache      []repository.Contributor
	cacheQuery string
	cacheSort  int
	cacheToken uint64
	cacheValid bool
	// expanded is the key of the contributor whose recent commits are shown.
	expanded       string
	commits        []repository.Commit
	commitsLoading bool
	commitsErr     string
	commitsToken   uint64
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
	*state = contributorsState{app: a, token: token, branch: branch}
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
	if state.cacheValid && state.cacheQuery == needle && state.cacheSort == state.sortBy && state.cacheToken == state.token {
		return state.cache
	}
	matched := make([]repository.Contributor, 0, len(state.list))
	for _, contributor := range state.list {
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
	state.cache, state.cacheQuery, state.cacheSort, state.cacheToken, state.cacheValid = matched, needle, state.sortBy, state.token, true
	return matched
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
	a := state.app
	state.expanded, state.commits, state.commitsErr = key, nil, ""
	state.commitsToken++
	token := state.commitsToken
	if a == nil || a.session == nil {
		return
	}
	state.commitsLoading = true
	session := a.session
	generation := a.generation
	ctx := a.repositoryWork.Context()
	filter := repository.CommitFilter{Author: contributorAuthorFilter(contributor), Branch: state.branch, Limit: contributorRecentLimit}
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
func (s *shell) contributorsList(theme *ui.Theme) {
	// uiport: stub. Original: git show 6290ff7:internal/app/activity_contributors.go
}

func (s *shell) contributorRow(theme *ui.Theme, contributor repository.Contributor, top int, selected, expanded bool, toggle func()) {
	// uiport: stub. Original: git show 6290ff7:internal/app/activity_contributors.go
}

// contributorCommits is the expanded part of a contributor's row: their
// recent commits, and the ways to go on from them.
func (s *shell) contributorCommits(theme *ui.Theme, contributor repository.Contributor) {
	// uiport: stub. Original: git show 6290ff7:internal/app/activity_contributors.go
}

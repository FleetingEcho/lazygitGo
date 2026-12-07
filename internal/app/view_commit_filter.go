package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The commit filter modal narrows the History list and a branch's commit
// list. Filtering runs in Git, so a match older than the snapshot's first
// page is still found, and a branch can be searched without checking it out.

// commitQuery is how one page narrows its commit list: the filter it applies,
// the draft the modal edits, its matches, and the read still in flight. The
// two commit pages own one each, so filtering History leaves the Graph whole
// and the other way round.
type commitQuery struct {
	applied repository.CommitFilter
	draft   repository.CommitFilter
	matches []repository.Commit
	loading bool
	err     string
	token   uint64
	limit   int
	more    bool
	// defaulted says the filter is still the one its page opened with: the
	// history of the branch checked out. The default follows a checkout
	// while this holds; a filter the user shapes or clears is theirs from
	// then on, and the page never takes it back.
	defaulted bool
	// all makes the Graph read the log of every branch itself, though nothing
	// is left out: that read carries the branches and tags on each commit,
	// which the snapshot's commits do not.
	all bool
	// pending says the page opened with no branch checked out (a rebase or a
	// detached HEAD) and so no default was made: the first branch to be checked
	// out becomes it, unless the user has shaped or cleared the filter by then.
	pending bool
	// headHash is the commit a detached HEAD sat on when the default last read:
	// checking out another commit moves the default without a branch changing.
	headHash string
}

// narrows reports whether the list shows the log's own read rather than the
// snapshot's commits: a filter leaves some commit out, or the Graph asks for
// every branch.
func (q *commitQuery) narrows() bool {
	return q.all || commitFilterNarrows(q.applied)
}

// reset drops the query and the read it had in flight, showing every commit
// again. The default is dropped with it: a list the user empties has said
// what it wants, and is not restored to the current branch behind its back.
func (q *commitQuery) reset() {
	q.applied = repository.CommitFilter{}
	q.draft = repository.CommitFilter{}
	q.matches = nil
	q.loading = false
	q.err = ""
	q.token++
	q.limit = 0
	q.more = false
	q.defaulted = false
	q.all = false
	q.pending = false
}

// commitQueryFor returns the list target narrows: History unless the target
// is the Graph. A branch's commit list is filtered by its own read, so it has
// no query of this kind.
func (a *app) commitQueryFor(target int) *commitQuery {
	if target == sectionGraph {
		return &a.graphFilter
	}
	return &a.historyFilter
}

// visibleCommits is the commits the History or Graph list shows: the page's
// matches while a filter narrows it, the repository's history otherwise.
func (a *app) visibleCommits() []repository.Commit {
	if a.workspaceTab == sectionHistory && a.historyFilter.narrows() {
		return a.historyFilter.matches
	}
	if a.workspaceTab == sectionGraph && a.graphFilter.narrows() {
		return a.graphFilter.matches
	}
	return a.snapshot.Commits
}

// commitFilterNarrows reports whether a filter leaves out any commit.
func commitFilterNarrows(filter repository.CommitFilter) bool {
	return strings.TrimSpace(filter.Query) != "" ||
		strings.TrimSpace(filter.Author) != "" ||
		strings.TrimSpace(filter.Branch) != "" ||
		!filter.Since.IsZero() || !filter.Until.IsZero() ||
		filter.IncludeInternalRefs
}

// normalizeCommitFilter trims the fields the user typed, so a field of spaces
// does not narrow the list.
func normalizeCommitFilter(filter repository.CommitFilter) repository.CommitFilter {
	branch := strings.TrimSpace(filter.Branch)
	return repository.CommitFilter{
		Query:               strings.TrimSpace(filter.Query),
		Author:              strings.TrimSpace(filter.Author),
		Branch:              branch,
		Since:               commitFilterMinute(filter.Since),
		Until:               commitFilterMinute(filter.Until),
		Limit:               filter.Limit,
		IncludeInternalRefs: filter.IncludeInternalRefs && branch == "",
	}
}

// commitFilterMinute takes a chosen time to its minute, which is as fine as
// the pickers go. Truncate also drops the monotonic reading, so two filters
// that name the same minute compare equal.
func commitFilterMinute(value time.Time) time.Time {
	if value.IsZero() {
		return time.Time{}
	}
	return value.Truncate(time.Minute)
}

// commitFiltersEqual reports whether two filters ask for the same commits,
// ignoring their page size.
func commitFiltersEqual(left, right repository.CommitFilter) bool {
	left, right = normalizeCommitFilter(left), normalizeCommitFilter(right)
	return left.Query == right.Query && left.Author == right.Author &&
		left.Branch == right.Branch && left.IncludeInternalRefs == right.IncludeInternalRefs &&
		left.Since.Equal(right.Since) && left.Until.Equal(right.Until)
}

// currentBranchName names the branch checked out as the filter names it: the
// ref Git would read. HEAD sitting detached, or a repository without a commit
// yet, has no such name, and the commit pages then keep the whole history.
func (a *app) currentBranchName() string {
	for _, branch := range a.snapshot.Branches {
		if branch.Head && !branch.DetachedHead {
			return branch.Name
		}
	}
	return ""
}

// followedRef is the ref the commit pages follow by default: the branch checked
// out, or HEAD itself while it is detached, so the list always starts where the
// checkout is. It is "" only before any commit exists.
func (a *app) followedRef() string {
	if name := a.currentBranchName(); name != "" {
		return name
	}
	for _, branch := range a.snapshot.Branches {
		if branch.Head && branch.DetachedHead {
			return "HEAD"
		}
	}
	return ""
}

// applyDefaultCommitFilters gives both commit pages the filter they open
// with: the history of the branch checked out, rather than the whole
// repository's. Each page keeps its own, so clearing History's still leaves
// the Graph on its branch and the other way round. It reads each list as it
// sets it, so the page shows its commits the first time it is drawn.
func (a *app) applyDefaultCommitFilters(snapshot repository.Snapshot) {
	branch := ""
	for _, candidate := range snapshot.Branches {
		if candidate.Head {
			branch = candidate.Name
			if candidate.DetachedHead {
				branch = "HEAD"
			}
			break
		}
	}
	// A symbolic unborn branch can appear before it names a readable commit.
	// Keep the empty-repository view instead of starting a failing log search.
	if branch == "" || len(snapshot.Commits) == 0 {
		if branch == "" && len(snapshot.Commits) > 0 {
			// No branch to follow yet: the page waits for one.
			a.historyFilter.pending, a.graphFilter.pending = true, true
		}
		return
	}
	a.openDefaultCommitFilters(branch)
}

func (a *app) openDefaultCommitFilters(branch string) {
	targets := []int{sectionHistory, sectionGraph}
	if a.overviewCommitTarget.Hash != "" {
		targets = targets[1:]
	}
	for _, target := range targets {
		query := a.commitQueryFor(target)
		query.applied = repository.CommitFilter{Branch: branch}
		query.draft = query.applied
		query.defaulted = true
		query.limit = repository.SnapshotCommitLimit
		query.matches = nil
		query.more = false
	}
	for _, target := range targets {
		a.commitQueryFor(target).headHash = a.snapshot.HeadHash
	}
	a.runCommitFilterQueries("", true, targets...)
}

// keepCommitFilterDefault holds a commit page's filter on the branch checked
// out. The page opens on that branch's history, and a checkout moves the
// default with it; a filter the user shapes or clears is theirs and stops the
// default following. It runs while the page draws, so a checkout made by any
// action is picked up on the next frame rather than by each of them having to
// say so.
func (a *app) keepCommitFilterDefault(target int) {
	query := a.commitQueryFor(target)
	if query.pending && a.followedRef() != "" && !commitFilterNarrows(query.applied) && !query.all {
		query.pending, query.defaulted = false, true
	}
	if !query.defaulted {
		return
	}
	branch := a.followedRef()
	if branch == "" || (query.applied.Branch == branch && (branch != "HEAD" || query.headHash == a.snapshot.HeadHash)) {
		return
	}
	// A default names a branch and nothing else. Any other field belongs to
	// a filter the user shaped, which a checkout leaves as the user left it.
	if query.applied.Query != "" || query.applied.Author != "" ||
		!query.applied.Since.IsZero() || !query.applied.Until.IsZero() {
		query.defaulted = false
		return
	}
	selectedHash := commitHashAt(a.visibleCommits(), a.selectedCommit)
	query.applied = repository.CommitFilter{Branch: branch}
	query.draft = query.applied
	query.headHash = a.snapshot.HeadHash
	query.limit = repository.SnapshotCommitLimit
	query.matches = nil
	query.more = false
	a.runCommitFilter(target, selectedHash)
}

// commitHashAt is the hash of the commit at index, "" when the index points
// nowhere.
func commitHashAt(commits []repository.Commit, index int) string {
	if index < 0 || index >= len(commits) {
		return ""
	}
	return commits[index].Hash
}

// filterTargetBranches reports whether the open filter belongs to the
// Branches page's commit list rather than to History.
func (a *app) filterTargetBranches() bool {
	return a.filterTarget == sectionBranches
}

// commitFilterDraft is the filter the open modal edits.
func (a *app) commitFilterDraft() *repository.CommitFilter {
	if a.filterTargetBranches() {
		return &a.branchFilterDraft
	}
	return &a.commitQueryFor(a.filterTarget).draft
}

// openCommitFilter shows the filter for target's commit list, starting from
// the filter it already applies. The author choices are read afresh, so a
// fetch that added authors does not leave them out.
func (a *app) openCommitFilter(target int) {
	a.filterTarget = target
	a.filterOpen = true
	if target == sectionBranches {
		a.branchFilterDraft = a.branchFilter
	} else {
		query := a.commitQueryFor(target)
		query.draft = query.applied
	}
	a.loadCommitAuthors()
}

func (a *app) closeCommitFilter() {
	a.filterOpen = false
}

// applyCommitFilter closes the modal and narrows the list to the filter the
// user asked for. The commit on screen stays chosen when it is still in the
// result.
func (a *app) applyCommitFilter() {
	if a.filterTargetBranches() {
		a.branchFilter = normalizeCommitFilter(a.branchFilterDraft)
		a.branchFilterDraft = a.branchFilter
		a.filterOpen = false
		// The branch's commits are keyed by branch and filter, so clearing
		// the key makes the next frame read them with the new filter.
		a.branchCommitsBranch = ""
		a.selectedBranchCommit = -1
		return
	}
	target := a.filterTarget
	query := a.commitQueryFor(target)
	selectedHash := commitHashAt(a.visibleCommits(), a.selectedCommit)
	normalized := normalizeCommitFilter(query.draft)
	changed := !commitFiltersEqual(query.applied, normalized)
	query.applied = normalized
	query.draft = query.applied
	// A filter the user shapes is theirs. It takes the default back only
	// when it is the default again: the branch checked out and nothing else,
	// which then keeps following the checkout as a default does.
	query.defaulted = normalized.Query == "" &&
		normalized.Author == "" && normalized.Since.IsZero() && normalized.Until.IsZero() &&
		!normalized.IncludeInternalRefs && (normalized.Branch == a.followedRef() || normalized.Branch == "HEAD")
	a.filterOpen = false
	query.pending = false
	query.all = target == sectionGraph && normalized.Branch == ""
	if !query.narrows() {
		a.dropCommitFilter(target, selectedHash)
		return
	}
	query.limit = repository.SnapshotCommitLimit
	query.more = false
	if changed {
		// The matches on screen belong to the old filter, so the list shows
		// the search it is running instead of them.
		query.matches = nil
	}
	a.runCommitFilter(target, selectedHash)
}

// dropCommitFilter returns target's page to every commit, choosing the one
// that was on screen when it is still there.
func (a *app) dropCommitFilter(target int, selectedHash string) {
	query := a.commitQueryFor(target)
	query.reset()
	a.selectedCommit = selectedCommitIndex(a.visibleCommits(), selectedHash)
	if a.workspaceTab == target {
		a.commitList.ScrollTo(0, s.Start)
	}
}

// clearCommitFilter drops every field of target's filter and shows the whole
// list again. target names the list, so the empty-state button of one page
// never clears the other page's filter.
func (a *app) clearCommitFilter(target int) {
	a.filterOpen = false
	if target == sectionBranches {
		a.branchFilter = repository.CommitFilter{}
		a.branchFilterDraft = repository.CommitFilter{}
		a.branchCommitsBranch = ""
		a.selectedBranchCommit = -1
		return
	}
	if target == sectionGraph {
		// The Graph cleared goes back to following the branch or HEAD checked
		// out; All branches is a choice made in the filter's branch field.
		a.filterTarget = sectionGraph
		a.graphFilter.draft = repository.CommitFilter{Branch: a.followedRef()}
		a.applyCommitFilter()
		return
	}
	selectedHash := commitHashAt(a.visibleCommits(), a.selectedCommit)
	a.commitQueryFor(target).reset()
	a.selectedCommit = selectedCommitIndex(a.visibleCommits(), selectedHash)
	if a.workspaceTab == target {
		a.commitList.ScrollTo(0, s.Start)
	}
}

// refreshCommitFilter reads the authors again and re-runs the filter that is
// applied, so commits added since it was set show up. The modal stays open.
func (a *app) refreshCommitFilter() {
	a.loadCommitAuthors()
	if a.filterTargetBranches() {
		a.branchCommitsBranch = ""
		return
	}
	query := a.commitQueryFor(a.filterTarget)
	if !query.narrows() {
		return
	}
	if query.limit < repository.SnapshotCommitLimit {
		query.limit = repository.SnapshotCommitLimit
	}
	a.runCommitFilter(a.filterTarget, commitHashAt(a.visibleCommits(), a.selectedCommit))
}

// runCommitFilter asks Git for target's filter's matches. A replacement query
// starts at its top; the requestMoreFilteredCommits variant says otherwise.
func (a *app) runCommitFilter(target int, selectedHash string) {
	a.runCommitFilterMode(target, selectedHash, true)
}

func (a *app) runCommitFilterMode(target int, selectedHash string, resetScroll bool) {
	a.runCommitFilterQueries(selectedHash, resetScroll, target)
}

// The two default pages can share one initial query. Each page owns its token
// and can change its filter or page size while that read is in flight.
func (a *app) runCommitFilterQueries(selectedHash string, resetScroll bool, targets ...int) {
	if a.session == nil {
		return
	}
	query := a.commitQueryFor(targets[0])
	filter := query.applied
	graphQuery := false
	for _, target := range targets {
		if target == sectionGraph {
			// graphLayout requires parents after every child and reads best when
			// Git keeps each branch's commits together instead of interleaving
			// them by timestamp.
			filter.Topological = true
			graphQuery = true
			break
		}
	}
	if !graphQuery {
		filter.IncludeInternalRefs = false
	}
	if filter.Limit <= 0 {
		filter.Limit = query.limit
	}
	if filter.Limit <= 0 {
		filter.Limit = repository.SnapshotCommitLimit
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	tokens := make([]uint64, len(targets))
	for i, target := range targets {
		query := a.commitQueryFor(target)
		query.token++
		tokens[i] = query.token
		query.loading = true
		query.err = ""
	}
	publish := func(commits []repository.Commit, err error, statsOnly bool) {
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation {
				return false
			}
			changed := false
			for i, target := range targets {
				query := a.commitQueryFor(target)
				if query.token != tokens[i] {
					continue
				}
				changed = true
				if statsOnly {
					query.matches = commits
					continue
				}
				a.publishCommitFilter(target, selectedHash, filter.Limit, resetScroll, commits, err)
			}
			return changed
		})
	}
	go func() {
		defer a.recoverBackground()
		if progressive, ok := session.(repository.ProgressiveCommitSession); ok {
			published := false
			commits, err := progressive.SearchCommitsProgressively(ctx, filter, func(page []repository.Commit) {
				published = true
				publish(page, nil, false)
			})
			if !published || err == nil {
				publish(commits, err, published)
			}
			return
		}
		commits, err := requireCommitSearchSession(session).SearchCommits(ctx, filter)
		publish(commits, err, false)
	}()
}

func (a *app) publishCommitFilter(target int, selectedHash string, limit int, resetScroll bool, commits []repository.Commit, err error) {
	query := a.commitQueryFor(target)
	query.loading = false
	if err != nil {
		query.err = safeError(err)
		return
	}
	currentSelection := commitHashAt(a.visibleCommits(), a.selectedCommit)
	query.matches = commits
	query.more = len(commits) >= limit
	if a.workspaceTab != target {
		return
	}
	// A newer choice wins while the previous query was running.
	if selectedHash != "" && currentSelection != "" && currentSelection != selectedHash {
		a.commitList.Choose(selectedCommitIndex(commits, currentSelection))
		return
	}
	a.commitList.Choose(selectedCommitIndex(commits, selectedHash))
	if resetScroll {
		a.commitList.ScrollTo(0, s.Start)
	}
}

// requestMoreFilteredCommits pages target's filtered history in: Git's log
// has no offset, so the next page is the same search asked for a larger limit,
// whose first commits are the ones already shown.
func (a *app) requestMoreFilteredCommits(target int) {
	query := a.commitQueryFor(target)
	if a.session == nil || query.loading || !query.more {
		return
	}
	// A page is read by asking Git again for more from the top, so growing by a
	// fixed 50 would read the history again and again as the user scrolls: tens of
	// thousands of commits would mean hundreds of ever longer reads. Doubling
	// keeps the whole walk to about twice the commits finally shown.
	query.limit += max(repository.SnapshotCommitLimit, query.limit)
	a.runCommitFilterMode(target, commitHashAt(a.visibleCommits(), a.selectedCommit), false)
}

// loadCommitAuthors reads the repository's author names for the filter's
// choices. A read still in flight is replaced by the newer one.
func (a *app) loadCommitAuthors() {
	if a.session == nil {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	a.authorsToken++
	token := a.authorsToken
	a.authorsLoading = true
	a.authorsError = ""
	go func() {
		defer a.recoverBackground()
		authors, err := requireHistorySession(session).Authors(ctx)
		a.update(func() {
			if repositoryGeneration != a.generation || token != a.authorsToken {
				return
			}
			a.authorsLoading = false
			if err != nil {
				a.authorsError = safeError(err)
				return
			}
			a.authors = authors
		})
	}()
}

// filterAuthorChoices are the authors the popup offers: all of them when it
// first opens, those containing what was typed while filtering.
func (a *app) filterAuthorChoices(typed string, filtering bool) []string {
	authors := a.authors
	if filtering {
		needle := strings.ToLower(strings.TrimSpace(typed))
		if needle != "" {
			matched := make([]string, 0, len(authors))
			for _, author := range authors {
				if strings.Contains(strings.ToLower(author), needle) {
					matched = append(matched, author)
				}
			}
			authors = matched
		}
	}
	if len(authors) > 200 {
		authors = authors[:200]
	}
	return authors
}

// filterPopupList wraps the options of a filter popup in a vertical scroll,
// so a long author or branch list scrolls instead of running off the window.
// The popup panel keeps room for about a dozen options, and moving the
// highlight with the arrows scrolls the option into view.
func filterPopupList(theme *ui.Theme, build func()) {
	// TODO(mygo 1.0): .MaxHeight(theme.Space(70)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Style(s.MaxHeight(theme.Space(70))).Children(build)
}

// commitFilterModal is the filter dialog, over the page it filters.
func (a *app) commitFilterModal() {
	c := ui.Current()
	if !a.filterOpen {
		return
	}
	theme := c.Theme()
	draft := a.commitFilterDraft()
	title := "Filter commits"
	subtitle := "Narrow the History list by message, hash, author and branch."
	switch a.filterTarget {
	case sectionBranches:
		subtitle = "Narrow this branch's commits by message, hash and author."
	case sectionGraph:
		subtitle = "Narrow the graph by message, hash, author and branch."
	}
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(560), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(94)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr(title)).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.14))).Children(func() {
							ui.Icon(filterIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(tr(title)).Style(s.FontSize(19), s.FontWeight(s.Bold))
							ui.Text(tr(subtitle)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						})
						iconButton("Close filter", "Escape", closeIcon, false, a.closeCommitFilter)
					})
					ui.Divider()
					a.commitFilterBody(draft)
					ui.Divider()
					a.commitFilterFooter()
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeCommitFilter()
			}
		})
	})
}

// commitFilterBody is the fields the filter is made of.
func (a *app) commitFilterBody(draft *repository.CommitFilter) {
	c := ui.Current()
	theme := c.Theme()
	ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(tr("Message or hash")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep draft.Query in a *ui.Signal and pass it
			field := recordedField(ui.SearchField(&draft.Query)).
				Placeholder(tr("Search messages or commit hashes")).
				Label(tr("Search messages or commit hashes"))
			field.OnSubmit(func() {
				a.applyCommitFilter()
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Icon(personIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("Author")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
			})
			// TODO(mygo 1.0): ui.ComboboxBase takes a signal in 1.0, not a pointer: keep draft.Author in a *ui.Signal and pass it
			combo := ui.ComboboxBase(&draft.Author)
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			combo.Input.Grow(1).Padding(7, 10).
				Background(s.Palette.Surface).Border(1, s.Palette.Border).
				Radius(theme.Radius).
				Label(tr("Filter by author")).
				Placeholder(tr("Any author"))
			combo.Popup(func(panel ui.Element) {
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				panel.Padding(4).Background(s.Palette.Surface).Border(1, s.Palette.Border).
					Radius(theme.Radius)
				choices := a.filterAuthorChoices(draft.Author, combo.Filtering())
				filterPopupList(theme, func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(choices) == 0 {
						// The authors are read as the dialog opens; the selector
						// says so itself, so the dialog never gains a line.
						item := ui.Row().Style(s.Padding(7, 10), s.Gap(8), s.Align(s.Center))
						item.Children(func() {
							switch {
							case a.authorsLoading:
								ui.Spinner().Label(tr("Loading…"))
								ui.Text(tr("Loading…")).Style(s.TextColor(s.Palette.TextMuted))
							case a.authorsError != "":
								ui.Text(trf("Authors could not be read: %s", a.authorsError)).Style(s.TextColor(s.Palette.Danger))
							default:
								ui.Text(tr("No authors match")).Style(s.TextColor(s.Palette.TextMuted))
							}
						})
						return
					}
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, author := range choices {
						// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
						item := combo.Item(author).Padding(7, 10)
						if item.Highlighted() {
							item.Background(s.Palette.SurfaceHover)
						}
						item.Children(func() {
							ui.Text(author).Style(s.SingleLine(true)).Tooltip(author)
						})
					}
				})
			})
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if author, ok := combo.Chosen(); ok {
				draft.Author = author
			}
		})
		// A branch's commit list is already one branch, so only History
		// chooses which branch to read.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !a.filterTargetBranches() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(branchIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("Branch")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
				})
				// Typing finds the branch among local and remote ones alike: a
				// repository can have thousands, which a plain list could not hold.
				// TODO(mygo 1.0): ui.ComboboxBase takes a signal in 1.0, not a pointer: keep draft.Branch in a *ui.Signal and pass it
				combo := ui.ComboboxBase(&draft.Branch)
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
				combo.Input.Grow(1).Padding(7, 10).
					Background(s.Palette.Surface).Border(1, s.Palette.Border).Radius(theme.Radius).
					Label(tr("Filter by branch")).Placeholder(tr("All branches"))
				combo.Popup(func(panel ui.Element) {
					// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					panel.Padding(4).Background(s.Palette.Surface).Border(1, s.Palette.Border).Radius(theme.Radius)
					choices := a.filterBranchChoices(draft.Branch, combo.Filtering())
					filterPopupList(theme, func() {
						// Every branch, local and remote, is the first choice and in
						// bold. It stands for the empty branch of the filter.
						if !combo.Filtering() || strings.Contains("all branches", strings.ToLower(strings.TrimSpace(draft.Branch))) {
							// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
							item := combo.Item(allBranchesChoice).Padding(7, 10)
							if item.Highlighted() {
								item.Background(s.Palette.SurfaceHover)
							}
							item.Children(func() { ui.Text(tr("All branches")).Style(s.FontWeight(s.Bold), s.SingleLine(true)) })
						}
						if len(choices) == 0 && combo.Filtering() && !strings.Contains("all branches", strings.ToLower(strings.TrimSpace(draft.Branch))) {
							ui.Row().Style(s.Padding(7, 10)).Children(func() {
								ui.Text(tr("No branches match")).Style(s.TextColor(s.Palette.TextMuted))
							})
							return
						}
						for _, name := range choices {
							// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
							item := combo.Item(name).Padding(7, 10)
							if item.Highlighted() {
								item.Background(s.Palette.SurfaceHover)
							}
							label := a.filterBranchChoiceLabel(name)
							item.Children(func() { ui.Text(label).Style(s.SingleLine(true)).Tooltip(name) })
						}
					})
				})
				// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
				if name, ok := combo.Chosen(); ok {
					if name == allBranchesChoice {
						name = ""
					}
					draft.Branch = name
				}
				if a.filterTarget == sectionGraph {
					allBranches := strings.TrimSpace(draft.Branch) == ""
					if !allBranches {
						draft.IncludeInternalRefs = false
					}
					if allBranches {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
							// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep draft.IncludeInternalRefs in a *ui.Signal and pass it
							recordedInput(ui.Checkbox(&draft.IncludeInternalRefs, tr("Include internal recovery refs"))).Style(s.Grow(1))
							tooltip := tr("Off: show only normal branch, tag, remote and HEAD history. On: also show private refs/lazygitgo recovery and safety commits; the graph becomes denser and may load more slowly.")
							info := navButtonBase().Style(s.Width(22), s.Height(22), s.Radius(11), s.Align(s.Center), s.Justify(s.Center)).
								Label(tr("About internal recovery refs")).Tooltip(tooltip)
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if info.Hovered() {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								info.Background(s.Palette.SurfaceHover)
							}
							info.Children(func() {
								ui.Icon(infoIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
							})
						})
					}
				}
			})
		}
		a.commitFilterTimeRange(draft)
		a.commitFilterStatus(draft)
	})
}

// commitFilterTimeLayout is how a chosen minute is written in the summary.
const commitFilterTimeLayout = "2006-01-02 15:04"

// commitFilterTimeRange is the filter's time window: a start and an end, one
// line each, with a date and a time of day to the minute. Either can stay open.
func (a *app) commitFilterTimeRange(draft *repository.CommitFilter) {
	c := ui.Current()
	theme := c.Theme()
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(historyIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(tr("Time range")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
		})
		commitFilterTimeBound(tr("From"), &draft.Since)
		commitFilterTimeBound(tr("To"), &draft.Until)
	})
}

// commitFilterTimeBound edits one end of the window on a single line. An open
// end is a field that reads "Any time" and opens at the current minute when
// clicked; a set end shows its date and time pickers and a button that opens
// it again.
func commitFilterTimeBound(caption string, value *time.Time) {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(caption).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Width(44))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if value.IsZero() {
			field := navButtonBase().Style(s.Grow(1), s.Padding(7, 10), s.Gap(8), s.Background(s.Palette.
				Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius))
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			clicked := field.Label(trf("Set %s time", caption)).Tooltip(tr("Choose a date and time")).Clicked()
			field.Children(func() {
				ui.Icon(historyIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("Any time")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
			})
			if clicked {
				*value = commitFilterMinute(time.Now())
			}
			return
		}
		recordedInput(ui.DateInput(value)).Style(s.Grow(3)).Label(trf("%s date", caption))
		recordedInput(ui.TimeInput(value)).Style(s.Grow(2)).Label(trf("%s time", caption))
		iconButton(trf("Clear %s time", caption), "Leave this end open", closeIcon, false, func() {
			*value = time.Time{}
		})
	})
}

// commitFilterTimeSummary writes the window for the chip beside the list's
// title: "from → to", or one end alone.
func commitFilterTimeSummary(filter repository.CommitFilter) string {
	switch {
	case !filter.Since.IsZero() && !filter.Until.IsZero():
		return filter.Since.Format(commitFilterTimeLayout) + " → " + filter.Until.Format(commitFilterTimeLayout)
	case !filter.Since.IsZero():
		return trf("Since %s", filter.Since.Format(commitFilterTimeLayout))
	case !filter.Until.IsZero():
		return trf("Until %s", filter.Until.Format(commitFilterTimeLayout))
	}
	return ""
}

// branchFilterLabel names the branch the filter reads, or every branch.
func branchFilterLabel(branches []repository.Branch, name string) string {
	if name == "" {
		return tr("All branches")
	}
	for _, branch := range branches {
		if branch.Name == name {
			return branchDisplay(branch)
		}
	}
	return name
}

// branchFilterOptions builds the branch choices of the filter: every branch,
// then the local branches. It is generic in the branch list type so the
// option element it returns matches the select's own value type.
func (a *app) branchFilterOptions(selects ui.SelectParts[string], theme *ui.Theme) {
	item := selects.Item("").Padding(7, 10)
	if item.Highlighted() {
		item.Background(theme.SurfaceHover)
	}
	item.Children(func() {
		ui.Text(tr("All branches")).Style(s.SingleLine(true))
	})
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, branch := range a.snapshot.Branches {
		item := selects.Item(branch.Name).Padding(7, 10)
		if item.Highlighted() {
			item.Background(theme.SurfaceHover)
		}
		item.Children(func() {
			ui.Text(branchDisplay(branch)).Style(s.SingleLine(true)).Tooltip(branch.Name)
		})
	}
}

// commitFilterStatus says what the filter is doing: reading authors or
// commits, why it failed, or how many commits match once the fields equal the
// filter that is applied.
func (a *app) commitFilterStatus(draft *repository.CommitFilter) {
	c := ui.Current()
	theme := c.Theme()
	// Only what needs saying is said: that something is being read, or why it
	// failed. How many commits match is already in the list.
	text := ""
	color := s.Palette.TextMuted
	query := a.commitQueryFor(a.filterTarget)
	switch {
	case !a.filterTargetBranches() && query.loading:
		text = tr("Searching commits…")
	case !a.filterTargetBranches() && query.err != "":
		text = query.err
		color = s.Palette.Danger
	}
	if text == "" {
		return
	}
	ui.Text(text).Style(s.TextColor(color), s.FontSize(theme.FontSize-1))
}

// commitFilterFooter is the modal's actions: clear, refresh, and search.
func (a *app) commitFilterFooter() {
	searching := a.commitQueryFor(a.filterTarget).loading
	if a.filterTargetBranches() {
		searching = a.branchCommitsLoading
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.filterTarget == sectionHistory && a.historyChangesAvailable() {
			navButton(tr(historyChangesLabel)).OnClick(func() { a.openHistoryChanges(nil) })
			ui.Spacer().Style(s.Grow(1))
		} else {
			ui.Spacer().Style(s.Grow(1))
		}
		iconButton("Clear filters", "Show every commit again", closeIcon, false, func() {
			a.clearCommitFilter(a.filterTarget)
		})
		iconButton("Refresh filters", "Read the authors and matching commits again", refreshIcon, searching, a.refreshCommitFilter)
		primaryIconButton("Search commits", "Apply the filter", searchIcon, searching, a.applyCommitFilter)
	})
}

// branchFilterActive reports whether the Branches page's commit list is
// narrowed.
func (a *app) branchFilterActive() bool {
	return commitFilterNarrows(a.branchFilter)
}

// commitFilterSummary says what a filter narrows to, in the user's words,
// for the chip beside the list's title.
func commitFilterSummary(filter repository.CommitFilter) string {
	var parts []string
	if filter.Query != "" {
		parts = append(parts, fmt.Sprintf("%q", filter.Query))
	}
	if filter.Author != "" {
		parts = append(parts, filter.Author)
	}
	if filter.Branch != "" {
		parts = append(parts, filter.Branch)
	}
	if filter.IncludeInternalRefs {
		parts = append(parts, tr("Internal recovery refs"))
	}
	if window := commitFilterTimeSummary(filter); window != "" {
		parts = append(parts, window)
	}
	summary := strings.Join(parts, " · ")
	runes := []rune(summary)
	if len(runes) > 40 {
		return string(runes[:39]) + "…"
	}
	return summary
}

// allBranchesChoice is the value of the branch field's "All branches" entry, which
// no branch can be named.
const allBranchesChoice = "\x00all-branches"

// filterBranchChoiceLabel shows a detached HEAD choice as Git does, with the
// commit it sits on; every other choice is its own name.
func (a *app) filterBranchChoiceLabel(name string) string {
	if name == "HEAD" {
		for _, branch := range a.snapshot.Branches {
			if branch.DetachedHead {
				return branchDisplay(branch)
			}
		}
	}
	return name
}

// filterBranchChoices are the branches the commit filter's branch field offers
// as the user types: local ones first, then remote ones, at most 200.
func (a *app) filterBranchChoices(typed string, filtering bool) []string {
	needle := ""
	if filtering {
		needle = strings.ToLower(strings.TrimSpace(typed))
	}
	const limit = 200
	var names []string
	add := func(name string) bool {
		if needle == "" || strings.Contains(strings.ToLower(name), needle) {
			names = append(names, name)
		}
		return len(names) < limit
	}
	for _, branch := range a.snapshot.Branches {
		name := branch.Name
		if branch.DetachedHead {
			// A detached HEAD has no branch name, only a hash: offer it as HEAD.
			name = "HEAD"
		}
		if !add(name) {
			return names
		}
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			if branch.Name == "HEAD" {
				continue
			}
			if !add(remote.Name + "/" + branch.Name) {
				return names
			}
		}
	}
	return names
}

// openBranchInGraph shows the Graph page narrowed to one branch, local or
// remote (origin/main), as if it had been chosen in the filter.
func (a *app) openBranchInGraph(ref string) {
	if ref == "" {
		return
	}
	a.setWorkspaceTab(sectionGraph)
	a.filterTarget = sectionGraph
	a.graphFilter.draft = repository.CommitFilter{Branch: ref}
	a.applyCommitFilter()
}

package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// hideMergesAction is the button that leaves the merge commits out of a page's
// list. It sets the same choice the filter has.
func (a *app) hideMergesAction(section, rank int) headerAction {
	on := func() bool { return a.shownCommitFilter(section).NoMerges }
	toggle := func() { a.toggleMerges(section) }
	return headerAction{
		rank: rank, keep: on, on: on, icon: mergeIcon,
		menu: menuToggle("Hide merge commits", toggle),
		button: func() {
			button := navButton("").Label(tr("Hide merge commits")).Checked(liveBool(on))
			button.Tooltip(live(func() string {
				if on() {
					return tr("Show merge commits")
				}
				return tr("Hide merge commits")
			}))
			button.Style(iconButtonSize(), iconFrame(), classicBevel(true), restyled(func(t *ui.Theme) s.Attr {
				if on() {
					return s.Of(s.Background(onColor(t)), s.BorderWidth(1), s.BorderColor(onColor(t)),
						s.TextColor(t.AccentText), s.Hover(s.Background(onHover(t))))
				}
				return s.Hover(s.Background(t.SurfaceHover))
			}))
			button.OnClick(handler(toggle))
			button.Children(func() { ui.Icon(mergeIcon).Style(s.FontSize(13)) })
		},
	}
}

func (a *app) shownCommitFilter(section int) repository.CommitFilter {
	if section == sectionBranches {
		return a.branchFilter
	}
	return a.commitQueryFor(section).applied
}

func (a *app) toggleMerges(section int) {
	filter := a.shownCommitFilter(section)
	filter.NoMerges = !filter.NoMerges
	if filter.NoMerges && filter.Walk == repository.WalkMerges {
		filter.Walk = repository.WalkAll // merges alone, without the merges
	}
	a.filterTarget = section
	*a.commitFilterDraft() = filter
	a.applyCommitFilter()
}

// graphMergesState holds the merge commits the Graph's list leaves out. Its
// lines run through them, and so do the highlights.
type graphMergesState struct {
	generation, token uint64
	loading           bool
	read              []repository.Commit
}

// hidesOnlyMerges says that merges are all a filter leaves out of the branches
// it reads. With anything else gone there is no whole line to draw.
func hidesOnlyMerges(filter repository.CommitFilter) bool {
	rest := filter
	rest.NoMerges, rest.Branch, rest.IncludeInternalRefs = false, "", false
	return filter.NoMerges && !commitFilterNarrows(rest)
}

// readGraphMerges reads the merges the list leaves out, once for each time the
// list is read, and reports whether they are still being read.
func (a *app) readGraphMerges() bool {
	query, state := &a.graphFilter, &a.graphMerges
	if !hidesOnlyMerges(query.applied) {
		if state.read != nil {
			*state = graphMergesState{}
			a.forgetGraphLayout()
		}
		return false
	}
	session, ok := a.session.(commitSearchSession)
	if !ok || state.generation == a.generation && state.token == query.token {
		return state.loading
	}
	state.generation, state.token, state.loading = a.generation, query.token, true
	filter := query.applied
	filter.NoMerges, filter.Walk = false, repository.WalkMerges
	filter.Order = a.graphCommitOrder()
	// Among the commits listed there are rarely more merges than others.
	filter.Limit = min(2*(query.base+max(query.limit, repository.SnapshotCommitLimit)), commitPageLimit)
	generation, token := state.generation, state.token
	ctx := a.snapshot.ReadContext(a.repositoryWork.Context())
	go func() {
		defer a.recoverBackground()
		merges, err := session.SearchCommits(ctx, filter)
		a.updateChanged(func() bool {
			if state := &a.graphMerges; state.generation != generation || state.token != token {
				return false
			}
			a.graphMerges.loading = false
			if err == nil {
				a.graphMerges.read = merges
				a.forgetGraphLayout()
			}
			a.goToGraphHead()
			return true
		})
	}()
	return true
}

// graphWhole is a list with the merges that are left out of it put back, which
// the highlights are worked out on.
type graphWhole struct {
	commits []repository.Commit
	layout  *graphLayoutData
	// firsts is the first parent of every merge left out, and below the listed
	// commit its line comes to, once asked for.
	firsts, below map[string]string
}

// layoutWithoutMerges lays out commits, from which merges are left out: the
// line of each goes on to the first commit below it that is listed.
func layoutWithoutMerges(commits, merges []repository.Commit) *graphLayoutData {
	whole := &graphWhole{firsts: make(map[string]string, len(merges)), below: map[string]string{}}
	for _, merge := range merges {
		if len(merge.Parents) > 0 {
			whole.firsts[merge.Hash] = merge.Parents[0]
		}
	}
	whole.commits = putMergesBack(commits, merges)
	whole.layout = layoutGraph(whole.commits, false)
	parents := make([][]string, len(commits))
	passed := make(map[string]bool, len(commits))
	for i, commit := range commits {
		passed[commit.Hash] = true
		if len(commit.Parents) > 0 {
			// A hash pinned at the top must not open a lane back up.
			if parent := whole.shown(commit.Parents[0]); !passed[parent] {
				parents[i] = []string{parent}
			}
		}
	}
	g := layoutParents(commits, parents)
	g.whole = whole
	return g
}

// shown is hash itself, or for a merge left out the commit its first parents
// lead to.
func (w *graphWhole) shown(hash string) string {
	at := hash
	var through []string
	for {
		if known, ok := w.below[at]; ok {
			at = known
			break
		}
		first, hidden := w.firsts[at]
		if !hidden {
			break
		}
		through = append(through, at)
		at = first
	}
	for _, merge := range through {
		w.below[merge] = at
	}
	return at
}

// putMergesBack puts each merge right above the first of its parents, so that
// parents stay below their children.
func putMergesBack(commits, merges []repository.Commit) []repository.Commit {
	above := map[string][]int{}
	for i, merge := range merges {
		for _, parent := range merge.Parents {
			above[parent] = append(above[parent], i)
		}
	}
	whole := make([]repository.Commit, 0, len(commits)+len(merges))
	put := make([]bool, len(merges))
	var putAbove func(hash string)
	putAbove = func(hash string) {
		for _, i := range above[hash] {
			if !put[i] {
				put[i] = true
				putAbove(merges[i].Hash)
				whole = append(whole, merges[i])
			}
		}
	}
	for _, commit := range commits {
		putAbove(commit.Hash)
		whole = append(whole, commit)
	}
	return whole
}

// join lights the lines that run through merges left out, where every part of
// them is lit.
func (t *graphTraced) join(commits []repository.Commit, whole *graphWhole) {
	t.joined = true
	lit := map[string]bool{} // from a merge down to the commit listed
	for _, commit := range commits {
		if len(commit.Parents) == 0 {
			continue
		}
		var through []string
		at, all := commit.Parents[0], t.edges[[2]string{commit.Hash, commit.Parents[0]}]
		for all {
			first, hidden := whole.firsts[at]
			if !hidden {
				break
			}
			if known, ok := lit[at]; ok {
				all = known
				break
			}
			through = append(through, at)
			all = t.edges[[2]string{at, first}]
			at = first
		}
		for _, merge := range through {
			lit[merge] = all
		}
		if all {
			t.edges[[2]string{commit.Hash, whole.shown(commit.Parents[0])}] = true
		}
	}
}

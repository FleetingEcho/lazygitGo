package app

import (
	"cmp"
	"context"
	"slices"
	"strconv"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What a traced commit lights in the Graph. Git does not record which branch a
// commit belongs to, so there are two readings of "its branch".
const (
	// graphTraceLine is the one line through the commit: down its first
	// parents, and up to where that line ends or was merged.
	graphTraceLine = iota
	// graphTraceRelated is every ancestor and every descendant of the commit.
	graphTraceRelated
	// graphTraceUnpushed is what the branch checked out has and no remote does,
	// and graphTraceOwn what it has and the default branch does not.
	graphTraceUnpushed
	graphTraceOwn
)

// graphTraceState is the commit the Graph follows, and how. An empty hash
// follows nothing, and every lane shows in its own colour.
type graphTraceState struct {
	// follow keeps the highlight on whichever commit is chosen; hash is the
	// one commit highlighted when it does not.
	follow bool
	// head keeps it on the branch checked out instead, and only on what that
	// branch has: commits on top of it, not pulled yet, are not lit.
	head bool
	// goHead says the list is to go to HEAD, or to target when it names another
	// commit, once it has it. finding is while Git looks for its place, and
	// found once the list was read to there.
	goHead, finding, found bool
	target                 string
	// back is the highlight that one of the current branch took the place of in
	// the bar: the choices about a commit return to it.
	back *graphTraceBack
	// empty says that this one had nothing to light when it was chosen.
	empty bool
	// keyed is each group's choice in the bar as the arrow keys write it, and
	// settled what it was before.
	keyed, settled [2]int
	hash           string
	mode           int
	cache          graphTraceCache
	// branches are those holding the highlighted commit.
	branches graphBranchesCache
}

// graphTraceBack is a highlight to return to.
type graphTraceBack struct {
	follow bool
	hash   string
}

// graphTraceCache keeps the last answer, which every visible row asks for.
type graphTraceCache struct {
	layout *graphLayoutData
	hash   string
	mode   int
	head   bool
	// upstream is the one whose commits ahead of HEAD the result has.
	upstream string
	// work is what a highlight of listed commits was made from.
	work   *graphWork
	result *graphTraced
}

// graphTraced is what stays lit: the commits, and the lines between them by
// the child and parent they join.
type graphTraced struct {
	commits map[string]bool
	edges   map[[2]string]bool
	// ahead are the commits greyed while their dots and lines keep the branch's
	// color: those of HEAD's upstream not pulled yet, and those of HEAD's line
	// that a highlight of listed commits leaves out.
	ahead map[string]bool
	// joined says that the lines through merges left out are in edges.
	joined bool
}

func (t *graphTraced) commit(hash string) bool { return t == nil || t.commits[hash] }

// dot reports whether the commit's dot keeps its color.
func (t *graphTraced) dot(hash string) bool { return t.commit(hash) || t.ahead[hash] }

func (t *graphTraced) edge(child, parent string) bool {
	return t == nil || t.edges[[2]string{child, parent}]
}

// graphTraceHash is the commit the highlight is for now, empty for none.
func (a *app) graphTraceHash() string {
	if a.graphTrace.head {
		return a.snapshot.HeadHash
	}
	if !a.graphTrace.follow {
		return a.graphTrace.hash
	}
	return a.selectedGraphHash()
}

func (a *app) selectedGraphHash() string {
	commits := a.visibleCommits()
	if i := a.selectedCommit; i >= 0 && i < len(commits) {
		return commits[i].Hash
	}
	return ""
}

func (a *app) graphTracing() bool {
	return a.graphTrace.follow || a.graphTrace.head || a.graphTrace.hash != ""
}

// traceGraphCommit highlights the branch of a commit whose dot or label was
// clicked, which is chosen by now. Unlike toggleGraphTrace it never stops: a
// second click, or one while the highlight follows the choice, leaves it on.
func (a *app) traceGraphCommit(hash string) {
	if a.graphTraceHash() != hash {
		a.toggleGraphTrace(hash)
	}
}

// leaveGraphTrace makes the highlight follow the chosen commit once one is
// clicked that is not of the branch highlighted. The branch's commits keep it,
// those greyed as pushed or not pulled too.
func (a *app) leaveGraphTrace(hash string, traced *graphTraced) {
	if !a.graphTracing() || a.graphTrace.follow || traced.dot(hash) {
		return
	}
	a.clearGraphTrace()
	a.graphTrace.follow, a.graphTrace.mode = true, graphTraceLine
	redraw()
}

// toggleGraphTrace follows hash, or stops if it is already the one followed.
func (a *app) toggleGraphTrace(hash string) {
	if a.graphTraceHash() == hash {
		a.clearGraphTrace()
		return
	}
	a.graphTrace.head, a.graphTrace.goHead, a.graphTrace.hash = false, false, hash
}

// toggleGraphTraceHead follows the branch checked out and goes to its newest
// commit, or stops.
func (a *app) toggleGraphTraceHead() {
	if a.graphTrace.head && !graphTraceOfWork(a.graphTrace.mode) {
		a.clearGraphTrace()
		return
	}
	a.traceGraphHead(graphTraceLine)
}

// traceGraphHead highlights the branch checked out as mode says and goes to
// its newest commit.
func (a *app) traceGraphHead(mode int) {
	a.clearGraphTrace()
	a.graphTrace.head, a.graphTrace.mode = true, mode
	a.graphAparts.bases[graphCurrentBranch] = ""
	if _, behind := a.headUpstream(); behind && !graphTraceOfWork(mode) && a.graphFilter.applied.Branch != "" {
		// A branch's own list leaves out what it has not pulled.
		a.graphTrace.goHead, a.graphTrace.found = true, false
		a.readGraphAllBranches(a.graphFilter.applied.NoMerges)
		return
	}
	a.goToGraphCommit("")
}

// goToGraphCommit goes to a commit HEAD has, or to HEAD itself for "".
func (a *app) goToGraphCommit(hash string) {
	a.graphTrace.goHead, a.graphTrace.found, a.graphTrace.target = true, false, hash
	if a.graphHeadRow() >= 0 {
		a.goToGraphHead()
		return
	}
	// A filter may leave HEAD out, so that it would never be found.
	if query := &a.graphFilter; !query.narrows() || commitFilterNarrows(query.applied) && !query.defaulted {
		a.readGraphAllBranches(a.graphFilter.applied.NoMerges)
		return
	}
	a.goToGraphHead()
}

// goToGraphHead chooses the row goToGraphCommit asked for and scrolls to it. Where many commits of other branches are newer, HEAD is not in
// the list yet: the commits around it are read, and this is called again when
// they are there.
func (a *app) goToGraphHead() {
	if !a.graphTrace.goHead {
		return
	}
	if row := a.graphHeadRow(); row >= 0 {
		a.graphTrace.goHead = false
		a.commitList.chooseRow(row)
		a.commitList.ScrollTo(row, s.Center)
		return
	}
	query := &a.graphFilter
	switch {
	case query.loading || a.graphTrace.finding || a.graphMerges.loading:
	case query.err != "" || a.graphTrace.found:
		// It was read and is not there: the history moved meanwhile.
		a.graphTrace.goHead = false
	default:
		a.findGraphHead()
	}
}

const (
	// graphHeadBelow is how many commits below HEAD are read with it.
	graphHeadBelow = 200
	// graphHeadAround is how many are read on each side of a HEAD so far down
	// that those above it are left out.
	graphHeadAround = 1000
)

// findGraphHead asks Git how far down HEAD is and reads the list to there at
// once, rather than page after page.
func (a *app) findGraphHead() {
	finder, ok := a.session.(interface {
		CommitPosition(context.Context, repository.CommitFilter, string) (int, error)
	})
	if !ok || a.jjMode() {
		a.readOnToGraphHead()
		return
	}
	filter := a.graphFilter.applied
	filter.Order = a.graphCommitOrder()
	generation, token, head := a.generation, a.graphFilter.token, a.graphGoal()
	a.graphTrace.finding = true
	ctx := a.snapshot.ReadContext(a.repositoryWork.Context())
	go func() {
		defer a.recoverBackground()
		at, err := finder.CommitPosition(ctx, filter, head)
		a.update(func() {
			a.graphTrace.finding = false
			switch {
			case !a.graphTrace.goHead || generation != a.generation || a.workspaceTab != sectionGraph:
				a.graphTrace.goHead = false
			case token != a.graphFilter.token || head != a.graphGoal():
				// The list was read again meanwhile. It is looked for anew.
			case err != nil:
				a.readOnToGraphHead()
			case at < 0 && a.graphFilter.applied.NoMerges:
				a.toggleMerges(sectionGraph) // it is one of them, far down
			case at < 0:
				a.graphTrace.goHead = false
			default:
				a.graphTrace.found = true
				a.readGraphAround(at)
			}
		})
	}()
}

// readGraphAround reads the Graph's list so that it has the commit at row at.
func (a *app) readGraphAround(at int) {
	query := &a.graphFilter
	held := 0
	if at < commitPageLimit {
		// Near enough to hold everything above it too.
		if query.base == 0 {
			held = len(query.matches)
		}
		query.base, query.limit = 0, at+1+graphHeadBelow
	} else {
		query.base, query.limit = at-graphHeadAround, 2*graphHeadAround
	}
	a.readCommitQueries(commitHashAt(a.visibleCommits(), a.selectedCommit), false, held, sectionGraph)
	query.paging = query.loading
}

// readOnToGraphHead reads a further page, where HEAD's place is not known.
func (a *app) readOnToGraphHead() {
	if !a.graphFilter.more {
		a.graphTrace.goHead = false
		return
	}
	a.requestMoreFilteredCommits(sectionGraph)
}

// graphGoal is the commit the list goes to.
func (a *app) graphGoal() string {
	if a.graphTrace.target != "" {
		return a.graphTrace.target
	}
	return a.snapshot.HeadHash
}

// graphHeadRow is the row of that commit in the list, or -1. For a merge left
// out it is the commit below.
func (a *app) graphHeadRow() int {
	goal, commits := a.graphGoal(), a.visibleCommits()
	if layout, _ := a.graphLayoutFor(commits); layout.whole != nil {
		goal = layout.whole.shown(goal)
	}
	return slices.IndexFunc(commits, func(commit repository.Commit) bool { return commit.Hash == goal })
}

func (a *app) clearGraphTrace() {
	a.graphTrace.follow, a.graphTrace.head, a.graphTrace.goHead = false, false, false
	a.graphTrace.hash, a.graphTrace.target, a.graphTrace.back, a.graphTrace.empty = "", "", nil, false
	if graphTraceOfWork(a.graphTrace.mode) {
		a.graphTrace.mode = graphTraceLine // only the branch checked out has these
	}
}

// graphHeadMenuItem highlights the branch checked out from any commit's menu,
// without looking for it first.
func (a *app) graphHeadMenuItem(m *ui.Menu) {
	if a.snapshot.HeadHash == "" {
		return
	}
	name := a.followedRef()
	if name == "" {
		// The branches are not read yet. Git calls a detached HEAD "(no branch)".
		if name = a.snapshot.Branch; name == "" || name == "(no branch)" {
			name = "HEAD"
		}
	}
	// A long name would widen the whole menu: its end is left to the tooltip.
	short := shorten(name, 32)
	if a.graphTrace.head && !graphTraceOfWork(a.graphTrace.mode) {
		return // it is what shows
	}
	item := m.Item(trf("Highlight current branch (%s)", short)).OnClick(handler(a.toggleGraphTraceHead))
	if short != name {
		item.Tooltip(name)
	}
}

// graphTraceFor returns what to light in the listed commits, or nil when
// nothing is followed, the followed commit not being in the list included: a
// filter that left it out must not grey out everything else.
func (a *app) graphTraceFor(commits []repository.Commit, layout *graphLayoutData) *graphTraced {
	if whole := layout.whole; whole != nil {
		traced := a.graphTraceFor(whole.commits, whole.layout)
		if traced != nil && !traced.joined {
			traced.join(commits, whole)
		}
		return traced
	}
	if !a.graphTrace.head {
		return traceOf(&a.graphTrace, a.graphTraceHash(), commits, layout)
	}
	upstream, _ := a.headUpstream()
	var work *graphWork
	if graphTraceOfWork(a.graphTrace.mode) {
		if work = a.currentGraphWork(); work == nil {
			return nil // it is read in a moment
		}
	}
	if cache := &a.graphTrace.cache; cache.upstream != upstream || cache.work != work {
		*cache = graphTraceCache{} // the branches were read, or it follows another
	}
	traced := traceOf(&a.graphTrace, a.graphTraceHash(), commits, layout)
	if traced != nil && traced.ahead == nil {
		a.graphTrace.cache.upstream, a.graphTrace.cache.work = upstream, work
		traced.addAhead(commits, a.snapshot.HeadHash, upstream, a.graphTrace.mode == graphTraceRelated)
		if work != nil {
			traced.lightWork(commits, work.traceSet(a.graphTrace.mode))
		}
	}
	return traced
}

// headUpstream names the remote branch the one checked out pulls from, as Git's
// decorations do, and says whether it has commits not pulled yet.
func (a *app) headUpstream() (name string, behind bool) {
	for _, branch := range a.snapshot.Branches {
		if branch.Head && !branch.DetachedHead && branch.UpstreamRemote != "" && branch.UpstreamBranch != "" && !branch.UpstreamGone {
			count, err := strconv.Atoi(branch.Behind)
			return branch.UpstreamRemote + "/" + branch.UpstreamBranch, err == nil && count > 0
		}
	}
	return "", false
}

// addAhead marks what upstream has and head does not, from upstream's newest
// commit down to the first that head has too: along its first parents, or with
// all, along every parent.
func (t *graphTraced) addAhead(commits []repository.Commit, head, upstream string, all bool) {
	t.ahead = map[string]bool{}
	if upstream == "" {
		return
	}
	tip := slices.IndexFunc(commits, func(commit repository.Commit) bool {
		return slices.ContainsFunc(commit.Refs(), func(ref repository.CommitRef) bool {
			return ref.Kind == repository.CommitRefRemote && ref.Name == upstream
		})
	})
	if tip < 0 {
		return
	}
	own := map[string]bool{head: true}
	for _, commit := range commits {
		if own[commit.Hash] {
			for _, parent := range commit.Parents {
				own[parent] = true
			}
		}
	}
	reached := map[string]bool{commits[tip].Hash: true}
	for _, commit := range commits[tip:] {
		if !reached[commit.Hash] || own[commit.Hash] {
			continue
		}
		t.ahead[commit.Hash] = true
		for n, parent := range commit.Parents {
			if n == 0 || all {
				reached[parent] = true
				t.edges[[2]string{commit.Hash, parent}] = true
			}
		}
	}
}

// traceOf is graphTraceFor for any list that keeps its own trace state, as the
// Workbench's history does.
func traceOf(trace *graphTraceState, hash string, commits []repository.Commit, layout *graphLayoutData) *graphTraced {
	if hash == "" || layout.len() == 0 || layout.len() != len(commits) {
		return nil
	}
	cached := &trace.cache
	if cached.layout == layout && cached.hash == hash && cached.mode == trace.mode && cached.head == trace.head {
		return cached.result
	}
	var result *graphTraced
	if trace.mode == graphTraceRelated {
		result = traceRelated(commits, hash, !trace.head)
	} else {
		result = traceLine(commits, layout, hash, !trace.head)
	}
	*cached = graphTraceCache{layout: layout, hash: hash, mode: trace.mode, head: trace.head, result: result}
	return result
}

func commitIndex(commits []repository.Commit) map[string]int {
	at := make(map[string]int, len(commits))
	for i, commit := range commits {
		at[commit.Hash] = i
	}
	return at
}

// traceRelated lights every ancestor and every descendant of hash. The commits
// are newest first with parents after their children, so one pass each way
// reaches them all. Without up only the ancestors are lit.
func traceRelated(commits []repository.Commit, hash string, up bool) *graphTraced {
	at := commitIndex(commits)
	start, ok := at[hash]
	if !ok {
		return nil
	}
	t := &graphTraced{commits: map[string]bool{hash: true}, edges: map[[2]string]bool{}}
	// Down: whatever a lit commit is built on.
	ancestors := map[string]bool{hash: true}
	for _, commit := range commits[start:] {
		if !ancestors[commit.Hash] {
			continue
		}
		t.commits[commit.Hash] = true
		for _, parent := range commit.Parents {
			ancestors[parent] = true
			t.edges[[2]string{commit.Hash, parent}] = true
		}
	}
	if !up {
		return t
	}
	// Up: whatever is built on hash. Only the parent that leads back to it is
	// lit, so a merge's other side stays grey.
	descendants := map[string]bool{hash: true}
	for i := start - 1; i >= 0; i-- {
		for _, parent := range commits[i].Parents {
			if descendants[parent] {
				descendants[commits[i].Hash] = true
				t.commits[commits[i].Hash] = true
				t.edges[[2]string{commits[i].Hash, parent}] = true
			}
		}
	}
	return t
}

// traceTrunk is the first-parent history of the repository's main branch: of
// "main" or "master", or else of what HEAD is on. Where several branches grow
// from one of its commits, the trunk's own line goes on along it rather than
// into whichever branch happens to be drawn above.
func traceTrunk(commits []repository.Commit, at map[string]int) map[string]bool {
	tip := -1
	for i, commit := range commits {
		for _, ref := range commit.Refs() {
			if ref.Kind == repository.CommitRefBranch && (ref.Name == "main" || ref.Name == "master") {
				tip = i
			}
		}
		if tip >= 0 {
			break
		}
	}
	if tip < 0 {
		for i, commit := range commits {
			for _, ref := range commit.Refs() {
				if ref.Head && tip < 0 {
					tip = i
				}
			}
		}
	}
	trunk := map[string]bool{}
	for i := tip; i >= 0; {
		trunk[commits[i].Hash] = true
		if len(commits[i].Parents) == 0 {
			break
		}
		next, read := at[commits[i].Parents[0]]
		if !read {
			break
		}
		i = next
	}
	return trunk
}

// traceLine lights the line through hash. Down it follows first parents, which
// is the branch the commit was made on. Up it goes to the tip of the branch that
// the commit is on, and no further into those that grew from it. Where no branch
// has the commit on its own line, as one merged and deleted, it follows the
// child drawn in the same color, and goes on through the merge. Without up it
// ends at hash.
func traceLine(commits []repository.Commit, layout *graphLayoutData, hash string, up bool) *graphTraced {
	at := commitIndex(commits)
	start, ok := at[hash]
	if !ok {
		return nil
	}
	t := &graphTraced{commits: map[string]bool{hash: true}, edges: map[[2]string]bool{}}
	for i := start; len(commits[i].Parents) > 0; {
		parent := commits[i].Parents[0]
		// The line into a parent not read yet is still lit, to run off the end.
		t.edges[[2]string{commits[i].Hash, parent}] = true
		next, read := at[parent]
		if !read {
			break
		}
		t.commits[parent] = true
		i = next
	}
	if !up {
		return t
	}
	if tip := lineTip(commits, hash); tip >= 0 {
		for i := tip; i != start; {
			parent := commits[i].Parents[0]
			t.commits[commits[i].Hash] = true
			t.edges[[2]string{commits[i].Hash, parent}] = true
			i = at[parent]
		}
		return t
	}
	// firsts holds the children that continue from a commit, merges those that
	// took it in as another parent; both nearest the commit last.
	firsts, merges := map[string][]int{}, map[string][]int{}
	for i, commit := range commits {
		for n, parent := range commit.Parents {
			if n == 0 {
				firsts[parent] = append(firsts[parent], i)
			} else {
				merges[parent] = append(merges[parent], i)
			}
		}
	}
	trunk := traceTrunk(commits, at)
	for i := start; ; {
		current := commits[i].Hash
		next := -1
		for _, child := range firsts[current] {
			// The last is the earliest made, unless one keeps the colour.
			next = child
			if layout.dots[child].color == layout.dots[i].color {
				break
			}
		}
		for _, child := range firsts[current] {
			if trunk[current] && trunk[commits[child].Hash] {
				next = child
			}
		}
		if next < 0 {
			if took := merges[current]; len(took) > 0 {
				next = took[len(took)-1]
			}
		}
		if next < 0 || next >= i {
			break
		}
		t.commits[commits[next].Hash] = true
		t.edges[[2]string{commits[next].Hash, current}] = true
		i = next
	}
	return t
}

// graphTraceDim is how strongly what is not followed still shows.
const graphTraceDim = 0.38

// graphTraceBar says what the Graph highlights, switches between the kinds of
// highlight, and stops it. It has a row for the chosen commit and one for the
// branch checked out. Each begins with what it is about and ends with what to
// light of it; the one in use is in the accent color.
func (a *app) graphTraceBar() {
	ui.Show(live(a.graphTracing), func() {
		ui.Row().Style(s.MinWidth(0), s.Gap(6), s.Padding(5, 4, 5, 10), cornerRadius(8),
			tintedChip(s.Palette.Accent, 0.09, 0.28)).Children(func() {
			a.graphTraceRows([]int{graphChosenCommit, graphCurrentBranch}, a.graphTraceChoice, a.goToGraphTop, a.clearGraphTrace)
		})
	})
}

// goToGraphTop scrolls to the newest commit. The one chosen and the highlight
// stay as they are.
func (a *app) goToGraphTop() {
	a.graphTrace.goHead = false
	a.goToCommitsTop(sectionGraph)
}

// The bar's two groups: what to light of the chosen commit, and of the branch
// checked out.
const (
	graphChosenCommit = iota
	graphCurrentBranch
	// historyCurrentBranch is the one row of History's bar.
	historyCurrentBranch
	// worktreeBranch is what the worktree chosen on the Worktrees page has out.
	worktreeBranch
	graphRowGroups
)

var graphTraceModes = [2][]int{
	graphChosenCommit:  {graphTraceLine, graphTraceRelated},
	graphCurrentBranch: {graphTraceLine, graphTraceUnpushed, graphTraceOwn},
}

func (a *app) graphTraceChoice(group int) {
	names := []string{tr("Branch line"), tr("All related")}
	label := tr("Highlight the chosen commit")
	if group == graphCurrentBranch {
		names, label = []string{tr("Whole"), tr("Unpushed"), tr("Own changes")}, tr("Highlight the current branch")
		if a.jjMode() {
			names = names[:1]
		}
	}
	graphTraceSegments(func() int { return a.graphTraceChosen()[group] }, func(i int) { a.chooseGraphTrace(group, i) },
		&a.graphTrace.keyed[group], label, names...)
}

// graphTraceSegments is one group of choices, the one in use in the accent
// color. keyed is where the arrow keys write theirs.
func graphTraceSegments(get func() int, set func(int), keyed *int, label string, names ...string) {
	choice := ui.Segmented(bindFunc(get, set), names...)
	for i := range names {
		choice.Choice(i).Style(s.Checked(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)))
	}
	recordedChoice(choice.Element, keyed, len(names)).Label(label).Tooltip(label).Style(smallText(1), s.NoShrink(true))
}

// graphTraceChosen is the choice each group shows, -1 in the one not in use.
func (a *app) graphTraceChosen() [2]int {
	chosen := [2]int{-1, -1}
	group := graphChosenCommit
	if a.graphTrace.head {
		group = graphCurrentBranch
	}
	// All that is related to HEAD is a wider reading of its line.
	chosen[group] = max(0, slices.Index(graphTraceModes[group], a.graphTrace.mode))
	return chosen
}

// graphTraceRows are the bar's rows, and in its top right corner the buttons that
// go to the top of the list and close the bar. What to light is on a row's first
// line, and the names, which can be long, have the second to themselves.
func (a *app) graphTraceRows(groups []int, choices func(group int), top, stop func()) {
	corner := func() {
		ui.Row().Style(s.NoShrink(true), s.Gap(2)).Children(func() {
			commitHeaderButton("Back to top", "Back to the top of the list", toTopIcon, top)
			commitHeaderButton("Stop highlighting", "Stop highlighting (Esc)", closeIcon, stop)
		})
	}
	ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(4)).Children(func() {
		for i, group := range groups {
			if i > 0 {
				ui.Row().Style(s.Height(1), s.NoShrink(true), s.Margin(3, 6, 3, 0), s.Background(s.Palette.Border))
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				graphTraceCaption(group).Style(s.NoShrink(false), s.Ellipsis("…"), s.MinWidth(0))
				choices(group)
				ui.Row().Style(s.Grow(1))
				if i == 0 {
					corner()
				}
			})
			count := live(func() string { return cmp.Or(a.graphTraceLoading(group), a.graphTraceCount(group)) })
			ui.Row().Style(s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.Padding(0, 6, 0, 0)).Children(func() {
				a.graphTraceTitle(group)
				graphTraceMuted(count, live(func() string { return a.graphTraceText(group) })).Style(s.NoShrink(true))
			})
			why := live(func() string {
				if count() != "" {
					return ""
				}
				return a.graphTraceText(group)
			})
			ui.Show(live(func() bool { return why() != "" }), func() {
				graphTraceMuted(why, why).Style(s.Ellipsis("…"), s.MinWidth(0))
			})
		}
	})
}

func graphTraceCaption(group int) ui.Element {
	caption := tr("Current branch")
	if group == graphChosenCommit {
		caption = tr("Chosen commit")
	}
	return ui.Text(caption).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
}

func graphTraceMuted(text, tooltip func() string) ui.Element {
	return ui.Text(text).Tooltip(tooltip).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
}

// graphTraceLoading says that the highlight's commits are still being read.
func (a *app) graphTraceLoading(group int) string {
	if group != historyCurrentBranch && a.graphTrace.goHead && a.graphTrace.head == (group == graphCurrentBranch) {
		return tr("Loading older commits…")
	}
	return ""
}

// graphTraceTitle says what a row of the bar is about: the chosen commit's hash
// and branch, or the name of the current branch, and what it is compared with.
func (a *app) graphTraceTitle(group int) {
	type shown struct {
		name string
		// branch names that of the chosen commit, so that its tag is made anew
		// when another commit or read changes it.
		branch string
		used   bool
	}
	// As tall with a tag and the counts as before they are there, so that the
	// list below does not move as they come.
	ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Overflow(s.Clip), s.Gap(8), s.Align(s.Center),
		themed(func(t *ui.Theme) s.Attr { return s.Height(t.FontSize + 4) })).Children(func() {
		ui.DynamicOn(live(func() shown {
			now := shown{used: group == historyCurrentBranch || a.graphTrace.head == (group == graphCurrentBranch)}
			if group == graphChosenCommit {
				if refs := a.graphTraceBranches(); len(refs) > 0 {
					now.branch = refs[0].Name
				}
			} else {
				now.name = cmp.Or(a.followedRef(), "HEAD")
			}
			return now
		}), func(now shown) {
			// The branches' names give way to each other, and nothing else does.
			switch {
			case group != graphChosenCommit:
				color := s.Palette.TextMuted
				if now.used {
					color = s.Palette.Accent
				}
				ui.Text(now.name).Tooltip(now.name).
					Style(smallText(1), s.Font(a.settings.BufferFont), s.TextColor(color), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			default:
				a.graphTraceHashText()
			}
			if now.branch != "" {
				a.graphBranchTag()
			}
			if a.graphRowBranch(group) != "" {
				a.graphApartButton(group)
			}
		})
	})
}

// graphTraceHashText is the chosen commit's hash, in the accent color while its
// row is the one in use.
func (a *app) graphTraceHashText() {
	hash := live(a.graphChosenHash)
	ui.Text(live(func() string { return shortCommitHash(hash()) })).Tooltip(live(func() string { return cmp.Or(a.graphTraceSubject(hash()), hash()) })).
		Style(smallText(1), s.Font(a.settings.BufferFont), s.SingleLine(true), s.NoShrink(true), restyled(func(t *ui.Theme) s.Attr {
			if a.graphTrace.head {
				return s.TextColor(t.TextMuted)
			}
			return s.TextColor(t.Accent)
		}))
}

// graphChosenHash is the commit the bar's first row is about. While the current
// branch is highlighted, that is the one its choices would go back to.
func (a *app) graphChosenHash() string {
	if !a.graphTrace.head {
		return a.graphTraceHash()
	}
	if back := a.graphTrace.back; back != nil && !back.follow {
		return back.hash
	}
	return a.selectedGraphHash()
}

func (a *app) graphTraceSubject(hash string) string {
	for _, commit := range a.visibleCommits() {
		if commit.Hash == hash {
			return commit.Subject
		}
	}
	return ""
}

func shortCommitHash(hash string) string {
	return hash[:min(8, len(hash))]
}

package app

import (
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
	commits := a.visibleCommits()
	if i := a.selectedCommit; i >= 0 && i < len(commits) {
		return commits[i].Hash
	}
	return ""
}

func (a *app) graphTracing() bool {
	return a.graphTrace.follow || a.graphTrace.head || a.graphTrace.hash != ""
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
	if _, behind := a.headUpstream(); behind && !graphTraceOfWork(mode) && a.graphFilter.applied.Branch != "" {
		// A branch's own list leaves out what it has not pulled.
		a.graphTrace.goHead, a.graphTrace.found = true, false
		a.openGraphAllBranches()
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
		a.openGraphAllBranches()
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
	case query.loading || a.graphTrace.finding:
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

// graphHeadRow is the row of that commit in the list, or -1.
func (a *app) graphHeadRow() int {
	goal := a.graphGoal()
	return slices.IndexFunc(a.visibleCommits(), func(commit repository.Commit) bool { return commit.Hash == goal })
}

func (a *app) clearGraphTrace() {
	a.graphTrace.follow, a.graphTrace.head, a.graphTrace.goHead = false, false, false
	a.graphTrace.hash, a.graphTrace.target, a.graphTrace.back = "", "", nil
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
// is the branch the commit was made on. Up it follows the child that continues
// that line: the trunk's next commit on the trunk, else the one drawn in the
// same colour; where the line stops because it was merged, it goes on through
// the merge. Without up it ends at hash.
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

// graphTraceBarRoom is how wide the pane is for the commit and every choice to
// share a line.
const graphTraceBarRoom = 700

// graphTraceBar says what the Graph highlights, switches between the kinds of
// highlight, and stops it. It is the same strip however the highlight began:
// the commit with its two choices, then those about the branch checked out, on
// a line of their own where the pane is narrow.
func (a *app) graphTraceBar() {
	ui.Show(live(a.graphTracing), func() {
		ui.DynamicOn(live(func() bool {
			return a.graphPaneSize != nil && a.graphPaneSize.Get().Width >= graphTraceBarRoom
		}), func(wide bool) {
			ui.Column().Style(s.MinWidth(0), s.Gap(3), s.Padding(3, 4, 3, 10), cornerRadius(8),
				tintedChip(s.Palette.Accent, 0.09, 0.28)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0)).Children(func() {
					a.graphTraceTitle()
					a.graphTraceChoice(graphChosenCommit)
					if wide {
						a.graphTraceChoice(graphCurrentBranch)
					}
					commitHeaderButton("Stop highlighting", "Stop highlighting (Esc)", closeIcon, a.clearGraphTrace)
				})
				if !wide {
					ui.Row().Style(s.MinWidth(0)).Children(func() { a.graphTraceChoice(graphCurrentBranch) })
				}
			})
		})
	})
}

// The bar's two groups: what to light of the chosen commit, and of the branch
// checked out.
const (
	graphChosenCommit = iota
	graphCurrentBranch
)

var graphTraceModes = [2][]int{
	graphChosenCommit:  {graphTraceLine, graphTraceRelated},
	graphCurrentBranch: {graphTraceLine, graphTraceUnpushed, graphTraceOwn},
}

func (a *app) graphTraceChoice(group int) {
	names := []string{tr("Branch line"), tr("All related")}
	label := tr("Highlight the chosen commit")
	if group == graphCurrentBranch {
		names, label = []string{tr("Current branch"), tr("Unpushed"), tr("Branch changes")}, tr("Highlight the current branch")
		if a.jjMode() {
			names = names[:1]
		}
	}
	recordedChoice(ui.Segmented(bindFunc(func() int { return a.graphTraceChosen()[group] }, func(i int) { a.chooseGraphTrace(group, i) }), names...).Element,
		&a.graphTrace.keyed[group], len(names)).Label(label).Tooltip(label).Style(smallText(1), s.NoShrink(true))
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

// graphTraceTitle names the highlighted commit in what the choice leaves.
func (a *app) graphTraceTitle() {
	ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
		ui.Icon(branchIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent), s.NoShrink(true))
		type shown struct {
			hash  string
			going bool
			text  string
		}
		ui.DynamicOn(live(func() shown { return shown{a.graphTraceHash(), a.graphTrace.goHead, a.graphTraceText()} }), func(now shown) {
			hash := now.hash
			if hash == "" {
				return
			}
			subject := now.text
			if subject == "" {
				subject = a.graphTraceSubject(hash)
			}
			if now.going {
				subject = tr("Loading older commits…")
			}
			ui.Text(shortCommitHash(hash)).
				Style(smallText(1), s.Font(a.settings.BufferFont), s.TextColor(s.Palette.Accent), s.SingleLine(true), s.NoShrink(true))
			ui.Text(subject).Tooltip(subject).
				Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
		})
	})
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

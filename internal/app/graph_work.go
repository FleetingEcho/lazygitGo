package app

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// graphWork is which commits have not left this repository and which ones the
// branch checked out added, made to be looked up by every row. It is never
// changed once read.
type graphWork struct {
	repository.HeadWork
	head                 string
	local, unpushed, own map[string]bool
}

// graphWorkState is the last graphWork and what it was read for.
type graphWorkState struct {
	read    *graphWork
	loading bool
	asked   graphWorkKey
	// looked counts the refreshes that found nothing to show: a remote branch
	// can have moved all the same.
	looked uint64
}

type graphWorkKey struct {
	generation, snapshot, looked uint64
	head                         string
}

func (a *app) graphWorkKey() graphWorkKey {
	return graphWorkKey{a.generation, a.snapshotSeq, a.graphWork.looked, a.snapshot.HeadHash}
}

// marksNotPushed reports whether the list on screen marks what is only here.
func (a *app) marksNotPushed() bool {
	switch a.workspaceTab {
	case sectionGraph, sectionHistory, sectionBranches, sectionWorktrees:
		return true
	}
	return false
}

// readGraphWork keeps the answer up to date while a list that
// marks commits shows. Git is asked behind the window, and walks no history while no branch has moved.
func (a *app) readGraphWork() {
	state, key := &a.graphWork, a.graphWorkKey()
	session, ok := a.session.(repository.HeadWorkSession)
	if !ok || state.loading || state.asked == key || key.head == "" || a.jjMode() || a.actionBusy {
		return
	}
	state.loading, state.asked = true, key
	known := ""
	if state.read != nil && state.read.head == key.head {
		known = state.read.State
	}
	var detached []string // the worktrees on no branch
	for _, worktree := range a.snapshot.Worktrees {
		if worktree.Branch == "" && worktree.Head != "" && worktree.Head != key.head {
			detached = append(detached, worktree.Head)
		}
	}
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		var read *graphWork
		found, changed, err := session.HeadWork(ctx, key.head, known, detached...)
		if err == nil && changed {
			read = newGraphWork(key.head, found)
		}
		a.updateChanged(func() bool {
			if key.generation != a.generation {
				return false
			}
			a.graphWork.loading = false
			if read != nil {
				a.graphWork.read = read
				a.endGraphWorkTrace()
			}
			if a.marksNotPushed() {
				a.readGraphWork() // what moved meanwhile
			}
			return read != nil
		})
	}()
}

func newGraphWork(head string, found repository.HeadWork) *graphWork {
	set := func(hashes []string) map[string]bool {
		made := make(map[string]bool, len(hashes))
		for _, hash := range hashes {
			made[hash] = true
		}
		return made
	}
	return &graphWork{HeadWork: found, head: head, local: set(found.Local), unpushed: set(found.Unpushed), own: set(found.Own)}
}

// currentGraphWork is the answer for the commit checked out now, or nil until
// it is read.
func (a *app) currentGraphWork() *graphWork {
	if read := a.graphWork.read; read != nil && read.head == a.snapshot.HeadHash && !a.jjMode() {
		return read
	}
	return nil
}

// notPushed reports whether a commit gets the arrow that says it is only here.
func (a *app) notPushed(hash string) bool {
	read := a.graphWork.read
	return read != nil && read.local[hash] && !a.settings.HideUnpushedMarks && !a.jjMode()
}

// notPushedTooltip names the remotes the arrow goes by.
func (a *app) notPushedTooltip() string {
	const named = 3
	var remotes []string
	for i, remote := range a.snapshot.Remotes {
		if i == named {
			remotes = append(remotes, "…")
			break
		}
		remotes = append(remotes, remote.Name)
	}
	return tr("Not pushed yet") + "\n" +
		trf("Compared with all branches on the remote (%s): none of them has this commit.", strings.Join(remotes, ", ")) + "\n" +
		tr("As of the last fetch or push.")
}

func (a *app) notPushedMark(hash string, selected func() bool) {
	ui.Show(liveBool(func() bool { return a.notPushed(hash) }), func() {
		ui.Icon(arrowUpIcon).Label(tr("Not pushed yet")).Tooltip(live(a.notPushedTooltip)).
			Style(s.FontSize(11), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr {
				if selected() {
					return s.TextColor(t.AccentText)
				}
				return s.TextColor(t.Accent)
			}))
	})
}

// traceSet are the commits a highlight of mode lights, for the two that light a
// list of commits rather than a line.
func (w *graphWork) traceSet(mode int) map[string]bool {
	if mode == graphTraceUnpushed {
		return w.unpushed
	}
	return w.own
}

func graphTraceOfWork(mode int) bool { return mode == graphTraceUnpushed || mode == graphTraceOwn }

// endGraphWorkTrace stops the highlights that have nothing left to light, as
// after a push. One chosen with nothing to light stays.
func (a *app) endGraphWorkTrace() {
	graph := a.graphTrace.head && a.workTraceOver(a.graphTrace.mode, &a.graphTrace.empty)
	history := a.workTraceOver(a.historyTrace.mode, &a.historyTrace.empty)
	if graph && a.graphTrace.mode == graphTraceUnpushed || history && a.historyTrace.mode == graphTraceUnpushed {
		a.notifyTranslated("info", "Highlight", "Every commit of this branch is on a remote.")
	}
	if graph {
		a.clearGraphTrace()
	}
	if history {
		a.clearListTrace(sectionHistory)
	}
}

func (a *app) workTraceOver(mode int, empty *bool) bool {
	work := a.currentGraphWork()
	if !graphTraceOfWork(mode) || work == nil {
		return false
	}
	if len(work.traceSet(mode)) > 0 {
		*empty = false
		return false
	}
	return !*empty
}

// chooseGraphTrace is a choice in one of the bar's groups. One with nothing to
// light is taken all the same, and the bar says why.
func (a *app) chooseGraphTrace(group, choice int) {
	if choice < 0 || choice >= len(graphTraceModes[group]) {
		return
	}
	mode, trace := graphTraceModes[group][choice], &a.graphTrace
	// The row compares with what goes with the choice, not with what was chosen
	// before.
	a.graphAparts.bases[group] = ""
	if group == graphChosenCommit {
		if trace.head {
			back := trace.back
			if back == nil {
				back = &graphTraceBack{follow: true}
			}
			a.clearGraphTrace()
			trace.follow, trace.hash = back.follow, back.hash
		}
		trace.mode = mode
		return
	}
	back := trace.back
	if !trace.head {
		back = &graphTraceBack{trace.follow, trace.hash}
	}
	a.traceGraphHead(mode)
	trace.back = back
	if graphTraceOfWork(mode) {
		work := a.currentGraphWork()
		trace.empty = work == nil || len(work.traceSet(mode)) == 0
	}
}

// settleGraphTrace takes a choice made with the arrow keys, and ends a
// highlight with nothing to light.
func (a *app) settleGraphTrace() {
	if !a.graphTracing() {
		return
	}
	trace := &a.graphTrace
	for group, choice := range trace.keyed {
		if choice != trace.settled[group] {
			trace.settled = trace.keyed
			a.chooseGraphTrace(group, choice)
			break
		}
	}
	trace.keyed = a.graphTraceChosen()
	trace.settled = trace.keyed
	a.endGraphWorkTrace()
}

// lightWork narrows a trace of HEAD's line to the commits of set. What else is
// on the line turns gray, and the line itself keeps its color.
func (t *graphTraced) lightWork(commits []repository.Commit, set map[string]bool) {
	for hash := range t.commits {
		if !set[hash] {
			t.ahead[hash] = true
		}
	}
	t.commits = set
	for _, commit := range commits {
		if !set[commit.Hash] {
			continue
		}
		for n, parent := range commit.Parents {
			if n == 0 || set[parent] {
				t.edges[[2]string{commit.Hash, parent}] = true
			}
		}
	}
}

// graphTraceText is workTraceText of the current branch.
func (a *app) graphTraceText(group int) string {
	if group == graphChosenCommit {
		return ""
	}
	return workTraceText(a.headTraceMode(group), a.currentGraphWork())
}

// graphTraceCount is the number in graphTraceText, or empty while that has none.
func (a *app) graphTraceCount(group int) string {
	mode, work := a.headTraceMode(group), a.currentGraphWork()
	if group == graphChosenCommit || !graphTraceOfWork(mode) || work == nil || len(work.traceSet(mode)) == 0 {
		return ""
	}
	if mode == graphTraceOwn {
		return trf("%s commits", workCount(len(work.Own), work.OwnMore))
	}
	return trf("%s commits", workCount(len(work.Unpushed), work.LocalMore))
}

// headTraceMode is the highlight of the current branch in the Graph or in
// History, or its whole line where there is none.
func (a *app) headTraceMode(group int) int {
	switch {
	case group == historyCurrentBranch:
		return a.historyTrace.mode
	case a.graphTrace.head:
		return a.graphTrace.mode
	}
	return graphTraceLine
}

// workTraceText counts what a highlight of a branch's work lights, or says why
// it lights nothing.
func workTraceText(mode int, work *graphWork) string {
	switch {
	case !graphTraceOfWork(mode) || work == nil:
		return ""
	case mode == graphTraceOwn && len(work.Own) > 0 && len(work.Bases) > 0:
		return trf("%s commits since %s", workCount(len(work.Own), work.OwnMore), work.Bases[0])
	case mode == graphTraceUnpushed && len(work.Unpushed) > 0:
		return trf("%s commits not pushed", workCount(len(work.Unpushed), work.LocalMore))
	case mode == graphTraceOwn:
		return tr("This branch has no commits of its own.")
	case !work.HasRemote:
		return tr("There is no remote branch to compare with yet.")
	}
	return tr("Every commit of this branch is on a remote.")
}

func workCount(count int, more bool) string {
	if more {
		return strconv.Itoa(count) + "+"
	}
	return strconv.Itoa(count)
}

// goToGraphFork goes to the commit of the default branch that this one left.
func (a *app) goToGraphFork() {
	if work := a.currentGraphWork(); work != nil && work.Fork != "" {
		a.goToGraphCommit(work.Fork)
	}
}

// graphHighlightMenu holds the highlights a commit's menu offers.
func (a *app) graphHighlightMenu(m *ui.Menu, commit repository.Commit) {
	m.Submenu(tr("Highlight"), func(sub *ui.Menu) {
		trace := &a.graphTrace
		if a.graphTracing() {
			sub.Item(tr("Stop highlighting")).OnClick(handler(a.clearGraphTrace))
			sub.Separator()
		}
		if trace.head || a.graphTraceHash() != commit.Hash {
			sub.Item(tr("Highlight this branch")).OnClick(handler(func() {
				a.clearGraphTrace()
				a.toggleGraphTrace(commit.Hash)
			}))
		}
		if a.snapshot.HeadHash == "" {
			return
		}
		a.graphHeadMenuItem(sub)
		if a.jjMode() {
			return
		}
		workHighlightItems(sub, a.currentGraphWork(), a.traceGraphHead)
		work := a.currentGraphWork()
		sub.Separator()
		jump := sub.Item(tr("Go to where this branch started")).Disabled(work == nil || work.Fork == "").
			OnClick(handler(a.goToGraphFork))
		if work != nil && len(work.Bases) > 0 {
			jump.Tooltip(trf("The commit of %s this branch grew from", work.Bases[0]))
		}
	})
}

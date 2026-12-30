package app

import (
	"strconv"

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

// readGraphWork keeps the answer up to date while the Graph shows. Git is
// asked behind the window, and walks no history while no branch has moved.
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
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		var read *graphWork
		found, changed, err := session.HeadWork(ctx, key.head, known)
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
			if a.workspaceTab == sectionGraph {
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

func (a *app) notPushedMark(hash string, selected func() bool) {
	ui.Show(liveBool(func() bool { return a.notPushed(hash) }), func() {
		ui.Icon(arrowUpIcon).Label(tr("Not pushed yet")).Tooltip(tr("Not pushed yet: no remote branch has this commit")).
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

// endGraphWorkTrace stops a highlight that has nothing left to light, as after
// a push. One chosen with nothing to light stays.
func (a *app) endGraphWorkTrace() {
	work := a.currentGraphWork()
	if !a.graphTrace.head || !graphTraceOfWork(a.graphTrace.mode) || work == nil {
		return
	}
	if len(work.traceSet(a.graphTrace.mode)) > 0 {
		a.graphTrace.empty = false
		return
	}
	if a.graphTrace.empty {
		return
	}
	if a.graphTrace.mode == graphTraceUnpushed {
		a.notifyTranslated("info", "Highlight", "Every commit of this branch is on a remote.")
	}
	a.clearGraphTrace()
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

// graphTraceText counts what is highlighted of the current branch.
func (a *app) graphTraceText() string {
	if !a.graphTrace.head {
		return ""
	}
	work := a.currentGraphWork()
	if !graphTraceOfWork(a.graphTrace.mode) || work == nil {
		return ""
	}
	switch {
	case a.graphTrace.mode == graphTraceUnpushed && !work.HasRemote:
		return tr("There is no remote branch to compare with yet.")
	case a.graphTrace.mode == graphTraceUnpushed && len(work.Unpushed) == 0:
		return tr("Every commit of this branch is on a remote.")
	case a.graphTrace.mode == graphTraceOwn && len(work.Own) == 0:
		return tr("This branch has no commits of its own.")
	case a.graphTrace.mode == graphTraceUnpushed:
		return trf("%s commits not pushed", workCount(len(work.Unpushed), work.LocalMore))
	case a.graphTrace.mode == graphTraceOwn:
		return trf("%s commits since %s", workCount(len(work.Own), work.OwnMore), work.Bases[0])
	}
	return ""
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
		work := a.currentGraphWork()
		unpushed, own := tr("Highlight unpushed commits"), tr("Highlight this branch's changes")
		if work != nil {
			unpushed = trf("Highlight unpushed commits (%s)", workCount(len(work.Unpushed), work.LocalMore))
			own = trf("Highlight this branch's changes (%s)", workCount(len(work.Own), work.OwnMore))
		}
		sub.Item(unpushed).Disabled(work == nil || len(work.Unpushed) == 0).
			Tooltip(tr("Commits of the current branch that no remote branch has")).
			OnClick(handler(func() { a.traceGraphHead(graphTraceUnpushed) }))
		item := sub.Item(own).Disabled(work == nil || len(work.Own) == 0).
			OnClick(handler(func() { a.traceGraphHead(graphTraceOwn) }))
		sub.Separator()
		jump := sub.Item(tr("Go to where this branch started")).Disabled(work == nil || work.Fork == "").
			OnClick(handler(a.goToGraphFork))
		if work != nil && len(work.Bases) > 0 {
			item.Tooltip(trf("Pushed or not, everything the current branch has that %s does not", work.Bases[0]))
			jump.Tooltip(trf("The commit of %s this branch grew from", work.Bases[0]))
		}
	})
}

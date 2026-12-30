package app

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The commit lists of History, Branches and Worktrees highlight what the branch
// they show has: its unpushed commits, or all of its own. They have no lines to
// follow, so these are the two choices of the Graph that are lists of commits.

// listTraceState is what one of the lists highlights, or nothing for the zero
// mode.
type listTraceState struct {
	mode int
	// empty says that this one had nothing to light when it was chosen.
	empty bool
	// keyed is the bar's choice as the arrow keys write it, and settled what it
	// was before.
	keyed, settled int
}

var listTraceModes = []int{graphTraceUnpushed, graphTraceOwn}

// listTrace is the highlight of a page's list, nil for a page without one.
func (a *app) listTrace(section int) *listTraceState {
	switch section {
	case sectionHistory:
		return &a.historyTrace
	case sectionBranches:
		return &a.branchTrace
	case sectionWorktrees:
		return &a.worktreeTrace
	}
	return nil
}

func (a *app) listTracing(section int) bool {
	trace := a.listTrace(section)
	return trace != nil && graphTraceOfWork(trace.mode) && !a.jjMode()
}

func (a *app) clearListTrace(section int) { *a.listTrace(section) = listTraceState{} }

// listRef is what the list of a page shows the commits of: a branch's full
// name, or a commit.
func (a *app) listRef(section int) string {
	switch section {
	case sectionBranches:
		if a.selectedRemoteRef != "" {
			return "refs/remotes/" + a.selectedRemoteRef
		}
		if a.selectedBranch < 0 || a.selectedBranch >= len(a.snapshot.Branches) {
			return ""
		}
		if branch := a.snapshot.Branches[a.selectedBranch]; !branch.DetachedHead && !branch.Head {
			return "refs/heads/" + branch.Name
		}
	case sectionWorktrees:
		if worktree, ok := a.selectedWorktreeValue(); !ok || !worktree.Current {
			return a.worktreeRef(worktree)
		}
	}
	return a.snapshot.HeadHash
}

// listWork is what the branch of a page's list has, nil until it is read.
func (a *app) listWork(section int) *graphWork {
	work, ref := a.currentGraphWork(), a.listRef(section)
	if work == nil || ref == "" || ref == a.snapshot.HeadHash {
		if ref == "" {
			return nil
		}
		return work
	}
	return a.refWorks.found[ref].work
}

// refWorksState is what branches other than the one checked out have.
type refWorksState struct {
	generation uint64
	loading    bool
	found      map[string]refWork
}

type refWork struct {
	// state is where every branch was when this was last asked for. What was
	// read before holds until the next answer, and after one that failed.
	state string
	work  *graphWork
}

// refWorksKept bounds the branches kept, each of which can have many commits.
const refWorksKept = 16

// readListWork reads what the branch of the page on show has, behind the window
// and once for as long as no branch moves. The branch checked out is read by
// readGraphWork.
func (a *app) readListWork(section int) {
	state, work := &a.refWorks, a.currentGraphWork()
	if work == nil {
		return
	}
	if state.generation != a.generation {
		*state = refWorksState{generation: a.generation}
	}
	session, ok := a.session.(repository.HeadWorkSession)
	ref := a.listRef(section)
	if !ok || state.loading || a.actionBusy || ref == "" || ref == a.snapshot.HeadHash {
		return
	}
	if state.found[ref].state == work.State {
		return
	}
	state.loading = true
	generation, ctx := a.generation, a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		found, err := session.BranchWork(ctx, ref, work.HeadWork)
		a.update(func() {
			state := &a.refWorks
			if generation != a.generation || state.generation != generation {
				return
			}
			state.loading = false
			read := refWork{work.State, state.found[ref].work}
			if err == nil {
				read.work = newGraphWork("", found)
			}
			if state.found == nil || len(state.found) >= refWorksKept {
				state.found = map[string]refWork{}
			}
			state.found[ref] = read
		})
	}()
}

// traceList highlights what mode says, in a list that has it.
func (a *app) traceList(section, mode int) {
	if section == sectionHistory {
		a.graphAparts.bases[historyCurrentBranch] = ""
	}
	work, trace := a.listWork(section), a.listTrace(section)
	trace.mode = mode
	trace.empty = work == nil || len(work.traceSet(mode)) == 0
	if trace.empty {
		return
	}
	commits, list, chosen := a.visibleCommits(), &a.commitList, a.selectedCommit
	switch section {
	case sectionBranches:
		commits, list, chosen = a.branchCommits, &a.branchCommitList, a.selectedBranchCommit
	case sectionWorktrees:
		commits, list, chosen = a.worktreeCommits.rows, &a.worktreeCommits.list, a.worktreeCommits.row
	}
	lit := work.traceSet(mode)
	first := slices.IndexFunc(commits, func(commit repository.Commit) bool { return lit[commit.Hash] })
	query := &a.historyFilter
	switch {
	case first >= 0:
		if !lit[commitHashAt(commits, chosen)] {
			list.chooseRow(first)
			list.ScrollTo(first, s.Center)
		}
	// A filter leaves them out.
	case section == sectionBranches && a.branchFilterActive():
		a.clearCommitFilter(sectionBranches)
	case section != sectionHistory:
	case query.base > 0:
		a.goToCommitsTop(sectionHistory)
	case !query.defaulted:
		query.applied, query.defaulted = repository.CommitFilter{}, true
	}
}

// settleListTrace takes a choice made with the arrow keys.
func (a *app) settleListTrace(section int) {
	if !a.listTracing(section) {
		return
	}
	trace := a.listTrace(section)
	if trace.keyed != trace.settled && trace.keyed < len(listTraceModes) {
		a.traceList(section, listTraceModes[trace.keyed])
	}
	trace.keyed = max(0, slices.Index(listTraceModes, trace.mode))
	trace.settled = trace.keyed
}

// listLit reports whether a commit keeps its color in a page's list. All do
// until it is known which to light.
func (a *app) listLit(section int, hash string) bool {
	if !a.listTracing(section) {
		return true
	}
	work := a.listWork(section)
	return work == nil || work.traceSet(a.listTrace(section).mode)[hash]
}

// listFaded greys the row of a commit that is not highlighted.
func (a *app) listFaded(section int, hash string) s.Attr {
	return restyled(func(*ui.Theme) s.Attr {
		if a.listLit(section, hash) {
			return s.Opacity(1)
		}
		return s.Opacity(graphTraceDim)
	})
}

// listTraceBar is the Graph's bar with the one row that applies to a list. The
// headers of Branches and Worktrees name the branch and what it is compared
// with, so that theirs has the choices alone.
func (a *app) listTraceBar(section int) {
	clear := float32(0) // of the divider beside the lists of the other two
	if section != sectionHistory {
		clear = 6
	}
	ui.Show(live(func() bool { return a.listTracing(section) }), func() {
		ui.Row().Style(s.MinWidth(0), s.Margin(0, clear, 0, 0), s.Gap(10), s.Align(s.Center), s.Padding(5, 4, 5, 10), cornerRadius(8),
			tintedChip(s.Palette.Accent, 0.09, 0.28)).Children(func() {
			trace := a.listTrace(section)
			choices := func() {
				graphTraceSegments(func() int { return max(0, slices.Index(listTraceModes, trace.mode)) },
					func(i int) { a.traceList(section, listTraceModes[i]) }, &trace.keyed, tr("Highlight"), tr("Unpushed"), tr("Own changes"))
			}
			top, stop := func() { a.goToListTop(section) }, func() { a.clearListTrace(section) }
			if section == sectionHistory {
				a.graphTraceRows([]int{historyCurrentBranch}, func(int) { choices() }, top, stop)
				return
			}
			choices()
			note := live(func() string { return workTraceText(trace.mode, a.listWork(section)) })
			ui.Text(note).Tooltip(note).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"),
				s.Grow(1), s.Basis(0), s.MinWidth(0))
			ui.Row().Style(s.NoShrink(true), s.Gap(2)).Children(func() {
				commitHeaderButton("Back to top", "Back to the top of the list", toTopIcon, top)
				commitHeaderButton("Stop highlighting", "Stop highlighting (Esc)", closeIcon, stop)
			})
		})
	})
}

// toTopAction is the button that a commit list scrolled far down gets, before
// all others. The highlight's bar has one of its own.
func (a *app) toTopAction(section int) headerAction {
	run := func() { a.goToListTop(section) }
	return headerAction{
		rank: 0, icon: toTopIcon, menu: menuAction("Back to top", nil, run),
		show: func() bool {
			list, above, tracing := &a.commitList, 0, false
			switch section {
			case sectionBranches:
				list = &a.branchCommitList
			case sectionWorktrees:
				list = &a.worktreeCommits.list
			default:
				above = a.commitQueryFor(section).base // the newest were let go
			}
			if section == sectionGraph {
				tracing = a.graphTracing()
			} else {
				tracing = a.listTracing(section)
			}
			return !tracing && (list.farDown || above > 0)
		},
		button: func() { commitHeaderButton("Back to top", "Back to the top of the list", toTopIcon, run) },
	}
}

func (a *app) goToListTop(section int) {
	switch section {
	case sectionBranches:
		a.branchCommitList.ScrollTo(0, s.Start)
	case sectionWorktrees:
		a.worktreeCommits.list.ScrollTo(0, s.Start)
	default:
		a.goToCommitsTop(section)
		return
	}
	redraw()
}

// toggleListTrace is the title row's button.
func (a *app) toggleListTrace(section int) {
	if a.listTracing(section) {
		a.clearListTrace(section)
		return
	}
	a.traceList(section, graphTraceUnpushed)
}

func (a *app) listHighlightAction(section, rank int) headerAction {
	on, toggle := func() bool { return a.listTracing(section) }, func() { a.toggleListTrace(section) }
	return headerAction{
		rank: rank, keep: on, on: on, icon: branchIcon,
		show: func() bool { return !a.jjMode() && a.snapshot.HeadHash != "" },
		button: func() {
			highlightButton("Highlight unpushed commits", "Commits of this branch that no remote branch has", on, toggle)
		},
		menu: menuToggle("Highlight unpushed commits", toggle),
	}
}

// listHighlightMenu holds the highlights a commit's menu offers in a list.
func (a *app) listHighlightMenu(m *ui.Menu, section int) {
	if a.jjMode() || a.snapshot.HeadHash == "" {
		return
	}
	m.Submenu(tr("Highlight"), func(sub *ui.Menu) {
		if a.listTracing(section) {
			sub.Item(tr("Stop highlighting")).OnClick(handler(func() { a.clearListTrace(section) }))
			sub.Separator()
		}
		workHighlightItems(sub, a.listWork(section), func(mode int) { a.traceList(section, mode) })
	})
}

// workHighlightItems are the menu items that light what a branch has: its unpushed commits, and all of its own.
func workHighlightItems(sub *ui.Menu, work *graphWork, trace func(mode int)) {
	unpushed, own := tr("Highlight unpushed commits"), tr("Highlight this branch's changes")
	if work != nil {
		unpushed = trf("Highlight unpushed commits (%s)", workCount(len(work.Unpushed), work.LocalMore))
		own = trf("Highlight this branch's changes (%s)", workCount(len(work.Own), work.OwnMore))
	}
	sub.Item(unpushed).Disabled(work == nil || len(work.Unpushed) == 0).
		Tooltip(tr("Commits of this branch that no remote branch has")).
		OnClick(handler(func() { trace(graphTraceUnpushed) }))
	item := sub.Item(own).Disabled(work == nil || len(work.Own) == 0).OnClick(handler(func() { trace(graphTraceOwn) }))
	if work != nil && len(work.Bases) > 0 {
		item.Tooltip(trf("Pushed or not, everything this branch has that %s does not", work.Bases[0]))
	}
}

// goToCommitsTop scrolls to the newest commit of target's list. The one chosen
// and the highlight stay as they are.
func (a *app) goToCommitsTop(target int) {
	if query := a.commitQueryFor(target); query.narrows() && query.base > 0 {
		// The newest were let go as the list was read further down.
		a.restartCommitList(target, repository.SnapshotCommitLimit)
	}
	a.commitList.ScrollTo(0, s.Start)
	redraw()
}

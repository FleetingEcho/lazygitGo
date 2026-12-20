package app

import (
	"strconv"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// wbGraphWidth is the widest the graph column is drawn beside the history; a
// repository with more lanes than fit keeps them apart and shows the first ones.
const wbGraphWidth = 260

// workbenchCommits is the history of the chosen row under its details. It is the
// repository tab's own commit row: the graph with its dots, the author's
// avatar, the subject over the hash, author and age, and the squares that show
// how much the commit changed. It is a virtualized list, so a long history
// costs only the rows on screen, and the next page is read as it nears its end.
func (a *app) workbenchCommits(w *workbenchState) {
	selectable := live(func() bool {
		k := w.mem.selected
		return k.kind == wbRepo || k.kind == wbWorktree || k.kind == wbBranch
	})
	// The first commit of a history is chosen when it is shown: for each row
	// chosen, and when its history arrives. With a diff open the diff follows, or
	// it would go on showing a commit of the row that was left.
	ui.Watch(live(func() string {
		l := w.currentLog()
		if l == nil || len(l.commits) == 0 {
			return ""
		}
		return w.mem.selected.repo + "\x00" + w.mem.selected.name + "\x00" + strconv.Itoa(int(w.mem.selected.kind))
	}), func(now, _ string) {
		if now == "" {
			return
		}
		if now != w.historyRow {
			w.historyRow, w.historyHash = now, ""
		} else if w.historyHash != "" {
			// The same row's history came back after a refresh: the commit that
			// was chosen stays chosen, and the open diff is still its own.
			for i, c := range w.currentLog().commits {
				if c.Hash == w.historyHash {
					w.logSel = i
					return
				}
			}
		}
		resume := w.resumeLog == w.mem.selected
		w.resumeLog = workbenchKey{}
		if resume && w.logSel >= 0 && w.logSel < len(w.currentLog().commits) {
			return
		}
		first := w.currentLog().commits[0]
		w.logSel = 0
		w.logList.ScrollTo(0, s.Start)
		if w.cv != nil {
			a.openWorkbenchCommit(w, first)
		}
	})
	// The commit chosen is remembered by its hash, which a refreshed history keeps.
	ui.Watch(live(func() string {
		if l := w.currentLog(); l != nil && w.logSel >= 0 && w.logSel < len(l.commits) {
			return l.commits[w.logSel].Hash
		}
		return ""
	}), func(now, _ string) {
		if now != "" {
			w.historyHash = now
		}
	})
	ui.Show(selectable, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
			wbRule()
			ui.Row().Style(s.Align(s.Center), s.Padding(10, 16, 4)).Children(func() {
				ui.Text(tr("History")).Style(s.Grow(1), s.FontWeight(s.Semibold))
				ui.Text(live(func() string {
					if l := w.currentLog(); l != nil && len(l.commits) > 0 {
						if l.done {
							return strconv.Itoa(len(l.commits))
						}
						return strconv.Itoa(len(l.commits)) + "+"
					}
					return ""
				})).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
			})
			ui.Show(live(func() bool { l := w.currentLog(); return l != nil && len(l.commits) > 0 }), func() {
				state := &w.logList
				state.Selected = &w.logSel
				state.NearEnd = 12
				state.KeepPlace = true
				state.EndReached = func(int) { a.loadMoreLog(w) }
				state.Chosen = func(row int) {
					// A refresh can drop and read the history again between two
					// looks at the selection, so the choice is noted as it is made.
					if l := w.currentLog(); l != nil && row >= 0 && row < len(l.commits) {
						w.historyHash = l.commits[row].Hash
					}
				}
				items := func() []repository.Commit {
					if l := w.currentLog(); l != nil {
						return l.commits
					}
					return nil
				}
				list := appList(state, items, func(c repository.Commit) string { return c.Hash },
					func(c repository.Commit, row ui.ListRow) { a.workbenchCommitRow(w, c, row) })
				list.Style(s.Grow(1), s.MinHeight(0))
			}, func() {
				ui.Text(live(func() string {
					if l := w.currentLog(); l != nil && l.failed {
						return tr("History could not be read")
					}
					if w.currentLog() != nil {
						w.slowLog.clear()
						return tr("No commits")
					}
					// Only a slow read says so; a quick one shows nothing.
					if !a.wbSlowReading(w, &w.slowLog, w.mem.selected, true) {
						return ""
					}
					return tr("Reading history…")
				})).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(4, 16))
			})
		})
	})
}

// workbenchCommitRow is one commit of that list, drawn as the Graph draws it:
// the lanes are painted on the row itself so they run its full height and meet
// the rows above and below.
func (a *app) workbenchCommitRow(w *workbenchState, commit repository.Commit, row ui.ListRow) {
	type rowLanes struct {
		row   *graphRow
		count int
	}
	empty := graphRow{}
	lanes := ui.NewMemo(live(func() rowLanes {
		if l := w.currentLog(); l != nil && l.layout != nil {
			if index := row.Index(); index >= 0 && index < l.layout.len() {
				return rowLanes{l.layout.row(l.commits, index), l.layout.lanes}
			}
			return rowLanes{&empty, l.layout.lanes}
		}
		return rowLanes{&empty, 1}
	}))
	window := func(count int) graphWindow { return graphWindow{limit: wbGraphWidth}.clamped(count) }
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(6, 6+scrollbarGutter(t), 6, 6)
	}))
	// The lanes' halo and fade are painted in the row's own background, so they
	// need to know whether the row is chosen or under the pointer.
	hovered := false
	element.OnHover(safeEvent(func(in bool) {
		hovered = in
		element.Repaint()
	}))
	element.Draw(func(p *ui.Painter, r ui.Rect) {
		graph := lanes.Peek()
		a.drawGraphRow(p, r, *graph.row, graph.count, ui.Untrack(row.Selected), hovered, false, p.Theme(), nil, window(graph.count))
	})
	// A click reads the commit's files and diff beside the history.
	element.OnClick(handler(func() {
		w.logList.chooseRow(row.Index())
		a.openWorkbenchCommit(w, commit)
	}))
	// A right click shows which commit the menu is about.
	element.ObserveInput(a.rightClickChooses(handler(func() { w.logList.chooseRow(row.Index()) })))
	services := currentServices()
	element.PopoverMenu(func(m *ui.Menu) {
		m.Item(tr("Show diff here")).OnClick(handler(func() { a.openWorkbenchCommit(w, commit) }))
		m.Item(tr("Open commit in the repository tab")).Disabled(a.openOverviewCommitTab == nil).OnClick(handler(func() {
			if dir, _, _, _, ok := w.detailTarget(w.mem.selected); ok && a.openOverviewCommitTab != nil {
				a.openOverviewCommitTab(dir, commit)
			}
		}))
		m.Separator()
		m.Item(tr("Copy commit hash")).OnClick(handler(func() { a.notifyCopied(services, "commit hash", commit.Hash) }))
		m.Item(tr("Copy subject")).OnClick(handler(func() { a.notifyCopied(services, "subject", commit.Subject) }))
		redraw()
	})
	ui.Watch(lanes.Get, func(_, _ rowLanes) { element.Repaint() })
	ui.Watch(row.Selected, func(_, _ bool) { element.Repaint() })
	element.Children(func() {
		// A box as wide as this row's own lanes, so the text of a one-lane
		// commit is not left far from its dot.
		ui.Box().Style(s.NoShrink(true), s.Width(func() s.Length {
			graph := lanes.Get()
			trackUI()
			return s.Px(graphRowInset(graph.row.width, graph.count, window(graph.count)))
		}))
		a.authorAvatarAt(func() string {
			if l := w.currentLog(); l != nil {
				return l.web
			}
			return ""
		}, commit, a.avatarSize)
		commitRowText(commit, row, func() {})
		a.workbenchCommitStat(w, commit, row)
	})
}

// workbenchCommitStat is the squares of a commit: a light runs along them while
// its counts are read, and they stay neutral for a commit too large to count.
func (a *app) workbenchCommitStat(w *workbenchState, commit repository.Commit, row ui.ListRow) {
	type stat struct {
		added, deleted int
		ready, skipped bool
	}
	ui.DynamicOn(live(func() stat {
		l := w.currentLog()
		if l == nil {
			return stat{}
		}
		i, ok := l.index[commit.Hash]
		if !ok || i >= len(l.commits) || l.commits[i].StatsPending {
			return stat{}
		}
		c := l.commits[i]
		return stat{c.LinesAdded, c.LinesDeleted, true, c.StatsSkipped}
	}), func(found stat) {
		size := max(float32(6), ui.Untrack(func() float32 { return ui.Current().Theme().FontSize })/2)
		switch {
		case !found.ready:
			pendingDiffStatBlocks(commit.ShortHash, size)
		case found.skipped:
			skippedDiffStatBlocks(commit.ShortHash, size)
		default:
			commitDiffStatBlocksSized(commit.ShortHash, found.added, found.deleted, size, row.Selected)
		}
	})
}

// resetHistoryView puts the history back at its top with no commit chosen. It
// runs when another repository, worktree or branch is chosen: its history is a
// different one, and the place in the last would only be a place nobody left.
func (w *workbenchState) resetHistoryView() {
	w.logSel = -1
	w.logList.ScrollTo(0, s.Start)
}

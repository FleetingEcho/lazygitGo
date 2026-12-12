package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// graphView is the Graph section: every branch's history drawn as lanes,
// newest first, beside the chosen commit's details. A filter narrows the
// lanes to its matches, which is how an older commit is found without
// scrolling the whole graph.
func (a *app) graphView() {
	ui.Watch(uiRevision().Get, func(_, _ int) {
		// The Graph opens on the branch checked out like History does, and
		// follows a checkout while it holds that default.
		a.keepCommitFilterDefault(sectionGraph)
		seen := a.graphHeadSeen
		a.selectGraphHead(a.visibleCommits())
		if seen != a.graphHeadSeen {
			redraw()
		}
	})
	ui.DynamicOn(live(func() bool { return a.graphDetailCollapsed }), func(folded bool) {
		if folded {
			a.graphListPane()
			return
		}
		a.collapsibleContentPaneSplitPercent(&a.graphListPercent, &a.workspacePaneCollapsed[sectionGraph],
			"Expand list pane", a.graphListPane, a.commitDetailPane)
	})
}

// graphFocusWidth is the room of the two buttons that fold the commit details
// and give the graph the window.
const graphFocusWidth = 2 * (paneToggleSize + 4)

func (a *app) graphListPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
		a.graphListHeader()
		a.commitSelectionBar()
		ui.Show(live(func() bool { return len(a.visibleCommits()) > 0 }), func() {
			ui.DynamicOn(live(func() string { return a.graphFilter.err }), func(err string) {
				if err != "" {
					ui.Text(err).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true)).Tooltip(err)
				}
			})
			ui.DynamicOn(live(func() bool { return a.settings.GraphRowsCompact }), func(compact bool) {
				a.commitListElement(func(commit repository.Commit, row ui.ListRow) { a.graphCommitRow(commit, row, compact) })
			})
			a.commitListFooter(sectionGraph)
		}, func() {
			a.commitEmptyView(sectionGraph)
		})
	})
}

// graphListHeader holds the title, what the graph reads and its controls.
func (a *app) graphListHeader() {
	filtered := func() bool { return a.graphFilter.narrows() }
	// The default (the branch or HEAD checked out) is not a filter the user
	// chose, so only another choice, All branches included, counts as one.
	chosen := func() bool { return !a.graphFilter.defaulted }
	userFiltered := func() bool { return chosen() && commitFilterNarrows(a.graphFilter.applied) }
	ui.Column().Style(s.Gap(6)).Children(func() {
		header := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8))
		// A narrow list drops the buttons that only tune the view, rather than
		// letting the row run past the pane's edge.
		size := header.Size()
		roomy := func() bool {
			need := commitHeaderRoomyWidth
			if userFiltered() {
				need += 32 // the button that clears the filter is one more
			}
			return a.headerHasRoom(size, need)
		}
		extra := func() float32 { // the clear-filter button is one more
			if userFiltered() {
				return 32
			}
			return 0
		}
		header.Children(func() {
			paneTitle(graphIcon, "Commit graph")
			type status struct{ filtered, loading, failed, some, room bool }
			ui.DynamicOn(live(func() status {
				return status{filtered(), a.graphFilter.loading, a.graphFilter.err != "", len(a.visibleCommits()) > 0,
					a.headerHasRoom(size, commitHeaderCountWidth+extra())}
			}), func(state status) {
				switch {
				case !state.room:
				case state.filtered && state.loading:
					ui.Spinner().Label(tr("Searching commits"))
				case state.filtered && !state.failed:
					commitCountBadge(func() (int, bool) { return len(a.visibleCommits()), a.graphFilter.more })
				case !state.filtered && state.some:
					commitCountBadge(func() (int, bool) { return len(a.visibleCommits()), a.commitsMore })
				}
			})
			ui.Spacer().Style(s.Grow(1))
			type reading struct {
				all bool
				ref string
			}
			ui.DynamicOn(live(func() reading {
				ref := a.graphFilter.applied.Branch
				switch {
				case ref == "" && chosen():
					return reading{all: true}
				case ref != "" && !userFiltered():
					return reading{ref: ref}
				}
				return reading{}
			}), func(state reading) {
				if state.all {
					ui.Badge(tr("All branches")).Style(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
				} else if state.ref != "" {
					// Following the checkout: say which ref the graph is reading.
					ui.Badge(state.ref).Tooltip(tr("The graph follows the branch or HEAD checked out"))
				}
			})
			ui.Show(live(func() bool { return a.headerHasRoom(size, commitHeaderRefreshWidth+extra()) }), a.commitRefreshButton)
			ui.Show(live(func() bool { return roomy() || a.commitSelectionMode }), a.commitSelectionModeButton)
			ui.Show(live(func() bool { return a.headerHasRoom(size, commitHeaderRoomyWidth+extra()+graphFocusWidth) }), a.graphRowStyleButton)
			commitFilterButton("Search and filter the commit graph", func() bool { return chosen() && filtered() },
				func() { a.openCommitFilter(sectionGraph) })
			ui.Show(live(userFiltered), func() {
				clearFilterButton("Clear every filter and show all commits", func() { a.clearCommitFilter(sectionGraph) })
			})
			// The row style button makes way for these two in a narrower list.
			ui.Show(live(roomy), func() {
				a.graphDetailButton()
				a.maximizeGraphButton()
			})
			paneCollapseButton(&a.workspacePaneCollapsed[sectionGraph], "Collapse list pane")
		})
		ui.DynamicOn(live(func() string {
			if userFiltered() {
				return commitFilterSummary(a.graphFilter.applied)
			}
			return ""
		}), func(summary string) {
			if summary != "" {
				ui.Row().Children(func() { ui.Badge(summary) })
			}
		})
	})
}

// graphCommitRow is one commit of the Graph. The lanes are painted on the row
// itself, so they run its full height and meet the rows above and below.
func (a *app) graphCommitRow(commit repository.Commit, row ui.ListRow, compact bool) {
	// The row's lanes follow the whole list, which grows under a kept row.
	type rowLanes struct {
		row   *graphRow
		count int
	}
	empty := graphRow{}
	lanes := ui.NewMemo(live(func() rowLanes {
		rows, count := a.graphLayoutFor(a.visibleCommits())
		if index := row.Index(); index >= 0 && index < len(rows) {
			return rowLanes{&rows[index], count}
		}
		return rowLanes{&empty, count}
	}))
	pad := float32(5)
	if compact {
		pad = 3
	}
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(pad, 6+scrollbarGutter(t), pad, 6)
	}))
	hovered := false
	element.OnHover(func(in bool) {
		hovered = in
		element.Repaint()
	})
	element.Draw(func(p *ui.Painter, r ui.Rect) {
		graph := lanes.Peek()
		drawGraphRow(p, r, *graph.row, graph.count, ui.Untrack(row.Selected), hovered, p.Theme())
	})
	ui.Watch(lanes.Get, func(_, _ rowLanes) { element.Repaint() })
	ui.Watch(row.Selected, func(_, _ bool) { element.Repaint() })
	secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
	element.Children(func() {
		// A box as wide as this row's own lanes: sizing it from the busiest row
		// would leave a single-lane commit's text marooned far right.
		ui.Box().Style(s.NoShrink(true), s.Width(func() s.Length {
			graph := lanes.Get()
			return s.Px(graphRowInset(graph.row.width, graph.count))
		}))
		a.commitSelectionCheckbox(commit)
		if compact {
			// One line: labels and subject, then who and when, at the right.
			a.commitRefBadges(commit, row.Selected)
			ui.Text(commitSubject(commit)).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip(commitSubject(commit))
			ui.Text(commit.AuthorName).Style(secondary, s.SingleLine(true), s.Width(130), s.NoShrink(true))
			return
		}
		a.authorAvatar(commit, 18)
		ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				a.commitRefBadges(commit, row.Selected)
				ui.Text(commitSubject(commit)).Style(s.SingleLine(true), s.MinWidth(0))
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text(commit.ShortHash).Style(secondary)
				ui.Text(commit.AuthorName).Style(secondary, s.SingleLine(true))
				if relTime(commit.UnixTimestamp) != "" {
					ui.Text(live(func() string { return relTime(commit.UnixTimestamp) })).Style(secondary, s.SingleLine(true))
				}
			})
		})
		a.commitDiffStatBlocks(commit)
	})
	a.commitRowInput(element, commit, row, func(m *ui.Menu, services uiServices) {
		a.commitRowMenu(m, commit, services)
	})
}

// graphRowStyleButton switches between the compact one-line rows and the roomy
// two-line ones. It is the size of its neighbours, the selection and filter
// buttons, and filled with the accent while the rows are compact.
func (a *app) graphRowStyleButton() {
	compact := func() bool { return a.settings.GraphRowsCompact }
	button := navButton("").Label(tr("Compact rows")).Checked(liveBool(compact))
	button.Tooltip(live(func() string {
		if compact() {
			return tr("Show compact one-line rows")
		}
		return tr("Show roomy rows with avatars and details")
	}))
	button.Style(s.Padding(3, 5), restyled(func(t *ui.Theme) s.Attr {
		if compact() {
			return s.Of(s.Background(t.Accent), s.BorderWidth(1), s.BorderColor(t.Accent),
				s.TextColor(t.AccentText), s.Hover(s.Background(t.AccentHover)))
		}
		return s.Hover(s.Background(t.SurfaceHover))
	}))
	button.OnClick(handler(a.toggleGraphRows))
	button.Children(func() {
		ui.Icon(diffUnifiedIcon).Style(s.FontSize(13))
	})
}

// selectGraphHead chooses the commit HEAD is on and scrolls to it, once for each
// HEAD, so a checkout shows where it landed even in a graph of every branch.
// Until the commit is among those read, nothing is marked as done.
func (a *app) selectGraphHead(commits []repository.Commit) {
	head := a.snapshot.HeadHash
	if head == "" || head == a.graphHeadSeen || a.graphFilter.loading {
		return
	}
	for index, commit := range commits {
		if commit.Hash == head {
			a.graphHeadSeen = head
			a.selectedCommit = index
			a.commitList.ScrollTo(index, s.Center)
			return
		}
	}
}

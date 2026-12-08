package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/legacy/ui"
)

// graphView is the Graph section: every branch's history drawn as lanes,
// newest first, beside the chosen commit's details. A filter narrows the
// lanes to its matches, which is how an older commit is found without
// scrolling the whole graph.
func (a *app) graphView(c *ui.Context) {
	theme := c.Theme()
	// The Graph opens on the branch checked out like History does, and
	// follows a checkout while it holds that default.
	a.keepCommitFilterDefault(sectionGraph)
	commits := a.visibleCommits()
	a.selectGraphHead(commits)
	rows, laneCount := a.graphLayoutFor(commits)
	filtered := a.graphFilter.narrows()
	// Only a filter the user shaped has a chip and a way to clear it; reading
	// every branch is the unfiltered graph.
	// The default (the branch or HEAD checked out) is not a filter the user chose,
	// so only another choice, All branches included, lights the filter button.
	chosen := !a.graphFilter.defaulted
	userFiltered := chosen && commitFilterNarrows(a.graphFilter.applied)
	filterActive := chosen && filtered
	a.collapsibleContentPaneSplitPercent(c, &a.graphListPercent, &a.workspacePaneCollapsed[sectionGraph],
		"Expand list pane", func() {
			islandCard(c, ui.Column(c).Grow(1).Gap(8).Padding(12)).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					header := ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8)
					// A narrow list drops the buttons that only tune the view, rather than
					// letting the row run past the pane's edge.
					need := commitHeaderRoomyWidth
					if userFiltered {
						need += 32 // the button that clears the filter is one more
					}
					roomy := a.headerHasRoom(c, header, need)
					header.Children(func() {
						ui.Icon(c, graphIcon).FontSize(14).TextColor(theme.Accent)
						ui.Text(c, tr("Commit graph")).Bold()
						if filtered {
							if a.graphFilter.loading {
								ui.Spinner(c).Label(tr("Searching commits"))
							} else if a.graphFilter.err == "" {
								commitCountBadge(c, len(commits), a.graphFilter.more)
							}
						} else if len(commits) > 0 {
							commitCountBadge(c, len(commits), a.commitsMore)
						}
						ui.Spacer(c).Grow(1)
						if a.graphFilter.applied.Branch == "" && chosen {
							ui.Badge(c, tr("All branches")).Background(theme.Accent).TextColor(theme.AccentText)
						} else if ref := a.graphFilter.applied.Branch; ref != "" && !userFiltered {
							// Following the checkout: say which ref the graph is reading.
							ui.Badge(c, ref).Tooltip(tr("The graph follows the branch or HEAD checked out"))
						}
						a.commitRefreshButton(c)
						if roomy || a.commitSelectionMode {
							a.commitSelectionModeButton(c)
						}
						if roomy {
							a.graphRowStyleButton(c)
						}
						commitFilterButton(c, "Search and filter the commit graph", filterActive, func() {
							a.openCommitFilter(sectionGraph)
						})
						if userFiltered {
							clearFilterButton(c, "Clear every filter and show all commits", func() {
								a.clearCommitFilter(sectionGraph)
							})
						}
						paneCollapseButton(c, &a.workspacePaneCollapsed[sectionGraph], "Collapse list pane")
					})
					if userFiltered {
						ui.Row(c).Children(func() {
							ui.Badge(c, commitFilterSummary(a.graphFilter.applied))
						})
					}
				})
				a.commitSelectionBar(c)
				if len(commits) == 0 {
					a.commitEmptyView(c, theme, sectionGraph)
					return
				}
				if a.graphFilter.err != "" {
					ui.Text(c, a.graphFilter.err).TextColor(theme.Danger).SingleLine().
						Tooltip(a.graphFilter.err)
				}
				a.commitListElement(c, commits).Grow(1).Rows(func(row ui.ListRow) {
					commit := commits[row.Index]
					rowGraph := rows[row.Index]
					services := row.Context.Services()
					rowPad := float32(5)
					if a.settings.GraphRowsCompact {
						rowPad = 3
					}
					line := ui.Row(row.Context).Gap(8).AlignItems(ui.Center).
						Padding(rowPad, 6+scrollbarGutter(theme), rowPad, 6)
					// The lanes are painted on the row itself, so they run the
					// row's full height and meet the rows above and below.
					line.Draw(func(p *ui.Painter, r ui.Rect) {
						drawGraphRow(p, r, rowGraph, laneCount, row.Selected(), line.Hovered(), theme)
					})
					line.Children(func() {
						// A Box as wide as this row's own lanes, not a Spacer: a
						// Spacer grows, and sizing the box from the busiest row
						// would leave a single-lane commit's text marooned far
						// right of the line it belongs to.
						ui.Box(row.Context).Width(graphRowInset(rowGraph.width, laneCount))
						a.commitSelectionCheckbox(row.Context, commit)
						if a.settings.GraphRowsCompact {
							// One line: labels and subject, then who and when, at the right.
							a.commitRefBadges(row.Context, theme, commit, row.Selected())
							ui.Text(row.Context, commit.Subject).SingleLine().Grow(1).MinWidth(0).Tooltip(commit.Subject)
							ui.Text(row.Context, commit.AuthorName).TextColor(secondaryRowColor(theme, row)).
								SingleLine().Width(130).Shrink(0)
							return
						}
						a.authorAvatar(row.Context, commit, 18)
						ui.Column(row.Context).Gap(1).Grow(1).Children(func() {
							ui.Row(row.Context).Gap(6).AlignItems(ui.Center).Children(func() {
								a.commitRefBadges(row.Context, theme, commit, row.Selected())
								ui.Text(row.Context, commit.Subject).SingleLine().MinWidth(0)
							})
							ui.Row(row.Context).Gap(8).Children(func() {
								ui.Text(row.Context, commit.ShortHash).TextColor(secondaryRowColor(theme, row))
								ui.Text(row.Context, commit.AuthorName).TextColor(secondaryRowColor(theme, row)).SingleLine()
								if rel := relTime(commit.UnixTimestamp); rel != "" {
									ui.Text(row.Context, rel).TextColor(secondaryRowColor(theme, row)).SingleLine()
								}
							})
						})
						a.commitDiffStatBlocks(row.Context, commit)
					})
					if a.commitSelectionMode && (line.RowClicked() || line.RowDoubleClicked()) {
						a.toggleCommitForBatch(commit)
					}
					line.ObserveInput(a.rightClickChooses(func() { a.selectedCommit = row.Index })).
						PopoverMenu(func(m *ui.Menu) {
							a.selectedCommit = row.Index
							a.commitRowMenu(m, commit, services)
						})
				})
				a.commitListFooter(c)
			})
		}, func() {
			a.commitDetailPane(c)
		})
}

// graphRowStyleButton switches between the compact one-line rows and the roomy
// two-line ones. It is the size of its neighbours, the selection and filter
// buttons, and filled with the accent while the rows are compact.
func (a *app) graphRowStyleButton(c *ui.Context) {
	theme := c.Theme()
	compact := a.settings.GraphRowsCompact
	tooltip := "Show roomy rows with avatars and details"
	if compact {
		tooltip = "Show compact one-line rows"
	}
	button := navButton(c, "").Padding(3, 5)
	clicked := button.Label(tr("Compact rows")).Tooltip(tr(tooltip)).Checked(compact).Clicked()
	button.Children(func() {
		if compact {
			ui.Icon(c, diffUnifiedIcon).FontSize(14).TextColor(theme.AccentText)
		} else {
			ui.Icon(c, diffUnifiedIcon).FontSize(13)
		}
	})
	if compact {
		fill := theme.Accent
		if button.Hovered() {
			fill = theme.AccentHover
		}
		button.Background(fill).Border(1, theme.Accent)
	} else if button.Hovered() {
		button.Background(theme.SurfaceHover)
	}
	if clicked {
		a.toggleGraphRows()
	}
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
			a.commitList.ScrollTo(index, ui.Center)
			return
		}
	}
}

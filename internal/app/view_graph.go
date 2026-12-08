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
	c := ui.Current()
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
	a.collapsibleContentPaneSplitPercent(&a.graphListPercent, &a.workspacePaneCollapsed[sectionGraph],
		"Expand list pane", func() {
			islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
				ui.Column().Style(s.Gap(6)).Children(func() {
					header := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8))
					// A narrow list drops the buttons that only tune the view, rather than
					// letting the row run past the pane's edge.
					need := commitHeaderRoomyWidth
					if userFiltered {
						need += 32 // the button that clears the filter is one more
					}
					roomy := a.headerHasRoom(header, need)
					header.Children(func() {
						ui.Icon(graphIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
						ui.Text(tr("Commit graph")).Style(s.FontWeight(s.Bold))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if filtered {
							if a.graphFilter.loading {
								ui.Spinner().Label(tr("Searching commits"))
							} else if a.graphFilter.err == "" {
								commitCountBadge(len(commits), a.graphFilter.more)
							}
						} else if len(commits) > 0 {
							commitCountBadge(len(commits), a.commitsMore)
						}
						ui.Spacer().Style(s.Grow(1))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if a.graphFilter.applied.Branch == "" && chosen {
							ui.Badge(tr("All branches")).Style(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
						} else if ref := a.graphFilter.applied.Branch; ref != "" && !userFiltered {
							// Following the checkout: say which ref the graph is reading.
							ui.Badge(ref).Tooltip(tr("The graph follows the branch or HEAD checked out"))
						}
						a.commitRefreshButton()
						if roomy || a.commitSelectionMode {
							a.commitSelectionModeButton()
						}
						if roomy {
							a.graphRowStyleButton()
						}
						commitFilterButton("Search and filter the commit graph", filterActive, func() {
							a.openCommitFilter(sectionGraph)
						})
						if userFiltered {
							clearFilterButton("Clear every filter and show all commits", func() {
								a.clearCommitFilter(sectionGraph)
							})
						}
						paneCollapseButton(&a.workspacePaneCollapsed[sectionGraph], "Collapse list pane")
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if userFiltered {
						ui.Row().Children(func() {
							ui.Badge(commitFilterSummary(a.graphFilter.applied))
						})
					}
				})
				a.commitSelectionBar()
				if len(commits) == 0 {
					a.commitEmptyView(theme, sectionGraph)
					return
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.graphFilter.err != "" {
					ui.Text(a.graphFilter.err).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true)).
						Tooltip(a.graphFilter.err)
				}
				// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
				a.commitListElement(commits).Style(s.Grow(1)).Rows(func(row ui.ListRow) {
					commit := commits[row.Index]
					rowGraph := rows[row.Index]
					services := row.Context.Services()
					rowPad := float32(5)
					if a.settings.GraphRowsCompact {
						rowPad = 3
					}
					line := ui.Row(row.Context).Style(s.Gap(8), s.Align(s.Center), s.Padding(rowPad, 6+scrollbarGutter(theme), rowPad, 6))
					// The lanes are painted on the row itself, so they run the
					// row's full height and meet the rows above and below.
					line.Draw(func(p *ui.Painter, r ui.Rect) {
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						drawGraphRow(p, r, rowGraph, laneCount, row.Selected(), line.Hovered(), theme)
					})
					line.Children(func() {
						// A Box as wide as this row's own lanes, not a Spacer: a
						// Spacer grows, and sizing the box from the busiest row
						// would leave a single-lane commit's text marooned far
						// right of the line it belongs to.
						// TODO(mygo 1.0): .Width(graphRowInset(rowGraph.width, laneCount)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box(row.Context).Style(s.Width(graphRowInset(rowGraph.width, laneCount)))
						a.commitSelectionCheckbox(row.Context, commit)
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if a.settings.GraphRowsCompact {
							// One line: labels and subject, then who and when, at the right.
							a.commitRefBadges(row.Context, theme, commit, row.Selected())
							ui.Text(row.Context, commit.Subject).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip(commit.Subject)
							ui.Text(row.Context, commit.AuthorName).Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true), s.Width(130), s.NoShrink(true))
							return
						}
						a.authorAvatar(row.Context, commit, 18)
						ui.Column(row.Context).Style(s.Gap(1), s.Grow(1)).Children(func() {
							ui.Row(row.Context).Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								a.commitRefBadges(row.Context, theme, commit, row.Selected())
								ui.Text(row.Context, commit.Subject).Style(s.SingleLine(true), s.MinWidth(0))
							})
							ui.Row(row.Context).Style(s.Gap(8)).Children(func() {
								ui.Text(row.Context, commit.ShortHash).Style(s.TextColor(secondaryRowColor(theme, row)))
								ui.Text(row.Context, commit.AuthorName).Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true))
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if rel := relTime(commit.UnixTimestamp); rel != "" {
									ui.Text(row.Context, rel).Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true))
								}
							})
						})
						a.commitDiffStatBlocks(row.Context, commit)
					})
					// TODO(mygo 1.0): RowClicked() is gone: use the collection's OnActivate or a row's OnClick
					// TODO(mygo 1.0): RowDoubleClicked is gone: the collection's .OnActivate(func(item T) { … }) runs on a double click and on Enter
					if a.commitSelectionMode && (line.RowClicked() || line.RowDoubleClicked()) {
						a.toggleCommitForBatch(commit)
					}
					line.ObserveInput(a.rightClickChooses(func() { a.selectedCommit = row.Index })).
						PopoverMenu(func(m *ui.Menu) {
							a.selectedCommit = row.Index
							a.commitRowMenu(m, commit, services)
						})
				})
				a.commitListFooter()
			})
		}, func() {
			a.commitDetailPane()
		})
}

// graphRowStyleButton switches between the compact one-line rows and the roomy
// two-line ones. It is the size of its neighbours, the selection and filter
// buttons, and filled with the accent while the rows are compact.
func (a *app) graphRowStyleButton() {
	compact := a.settings.GraphRowsCompact
	tooltip := "Show roomy rows with avatars and details"
	if compact {
		tooltip = "Show compact one-line rows"
	}
	button := navButton("").Style(s.Padding(3, 5))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr("Compact rows")).Tooltip(tr(tooltip)).Checked(compact).Clicked()
	button.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if compact {
			ui.Icon(diffUnifiedIcon).Style(s.FontSize(14), s.TextColor(s.Palette.AccentText))
		} else {
			ui.Icon(diffUnifiedIcon).Style(s.FontSize(13))
		}
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if compact {
		fill := s.Palette.Accent
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if button.Hovered() {
			fill = s.Palette.AccentHover
		}
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(fill).Border(1, s.Palette.Accent)
	} else if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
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
			a.commitList.ScrollTo(index, s.Center)
			return
		}
	}
}

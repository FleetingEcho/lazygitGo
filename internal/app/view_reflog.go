package app

import (
	"strings"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) visibleReflog() []int {
	rows := filteredCached(&a.reflogVisibleCache, a.snapshotSeq, len(a.snapshot.Reflog), a.reflogFilter, func(source int) string {
		entry := a.snapshot.Reflog[source]
		return strings.Join([]string{entry.Subject, entry.Hash, entry.ShortHash,
			entry.AuthorName, entry.AuthorEmail}, "\x00")
	})
	return a.filterReflogRows(rows, a.reflogFilter)
}

func (a *app) selectReflogRow(row int) {
	selectFilteredRow(a.visibleReflog(), row, &a.selectedReflogRow, &a.selectedReflog)
}

func (a *app) syncReflogRow() {
	syncFilteredRow(a.visibleReflog(), &a.selectedReflogRow, &a.selectedReflog)
}

func (a *app) reflogRowMenu(m *ui.Menu, entry repository.Commit, services ui.Services) {
	if m.Item(tr("Copy commit hash")).Chosen() {
		a.notifyCopied(services, "commit hash", entry.Hash)
	}
	m.Separator()
	if m.Item(tr("Show in History")).Disabled(!a.sectionVisible(sectionHistory)).Chosen() {
		a.showCommitInSection(sectionHistory, entry.Hash)
	}
	if m.Item(tr("Show in Graph")).Disabled(!a.sectionVisible(sectionGraph)).Chosen() {
		a.showCommitInSection(sectionGraph, entry.Hash)
	}
	m.Separator()
	if m.Item(tr("Checkout commit (detached)")).Disabled(a.actionBusy).Chosen() {
		a.confirmCheckoutCommit(entry)
	}
	if m.Item(tr("Create a branch here")).Disabled(a.actionBusy).Chosen() {
		a.openCommitBranchForm(entry)
	}
	if m.Item(tr("Create a tag here")).Disabled(a.actionBusy).Chosen() {
		a.openCommitTagForm(entry)
	}
	m.Separator()
	if m.Item(tr("Cherry-pick onto current branch")).Disabled(a.actionBusy).Chosen() {
		a.confirmCommitActionFor(entry, false)
	}
	if m.Item(tr("Revert commit")).Disabled(a.actionBusy).Chosen() {
		a.confirmCommitActionFor(entry, true)
	}
	m.Separator()
	if m.Item(tr("Soft reset here")).Disabled(a.actionBusy).Chosen() {
		a.confirmResetCommit(entry, repository.ResetSoft)
	}
	if m.Item(tr("Mixed reset here")).Disabled(a.actionBusy).Chosen() {
		a.confirmResetCommit(entry, repository.ResetMixed)
	}
	if m.Item(tr("Hard reset here")).Disabled(a.actionBusy).Chosen() {
		a.confirmResetCommit(entry, repository.ResetHard)
	}
}

func (a *app) reflogActionIcons(c *ui.Context, entry repository.Commit) {
	button := func(label, tooltip string, icon *ui.SVG, needsSession bool, run func()) {
		disabled := a.actionBusy
		if needsSession {
			disabled = disabled || a.session == nil
		}
		control := navButtonBase(c).Padding(3).Label(tr(label)).Tooltip(tr(tooltip)).
			Disabled(disabled)
		control.Children(func() { ui.Icon(c, icon).FontSize(14) })
		if control.Clicked() {
			run()
		}
	}
	button("Checkout reflog commit", "Check out this commit in detached HEAD mode", historyIcon, true, func() {
		a.confirmCheckoutCommit(entry)
	})
	button("Create branch from reflog", "Create and check out a branch at this commit", branchIcon, true, func() {
		a.openCommitBranchForm(entry)
	})
	button("Mixed reset to reflog commit", "Move the current branch here and keep changes unstaged", softResetIcon, true, func() {
		a.confirmResetCommit(entry, repository.ResetMixed)
	})
}

// requestMoreReflog appends Git's next page after the last entry already
// loaded. The token keeps a slow read from crossing a snapshot replacement.
func (a *app) requestMoreReflog() {
	if a.session == nil || a.reflogLoading || !a.reflogMore {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	a.reflogToken++
	token := a.reflogToken
	a.reflogLoading = true
	a.reflogError = ""
	skip := len(a.snapshot.Reflog)
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		entries, err := requireReflogSession(session).Reflog(ctx, repository.SnapshotCommitLimit, skip)
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation || token != a.reflogToken {
				return false
			}
			a.reflogLoading = false
			if err != nil {
				a.reflogError = safeError(err)
				return a.workspaceTab == sectionReflog
			}
			a.reflogMore = len(entries) == repository.SnapshotCommitLimit
			a.snapshot.Reflog = append(a.snapshot.Reflog, entries...)
			return a.workspaceTab == sectionReflog
		})
	}()
}

// reflogListFooter reports the next page without replacing the readable list
// or moving its selection. Retry repeats the page that failed.
func (a *app) reflogListFooter(c *ui.Context) {
	theme := c.Theme()
	switch {
	case a.reflogLoading:
		ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Spinner(c).Label(tr("Loading older reflog entries"))
			ui.Text(c, tr("Loading older reflog entries…")).TextColor(theme.TextMuted).
				FontSize(theme.FontSize - 1)
		})
	case a.reflogError != "":
		ui.Column(c).Gap(2).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("Could not load older reflog entries.")).TextColor(theme.Danger).
					FontSize(theme.FontSize - 1).Grow(1)
				if navButton(c, tr("Retry")).Clicked() {
					a.requestMoreReflog()
				}
			})
			ui.Text(c, a.reflogError).TextColor(theme.TextMuted).
				FontSize(theme.FontSize - 2).SingleLine().Tooltip(a.reflogError)
		})
	}
}

func (a *app) reflogView(c *ui.Context) {
	theme := c.Theme()
	a.collapsibleContentPaneSplit(c, &a.filePaneWidth, &a.workspacePaneCollapsed[sectionReflog],
		"Expand list pane", func() {
			islandCard(c, ui.Column(c).Grow(1).Gap(8).Padding(12)).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					paneTitle(c, reflogIcon, "Recent reference movements")
					ui.Spacer(c).Grow(1)
					listRefreshButton(c, a.repositoryRefresh("Refresh reflog", "Read the reflog again (F5)"))
					filtered := a.reflogFilterApplied.active()
					commitFilterButton(c, "Filter reflog by operation, text, author, hash and time", filtered, a.openReflogFilter)
					paneCollapseButton(c, &a.workspacePaneCollapsed[sectionReflog], "Collapse list pane")
				})
				if len(a.snapshot.Reflog) == 0 {
					ui.Column(c).Grow(1).Center().Children(func() {
						ui.Text(c, tr("No reflog entries")).TextColor(theme.TextMuted)
					})
					return
				}
				if a.reflogFilterApplied.active() {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Badge(c, a.reflogFilterApplied.summary())
					})
					// The filter reads the whole reflog, not only the page loaded so
					// far, so the rest is fetched while it is in force.
					if a.reflogMore && !a.reflogLoading && a.reflogError == "" {
						a.requestMoreReflog()
					}
				}
				visible := a.visibleReflog()
				listSearchFieldTip(c, &a.sectionSearch[sectionReflog], &a.reflogFilter,
					"Search reflog", "Filter by operation, hash, or author",
					a.reflogCountTooltip(len(a.snapshot.Reflog)),
					len(visible), len(a.snapshot.Reflog), func() { a.selectReflogRow(0) })
				visible = a.visibleReflog()
				if len(visible) == 0 {
					listSearchEmpty(c, "No reflog entries match this search")
					return
				}
				// Every entry is two lines tall, with a gap between entries: a long
				// message ends in an ellipsis, and the whole of it shows on hover.
				list := a.keyboardList(c, &a.reflogList, len(visible)).Grow(1).Gap(4).Rows(func(row ui.ListRow) {
					entry, _ := sourceRow(visible, a.snapshot.Reflog, row.Index)
					services := row.Context.Services()
					ui.Column(row.Context).Gap(2).MinWidth(0).
						Padding(7, 8+scrollbarGutter(theme), 7, 8).Children(func() {
						ui.Text(row.Context, entry.Subject).SingleLine().Ellipsis("…").MinWidth(0).Tooltip(entry.Subject)
						ui.Row(row.Context).Gap(8).Children(func() {
							ui.Text(row.Context, entry.ShortHash).TextColor(secondaryRowColor(theme, row))
							if rel := relTime(entry.UnixTimestamp); rel != "" {
								ui.Text(row.Context, rel).TextColor(secondaryRowColor(theme, row))
							}
						})
					}).ObserveInput(a.rightClickChooses(func() {
						if a.selectedReflogRow != row.Index {
							a.selectReflogRow(row.Index)
						}
					})).PopoverMenu(func(m *ui.Menu) { a.reflogRowMenu(m, entry, services) })
				})
				if a.keyboardListChanged(&a.reflogList, list) {
					a.selectReflogRow(a.selectedReflogRow)
				}
				normalizeFilteredRow(visible, &a.selectedReflogRow, &a.selectedReflog)
				a.reflogListFooter(c)
			})
		}, func() {
			if a.selectedReflog < 0 || a.selectedReflog >= len(a.snapshot.Reflog) {
				a.commitDetailCard(c, nil, "Select a reflog entry", nil)
				return
			}
			entry := a.snapshot.Reflog[a.selectedReflog]
			a.commitDetailCard(c, &entry, "Select a reflog entry", func(c *ui.Context, entry repository.Commit) {
				a.reflogActionIcons(c, entry)
			})
		})
}

// reflogCountTooltip explains the reflog's count: how far the list has loaded,
// and how to reach older entries.
func (a *app) reflogCountTooltip(loaded int) string {
	if a.reflogMore {
		return trf("%d reflog entries loaded so far. Scroll down to load more, or use the filter to search by operation, hash or author.", loaded)
	}
	return trf("%d reflog entries shown. This is the whole reflog.", loaded)
}

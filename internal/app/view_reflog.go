package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *app) reflogRowMenu(m *ui.Menu, entry repository.Commit, services ui.Services) {
	m.Item(tr("Copy commit hash")).OnClick(func() {
		a.notifyCopied(services, "commit hash", entry.Hash)
	})
	m.Separator()
	m.Item(tr("Show in History")).Disabled(!a.sectionVisible(sectionHistory)).OnClick(func() {
		a.showCommitInSection(sectionHistory, entry.Hash)
	})
	m.Item(tr("Show in Graph")).Disabled(!a.sectionVisible(sectionGraph)).OnClick(func() {
		a.showCommitInSection(sectionGraph, entry.Hash)
	})
	m.Separator()
	m.Item(tr("Checkout commit (detached)")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmCheckoutCommit(entry)
	})
	m.Item(tr("Create a branch here")).Disabled(a.actionBusy).OnClick(func() {
		a.openCommitBranchForm(entry)
	})
	m.Item(tr("Create a tag here")).Disabled(a.actionBusy).OnClick(func() {
		a.openCommitTagForm(entry)
	})
	m.Separator()
	m.Item(tr("Cherry-pick onto current branch")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmCommitActionFor(entry, false)
	})
	m.Item(tr("Revert commit")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmCommitActionFor(entry, true)
	})
	m.Separator()
	m.Item(tr("Soft reset here")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmResetCommit(entry, repository.ResetSoft)
	})
	m.Item(tr("Mixed reset here")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmResetCommit(entry, repository.ResetMixed)
	})
	m.Item(tr("Hard reset here")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmResetCommit(entry, repository.ResetHard)
	})
}

func (a *app) reflogActionIcons(entry repository.Commit) {
	button := func(label, tooltip string, icon *ui.SVG, needsSession bool, run func()) {
		disabled := a.actionBusy
		if needsSession {
			disabled = disabled || a.session == nil
		}
		control := navButtonBase().Style(s.Padding(3)).Label(tr(label)).Tooltip(tr(tooltip)).
			Disabled(disabled)
		control.Children(func() { ui.Icon(icon).Style(s.FontSize(14)) })
		control.OnClick(func() {
			run()
		})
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
func (a *app) reflogListFooter() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case a.reflogLoading:
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Spinner().Label(tr("Loading older reflog entries"))
			ui.Text(tr("Loading older reflog entries…")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		})
	case a.reflogError != "":
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(tr("Could not load older reflog entries.")).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1), s.Grow(1))
				navButton(tr("Retry")).OnClick(func() {
					a.requestMoreReflog()
				})
			})
			ui.Text(a.reflogError).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.SingleLine(true)).Tooltip(a.reflogError)
		})
	}
}

func (a *app) reflogView() {
	c := ui.Current()
	theme := c.Theme()
	a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionReflog],
		"Expand list pane", func() {
			islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					paneTitle(reflogIcon, "Recent reference movements")
					ui.Spacer().Style(s.Grow(1))
					listRefreshButton(a.repositoryRefresh("Refresh reflog", "Read the reflog again (F5)"))
					filtered := a.reflogFilterApplied.active()
					commitFilterButton("Filter reflog by operation, text, author, hash and time", filtered, a.openReflogFilter)
					paneCollapseButton(&a.workspacePaneCollapsed[sectionReflog], "Collapse list pane")
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(a.snapshot.Reflog) == 0 {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(tr("No reflog entries")).Style(s.TextColor(s.Palette.TextMuted))
					})
					return
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.reflogFilterApplied.active() {
					ui.Row().Style(s.Align(s.Center)).Children(func() {
						ui.Badge(a.reflogFilterApplied.summary())
					})
					// The filter reads the whole reflog, not only the page loaded so
					// far, so the rest is fetched while it is in force.
					if a.reflogMore && !a.reflogLoading && a.reflogError == "" {
						a.requestMoreReflog()
					}
				}
				visible := a.visibleReflog()
				listSearchFieldTip(&a.sectionSearch[sectionReflog], &a.reflogFilter,
					"Search reflog", "Filter by operation, hash, or author",
					a.reflogCountTooltip(len(a.snapshot.Reflog)),
					len(visible), len(a.snapshot.Reflog), func() { a.selectReflogRow(0) })
				visible = a.visibleReflog()
				if len(visible) == 0 {
					listSearchEmpty("No reflog entries match this search")
					return
				}
				// Every entry is two lines tall, with a gap between entries: a long
				// message ends in an ellipsis, and the whole of it shows on hover.
				// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
				list := a.keyboardList(&a.reflogList, len(visible)).Style(s.Grow(1), s.Gap(4)).Rows(func(row ui.ListRow) {
					entry, _ := sourceRow(visible, a.snapshot.Reflog, row.Index)
					services := row.Context.Services()
					ui.Column(row.Context).Style(s.Gap(2), s.MinWidth(0), s.Padding(7, 8+scrollbarGutter(theme), 7, 8)).Children(func() {
						ui.Text(row.Context, entry.Subject).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(entry.Subject)
						ui.Row(row.Context).Style(s.Gap(8)).Children(func() {
							ui.Text(row.Context, entry.ShortHash).Style(s.TextColor(secondaryRowColor(theme, row)))
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if rel := relTime(entry.UnixTimestamp); rel != "" {
								ui.Text(row.Context, rel).Style(s.TextColor(secondaryRowColor(theme, row)))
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
				a.reflogListFooter()
			})
		}, func() {
			if a.selectedReflog < 0 || a.selectedReflog >= len(a.snapshot.Reflog) {
				a.commitDetailCard(nil, "Select a reflog entry", nil)
				return
			}
			entry := a.snapshot.Reflog[a.selectedReflog]
			a.commitDetailCard(&entry, "Select a reflog entry", func(entry repository.Commit) {
				a.reflogActionIcons(entry)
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

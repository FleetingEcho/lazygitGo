package app

import (
	s "github.com/egoist/mygo/style"
	"strings"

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

func (a *app) reflogRowMenu(m *ui.Menu, entry repository.Commit, services uiServices) {
	m.Item(tr("Copy commit hash")).OnClick(handler(func() {
		a.notifyCopied(services, "commit hash", entry.Hash)
	}))
	m.Separator()
	m.Item(tr("Show in History")).Disabled(!a.sectionVisible(sectionHistory)).OnClick(handler(func() {
		a.showCommitInSection(sectionHistory, entry.Hash)
	}))
	m.Item(tr("Show in Graph")).Disabled(!a.sectionVisible(sectionGraph)).OnClick(handler(func() {
		a.showCommitInSection(sectionGraph, entry.Hash)
	}))
	m.Separator()
	m.Item(tr("Checkout commit (detached)")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmCheckoutCommit(entry)
	}))
	m.Item(tr("Create a branch here")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.openCommitBranchForm(entry)
	}))
	m.Item(tr("Create a tag here")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.openCommitTagForm(entry)
	}))
	m.Separator()
	m.Item(tr("Cherry-pick onto current branch")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmCommitActionFor(entry, false)
	}))
	m.Item(tr("Revert commit")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmCommitActionFor(entry, true)
	}))
	m.Separator()
	m.Item(tr("Soft reset here")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmResetCommit(entry, repository.ResetSoft)
	}))
	m.Item(tr("Mixed reset here")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmResetCommit(entry, repository.ResetMixed)
	}))
	m.Item(tr("Hard reset here")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmResetCommit(entry, repository.ResetHard)
	}))
}

func (a *app) reflogActionIcons(entry repository.Commit) {
	button := func(label, tooltip string, icon *ui.SVG, run func()) {
		control := navButtonBase().Style(s.Padding(3)).Label(tr(label)).Tooltip(tr(tooltip)).
			Disabled(liveBool(func() bool { return a.actionBusy || a.session == nil }))
		control.Children(func() { ui.Icon(icon).Style(s.FontSize(14)) })
		control.OnClick(handler(run))
	}
	button("Checkout reflog commit", "Check out this commit in detached HEAD mode", historyIcon, func() {
		a.confirmCheckoutCommit(entry)
	})
	button("Create branch from reflog", "Create and check out a branch at this commit", branchIcon, func() {
		a.openCommitBranchForm(entry)
	})
	button("Mixed reset to reflog commit", "Move the current branch here and keep changes unstaged", softResetIcon, func() {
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
	type state struct {
		loading bool
		err     string
	}
	ui.DynamicOn(live(func() state { return state{a.reflogLoading, a.reflogError} }), func(now state) {
		switch {
		case now.loading:
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Spinner().Label(tr("Loading older reflog entries"))
				ui.Text(tr("Loading older reflog entries…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
		case now.err != "":
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(tr("Could not load older reflog entries.")).
						Style(s.TextColor(s.Palette.Danger), smallText(1), s.Grow(1))
					navButton(tr("Retry")).OnClick(handler(a.requestMoreReflog))
				})
				ui.Text(now.err).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true)).Tooltip(now.err)
			})
		}
	})
}

func (a *app) reflogView() {
	chosen := func() (repository.Commit, bool) {
		if a.selectedReflog < 0 || a.selectedReflog >= len(a.snapshot.Reflog) {
			return repository.Commit{}, false
		}
		return a.snapshot.Reflog[a.selectedReflog], true
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionReflog],
			"Expand list pane", a.reflogListPane, func() {
				a.commitDetailCard(chosen, "Select a reflog entry", a.reflogActionIcons)
			})
	})
}

// reflogItem is one listed record with the identity that survives records being
// prepended.
type reflogItem struct {
	entry repository.Commit
	id    reflogItemIdentity
}

func (a *app) reflogListPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			paneTitle(reflogIcon, "Recent reference movements")
			ui.Spacer()
			listRefreshButton(a.repositoryRefresh("Refresh reflog", "Read the reflog again (F5)"))
			commitFilterButton("Filter reflog by operation, text, author, hash and time",
				func() bool { return a.reflogFilterApplied.active() }, a.openReflogFilter)
			paneCollapseButton(&a.workspacePaneCollapsed[sectionReflog], "Collapse list pane")
		})
		ui.Show(live(func() bool { return len(a.snapshot.Reflog) == 0 }), func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr("No reflog entries")).Style(s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			ui.DynamicOn(live(func() string {
				if !a.reflogFilterApplied.active() {
					return ""
				}
				return a.reflogFilterApplied.summary()
			}), func(summary string) {
				if summary != "" {
					ui.Row().Style(s.Align(s.Center)).Children(func() { ui.Badge(summary) })
				}
			})
			ui.Watch(uiRevision().Get, func(_, _ int) {
				// The filter reads the whole reflog, not only the page loaded so
				// far, so the rest is fetched while it is in force.
				if a.reflogFilterApplied.active() && a.reflogMore && !a.reflogLoading && a.reflogError == "" {
					a.requestMoreReflog()
					redraw()
				}
				row, source := a.selectedReflogRow, a.selectedReflog
				normalizeFilteredRow(a.visibleReflog(), &a.selectedReflogRow, &a.selectedReflog)
				if row != a.selectedReflogRow || source != a.selectedReflog {
					redraw()
				}
			})
			listSearchFieldTip(&a.sectionSearch[sectionReflog], &a.reflogFilter,
				"Search reflog", "Filter by operation, hash, or author",
				func() string { return a.reflogCountTooltip(len(a.snapshot.Reflog)) },
				func() (int, int) { return len(a.visibleReflog()), len(a.snapshot.Reflog) },
				func() { a.selectReflogRow(0) })
			ui.Show(live(func() bool { return len(a.visibleReflog()) == 0 }), func() {
				listSearchEmpty("No reflog entries match this search")
			}, func() {
				a.reflogList.Chosen = a.selectReflogRow
				// Every entry is two lines tall, with a gap between entries: a long
				// message ends in an ellipsis, and the whole of it shows on hover.
				list := a.keyboardList(&a.reflogList, func() []reflogItem {
					rows := a.visibleReflog()
					items := make([]reflogItem, 0, len(rows))
					for _, source := range rows {
						items = append(items, reflogItem{a.snapshot.Reflog[source], reflogRowIdentity(a.snapshot.Reflog, source)})
					}
					return items
				}, func(item reflogItem) reflogItemIdentity { return item.id }, a.reflogListRow)
				list.Style(s.Grow(1), s.MinHeight(0), s.Gap(4))
			})
			a.reflogListFooter()
		})
	})
}

func (a *app) reflogListRow(item reflogItem, row ui.ListRow) {
	entry := item.entry
	services := currentServices()
	choose := func() {
		if a.selectedReflogRow != row.Index() {
			a.selectReflogRow(row.Index())
		}
	}
	element := ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.MinWidth(0), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(7, 8+scrollbarGutter(t), 7, 8)
	}))
	element.Children(func() {
		ui.Text(entry.Subject).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(entry.Subject)
		secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Text(entry.ShortHash).Style(secondary)
			if entry.UnixTimestamp != 0 {
				ui.Text(live(func() string { return relTime(entry.UnixTimestamp) })).Style(secondary)
			}
		})
	})
	element.ObserveInput(a.rightClickChooses(handler(choose)))
	row.Element().PopoverMenu(func(m *ui.Menu) {
		a.reflogRowMenu(m, entry, services)
		redraw()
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

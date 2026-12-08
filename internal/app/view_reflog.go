package app

import (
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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_reflog.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_reflog.go
}

func (a *app) reflogView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_reflog.go
}

// reflogCountTooltip explains the reflog's count: how far the list has loaded,
// and how to reach older entries.
func (a *app) reflogCountTooltip(loaded int) string {
	if a.reflogMore {
		return trf("%d reflog entries loaded so far. Scroll down to load more, or use the filter to search by operation, hash or author.", loaded)
	}
	return trf("%d reflog entries shown. This is the whole reflog.", loaded)
}

package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Branches page lists the local branches and the remote-tracking branches
// in two groups, each with a heading that folds it, one above the other with a
// divider to drag between them. The remote ones come from the refs Git already
// holds, so they show without a fetch. A repository can have thousands of
// them: the lists are worked out once per snapshot, search, filter and fold,
// and each draws only the rows in view.

// remoteBranchEntry is one remote-tracking branch with the remote it is on.
type remoteBranchEntry struct {
	remote repository.Remote
	branch repository.RemoteBranch
}

// ref is the name Git shows it by, as origin/main.
func (e remoteBranchEntry) ref() string { return e.remote.Name + "/" + e.branch.Name }

// branchGroups keeps the rows of both lists until the snapshot, the search or
// the filter changes them.
type branchGroups struct {
	valid       bool
	seq         uint64
	search      string
	version     int
	locals      []int // indices into the snapshot's branches
	remotes     []remoteBranchEntry
	remoteTotal int
}

// branchLists are the branches both lists show now.
func (a *app) branchLists() *branchGroups {
	cache := &a.branchGroupsCache
	if cache.valid && cache.seq == a.snapshotSeq && cache.search == a.branchSearch && cache.version == a.branchRowsVersion {
		return cache
	}
	cache.valid, cache.seq, cache.search, cache.version = true, a.snapshotSeq, a.branchSearch, a.branchRowsVersion
	filter := a.branchListFilterApplied
	cache.locals = cache.locals[:0]
	for _, source := range a.visibleBranches() {
		if !filter.active() || filter.matchesLocal(a.snapshot.Branches[source], a.branchTips) {
			cache.locals = append(cache.locals, source)
		}
	}
	query := strings.ToLower(strings.TrimSpace(a.branchSearch))
	cache.remotes = cache.remotes[:0]
	cache.remoteTotal = 0
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			if branch.Name == "HEAD" {
				continue
			}
			cache.remoteTotal++
			entry := remoteBranchEntry{remote: remote, branch: branch}
			if (query == "" || strings.Contains(strings.ToLower(entry.ref()), query)) &&
				(!filter.active() || filter.matchesRemote(entry, a.branchTips)) {
				cache.remotes = append(cache.remotes, entry)
			}
		}
	}
	a.sortBranchGroups(cache)
	return cache
}

// branchAt is the local branch on row of the local list.
func (a *app) branchAt(row int) (repository.Branch, bool) {
	locals := a.branchLists().locals
	if row < 0 || row >= len(locals) || locals[row] >= len(a.snapshot.Branches) {
		return repository.Branch{}, false
	}
	return a.snapshot.Branches[locals[row]], true
}

// branchRemoteAt is the remote branch on row of the remote list.
func (a *app) branchRemoteAt(row int) (remoteBranchEntry, bool) {
	remotes := a.branchLists().remotes
	if row < 0 || row >= len(remotes) {
		return remoteBranchEntry{}, false
	}
	return remotes[row], true
}

// chosenTrackingBranch is the remote branch chosen, if one is. Folded away or
// filtered out, it is still the one the page is about.
func (a *app) chosenTrackingBranch() (remoteBranchEntry, bool) {
	if a.selectedRemoteRef == "" {
		return remoteBranchEntry{}, false
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			if entry := (remoteBranchEntry{remote: remote, branch: branch}); entry.ref() == a.selectedRemoteRef {
				return entry, true
			}
		}
	}
	return remoteBranchEntry{}, false
}

// selectBranchRow chooses the local branch on row, and drops a remote choice.
func (a *app) selectBranchRow(row int) {
	a.selectedBranchRow, a.selectedBranch, a.selectedRemoteRef, a.branchRemoteSel = -1, -1, "", -1
	locals := a.branchLists().locals
	if row >= 0 && row < len(locals) {
		a.selectedBranchRow, a.selectedBranch = row, locals[row]
	}
}

// rightClickChooses makes the row a right-click lands on the chosen one before
// its menu opens, so the highlight and the menu never name different branches.
// The list alone leaves its choice where it was on a right-click.
func (a *app) rightClickChooses(choose func()) func(ui.InputEvent) {
	return func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown && ev.Button == 1 {
			choose()
		}
	}
}

// chooseLocalBranchRow chooses the local branch on row, as a click on it does.
func (a *app) chooseLocalBranchRow(row int) {
	if a.selectedBranchRow == row && a.selectedRemoteRef == "" {
		return
	}
	a.selectBranchRow(row)
	a.resetBranchCommits()
	a.showRenameForm = false
}

// chooseRemoteBranchRow chooses the remote branch on row, as a click on it does.
func (a *app) chooseRemoteBranchRow(row int) {
	if a.branchRemoteSel == row && a.selectedRemoteRef != "" {
		return
	}
	a.selectBranchRemoteRow(row)
	a.resetBranchCommits()
	a.showRenameForm = false
}

// selectBranchRemoteRow chooses the remote branch on row, and drops a local one.
func (a *app) selectBranchRemoteRow(row int) {
	entry, ok := a.branchRemoteAt(row)
	if !ok {
		return
	}
	a.selectedBranchRow, a.selectedBranch, a.branchRemoteSel = -1, -1, row
	a.selectedRemoteRef = entry.ref()
}

// syncBranchRow keeps the chosen branch chosen through a refresh, a search or
// a filter, finding its row again. A branch the lists no longer show keeps the
// page until another is chosen; one that is gone for good gives way to the
// first branch.
func (a *app) syncBranchRow() {
	lists := a.branchLists()
	if a.selectedRemoteRef != "" {
		for row, entry := range lists.remotes {
			if entry.ref() == a.selectedRemoteRef {
				a.selectedBranchRow, a.selectedBranch, a.branchRemoteSel = -1, -1, row
				return
			}
		}
		if _, ok := a.chosenTrackingBranch(); ok {
			a.selectedBranchRow, a.branchRemoteSel = -1, -1
			return
		}
		a.selectedRemoteRef = ""
	} else if a.selectedBranch >= 0 {
		for row, source := range lists.locals {
			if source == a.selectedBranch {
				a.selectedBranchRow, a.branchRemoteSel = row, -1
				return
			}
		}
		if a.selectedBranch < len(a.snapshot.Branches) && a.branchListFilterApplied.active() {
			a.selectedBranchRow, a.branchRemoteSel = -1, -1
			return
		}
	}
	switch {
	case len(lists.locals) > 0:
		a.selectBranchRow(0)
	case len(lists.remotes) > 0:
		a.selectBranchRemoteRow(0)
	default:
		a.selectBranchRow(-1)
	}
}

// toggleBranchGroup folds or unfolds the local (0) or remote (1) group.
func (a *app) toggleBranchGroup(group int) {
	a.branchGroupCollapsed[group] = !a.branchGroupCollapsed[group]
}

// navigateBranchSearch moves between the search's matches, local ones then
// remote ones.
func (a *app) navigateBranchSearch(direction int) {
	if strings.TrimSpace(a.branchSearch) == "" {
		return
	}
	lists := a.branchLists()
	total := len(lists.locals) + len(lists.remotes)
	position := -1
	switch {
	case a.selectedBranchRow >= 0:
		position = a.selectedBranchRow
	case a.branchRemoteSel >= 0:
		position = len(lists.locals) + a.branchRemoteSel
	}
	next, ok := wrappedSearchRow(position, total, direction)
	if !ok {
		return
	}
	if next < len(lists.locals) {
		a.selectBranchRow(next)
		a.branchList.ScrollIntoView(next)
	} else {
		a.selectBranchRemoteRow(next - len(lists.locals))
		a.branchRemoteList.ScrollIntoView(next - len(lists.locals))
	}
	a.resetBranchCommits()
	a.showRenameForm = false
}

// branchGroupHeader draws a group's heading, a tinted band so where each group
// starts reads at a glance: a fold arrow, its name and how many branches match.
// Pressing it folds the group.
func (a *app) branchGroupHeader(theme *ui.Theme, group int, name string, count int, folded bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches_remote.go
}

// remoteManageButtons are the remotes' own actions, on the REMOTE heading: add
// one, and fetch, edit, open or remove each.
func (a *app) remoteManageButtons(theme *ui.Theme) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches_remote.go
}

// remoteManageMenu is what can be done with one remote.
func (a *app) remoteManageMenu(m *ui.Menu, remote repository.Remote, services uiServices) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches_remote.go
}

// branchListsPane lays out the two groups: stacked with a divider to drag
// between them while both are open, and a folded one as just its heading.
func (a *app) branchListsPane(theme *ui.Theme) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches_remote.go
}

// localBranchGroup is the local heading and list.
func (a *app) localBranchGroup(theme *ui.Theme, lists *branchGroups, folded bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches_remote.go
}

// remoteBranchGroup is the remote heading and list.
func (a *app) remoteBranchGroup(theme *ui.Theme, lists *branchGroups, folded bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches_remote.go
}

// remoteBranchMenu is what a remote branch's row and page offer.
func (a *app) remoteBranchMenu(m *ui.Menu, entry remoteBranchEntry, services uiServices) {
	branch := remoteLocalBranch(entry.remote, entry.branch)
	m.Item(tr("Open in graph")).OnClick(func() {
		a.openBranchInGraph(entry.ref())
	})
	m.Separator()
	m.Item(tr("Checkout")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmCheckoutRemoteBranch(entry.remote, entry.branch)
	})
	m.Item(tr("Fetch and checkout")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmFetchAndCheckoutRemoteBranch(entry.remote, entry.branch)
	})
	m.Item(tr("Fetch to local")).Disabled(a.actionBusy).OnClick(func() {
		a.beginFetchRemoteBranchToLocal(entry.remote, entry.branch)
	})
	m.Item(tr("Merge into current")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmMergeBranch(branch)
	})
	m.Item(tr("Rebase onto this")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmRebaseOntoBranch(branch)
	})
	m.Separator()
	m.Item(tr("Set as upstream")).Disabled(a.actionBusy).OnClick(func() {
		a.beginSetUpstream(entry.remote, entry.branch)
	})
	m.Item(tr("Fetch remote")).Disabled(a.actionBusy).OnClick(func() {
		a.beginFetchRemote(entry.remote)
	})
	m.Separator()
	m.Item(tr("Copy branch name")).OnClick(func() {
		a.notifyCopied(services, "branch name", entry.ref())
	})
	m.Item(tr("Select for batch actions")).Disabled(a.actionBusy).OnClick(func() {
		a.toggleRemoteBranchForBatch(entry.ref())
	})
	m.Item(tr("Delete remote branch")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmDeleteRemoteBranch(entry.remote, entry.branch)
	})
	if local, found := a.localCounterpart(entry); found {
		m.Separator()
		m.Item(tr("Delete local branch")).Disabled(a.actionBusy).OnClick(func() {
			a.confirmDeleteBranch(local)
		})
		m.Item(tr("Force delete local branch")).Disabled(a.actionBusy).OnClick(func() {
			a.confirmForceDeleteBranch(local)
		})
		m.Item(tr("Delete local and remote branch")).Disabled(a.actionBusy).OnClick(func() {
			a.confirmDeleteLocalAndRemote(local, entry, false)
		})
		m.Item(tr("Force delete local and remote branch")).Disabled(a.actionBusy).OnClick(func() {
			a.confirmDeleteLocalAndRemote(local, entry, true)
		})
	}
}

// remoteBranchPage is the right side of the page for a remote branch: what it
// is and what can be done with it, over its commits and the chosen commit.
func (a *app) remoteBranchPage(entry remoteBranchEntry) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches_remote.go
}

// shownBranchName is the name the commits on the page are read by: the full
// ref of a remote branch, or the local branch's name.
func (a *app) shownBranchName() string {
	if entry, ok := a.chosenTrackingBranch(); ok {
		return "refs/remotes/" + entry.ref()
	}
	if a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches) {
		return a.snapshot.Branches[a.selectedBranch].Name
	}
	return ""
}

// branchSearchField is the list's quick search with the filter button at its
// right. It shows no count: the group headings carry the numbers.
func (a *app) branchSearchField(onChange func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches_remote.go
}

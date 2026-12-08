package app

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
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
	arrow := chevronDownIcon
	if folded {
		arrow = chevronRightIcon
	}
	// A fixed height keeps LOCAL and REMOTE alike: only REMOTE carries the
	// remote buttons, which would otherwise make it taller.
	// TODO(mygo 1.0): .Background(theme.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(theme.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	header := ui.Row().Style(s.Width(s.Fill), s.Height(32), s.Gap(6), s.Align(s.Center), s.Padding(0, 8), s.NoShrink(true), s.Background(theme.Accent.Alpha(0.12)), s.Radius(theme.Radius)).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(arrow).Style(s.FontSize(12), s.TextColor(theme.Accent))
		// TODO(mygo 1.0): .FontSize(theme.FontSize - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(strings.ToUpper(tr(name))).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-2), s.Grow(1))
		ui.Badge(strconv.Itoa(count))
		if group == 1 {
			a.remoteManageButtons(theme)
		}
	})
	header.Label(tr(name)).OnClick(func() { a.toggleBranchGroup(group) })
}

// remoteManageButtons are the remotes' own actions, on the REMOTE heading: add
// one, and fetch, edit, open or remove each.
func (a *app) remoteManageButtons(theme *ui.Theme) {
	c := ui.Current()
	rowIconButton("Add remote", "Add a remote repository", stageIcon, a.openAddRemote)
	// TODO(mygo 1.0): .Radius(theme.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	more := navButtonBase().Style(s.Padding(2), s.Radius(theme.Radius))
	more.Label(tr("Manage remotes")).Tooltip(tr("Fetch, edit or remove a remote"))
	more.Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("⋯").Style(s.FontSize(14), s.TextColor(theme.TextMuted))
	})
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	more.PopoverMenuButton(func(m *ui.Menu) {
		if len(a.snapshot.Remotes) == 0 {
			m.Item(tr("No remotes")).Disabled(true)
			return
		}
		for _, remote := range a.snapshot.Remotes {
			remote := remote
			m.Submenu(remote.Name, func(sub *ui.Menu) { a.remoteManageMenu(sub, remote, services) })
		}
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// remoteManageMenu is what can be done with one remote.
func (a *app) remoteManageMenu(m *ui.Menu, remote repository.Remote, services ui.Services) {
	m.Item(tr("Fetch remote")).Disabled(a.actionBusy).OnClick(func() {
		a.beginFetchRemote(remote)
	})
	m.Item(tr("Edit remote")).Disabled(a.actionBusy).OnClick(func() {
		a.openEditRemote(remote)
	})
	m.Separator()
	webURL := a.remoteWebAddress(remote)
	m.Item(tr("Open in browser")).Disabled(webURL == "").OnClick(func() {
		a.openRemoteWebURL(services, remote)
	})
	m.Item(tr("Copy web URL")).Disabled(webURL == "").OnClick(func() {
		a.copyRemoteWebURL(services, remote)
	})
	m.Item(tr("Edit web URL")).OnClick(func() {
		a.openEditRemoteWebURL(remote)
	})
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if len(remote.URLs) > 0 && m.Item(tr("Copy URL")).Chosen() {
		a.notifyCopied(services, "remote URL", remote.URLs[0])
	}
	m.Separator()
	m.Item(tr("Remove remote")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmRemoveRemote(remote)
	})
}

// branchListsPane lays out the two groups: stacked with a divider to drag
// between them while both are open, and a folded one as just its heading.
func (a *app) branchListsPane(theme *ui.Theme) {
	lists := a.branchLists()
	searching := strings.TrimSpace(a.branchSearch) != ""
	localFolded := a.branchGroupCollapsed[0] && !searching
	remoteFolded := a.branchGroupCollapsed[1] && !searching
	hasLocal, hasRemote := len(lists.locals) > 0, len(lists.remotes) > 0
	local := func() { a.localBranchGroup(theme, lists, localFolded) }
	remote := func() { a.remoteBranchGroup(theme, lists, remoteFolded) }
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case hasLocal && hasRemote && !localFolded && !remoteFolded:
		paneSplitVerticalInCard(&a.branchLocalHeight, local, remote).Style(s.Width(s.Fill), s.Height(s.Fill))
	case hasLocal && hasRemote:
		ui.Column().Style(s.Grow(1), s.Gap(8)).Children(func() {
			local()
			remote()
		})
	case hasLocal:
		ui.Column().Style(s.Grow(1), s.Gap(8)).Children(local)
	default:
		ui.Column().Style(s.Grow(1), s.Gap(8)).Children(remote)
	}
}

// localBranchGroup is the local heading and list.
func (a *app) localBranchGroup(theme *ui.Theme, lists *branchGroups, folded bool) {
	c := ui.Current()
	column := ui.Column().Style(s.Gap(6))
	if folded {
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		column.Shrink(0)
	} else {
		// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		column.Grow(1).MinHeight(0)
	}
	column.Children(func() {
		a.branchGroupHeader(theme, 0, "Local", len(lists.locals), folded)
		if folded {
			return
		}
		a.branchList.RowHighlighted = nil
		gap := float32(0)
		if a.branchSelectionMode {
			// Checked rows are tinted, so batch mode spaces them apart.
			gap = 4
			a.branchList.RowHighlighted = func(row int) bool {
				return row >= 0 && row < len(lists.locals) && a.branchSelection[a.snapshot.Branches[lists.locals[row]].Name]
			}
		}
		list := a.keyboardList(&a.branchList, len(lists.locals)).Style(s.Gap(gap), s.Grow(1))
		// A search or a refresh that adds or removes a group builds this list
		// anew, which must not take the keyboard from a field being typed in.
		if !c.FocusTakesText() {
			list.AutoFocus()
		}
		// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
		list.Rows(func(row ui.ListRow) {
			branch := a.snapshot.Branches[lists.locals[row.Index]]
			services := row.Context.Services()
			rowElement := ui.Row(row.Context).Style(s.Gap(8), s.Padding(7, 8)).Children(func() {
				a.branchSelectionCheckbox(row.Context, "local:"+branch.Name, a.branchSelection[branch.Name], func() {
					a.toggleBranchForBatch(branch.Name)
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if branch.Head {
					// The checked-out branch's dot is green, as in the title bar; on
					// the selected row a light ring keeps it clear of the highlight.
					// TODO(mygo 1.0): .Background(theme.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					dot := ui.Box(row.Context).Style(s.Width(10), s.Height(10), s.Radius(5), s.NoShrink(true), s.Background(theme.Success))
					if row.Selected() {
						// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
						dot.Border(2, theme.AccentText.Alpha(0.85))
					}
					dot.Label(tr("Current branch"))
				}
				ui.Text(row.Context, branchDisplay(branch)).Style(s.Grow(1), s.SingleLine(true))
				ahead, behind, known := aheadBehind(branch)
				if known {
					// Commits to push read green and commits to pull amber, so a
					// branch that is out of step stands out in the list. On the chosen
					// row the highlight's own text color keeps them legible.
					aheadColor, behindColor := theme.Success, theme.Warning
					if row.Selected() {
						aheadColor, behindColor = secondaryRowColor(theme, row), secondaryRowColor(theme, row)
					}
					if n, show := count(ahead); show {
						aheadCountView(row.Context, n, branch, aheadColor, theme.FontSize-1)
					}
					if n, show := count(behind); show {
						behindCountView(row.Context, n, branch, behindColor, theme.FontSize-1)
					}
				}
			})
			// In batch mode a click anywhere on the row checks it.
			// TODO(mygo 1.0): RowClicked() is gone: use the collection's OnActivate or a row's OnClick
			// TODO(mygo 1.0): RowDoubleClicked is gone: the collection's .OnActivate(func(item T) { … }) runs on a double click and on Enter
			if a.branchSelectionMode && (rowElement.RowClicked() || rowElement.RowDoubleClicked()) {
				a.toggleBranchForBatch(branch.Name)
			}
			rowElement.ObserveInput(a.rightClickChooses(func() { a.chooseLocalBranchRow(row.Index) })).
				PopoverMenu(func(m *ui.Menu) { a.branchRowMenu(m, row, services) })
		})
		if a.keyboardListChanged(&a.branchList, list) {
			a.selectBranchRow(a.selectedBranchRow)
			a.resetBranchCommits()
			a.showRenameForm = false
		}
	})
}

// remoteBranchGroup is the remote heading and list.
func (a *app) remoteBranchGroup(theme *ui.Theme, lists *branchGroups, folded bool) {
	column := ui.Column().Style(s.Gap(6))
	if folded {
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		column.Shrink(0)
	} else {
		// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		column.Grow(1).MinHeight(0)
	}
	column.Children(func() {
		a.branchGroupHeader(theme, 1, "Remote", len(lists.remotes), folded)
		if folded {
			return
		}
		a.branchRemoteList.RowHighlighted = nil
		gap := float32(0)
		if a.branchSelectionMode {
			gap = 4
			a.branchRemoteList.RowHighlighted = func(row int) bool {
				return row >= 0 && row < len(lists.remotes) && a.remoteBranchSelection[lists.remotes[row].ref()]
			}
		}
		// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
		list := a.keyboardList(&a.branchRemoteList, len(lists.remotes)).Style(s.Gap(gap), s.Grow(1)).Rows(func(row ui.ListRow) {
			entry := lists.remotes[row.Index]
			rowElement := ui.Row(row.Context).Style(s.Gap(8), s.Align(s.Center), s.Padding(7, 8)).Children(func() {
				a.branchSelectionCheckbox(row.Context, "remote:"+entry.ref(), a.remoteBranchSelection[entry.ref()], func() {
					a.toggleRemoteBranchForBatch(entry.ref())
				})
				ui.Icon(row.Context, remotesIcon).Style(s.FontSize(13), s.TextColor(secondaryRowColor(theme, row)))
				ui.Text(row.Context, entry.ref()).Style(s.Grow(1), s.SingleLine(true)).Tooltip(entry.ref())
			})
			// TODO(mygo 1.0): RowClicked() is gone: use the collection's OnActivate or a row's OnClick
			// TODO(mygo 1.0): RowDoubleClicked is gone: the collection's .OnActivate(func(item T) { … }) runs on a double click and on Enter
			if a.branchSelectionMode && (rowElement.RowClicked() || rowElement.RowDoubleClicked()) {
				a.toggleRemoteBranchForBatch(entry.ref())
			}
			rowElement.ObserveInput(a.rightClickChooses(func() { a.chooseRemoteBranchRow(row.Index) })).
				PopoverMenu(func(m *ui.Menu) {
					a.remoteBranchMenu(m, entry, row.Context.Services())
				})
		})
		if a.keyboardListChanged(&a.branchRemoteList, list) {
			a.selectBranchRemoteRow(a.branchRemoteSel)
			a.resetBranchCommits()
			a.showRenameForm = false
		}
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// remoteBranchMenu is what a remote branch's row and page offer.
func (a *app) remoteBranchMenu(m *ui.Menu, entry remoteBranchEntry, services ui.Services) {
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
	c := ui.Current()
	branch := remoteLocalBranch(entry.remote, entry.branch)
	// The full ref, so a local branch or tag of the same name cannot be read
	// in its place.
	commits := repository.Branch{Name: "refs/remotes/" + entry.ref(), DisplayName: entry.ref()}
	islandCard(ui.Column().Style(s.Grow(1), s.Padding(16, 16, 0, 16))).Children(func() {
		paneSplitVerticalInCard(&a.branchHeaderHeight, func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Label(tr("Branch summary")).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 12, 8, 0)).Children(func() {
					// The name, what it is and the actions share a row, wrapping when
					// the pane is narrow, rather than taking a row each.
					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
						title := ui.Text(entry.ref()).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(entry.ref())
						// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
						if title.DoubleClicked() {
							// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
							a.notifyCopied(c.Services(), "title", entry.ref())
						}
						ui.Badge(tr("Remote"))
						ui.Text(trf("On %s", entry.remote.Name)).Style(s.TextColor(s.Palette.TextMuted))
						ui.Spacer().Style(s.Grow(1))
						iconButton("Rebase onto this", "Rebase onto this", rebaseIcon, a.actionBusy, func() {
							a.confirmRebaseOntoBranch(branch)
						})
						iconButton("Merge into current", "Merge into current", mergeIcon, a.actionBusy, func() {
							a.confirmMergeBranch(branch)
						})
						primaryIconButton("Checkout", "Check this branch out as a local branch", branchIcon, a.actionBusy, func() {
							a.confirmCheckoutRemoteBranch(entry.remote, entry.branch)
						})
					})
				})
			})
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10, 0, 0, 0)).Children(func() {
				collapsiblePaneSplitInCard(&a.branchCommitsWidth, &a.branchCommitsCollapsed,
					"Expand commit list", func() {
						a.branchCommitsView(commits)
					}, func() {
						a.branchCommitDetailView(commits)
					})
			})
		}).Style(s.Width(s.Fill), s.Height(s.Fill))
	})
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
	query := &a.branchSearch
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		// The magnifier sits inside the field, as the filter dialog's do.
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		input := recordedField(ui.SearchField(query)).Bind(&a.sectionSearch[sectionBranches]).
			Label(tr("Search branches")).Placeholder(tr("Filter by name, upstream, or commit")).Style(s.Grow(1))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if input.Changed() {
			onChange()
		}
	})
}

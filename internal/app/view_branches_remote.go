package app

import (
	s "github.com/egoist/mygo/style"
	"strconv"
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
func (a *app) branchGroupHeader(group int, name string, count func() int, folded bool) {
	arrow := chevronDownIcon
	if folded {
		arrow = chevronRightIcon
	}
	// A fixed height keeps LOCAL and REMOTE alike: only REMOTE carries the
	// remote buttons, which would otherwise make it taller.
	header := ui.Row().Style(s.Width(s.Fill), s.Height(32), s.Gap(6), s.Align(s.Center), s.Padding(0, 8), s.NoShrink(true),
		s.Background(s.Palette.Accent.Alpha(0.12)), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	header.Label(tr(name)).OnClick(handler(func() { a.toggleBranchGroup(group) })).Children(func() {
		ui.Icon(arrow).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
		ui.Text(strings.ToUpper(tr(name))).Style(s.FontWeight(s.Bold), smallText(2), s.Grow(1))
		ui.Badge(live(func() string { return strconv.Itoa(count()) }))
		if group == 1 {
			a.remoteManageButtons()
		}
	})
}

// remoteManageButtons are the remotes' own actions, on the REMOTE heading: add
// one, and fetch, edit, open or remove each.
func (a *app) remoteManageButtons() {
	ui.Show(live(a.canMutateGitWorkspace), func() { rowIconButton("Add remote", "Add a remote repository", stageIcon, a.openAddRemote) })
	// The menu is built once, so it is built again whenever the remotes change:
	// a remote added or removed later must be in it.
	ui.DynamicOn(live(func() string {
		var key strings.Builder
		for _, remote := range a.snapshot.Remotes {
			key.WriteString(remote.Name + "\x00" + strings.Join(remote.URLs, "\x00") + "\x01")
		}
		return key.String()
	}), func(string) { a.manageRemotesButton() })
}

func (a *app) manageRemotesButton() {
	more := navButtonBase().Label(tr("Manage remotes")).Tooltip(tr("Fetch, edit or remove a remote"))
	more.Style(s.Padding(2), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	more.Children(func() {
		ui.Text("⋯").Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
	})
	services := currentServices()
	more.PopoverMenuButton(func(m *ui.Menu) {
		if len(a.snapshot.Remotes) == 0 {
			m.Item(tr("No remotes")).Disabled(true)
			return
		}
		for _, remote := range a.snapshot.Remotes {
			m.Submenu(remote.Name, func(sub *ui.Menu) { a.remoteManageMenu(sub, remote, services) })
		}
	})
	keepStopArrows(more)
}

// remoteManageMenu is what can be done with one remote.
func (a *app) remoteManageMenu(m *ui.Menu, remote repository.Remote, services uiServices) {
	m.Item(tr("Fetch remote")).Disabled(a.actionBusy || !a.canFetchAndTag()).OnClick(handler(func() {
		a.beginFetchRemote(remote)
	}))
	if a.canMutateGitWorkspace() {
		m.Item(tr("Edit remote")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.openEditRemote(remote)
		}))
	}
	m.Separator()
	webURL := a.remoteWebAddress(remote)
	m.Item(tr("Open in browser")).Disabled(webURL == "").OnClick(handler(func() {
		a.openRemoteWebURL(services, remote)
	}))
	m.Item(tr("Copy web URL")).Disabled(webURL == "").OnClick(handler(func() {
		a.copyRemoteWebURL(services, remote)
	}))
	m.Item(tr("Edit web URL")).OnClick(handler(func() {
		a.openEditRemoteWebURL(remote)
	}))
	if len(remote.URLs) > 0 {
		m.Item(tr("Copy URL")).OnClick(handler(func() {
			a.notifyCopied(services, "remote URL", remote.URLs[0])
		}))
	}
	if !a.canMutateGitWorkspace() {
		return
	}
	m.Separator()
	m.Item(tr("Remove remote")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmRemoveRemote(remote)
	}))
}

// branchListsPane lays out the two groups: stacked with a divider to drag
// between them while both are open, and a folded one as just its heading.
func (a *app) branchListsPane() {
	type layout struct{ hasLocal, hasRemote, localFolded, remoteFolded bool }
	ui.DynamicOn(live(func() layout {
		lists := a.branchLists()
		searching := strings.TrimSpace(a.branchSearch) != ""
		return layout{len(lists.locals) > 0, len(lists.remotes) > 0,
			a.branchGroupCollapsed[0] && !searching, a.branchGroupCollapsed[1] && !searching}
	}), func(l layout) {
		local := func() { a.localBranchGroup(l.localFolded) }
		remote := func() { a.remoteBranchGroup(l.remoteFolded) }
		column := s.Of(s.Grow(1), s.MinHeight(0), s.Gap(8))
		switch {
		case l.hasLocal && l.hasRemote && !l.localFolded && !l.remoteFolded:
			paneSplitVerticalInCard(&a.branchLocalHeight, local, remote).Style(s.Grow(1), s.MinHeight(0))
		case l.hasLocal && l.hasRemote:
			ui.Column().Style(column).Children(func() {
				local()
				remote()
			})
		case l.hasLocal:
			ui.Column().Style(column).Children(local)
		default:
			ui.Column().Style(column).Children(remote)
		}
	})
}

// branchGroupStyle sizes a group: a folded one is as tall as its heading.
func branchGroupStyle(folded bool) s.Attr {
	if folded {
		return s.Of(s.Gap(6), s.NoShrink(true))
	}
	return s.Of(s.Gap(6), s.Grow(1), s.MinHeight(0))
}

// localBranchGroup is the local heading and list.
func (a *app) localBranchGroup(folded bool) {
	locals := func() []repository.Branch {
		lists := a.branchLists()
		out := make([]repository.Branch, 0, len(lists.locals))
		for _, index := range lists.locals {
			if index < len(a.snapshot.Branches) {
				out = append(out, a.snapshot.Branches[index])
			}
		}
		return out
	}
	ui.Column().Style(branchGroupStyle(folded)).Children(func() {
		a.branchGroupHeader(0, "Local", func() int { return len(a.branchLists().locals) }, folded)
		if folded {
			return
		}
		ui.DynamicOn(live(func() bool { return a.branchSelectionMode }), func(batch bool) {
			a.branchList.Chosen = func(row int) {
				a.selectBranchRow(row)
				a.resetBranchCommits()
				a.showRenameForm = false
			}
			list := a.keyboardList(&a.branchList, locals, func(b repository.Branch) repository.Branch { return b }, a.localBranchRow)
			list.Style(s.Grow(1), s.MinHeight(0))
			if batch {
				// Checked rows are tinted, so batch mode spaces them apart.
				list.Style(s.Gap(4))
			}
			// A search or a refresh that adds or removes a group builds this
			// list anew, which must not take the keyboard from a field in use.
			if !ui.Current().FocusTakesText() {
				list.AutoFocus()
			}
		})
	})
}

func (a *app) localBranchRow(branch repository.Branch, row ui.ListRow) {
	services := currentServices()
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(7, 8))
	tintChecked(row, func() bool { return a.branchSelectionMode && a.branchSelection[branch.Name] })
	element.Children(func() {
		a.branchSelectionCheckbox(func() bool { return a.branchSelection[branch.Name] }, func() {
			a.toggleBranchForBatch(branch.Name)
		})
		if branch.Head {
			// The checked-out branch's dot is green, as in the title bar; on
			// the selected row a light ring keeps it clear of the highlight.
			ui.Box().Label(tr("Current branch")).Style(s.Width(10), s.Height(10), s.Radius(5), s.NoShrink(true),
				s.Background(s.Palette.Success), themed(func(t *ui.Theme) s.Attr {
					if row.Selected() {
						return s.Of(s.BorderWidth(2), s.BorderColor(t.AccentText.Alpha(0.85)))
					}
					return s.BorderWidth(0)
				}))
		}
		ui.Text(branchDisplay(branch)).Style(s.Grow(1), s.SingleLine(true))
		if a.jjMode() {
			jjBookmarkBadges(branch.JJBookmark, false, row.Selected)
			return
		}
		ahead, behind, known := aheadBehind(branch)
		if !known {
			return
		}
		// Commits to push read green and commits to pull amber, so a branch
		// that is out of step stands out; on the chosen row the highlight's own
		// text color keeps them legible.
		ink := func(color s.Color) s.Attr {
			return themed(func(t *ui.Theme) s.Attr {
				if row.Selected() {
					return s.TextColor(secondaryRowColor(t, row))
				}
				return s.TextColor(color)
			})
		}
		size := ui.Untrack(ui.Current().Theme).FontSize - 1
		if n, show := count(ahead); show {
			aheadCountView(n, branch, ink(s.Palette.Success), size)
		}
		if n, show := count(behind); show {
			behindCountView(n, branch, ink(s.Palette.Warning), size)
		}
	})
	// In batch mode a click anywhere on the row checks it.
	element.OnClick(handler(func() {
		a.branchList.chooseRow(row.Index())
		a.branchList.Focus()
		if a.branchSelectionMode {
			a.toggleBranchForBatch(branch.Name)
		}
	}))
	element.ObserveInput(a.rightClickChooses(handler(func() { a.chooseLocalBranchRow(row.Index()) })))
	row.Element().PopoverMenu(func(m *ui.Menu) {
		a.branchRowMenu(m, row.Index(), services)
		redraw()
	})
}

// remoteBranchGroup is the remote heading and list.
func (a *app) remoteBranchGroup(folded bool) {
	refs := func() []string {
		lists := a.branchLists()
		out := make([]string, len(lists.remotes))
		for i, entry := range lists.remotes {
			out[i] = entry.ref()
		}
		return out
	}
	entry := func(ref string) (remoteBranchEntry, bool) {
		for _, e := range a.branchLists().remotes {
			if e.ref() == ref {
				return e, true
			}
		}
		return remoteBranchEntry{}, false
	}
	ui.Column().Style(branchGroupStyle(folded)).Children(func() {
		a.branchGroupHeader(1, "Remote", func() int { return len(a.branchLists().remotes) }, folded)
		if folded {
			return
		}
		a.branchRemoteList.Chosen = func(row int) {
			a.selectBranchRemoteRow(row)
			a.resetBranchCommits()
			a.showRenameForm = false
		}
		list := a.keyboardList(&a.branchRemoteList, refs, func(ref string) string { return ref },
			func(ref string, row ui.ListRow) {
				services := currentServices()
				element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(7, 8))
				tintChecked(row, func() bool { return a.branchSelectionMode && a.remoteBranchSelection[ref] })
				element.Children(func() {
					a.branchSelectionCheckbox(func() bool { return a.remoteBranchSelection[ref] }, func() {
						a.toggleRemoteBranchForBatch(ref)
					})
					ui.Icon(remotesIcon).Style(s.FontSize(13), themed(func(t *ui.Theme) s.Attr {
						return s.TextColor(secondaryRowColor(t, row))
					}))
					if a.jjMode() {
						if e, ok := entry(ref); ok {
							ui.Text(e.branch.Name+"@"+e.remote.Name).Style(s.Grow(1), s.SingleLine(true)).Tooltip(ref)
							jjBookmarkBadges(e.branch.JJBookmark, true, row.Selected)
							return
						}
					}
					ui.Text(ref).Style(s.Grow(1), s.SingleLine(true)).Tooltip(ref)
				})
				element.OnClick(handler(func() {
					a.branchRemoteList.chooseRow(row.Index())
					a.branchRemoteList.Focus()
					if a.branchSelectionMode {
						a.toggleRemoteBranchForBatch(ref)
					}
				}))
				element.ObserveInput(a.rightClickChooses(handler(func() { a.chooseRemoteBranchRow(row.Index()) })))
				row.Element().PopoverMenu(func(m *ui.Menu) {
					if e, ok := entry(ref); ok {
						a.remoteBranchMenu(m, e, services)
					}
					redraw()
				})
			})
		list.Style(s.Grow(1), s.MinHeight(0))
		// Checked rows are tinted, so batch mode spaces them apart.
		list.Style(restyled(func(*ui.Theme) s.Attr {
			if !a.branchSelectionMode {
				return s.Of()
			}
			return s.Of(s.Gap(4))
		}))
	})
}

// remoteBranchMenu is what a remote branch's row and page offer.
func (a *app) remoteBranchMenu(m *ui.Menu, entry remoteBranchEntry, services uiServices) {
	branch := remoteLocalBranch(entry.remote, entry.branch)
	m.Item(tr("Open in graph")).OnClick(handler(func() {
		a.openBranchInGraph(entry.ref())
	}))
	if !a.canMutateGitWorkspace() {
		if a.jjMode() {
			kind, label := repository.JJBookmarkTrack, "Track bookmark"
			if entry.branch.JJBookmark.Tracked {
				kind, label = repository.JJBookmarkUntrack, "Untrack bookmark"
			}
			m.Item(tr(label)).Disabled(a.actionBusy).OnClick(handler(func() {
				a.offerJJAction(label, entry.branch.Name+"@"+entry.remote.Name, repository.JJAction{Kind: kind, Name: entry.branch.Name, Remote: entry.remote.Name})
			}))
		}
		if a.canFetchAndTag() {
			m.Item(tr("Fetch remote")).Disabled(a.actionBusy).OnClick(handler(func() { a.beginFetchRemote(entry.remote) }))
		}
		m.Item(tr("Copy branch name")).OnClick(handler(func() { a.notifyCopied(services, "branch name", entry.ref()) }))
		return
	}
	m.Separator()
	m.Item(tr("Checkout")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmCheckoutRemoteBranch(entry.remote, entry.branch)
	}))
	m.Item(tr("Fetch and checkout")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmFetchAndCheckoutRemoteBranch(entry.remote, entry.branch)
	}))
	m.Item(tr("Fetch to local")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.beginFetchRemoteBranchToLocal(entry.remote, entry.branch)
	}))
	m.Item(tr("Merge into current")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmMergeBranch(branch)
	}))
	m.Item(tr("Rebase onto this")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmRebaseOntoBranch(branch)
	}))
	m.Separator()
	m.Item(tr("Set as upstream")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.beginSetUpstream(entry.remote, entry.branch)
	}))
	m.Item(tr("Fetch remote")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.beginFetchRemote(entry.remote)
	}))
	m.Separator()
	m.Item(tr("Copy branch name")).OnClick(handler(func() {
		a.notifyCopied(services, "branch name", entry.ref())
	}))
	m.Item(tr("Select for batch actions")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.toggleRemoteBranchForBatch(entry.ref())
	}))
	m.Item(tr("Delete remote branch")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmDeleteRemoteBranch(entry.remote, entry.branch)
	}))
	if local, found := a.localCounterpart(entry); found {
		m.Separator()
		m.Item(tr("Delete local branch")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.confirmDeleteBranch(local)
		}))
		m.Item(tr("Force delete local branch")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.confirmForceDeleteBranch(local)
		}))
		m.Item(tr("Delete local and remote branch")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.confirmDeleteLocalAndRemote(local, entry, false)
		}))
		m.Item(tr("Force delete local and remote branch")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.confirmDeleteLocalAndRemote(local, entry, true)
		}))
	}
}

// remoteBranchPage is the right side of the page for a remote branch: what it
// is and what can be done with it, over its commits and the chosen commit.
func (a *app) remoteBranchPage(entry remoteBranchEntry) {
	branch := remoteLocalBranch(entry.remote, entry.branch)
	// The full ref, so a local branch or tag of the same name cannot be read
	// in its place.
	commits := repository.Branch{Name: "refs/remotes/" + entry.ref(), DisplayName: entry.ref()}
	busy := func() bool { return a.actionBusy }
	services := currentServices()
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(16, 16, 0, 16))).Children(func() {
		a.branchPagePanes(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Text(entry.ref()).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(entry.ref()).
					OnPointer(onDoubleClick(func() { a.notifyCopied(services, "title", entry.ref()) }))
				ui.Badge(tr("Remote"))
				if a.jjMode() {
					jjBookmarkBadges(entry.branch.JJBookmark, true, nil)
				}
				ui.Text(trf("On %s", entry.remote.Name)).Style(s.TextColor(s.Palette.TextMuted))
				ui.Spacer()
				if !a.canMutateGitWorkspace() {
					return
				}
				iconButton("Rebase onto this", "Rebase onto this", rebaseIcon, busy, func() { a.confirmRebaseOntoBranch(branch) })
				iconButton("Merge into current", "Merge into current", mergeIcon, busy, func() { a.confirmMergeBranch(branch) })
				primaryIconButton("Checkout", "Check this branch out as a local branch", branchIcon, busy, func() {
					a.confirmCheckoutRemoteBranch(entry.remote, entry.branch)
				})
			})
		}, func() repository.Branch { return commits })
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

// branchSearchField is the list's quick search. It shows no count: the group
// headings carry the numbers.
func (a *app) branchSearchField(onChange func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		// The magnifier sits inside the field, as the filter dialog's do.
		field := ui.SearchField(bindFunc(func() string { return a.branchSearch }, func(v string) {
			a.branchSearch = v
			onChange()
		})).Placeholder(tr("Filter by name, upstream, or commit"))
		a.sectionSearch[sectionBranches] = recordedField(field.Element).Label(tr("Search branches")).Style(s.Grow(1))
	})
}

func jjBookmarkBadges(state repository.JJBookmarkState, remote bool, selected func() bool) {
	if state.WorkingCopy {
		rowBadge("@", selected).Tooltip(tr("Working copy"))
	}
	if state.ConflictTargets != "" {
		rowBadge(tr("Conflict"), selected).Tooltip(state.ConflictTargets)
	}
	if remote {
		switch {
		case state.PendingDeletion:
			rowBadge(tr("Pending deletion"), selected)
		case state.Tracked:
			rowBadge(tr("Tracked"), selected)
		default:
			rowBadge(tr("Untracked"), selected)
		}
	}
}

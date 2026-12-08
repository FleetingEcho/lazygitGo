package app

import (
	"context"
	"errors"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type remoteBranchRow struct {
	source int
	branch repository.RemoteBranch
}

func (a *app) visibleRemotes() []int {
	return filteredCached(&a.remoteVisibleCache, a.snapshotSeq, len(a.snapshot.Remotes), a.remoteFilter, func(source int) string {
		remote := a.snapshot.Remotes[source]
		return strings.Join(append([]string{remote.Name}, remote.URLs...), "\x00")
	})
}

func (a *app) remoteAt(row int) (repository.Remote, bool) {
	return sourceRow(a.visibleRemotes(), a.snapshot.Remotes, row)
}

func (a *app) selectRemoteRow(row int) {
	selectFilteredRow(a.visibleRemotes(), row, &a.selectedRemoteRow, &a.selectedRemote)
	a.resetRemoteBranchChoice()
	a.showRemoteCheckoutForm = false
}

func (a *app) syncRemoteRow() {
	syncFilteredRow(a.visibleRemotes(), &a.selectedRemoteRow, &a.selectedRemote)
	a.syncRemoteBranchRow()
}

// visibleRemoteBranches returns the selected remote's branches narrowed by
// the quick search. Each row retains its source index because repository
// actions must address the unfiltered branch slice.
func (a *app) visibleRemoteBranches() []remoteBranchRow {
	if a.selectedRemote < 0 || a.selectedRemote >= len(a.snapshot.Remotes) {
		return nil
	}
	query := strings.ToLower(strings.TrimSpace(a.remoteBranchFilter))
	branches := a.snapshot.Remotes[a.selectedRemote].Branches
	rows := make([]remoteBranchRow, 0, len(branches))
	for i, branch := range branches {
		if query == "" || strings.Contains(strings.ToLower(branch.Name), query) {
			rows = append(rows, remoteBranchRow{source: i, branch: branch})
		}
	}
	return rows
}

// remoteBranchAt returns the branch the list row names in the selected
// remote. The list asks for keys and labels before it knows the selection is
// valid, so an out-of-range read reports false instead of panicking.
func (a *app) remoteBranchAt(row int) (repository.RemoteBranch, bool) {
	rows := a.visibleRemoteBranches()
	if row < 0 || row >= len(rows) {
		return repository.RemoteBranch{}, false
	}
	return rows[row].branch, true
}

func (a *app) selectRemoteBranchRow(row int) {
	a.selectedRemoteBranchRow = row
	a.selectedRemoteBranch = -1
	rows := a.visibleRemoteBranches()
	if row >= 0 && row < len(rows) {
		a.selectedRemoteBranch = rows[row].source
	}
}

// syncRemoteBranchRow keeps the filtered list on the source branch chosen by
// snapshot restoration. If that branch is hidden, the first match becomes the
// active checkout target instead of leaving an invisible choice behind.
func (a *app) syncRemoteBranchRow() {
	rows := a.visibleRemoteBranches()
	for row, branch := range rows {
		if branch.source == a.selectedRemoteBranch {
			a.selectedRemoteBranchRow = row
			return
		}
	}
	a.selectRemoteBranchRow(0)
}

func (a *app) beginFetchRemote(remote repository.Remote) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.beginRepositoryActionMessage(trf("Fetched remote %s", remote.Name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireBranchRemoteSession(session).FetchRemote(ctx, remote.Name)
		}, nil)
}

func (a *app) openAddRemote() {
	a.remoteOriginalName = ""
	a.remoteOriginalURL = ""
	a.remoteName = ""
	a.remoteURL = ""
	a.showRemoteForm = true
}

func (a *app) openEditRemote(remote repository.Remote) {
	a.remoteOriginalName = remote.Name
	a.remoteOriginalURL = ""
	if len(remote.URLs) > 0 {
		a.remoteOriginalURL = remote.URLs[0]
	}
	a.restoreRemoteEdit()
	a.showRemoteCheckoutForm = false
	a.showRemoteForm = true
}

// restoreRemoteEdit only resets the form. The configured Git remote remains
// untouched unless the user subsequently confirms Save changes.
func (a *app) restoreRemoteEdit() {
	if a.remoteOriginalName == "" {
		return
	}
	a.remoteName = a.remoteOriginalName
	a.remoteURL = a.remoteOriginalURL
}

func (a *app) editSelectedRemote() {
	if a.selectedRemote >= 0 && a.selectedRemote < len(a.snapshot.Remotes) {
		a.openEditRemote(a.snapshot.Remotes[a.selectedRemote])
	}
}

func (a *app) fetchSelectedRemote() {
	if a.selectedRemote >= 0 && a.selectedRemote < len(a.snapshot.Remotes) {
		a.beginFetchRemote(a.snapshot.Remotes[a.selectedRemote])
	}
}

func (a *app) beginUpdateRemote() {
	oldName := a.remoteOriginalName
	newName := strings.TrimSpace(a.remoteName)
	url := strings.TrimSpace(a.remoteURL)
	if oldName == "" {
		return
	}
	a.confirmAttention("Edit remote", oldName+" → "+newName+"\n"+url, "This changes the remote destination used by future fetches, pulls, and pushes.", func() {
		a.beginRepositoryActionMessage(trf("Updated remote %s", newName), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).UpdateRemote(ctx, oldName, newName, url)
			}, func() {
				a.moveRemoteWebURLOverride(oldName, newName)
				a.selectedRemote = selectedRemoteIndex(a.snapshot.Remotes, newName)
				a.syncRemoteRow()
				a.remoteOriginalName = ""
				a.remoteOriginalURL = ""
				a.remoteName = ""
				a.remoteURL = ""
				a.showRemoteForm = false
			})
	})
}

func (a *app) beginAddRemote() {
	name := strings.TrimSpace(a.remoteName)
	url := strings.TrimSpace(a.remoteURL)
	a.beginRepositoryActionMessage(trf("Added remote %s", name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireBranchRemoteSession(session).AddRemote(ctx, name, url)
		}, func() {
			a.selectedRemote = selectedRemoteIndex(a.snapshot.Remotes, name)
			a.syncRemoteRow()
			a.remoteOriginalName = ""
			a.remoteOriginalURL = ""
			a.remoteName = ""
			a.remoteURL = ""
			a.showRemoteForm = false
		})
}

// resetRemoteBranchChoice starts the selected remote's branch list at its
// first branch, or at no branch when the selection names none. A list reports
// a change before its selection is known to be valid, so the index is checked
// here rather than trusted.
func (a *app) resetRemoteBranchChoice() {
	a.remoteBranchFilter = ""
	a.selectedRemoteBranch, a.selectedRemoteBranchRow = -1, -1
	if a.selectedRemote < 0 || a.selectedRemote >= len(a.snapshot.Remotes) {
		return
	}
	if len(a.snapshot.Remotes[a.selectedRemote].Branches) > 0 {
		a.selectedRemoteBranch, a.selectedRemoteBranchRow = 0, 0
	}
}

func (a *app) beginCheckoutRemoteBranch() {
	if a.selectedRemote < 0 || a.selectedRemote >= len(a.snapshot.Remotes) {
		return
	}
	remote := a.snapshot.Remotes[a.selectedRemote]
	if a.selectedRemoteBranch < 0 || a.selectedRemoteBranch >= len(remote.Branches) {
		return
	}
	branch := remote.Branches[a.selectedRemoteBranch]
	localName := strings.TrimSpace(a.remoteLocalBranch)
	a.confirmAttention("Checkout", remote.Name+"/"+branch.Name+" → "+localName, "This changes the checked-out branch and working-tree files. Uncommitted changes may be carried across or prevent checkout.", func() {
		a.beginRepositoryActionMessage(trf("Checked out %s/%s", remote.Name, branch.Name), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).CheckoutRemoteBranch(ctx, remote.Name, branch.Name, localName)
			}, func() {
				a.remoteLocalBranch = ""
				a.showRemoteCheckoutForm = false
			})
	})
}

func (a *app) currentRemoteBranchSelection() (repository.Remote, repository.RemoteBranch, bool) {
	if a.selectedRemote < 0 || a.selectedRemote >= len(a.snapshot.Remotes) {
		return repository.Remote{}, repository.RemoteBranch{}, false
	}
	remote := a.snapshot.Remotes[a.selectedRemote]
	if a.selectedRemoteBranch < 0 || a.selectedRemoteBranch >= len(remote.Branches) {
		return repository.Remote{}, repository.RemoteBranch{}, false
	}
	return remote, remote.Branches[a.selectedRemoteBranch], true
}

func (a *app) openRemoteBranchCheckout(remote repository.Remote, branch repository.RemoteBranch) {
	a.remoteLocalBranch = branch.Name
	a.showRemoteCheckoutForm = true
}

func (a *app) beginSetUpstream(remote repository.Remote, branch repository.RemoteBranch) {
	localBranch := a.currentBranchName()
	if a.actionBusy || a.session == nil || localBranch == "" {
		return
	}
	a.confirmAttention("Set upstream", localBranch+" → "+remote.Name+"/"+branch.Name, "This changes branch tracking configuration and affects future pulls and pushes.", func() {
		a.beginRepositoryActionMessage(trf("%s now tracks %s/%s", localBranch, remote.Name, branch.Name), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).SetUpstream(ctx, remote.Name, branch.Name, localBranch)
			}, nil)
	})
}

func (a *app) setSelectedRemoteBranchUpstream() {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.beginSetUpstream(remote, branch)
	}
}

func (a *app) checkoutSelectedRemoteBranch() {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.openRemoteBranchCheckout(remote, branch)
	}
}

func (a *app) confirmCheckoutRemoteBranch(remote repository.Remote, branch repository.RemoteBranch) {
	qualifiedName := remote.Name + "/" + branch.Name
	a.confirmCheckoutCommit(repository.Commit{
		Hash:      qualifiedName,
		ShortHash: qualifiedName,
		Subject:   qualifiedName,
	})
}

func (a *app) confirmCheckoutSelectedRemoteBranch() {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.confirmCheckoutRemoteBranch(remote, branch)
	}
}

func remoteLocalBranch(remote repository.Remote, branch repository.RemoteBranch) repository.Branch {
	return repository.Branch{Name: remote.Name + "/" + branch.Name, DisplayName: remote.Name + "/" + branch.Name}
}

func (a *app) confirmMergeSelectedRemoteBranch() {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.confirmMergeBranch(remoteLocalBranch(remote, branch))
	}
}

func (a *app) confirmRebaseSelectedRemoteBranch() {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.confirmRebaseOntoBranch(remoteLocalBranch(remote, branch))
	}
}

func (a *app) confirmDeleteRemoteBranch(remote repository.Remote, branch repository.RemoteBranch) {
	if a.actionBusy || a.session == nil {
		return
	}
	qualifiedName := remote.Name + "/" + branch.Name
	a.askConfirm(confirmRequest{
		title:        "Delete Remote Branch",
		message:      trf("Delete %s on %s?", qualifiedName, remote.Name),
		detail:       trf("This deletes the branch on the remote. Local branch %s is kept, but anyone tracking the remote branch will lose it.", branch.Name),
		confirmLabel: "Delete remote branch",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted remote branch %s", qualifiedName), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).DeleteRemoteBranch(ctx, remote.Name, branch.Name)
				}, nil)
		},
	})
}

func (a *app) confirmDeleteSelectedRemoteBranch() {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.confirmDeleteRemoteBranch(remote, branch)
	}
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *app) copySelectedRemoteBranch(services ui.Services) {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.notifyCopied(services, "remote branch", remote.Name+"/"+branch.Name)
	}
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// remoteBranchRowMenu keeps every action on the branch named by its filtered
// row. Selecting that row first also makes its detail controls agree.
func (a *app) remoteBranchRowMenu(m *ui.Menu, row ui.ListRow, services ui.Services, remote repository.Remote, branch repository.RemoteBranch) {
	m.Item(tr("Checkout as local branch")).Shortcut(a.menuKey("Remote branches", 0, ui.KeySpace)).Disabled(a.actionBusy).OnClick(func() {
		a.selectRemoteBranchRow(row.Index)
		a.openRemoteBranchCheckout(remote, branch)
	})
	m.Item(tr("Checkout detached")).Shortcut(a.menuKey("Remote branches", ui.Shift, ui.KeySpace)).Disabled(a.actionBusy).OnClick(func() {
		a.selectRemoteBranchRow(row.Index)
		a.confirmCheckoutRemoteBranch(remote, branch)
	})
	if a.snapshot.Branch != "" {
		qualified := remoteLocalBranch(remote, branch)
		m.Separator()
		m.Item(tr("Merge into current")).Shortcut(a.menuKey("Remote branches", ui.Shift, ui.KeyM)).Disabled(a.actionBusy).OnClick(func() {
			a.selectRemoteBranchRow(row.Index)
			a.confirmMergeBranch(qualified)
		})
		m.Item(tr("Rebase current onto this")).Shortcut(a.menuKey("Remote branches", 0, ui.KeyR)).Disabled(a.actionBusy).OnClick(func() {
			a.selectRemoteBranchRow(row.Index)
			a.confirmRebaseOntoBranch(qualified)
		})
		if localBranch := a.currentBranchName(); localBranch != "" {
			m.Item(trf("Set as upstream of %s", localBranch)).Shortcut(a.menuKey("Remote branches", 0, ui.KeyU)).Disabled(a.actionBusy).OnClick(func() {
				a.selectRemoteBranchRow(row.Index)
				a.beginSetUpstream(remote, branch)
			})
		}
	}
	m.Separator()
	m.Item(tr("Copy full branch name")).Shortcut(a.menuKey("Remote branches", 0, ui.KeyC)).OnClick(func() {
		a.notifyCopied(services, "remote branch", remote.Name+"/"+branch.Name)
	})
	m.Separator()
	m.Item(tr("Delete remote branch")).Shortcut(a.menuKey("Remote branches", ui.Shift, ui.KeyD)).Disabled(a.actionBusy).OnClick(func() {
		a.selectRemoteBranchRow(row.Index)
		a.confirmDeleteRemoteBranch(remote, branch)
	})
}

func (a *app) confirmRemoveSelectedRemote() {
	if a.selectedRemote < 0 || a.selectedRemote >= len(a.snapshot.Remotes) {
		return
	}
	a.confirmRemoveRemote(a.snapshot.Remotes[a.selectedRemote])
}

func (a *app) confirmRemoveRemote(remote repository.Remote) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Remove Remote",
		message:      trf("Remove remote %s?", remote.Name),
		detail:       "Local commits and branches are kept, but remote-tracking refs will be removed.",
		confirmLabel: "Remove",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Removed remote %s", remote.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).RemoveRemote(ctx, remote.Name)
				}, func() { a.moveRemoteWebURLOverride(remote.Name, "") })
		},
	})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// remoteRowMenu is the right-click menu for a remote row.
func (a *app) remoteRowMenu(m *ui.Menu, row ui.ListRow, services ui.Services) {
	remote, ok := a.remoteAt(row.Index)
	if !ok {
		return
	}
	m.Item(tr("Fetch remote")).Shortcut(a.menuKey("Remotes", 0, ui.KeyF)).Disabled(a.actionBusy).OnClick(func() {
		a.selectRemoteRow(row.Index)
		a.beginFetchRemote(remote)
	})
	m.Item(tr("Edit remote")).Shortcut(a.menuKey("Remotes", 0, ui.KeyE)).Disabled(a.actionBusy).OnClick(func() {
		a.selectRemoteRow(row.Index)
		a.openEditRemote(remote)
	})
	if len(remote.URLs) > 0 {
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if _, ok := forkRemoteURL(remote.URLs[0], "owner"); ok &&
			m.Item(tr("Add fork remote…")).Disabled(a.actionBusy).Chosen() {
			a.selectRemoteRow(row.Index)
			a.forkRemoteBase, a.forkRemoteOwner, a.showForkRemote = remote.URLs[0], "", true
		}
	}
	m.Separator()
	webURL := a.remoteWebAddress(remote)
	m.Item(tr("Open in browser")).Tooltip(webURL).Shortcut(a.menuKey("Remotes", 0, ui.KeyO)).Disabled(webURL == "").OnClick(func() {
		a.selectRemoteRow(row.Index)
		a.openRemoteWebURL(services, remote)
	})
	m.Item(tr("Copy web URL")).Shortcut(a.menuKey("Remotes", 0, ui.KeyC)).Disabled(webURL == "").OnClick(func() {
		a.selectRemoteRow(row.Index)
		a.copyRemoteWebURL(services, remote)
	})
	m.Item(tr("Edit web URL")).Shortcut(a.menuKey("Remotes", ui.Shift, ui.KeyO)).OnClick(func() {
		a.selectRemoteRow(row.Index)
		a.openEditRemoteWebURL(remote)
	})
	m.Separator()
	if len(remote.URLs) > 0 {
		m.Item(tr("Copy URL")).OnClick(func() {
			a.notifyCopied(services, "remote URL", remote.URLs[0])
		})
		m.Separator()
	}
	m.Item(tr("Remove remote")).Shortcut(a.menuKey("Remotes", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(func() {
		a.selectRemoteRow(row.Index)
		a.confirmRemoveRemote(remote)
	})
}

func (a *app) remoteFormModal() {
	editing := a.remoteOriginalName != ""
	title, subtitle, submit := "Add Remote", "Connect another repository with a short name.", "Add remote"
	if editing {
		title, subtitle, submit = "Edit Remote", "Change this remote's name or fetch URL.", "Save changes"
	}
	a.repositoryFormModal(&a.showRemoteForm, 560, title, subtitle, remotesIcon, func() {
		submitted := false // Enter in either field submits, as the button does.
		ui.Column().Style(s.Gap(10)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.remoteName in a *ui.Signal and pass it
			// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
			submitted = recordedField(ui.TextInput(&a.remoteName)).Label(tr("Remote name")).
				Placeholder(tr("origin")).AutoFocus().Submitted() || submitted
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.remoteURL in a *ui.Signal and pass it
			// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
			submitted = recordedField(ui.TextInput(&a.remoteURL)).Label(tr("Remote URL")).
				Placeholder(tr("git@example.com:team/project.git")).Submitted() || submitted
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			if editing {
				dialogSecondaryButton(tr("Restore original")).
					Tooltip(tr("Restore the remote name and fetch URL saved in Git.")).
					Disabled(a.actionBusy).OnClick(func() {
					a.restoreRemoteEdit()
				})
			}
			ui.Spacer()
			// TODO(mygo 1.0): this handler changes a.showRemoteForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
				a.showRemoteForm = false
			})
			remoteInvalid := a.actionBusy || strings.TrimSpace(a.remoteName) == "" || strings.TrimSpace(a.remoteURL) == ""
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if navPrimaryButton(tr(submit)).
				Disabled(remoteInvalid).
				Clicked() || (submitted && !remoteInvalid) {
				if editing {
					a.beginUpdateRemote()
				} else {
					a.beginAddRemote()
				}
			}
		})
	})
}

// beginFetchRemoteBranchToLocal fetches one remote branch into the local branch
// of the same name, creating it when there is none, and stays where it is.
func (a *app) beginFetchRemoteBranchToLocal(remote repository.Remote, branch repository.RemoteBranch) {
	if a.actionBusy || a.session == nil {
		return
	}
	remoteName, branchName := remote.Name, branch.Name
	a.beginRepositoryActionMessage(trf("Fetched %s/%s into local branch %s", remoteName, branchName, branchName), "",
		func(ctx context.Context, session repository.Session) error {
			fetcher, ok := session.(repository.RemoteBranchFetchSession)
			if !ok {
				return errors.New("this repository cannot fetch a single branch here")
			}
			return fetcher.FetchRemoteBranchToLocal(ctx, remoteName, branchName)
		}, nil)
}

// confirmFetchAndCheckoutRemoteBranch fetches a remote branch and switches to
// its local branch in one step.
func (a *app) confirmFetchAndCheckoutRemoteBranch(remote repository.Remote, branch repository.RemoteBranch) {
	if a.actionBusy || a.session == nil {
		return
	}
	remoteName, branchName := remote.Name, branch.Name
	a.askConfirm(confirmRequest{
		title:        "Fetch and Checkout",
		message:      trf("Fetch %s/%s and check it out?", remoteName, branchName),
		detail:       "This changes the checked-out branch and working-tree files. Uncommitted changes may be carried across or prevent checkout.",
		confirmLabel: "Fetch and checkout",
		run: func() {
			a.beginRepositoryActionMessage(trf("Fetched and checked out %s/%s", remoteName, branchName), "",
				func(ctx context.Context, session repository.Session) error {
					fetcher, ok := session.(repository.RemoteBranchFetchSession)
					if !ok {
						return errors.New("this repository cannot fetch a single branch here")
					}
					return fetcher.FetchAndCheckoutRemoteBranch(ctx, remoteName, branchName)
				}, nil)
		},
	})
}

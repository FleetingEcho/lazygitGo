package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// beginCreateBranch creates the branch the modal names from the branch it
// chose, and checks it out. The modal itself is the confirmation: it names
// both the branch and its start point before the button creates it.
func (a *app) beginCreateBranch() {
	name := strings.TrimSpace(a.newBranchName)
	if name == "" || a.actionBusy {
		return
	}
	base := strings.TrimSpace(a.newBranchBase)
	if base == "" {
		base = "HEAD"
	}
	a.beginRepositoryActionMessage(trf("Created branch %s", name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireBranchRemoteSession(session).CreateBranch(ctx, name, base)
		}, func() {
			a.newBranchName = ""
			a.newBranchBase = ""
			a.showBranchForm = false
		})
}

// openBranchForm opens the modal that creates a branch from a local branch,
// starting from base, or from the checked out branch when base is empty.
func (a *app) openBranchForm(base string) {
	if a.actionBusy {
		return
	}
	a.newBranchName = ""
	if base == "" {
		base = a.snapshot.Branch
	}
	if base == "" {
		base = "HEAD"
	}
	a.newBranchBase = base
	a.showBranchForm = true
}

// branchNames lists the local branches the form starts from.
func (a *app) branchNames() []string {
	names := make([]string, 0, len(a.snapshot.Branches))
	for _, branch := range a.snapshot.Branches {
		names = append(names, branch.Name)
	}
	return names
}

// branchFormModal creates a branch from any local branch: the name and the
// branch it starts from are chosen together, and the new branch is checked
// out. Escape and a press outside close it.
func (a *app) branchFormModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

func (a *app) beginRenameBranch() {
	if a.selectedBranch < 0 || a.selectedBranch >= len(a.snapshot.Branches) {
		return
	}
	oldName := a.snapshot.Branches[a.selectedBranch].Name
	newName := strings.TrimSpace(a.renameBranch)
	a.beginRepositoryActionMessage(trf("Renamed %s to %s", oldName, newName), "",
		func(ctx context.Context, session repository.Session) error {
			return requireBranchRemoteSession(session).RenameBranch(ctx, oldName, newName)
		}, func() {
			a.selectedBranch = selectedBranchIndex(a.snapshot.Branches, newName)
			a.syncBranchRow()
			a.renameBranch = ""
			a.showRenameForm = false
		})
}

func (a *app) confirmMergeSelectedBranch() {
	if a.selectedBranch < 0 || a.selectedBranch >= len(a.snapshot.Branches) {
		return
	}
	a.confirmMergeBranch(a.snapshot.Branches[a.selectedBranch])
}

func (a *app) confirmMergeBranch(branch repository.Branch) {
	if a.actionBusy || a.session == nil {
		return
	}
	currentBranch := a.snapshot.Branch
	a.askConfirm(confirmRequest{
		title:        "Merge Branch",
		message:      trf("Merge %s into %s?", branchDisplay(branch), currentBranch),
		detail:       "Git will create a merge commit when a fast-forward is not possible.",
		confirmLabel: "Merge",
		run: func() {
			a.beginRepositoryActionMessage(trf("Merged %s into %s", branchDisplay(branch), currentBranch), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).MergeBranch(ctx, branch.Name)
				}, nil)
		},
	})
}

func (a *app) confirmDeleteSelectedBranch() {
	if a.selectedBranch < 0 || a.selectedBranch >= len(a.snapshot.Branches) {
		return
	}
	a.confirmDeleteBranch(a.snapshot.Branches[a.selectedBranch])
}

func (a *app) confirmDeleteBranch(branch repository.Branch) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Branch",
		message:      trf("Delete branch %s?", branchDisplay(branch)),
		detail:       "A branch that is not merged will ask for one more confirmation before its commits are discarded.",
		confirmLabel: "Delete",
		destructive:  true,
		run:          func() { a.deleteBranchOrAskForce(branch) },
	})
}

// deleteBranchOrAskForce deletes a branch that is merged. One that is not holds
// commits no other branch has, so instead of failing it asks again, naming the
// consequence, and deletes only if the user confirms that too.
func (a *app) deleteBranchOrAskForce(branch repository.Branch) {
	if a.actionBusy || a.session == nil {
		return
	}
	del := func() {
		a.beginRepositoryActionMessage(trf("Deleted branch %s", branchDisplay(branch)), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).DeleteBranch(ctx, branch.Name, false)
			}, nil)
	}
	checker, ok := a.session.(repository.BranchMergeSession)
	if !ok {
		del()
		return
	}
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		unmerged, err := checker.BranchUnmerged(ctx, branch.Name)
		a.update(func() {
			if generation != a.generation {
				return
			}
			// A failed check falls back to the plain delete, which makes the same
			// check itself and reports what it finds.
			if err == nil && unmerged {
				a.confirmForceDeleteBranch(branch)
				return
			}
			del()
		})
	}()
}

// confirmForceDeleteBranch asks before deleting a branch whose commits are not
// merged anywhere, which leaves them reachable only through the reflog.
func (a *app) confirmForceDeleteBranch(branch repository.Branch) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Force Delete Branch",
		message:      trf("Force delete branch %s?", branchDisplay(branch)),
		detail:       "Commits that are not merged into HEAD or its upstream are discarded with the branch.",
		confirmLabel: "Force delete",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Force deleted branch %s", branchDisplay(branch)), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).DeleteBranch(ctx, branch.Name, true)
				}, nil)
		},
	})
}

// confirmUpdateFromBase brings the checked-out branch up to date with the
// remote's default branch in one step: fetch, keep a backup, rebase. A conflict
// stops the rebase for the conflict resolver, and the backup keeps the old tip.
func (a *app) confirmUpdateFromBase(branch repository.Branch) {
	if a.actionBusy || a.session == nil || !branch.Head || branch.DetachedHead {
		return
	}
	if _, ok := a.session.(repository.BaseUpdateSession); !ok {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Update Branch",
		message:      trf("Update %s from the default branch?", branchDisplay(branch)),
		detail:       "Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.",
		confirmLabel: "Update",
		run: func() {
			a.beginRepositoryActionMessage(trf("Updated %s from the default branch", branchDisplay(branch)), "",
				func(ctx context.Context, session repository.Session) error {
					updater, ok := session.(repository.BaseUpdateSession)
					if !ok {
						return errors.New("this repository cannot update from the default branch")
					}
					_, err := updater.UpdateBranchFromBase(ctx, "")
					return err
				}, nil)
		},
	})
}

// confirmUpdateRequestBranch updates a pull or merge request's source branch
// from its target: it fetches the remote, checks the branch out (creating it
// from the remote when it is not local), then runs the same backup-and-rebase
// as the Branches menu. Uncommitted changes can block the checkout.
func (a *app) confirmUpdateRequestBranch(item forge.ChangeRequest, remote string) {
	if a.actionBusy || a.session == nil || remote == "" || item.SourceBranch == "" || item.TargetBranch == "" {
		return
	}
	if _, ok := a.session.(repository.BaseUpdateSession); !ok {
		return
	}
	source, base := item.SourceBranch, remote+"/"+item.TargetBranch
	checkedOut := a.snapshot.Branch == source
	local := checkedOut
	for _, branch := range a.snapshot.Branches {
		if branch.Name == source {
			local = true
			break
		}
	}
	detail := "Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease."
	if !checkedOut {
		detail = "Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease."
	}
	a.askConfirm(confirmRequest{
		title:        "Update Branch",
		message:      trf("Update %s from %s?", source, item.TargetBranch),
		detail:       detail,
		confirmLabel: "Update",
		run: func() {
			a.beginRepositoryActionMessage(trf("Updated %s from %s", source, item.TargetBranch), "",
				func(ctx context.Context, session repository.Session) error {
					branches := requireBranchRemoteSession(session)
					if !checkedOut {
						if !local {
							if err := branches.FetchRemote(ctx, remote); err != nil {
								return err
							}
						}
						if err := branches.CheckoutBranch(ctx, source); err != nil {
							return err
						}
					}
					updater, ok := session.(repository.BaseUpdateSession)
					if !ok {
						return errors.New("this repository cannot update a branch")
					}
					_, err := updater.UpdateBranchFromBase(ctx, base)
					return err
				}, nil)
		},
	})
}

func (a *app) checkoutBranch(name string) {
	a.confirmAttention("Checkout", name, "This changes the checked-out branch and working-tree files. Uncommitted changes may be carried across or prevent checkout.", func() {
		a.beginRepositoryActionMessage(trf("Checked out %s", name), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).CheckoutBranch(ctx, name)
			}, nil)
	})
}

// beginPullBranch brings a branch's latest upstream changes in: the checked
// out branch pulls, while another branch takes the commits its upstream has
// gained without leaving the working tree alone.
func (a *app) beginPullBranch(branch repository.Branch) {
	message := trf("Pulled latest %s", branchDisplay(branch))
	if branch.Head {
		message = trf("Pulled latest into %s", branchDisplay(branch))
	}
	a.confirmAttention("Pull", branch.Name, "This integrates upstream changes and may change branch history or working-tree files. Conflicts may require resolution.", func() {
		a.beginRepositoryActionMessage(message, "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).PullBranch(ctx, branch.Name)
			}, nil)
	})
}

// beginFastForwardBranch moves a branch to its upstream when only new commits
// are in the way, as Lazygit's fast-forward does.
func (a *app) beginFastForwardBranch(branch repository.Branch) {
	a.confirmAttention("Fast-forward", branch.Name, "This integrates upstream changes and may change branch history or working-tree files. Conflicts may require resolution.", func() {
		a.beginRepositoryActionMessage(trf("Fast-forwarded %s", branchDisplay(branch)), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).FastForwardBranch(ctx, branch.Name)
			}, nil)
	})
}

func (a *app) beginUnsetUpstream(branch repository.Branch) {
	if a.actionBusy || a.session == nil || branch.UpstreamRemote == "" {
		return
	}
	a.confirmAttention("Unset upstream", branch.Name, "This changes branch tracking configuration and affects future pulls and pushes.", func() {
		a.beginRepositoryActionMessage(trf("%s no longer tracks %s/%s", branch.Name, branch.UpstreamRemote, branch.UpstreamBranch), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).UnsetUpstream(ctx, branch.Name)
			}, nil)
	})
}

func (a *app) unsetSelectedUpstream() {
	if a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches) {
		a.beginUnsetUpstream(a.snapshot.Branches[a.selectedBranch])
	}
}

// confirmRebaseOntoBranch asks before replaying the current branch onto the
// chosen one, because the rebase rewrites the commits the branch has that the
// chosen one lacks.
func (a *app) confirmRebaseOntoBranch(branch repository.Branch) {
	if a.actionBusy || a.session == nil {
		return
	}
	currentBranch := a.snapshot.Branch
	detail := trf("The commits %s has that %s lacks are replayed on top of it, with new hashes.", currentBranch, branchDisplay(branch))
	if a.markedBaseCommit.Hash != "" {
		detail = trf("Only commits above marked base %s are replayed with git rebase --onto %s %s.", a.markedBaseCommit.Hash, branchDisplay(branch), a.markedBaseCommit.Hash)
	}
	a.askConfirm(confirmRequest{
		title:        "Rebase Branch",
		message:      trf("Rebase %s onto %s?", currentBranch, branchDisplay(branch)),
		detail:       detail,
		confirmLabel: "Rebase",
		run: func() {
			a.beginRepositoryActionMessage(trf("Rebased %s onto %s", currentBranch, branchDisplay(branch)), "",
				func(ctx context.Context, session repository.Session) error {
					return a.rebaseOntoBranch(ctx, session, branch.Name)
				}, a.clearMarkedRebaseBase)
		},
	})
}

// confirmForceCheckoutBranch asks before checking a branch out over work that
// would be thrown away, as Lazygit's force checkout does.
func (a *app) confirmForceCheckoutBranch(branch repository.Branch) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Force Checkout",
		message:      trf("Check out %s and discard what is in the way?", branchDisplay(branch)),
		detail:       "Uncommitted changes to files the two branches differ in are lost.",
		confirmLabel: "Force checkout",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Force checked out %s", branchDisplay(branch)), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).ForceCheckoutBranch(ctx, branch.Name)
				}, nil)
		},
	})
}

// branchRowMenu is the right-click menu for a local branch row. Actions
// address the clicked branch even when it is not the selected one.
// branchDisplay names a branch for the user: lazygit only fills DisplayName
// for a detached HEAD ("(HEAD detached at 123asdf)"), so a normal branch falls
// back to its name, as lazygit's own presentation does (gui/presentation).
func branchDisplay(branch repository.Branch) string {
	if branch.DisplayName != "" {
		return branch.DisplayName
	}
	return branch.Name
}

func (a *app) visibleBranches() []int {
	return filteredCached(&a.branchVisibleCache, a.snapshotSeq, len(a.snapshot.Branches), a.branchSearch, func(source int) string {
		branch := a.snapshot.Branches[source]
		return strings.Join([]string{branch.Name, branch.DisplayName, branch.Subject,
			branch.UpstreamRemote, branch.UpstreamBranch}, "\x00")
	})
}

func (a *app) branchRowMenu(m *ui.Menu, row ui.ListRow, services uiServices) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

func (a *app) branchesView() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

// branchPageMinSideBySide is the narrowest page that still holds the commit
// list and its details side by side.
const branchPageMinSideBySide = float32(640)

func (a *app) branchPageView() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

func (a *app) branchFullscreenView(topInset float32) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

func (a *app) closeBranchFullscreen() { a.branchFullscreen = false }

func (a *app) escapeBranchFullscreen() {
	if a.showRenameForm {
		a.showRenameForm = false
	} else {
		a.closeBranchFullscreen()
	}
}

// branchHeaderRoomyWidth is the width the Branches title row needs for every
// button.
const branchHeaderRoomyWidth = float32(360)

// branchListView is the first column: the local branches. It takes the
// keyboard as the section opens, so the arrows choose a branch and the other
// columns follow.
func (a *app) branchListView() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

// branchHeaderView is what the branch is and what can be done to it: the
// actions, the rename form, and the upstream state.
func (a *app) branchHeaderView(branch repository.Branch) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

// resetBranchCommits drops what the branch browse read, so the next frame
// reads the branch then selected again. An action changed the commits, and a
// read still in flight must not land on the new state.
func (a *app) resetBranchCommits() {
	a.branchCommitsKeep = ""
	a.branchCommitDetailMessage.reset()
	a.branchCommitsToken++
	a.branchCommitToken++
	a.branchCommits = nil
	a.branchCommitsBranch = ""
	a.branchCommitsLoading = false
	a.branchCommitsLoadingMore = false
	a.branchCommitsError = ""
	a.branchCommitsMoreError = ""
	a.branchCommitsMore = false
	a.branchCommitsLimit = 0
	a.selectedBranchCommit = -1
	a.branchCommitFiles = nil
	a.branchCommitFilesHash = ""
	a.selectedBranchCommitFileRow = -1
	a.selectedBranchCommitFile = -1
	a.branchCommitFilesLoading = false
	a.branchCommitFilesError = ""
	a.branchCommitDiffState = nil
	a.branchCommitDiffMedia = nil
	a.branchCommitDiffHash = ""
	a.branchCommitDiffPath = ""
	a.branchCommitDiffPatch = ""
	a.branchCommitDiffLoading = false
	a.branchCommitDiffError = ""
}

// branchCommitsKey names the read a branch browse holds open: the branch,
// and the filter narrowing it when one does. A different key means the
// column must read the branch again.
func (a *app) branchCommitsKey(branch string) string {
	if !commitFilterNarrows(a.branchFilter) {
		return branch
	}
	return branch + "\x00" + a.branchFilter.Query + "\x00" + a.branchFilter.Author + "\x00" + a.branchFilter.Since.Format(time.RFC3339) +
		"\x00" + a.branchFilter.Until.Format(time.RFC3339)
}

// requestBranchCommits reads the commits of branch when another branch's are
// on screen. It runs while the section draws, so it must never start a second
// read of the branch it already holds or is reading.
func (a *app) requestBranchCommits(branch string) {
	key := a.branchCommitsKey(branch)
	if branch == "" || a.session == nil || a.branchCommitsBranch == key {
		return
	}
	filter := a.branchFilter
	filter.Branch = branch
	filter.Limit = repository.SnapshotCommitLimit
	filtered := commitFilterNarrows(a.branchFilter)
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	// A quiet refresh names the commit it keeps chosen; a user asking for
	// another branch leaves both empty, and the list starts at its top.
	keep := a.branchCommitsKeep
	if keep != "" {
		// Preserve the whole range already paged through on a quiet refresh,
		// rather than replacing it with the first page.
		filter.Limit = max(filter.Limit, a.branchCommitsLimit, len(a.branchCommits))
	}
	a.branchCommitsKeep = ""
	a.branchCommitsBranch = key
	a.branchCommitsLoading = true
	a.branchCommitsError = ""
	a.branchCommitsMoreError = ""
	a.branchCommitsMore = false
	a.branchCommitsLimit = filter.Limit
	a.branchCommitsLoadingMore = false
	a.branchCommitsToken++
	token := a.branchCommitsToken
	a.branchCommitDetailMessage.reset()
	if keep == "" {
		a.branchCommits = nil
		a.selectedBranchCommit = -1
	}
	a.branchCommitToken++
	a.branchCommitFiles = nil
	a.branchCommitFilesHash = ""
	a.selectedBranchCommitFileRow = -1
	a.selectedBranchCommitFile = -1
	a.branchCommitFilesLoading = false
	a.branchCommitFilesError = ""
	a.branchCommitDiffState = nil
	a.branchCommitDiffMedia = nil
	a.branchCommitDiffHash = ""
	a.branchCommitDiffPath = ""
	a.branchCommitDiffPatch = ""
	a.branchCommitDiffLoading = false
	a.branchCommitDiffError = ""

	go func() {
		defer a.recoverBackground()
		var commits []repository.Commit
		var err error
		if filtered {
			commits, err = requireCommitSearchSession(session).SearchCommits(ctx, filter)
		} else {
			commits, err = requireBranchCommitsSession(session).BranchCommits(ctx, branch, filter.Limit)
		}
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation || token != a.branchCommitsToken {
				return false
			}
			a.branchCommitsLoading = false
			if err != nil {
				a.branchCommitsError = safeError(err)
				a.notify("error", "Could not load branch commits", safeError(err))
				return a.workspaceTab == sectionBranches
			}
			a.branchCommits = commits
			a.branchCommitsMore = len(commits) >= filter.Limit
			// A quiet refresh keeps the commit the user was reading, by
			// hash: the list moved because the branch did, not because they
			// chose another commit.
			if keep != "" {
				a.selectedBranchCommit = selectedCommitIndex(commits, keep)
			}
			if a.selectedBranchCommit < 0 && len(commits) > 0 {
				a.selectedBranchCommit = 0
			}
			if a.workspaceTab == sectionBranches && keep == "" {
				// Only a newly chosen branch or filter set starts at its top.
				a.branchCommitList.ScrollTo(0, s.Start)
			}
			return a.workspaceTab == sectionBranches
		})
	}()
}

// requestMoreBranchCommits increases the branch's query limit while keeping
// the selected commit and scroll position. Filtering has no Git offset, so the
// larger response replaces the prefix with one coherent ordered list.
func (a *app) requestMoreBranchCommits(branch string) {
	if a.workspaceTab != sectionBranches || a.session == nil || branch == "" ||
		a.branchCommitsLoading || a.branchCommitsLoadingMore || !a.branchCommitsMore {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	token := a.branchCommitsToken
	key := a.branchCommitsKey(branch)
	firstVisible, _ := a.branchCommitList.Visible()
	selectedHash := commitHashAt(a.branchCommits, a.selectedBranchCommit)
	limit := a.branchCommitsLimit + repository.SnapshotCommitLimit
	filter := a.branchFilter
	filter.Branch = branch
	filter.Limit = limit
	filtered := commitFilterNarrows(a.branchFilter)
	a.branchCommitsLoadingMore = true
	a.branchCommitsMoreError = ""

	go func() {
		defer a.recoverBackground()
		var commits []repository.Commit
		var err error
		if filtered {
			commits, err = requireCommitSearchSession(session).SearchCommits(ctx, filter)
		} else {
			commits, err = requireBranchCommitsSession(session).BranchCommits(ctx, branch, limit)
		}
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation || token != a.branchCommitsToken || key != a.branchCommitsKey(branch) {
				return false
			}
			a.branchCommitsLoadingMore = false
			if err != nil {
				a.branchCommitsMoreError = safeError(err)
				return a.workspaceTab == sectionBranches
			}
			a.branchCommits = commits
			a.branchCommitsLimit = limit
			a.branchCommitsMore = len(commits) >= limit
			if a.workspaceTab == sectionBranches && firstVisible >= 0 {
				a.branchCommitList.ScrollTo(firstVisible, s.Start)
			}
			if selectedHash != "" {
				a.selectedBranchCommit = selectedCommitIndex(commits, selectedHash)
			}
			return a.workspaceTab == sectionBranches
		})
	}()
}

func (a *app) requestBranchCommitMessage(commit repository.Commit) {
	a.requestCommitMessage(&a.branchCommitDetailMessage, commit, func() bool {
		return a.workspaceTab == sectionBranches
	})
}

// requestBranchCommitFiles lists the files the chosen commit changed, unless
// the column already holds them. It is asked for while the column draws, so a
// read an action dropped starts again on the next frame instead of leaving the
// column loading forever. The files and the diff read the commit's own hashes,
// so neither touches the working tree.
func (a *app) requestBranchCommitFiles(commit repository.Commit) {
	if a.session == nil || a.branchCommitFilesHash == commit.Hash {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	// A quiet refresh keeps the file the user was reading within the commit.
	keepPath := a.branchCommitFilesKeepPath
	a.branchCommitFilesKeepPath = ""
	a.branchCommitToken++
	token := a.branchCommitToken
	a.branchCommitFilesHash = commit.Hash
	a.branchCommitFilesLoading = true
	a.branchCommitFilesError = ""
	// Keep the last painted files and diff while this branch's next commit
	// loads. The shared detail renderer shows progress beside that content.
	a.branchCommitDiffLoading = false
	a.branchCommitDiffError = ""

	go func() {
		defer a.recoverBackground()
		files, err := requireHistorySession(session).CommitFiles(ctx, commit)
		a.updateChanged(func() bool {
			if token != a.branchCommitToken {
				return false
			}
			if repositoryGeneration != a.generation {
				// An action rewrote the repository: drop the request so
				// the next frame reads the commit again.
				a.branchCommitFilesHash = ""
				a.branchCommitFilesLoading = false
				return a.workspaceTab == sectionBranches
			}
			if a.branchCommitFilesHash != commit.Hash {
				return false
			}
			a.branchCommitFilesLoading = false
			if err != nil {
				a.branchCommitFilesError = safeError(err)
				return a.workspaceTab == sectionBranches
			}
			a.branchCommitFiles = files
			if keepPath != "" {
				for i, file := range files {
					if file.Path == keepPath {
						a.selectedBranchCommitFile = i
						return a.workspaceTab == sectionBranches
					}
				}
			}
			if len(files) > 0 {
				a.selectedBranchCommitFile = 0
			}
			return a.workspaceTab == sectionBranches
		})
	}()
}

// requestBranchCommitFileDiff reads the diff of the file chosen in the chosen
// commit, unless it is already the one on screen.
func (a *app) requestBranchCommitFileDiff(commit repository.Commit, file repository.CommitFile) {
	if a.session == nil || (a.branchCommitDiffHash == commit.Hash && a.branchCommitDiffPath == file.Path) {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	a.branchCommitToken++
	token := a.branchCommitToken
	a.branchCommitDiffHash = commit.Hash
	a.branchCommitDiffPath = file.Path
	a.branchCommitDiffLoading = true
	a.branchCommitDiffError = ""

	layout, wrap := a.diffLayout(), a.diffWrap
	options := a.diffOptions
	go func() {
		defer a.recoverBackground()
		diff, err := requireHistorySession(session).CommitFileDiff(ctx, commit, file, options)
		var state *editor.DiffState
		var media *mediaReview
		if err == nil {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, options)
			if err == nil && state == nil && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{
					Source: repository.MediaCommit, Commit: commit, CommitFile: file,
				})
			}
		}
		a.updateChanged(func() bool {
			if token != a.branchCommitToken {
				return false
			}
			if repositoryGeneration != a.generation {
				a.branchCommitDiffHash = ""
				a.branchCommitDiffPath = ""
				a.branchCommitDiffPatch = ""
				a.branchCommitDiffLoading = false
				return a.workspaceTab == sectionBranches
			}
			if a.branchCommitDiffHash != commit.Hash || a.branchCommitDiffPath != file.Path {
				return false
			}
			a.branchCommitDiffLoading = false
			if err != nil {
				a.branchCommitDiffError = safeError(err)
				return a.workspaceTab == sectionBranches
			}
			a.branchCommitDiffPatch = diff.Patch
			a.noteFileLines(commit.Hash, &a.branchCommitFiles, file.Path, diff.Patch)
			a.branchCommitDiffState = state
			a.branchCommitDiffMedia = media
			return a.workspaceTab == sectionBranches
		})
	}()
}

// branchCommitsView lists the commits of the selected branch: reading another
// branch's history never checks it out.
func (a *app) branchCommitsView(branch repository.Branch) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

// branchCommitListFooter makes older-history progress and failure visible
// below the same list whose EndReached callback requested it.
func (a *app) branchCommitListFooter() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

func (a *app) selectBranchCommitFileRow(row int) {
	selectFileTreeRow(a.branchCommitFileRows, row, &a.selectedBranchCommitFileRow, &a.selectedBranchCommitFile)
	if a.selectedBranchCommitFile >= 0 {
		return
	}
	a.branchCommitToken++
	a.branchCommitDiffHash = ""
	a.branchCommitDiffPath = ""
	a.branchCommitDiffPatch = ""
	a.branchCommitDiffState = nil
	a.branchCommitDiffMedia = nil
	a.branchCommitDiffLoading = false
	a.branchCommitDiffError = ""
}

func (a *app) branchCommitDetailViewState() commitDetailViewState {
	return commitDetailViewState{
		scope:          fileTreeBranchScope,
		message:        &a.branchCommitDetailMessage,
		requestMessage: a.requestBranchCommitMessage,
		filesHash:      &a.branchCommitFilesHash, filesLoading: &a.branchCommitFilesLoading, filesError: &a.branchCommitFilesError,
		files: &a.branchCommitFiles, fileRows: &a.branchCommitFileRows, fileList: &a.branchCommitFileList,
		selectedFileRow: &a.selectedBranchCommitFileRow, selectedFile: &a.selectedBranchCommitFile,
		filesHeight: &a.branchCommitFilesHeight, filesWidth: &a.branchCommitFilesWidth, filesCollapsed: &a.branchCommitFilesCollapsed,
		diffLoading: &a.branchCommitDiffLoading, diffError: &a.branchCommitDiffError, diffPath: &a.branchCommitDiffPath,
		diffState: &a.branchCommitDiffState, diffMedia: &a.branchCommitDiffMedia,
		requestDetails: a.requestBranchCommitFiles, requestDiff: a.requestBranchCommitFileDiff,
		selectFileRow: a.selectBranchCommitFileRow,
	}
}

// branchCommitDetailView is the third column. Its independent branch data is
// bound into the same detail body History, Graph, and Reflog render.
func (a *app) branchCommitDetailView(branch repository.Branch) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

// unpushedCommitCount reports how many commits the checked-out branch is
// ahead of its upstream, when Git can tell.
func (a *app) unpushedCommitCount() (int, bool) {
	for _, branch := range a.snapshot.Branches {
		if !branch.Head {
			continue
		}
		ahead, _, known := aheadBehind(branch)
		if !known {
			return 0, false
		}
		count, err := strconv.Atoi(ahead)
		if err != nil {
			return 0, false
		}
		return count, true
	}
	return 0, false
}

// openMoveCommitsForm opens the dialog for moving the branch's unpushed
// commits onto a new branch.
func (a *app) openMoveCommitsForm() {
	if a.actionBusy || a.session == nil {
		return
	}
	a.moveCommitsName = ""
	a.showMoveCommitsForm = true
}

func (a *app) moveCommitsModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

func (a *app) beginMoveCommitsToNewBranch() {
	name := strings.TrimSpace(a.moveCommitsName)
	if name == "" || a.actionBusy {
		return
	}
	a.showMoveCommitsForm = false
	a.askConfirm(confirmRequest{
		title:        "Move Unpushed Commits",
		message:      trf("Move the unpushed commits from %s to %s?", a.snapshot.Branch, name),
		detail:       tr("The current branch is reset to where it forked from its upstream; the unpushed commits land on the new branch, which is checked out. Uncommitted changes stay in the working tree."),
		confirmLabel: "Move commits",
		run: func() {
			a.beginRepositoryActionMessage(trf("Moved unpushed commits to %s", name), "",
				func(ctx context.Context, session repository.Session) error {
					_, err := requireHistorySession(session).MoveUnpushedCommits(ctx, name)
					return err
				}, func() {
					a.moveCommitsName = ""
				})
		},
	})
}

// staleGoneBranches lists local branches whose upstream is gone on the
// remote and that carry no unpushed work of their own. They are the residue
// left behind when the merge happens on the server.
func (a *app) staleGoneBranches() []repository.Branch {
	var stale []repository.Branch
	for _, branch := range a.snapshot.Branches {
		if branch.Head || !branch.UpstreamGone {
			continue
		}
		if ahead, _, known := aheadBehind(branch); known {
			if n, err := strconv.Atoi(ahead); err == nil && n > 0 {
				continue
			}
		}
		stale = append(stale, branch)
	}
	return stale
}

func (a *app) confirmDeleteStaleBranches() {
	stale := a.staleGoneBranches()
	if len(stale) == 0 || a.actionBusy || a.session == nil {
		return
	}
	names := make([]string, 0, len(stale))
	for _, branch := range stale {
		names = append(names, branch.Name)
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Stale Branches",
		message:      trf("Delete %d local branch%s whose upstream is gone?", len(stale), pluralS(len(stale))),
		detail:       strings.Join(names, ", ") + "\n\n" + tr("Branches that are not fully merged are skipped; deletions can be undone from the Safety Journal."),
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted stale branches"), "", func(ctx context.Context, session repository.Session) error {
				var failed []string
				for _, name := range names {
					if err := requireBranchRemoteSession(session).DeleteBranch(ctx, name, false); err != nil {
						failed = append(failed, name)
					}
				}
				if len(failed) > 0 {
					return fmt.Errorf("could not delete: %s (not fully merged or checked out elsewhere)", strings.Join(failed, ", "))
				}
				return nil
			}, nil)
		},
	})
}

// moveCommitsModal preserves existing files while committing only the branch
// movement. Tracked edits are rejected before Git runs; untracked work must
// survive even when the fork point bears a file of the same name.

// branchDistanceBadges are the badges, drawn in the caller's row, saying how far a branch is from its
// upstream and, for a local branch, from the default branch the Overview's
// Branch health compares with: the first can read zero for a branch that is far
// behind the second. The sentences are in each badge's tooltip.
func (a *app) branchDistanceBadges(branch repository.Branch) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

// branchDistanceBadge is the counts as coloured arrows and the ref they are
// counted against: green for commits ahead, amber for commits behind, and the
// plain text color for a side with none. The colors lean toward the text color,
// which deepens them on a light theme and lifts them on a dark one.
func branchDistanceBadge(ref, ahead, behind, tip string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_branches.go
}

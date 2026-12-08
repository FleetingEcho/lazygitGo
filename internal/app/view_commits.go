package app

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitHashRow keeps the copy action beside the value it copies. The hash
// yields the remaining width in a narrow pane rather than pushing the icon
// out of reach.
func (a *app) commitHashRow(commit repository.Commit, copyLabel string) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_commits.go
}

// commitHashRowWith is commitHashRow with a control at the row's right end.
func (a *app) commitHashRowWith(commit repository.Commit, copyLabel string, trailing func()) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_commits.go
}

// commitActionIcons is the action bar of a commit: reset the branch to it,
// tag it, branch from it, or cherry-pick it. Every button has a tooltip, so
// the glyphs are never a guess.
func (a *app) commitActionIcons(commit repository.Commit) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_commits.go
}

// commitActionIconsWithHistory hides operations that move or rewrite the
// checked-out branch while the detail pane browses a different branch.
func (a *app) commitActionIconsWithHistory(commit repository.Commit, historyEditable bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_commits.go
}

// commitRowMenu adds the commit actions to a row's context menu, so they are
// reachable without the hover bar.
func (a *app) commitRowMenu(m *ui.Menu, commit repository.Commit, services uiServices) {
	a.commitRowMenuWithHistory(m, commit, services, true)
}

// commitRowMenuWithHistory includes actions that rewrite the checked-out
// branch only in a view of that branch's history. A different branch can be
// browsed without checkout, where its commits still support the commit-local
// actions but not a rebase or reset of the branch that happens to be current.
func (a *app) commitRowMenuWithHistory(m *ui.Menu, commit repository.Commit, services uiServices, historyEditable bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_commits.go
}

// canUndoLatestCommit limits single-commit undo to the current branch tip.
// General reset actions remain available for intentionally rewinding further.
func (a *app) canUndoLatestCommit(commit repository.Commit) bool {
	if a.snapshot.Operation != "" || a.snapshot.HeadHash == "" ||
		a.snapshot.HeadHash != commit.Hash || len(commit.Parents) == 0 {
		return false
	}
	for _, branch := range a.snapshot.Branches {
		if branch.Head {
			return !branch.DetachedHead
		}
	}
	return false
}

// confirmUndoLatestCommit removes only HEAD, leaving its changes in the index
// or working tree. Existing conflicts need user resolution before any reset.
func (a *app) confirmUndoLatestCommit(commit repository.Commit, mode repository.ResetMode) {
	if a.actionBusy || a.session == nil || !a.canUndoLatestCommit(commit) ||
		(mode != repository.ResetSoft && mode != repository.ResetMixed) {
		return
	}
	for _, file := range a.snapshot.Files {
		if file.HasMergeConflicts {
			a.notify("error", "Cannot undo the latest commit", tr("Resolve the current merge conflicts in Changes, then try again."))
			return
		}
	}
	detail := "Only this commit is removed; its changes stay staged."
	success := trf("Undid %s; changes are staged", commit.ShortHash)
	if mode == repository.ResetMixed {
		detail = "Only this commit is removed; its changes stay unstaged in Changes."
		success = trf("Undid %s; changes are unstaged", commit.ShortHash)
	}
	branch := a.snapshot.Branch
	a.askConfirm(confirmRequest{
		title:        "Undo Latest Commit",
		message:      trf("Undo only %s and keep its changes?", commit.ShortHash),
		detail:       commit.Subject + "\n\n" + tr(detail),
		confirmLabel: "Undo commit",
		run: func() {
			a.beginRepositoryActionMessage(success, "", func(ctx context.Context, session repository.Session) error {
				return requireHistorySession(session).UndoLatestCommit(ctx, branch, commit, mode)
			}, nil)
		},
	})
}

// confirmResetCommit asks before moving the branch, spelling out what the
// selected mode keeps in the index and working tree.
func (a *app) confirmResetCommit(commit repository.Commit, mode repository.ResetMode) {
	if a.actionBusy || a.session == nil {
		return
	}
	title := "Soft Reset"
	message := trf("Move %s to %s?", a.snapshot.Branch, commit.ShortHash)
	detail := "The commits after it are dropped, and their changes stay staged."
	button := "Soft reset"
	actionMessage := trf("Soft reset to %s", commit.ShortHash)
	destructive := false
	switch mode {
	case repository.ResetMixed:
		title = "Mixed Reset"
		detail = "The commits after it are dropped, and their changes stay in the working tree unstaged."
		button = "Mixed reset"
		actionMessage = trf("Mixed reset to %s", commit.ShortHash)
	case repository.ResetHard:
		title = "Hard Reset"
		message = trf("Move %s to %s and discard every change?", a.snapshot.Branch, commit.ShortHash)
		detail = "The commits after it, the staged changes, and the working tree changes are lost."
		button = "Hard reset"
		actionMessage = trf("Hard reset to %s", commit.ShortHash)
		destructive = true
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      message,
		detail:       commit.Subject + "\n\n" + detail,
		confirmLabel: button,
		destructive:  destructive,
		run: func() {
			a.beginRepositoryActionMessage(actionMessage, "",
				func(ctx context.Context, session repository.Session) error {
					return requireHistorySession(session).ResetToCommit(ctx, commit, mode)
				}, nil)
		},
	})
}

// confirmCheckoutCommit makes the detached-HEAD consequence explicit before
// checking out a historical or reflog commit.
func (a *app) confirmCheckoutCommit(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	if a.warnUncommittedChanges(commit) {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Checkout Commit",
		message:      trf("Check out %s in detached HEAD mode?", commit.ShortHash),
		detail:       commit.Subject + "\n\nCreate a branch afterward to keep commits made from this point.",
		confirmLabel: "Checkout commit",
		run: func() {
			a.beginRepositoryActionMessage(trf("Checked out %s", commit.ShortHash), "",
				func(ctx context.Context, session repository.Session) error {
					return requireHistorySession(session).CheckoutCommit(ctx, commit)
				}, nil)
		},
	})
}

// warnUncommittedChanges stops a checkout of commit while the working tree has
// changes: they would be carried along or block it, and a detached HEAD is no
// place to leave work half done. It says so before anything moves, offers the
// way to the changes, and reports whether it did.
func (a *app) warnUncommittedChanges(commit repository.Commit) bool {
	changed := len(a.snapshot.Files)
	if changed == 0 {
		return false
	}
	a.askConfirm(confirmRequest{
		title:        "Uncommitted Changes",
		message:      trf("You have %d changed files.", changed),
		detail:       trf("Commit or stash them first, then come back and check out %s.", commit.ShortHash),
		confirmLabel: "Show changes",
		warning:      true,
		run:          func() { a.setWorkspaceTab(sectionChanges) },
	})
	return true
}

// checkoutCommitAsBranch goes to commit on a branch of its own, so HEAD is not
// detached: the name is asked for in the new-branch form, which creates the
// branch at the commit and checks it out.
func (a *app) checkoutCommitAsBranch(commit repository.Commit) {
	if a.actionBusy || a.session == nil || a.warnUncommittedChanges(commit) {
		return
	}
	a.openBranchForm(commit.Hash)
}

// openCommitTagForm asks for a tag name for commit, then creates the tag.
func (a *app) openCommitTagForm(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.commitTagCommit = commit
	a.commitTagName = ""
	a.commitTagMessage = ""
	a.commitTagAnnotated = false
	a.showCommitTagForm = true
}

func (a *app) beginCommitTag() {
	name := strings.TrimSpace(a.commitTagName)
	if name == "" {
		return
	}
	commit := a.commitTagCommit
	annotated := a.commitTagAnnotated
	message := strings.TrimSpace(a.commitTagMessage)
	// The form is the decision, and a tag is removed with one click.
	a.beginRepositoryActionMessage(trf("Tagged %s as %s", commit.ShortHash, name), "",
		func(ctx context.Context, session repository.Session) error {
			return session.CreateTag(ctx, name, commit.Hash, message, annotated)
		}, func() {
			a.showCommitTagForm = false
			a.commitTagName = ""
			a.commitTagMessage = ""
			a.selectedTag = selectedTagIndex(a.snapshot.Tags, name)
		})
}

// openCommitBranchForm asks for a branch name to start at commit.
func (a *app) openCommitBranchForm(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.commitBranchCommit = commit
	a.commitBranchName = ""
	a.showCommitBranchForm = true
}

// beginCommitBranch creates the branch at the commit and checks it out, as
// "create a branch from here" does in Git clients.
func (a *app) beginCommitBranch() {
	name := strings.TrimSpace(a.commitBranchName)
	if name == "" {
		return
	}
	commit := a.commitBranchCommit
	a.askConfirm(confirmRequest{
		title:        "Create Branch",
		message:      trf("Create branch %s at %s and check it out?", name, commit.ShortHash),
		detail:       "The working tree switches to the new branch.",
		confirmLabel: "Create branch",
		run: func() {
			a.beginRepositoryActionMessage(trf("Checked out new branch %s", name), "",
				func(ctx context.Context, session repository.Session) error {
					if err := requireBranchRemoteSession(session).CreateBranch(ctx, name, commit.Hash); err != nil {
						return err
					}
					return requireBranchRemoteSession(session).CheckoutBranch(ctx, name)
				}, func() {
					a.showCommitBranchForm = false
					a.commitBranchName = ""
					a.selectedBranch = selectedBranchIndex(a.snapshot.Branches, name)
					a.syncBranchRow()
				})
		},
	})
}

// commitActionModals draws the small name forms the commit actions open, over
// the workspace.
func (a *app) commitActionModals() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_commits.go
}

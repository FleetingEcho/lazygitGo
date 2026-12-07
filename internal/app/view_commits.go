package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitHashRow keeps the copy action beside the value it copies. The hash
// yields the remaining width in a narrow pane rather than pushing the icon
// out of reach.
func (a *app) commitHashRow(commit repository.Commit, copyLabel string) {
	a.commitHashRowWith(commit, copyLabel, nil)
}

// commitHashRowWith is commitHashRow with a control at the row's right end.
func (a *app) commitHashRowWith(commit repository.Commit, copyLabel string, trailing func()) {
	c := ui.Current()
	muted := s.Palette.TextMuted
	a.keyboardBar("hash", ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)), func() {
		ui.Text(commit.Hash).Style(s.TextColor(muted), s.SingleLine(true), s.Shrink(1), s.MinWidth(0)).Tooltip(commit.Hash).Selectable()
		control := navButtonBase().Style(s.Padding(3), s.NoShrink(true)).Label(tr(copyLabel)).
			Tooltip(tr("Copy the full commit hash")).Disabled(a.actionBusy)
		barMember(control)
		control.Children(func() { ui.Icon(copyIcon).Style(s.FontSize(14), s.TextColor(muted)) })
		control.OnClick(func() {
			// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
			a.notifyCopied(c.Services(), "commit hash", commit.Hash)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if trailing != nil {
			ui.Box().Style(s.Grow(1))
			trailing()
		}
	})
}

// commitActionIcons is the action bar of a commit: reset the branch to it,
// tag it, branch from it, or cherry-pick it. Every button has a tooltip, so
// the glyphs are never a guess.
func (a *app) commitActionIcons(commit repository.Commit) {
	a.commitActionIconsWithHistory(commit, true)
}

// commitActionIconsWithHistory hides operations that move or rewrite the
// checked-out branch while the detail pane browses a different branch.
func (a *app) commitActionIconsWithHistory(commit repository.Commit, historyEditable bool) {
	button := func(label, tooltip string, icon *ui.SVG, disabled bool, run func()) {
		b := navButtonBase().Style(s.Padding(3))
		barMember(b)
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		clicked := b.Label(tr(label)).Tooltip(tr(tooltip)).Disabled(disabled || a.actionBusy).Clicked()
		b.Children(func() {
			ui.Icon(icon).Style(s.FontSize(14))
		})
		if clicked {
			run()
		}
	}
	if historyEditable {
		button("Reword this commit", "Change this commit's message without adding staged changes",
			editIcon, a.session == nil, func() {
				a.openCommitRewordForm(commit)
			})
	}
	button("Checkout this commit", "Check out this commit in detached HEAD mode",
		historyIcon, a.session == nil, func() {
			a.confirmCheckoutCommit(commit)
		})
	if historyEditable {
		button("Soft reset to this commit", "Soft reset: move the branch here, keep the changes staged",
			softResetIcon, a.session == nil, func() {
				a.confirmResetCommit(commit, repository.ResetSoft)
			})
		button("Mixed reset to this commit", "Mixed reset: move the branch here, keep the changes unstaged",
			mixedResetIcon, a.session == nil, func() {
				a.confirmResetCommit(commit, repository.ResetMixed)
			})
		button("Hard reset to this commit", "Hard reset: move the branch here and discard every change",
			hardResetIcon, a.session == nil, func() {
				a.confirmResetCommit(commit, repository.ResetHard)
			})
	}
	button("Create a tag here", "Create a tag at this commit", tagsIcon, a.session == nil, func() {
		a.openCommitTagForm(commit)
	})
	button("Create a branch here", "Create a branch at this commit and check it out",
		branchIcon, a.session == nil, func() {
			a.openCommitBranchForm(commit)
		})
	button("Cherry-pick this commit", "Cherry-pick this commit onto the current branch",
		cherryPickIcon, a.session == nil, func() {
			a.confirmCommitActionFor(commit, false)
		})
	button("Compare commit with HEAD", "H · Compare this commit with HEAD",
		compareIcon, a.session == nil, func() { a.compareCommit(commit, false) })
	button("Compare parent with commit", "Shift+H · Compare this commit's first parent with the commit",
		compareParentIcon, a.session == nil || len(commit.Parents) == 0, func() { a.compareCommit(commit, true) })
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// commitRowMenu adds the commit actions to a row's context menu, so they are
// reachable without the hover bar.
func (a *app) commitRowMenu(m *ui.Menu, commit repository.Commit, services ui.Services) {
	a.commitRowMenuWithHistory(m, commit, services, true)
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// commitRowMenuWithHistory includes actions that rewrite the checked-out
// branch only in a view of that branch's history. A different branch can be
// browsed without checkout, where its commits still support the commit-local
// actions but not a rebase or reset of the branch that happens to be current.
func (a *app) commitRowMenuWithHistory(m *ui.Menu, commit repository.Commit, services ui.Services, historyEditable bool) {
	if a.workspaceTab == sectionHistory || a.workspaceTab == sectionGraph {
		m.Submenu(tr("Custom Patch"), func(sub *ui.Menu) {
			sub.Item(tr("Add all files to Custom Patch")).Shortcut(a.menuKey("History and graph", ui.Ctrl, ui.KeyB)).Disabled(a.actionBusy).OnClick(func() {
				a.beginAddCustomPatchCommit(commit)
			})
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if len(a.customPatch.entries) > 0 && sub.Item(tr("Review Custom Patch")).Shortcut(a.menuKey("History and graph", ui.Shift, ui.KeyB)).Disabled(a.actionBusy).Chosen() {
				a.openCustomPatchBuilder()
			}
		})
		m.Item(tr("Toggle batch selection")).Shortcut(a.menuKey("History and graph", ui.Ctrl, ui.KeySpace)).Disabled(a.actionBusy).OnClick(func() {
			a.toggleCommitForBatch(commit)
		})
		if a.commitSelection[commit.Hash] {
			a.commitBatchMenu(m, services)
		}
		m.Separator()
	}

	// Always listed: an entry that vanishes leaves the user guessing, so a commit
	// that cannot be edited shows why instead.
	editReason := ""
	switch {
	case !historyEditable:
		editReason = tr("Only commits on the checked-out branch can be edited. Check out the branch that contains this commit first.")
	case a.snapshot.Operation != "":
		editReason = tr("Finish or abort the operation in progress first.")
	case a.snapshot.Branch == "":
		editReason = tr("HEAD is detached. Check out a branch to edit its commits.")
	}
	editItem := m.Item(tr("Edit commit message")).Disabled(a.actionBusy || editReason != "")
	if editReason != "" {
		editItem.Tooltip(editReason)
	}
	if editItem.Chosen() {
		a.openCommitRewordForm(commit)
	}
	m.Separator()

	m.Submenu(tr("Copy"), func(sub *ui.Menu) {
		sub.Item(tr("Copy commit hash")).OnClick(func() {
			a.notifyCopied(services, "commit hash", commit.Hash)
		})
		sub.Item(tr("Copy short hash")).OnClick(func() {
			a.notifyCopied(services, "short hash", commit.ShortHash)
		})
		sub.Item(tr("Copy subject")).OnClick(func() {
			a.notifyCopied(services, "subject", commit.Subject)
		})
		sub.Item(tr("Copy commit message")).Disabled(a.session == nil).OnClick(func() {
			a.copyCommitMessage(services, commit)
		})
		sub.Item(tr("Copy author")).Disabled(commit.AuthorName == "" && commit.AuthorEmail == "").OnClick(func() {
			a.notifyCopied(services, "author", strings.TrimSpace(commit.AuthorName+" <"+commit.AuthorEmail+">"))
		})
		sub.Separator()
		webURL := a.commitWebURL(commit)
		sub.Item(tr("Copy web URL")).Disabled(webURL == "").OnClick(func() {
			a.notifyCopied(services, "web URL", webURL)
		})
		sub.Item(tr("Copy patch")).Disabled(a.session == nil).OnClick(func() {
			a.copyCommitPatch(services, commit)
		})
	})
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
	if webURL := a.commitWebURL(commit); m.Item(tr("Open on remote")).Tooltip(webURL).Disabled(webURL == "").Chosen() {
		a.openWebPage(services, webURL)
	}
	if a.workspaceTab == sectionHistory || a.workspaceTab == sectionGraph {
		label, target := "Show in Graph", sectionGraph
		if a.workspaceTab == sectionGraph {
			label, target = "Show in History", sectionHistory
		}
		m.Item(tr(label)).Disabled(!a.sectionVisible(target)).OnClick(func() {
			a.showCommitInOtherView(commit)
		})
	}
	m.Item(tr("Show in Branches")).Disabled(a.session == nil || !a.sectionVisible(sectionBranches)).OnClick(func() {
		a.showCommitInBranches(commit)
	})
	m.Separator()
	if historyEditable {
		m.Submenu(tr("Rewrite history"), func(sub *ui.Menu) {
			markLabel := tr("Mark as base commit for rebase")
			if a.markedBaseCommit.Hash == commit.Hash {
				markLabel = tr("Cancel marked base commit")
			}
			sub.Item(markLabel).Disabled(a.actionBusy || a.snapshot.Operation != "").OnClick(func() {
				a.markRebaseBase(commit)
			})
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if a.markedBaseCommit.Hash != "" && sub.Item(tr("Open Rebase TODO")).Disabled(a.actionBusy).Chosen() {
				a.openRebaseWorkspace()
			}
			sub.Separator()
			sub.Item(tr("Edit commit (pause rebase)")).Shortcut(a.menuKey("History and graph", 0, ui.KeyE)).Disabled(a.actionBusy).OnClick(func() {
				a.confirmEditCommit(commit)
			})
			sub.Item(tr("Reword commit")).Disabled(a.actionBusy).OnClick(func() {
				a.openCommitRewordForm(commit)
			})
			sub.Item(tr("Change author…")).Disabled(a.actionBusy).OnClick(func() {
				a.openCommitAttributeForm(commit, commitAttributeAuthor)
			})
			sub.Item(tr("Reset author to me")).Disabled(a.actionBusy).OnClick(func() {
				a.confirmResetCommitAuthor(commit)
			})
			sub.Item(tr("Add co-author…")).Disabled(a.actionBusy).OnClick(func() {
				a.openCommitAttributeForm(commit, commitAttributeCoAuthor)
			})
			sub.Item(tr("Drop commit")).Shortcut(a.menuKey("History and graph", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(func() {
				a.confirmDropCommit(commit)
			})
			sub.Separator()
			sub.Item(tr("Amend with staged changes")).Shortcut(a.menuKey("History and graph", ui.Shift, ui.KeyA)).Disabled(a.actionBusy).OnClick(func() {
				a.confirmAmendCommit(commit)
			})
			sub.Item(tr("Create fixup commit from staged changes")).Disabled(a.actionBusy).OnClick(func() {
				a.confirmCreateFixupCommit(commit)
			})
			sub.Item(tr("Apply fixups from this commit through HEAD")).Disabled(a.actionBusy).OnClick(func() {
				a.confirmApplyFixupCommits(commit)
			})
			sub.Separator()
			sub.Item(tr("Squash into older commit")).Shortcut(a.menuKey("History and graph", 0, ui.KeyS)).Disabled(a.actionBusy).OnClick(func() {
				a.confirmCombineCommit(commit, repository.CombineSquash)
			})
			sub.Item(tr("Fixup into older commit")).Shortcut(a.menuKey("History and graph", 0, ui.KeyF)).Disabled(a.actionBusy).OnClick(func() {
				a.confirmCombineCommit(commit, repository.CombineFixup)
			})
			sub.Separator()
			sub.Item(tr("Move commit toward HEAD")).Shortcut(a.menuKey("History and graph", ui.Ctrl, ui.KeyK)).Disabled(a.actionBusy).OnClick(func() {
				a.confirmMoveCommit(commit, repository.MoveCommitNewer)
			})
			sub.Item(tr("Move commit toward older history")).Shortcut(a.menuKey("History and graph", ui.Ctrl, ui.KeyJ)).Disabled(a.actionBusy).OnClick(func() {
				a.confirmMoveCommit(commit, repository.MoveCommitOlder)
			})
		})
	}
	m.Item(tr("Checkout to this commit (detached)")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmCheckoutCommit(commit)
	})
	m.Item(tr("Checkout as a new branch")).Disabled(a.actionBusy).OnClick(func() {
		a.checkoutCommitAsBranch(commit)
	})
	if historyEditable {
		m.Submenu(tr("Reset"), func(sub *ui.Menu) {
			if a.canUndoLatestCommit(commit) {
				sub.Item(tr("Undo latest commit and keep changes staged")).Disabled(a.actionBusy).OnClick(func() {
					a.confirmUndoLatestCommit(commit, repository.ResetSoft)
				})
				sub.Item(tr("Undo latest commit and keep changes unstaged")).Disabled(a.actionBusy).OnClick(func() {
					a.confirmUndoLatestCommit(commit, repository.ResetMixed)
				})
				sub.Separator()
			}
			sub.Item(tr("Soft reset to this commit")).Disabled(a.actionBusy).OnClick(func() {
				a.confirmResetCommit(commit, repository.ResetSoft)
			})
			sub.Item(tr("Mixed reset to this commit")).Disabled(a.actionBusy).OnClick(func() {
				a.confirmResetCommit(commit, repository.ResetMixed)
			})
			sub.Item(tr("Hard reset to this commit")).Disabled(a.actionBusy).OnClick(func() {
				a.confirmResetCommit(commit, repository.ResetHard)
			})
		})
	}
	m.Separator()
	m.Submenu(tr("Create"), func(sub *ui.Menu) {
		sub.Item(tr("Create a tag here")).Disabled(a.actionBusy).OnClick(func() {
			a.openCommitTagForm(commit)
		})
		sub.Item(tr("Create a branch here")).Disabled(a.actionBusy).OnClick(func() {
			a.openCommitBranchForm(commit)
		})
		sub.Item(tr("Create worktree here")).Disabled(a.actionBusy).OnClick(func() {
			a.beginWorktreeAtCommit(commit)
		})
		sub.Item(tr("Export as mailbox patch")).Disabled(a.actionBusy).OnClick(func() {
			a.openExportPatchForm([]repository.Commit{commit})
		})
	})
	m.Submenu(tr("Bisect"), func(sub *ui.Menu) {
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if a.snapshot.Bisect != nil && a.snapshot.Bisect.Active {
			sub.Item(tr("Mark commit good (bisect)")).Disabled(a.actionBusy).OnClick(func() {
				a.confirmBisectMark("good", commit.Hash)
			})
			sub.Item(tr("Mark commit bad (bisect)")).Shortcut(a.menuKey("History and graph", 0, ui.KeyB)).Disabled(a.actionBusy).OnClick(func() {
				a.confirmBisectMark("bad", commit.Hash)
			})
			sub.Item(tr("Skip commit (bisect)")).Shortcut(a.menuKey("History and graph", 0, ui.KeyK)).Disabled(a.actionBusy).OnClick(func() {
				a.confirmBisectMark("skip", commit.Hash)
			})
		} else if sub.Item(tr("Start bisect from this commit")).Shortcut(a.menuKey("History and graph", 0, ui.KeyB)).Disabled(a.actionBusy).Chosen() {
			a.openBisectStartForm(commit)
		}
	})
	m.Separator()
	m.Item(tr("Cherry-pick onto current branch")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmCommitActionFor(commit, false)
	})
	m.Item(tr("Revert commit")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmCommitActionFor(commit, true)
	})
	m.Separator()
	m.Submenu(tr("Compare"), func(sub *ui.Menu) {
		sub.Item(tr("Compare commit with HEAD")).Shortcut(a.menuKey("History and graph", 0, ui.KeyH)).Disabled(a.session == nil).OnClick(func() {
			a.compareCommit(commit, false)
		})
		sub.Item(tr("Compare first parent with commit")).Shortcut(a.menuKey("History and graph", ui.Shift, ui.KeyH)).
			Disabled(a.session == nil || len(commit.Parents) == 0).OnClick(func() {
			a.compareCommit(commit, true)
		})
	})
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
	// The question a form's submit asked is drawn over the workspace instead
	// of the form, so the two overlays never compete for the click that
	// answers it; cancelling brings the form back as it was.
	c := ui.Current()
	if a.confirm != nil {
		return
	}
	if a.commitAttribute.open {
		a.commitAttributeModal()
		return
	}
	if a.showCommitRewordForm {
		a.commitRewordModal()
		return
	}
	if !a.showCommitTagForm && !a.showCommitBranchForm {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(480), s.MaxWidth(s.Percent(92)), s.Padding(20), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.showCommitTagForm {
					commit := a.commitTagCommit
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(tagsIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
							ui.Text(tr("Create a tag")).Style(s.FontSize(17), s.FontWeight(s.Bold))
							ui.Textf(tr("at %s · %s"), commit.ShortHash, commit.Subject).
								Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true)).Tooltip(commit.Subject)
						})
						iconButton("Close the tag form", "Escape", closeIcon, false, func() {
							a.showCommitTagForm = false
						})
					})
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.commitTagName in a *ui.Signal and pass it
					recordedField(ui.TextInput(&a.commitTagName)).Label(tr("Tag name")).Placeholder(tr("v1.2.0"))
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.commitTagAnnotated in a *ui.Signal and pass it
					recordedInput(ui.Checkbox(&a.commitTagAnnotated, tr("Annotated tag")))
					if a.commitTagAnnotated {
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.commitTagMessage in a *ui.Signal and pass it
						recordedField(ui.TextInput(&a.commitTagMessage)).Label(tr("Tag message"))
					}
					ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
						// TODO(mygo 1.0): this handler changes a.showCommitTagForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
							a.showCommitTagForm = false
						})
						invalid := strings.TrimSpace(a.commitTagName) == "" ||
							(a.commitTagAnnotated && strings.TrimSpace(a.commitTagMessage) == "")
						navPrimaryButton(tr("Create tag")).Disabled(a.actionBusy || invalid).OnClick(func() {
							a.beginCommitTag()
						})
					})
				} else {
					commit := a.commitBranchCommit
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(branchIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
							ui.Text(tr("Create a branch here")).Style(s.FontSize(17), s.FontWeight(s.Bold))
							ui.Textf(tr("start at %s · %s"), commit.ShortHash, commit.Subject).
								Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true)).Tooltip(commit.Subject)
						})
						iconButton("Close the branch form", "Escape", closeIcon, false, func() {
							a.showCommitBranchForm = false
						})
					})
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.commitBranchName in a *ui.Signal and pass it
					recordedField(ui.TextInput(&a.commitBranchName)).Label(tr("Branch name")).Placeholder(tr("feature/my-work"))
					ui.Text(tr("The branch is created at this commit and checked out.")).
						Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
						// TODO(mygo 1.0): this handler changes a.showCommitBranchForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
							a.showCommitBranchForm = false
						})
						navPrimaryButton(tr("Create and checkout")).
							Disabled(a.actionBusy || strings.TrimSpace(a.commitBranchName) == "").OnClick(func() {
							a.beginCommitBranch()
						})
					})
				}
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.showCommitTagForm, a.showCommitBranchForm = false, false
			}
		})
	})
}

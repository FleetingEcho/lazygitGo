package app

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) selectedCommitsForBatch() []repository.Commit {
	if !a.commitSelectionMode {
		return nil
	}
	var selected []repository.Commit
	for _, commit := range a.visibleCommits() {
		if a.commitSelection[commit.Hash] {
			selected = append(selected, commit)
		}
	}
	return selected
}

// commitListElement highlights checked commits without changing the list's
// detail cursor, clicks or keyboard behavior. Batch rows get visible breathing
// room; ordinary history keeps its original compact layout.
func (a *app) commitListElement(commits []repository.Commit) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/commit_selection.go
	return *new(ui.Element)
}

// cancelCommitSelection leaves batch mode and discards every checked commit;
// the independent commit-detail cursor stays where it is.
func (a *app) cancelCommitSelection() {
	a.commitSelectionMode = false
	a.commitSelection = nil
}

// commitSelectionModeButton reveals the commit checkboxes only while batch
// selection is wanted. Leaving the mode also clears its selection, so hidden
// commits can never be acted on accidentally.
func (a *app) commitSelectionModeButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/commit_selection.go
}

func (a *app) commitSelectionCheckbox(commit repository.Commit) {
	// uiport: stub. Original: git show a64f6cf:internal/app/commit_selection.go
}

// toggleCommitForBatch also enters selection mode for the context menu and
// Ctrl+Space, keeping those alternatives usable without the toolbar button.
func (a *app) toggleCommitForBatch(commit repository.Commit) {
	a.commitSelectionMode = true
	if a.commitSelection == nil {
		a.commitSelection = map[string]bool{}
	}
	a.commitSelection[commit.Hash] = !a.commitSelection[commit.Hash]
}

func (a *app) commitSelectionBar() {
	// uiport: stub. Original: git show a64f6cf:internal/app/commit_selection.go
}

func (a *app) commitBatchMenu(m *ui.Menu, services uiServices) {
	selected := a.selectedCommitsForBatch()
	if len(selected) == 0 {
		return
	}
	m.Item(tr("Cherry-pick selected commits")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmBatchCommits("", true)
	})
	m.Item(tr("Export selected commits as mailbox patches")).Disabled(a.actionBusy).OnClick(func() {
		a.openExportPatchForm(selected)
	})
	m.Item(tr("Revert selected commits")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmRevertSelectedCommits()
	})
	m.Separator()
	m.Item(tr("Copy selected commit hashes")).OnClick(func() {
		hashes := make([]string, 0, len(selected))
		for _, commit := range selected {
			hashes = append(hashes, commit.Hash)
		}
		a.notifyCopied(services, "commit hashes", strings.Join(hashes, "\n"))
	})
	m.Item(tr("Copy selected commits as a list")).OnClick(func() {
		lines := make([]string, 0, len(selected))
		for _, commit := range selected {
			lines = append(lines, commit.ShortHash+" "+commit.Subject)
		}
		a.notifyCopied(services, "commit list", strings.Join(lines, "\n"))
	})
	m.Item(tr("Tag selected commits…")).Disabled(a.actionBusy).OnClick(func() {
		a.openBatchCommitAttributeForm(commitAttributeTagPrefix)
	})
	m.Separator()
	m.Item(tr("Add co-author to selected commits…")).Disabled(a.actionBusy).OnClick(func() {
		a.openBatchCommitAttributeForm(commitAttributeCoAuthor)
	})
	m.Item(tr("Change author of selected commits…")).Disabled(a.actionBusy).OnClick(func() {
		a.openBatchCommitAttributeForm(commitAttributeAuthor)
	})
	m.Item(tr("Reset author of selected commits")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmResetBatchCommitAuthor()
	})
	m.Separator()
	for _, entry := range []struct {
		label  string
		action repository.CommitRangeAction
	}{
		{"Squash selected commits", repository.RangeSquash},
		{"Fixup selected commits", repository.RangeFixup},
		{"Move selected commits toward HEAD", repository.RangeMoveNewer},
		{"Move selected commits toward older history", repository.RangeMoveOlder},
		{"Drop selected commits", repository.RangeDrop},
	} {
		m.Item(tr(entry.label)).Disabled(a.actionBusy || len(selected) < 2).OnClick(func() {
			a.confirmBatchCommits(entry.action, false)
		})
	}
}

// confirmRevertSelectedCommits adds one commit that undoes each selected
// commit, newest first, so a later change is not reverted onto its base.
func (a *app) confirmRevertSelectedCommits() {
	selected := a.selectedCommitsForBatch()
	if a.actionBusy || a.session == nil || len(selected) == 0 {
		return
	}
	lines := make([]string, 0, len(selected))
	for _, commit := range selected {
		lines = append(lines, commit.ShortHash+" "+commit.Subject)
	}
	a.askConfirm(confirmRequest{
		title: "Revert Selected Commits", message: trf("Revert %d selected commits?", len(selected)),
		detail:       strings.Join(lines, "\n") + "\n\n" + tr("A new commit undoes each one, newest first. If a conflict occurs, resolve it and continue, or abort the operation."),
		confirmLabel: "Revert",
		run: func() {
			a.beginRepositoryActionMessage(trf("Reverted %d commits", len(selected)), "", func(ctx context.Context, s repository.Session) error {
				return requireHistorySession(s).RevertCommits(ctx, selected)
			}, func() { a.commitSelection = nil })
		},
	})
}

func (a *app) confirmBatchCommits(action repository.CommitRangeAction, cherry bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	selected := a.selectedCommitsForBatch()
	if len(selected) == 0 {
		return
	}
	lines := make([]string, 0, len(selected))
	for _, commit := range selected {
		lines = append(lines, commit.ShortHash+" "+commit.Subject)
	}
	label := "Cherry-pick selected commits"
	if !cherry {
		label = map[repository.CommitRangeAction]string{
			repository.RangeSquash:    "Squash selected commits",
			repository.RangeFixup:     "Fixup selected commits",
			repository.RangeDrop:      "Drop selected commits",
			repository.RangeMoveNewer: "Move selected commits toward HEAD",
			repository.RangeMoveOlder: "Move selected commits toward older history",
		}[action]
	}
	detail := tr("Rewriting requires consecutive commits on the current branch. Squash and fixup keep the oldest selected commit; fixup keeps only its message. Later commits receive new hashes.")
	if cherry {
		detail = tr("Commits are applied oldest first. If a conflict occurs, resolve it and continue, or abort the operation.")
	}
	a.askConfirm(confirmRequest{
		title: "Batch Commit Action", message: trf("Apply this action to %d selected commits?", len(selected)),
		detail:       tr(label) + "\n" + strings.Join(lines, "\n") + "\n\n" + detail,
		confirmLabel: "Apply", destructive: !cherry,
		run: func() {
			a.beginRepositoryActionMessage(tr("Applied batch commit action"), "", func(ctx context.Context, s repository.Session) error {
				if cherry {
					return requireHistorySession(s).CherryPickCommits(ctx, selected)
				}
				return requireHistorySession(s).EditCommitRange(ctx, selected, action)
			}, func() { a.commitSelection = nil })
		},
	})
}

func (a *app) confirmForcePushWithLease() {
	if a.actionBusy || a.session == nil || a.snapshot.Branch == "" {
		return
	}
	branch := a.snapshot.Branch
	a.askConfirm(confirmRequest{
		title: "Force Push with Lease", message: trf("Force-push %s with a lease?", branch),
		detail:       tr("This replaces published branch history. Git refuses if the remote branch differs from your remote-tracking reference. Review fetched changes before confirming."),
		confirmLabel: "Force push with lease", destructive: true,
		run: func() {
			a.beginRepositoryActionMessage(tr("Force-pushed the branch with a lease"), "", func(ctx context.Context, s repository.Session) error {
				return requireBranchRemoteSession(s).ForcePushWithLease(ctx)
			}, nil)
		},
	})
}

func (a *app) toggleSelectedCommitForBatch() {
	if a.actionBusy {
		return
	}
	if commit, ok := a.selectedVisibleCommit(); ok {
		a.toggleCommitForBatch(commit)
	}
}

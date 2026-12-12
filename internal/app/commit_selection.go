package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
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

// commitListElement is the commit list History and the Graph share. Checked
// commits are highlighted without changing the list's detail cursor, clicks or
// keyboard behavior. Batch rows get visible breathing room; ordinary history
// keeps its original compact layout.
func (a *app) commitListElement(row func(repository.Commit, ui.ListRow)) {
	ui.DynamicOn(live(func() bool { return a.commitSelectionMode }), func(batch bool) {
		a.commitList.RowHighlighted = nil
		if batch {
			a.commitList.RowHighlighted = func(index int) bool {
				commits := a.visibleCommits()
				return index >= 0 && index < len(commits) && a.commitSelection[commits[index].Hash]
			}
		}
		list := a.keyboardList(&a.commitList, a.visibleCommits, commitRowKey,
			func(item repository.Commit, r ui.ListRow) { row(item, r) })
		list.Style(s.Grow(1), s.MinHeight(0))
		if batch {
			list.Style(s.Gap(4))
		}
	})
}

// commitRowIdentity is what a commit row shows that can change.
type commitRowIdentity struct{ hash, subject, author, tags string }

func commitRowKey(commit repository.Commit) commitRowIdentity {
	return commitRowIdentity{commit.Hash, commit.Subject, commit.AuthorName, strings.Join(commit.Tags, "\n")}
}

// cancelCommitSelection leaves batch mode and discards every checked commit;
// the independent commit-detail cursor stays where it is.
func (a *app) cancelCommitSelection() {
	a.commitList.keepPlace()
	a.commitSelectionMode = false
	a.commitSelection = nil
}

// commitSelectionModeButton reveals the commit checkboxes only while batch
// selection is wanted. Leaving the mode also clears its selection, so hidden
// commits can never be acted on accidentally.
func (a *app) commitSelectionModeButton() {
	on := liveBool(func() bool { return a.commitSelectionMode })
	button := navButton("").Label(tr("Select multiple commits")).Tooltip(tr("Show or hide commit selection checkboxes")).
		Disabled(liveBool(func() bool { return a.actionBusy }))
	button.Style(s.Padding(3, 5), restyled(func(t *ui.Theme) s.Attr {
		if on() {
			return s.Background(t.Accent.Alpha(0.14))
		}
		return s.Hover(s.Background(t.SurfaceHover))
	}))
	button.OnClick(handler(func() {
		if a.commitSelectionMode {
			a.cancelCommitSelection()
		} else {
			a.commitList.keepPlace()
			a.commitSelectionMode = true
		}
	}))
	button.Children(func() {
		// While the mode is on, the button leaves it: an X says so.
		ui.DynamicOn(on, func(active bool) {
			if active {
				ui.Icon(closeIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
				return
			}
			ui.Icon(selectCommitsIcon).Style(s.FontSize(13))
		})
	})
}

func (a *app) commitSelectionCheckbox(commit repository.Commit) {
	ui.Show(live(func() bool { return a.commitSelectionMode }), func() {
		checked := bindFunc(func() bool { return a.commitSelection[commit.Hash] }, func(on bool) {
			if a.commitSelection[commit.Hash] != on {
				a.toggleCommitForBatch(commit)
			}
		})
		recordedInput(ui.Checkbox(checked, "")).Label(tr("Select commit for batch actions")).
			Disabled(liveBool(func() bool { return a.actionBusy }))
	})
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
	ui.Show(live(func() bool { return a.commitSelectionMode }), func() {
		count := func() int { return len(a.selectedCommitsForBatch()) }
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(live(func() string { return trf("%d selected", count()) })).Style(s.SingleLine(true), s.Grow(1))
			services := currentServices()
			batch := compactTextButton(navButton(tr("Batch actions")))
			batch.PopoverMenuButton(func(m *ui.Menu) { a.commitBatchMenu(m, services) })
			keepStopArrows(batch)
			batch.Disabled(liveBool(func() bool { return a.actionBusy || count() == 0 }))
			iconButton("Clear selection", "Exit batch selection and clear every selected commit", closeIcon,
				func() bool { return a.actionBusy }, a.cancelCommitSelection)
		})
	})
}

func (a *app) commitBatchMenu(m *ui.Menu, services uiServices) {
	selected := a.selectedCommitsForBatch()
	if len(selected) == 0 {
		return
	}
	m.Item(tr("Cherry-pick selected commits")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmBatchCommits("", true)
	}))
	m.Item(tr("Export selected commits as mailbox patches")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.openExportPatchForm(selected)
	}))
	m.Item(tr("Revert selected commits")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmRevertSelectedCommits()
	}))
	m.Separator()
	m.Item(tr("Copy selected commit hashes")).OnClick(handler(func() {
		hashes := make([]string, 0, len(selected))
		for _, commit := range selected {
			hashes = append(hashes, commit.Hash)
		}
		a.notifyCopied(services, "commit hashes", strings.Join(hashes, "\n"))
	}))
	m.Item(tr("Copy selected commits as a list")).OnClick(handler(func() {
		lines := make([]string, 0, len(selected))
		for _, commit := range selected {
			lines = append(lines, commit.ShortHash+" "+commit.Subject)
		}
		a.notifyCopied(services, "commit list", strings.Join(lines, "\n"))
	}))
	m.Item(tr("Tag selected commits…")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.openBatchCommitAttributeForm(commitAttributeTagPrefix)
	}))
	m.Separator()
	m.Item(tr("Add co-author to selected commits…")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.openBatchCommitAttributeForm(commitAttributeCoAuthor)
	}))
	m.Item(tr("Change author of selected commits…")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.openBatchCommitAttributeForm(commitAttributeAuthor)
	}))
	m.Item(tr("Reset author of selected commits")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmResetBatchCommitAuthor()
	}))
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
		m.Item(tr(entry.label)).Disabled(a.actionBusy || len(selected) < 2).OnClick(handler(func() {
			a.confirmBatchCommits(entry.action, false)
		}))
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

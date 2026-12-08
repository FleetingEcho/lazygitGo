package app

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Batch selection on the Branches page: checkboxes on the local and remote
// rows, a bar that counts what is chosen, and delete actions over the set.
// Every deletion asks first and names the branches it will remove.

// selectedLocalBranches are the checked local branches, in list order.
func (a *app) selectedLocalBranches() []repository.Branch {
	if !a.branchSelectionMode {
		return nil
	}
	var selected []repository.Branch
	for _, branch := range a.snapshot.Branches {
		if a.branchSelection[branch.Name] {
			selected = append(selected, branch)
		}
	}
	return selected
}

// selectedRemoteBranches are the checked remote branches, in list order.
func (a *app) selectedRemoteBranches() []remoteBranchEntry {
	if !a.branchSelectionMode {
		return nil
	}
	var selected []remoteBranchEntry
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			entry := remoteBranchEntry{remote: remote, branch: branch}
			if branch.Name != "HEAD" && a.remoteBranchSelection[entry.ref()] {
				selected = append(selected, entry)
			}
		}
	}
	return selected
}

func (a *app) branchSelectionCount() int {
	return len(a.selectedLocalBranches()) + len(a.selectedRemoteBranches())
}

// cancelBranchSelection leaves batch mode and forgets every checked branch.
func (a *app) cancelBranchSelection() {
	a.branchSelectionMode = false
	a.branchSelection = nil
	a.remoteBranchSelection = nil
}

// toggleBranchForBatch also enters batch mode, so the context menu works
// without the toolbar button.
func (a *app) toggleBranchForBatch(name string) {
	a.branchSelectionMode = true
	if a.branchSelection == nil {
		a.branchSelection = map[string]bool{}
	}
	a.branchSelection[name] = !a.branchSelection[name]
}

func (a *app) toggleRemoteBranchForBatch(ref string) {
	a.branchSelectionMode = true
	if a.remoteBranchSelection == nil {
		a.remoteBranchSelection = map[string]bool{}
	}
	a.remoteBranchSelection[ref] = !a.remoteBranchSelection[ref]
}

// branchSelectionModeButton shows or hides the checkboxes. Hiding them also
// clears the selection, so a branch that cannot be seen is never acted on.
func (a *app) branchSelectionModeButton() {
	button := navButton("").Style(s.Padding(3, 5))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr("Select multiple branches")).
		Tooltip(tr("Show or hide branch selection checkboxes")).Disabled(a.actionBusy).Clicked()
	button.Children(func() {
		// While the mode is on, the button leaves it: an X says so.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.branchSelectionMode {
			ui.Icon(closeIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
			return
		}
		ui.Icon(selectCommitsIcon).Style(s.FontSize(13))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if a.branchSelectionMode {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.Accent.Alpha(0.14))
	} else if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	if clicked {
		if a.branchSelectionMode {
			a.cancelBranchSelection()
		} else {
			a.branchSelectionMode = true
		}
	}
}

func (a *app) branchSelectionCheckbox(key string, selected bool, toggle func()) {
	c := ui.Current()
	if !a.branchSelectionMode {
		return
	}
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key("batch:" + key)
	// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep selected in a *ui.Signal and pass it
	recordedInput(ui.Checkbox(&selected, "")).Label(tr("Select branch for batch actions")).Disabled(a.actionBusy).OnClick(toggle)
}

// branchSelectionBar counts the chosen branches and offers the batch actions.
func (a *app) branchSelectionBar() {
	if !a.branchSelectionMode {
		return
	}
	count := a.branchSelectionCount()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(trf("%d selected", count)).Style(s.SingleLine(true), s.Grow(1))
		batch := compactTextButton(navButton(tr("Batch actions")))
		batch.PopoverMenuButton(func(m *ui.Menu) { a.branchBatchMenu(m) })
		batch.Disabled(a.actionBusy || count == 0)
		iconButton("Clear selection", "Exit batch selection and clear every selected branch", closeIcon, a.actionBusy, a.cancelBranchSelection)
	})
}

func (a *app) branchBatchMenu(m *ui.Menu) {
	local, remote := a.deletableSelectedBranches(), a.selectedRemoteBranches()
	m.Item(tr("Delete selected branches")).Disabled(a.actionBusy || len(local) == 0).OnClick(func() {
		a.confirmDeleteSelectedBranches(false)
	})
	m.Item(tr("Force delete selected branches")).Disabled(a.actionBusy || len(local) == 0).OnClick(func() {
		a.confirmDeleteSelectedBranches(true)
	})
	m.Separator()
	m.Item(tr("Delete selected remote branches")).Disabled(a.actionBusy || len(remote) == 0).OnClick(func() {
		a.confirmDeleteSelectedRemoteBranches()
	})
}

// deletableSelectedBranches are the checked local branches except the
// checked-out one, which Git will not delete.
func (a *app) deletableSelectedBranches() []repository.Branch {
	var out []repository.Branch
	for _, branch := range a.selectedLocalBranches() {
		if !branch.Head {
			out = append(out, branch)
		}
	}
	return out
}

// branchNameList names what a confirmation is about, without letting a long
// selection grow the dialog without bound.
func branchNameList(names []string) string {
	const shown = 12
	if len(names) <= shown {
		return strings.Join(names, "\n")
	}
	return strings.Join(names[:shown], "\n") + "\n" + trf("…and %d more", len(names)-shown)
}

func (a *app) confirmDeleteSelectedBranches(force bool) {
	branches := a.deletableSelectedBranches()
	if len(branches) == 0 || a.actionBusy || a.session == nil {
		return
	}
	names := make([]string, 0, len(branches))
	for _, branch := range branches {
		names = append(names, branch.Name)
	}
	skippedCurrent := len(a.selectedLocalBranches()) != len(branches)
	title, label := "Delete Branches", "Delete"
	message := trf("Delete %d branch%s?", len(names), pluralS(len(names)))
	note := "Branches that are not fully merged are kept; the others are deleted."
	done := trf("Deleted %d branch%s", len(names), pluralS(len(names)))
	if force {
		title, label = "Force Delete Branches", "Force delete"
		message = trf("Force delete %d branch%s?", len(names), pluralS(len(names)))
		note = "Commits that are not merged into HEAD or its upstream are discarded with each branch."
		done = trf("Force deleted %d branch%s", len(names), pluralS(len(names)))
	}
	detail := branchNameList(names) + "\n\n" + tr(note)
	if skippedCurrent {
		detail += "\n" + tr("The checked-out branch is skipped.")
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      message,
		detail:       detail,
		confirmLabel: label,
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(done, "", func(ctx context.Context, session repository.Session) error {
				var failures []string
				for _, name := range names {
					if err := requireBranchRemoteSession(session).DeleteBranch(ctx, name, force); err != nil {
						failures = append(failures, name+": "+safeError(err))
					}
				}
				return batchDeleteError("branch", len(names), failures)
			}, a.cancelBranchSelection)
		},
	})
}

func (a *app) confirmDeleteSelectedRemoteBranches() {
	entries := a.selectedRemoteBranches()
	if len(entries) == 0 || a.actionBusy || a.session == nil {
		return
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.ref())
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Remote Branches",
		message:      trf("Delete %d remote branch%s?", len(entries), pluralS(len(entries))),
		detail:       branchNameList(names) + "\n\n" + tr("This deletes the branches on the remote. Local branches are kept, but anyone tracking them will lose them."),
		confirmLabel: "Delete remote branches",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted %d remote branch%s", len(entries), pluralS(len(entries))), "",
				func(ctx context.Context, session repository.Session) error {
					var failures []string
					for _, entry := range entries {
						if err := requireBranchRemoteSession(session).DeleteRemoteBranch(ctx, entry.remote.Name, entry.branch.Name); err != nil {
							failures = append(failures, entry.ref()+": "+safeError(err))
						}
					}
					return batchDeleteError("remote branch", len(entries), failures)
				}, a.cancelBranchSelection)
		},
	})
}

// batchDeleteError reports the deletions Git refused, each with its own reason,
// so a branch checked out in a worktree and an unmerged one read differently.
// The others were deleted: one failure does not stop the rest.
func batchDeleteError(kind string, total int, failures []string) error {
	if len(failures) == 0 {
		return nil
	}
	return fmt.Errorf("could not delete %d of %d %ss; the rest were deleted:\n%s",
		len(failures), total, kind, strings.Join(failures, "\n"))
}

package app

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) beginCreateWorktree() {
	path := strings.TrimSpace(a.worktreePath)
	base := strings.TrimSpace(a.worktreeBase)
	branch := strings.TrimSpace(a.worktreeBranch)
	detach := a.worktreeDetach || a.worktreeTemporary
	if detach {
		branch = ""
	}
	if a.worktreeGuessRemote || a.worktreeOrphan {
		base = ""
	}
	options := repository.WorktreeCreateOptions{
		Path: path, Base: base, Branch: branch, Detach: detach,
		Force: a.worktreeForce, Track: a.worktreeTrack, GuessRemote: a.worktreeGuessRemote,
		Lock: a.worktreeLock, LockReason: a.worktreeLockReason,
		Orphan: a.worktreeOrphan, NoCheckout: a.worktreeNoCheckout,
		SparsePaths: splitWorktreePaths(a.worktreeSparsePaths),
	}
	a.beginRepositoryActionMessage(trf("Added worktree at %s", path), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).CreateWorktree(ctx, options)
		}, func() {
			a.selectedWorktree = selectedWorktreeIndex(a.snapshot.Worktrees, path)
			a.syncWorktreeRow()
			a.worktreePath = ""
			a.worktreeBase = ""
			a.worktreeBranch = ""
			a.worktreeDetach = false
			a.worktreeForce = false
			a.worktreeTrack = false
			a.worktreeGuessRemote = false
			a.worktreeLock = false
			a.worktreeLockReason = ""
			a.worktreeOrphan = false
			a.worktreeNoCheckout = false
			a.worktreeSparsePaths = ""
			a.worktreeTemporary = false
			a.showWorktreeForm = false
		})
}

func (a *app) worktreeRefOptions() []string {
	options := []string{"HEAD"}
	seen := map[string]bool{"HEAD": true}
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value] = true
			options = append(options, value)
		}
	}
	for _, branch := range a.snapshot.Branches {
		add("refs/heads/" + branch.Name)
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			add("refs/remotes/" + remote.Name + "/" + branch.Name)
		}
	}
	for _, tag := range a.snapshot.Tags {
		add("refs/tags/" + tag.Name)
	}
	return options
}

func worktreePathSlug(value string) string {
	value = strings.Trim(strings.TrimSpace(value), "/\\")
	value = strings.NewReplacer("/", "-", "\\", "-", " ", "-", ":", "-").Replace(value)
	if value == "" || value == "HEAD" {
		return "worktree"
	}
	return value
}

func (a *app) suggestedWorktreePath() string {
	name := strings.TrimSpace(a.worktreeBranch)
	if name == "" {
		name = strings.TrimSpace(a.worktreeBase)
	}
	if a.worktreeTemporary {
		name = "tmp-" + worktreePathSlug(name)
	}
	name = worktreePathSlug(name)
	if a.location.IsRemote() {
		root := path.Clean(a.snapshot.Root)
		return path.Join(path.Dir(root), path.Base(root)+"-"+name)
	}
	root := filepath.Clean(a.snapshot.Root)
	return filepath.Join(filepath.Dir(root), filepath.Base(root)+"-"+name)
}

func (a *app) beginTemporaryWorktree() {
	a.worktreeBase = "HEAD"
	a.worktreeTemporary = true
	a.worktreeDetach = false
	a.worktreeOrphan = false
	a.worktreeBranch = ""
	a.worktreePath = a.suggestedWorktreePath()
	a.showWorktreeForm = true
}

func (a *app) openSelectedWorktree() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	a.openWorktree(a.snapshot.Worktrees[a.selectedWorktree])
}

func (a *app) openSelectedWorktreeInTab() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing || worktree.Current || a.openTab == nil {
		return
	}
	a.openTab(a.worktreeOpenPath(worktree.Path), openGitOnly)
}

func (a *app) selectedWorktreeValue() (repository.Worktree, bool) {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return repository.Worktree{}, false
	}
	return a.displayedWorktrees()[a.selectedWorktree], true
}

func (a *app) openSelectedWorktreeInEditor() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing {
		return
	}
	if a.location.IsRemote() {
		a.openWorktree(worktree)
		return
	}
	a.launchEditor(worktree.Path, 0)
}

func (a *app) revealSelectedWorktree() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing || a.location.IsRemote() {
		return
	}
	revealCodeItemInFolder(worktree.Path)
}

func (a *app) openSelectedWorktreeTerminal() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing {
		return
	}
	if worktree.Current {
		a.openTerminal()
		return
	}
	if a.openTerminalTab != nil {
		a.openTerminalTab(a.worktreeOpenPath(worktree.Path))
		return
	}
	// Standalone local apps retain the system-terminal fallback due to no
	// owning tab. Remote opens keep their previous in-app behavior.
	if a.location.IsRemote() {
		a.openWorktree(worktree)
		return
	}
	a.openWorktreeSystemTerminal(worktree)
}

func (a *app) openSelectedWorktreeSystemTerminal() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing || a.location.IsRemote() {
		return
	}
	a.openWorktreeSystemTerminal(worktree)
}

func (a *app) openWorktreeSystemTerminal(worktree repository.Worktree) {
	if err := launchWorktreeTerminal(worktree.Path); err != nil {
		a.notify("error", "Could not open terminal", safeError(err))
	}
}

func (a *app) compareSelectedWorktree() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.StatusDeferred || strings.TrimSpace(worktree.Head) == "" {
		return
	}
	dirty := worktree.Staged+worktree.Modified+worktree.Untracked > 0
	reader, hasState := a.session.(worktreeStateSession)
	if !dirty || !hasState || worktree.Missing {
		a.openCompare()
		a.compare.from = "HEAD"
		a.compare.to = worktree.Head
		a.beginCompare()
		return
	}
	// A worktree with uncommitted work differs from here by more than its HEAD,
	// so it is compared as it stands: its commit plus that work.
	session := reader
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		state, err := session.WorktreeStateCommit(ctx, worktree.Path)
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.notifyError(err)
				return
			}
			a.openCompare()
			a.compare.from = "HEAD"
			a.compare.to = state
			a.beginCompare()
		})
	}()
}

type worktreeStateSession interface {
	WorktreeStateCommit(context.Context, string) (string, error)
}

func (a *app) fetchSelectedWorktree() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing || a.actionBusy {
		return
	}
	a.beginRepositoryActionMessage(trf("Fetched %s", worktree.Name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).FetchWorktree(ctx, worktree.Path)
		}, nil)
}

func (a *app) confirmPullSelectedWorktree() {
	worktree, ok := a.selectedWorktreeValue()
	if !ok || worktree.Missing || a.actionBusy {
		return
	}
	a.confirmAttention("Pull Worktree", worktree.Name,
		"This fast-forwards the selected worktree and changes its checked-out files. Review its local changes first.", func() {
			a.beginRepositoryActionMessage(trf("Pulled %s", worktree.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return requireWorktreeSession(session).PullWorktree(ctx, worktree.Path)
				}, nil)
		})
}

// openWorktree opens a worktree in a tab of its own, beside the one showing the
// repository: it never replaces what this tab shows. Only a window with no tabs
// to open into falls back to loading it in place.
func (a *app) openWorktree(worktree repository.Worktree) {
	if worktree.Missing {
		return
	}
	if a.openTab != nil {
		a.openTab(a.worktreeOpenPath(worktree.Path), openGitOnly)
		return
	}
	a.path = a.worktreeOpenPath(worktree.Path)
	a.beginOpen()
}

// worktreeOpenPath keeps a linked worktree on the source repository's host.
// Snapshot worktree paths are native POSIX paths for SSH repositories, not
// local paths to pass back to the opener.
func (a *app) worktreeOpenPath(worktreePath string) string {
	if !a.location.IsRemote() {
		return worktreePath
	}
	location := a.location
	location.Root = path.Clean(worktreePath)
	return location.String()
}

func (a *app) confirmDeleteSelectedWorktree() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	a.confirmDeleteWorktree(a.snapshot.Worktrees[a.selectedWorktree])
}

func (a *app) confirmDeleteWorktree(worktree repository.Worktree) {
	a.confirmRemoveWorktree(worktree, false)
}

func (a *app) confirmForceDeleteSelectedWorktree() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	a.confirmRemoveWorktree(a.snapshot.Worktrees[a.selectedWorktree], true)
}

func (a *app) confirmRemoveWorktree(worktree repository.Worktree, force bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	if worktree.Current || worktree.Main {
		return
	}
	title := "Remove Worktree"
	detail := trf("Git will remove the checkout at %s. Uncommitted changes prevent removal.", worktree.Path)
	label := "Remove"
	if force {
		title = "Force Remove Worktree"
		detail = trf("Force removal deletes the checkout at %s even when it has uncommitted changes. This cannot be undone.", worktree.Path)
		label = "Force remove"
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      trf("Remove worktree %s?", worktree.Name),
		detail:       detail,
		confirmLabel: label,
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Removed worktree %s", worktree.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return requireWorktreeSession(session).DeleteWorktree(ctx, worktree.Path, force)
				}, nil)
		},
	})
}

func (a *app) toggleSelectedWorktreeLock() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	a.toggleWorktreeLock(a.snapshot.Worktrees[a.selectedWorktree])
}

func (a *app) toggleWorktreeLock(worktree repository.Worktree) {
	if a.actionBusy || a.session == nil || worktree.Main {
		return
	}
	if worktree.Locked {
		a.beginRepositoryActionMessage(trf("Unlocked worktree %s", worktree.Name), "",
			func(ctx context.Context, session repository.Session) error {
				return requireWorktreeSession(session).UnlockWorktree(ctx, worktree.Path)
			}, nil)
		return
	}
	a.worktreeLockTarget = worktree.Path
	a.worktreeLockTargetName = worktree.Name
	a.worktreeLockReason = strings.TrimSpace(worktree.LockReason)
	if a.worktreeLockReason == "" {
		a.worktreeLockReason = "lazygitGo"
	}
	a.showWorktreeLockForm = true
}

func (a *app) beginLockWorktree() {
	path := strings.TrimSpace(a.worktreeLockTarget)
	name := a.worktreeLockTargetName
	reason := strings.TrimSpace(a.worktreeLockReason)
	if path == "" {
		return
	}
	a.beginRepositoryActionMessage(trf("Locked worktree %s", name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).LockWorktree(ctx, path, reason)
		}, func() {
			a.showWorktreeLockForm = false
			a.worktreeLockTarget = ""
			a.worktreeLockTargetName = ""
			a.worktreeLockReason = ""
		})
}

func (a *app) repairWorktrees() {
	if a.actionBusy || a.session == nil {
		return
	}
	a.showWorktreeRepairForm = true
}

func splitWorktreePaths(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool { return r == '\n' || r == '\r' || r == ';' })
}

func (a *app) beginRepairWorktrees() {
	paths := splitWorktreePaths(a.worktreeRepairPaths)
	a.beginRepositoryActionMessage(tr("Repaired worktree metadata"), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).RepairWorktrees(ctx, paths)
		}, func() {
			a.showWorktreeRepairForm = false
			a.worktreeRepairPaths = ""
		})
}

func (a *app) confirmPruneWorktrees() {
	if a.actionBusy || a.session == nil {
		return
	}
	a.showWorktreePruneForm = true
	a.beginWorktreePrunePreview()
}

func (a *app) beginWorktreePrunePreview() {
	if a.session == nil || a.worktreePruneLoading {
		return
	}
	a.worktreePruneToken++
	token, generation := a.worktreePruneToken, a.generation
	expire := strings.TrimSpace(a.worktreePruneExpire)
	session := a.session
	ctx := a.repositoryWork.Context()
	a.worktreePruneLoading = true
	a.worktreePrunePreview = nil
	a.worktreePruneError = ""
	go func() {
		defer a.recoverBackground()
		lines, err := requireWorktreeSession(session).PreviewPruneWorktrees(ctx, expire)
		a.update(func() {
			if token != a.worktreePruneToken || generation != a.generation || !a.showWorktreePruneForm {
				return
			}
			a.worktreePruneLoading = false
			if err != nil {
				a.worktreePruneError = safeError(err)
				return
			}
			a.worktreePrunePreview = lines
		})
	}()
}

func (a *app) beginPruneWorktrees() {
	if a.actionBusy || a.session == nil || a.worktreePruneLoading || len(a.worktreePrunePreview) == 0 {
		return
	}
	expire := strings.TrimSpace(a.worktreePruneExpire)
	recordCount := len(a.worktreePrunePreview)
	expiration := expire
	if expiration == "" {
		expiration = tr("Git's default expiration")
	}
	a.askConfirm(confirmRequest{
		title:        "Prune Worktrees",
		message:      "Permanently prune the previewed stale worktree records?",
		detail:       trf("Git will remove %d administrative record%s using expiration %q. This does not delete valid worktrees or their files.", recordCount, pluralS(recordCount), expiration),
		confirmLabel: "Prune records",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(tr("Pruned stale worktree records"), "",
				func(ctx context.Context, session repository.Session) error {
					return requireWorktreeSession(session).PruneWorktrees(ctx, expire)
				}, func() {
					a.showWorktreePruneForm = false
					a.worktreePrunePreview = nil
					a.worktreePruneError = ""
				})
		},
	})
}

func (a *app) openSelectedWorktreeMoveForm() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	worktree := a.snapshot.Worktrees[a.selectedWorktree]
	if worktree.Main || worktree.Current || worktree.Missing {
		return
	}
	a.worktreeMovePath = worktree.Path
	a.worktreeMoveForce = false
	a.showWorktreeMoveForm = true
}

func (a *app) beginMoveWorktree() {
	if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
		return
	}
	worktree := a.snapshot.Worktrees[a.selectedWorktree]
	newPath := strings.TrimSpace(a.worktreeMovePath)
	force := a.worktreeMoveForce
	a.beginRepositoryActionMessage(trf("Moved worktree %s", worktree.Name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireWorktreeSession(session).MoveWorktree(ctx, worktree.Path, newPath, force)
		}, func() {
			a.showWorktreeMoveForm = false
			a.worktreeMovePath = ""
			a.selectedWorktree = selectedWorktreeIndex(a.snapshot.Worktrees, newPath)
			a.syncWorktreeRow()
		})
}

func (a *app) visibleWorktrees() []int {
	worktrees := a.displayedWorktrees()
	rows := filteredSourceRows(len(worktrees), a.worktreeFilter, func(source int) string {
		worktree := worktrees[source]
		return strings.Join([]string{worktree.Name, worktree.Path, worktree.Branch, worktree.Head}, "\x00")
	})
	if !a.worktreeFilterState.applied.active() {
		return rows
	}
	return slicesKeep(rows, func(source int) bool {
		return worktreePasses(worktrees[source], a.worktreeFilterState.applied)
	})
}

func (a *app) selectWorktreeRow(row int) {
	selectFilteredRow(a.visibleWorktrees(), row, &a.selectedWorktreeRow, &a.selectedWorktree)
}

func (a *app) syncWorktreeRow() {
	syncFilteredRow(a.visibleWorktrees(), &a.selectedWorktreeRow, &a.selectedWorktree)
}

// worktreeRowMenu is the right-click menu for a linked-worktree row.
func (a *app) worktreeRowMenu(m *ui.Menu, row ui.ListRow, services ui.Services) {
	worktree, ok := sourceRow(a.visibleWorktrees(), a.displayedWorktrees(), row.Index)
	if !ok {
		return
	}
	if !worktree.Current && !worktree.Missing {
		if m.Item(tr("Open worktree")).Shortcut(a.menuKey("Worktrees", 0, ui.KeyO)).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.openWorktree(worktree)
		}
	}
	if !worktree.Missing {
		if m.Item(tr("Open in editor")).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.openSelectedWorktreeInEditor()
		}
		if m.Item(tr("Open worktree terminal")).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.openSelectedWorktreeTerminal()
		}
		if !a.location.IsRemote() && m.Item(tr("Open system terminal here")).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.openSelectedWorktreeSystemTerminal()
		}
		if !a.location.IsRemote() && m.Item(tr("Show in file manager")).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.revealSelectedWorktree()
		}
	}
	m.Separator()
	if m.Item(tr("Copy path")).Chosen() {
		a.notifyCopied(services, "worktree path", worktree.Path)
	}
	if !worktree.Main {
		label := "Lock worktree"
		if worktree.Locked {
			label = "Unlock worktree"
		}
		if m.Item(tr(label)).Shortcut(a.menuKey("Worktrees", 0, ui.KeyL)).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.toggleWorktreeLock(worktree)
		}
	}
	if !worktree.Missing {
		m.Separator()
		if m.Item(tr("Compare with current worktree")).Disabled(a.actionBusy || worktree.StatusDeferred).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.compareSelectedWorktree()
		}
		if m.Item(tr("Fetch worktree")).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.fetchSelectedWorktree()
		}
		if m.Item(tr("Pull worktree")).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.confirmPullSelectedWorktree()
		}
	}
	if !worktree.Current && !worktree.Main {
		m.Separator()
		if !worktree.Missing && m.Item(tr("Move worktree")).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.openSelectedWorktreeMoveForm()
		}
		if m.Item(tr("Remove worktree")).Shortcut(a.menuKey("Worktrees", 0, ui.KeyD)).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.confirmDeleteWorktree(worktree)
		}
		if m.Item(tr("Force remove worktree")).Shortcut(a.menuKey("Worktrees", ui.Shift, ui.KeyD)).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.confirmRemoveWorktree(worktree, true)
		}
	}
	// The upkeep of every worktree at once.
	m.Separator()
	if m.Item(tr("New temporary worktree")).Disabled(a.actionBusy).Chosen() {
		a.beginTemporaryWorktree()
	}
	if m.Item(tr("Repair worktree metadata")).Disabled(a.actionBusy).Chosen() {
		a.repairWorktrees()
	}
	if m.Item(tr("Prune stale worktree records")).Disabled(a.actionBusy).Chosen() {
		a.confirmPruneWorktrees()
	}
}

func (a *app) worktreeFormModal(c *ui.Context) {
	a.repositoryFormModal(c, &a.showWorktreeForm, 680, "Create Worktree",
		"Check out another branch beside this repository.", worktreesIcon, func() {
			submitted := false // Enter in a text field creates the worktree.
			ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
				submitted = recordedField(ui.TextInput(c, &a.worktreePath)).Label(tr("Worktree path")).
					Placeholder(tr("/path/to/worktree")).AutoFocus().Grow(1).Submitted() || submitted
				if navButton(c, tr("Use suggested path")).Clicked() {
					a.worktreePath = a.suggestedWorktreePath()
				}
			})
			if !a.worktreeOrphan && !a.worktreeGuessRemote {
				refs := a.worktreeRefOptions()
				if strings.TrimSpace(a.worktreeBase) == "" {
					a.worktreeBase = "HEAD"
				}
				recordedInput(ui.Select(c, &a.worktreeBase, refs)).Label(tr("Base ref")).Grow(1)
			}
			if !a.worktreeDetach && !a.worktreeTemporary {
				submitted = recordedField(ui.TextInput(c, &a.worktreeBranch)).Label(tr("New branch (optional)")).
					Placeholder(tr("feature/my-work")).Submitted() || submitted
			}
			ui.Row(c).Gap(14).Children(func() {
				recordedInput(ui.Checkbox(c, &a.worktreeTemporary, tr("Temporary detached worktree")))
				recordedInput(ui.Checkbox(c, &a.worktreeDetach, tr("Detached HEAD"))).Disabled(a.worktreeTemporary || a.worktreeOrphan)
				recordedInput(ui.Checkbox(c, &a.worktreeOrphan, tr("Orphan branch"))).Disabled(a.worktreeTemporary || a.worktreeDetach)
			})
			ui.Row(c).Gap(14).Children(func() {
				recordedInput(ui.Checkbox(c, &a.worktreeGuessRemote, tr("Guess remote branch"))).Disabled(a.worktreeOrphan)
				recordedInput(ui.Checkbox(c, &a.worktreeTrack, tr("Track base branch"))).Disabled(a.worktreeDetach || a.worktreeTemporary || a.worktreeOrphan)
				recordedInput(ui.Checkbox(c, &a.worktreeNoCheckout, tr("Do not checkout files")))
			})
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				recordedInput(ui.Checkbox(c, &a.worktreeLock, tr("Lock after creation")))
				if a.worktreeLock {
					recordedField(ui.TextInput(c, &a.worktreeLockReason)).Label(tr("Lock reason")).Placeholder(tr("Portable drive or long-running task")).Grow(1)
				}
				recordedInput(ui.Checkbox(c, &a.worktreeForce, tr("Override Git safeguards")))
			})
			ui.TextArea(c, &a.worktreeSparsePaths).Label(tr("Sparse checkout paths (optional)")).Lines(2, 4).
				Placeholder(tr("Enter one repository-relative path per line"))
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if dialogSecondaryButton(c, tr("Cancel")).Disabled(a.actionBusy).Clicked() {
					a.showWorktreeForm = false
				}
				invalid := strings.TrimSpace(a.worktreePath) == "" ||
					(!a.worktreeOrphan && !a.worktreeGuessRemote && strings.TrimSpace(a.worktreeBase) == "") ||
					(a.worktreeOrphan && strings.TrimSpace(a.worktreeBranch) == "")
				if navPrimaryButton(c, tr("Create worktree")).Disabled(a.actionBusy || invalid).Clicked() || (submitted && !a.actionBusy && !invalid) {
					a.beginCreateWorktree()
				}
			})
		})
}

func (a *app) worktreeMoveFormModal(c *ui.Context) {
	a.repositoryFormModal(c, &a.showWorktreeMoveForm, 600, "Move Worktree",
		"Move the linked checkout and update Git's administrative metadata.", worktreesIcon, func() {
			recordedField(ui.TextInput(c, &a.worktreeMovePath)).Label(tr("New worktree path")).Placeholder(tr("/new/path/to/worktree")).AutoFocus()
			recordedInput(ui.Checkbox(c, &a.worktreeMoveForce, tr("Override locked or stale destination safeguards")))
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if dialogSecondaryButton(c, tr("Cancel")).Clicked() {
					a.showWorktreeMoveForm = false
				}
				if navPrimaryButton(c, tr("Move worktree")).Disabled(a.actionBusy || strings.TrimSpace(a.worktreeMovePath) == "").Clicked() {
					a.beginMoveWorktree()
				}
			})
		})
}

func (a *app) worktreeLockFormModal(c *ui.Context) {
	a.repositoryFormModal(c, &a.showWorktreeLockForm, 560, "Lock Worktree",
		"Protect this worktree from pruning, moving, or removal.", worktreesIcon, func() {
			recordedField(ui.TextInput(c, &a.worktreeLockReason)).Label(tr("Lock reason")).Placeholder(tr("Portable drive or long-running task")).AutoFocus()
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if dialogSecondaryButton(c, tr("Cancel")).Clicked() {
					a.showWorktreeLockForm = false
				}
				if navPrimaryButton(c, tr("Lock worktree")).Disabled(a.actionBusy).Clicked() {
					a.beginLockWorktree()
				}
			})
		})
}

func (a *app) worktreeRepairFormModal(c *ui.Context) {
	a.repositoryFormModal(c, &a.showWorktreeRepairForm, 620, "Repair Worktrees",
		"Repair links after the main repository or linked checkouts were moved.", worktreesIcon, func() {
			ui.TextArea(c, &a.worktreeRepairPaths).Label(tr("Moved worktree paths (optional)"))
			ui.Text(c, tr("Enter one new path per line. Leave empty for automatic repair.")).TextColor(c.Theme().TextMuted)
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if dialogSecondaryButton(c, tr("Cancel")).Clicked() {
					a.showWorktreeRepairForm = false
				}
				if navPrimaryButton(c, tr("Repair worktrees")).Disabled(a.actionBusy).Clicked() {
					a.beginRepairWorktrees()
				}
			})
		})
}

func (a *app) worktreePruneFormModal(c *ui.Context) {
	a.repositoryFormModal(c, &a.showWorktreePruneForm, 680, "Prune Worktrees",
		"Preview stale administrative records before removing them.", worktreesIcon, func() {
			ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
				recordedField(ui.TextInput(c, &a.worktreePruneExpire)).Label(tr("Only records older than")).Placeholder(tr("now, 30.days.ago, or never")).Grow(1)
				if navButton(c, tr("Refresh preview")).Disabled(a.worktreePruneLoading).Clicked() {
					a.beginWorktreePrunePreview()
				}
			})
			switch {
			case a.worktreePruneLoading:
				ui.Text(c, tr("Inspecting stale worktree records…")).TextColor(c.Theme().TextMuted)
			case a.worktreePruneError != "":
				ui.Text(c, a.worktreePruneError).TextColor(c.Theme().Danger).Selectable()
			case len(a.worktreePrunePreview) == 0:
				ui.Text(c, tr("No stale worktree records match this expiration.")).TextColor(c.Theme().TextMuted)
			default:
				ui.Scroll(c).MaxHeight(220).FillWidth().Children(func() {
					ui.Column(c).Gap(4).Children(func() {
						for _, line := range a.worktreePrunePreview {
							ui.Text(c, line).Selectable()
						}
					})
				})
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if dialogSecondaryButton(c, tr("Cancel")).Clicked() {
					a.showWorktreePruneForm = false
					a.worktreePruneToken++
				}
				if navPrimaryButton(c, tr("Prune shown records")).Disabled(a.actionBusy || a.worktreePruneLoading || len(a.worktreePrunePreview) == 0).Clicked() {
					a.beginPruneWorktrees()
				}
			})
		})
}

func (a *app) worktreesView(c *ui.Context) {
	a.requestWorktreeStatuses("", false)
	worktrees := a.displayedWorktrees()
	theme := c.Theme()
	ui.Column(c).Grow(1).Children(func() {
		a.collapsibleContentPaneSplit(c, &a.filePaneWidth, &a.workspacePaneCollapsed[sectionWorktrees],
			"Expand list pane", func() {
				islandCard(c, ui.Column(c).Grow(1).Gap(8).Padding(12)).Children(func() {
					paneTitleAction(c, worktreesIcon, "Linked worktrees",
						a.repositoryRefresh("Refresh worktrees", "Read the worktrees again (F5)"), "New worktree",
						"Check out another branch beside this one", a.actionBusy, func() {
							a.showWorktreeForm = true
							a.worktreeBase = "HEAD"
						}, func() {
							a.listFilterButton(c, &a.worktreeFilterState, a.worktreeFilterSpec())
						}, func() {
							paneCollapseButton(c, &a.workspacePaneCollapsed[sectionWorktrees], "Collapse list pane")
						})
					a.listFilterChip(c, &a.worktreeFilterState, a.worktreeFilterSpec())
					if len(a.snapshot.Worktrees) == 0 {
						ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
							ui.Icon(c, worktreesIcon).FontSize(22).TextColor(theme.TextMuted)
							ui.Text(c, tr("No linked worktrees")).TextColor(theme.TextMuted)
						})
						return
					}
					visible := a.visibleWorktrees()
					listSearchField(c, &a.sectionSearch[sectionWorktrees], &a.worktreeFilter,
						"Search worktrees", "Filter by name, path, branch, or commit",
						len(visible), len(a.snapshot.Worktrees), func() { a.selectWorktreeRow(0) })
					visible = a.visibleWorktrees()
					if len(visible) == 0 {
						if a.worktreeFilterState.applied.requiresWorktreeStatus() {
							for _, w := range worktrees {
								if w.StatusDeferred {
									listSearchEmpty(c, a.deferredWorktreeStatusLabel())
									return
								}
							}
						}
						listSearchEmpty(c, "No worktrees match this search")
						return
					}
					list := a.keyboardList(c, &a.worktreeList, len(visible)).Grow(1).Gap(4).Rows(func(row ui.ListRow) {
						worktree, _ := sourceRow(visible, worktrees, row.Index)
						services := row.Context.Services()
						a.worktreeRow(row, worktree).ObserveInput(a.rightClickChooses(func() {
							if a.selectedWorktreeRow != row.Index {
								a.selectWorktreeRow(row.Index)
							}
						})).PopoverMenu(func(m *ui.Menu) { a.worktreeRowMenu(m, row, services) })
					})
					if a.keyboardListChanged(&a.worktreeList, list) {
						a.selectWorktreeRow(a.selectedWorktreeRow)
					}
					normalizeFilteredRow(visible, &a.selectedWorktreeRow, &a.selectedWorktree)
				})
			}, func() {
				islandCard(c, ui.Column(c).Grow(1).Gap(14).Padding(16)).Children(func() {
					if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
						a.emptyRegion(c, "empty-worktree", tr("Select a worktree"), ui.Column(c).Grow(1).Center()).Children(func() {
							ui.Text(c, tr("Select a worktree")).TextColor(theme.TextMuted)
						})
						return
					}
					a.worktreeDetail(c, worktrees[a.selectedWorktree])
				})
			})
	})
}

// worktreeMark is the square at the left of a worktree: green for the one open,
// the accent for the others, red for one whose folder is gone.
func worktreeMark(c *ui.Context, worktree repository.Worktree, size float32, selected bool) {
	theme := c.Theme()
	tint, glyph := theme.Accent.Alpha(0.14), theme.Accent
	switch {
	case worktree.Missing:
		tint, glyph = theme.Danger.Alpha(0.16), theme.Danger
	case worktree.Current:
		tint, glyph = theme.Success.Alpha(0.18), theme.Success
	}
	if selected {
		tint, glyph = theme.AccentText.Alpha(0.2), theme.AccentText
	}
	ui.Box(c).Size(size, size).Radius(size / 4).Shrink(0).Center().Background(tint).Children(func() {
		ui.Icon(c, worktreesIcon).FontSize(size * 0.55).TextColor(glyph)
	})
}

// worktreeRow is one worktree of the list: its mark, its name over the branch it
// has out, and the state that needs a glance at the right.
func (a *app) worktreeRow(row ui.ListRow, worktree repository.Worktree) ui.Element {
	theme := row.Context.Theme()
	rc := row.Context
	element := ui.Row(rc).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(10).
		Padding(8, 8+scrollbarGutter(theme), 8, 8).Clip()
	element.Children(func() {
		worktreeMark(rc, worktree, 28, row.Selected())
		ui.Column(rc).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Text(rc, worktree.Name).SingleLine().Ellipsis("…").MinWidth(0).Tooltip(worktree.Name)
			where := worktree.Branch
			if where == "" {
				where = trf("Detached at %s", worktree.Head)
			}
			ui.Text(rc, where).TextColor(secondaryRowColor(theme, row)).FontSize(theme.FontSize - 1).
				SingleLine().Ellipsis("…").MinWidth(0).Tooltip(where)
		})
		ui.Row(rc).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
			if worktree.Current {
				currentTabBadge(rc, row.Selected())
			}
			if worktree.Locked {
				ui.Icon(rc, lockIcon).FontSize(13).TextColor(secondaryRowColor(theme, row)).Tooltip(tr("Locked"))
			}
			if worktree.Prunable {
				ui.Badge(rc, tr("Stale"))
			}
			if worktree.StatusDeferred {
				ui.Badge(rc, a.deferredWorktreeStatusLabel())
				return
			}
			if dirty := worktree.Staged + worktree.Modified + worktree.Untracked; dirty > 0 {
				ui.Badge(rc, trf("%d changes", dirty))
			}
			if worktree.Ahead > 0 {
				ui.Badge(rc, trf("↑%d", worktree.Ahead))
			}
			if worktree.Behind > 0 {
				ui.Badge(rc, trf("↓%d", worktree.Behind))
			}
		})
	})
	return element
}

// currentTabBadge marks the worktree this tab has open, in the accent so it
// stands out from the state badges beside it.
func currentTabBadge(c *ui.Context, onSelected bool) {
	theme := c.Theme()
	fill, text := theme.Accent, theme.AccentText
	if onSelected {
		fill, text = theme.AccentText, theme.Accent
	}
	ui.Row(c).Padding(0, theme.Space(1.5)).Radius(999).Shrink(0).Background(fill).Children(func() {
		ui.Text(c, tr("Current")).FontSize(theme.FontSize - 2).Bold().TextColor(text).SingleLine()
	})
}

// worktreeDetail is the right-hand card: what the worktree is, the actions on
// it, what is going on inside it, and the upkeep of all of them.
func (a *app) worktreeDetail(c *ui.Context, worktree repository.Worktree) {
	theme := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		worktreeMark(c, worktree, 34, false)
		ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
			title := ui.Text(c, worktree.Name).FontSize(18).Bold().SingleLine().Ellipsis("…").MinWidth(0).Tooltip(worktree.Name)
			// The title is text worth taking: a double click copies it.
			if title.DoubleClicked() {
				a.notifyCopied(c.Services(), "title", worktree.Name)
			}
			ui.Text(c, worktree.Path).TextColor(theme.TextMuted).FontSize(theme.FontSize - 1).
				SingleLine().Ellipsis("…").MinWidth(0).Tooltip(worktree.Path)
		})
		// The state sits at the right of the title, not on a row of its own.
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			if worktree.Current {
				currentTabBadge(c, false)
			}
			if worktree.Main {
				ui.Badge(c, tr("Main worktree"))
			}
			if worktree.Locked {
				ui.Badge(c, tr("Locked"))
			}
			if worktree.Prunable {
				ui.Badge(c, tr("Stale"))
			}
			if worktree.Missing {
				ui.Badge(c, tr("Missing"))
			}
		})
	})
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		if !worktree.Current && !worktree.Missing {
			iconTextButtonState(c, "Open worktree", "Open this worktree in a new lazygitGo tab, or focus its existing tab (O)", folderOpenIcon,
				true, a.actionBusy, a.openSelectedWorktree)
			toolbarSeparator(c)
		}
		iconButton(c, "Open worktree in editor", "Open this worktree in your editor", editIcon, a.actionBusy || worktree.Missing, a.openSelectedWorktreeInEditor)
		iconButton(c, "Open worktree terminal", "Open a terminal in this worktree", terminalIcon, a.actionBusy || worktree.Missing, a.openSelectedWorktreeTerminal)
		if !worktree.Current {
			iconButton(c, "Compare worktree", "Compare the current worktree with this worktree, including its uncommitted changes", compareIcon, a.actionBusy || worktree.StatusDeferred || worktree.Head == "", a.compareSelectedWorktree)
		}
		if !worktree.Current && !worktree.Main && !worktree.Missing {
			iconButton(c, "Move worktree", "Move this worktree to another path", moveWorktreeIcon, a.actionBusy, a.openSelectedWorktreeMoveForm)
		}
		if !worktree.Main {
			toolbarSeparator(c)
			lockLabel, lockTooltip, lockGlyph := "Lock worktree", "Protect this worktree from pruning, moving, or removal (L)", lockIcon
			if worktree.Locked {
				lockLabel, lockTooltip, lockGlyph = "Unlock worktree", "Allow this worktree to be pruned, moved, or removed (L)", unlockIcon
			}
			iconButton(c, lockLabel, lockTooltip, lockGlyph, a.actionBusy, a.toggleSelectedWorktreeLock)
		}
		if !worktree.Current && !worktree.Main {
			iconButton(c, "Remove worktree", "Remove this worktree after confirmation (D)", trashIcon, a.actionBusy, a.confirmDeleteSelectedWorktree)
		}
	})
	notice := func(text string, color ui.Color) {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(9, 12).
			Background(color.Alpha(0.1)).Border(1, color.Alpha(0.35)).Radius(theme.Radius).Children(func() {
			ui.Icon(c, infoIcon).FontSize(14).TextColor(color).Shrink(0)
			ui.Text(c, text).Grow(1).MinWidth(0)
		})
	}
	if worktree.Missing {
		notice(tr("The worktree path is missing."), theme.Danger)
	}
	if worktree.Locked {
		reason := strings.TrimSpace(worktree.LockReason)
		if reason == "" {
			reason = tr("No reason provided")
		}
		notice(trf("Locked: %s", reason), theme.Warning)
	}
	if worktree.Prunable {
		reason := strings.TrimSpace(worktree.PruneReason)
		if reason == "" {
			reason = tr("The administrative record is stale")
		}
		notice(trf("Prunable: %s", reason), theme.Warning)
	}
	if worktree.OperationLive {
		notice(tr("A rebase or bisect is active in this worktree."), theme.Warning)
	}
	// Where it is and what it last did, on one quiet line: the changes below are
	// what the page is about.
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Icon(c, branchIcon).FontSize(13).TextColor(theme.TextMuted).Shrink(0)
		where := worktree.Branch
		if where == "" {
			where = trf("Detached at %s", worktree.Head)
		}
		ui.Text(c, where).Bold().SingleLine().Ellipsis("…").MinWidth(0).Shrink(0).MaxWidthPercent(40).Tooltip(where)
		if worktree.Ahead > 0 || worktree.Behind > 0 {
			ui.Text(c, fmt.Sprintf("↑%d ↓%d", worktree.Ahead, worktree.Behind)).TextColor(theme.TextMuted).Shrink(0)
		}
		if worktree.LastSubject != "" {
			last := worktree.LastSubject
			if worktree.LastCommitAt > 0 {
				last += " · " + relTime(worktree.LastCommitAt)
			}
			ui.Text(c, "· "+last).TextColor(theme.TextMuted).FontSize(theme.FontSize - 1).
				SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Tooltip(worktree.LastSubject)
		} else {
			ui.Spacer(c).Grow(1)
		}
		control := navButtonBase(c).Padding(3).Shrink(0).Label(tr("Copy worktree path")).
			Tooltip(worktree.Path + "\n" + tr("Copy worktree path"))
		control.Children(func() { ui.Icon(c, copyIcon).FontSize(13).TextColor(theme.TextMuted) })
		if control.Clicked() {
			a.notifyCopied(c.Services(), "worktree path", worktree.Path)
		}
	})
	// The branch line above is about the worktree; the changes below are what is
	// in it. A rule between them says where one stops and the other starts.
	if !worktree.Missing {
		ui.Divider(c)
		a.worktreeChangesPane(c, worktree)
	}
}

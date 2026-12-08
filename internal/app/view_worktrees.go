package app

import (
	"context"

	"path"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	return a.snapshot.Worktrees[a.selectedWorktree], true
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
	if !ok || strings.TrimSpace(worktree.Head) == "" {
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
	rows := filteredSourceRows(len(a.snapshot.Worktrees), a.worktreeFilter, func(source int) string {
		worktree := a.snapshot.Worktrees[source]
		return strings.Join([]string{worktree.Name, worktree.Path, worktree.Branch, worktree.Head}, "\x00")
	})
	if !a.worktreeFilterState.applied.active() {
		return rows
	}
	return slicesKeep(rows, func(source int) bool {
		return worktreePasses(a.snapshot.Worktrees[source], a.worktreeFilterState.applied)
	})
}

func (a *app) selectWorktreeRow(row int) {
	selectFilteredRow(a.visibleWorktrees(), row, &a.selectedWorktreeRow, &a.selectedWorktree)
}

func (a *app) syncWorktreeRow() {
	syncFilteredRow(a.visibleWorktrees(), &a.selectedWorktreeRow, &a.selectedWorktree)
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// worktreeRowMenu is the right-click menu for a linked-worktree row.
func (a *app) worktreeRowMenu(m *ui.Menu, row ui.ListRow, services ui.Services) {
	worktree, ok := sourceRow(a.visibleWorktrees(), a.snapshot.Worktrees, row.Index)
	if !ok {
		return
	}
	if !worktree.Current && !worktree.Missing {
		m.Item(tr("Open worktree")).Shortcut(a.menuKey("Worktrees", 0, ui.KeyO)).Disabled(a.actionBusy).OnClick(func() {
			a.selectWorktreeRow(row.Index)
			a.openWorktree(worktree)
		})
	}
	if !worktree.Missing {
		m.Item(tr("Open in editor")).Disabled(a.actionBusy).OnClick(func() {
			a.selectWorktreeRow(row.Index)
			a.openSelectedWorktreeInEditor()
		})
		m.Item(tr("Open worktree terminal")).Disabled(a.actionBusy).OnClick(func() {
			a.selectWorktreeRow(row.Index)
			a.openSelectedWorktreeTerminal()
		})
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if !a.location.IsRemote() && m.Item(tr("Open system terminal here")).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.openSelectedWorktreeSystemTerminal()
		}
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if !a.location.IsRemote() && m.Item(tr("Show in file manager")).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.revealSelectedWorktree()
		}
	}
	m.Separator()
	m.Item(tr("Copy path")).OnClick(func() {
		a.notifyCopied(services, "worktree path", worktree.Path)
	})
	if !worktree.Main {
		label := "Lock worktree"
		if worktree.Locked {
			label = "Unlock worktree"
		}
		m.Item(tr(label)).Shortcut(a.menuKey("Worktrees", 0, ui.KeyL)).Disabled(a.actionBusy).OnClick(func() {
			a.selectWorktreeRow(row.Index)
			a.toggleWorktreeLock(worktree)
		})
	}
	if !worktree.Missing {
		m.Separator()
		m.Item(tr("Compare with current worktree")).Disabled(a.actionBusy).OnClick(func() {
			a.selectWorktreeRow(row.Index)
			a.compareSelectedWorktree()
		})
		m.Item(tr("Fetch worktree")).Disabled(a.actionBusy).OnClick(func() {
			a.selectWorktreeRow(row.Index)
			a.fetchSelectedWorktree()
		})
		m.Item(tr("Pull worktree")).Disabled(a.actionBusy).OnClick(func() {
			a.selectWorktreeRow(row.Index)
			a.confirmPullSelectedWorktree()
		})
	}
	if !worktree.Current && !worktree.Main {
		m.Separator()
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if !worktree.Missing && m.Item(tr("Move worktree")).Disabled(a.actionBusy).Chosen() {
			a.selectWorktreeRow(row.Index)
			a.openSelectedWorktreeMoveForm()
		}
		m.Item(tr("Remove worktree")).Shortcut(a.menuKey("Worktrees", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(func() {
			a.selectWorktreeRow(row.Index)
			a.confirmDeleteWorktree(worktree)
		})
		m.Item(tr("Force remove worktree")).Shortcut(a.menuKey("Worktrees", ui.Shift, ui.KeyD)).Disabled(a.actionBusy).OnClick(func() {
			a.selectWorktreeRow(row.Index)
			a.confirmRemoveWorktree(worktree, true)
		})
	}
	// The upkeep of every worktree at once.
	m.Separator()
	m.Item(tr("New temporary worktree")).Disabled(a.actionBusy).OnClick(func() {
		a.beginTemporaryWorktree()
	})
	m.Item(tr("Repair worktree metadata")).Disabled(a.actionBusy).OnClick(func() {
		a.repairWorktrees()
	})
	m.Item(tr("Prune stale worktree records")).Disabled(a.actionBusy).OnClick(func() {
		a.confirmPruneWorktrees()
	})
}

func (a *app) worktreeFormModal() {
	a.repositoryFormModal(&a.showWorktreeForm, 680, "Create Worktree",
		"Check out another branch beside this repository.", worktreesIcon, func() {
			submitted := false // Enter in a text field creates the worktree.
			ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.worktreePath in a *ui.Signal and pass it
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				submitted = recordedField(ui.TextInput(&a.worktreePath)).Label(tr("Worktree path")).
					Placeholder(tr("/path/to/worktree")).AutoFocus().Style(s.Grow(1)).Submitted() || submitted
				// TODO(mygo 1.0): this handler changes a.worktreePath, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				navButton(tr("Use suggested path")).OnClick(func() {
					a.worktreePath = a.suggestedWorktreePath()
				})
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !a.worktreeOrphan && !a.worktreeGuessRemote {
				refs := a.worktreeRefOptions()
				if strings.TrimSpace(a.worktreeBase) == "" {
					a.worktreeBase = "HEAD"
				}
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep a.worktreeBase in a *ui.Signal and pass it
				recordedInput(ui.Select(&a.worktreeBase, refs)).Label(tr("Base ref")).Style(s.Grow(1))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !a.worktreeDetach && !a.worktreeTemporary {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.worktreeBranch in a *ui.Signal and pass it
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				submitted = recordedField(ui.TextInput(&a.worktreeBranch)).Label(tr("New branch (optional)")).
					Placeholder(tr("feature/my-work")).Submitted() || submitted
			}
			ui.Row().Style(s.Gap(14)).Children(func() {
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.worktreeTemporary in a *ui.Signal and pass it
				recordedInput(ui.Checkbox(&a.worktreeTemporary, tr("Temporary detached worktree")))
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.worktreeDetach in a *ui.Signal and pass it
				recordedInput(ui.Checkbox(&a.worktreeDetach, tr("Detached HEAD"))).Disabled(a.worktreeTemporary || a.worktreeOrphan)
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.worktreeOrphan in a *ui.Signal and pass it
				recordedInput(ui.Checkbox(&a.worktreeOrphan, tr("Orphan branch"))).Disabled(a.worktreeTemporary || a.worktreeDetach)
			})
			ui.Row().Style(s.Gap(14)).Children(func() {
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.worktreeGuessRemote in a *ui.Signal and pass it
				recordedInput(ui.Checkbox(&a.worktreeGuessRemote, tr("Guess remote branch"))).Disabled(a.worktreeOrphan)
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.worktreeTrack in a *ui.Signal and pass it
				recordedInput(ui.Checkbox(&a.worktreeTrack, tr("Track base branch"))).Disabled(a.worktreeDetach || a.worktreeTemporary || a.worktreeOrphan)
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.worktreeNoCheckout in a *ui.Signal and pass it
				recordedInput(ui.Checkbox(&a.worktreeNoCheckout, tr("Do not checkout files")))
			})
			ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.worktreeLock in a *ui.Signal and pass it
				recordedInput(ui.Checkbox(&a.worktreeLock, tr("Lock after creation")))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.worktreeLock {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.worktreeLockReason in a *ui.Signal and pass it
					recordedField(ui.TextInput(&a.worktreeLockReason)).Label(tr("Lock reason")).Placeholder(tr("Portable drive or long-running task")).Style(s.Grow(1))
				}
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.worktreeForce in a *ui.Signal and pass it
				recordedInput(ui.Checkbox(&a.worktreeForce, tr("Override Git safeguards")))
			})
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.worktreeSparsePaths in a *ui.Signal and pass it
			ui.TextArea(&a.worktreeSparsePaths).Lines(2, 4).
				Placeholder(tr("Enter one repository-relative path per line")).Label(tr("Sparse checkout paths (optional)"))

			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.showWorktreeForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
					a.showWorktreeForm = false
				})
				invalid := strings.TrimSpace(a.worktreePath) == "" ||
					(!a.worktreeOrphan && !a.worktreeGuessRemote && strings.TrimSpace(a.worktreeBase) == "") ||
					(a.worktreeOrphan && strings.TrimSpace(a.worktreeBranch) == "")
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if navPrimaryButton(tr("Create worktree")).Disabled(a.actionBusy || invalid).Clicked() || (submitted && !a.actionBusy && !invalid) {
					a.beginCreateWorktree()
				}
			})
		})
}

func (a *app) worktreeMoveFormModal() {
	a.repositoryFormModal(&a.showWorktreeMoveForm, 600, "Move Worktree",
		"Move the linked checkout and update Git's administrative metadata.", worktreesIcon, func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.worktreeMovePath in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.worktreeMovePath)).Label(tr("New worktree path")).Placeholder(tr("/new/path/to/worktree")).AutoFocus()
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.worktreeMoveForce in a *ui.Signal and pass it
			recordedInput(ui.Checkbox(&a.worktreeMoveForce, tr("Override locked or stale destination safeguards")))
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.showWorktreeMoveForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Cancel")).OnClick(func() {
					a.showWorktreeMoveForm = false
				})
				navPrimaryButton(tr("Move worktree")).Disabled(a.actionBusy || strings.TrimSpace(a.worktreeMovePath) == "").OnClick(func() {
					a.beginMoveWorktree()
				})
			})
		})
}

func (a *app) worktreeLockFormModal() {
	a.repositoryFormModal(&a.showWorktreeLockForm, 560, "Lock Worktree",
		"Protect this worktree from pruning, moving, or removal.", worktreesIcon, func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.worktreeLockReason in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.worktreeLockReason)).Label(tr("Lock reason")).Placeholder(tr("Portable drive or long-running task")).AutoFocus()
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.showWorktreeLockForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Cancel")).OnClick(func() {
					a.showWorktreeLockForm = false
				})
				navPrimaryButton(tr("Lock worktree")).Disabled(a.actionBusy).OnClick(func() {
					a.beginLockWorktree()
				})
			})
		})
}

func (a *app) worktreeRepairFormModal() {
	a.repositoryFormModal(&a.showWorktreeRepairForm, 620, "Repair Worktrees",
		"Repair links after the main repository or linked checkouts were moved.", worktreesIcon, func() {
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.worktreeRepairPaths in a *ui.Signal and pass it
			ui.TextArea(&a.worktreeRepairPaths).Label(tr("Moved worktree paths (optional)"))
			ui.Text(tr("Enter one new path per line. Leave empty for automatic repair.")).Style(s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.showWorktreeRepairForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Cancel")).OnClick(func() {
					a.showWorktreeRepairForm = false
				})
				navPrimaryButton(tr("Repair worktrees")).Disabled(a.actionBusy).OnClick(func() {
					a.beginRepairWorktrees()
				})
			})
		})
}

func (a *app) worktreePruneFormModal() {
	a.repositoryFormModal(&a.showWorktreePruneForm, 680, "Prune Worktrees",
		"Preview stale administrative records before removing them.", worktreesIcon, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.worktreePruneExpire in a *ui.Signal and pass it
				recordedField(ui.TextInput(&a.worktreePruneExpire)).Label(tr("Only records older than")).Placeholder(tr("now, 30.days.ago, or never")).Style(s.Grow(1))
				navButton(tr("Refresh preview")).Disabled(a.worktreePruneLoading).OnClick(func() {
					a.beginWorktreePrunePreview()
				})
			})
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case a.worktreePruneLoading:
				ui.Text(tr("Inspecting stale worktree records…")).Style(s.TextColor(s.Palette.TextMuted))
			case a.worktreePruneError != "":
				ui.Text(a.worktreePruneError).Style(s.TextColor(s.Palette.Danger)).Selectable()
			case len(a.worktreePrunePreview) == 0:
				ui.Text(tr("No stale worktree records match this expiration.")).Style(s.TextColor(s.Palette.TextMuted))
			default:
				ui.ScrollView().Style(s.MaxHeight(220), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Gap(4)).Children(func() {
						for _, line := range a.worktreePrunePreview {
							ui.Text(line).Selectable()
						}
					})
				})
			}
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.showWorktreePruneForm, a.worktreePruneToken, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Cancel")).OnClick(func() {
					a.showWorktreePruneForm = false
					a.worktreePruneToken++
				})
				navPrimaryButton(tr("Prune shown records")).Disabled(a.actionBusy || a.worktreePruneLoading || len(a.worktreePrunePreview) == 0).OnClick(func() {
					a.beginPruneWorktrees()
				})
			})
		})
}

func (a *app) worktreesView() {
	ui.Column().Style(s.Grow(1)).Children(func() {
		a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionWorktrees],
			"Expand list pane", func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
					paneTitleAction(worktreesIcon, "Linked worktrees",
						a.repositoryRefresh("Refresh worktrees", "Read the worktrees again (F5)"), "New worktree",
						"Check out another branch beside this one", a.actionBusy, func() {
							a.showWorktreeForm = true
							a.worktreeBase = "HEAD"
						}, func() {
							a.listFilterButton(&a.worktreeFilterState, a.worktreeFilterSpec())
						}, func() {
							paneCollapseButton(&a.workspacePaneCollapsed[sectionWorktrees], "Collapse list pane")
						})
					a.listFilterChip(&a.worktreeFilterState, a.worktreeFilterSpec())
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(a.snapshot.Worktrees) == 0 {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
							ui.Icon(worktreesIcon).Style(s.FontSize(22), s.TextColor(s.Palette.TextMuted))
							ui.Text(tr("No linked worktrees")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					visible := a.visibleWorktrees()
					listSearchField(&a.sectionSearch[sectionWorktrees], &a.worktreeFilter,
						"Search worktrees", "Filter by name, path, branch, or commit",
						len(visible), len(a.snapshot.Worktrees), func() { a.selectWorktreeRow(0) })
					visible = a.visibleWorktrees()
					if len(visible) == 0 {
						listSearchEmpty("No worktrees match this search")
						return
					}
					// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
					list := a.keyboardList(&a.worktreeList, len(visible)).Style(s.Grow(1), s.Gap(4)).Rows(func(row ui.ListRow) {
						worktree, _ := sourceRow(visible, a.snapshot.Worktrees, row.Index)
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
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(14), s.Padding(16))).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
						a.emptyRegion("empty-worktree", tr("Select a worktree"), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							ui.Text(tr("Select a worktree")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					a.worktreeDetail(a.snapshot.Worktrees[a.selectedWorktree])
				})
			})
	})
}

// worktreeMark is the square at the left of a worktree: green for the one open,
// the accent for the others, red for one whose folder is gone.
func worktreeMark(worktree repository.Worktree, size float32, selected bool) {
	tint, glyph := s.Palette.Accent.Alpha(0.14), s.Palette.Accent
	switch {
	case worktree.Missing:
		tint, glyph = s.Palette.Danger.Alpha(0.16), s.Palette.Danger
	case worktree.Current:
		tint, glyph = s.Palette.Success.Alpha(0.18), s.Palette.Success
	}
	if selected {
		tint, glyph = s.Palette.AccentText.Alpha(0.2), s.Palette.AccentText
	}
	// TODO(mygo 1.0): .Background(tint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/4), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Background(tint)).Children(func() {
		ui.Icon(worktreesIcon).Style(s.FontSize(size*0.55), s.TextColor(glyph))
	})
}

// worktreeRow is one worktree of the list: its mark, its name over the branch it
// has out, and the state that needs a glance at the right.
func (a *app) worktreeRow(row ui.ListRow, worktree repository.Worktree) ui.Element {
	theme := row.Context.Theme()
	rc := row.Context
	// TODO(mygo 1.0): .Padding(8 + scrollbarGutter(theme)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	element := ui.Row(rc).Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(10), s.Padding(8, 8+scrollbarGutter(theme), 8, 8), s.Overflow(s.Clip))
	element.Children(func() {
		worktreeMark(rc, worktree, 28, row.Selected())
		ui.Column(rc).Style(s.Gap(2), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.Text(rc, worktree.Name).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(worktree.Name)
			where := worktree.Branch
			if where == "" {
				where = trf("Detached at %s", worktree.Head)
			}
			// TODO(mygo 1.0): .TextColor(secondaryRowColor(theme, row)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(rc, where).Style(s.TextColor(secondaryRowColor(theme, row)), s.FontSize(theme.FontSize-1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(where)
		})
		ui.Row(rc).Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if worktree.Current {
				currentTabBadge(rc, row.Selected())
			}
			if worktree.Locked {
				// TODO(mygo 1.0): .TextColor(secondaryRowColor(theme, row)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(rc, lockIcon).Style(s.FontSize(13), s.TextColor(secondaryRowColor(theme, row))).Tooltip(tr("Locked"))
			}
			if worktree.Prunable {
				ui.Badge(rc, tr("Stale"))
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
func currentTabBadge(onSelected bool) {
	c := ui.Current()
	theme := c.Theme()
	fill, text := s.Palette.Accent, s.Palette.AccentText
	if onSelected {
		fill, text = s.Palette.AccentText, s.Palette.Accent
	}
	// TODO(mygo 1.0): .Padding(theme.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Padding(0, theme.Space(1.5)), s.Radius(999), s.NoShrink(true), s.Background(fill)).Children(func() {
		ui.Text(tr("Current")).Style(s.FontSize(theme.FontSize-2), s.FontWeight(s.Bold), s.TextColor(text), s.SingleLine(true))
	})
}

// worktreeDetail is the right-hand card: what the worktree is, the actions on
// it, what is going on inside it, and the upkeep of all of them.
func (a *app) worktreeDetail(worktree repository.Worktree) {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		worktreeMark(worktree, 34, false)
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			title := ui.Text(worktree.Name).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(worktree.Name)
			// The title is text worth taking: a double click copies it.
			// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
			if title.DoubleClicked() {
				// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
				a.notifyCopied(c.Services(), "title", worktree.Name)
			}
			ui.Text(worktree.Path).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(worktree.Path)
		})
		// The state sits at the right of the title, not on a row of its own.
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if worktree.Current {
				currentTabBadge(false)
			}
			if worktree.Main {
				ui.Badge(tr("Main worktree"))
			}
			if worktree.Locked {
				ui.Badge(tr("Locked"))
			}
			if worktree.Prunable {
				ui.Badge(tr("Stale"))
			}
			if worktree.Missing {
				ui.Badge(tr("Missing"))
			}
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		if !worktree.Current && !worktree.Missing {
			iconTextButtonState("Open worktree", "Open this worktree in a new lazygitGo tab, or focus its existing tab (O)", folderOpenIcon,
				true, a.actionBusy, a.openSelectedWorktree)
			toolbarSeparator()
		}
		iconButton("Open worktree in editor", "Open this worktree in your editor", editIcon, a.actionBusy || worktree.Missing, a.openSelectedWorktreeInEditor)
		iconButton("Open worktree terminal", "Open a terminal in this worktree", terminalIcon, a.actionBusy || worktree.Missing, a.openSelectedWorktreeTerminal)
		if !worktree.Current {
			iconButton("Compare worktree", "Compare the current worktree with this worktree, including its uncommitted changes", compareIcon, a.actionBusy || worktree.Head == "", a.compareSelectedWorktree)
		}
		if !worktree.Current && !worktree.Main && !worktree.Missing {
			iconButton("Move worktree", "Move this worktree to another path", moveWorktreeIcon, a.actionBusy, a.openSelectedWorktreeMoveForm)
		}
		if !worktree.Main {
			toolbarSeparator()
			lockLabel, lockTooltip, lockGlyph := "Lock worktree", "Protect this worktree from pruning, moving, or removal (L)", lockIcon
			if worktree.Locked {
				lockLabel, lockTooltip, lockGlyph = "Unlock worktree", "Allow this worktree to be pruned, moved, or removed (L)", unlockIcon
			}
			iconButton(lockLabel, lockTooltip, lockGlyph, a.actionBusy, a.toggleSelectedWorktreeLock)
		}
		if !worktree.Current && !worktree.Main {
			iconButton("Remove worktree", "Remove this worktree after confirmation (D)", trashIcon, a.actionBusy, a.confirmDeleteSelectedWorktree)
		}
	})
	notice := func(text string, color s.Color) {
		// TODO(mygo 1.0): .Background(color.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(color.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(9, 12), s.Background(color.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(color.Alpha(0.35)), s.Radius(theme.Radius)).Children(func() {
			ui.Icon(infoIcon).Style(s.FontSize(14), s.TextColor(color), s.NoShrink(true))
			ui.Text(text).Style(s.Grow(1), s.MinWidth(0))
		})
	}
	if worktree.Missing {
		notice(tr("The worktree path is missing."), s.Palette.Danger)
	}
	if worktree.Locked {
		reason := strings.TrimSpace(worktree.LockReason)
		if reason == "" {
			reason = tr("No reason provided")
		}
		notice(trf("Locked: %s", reason), s.Palette.Warning)
	}
	if worktree.Prunable {
		reason := strings.TrimSpace(worktree.PruneReason)
		if reason == "" {
			reason = tr("The administrative record is stale")
		}
		notice(trf("Prunable: %s", reason), s.Palette.Warning)
	}
	if worktree.OperationLive {
		notice(tr("A rebase or bisect is active in this worktree."), s.Palette.Warning)
	}
	// Where it is and what it last did, on one quiet line: the changes below are
	// what the page is about.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Icon(branchIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		where := worktree.Branch
		if where == "" {
			where = trf("Detached at %s", worktree.Head)
		}
		ui.Text(where).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.NoShrink(true), s.MaxWidth(s.Percent(40))).Tooltip(where)
		if worktree.Ahead > 0 || worktree.Behind > 0 {
			ui.Textf("↑%d ↓%d", worktree.Ahead, worktree.Behind).Style(s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		}
		if worktree.LastSubject != "" {
			last := worktree.LastSubject
			if worktree.LastCommitAt > 0 {
				last += " · " + relTime(worktree.LastCommitAt)
			}
			ui.Text("· "+last).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1)).Tooltip(worktree.LastSubject)
		} else {
			ui.Spacer().Style(s.Grow(1))
		}
		control := navButtonBase().Style(s.Padding(3), s.NoShrink(true)).Label(tr("Copy worktree path")).
			Tooltip(worktree.Path + "\n" + tr("Copy worktree path"))
		control.Children(func() { ui.Icon(copyIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted)) })
		control.OnClick(func() {
			a.notifyCopied(c.Services(), "worktree path", worktree.Path)
		})
	})
	// The branch line above is about the worktree; the changes below are what is
	// in it. A rule between them says where one stops and the other starts.
	ui.Divider()
	a.worktreeChangesPane(worktree)
}

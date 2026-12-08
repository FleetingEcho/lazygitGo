package app

import (
	"context"

	"path"
	"path/filepath"
	"strings"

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
func (a *app) worktreeRowMenu(m *ui.Menu, row ui.ListRow, services uiServices) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_worktrees.go
}

func (a *app) worktreeFormModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_worktrees.go
}

func (a *app) worktreeMoveFormModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_worktrees.go
}

func (a *app) worktreeLockFormModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_worktrees.go
}

func (a *app) worktreeRepairFormModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_worktrees.go
}

func (a *app) worktreePruneFormModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_worktrees.go
}

func (a *app) worktreesView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_worktrees.go
}

// worktreeMark is the square at the left of a worktree: green for the one open,
// the accent for the others, red for one whose folder is gone.
func worktreeMark(worktree repository.Worktree, size float32, selected bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_worktrees.go
}

// worktreeRow is one worktree of the list: its mark, its name over the branch it
// has out, and the state that needs a glance at the right.
func (a *app) worktreeRow(row ui.ListRow, worktree repository.Worktree) ui.Element {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_worktrees.go
	return *new(ui.Element)
}

// currentTabBadge marks the worktree this tab has open, in the accent so it
// stands out from the state badges beside it.
func currentTabBadge(onSelected bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_worktrees.go
}

// worktreeDetail is the right-hand card: what the worktree is, the actions on
// it, what is going on inside it, and the upkeep of all of them.
func (a *app) worktreeDetail(worktree repository.Worktree) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_worktrees.go
}

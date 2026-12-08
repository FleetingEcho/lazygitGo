package app

import (
	"errors"
	"sort"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// stackSyncUIState stores immutable plans/results, never MyGo elements or a
// UI context. One token rejects both obsolete Provide reads and Apply commits.
type stackSyncUIState struct {
	open       bool
	loading    bool
	applying   bool
	plan       *repository.StackSyncPlan
	result     *repository.StackSyncResult
	planError  string
	applyError string
	mode       string
	publish    bool
	token      uint64
}

func (s *stackSyncUIState) reset() {
	s.token++
	s.open = false
	s.loading = false
	s.applying = false
	s.plan = nil
	s.result = nil
	s.planError = ""
	s.applyError = ""
	s.mode = ""
	s.publish = false
}

func (a *app) openStackSync() {
	if a.actionBusy || a.session == nil {
		return
	}
	a.stackSync.open = true
	a.stackSync.applyError = ""
	if a.stackSync.mode == "" {
		a.stackSync.mode = string(repository.StackSyncRebase)
		a.stackSync.publish = true
	}
	a.requestStackSyncPlan()
}

func (a *app) closeStackSync() {
	if a.stackSync.applying {
		return
	}
	a.stackSync.token++
	a.stackSync.open = false
	a.stackSync.loading = false
	a.stackSync.plan = nil
	a.stackSync.result = nil
	a.stackSync.planError = ""
	a.stackSync.applyError = ""
}

// requestStackSyncPlan is the UI's Provide boundary. It deliberately reads
// through the fresh-provider entry point every time, including option changes
// and stale-plan recovery; no cached Snapshot or selected branch substitutes
// for live OIDs, topology, worktrees, or operation metadata.
func (a *app) requestStackSyncPlan() {
	if !a.stackSync.open || a.stackSync.applying || a.session == nil {
		return
	}
	sync, ok := a.session.(repository.StackSyncSession)
	if !ok {
		a.stackSync.loading = false
		a.stackSync.plan = nil
		a.stackSync.planError = "this repository session does not support stack sync plans"
		return
	}
	mode := repository.StackSyncMode(a.stackSync.mode)
	if mode == "" {
		mode = repository.StackSyncRebase
	}
	a.stackSync.mode = string(mode)
	options := repository.StackSyncOptions{Mode: mode, Publish: a.stackSync.publish, Fetch: true}
	generation := a.generation
	a.stackSync.token++
	token := a.stackSync.token
	a.stackSync.loading = true
	a.stackSync.plan = nil
	a.stackSync.result = nil
	a.stackSync.planError = ""
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		plan, err := sync.ProvideStackSync(ctx, options)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.stackSync.token {
				return false
			}
			a.stackSync.loading = false
			if err != nil {
				a.stackSync.planError = safeError(err)
				return a.stackSync.open
			}
			// plan is a fresh immutable value from this Provide call. Retain
			// an independent copy so later UI requests cannot overwrite it.
			provided := plan
			a.stackSync.plan = &provided
			return a.stackSync.open
		})
	}()
}

func (a *app) beginApplyStackSync() {
	if !a.stackSync.open || a.stackSync.loading || a.stackSync.applying || a.actionBusy || a.stackSync.plan == nil || !a.stackSync.plan.CanApply() {
		return
	}
	sync, ok := a.session.(repository.StackSyncSession)
	if !ok {
		a.stackSync.applyError = "this repository session cannot apply stack sync plans"
		return
	}
	// Apply captures this exact plan, not a branch name or mutable UI option.
	plan := *a.stackSync.plan
	session := a.session
	generation := a.generation
	a.stackSync.token++
	token := a.stackSync.token
	a.stackSync.applying = true
	a.stackSync.applyError = ""
	a.stackSync.result = nil
	a.actionBusy = true
	a.actionError = ""
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		result, applyErr := sync.ApplyStackSync(ctx, plan)
		snapshot, snapshotErr := session.Snapshot(ctx)
		a.update(func() {
			if generation != a.generation || token != a.stackSync.token {
				return
			}
			a.stackSync.applying = false
			a.actionBusy = false
			// Every Apply attempt consumes the preview. Successful results are
			// shown separately; failures and CAS errors require a new source
			// read before another mutation can be approved.
			a.stackSync.plan = nil
			if len(result.Branches) > 0 || len(result.Pushes) > 0 {
				kept := result
				a.stackSync.result = &kept
			}
			if snapshotErr == nil {
				a.repositoryDetailsLoading = false
				a.snapshot = snapshot
				a.snapshotSeq++
				a.resetBranchCommits()
				a.resetCommitDetails()
				a.resetCommitPaging(snapshot)
				a.resetReflogPaging(snapshot)
			}
			if applyErr != nil {
				a.stackSync.applyError = safeError(applyErr)
				a.actionError = safeError(applyErr)
				if errors.Is(applyErr, repository.ErrStackSyncChanged) {
					a.stackSync.result = nil
					// Rejecting an old plan is not permission to keep displaying
					// it. Recompute immediately, preserving the visible reason.
					a.requestStackSyncPlan()
				}
				return
			}
			if snapshotErr != nil {
				a.stackSync.applyError = safeError(snapshotErr)
				a.actionError = safeError(snapshotErr)
			}
		})
	}()
}

func stackSyncShortOID(oid string) string {
	if len(oid) > 10 {
		return oid[:10]
	}
	if oid == "" {
		return "—"
	}
	return oid
}

func stackSyncRelationLabel(relation repository.StackSyncRelation) string {
	switch relation {
	case repository.StackSyncFastForward:
		return tr("ff")
	case repository.StackSyncRemoteRewritten:
		return tr("remote rewritten")
	case repository.StackSyncLocalAheadOnly:
		return tr("local ahead only")
	case repository.StackSyncUpToDate:
		return tr("up-to-date")
	case repository.StackSyncDiverged:
		return tr("diverged")
	case repository.StackSyncNoUpstream:
		return tr("no upstream")
	case repository.StackSyncUpstreamMissing:
		return tr("upstream missing")
	default:
		return string(relation)
	}
}

func stackSyncActionLabel(branch repository.StackSyncBranch) string {
	switch branch.Action {
	case repository.StackSyncActionUpdateRef:
		return trf("CAS update-ref → %s", stackSyncShortOID(branch.TargetOID))
	case repository.StackSyncActionMerge:
		if branch.Relation == repository.StackSyncFastForward {
			return trf("Real merge --ff-only → %s", stackSyncShortOID(branch.TargetOID))
		}
		return trf("Real merge → %s", stackSyncShortOID(branch.TargetOID))
	case repository.StackSyncActionRebase:
		return trf("Real rebase onto %s from %s", stackSyncShortOID(branch.TargetOID), stackSyncShortOID(branch.RebaseFromOID))
	case repository.StackSyncActionSkip:
		return tr("Skip local update")
	default:
		if branch.Publish {
			return tr("Publish with preview-OID lease")
		}
		return tr("No local change")
	}
}

func stackSyncMessageView(text string, danger bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/stack_sync.go
}

func stackSyncPlanBranchView(branch repository.StackSyncBranch) {
	// uiport: stub. Original: git show 6290ff7:internal/app/stack_sync.go
}

func stackSyncPlanView(plan repository.StackSyncPlan) {
	// uiport: stub. Original: git show 6290ff7:internal/app/stack_sync.go
}

func stackSyncResultBranchesView(result repository.StackSyncResult) {
	// uiport: stub. Original: git show 6290ff7:internal/app/stack_sync.go
}

// stackSyncPushGroups is display-only grouping. Applying and recording pushes
// remains independent per branch, and no group claims remote atomicity.
func stackSyncPushGroups(pushes []repository.StackSyncPushResult) [][]repository.StackSyncPushResult {
	byRemote := map[string][]repository.StackSyncPushResult{}
	for _, push := range pushes {
		byRemote[push.Remote] = append(byRemote[push.Remote], push)
	}
	remotes := make([]string, 0, len(byRemote))
	for remote := range byRemote {
		remotes = append(remotes, remote)
	}
	sort.Strings(remotes)
	groups := make([][]repository.StackSyncPushResult, 0, len(remotes))
	for _, remote := range remotes {
		group := byRemote[remote]
		sort.SliceStable(group, func(i, j int) bool { return group[i].Branch < group[j].Branch })
		groups = append(groups, group)
	}
	return groups
}

func stackSyncPushResultsView(result repository.StackSyncResult) {
	// uiport: stub. Original: git show 6290ff7:internal/app/stack_sync.go
}

func (a *app) stackSyncModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/stack_sync.go
}

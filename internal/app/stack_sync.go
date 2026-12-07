package app

import (
	"errors"
	"sort"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	c := ui.Current()
	if text == "" {
		return
	}
	color := style.Palette.Warning
	if danger {
		color = style.Palette.Danger
	}
	// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(style.TextColor(color), style.FontSize(c.Theme().FontSize-1)).Selectable()
}

func stackSyncPlanBranchView(branch repository.StackSyncBranch) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key("stack-sync-plan-branch:" + branch.Name)
	ui.Column().Style(style.Width(style.Fill), style.Gap(4), style.Padding(9, 10), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Radius(theme.Radius)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Icon(branchIcon).Style(style.FontSize(14), style.TextColor(style.Palette.Accent))
			ui.Text(branch.Name).Style(style.FontWeight(style.Bold), style.Grow(1), style.SingleLine(true)).Tooltip(branch.Ref)
			ui.Badge(stackSyncRelationLabel(branch.Relation))
			if branch.Current {
				ui.Badge(tr("Current"))
			}
		})
		action := ui.Text(stackSyncActionLabel(branch)).Style(style.TextColor(style.Palette.Text), style.SingleLine(true))
		richTooltip(action, richTip{Title: tr("Local and target commits"),
			Mono: []string{"local " + branch.LocalOID, "target " + branch.TargetOID}})
		ui.Row().Style(style.Gap(10)).Children(func() {
			oids := ui.Text(trf("%s → %s", stackSyncShortOID(branch.LocalOID), stackSyncShortOID(branch.TargetOID))).
				Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
			richTooltip(oids, richTip{Title: tr("Local → target"), Mono: []string{branch.LocalOID, branch.TargetOID}})
			if branch.Parent != "" {
				ui.Text(trf("parent %s", branch.Parent)).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true)).Tooltip(branch.ParentOID)
			}
			if branch.Ahead != 0 || branch.Behind != 0 {
				ui.Text(trf("ahead %d · behind %d", branch.Ahead, branch.Behind)).
					Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
			}
		})
		if branch.Upstream.Ref != "" {
			upstream := ui.Text(trf("upstream %s/%s · %s", branch.Upstream.Remote, branch.Upstream.RemoteBranch, stackSyncShortOID(branch.Upstream.OID))).
				Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true))
			richTooltip(upstream, richTip{Title: tr("Upstream"), Mono: []string{branch.Upstream.Ref, branch.Upstream.OID}})
		}
		if branch.WorktreePath != "" {
			operation := ""
			if branch.LiveOperation != "" {
				operation = trf(" · live %s", branch.LiveOperation)
			}
			ui.Text(trf("worktree %s%s", branch.WorktreePath, operation)).
				Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true)).Tooltip(branch.WorktreePath)
		}
		if branch.MayUseUpdateRefs {
			ui.Text(tr("rebase.updateRefs enabled: Git's real TODO owns matching refs; the CAS batch will not update them again.")).
				Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
		}
		for _, warning := range branch.Warnings {
			stackSyncMessageView(warning, false)
		}
		stackSyncMessageView(branch.Error, true)
	})
}

func stackSyncPlanView(plan repository.StackSyncPlan) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		ui.Text(trf("Base %s · %s", plan.MainBranch, stackSyncShortOID(plan.MainOID))).
			Style(style.TextColor(style.Palette.TextMuted)).Tooltip(plan.MainOID)
		ui.Text(trf("Current %s · plan %s", plan.CurrentBranch, stackSyncShortOID(plan.SourceID))).
			Style(style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).Tooltip(plan.SourceID)
		if len(plan.Merged) > 0 {
			ui.Text(trf("Excluded %d branch%s already merged into %s.", len(plan.Merged), pluralS(len(plan.Merged)), plan.MainBranch)).
				Style(style.TextColor(style.Palette.TextMuted))
		}
		if plan.RebaseUpdateRefs {
			ui.Text(tr("rebase.updateRefs is enabled. Refs actually listed in Git's generated TODO will be reported as rebase-driven.")).
				Style(style.TextColor(style.Palette.TextMuted))
		}
		if len(plan.Branches) == 0 {
			ui.Text(tr("No unmerged local branches need review.")).Style(style.TextColor(style.Palette.TextMuted))
			return
		}
		for _, branch := range plan.Branches {
			stackSyncPlanBranchView(branch)
		}
	})
}

func stackSyncResultBranchesView(result repository.StackSyncResult) {
	c := ui.Current()
	theme := c.Theme()
	if len(result.Branches) == 0 {
		return
	}
	ui.Text(tr("Local branch results")).Style(style.FontWeight(style.Bold))
	for _, branch := range result.Branches {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("stack-sync-result-branch:" + branch.Name)
		ui.Column().Style(style.Width(style.Fill), style.Gap(3), style.Padding(7, 9), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(theme.Radius)).Children(func() {
			title := branch.Name
			if branch.Updated {
				title += trf(" · %s → %s", stackSyncShortOID(branch.OldOID), stackSyncShortOID(branch.NewOID))
			} else if branch.Skipped {
				title += " · " + tr("skipped")
			}
			titleText := ui.Text(title).Style(style.FontWeight(style.Bold), style.SingleLine(true))
			richTooltip(titleText, richTip{Title: tr("Before → after"), Mono: []string{branch.OldOID, branch.NewOID}})
			if branch.Driver != "" {
				ui.Text(branch.Driver).Style(style.TextColor(style.Palette.Accent), style.FontSize(theme.FontSize-1))
			}
			if branch.UpdateRefsTODO != "" {
				ui.Text(trf("Driven by actual rebase TODO: %s", branch.UpdateRefsTODO)).
					Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true)).Tooltip(branch.UpdateRefsTODO)
			}
			for _, warning := range branch.Warnings {
				stackSyncMessageView(warning, false)
			}
			stackSyncMessageView(branch.Error, true)
		})
	}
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
	c := ui.Current()
	theme := c.Theme()
	if len(result.Pushes) == 0 {
		return
	}
	ui.Text(tr("Remote publication · independent, not transactional")).Style(style.FontWeight(style.Bold))
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, group := range stackSyncPushGroups(result.Pushes) {
		remote := group[0].Remote
		published := 0
		for _, push := range group {
			if push.Published {
				published++
			}
		}
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("stack-sync-push-remote:" + remote)
		ui.Column().Style(style.Width(style.Fill), style.Gap(5), style.Padding(8, 9), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(theme.Radius)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Icon(remotesIcon).Style(style.FontSize(14), style.TextColor(style.Palette.Accent))
				ui.Text(remote).Style(style.FontWeight(style.Bold), style.Grow(1))
				ui.Text(trf("%d/%d published", published, len(group))).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
			})
			for _, push := range group {
				color := style.Palette.Accent
				status := tr("Published")
				if !push.Published {
					color, status = style.Palette.Danger, tr("Failed")
				}
				ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
					ui.Textf(tr("%s · %s → %s/%s · %s"), status, push.Branch, push.Remote, push.RemoteBranch, stackSyncShortOID(push.LocalOID)).
						Style(style.TextColor(color), style.SingleLine(true)).Tooltip(push.LocalOID)
					ui.Text(trf("force-with-lease expected remote %s", stackSyncShortOID(push.ExpectedRemoteOID))).
						Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true)).Tooltip(push.ExpectedRemoteOID)
					if push.Error != "" {
						stackSyncMessageView(push.Error, true)
					}
				})
			}
		})
	}
	ui.Text(tr("Each remote branch was attempted independently. A failure does not roll back another remote or any local update.")).
		Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
}

func (a *app) stackSyncModal() {
	c := ui.Current()
	if !a.stackSync.open {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(style.Width(780), style.MaxWidth(style.Percent(94)), style.MaxHeight(style.Percent(92)), style.Padding(20), style.Gap(12), style.Background(style.Palette.
				Background), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border), style.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Sync stack")).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
					// TODO(mygo 1.0): .Background(style.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(34), style.Height(34), style.Radius(9), style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.Accent.Alpha(0.14))).Children(func() {
						ui.Icon(branchesIcon).Style(style.FontSize(18), style.TextColor(style.Palette.Accent))
					})
					ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
						ui.Text(tr("Sync stack")).Style(style.FontWeight(style.Bold), style.FontSize(17))
						ui.Text(tr("Review the frozen Git operation for every branch.")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
					})
					iconButton("Close stack sync", "Escape", closeIcon, a.stackSync.applying, a.closeStackSync)
				})
				ui.Row().Style(style.Align(style.End), style.Gap(12), style.Wrap(true)).Children(func() {
					publishBefore, modeBefore := a.stackSync.publish, a.stackSync.mode
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.stackSync.publish in a *ui.Signal and pass it
					recordedInput(ui.Checkbox(&a.stackSync.publish, tr("Publish changed branches"))).
						Disabled(a.stackSync.loading || a.stackSync.applying || a.stackSync.result != nil)
					// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep a.stackSync.mode in a *ui.Signal and pass it
					recordedInput(ui.Select(&a.stackSync.mode, []string{string(repository.StackSyncRebase), string(repository.StackSyncMerge)})).
						Label(tr("Divergence strategy")).Disabled(a.stackSync.loading || a.stackSync.applying || a.stackSync.result != nil)
					if publishBefore != a.stackSync.publish || modeBefore != a.stackSync.mode {
						a.stackSync.applyError = ""
						a.requestStackSyncPlan()
					}
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.stackSync.publish && a.stackSync.result == nil {
					ui.Text(tr("Every publish uses force-with-lease bound to that preview's remote OID. Pushes are independent, not a remote transaction.")).
						Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
				}
				stackSyncMessageView(a.stackSync.planError, true)
				stackSyncMessageView(a.stackSync.applyError, true)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.stackSync.loading {
					ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Spinner().Label(tr("Building a fresh stack sync plan"))
						ui.Text(tr("Reading live refs, topology, upstreams, worktrees, and operations…")).
							Style(style.TextColor(style.Palette.TextMuted))
					})
				}
				ui.ScrollView().Style(style.Grow(1)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Padding(0, 6, 0, 0)).Children(func() {
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if a.stackSync.result != nil {
							failures := 0
							for _, push := range a.stackSync.result.Pushes {
								if !push.Published {
									failures++
								}
							}
							title := tr("Stack sync results")
							if failures > 0 {
								title = trf("Stack sync finished with %d publication failure%s", failures, pluralS(failures))
							}
							// TODO(mygo 1.0): .TextColor(map[bool]style.Color{true: style.Palette.Warning, false: style.Palette.Accent}[failures > 0]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(title).Style(style.FontWeight(style.Bold), style.TextColor(map[bool]style.Color{true: style.Palette.Warning, false: style.Palette.Accent}[failures > 0]))
							stackSyncResultBranchesView(*a.stackSync.result)
							stackSyncPushResultsView(*a.stackSync.result)
						} else if a.stackSync.plan != nil {
							stackSyncPlanView(*a.stackSync.plan)
						} else if !a.stackSync.loading && a.stackSync.planError == "" {
							ui.Text(tr("Provide a fresh plan to review stack synchronization.")).Style(style.TextColor(style.Palette.TextMuted))
						}
					})
				})
				ui.Row().Style(style.Justify(style.End), style.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Close")).Disabled(a.stackSync.applying).OnClick(func() {
						a.closeStackSync()
					})
					refreshLabel := tr("Refresh plan")
					if a.stackSync.result != nil {
						refreshLabel = tr("New plan")
					}
					// TODO(mygo 1.0): this handler changes a.stackSync.applyError, a.actionError, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					navButton(refreshLabel).Disabled(a.stackSync.loading || a.stackSync.applying).OnClick(func() {
						a.stackSync.applyError = ""
						a.actionError = ""
						a.requestStackSyncPlan()
					})
					navPrimaryButton(tr("Apply plan")).
						Disabled(a.stackSync.loading || a.stackSync.applying || a.stackSync.plan == nil || !a.stackSync.plan.CanApply()).
						OnClick(func() {
							a.beginApplyStackSync()
						})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if (panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape)) && !a.stackSync.applying {
				a.closeStackSync()
			}
		})
	})
}

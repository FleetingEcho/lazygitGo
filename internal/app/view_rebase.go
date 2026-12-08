package app

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// resetRebaseWorkspace drops repository-bound plans, marks and pending reads
// before another repository (or the picker) becomes visible. Tokens invalidate
// any editor read which was already in flight for the old session.
func (a *app) resetRebaseWorkspace() {
	a.rebaseModalOpen = false
	a.markedBaseCommit = repository.Commit{}
	a.selectedRebaseStep = -1
	a.rebaseTargetRef = ""
	a.rebaseDraft = nil
	a.rebasePlanToken++
	a.rebasePlan = nil
	a.rebasePlanText = ""
	a.rebasePlanEditorOpen = false
	a.rebasePlanLoading = false
	a.rebasePlanError = ""
}

func (a *app) activeRebaseState() *repository.OperationState {
	state := a.snapshot.OperationState
	if state == nil || (state.Type != repository.OperationTypeRebase && state.Type != repository.OperationTypePullRebase) {
		return nil
	}
	return state
}

// openRebaseWorkspace opens the Rebase TODO modal over whichever page is
// showing. Everything about a rebase lives there: the live steps and their
// Continue, Skip and Abort actions, the target-branch form for a new plan, and
// the todo editor.
func (a *app) openRebaseWorkspace() {
	a.rebaseModalOpen = true
}

// closeRebaseModal closes the whole modal, including its editor view.
func (a *app) closeRebaseModal() {
	a.rebaseModalOpen = false
	if a.rebasePlanEditorOpen {
		a.closeRebasePlanEditor()
	}
}

func (a *app) visibleRebaseSteps() []repository.OperationStep {
	if state := a.activeRebaseState(); state != nil {
		return state.Steps
	}
	if a.rebaseDraft != nil {
		return a.rebaseDraft.Steps
	}
	return nil
}

func rebaseStepLabel(step repository.OperationStep) string {
	description := step.Subject
	if step.Action == "update-ref" {
		description = step.UpdateRef
	} else if description == "" {
		description = strings.TrimSpace(step.Raw)
	}
	return fmt.Sprintf("%s · %s · %s", step.Status, step.Action, description)
}

func (a *app) markRebaseBase(commit repository.Commit) {
	if a.markedBaseCommit.Hash == commit.Hash {
		a.markedBaseCommit = repository.Commit{}
		return
	}
	// History loaders carry Git's full object ID. Keeping that value instead
	// of ShortHash makes the later --onto boundary immutable and unambiguous.
	a.markedBaseCommit = commit
	a.markedBaseCommit.ShortHash = ""
}

func (a *app) rebasePlans(session repository.Session) (repository.RebasePlanSession, error) {
	plans, ok := session.(repository.RebasePlanSession)
	if !ok {
		return nil, fmt.Errorf("%w: this session cannot read and compare Git's live rebase todo", repository.ErrOperationUnsupported)
	}
	return plans, nil
}

// rebaseOntoBranch centralizes marked-base behavior for local and remote
// branch menus. The legacy no-mark path remains exactly RebaseOntoBranch.
func (a *app) rebaseOntoBranch(ctx context.Context, session repository.Session, name string) error {
	if a.markedBaseCommit.Hash == "" {
		return requireBranchRemoteSession(session).RebaseOntoBranch(ctx, name)
	}
	plans, err := a.rebasePlans(session)
	if err != nil {
		return err
	}
	return plans.RebaseOntoBranchFromBase(ctx, name, a.markedBaseCommit.Hash)
}

func (a *app) clearMarkedRebaseBase() {
	a.markedBaseCommit = repository.Commit{}
}

func rebaseStepStatusColor(theme *ui.Theme, status repository.OperationStepStatus) s.Color {
	switch status {
	case repository.OperationStepCurrent:
		return theme.Warning
	case repository.OperationStepDone:
		return theme.Success
	default:
		return theme.TextMuted
	}
}

func rebaseStepDescription(step repository.OperationStep) string {
	if step.Action == "update-ref" {
		return step.UpdateRef
	}
	if step.Subject != "" {
		return step.Subject
	}
	return strings.TrimSpace(step.Raw)
}

// rebaseStepRow renders the operation model, never a Commit row. In
// particular, update-ref has no fabricated commit hash and every full SHA is
// available as selectable text rather than only a short display hash.
func (a *app) rebaseStepRow(row ui.ListRow, step repository.OperationStep) {
	c := ui.Current()
	theme := c.Theme()
	muted := secondaryRowColor(theme, row)
	status := string(step.Status)
	if status == "" {
		status = "draft"
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	width, _ := c.Size()
	narrow := width < 900 || (len(step.Hash) > 40 && width < 1200)
	badge := func() {
		ui.Badge(strings.ToUpper(step.Action)).Tooltip(step.Raw)
		statusColor := rowStatusColor(theme, row, rebaseStepStatusColor(theme, step.Status))
		// TODO(mygo 1.0): .TextColor(statusColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Badge(tr(status)).Style(s.TextColor(statusColor))
	}
	hash := func() {
		if step.Hash != "" {
			text := ui.Text(step.Hash).Style(s.TextColor(muted), s.FontSize(theme.FontSize-1), s.MinWidth(0)).Tooltip(step.Hash).Selectable()
			if narrow {
				// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
				text.Grow(1)
			} else {
				// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .SingleLine is an attribute now: put s.SingleLine(true) in the element's Style, given a signal or a function of the state
				text.SingleLine().Shrink(1)
			}
		}
	}
	description := rebaseStepDescription(step)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if narrow {
		ui.Column().Style(s.Gap(3), s.Padding(7, 8)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				badge()
				if step.Action == "update-ref" {
					ui.Text(tr("updates")).Style(s.TextColor(muted), s.FontSize(theme.FontSize-1))
				}
			})
			hash()
			ui.Text(description).Style(s.TextColor(rowStatusColor(theme, row, s.Palette.Text)), s.MinWidth(0)).Tooltip(step.Raw)
		})
		return
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(7, 8)).Children(func() {
		badge()
		if step.Hash != "" {
			// Leave enough room for every hexadecimal character at the current
			// font size. Long SHA-256 IDs switch to the wrapping row above.
			hashWidth := float32(len(step.Hash))*theme.FontSize*0.65 + 8
			// TODO(mygo 1.0): .Width(hashWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(hashWidth)).Children(hash)
		}
		ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(description).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(step.Raw)
			if step.Action == "update-ref" {
				ui.Text(tr("Git updates this ref when the rebase finishes")).Style(s.TextColor(muted), s.FontSize(theme.FontSize-2), s.SingleLine(true))
			}
		})
	})
}

func (a *app) rebaseOperationButtons() {
	if a.activeRebaseState() == nil {
		return
	}
	conflicts := conflictedFileCount(a.snapshot.Files)
	state := a.activeRebaseState()
	planReadable := state == nil || state.StepsError == ""
	if conflicts > 0 {
		iconTextButton("Resolve conflicts", "Open the existing conflict resolver in Changes", conflictIcon, false, func() {
			a.rebaseModalOpen = false
			a.setWorkspaceTab(sectionChanges)
		})
	}
	if a.operationCan(repository.OperationActionContinue) {
		tooltip := "Continue through preflight and the Operation driver"
		if a.location.IsRemote() {
			tooltip = "Continue checks use fully trusted local commands and are disabled for SSH workspaces"
		}
		iconTextButtonState("Continue", tooltip, continueIcon, false,
			a.actionBusy || conflicts > 0 || !planReadable, a.confirmContinueOperation)
	}
	if a.operationCan(repository.OperationActionSkip) {
		iconTextButtonState("Skip", "Skip the current Git todo step", skipIcon, false, a.actionBusy || !planReadable, a.confirmSkipOperation)
	}
	if a.operationCan(repository.OperationActionAbort) {
		iconTextButton("Abort", "Abort through the Operation driver", abortIcon, a.actionBusy, a.confirmAbortOperation)
	}
}

// rebaseOverviewBody is the modal's first view: the live rebase with its
// steps and actions, or the form that starts a new plan.
func (a *app) rebaseOverviewBody(listHeight float32) {
	c := ui.Current()
	theme := c.Theme()
	state := a.activeRebaseState()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if state != nil {
		if state.StepsError != "" {
			ui.Text(state.StepsError).Style(s.TextColor(s.Palette.Danger)).Tooltip(state.StepsError)
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Text(tr("Current / pending / done steps come from Git's done and git-rebase-todo files.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1), s.MinWidth(160))
			a.rebaseOperationButtons()
		})
		if state.OntoSHA != "" {
			ui.Text(tr("onto ")+state.OntoSHA).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted), s.MinWidth(0)).Tooltip(state.OntoSHA).Selectable()
		}
	} else {
		a.rebaseDraftControls()
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.rebasePlanError != "" {
		ui.Text(a.rebasePlanError).Style(s.TextColor(s.Palette.Danger)).Tooltip(a.rebasePlanError)
	}
	steps := a.visibleRebaseSteps()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(steps) == 0 {
		ui.Column().Style(s.Width(s.Fill), s.Height(min(listHeight, 220)), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(20)).Children(func() {
			ui.Icon(rebaseIcon).Style(s.FontSize(28), s.TextColor(s.Palette.TextMuted))
			ui.Text(tr("No rebase todo to display")).Style(s.FontWeight(s.Bold))
			ui.Text(tr("Choose a target ref to generate Git's actual plan, or start a rebase from a branch.")).
				Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(520))
		})
		return
	}
	// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
	list := a.keyboardList(&a.rebaseStepList, len(steps)).Style(s.Width(s.Fill), s.Height(listHeight)).Rows(func(row ui.ListRow) {
		a.rebaseStepRow(row.Context, row, steps[row.Index])
	})
	a.keyboardListChanged(&a.rebaseStepList, list)
	if state != nil && a.selectedRebaseStep >= 0 && a.selectedRebaseStep < len(steps) {
		a.rebaseStepActions(steps[a.selectedRebaseStep])
	}
}

func (a *app) rebaseDraftControls() {
	c := ui.Current()
	theme := c.Theme()
	ui.Column().Style(s.Gap(7), s.Padding(9, 10), s.Background(s.Palette.Surface), s.Radius(theme.Radius)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.rebaseDraft == nil {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.rebaseTargetRef in a *ui.Signal and pass it
				recordedField(ui.TextInput(&a.rebaseTargetRef)).Label(tr("Rebase target ref")).Placeholder(tr("target-branch")).
					Style(s.Grow(1), s.MinWidth(220)).Disabled(a.actionBusy)
				navPrimaryButton(tr("Prepare plan")).Disabled(a.actionBusy || strings.TrimSpace(a.rebaseTargetRef) == "").OnClick(func() {
					a.prepareRebasePlan()
				})
			})
		} else {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Badge(tr("Draft generated by Git"))
				ui.Text(a.rebaseDraft.TargetRef).Style(s.FontWeight(s.Bold))
				ui.Spacer().Style(s.Grow(1))
				navPrimaryButton(tr("Edit & start")).Disabled(a.actionBusy).OnClick(func() {
					a.openDraftRebasePlan()
				})
			})
		}
		markedBase := a.markedBaseCommit.Hash
		if a.rebaseDraft != nil {
			// A prepared draft owns its resolved boundary. Clearing a later UI
			// mark cannot turn this draft into an ordinary rebase.
			markedBase = a.rebaseDraft.MarkedBaseSHA
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if markedBase != "" {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.Wrap(true)).Children(func() {
				ui.Badge(tr("Marked base"))
				ui.Text(markedBase).Style(s.FontSize(theme.FontSize-1), s.MinWidth(0), s.Grow(1)).Tooltip(markedBase).Selectable()
				navButton(tr("Clear mark")).Disabled(a.rebaseDraft != nil).OnClick(func() {
					a.clearMarkedRebaseBase()
				})
			})
			ui.Text(tr("The draft will use git rebase --onto <target> <full-base-SHA>.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		} else {
			ui.Text(tr("No marked base: an ordinary rebase will not pass --onto.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		}
	})
}

func (a *app) prepareRebasePlan() {
	if a.actionBusy || a.session == nil {
		return
	}
	target := strings.TrimSpace(a.rebaseTargetRef)
	marked := a.markedBaseCommit.Hash
	a.rebasePlanError = ""
	var prepared repository.RebasePlan
	a.beginRepositoryActionMessage("", "", func(ctx context.Context, session repository.Session) error {
		plans, err := a.rebasePlans(session)
		if err != nil {
			return err
		}
		prepared, err = plans.PrepareRebasePlan(ctx, repository.RebasePlanOptions{TargetRef: target, MarkedBase: marked})
		return err
	}, func() {
		a.rebaseDraft = &prepared
		a.openDraftRebasePlan()
	})
}

func (a *app) openActiveRebasePlan() {
	if a.session == nil || a.actionBusy || a.activeRebaseState() == nil {
		return
	}
	a.rebasePlanToken++
	token := a.rebasePlanToken
	session := a.session
	ctx := a.repositoryWork.Context()
	a.rebasePlanEditorOpen = true
	a.rebasePlanLoading = true
	a.rebasePlanError = ""
	a.rebasePlan = nil
	a.rebasePlanText = ""
	go func() {
		defer a.recoverBackground()
		plans, err := a.rebasePlans(session)
		var plan repository.RebasePlan
		if err == nil {
			plan, err = plans.ReadRebasePlan(ctx)
		}
		a.update(func() {
			if token != a.rebasePlanToken || !a.rebasePlanEditorOpen {
				return
			}
			a.rebasePlanLoading = false
			if err != nil {
				a.rebasePlanError = safeError(err)
				return
			}
			a.rebasePlan = &plan
			a.rebasePlanText = plan.Text
		})
	}()
}

func (a *app) openDraftRebasePlan() {
	if a.rebaseDraft == nil {
		return
	}
	plan := *a.rebaseDraft
	a.rebasePlan = &plan
	a.rebasePlanText = plan.Text
	a.rebasePlanError = ""
	a.rebasePlanLoading = false
	a.rebasePlanEditorOpen = true
	a.rebasePlanToken++
}

func (a *app) closeRebasePlanEditor() {
	a.rebasePlanEditorOpen = false
	a.rebasePlanLoading = false
	a.rebasePlan = nil
	a.rebasePlanText = ""
	a.rebasePlanToken++
}

func (a *app) saveRebasePlan() {
	plan := a.rebasePlan
	if plan == nil || a.actionBusy {
		return
	}
	edited := a.rebasePlanText
	active := plan.Active
	message := tr("Updated the active rebase todo")
	if !active {
		message = tr("Started the rebase plan")
	}
	a.beginRepositoryActionMessage(message, "", func(ctx context.Context, session repository.Session) error {
		plans, err := a.rebasePlans(session)
		if err != nil {
			return err
		}
		if active {
			return plans.EditRebasePlan(ctx, *plan, edited)
		}
		return plans.StartRebasePlan(ctx, *plan, edited)
	}, func() {
		if active {
			a.closeRebasePlanEditor()
		} else {
			a.rebaseDraft = nil
			a.clearMarkedRebaseBase()
			a.closeRebaseModal()
		}
	})
}

// replaceRebaseRawLine replaces exactly one complete executable line. Counting
// exact lines, rather than substrings, prevents a duplicate or a comment from
// being changed accidentally.
func replaceRebaseRawLine(text, oldLine, newLine string) (string, error) {
	lines := strings.Split(text, "\n")
	found := 0
	for index, line := range lines {
		if line == oldLine {
			lines[index] = newLine
			found++
		}
	}
	if found != 1 {
		return "", fmt.Errorf("rebase step line occurs %d times; refresh and select it again", found)
	}
	return strings.Join(lines, "\n"), nil
}

func rebaseActionLine(raw, action string) string {
	_, rest := splitRebaseInstructionForView(raw)
	return action + " " + rest
}

func splitRebaseInstructionForView(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if index := strings.IndexAny(raw, " \t"); index >= 0 {
		return raw[:index], strings.TrimSpace(raw[index+1:])
	}
	return raw, ""
}

func (a *app) changeActiveRebaseStep(step repository.OperationStep, action string) {
	if a.actionBusy || a.session == nil || step.Status != repository.OperationStepPending || step.Hash == "" {
		return
	}
	run := func() {
		a.beginRepositoryActionMessage(trf("Changed %s to %s", step.Hash, action), "", func(ctx context.Context, session repository.Session) error {
			plans, err := a.rebasePlans(session)
			if err != nil {
				return err
			}
			plan, err := plans.ReadRebasePlan(ctx)
			if err != nil {
				return err
			}
			matched := false
			edited := plan.Text
			for _, candidate := range plan.Steps {
				if candidate.Hash != step.Hash || candidate.Raw != step.Raw {
					continue
				}
				if matched {
					return fmt.Errorf("rebase step %s is duplicated; edit the whole todo instead", step.Hash)
				}
				matched = true
				edited, err = replaceRebaseRawLine(plan.Text, candidate.Raw, rebaseActionLine(candidate.Raw, action))
				if err != nil {
					return err
				}
			}
			if !matched {
				return fmt.Errorf("%w: selected step is no longer pending", repository.ErrRebasePlanChanged)
			}
			return plans.EditRebasePlan(ctx, plan, edited)
		}, nil)
	}
	if action != "drop" {
		run()
		return
	}
	a.askConfirm(confirmRequest{
		title: "Drop Rebase Step", message: trf("Change %s to drop?", step.Hash),
		detail:       tr("The line remains in Git's todo as an explicit drop; it is not deleted."),
		confirmLabel: "Drop step", destructive: true, run: run,
	})
}

func (a *app) rebaseStepActions(step repository.OperationStep) {
	c := ui.Current()
	if step.Status != repository.OperationStepPending || step.Hash == "" {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center), s.Wrap(true)).Children(func() {
		// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(tr("Selected pending commit:")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().FontSize-1))
		for _, action := range []string{"pick", "reword", "edit", "squash", "fixup", "drop"} {
			action := action
			button := navButton(tr(action)).Disabled(a.actionBusy || step.Action == action)
			button.OnClick(func() {
				a.changeActiveRebaseStep(step, action)
			})
		}
	})
}

// rebasePlanModal is the Rebase TODO dialog. It shows the rebase overview, or
// its todo editor once a plan is being edited; both live in the same dialog so
// opening Rebase never replaces the page underneath.
func (a *app) rebasePlanModal() {
	c := ui.Current()
	if !(a.rebaseModalOpen || a.rebasePlanEditorOpen) || a.confirm != nil {
		return
	}
	theme := c.Theme()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, windowHeight := c.Size()
	editing := a.rebasePlanEditorOpen
	editorHeight := min(max(windowHeight-300, 100), 440)
	listHeight := min(max(windowHeight-340, 160), 420)
	state := a.activeRebaseState()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(900), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Padding(20), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4), s.Overflow(s.Clip)).
				Role(ui.RoleDialog).Label(tr("Rebase TODO")).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(rebaseIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(tr("Rebase TODO")).Style(s.FontSize(18), s.FontWeight(s.Bold))
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if state != nil {
								ui.Badge(operationProgress(*state))
							}
						})
						hint := "Start or inspect a real Git rebase plan."
						if editing {
							hint = "The complete plan is compared before anything is replaced."
						}
						ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					})
					if !editing {
						if state != nil {
							iconTextButton("Edit TODO", "Compare-and-swap edit Git's complete remaining todo", editIcon,
								a.actionBusy, a.openActiveRebasePlan)
						} else if a.rebaseDraft != nil {
							iconTextButton("New plan", "Discard this draft and generate another", stageIcon, a.actionBusy, func() {
								a.rebaseDraft = nil
								a.rebasePlanError = ""
							})
						}
					}
					iconButton("Close rebase plan", "Escape", closeIcon, a.actionBusy, a.closeRebaseModal)
				})
				// The body can shrink and scroll while the header and action row
				// stay committed inside the panel on compact-height windows.
				ui.ScrollView().Style(s.Grow(1)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						if !editing {
							a.rebaseOverviewBody(listHeight)
							return
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if a.rebasePlanLoading {
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Spinner().Label(tr("Loading Git's rebase todo"))
								ui.Text(tr("Loading Git's rebase todo…")).Style(s.TextColor(s.Palette.TextMuted))
							})
						} else if a.rebasePlan != nil {
							if a.rebasePlan.Active {
								ui.Badge(tr("Active todo · whole-file CAS"))
							} else {
								ui.Badge(tr("Draft · captured from Git"))
							}
							// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.rebasePlanText in a *ui.Signal and pass it
							// TODO(mygo 1.0): .Height(editorHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.TextArea(&a.rebasePlanText).Label(tr("Complete Git rebase todo")).
								Style(s.Height(editorHeight)).Disabled(a.actionBusy)
							ui.Text(tr("Change pick/reword/edit/squash/fixup/drop or reorder lines. Do not delete or duplicate lines; exec, update-ref, reset, label and merge directives are preserved.")).
								Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if a.rebasePlanError != "" {
							ui.Text(a.rebasePlanError).Style(s.TextColor(s.Palette.Danger))
						}
					})
				})
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					if !editing {
						dialogSecondaryButton(tr("Close")).Disabled(a.actionBusy).OnClick(func() {
							a.closeRebaseModal()
						})
						return
					}
					cancel := tr("Back")
					dialogSecondaryButton(cancel).Label(tr("Back to the rebase overview")).Disabled(a.actionBusy).OnClick(func() {
						a.closeRebasePlanEditor()
					})
					label := tr("Start rebase")
					if a.rebasePlan != nil && a.rebasePlan.Active {
						label = tr("Save TODO")
					}
					navPrimaryButton(label).Disabled(a.actionBusy || a.rebasePlanLoading || a.rebasePlan == nil).OnClick(func() {
						a.saveRebasePlan()
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if !a.actionBusy && (panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape)) {
				if editing {
					a.closeRebasePlanEditor()
				} else {
					a.closeRebaseModal()
				}
			}
		})
	})
}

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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_rebase.go
}

func (a *app) rebaseOperationButtons() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_rebase.go
}

// rebaseOverviewBody is the modal's first view: the live rebase with its
// steps and actions, or the form that starts a new plan.
func (a *app) rebaseOverviewBody(listHeight float32) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_rebase.go
}

func (a *app) rebaseDraftControls() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_rebase.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/view_rebase.go
}

// rebasePlanModal is the Rebase TODO dialog. It shows the rebase overview, or
// its todo editor once a plan is being edited; both live in the same dialog so
// opening Rebase never replaces the page underneath.
func (a *app) rebasePlanModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_rebase.go
}

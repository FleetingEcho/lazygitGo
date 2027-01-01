package app

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Forms an agent fills in for the user, who looks at them and presses the button,
// or does not. Nothing here carries anything out.

const (
	agentPrepareLimit = 2 * time.Hour
	agentTitleMost    = 1000
	agentBodyMost     = 60000
	agentPrepared     = "It is filled in and waits for the user, who may change it or leave it. Nothing has been done yet."
)

type preparedResult struct {
	Outcome string `json:"outcome"`
	Commit  string `json:"commit,omitempty"`
	Subject string `json:"subject,omitempty"`
	Number  int    `json:"number,omitempty"`
	URL     string `json:"url,omitempty"`
	Hook    string `json:"hook,omitempty"`
	// Edited says that the user changed what was filled in.
	Edited bool `json:"edited,omitempty"`
}

func dismissed() (preparedResult, error) { return preparedResult{Outcome: "dismissed"}, nil }

// agentProse is text for a field the user reads before using it: as it is, but
// without what cannot be seen.
func agentProse(text string, most int) (string, error) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if len(text) > most {
		return "", agentFail("invalid_params", "the text is longer than %d bytes", most)
	}
	for _, r := range text {
		if r != '\n' && r != '\t' && hiddenRune(r) {
			return "", agentFail("invalid_params", "the text holds a character that cannot be seen, %U", r)
		}
	}
	return text, nil
}

// replacing fills a form in, after asking where the user has written in it.
func (a *app) replacing(written bool, refused *bool, fill func()) {
	if !written {
		fill()
		return
	}
	*refused = true
	a.askConfirm(confirmRequest{title: "Replace what you have written?", message: "A coding agent has a text for this form.",
		confirmLabel: "Replace", cautious: true, run: func() { *refused = false; fill() }})
}

func prepareCommitAction(c *agentCall) (any, error) {
	var args struct{ Title, Body, Note, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	title, err := agentProse(args.Title, agentTitleMost)
	if err != nil {
		return nil, err
	}
	body, err := agentProse(args.Body, agentBodyMost)
	if err != nil {
		return nil, err
	}
	if title == "" || strings.Contains(title, "\n") {
		return nil, agentFail("invalid_params", "title is one line, and body the rest")
	}
	words := commitWords{title, body}
	before, refused := "", false
	a, _, err := c.show(args.Repo, agentPage{name: "Changes", note: args.Note, section: sectionChanges, open: func(a *app) error {
		if a.jjMode() {
			return agentFail("unsupported", "a jj repository has no commit form")
		}
		if a.commitAmend {
			return agentFail("busy", "the user is amending a commit")
		}
		a.setWorkspaceTab(sectionChanges)
		before = a.snapshot.HeadHash
		a.replacing(!a.commitWords().empty() && !a.commitWords().same(words), &refused, func() {
			a.setCommitWords(words)
			a.commitBoxShown = true
			a.changed()
		})
		return nil
	}})
	if err != nil {
		return nil, err
	}
	c.waiting(agentPrepared, nil)
	last, empty := words, time.Time{}
	var result preparedResult
	return &result, c.until(func() (bool, error) {
		if c.shell.tabOf(a) == nil || a.state != stateReady {
			return false, agentFail("repo_not_found", "the repository was closed")
		}
		if refused {
			if a.confirm == nil {
				return false, agentFail("denied", "the user kept what they had written")
			}
			return false, nil
		}
		now := a.commitWords()
		if head := a.snapshot.HeadHash; head != before && !a.actionBusy {
			made, read := commitMadeOn(a.snapshot.Commits, head, before, last.summary, now.empty())
			if made.Hash != "" {
				result = preparedResult{Outcome: "committed", Commit: made.Hash, Subject: made.Subject, Edited: !last.same(words)}
				return true, nil
			}
			if read {
				// A checkout, a pull or the like: the form still waits.
				before = head
			}
		}
		if !now.empty() {
			last, empty = now, time.Time{}
			return false, nil
		}
		// A commit clears the box a moment before the new HEAD is read.
		if empty.IsZero() || a.actionBusy {
			empty = time.Now()
		}
		if time.Since(empty) > 5*time.Second {
			result, _ = dismissed()
			return true, nil
		}
		return false, nil
	})
}

// commitMadeOn finds the commit that a form made since HEAD was before: the one on
// top of it with the form's subject, or any single one where the form was
// emptied, as a hook may have changed the subject. read is false while the
// commits of the new HEAD are not there yet.
func commitMadeOn(commits []repository.Commit, head, before, subject string, emptied bool) (made repository.Commit, read bool) {
	known := make(map[string]repository.Commit, len(commits))
	for _, commit := range commits {
		known[commit.Hash] = commit
	}
	if _, read = known[head]; !read {
		return made, false
	}
	var named repository.Commit
	steps := 0
	for at := head; ; steps++ {
		commit, ok := known[at]
		if !ok || steps == len(commits) {
			return made, true
		}
		if commit.Subject == strings.TrimSpace(subject) {
			named = commit
		}
		parent := ""
		if len(commit.Parents) > 0 {
			parent = commit.Parents[0]
		}
		if parent != before {
			at = parent
			continue
		}
		if named.Hash == "" && emptied && steps == 0 {
			named = commit
		}
		return named, true
	}
}

func prepareChangeRequestAction(c *agentCall) (any, error) {
	var args struct {
		Title, Body, Source, Target, Note, Repo string
		Draft                                   bool
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	title, err := agentProse(args.Title, agentTitleMost)
	if err != nil {
		return nil, err
	}
	body, err := agentProse(args.Body, agentBodyMost)
	if err != nil {
		return nil, err
	}
	if title == "" || strings.Contains(title, "\n") {
		return nil, agentFail("invalid_params", "title is required, on one line")
	}
	refused := false
	var made *newRequestMade
	a, _, err := c.show(args.Repo, agentPage{name: "New pull request", note: args.Note, section: -1, open: func(a *app) error {
		if !a.requestCreateInApp() {
			return agentFail("unsupported", "lazygitGo has no form for this repository's requests")
		}
		branch := a.currentRequestBranch()
		if args.Source != "" {
			if branch = a.requestBranchNamed(args.Source); branch == (repository.RequestBranch{}) {
				return agentFail("target_not_found", "there is no branch %q", shorten(args.Source, 100))
			}
		}
		if a.newRequestBusy() {
			return agentFail("busy", "a request is being created")
		}
		a.openNewRequestFrom(branch)
		form := &a.newRequest
		if !form.open {
			return agentFail("unsupported", "the form does not open here")
		}
		form.made = &newRequestMade{}
		made = form.made
		a.replacing(form.text.written(), &refused, func() {
			form := &a.newRequest
			form.text.title, form.text.body, form.text.draft = title, body, args.Draft
			// It stays as it is when the project's template arrives.
			form.text.givenTitle, form.text.givenBody = "", ""
			a.setNewRequestTarget(args.Target)
			a.changed()
		})
		return nil
	}})
	if err != nil {
		return nil, err
	}
	c.waiting(agentPrepared, nil)
	var result preparedResult
	return &result, c.until(func() (bool, error) {
		form := &a.newRequest
		switch {
		case made.done:
			result = preparedResult{Outcome: "created", Number: made.request.Number, URL: made.request.URL, Subject: made.request.Title, Edited: made.request.Title != title}
			return true, nil
		case refused && a.confirm == nil:
			return false, agentFail("denied", "the user kept what they had written")
		case form.made != made || !form.open && !a.newRequestBusy():
			result, _ = dismissed()
			return true, nil
		}
		return false, nil
	})
}

var agentRebaseActions = []string{"pick", "reword", "edit", "squash", "fixup", "drop"}

type plannedStep struct {
	Commit string `json:"commit"`
	Action string `json:"action"`
}

// planRebase writes the plan Git made with the steps in the order and with the
// actions asked for. Each commit has to be there once.
func planRebase(plan repository.RebasePlan, steps []plannedStep) (string, error) {
	var left []repository.OperationStep
	for _, step := range plan.Steps {
		if _, name := splitRebaseInstructionForView(step.Raw); (step.Action == "label" || step.Action == "reset") && strings.HasPrefix(name, "onto") {
			continue // where Git begins, which stays first
		}
		left = append(left, step)
		if step.Hash == "" || !slices.Contains(agentRebaseActions, step.Action) {
			return "", agentFail("unsupported", "the plan holds %q; only a plan of plain commits can be prepared", step.Action)
		}
	}
	raw := map[string]bool{}
	for _, step := range left {
		raw[step.Raw] = true
	}
	var lines []string
	for _, step := range steps {
		if !slices.Contains(agentRebaseActions, step.Action) {
			return "", agentFail("invalid_params", "action must be one of %s", strings.Join(agentRebaseActions, ", "))
		}
		if len(step.Commit) < 4 {
			return "", agentFail("invalid_params", "commit must be a hash")
		}
		at := slices.IndexFunc(left, func(one repository.OperationStep) bool {
			return strings.HasPrefix(one.Hash, step.Commit) || strings.HasPrefix(step.Commit, one.Hash)
		})
		if at < 0 {
			return "", agentFail("invalid_params", "%s is not in the plan, or is there twice", shorten(step.Commit, 50))
		}
		if len(lines) == 0 && (step.Action == "squash" || step.Action == "fixup") {
			return "", agentFail("invalid_params", "the first commit has none before it to go into")
		}
		lines = append(lines, rebaseActionLine(left[at].Raw, step.Action))
		left = slices.Delete(left, at, at+1)
	}
	if len(left) > 0 {
		var missing []string
		for _, step := range left {
			missing = append(missing, step.Hash+" "+step.Subject)
		}
		return "", agentFail("invalid_params", "steps must hold every commit of the plan, oldest first; missing: %s", shorten(strings.Join(missing, "; "), 1500))
	}
	var out []string
	for line := range strings.SplitSeq(plan.Text, "\n") {
		if raw[strings.TrimSpace(line)] || raw[line] {
			if len(lines) > 0 {
				out = append(out, lines[0])
				lines = lines[1:]
			}
			continue
		}
		out = append(out, line)
	}
	if len(lines) > 0 {
		return "", agentFail("unsupported", "the plan Git made cannot be changed")
	}
	return strings.Join(out, "\n"), nil
}

func prepareRebasePlanAction(c *agentCall) (any, error) {
	var args struct {
		Onto, Branch, Note, Repo string
		Steps                    []plannedStep
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	onto := strings.TrimSpace(args.Onto)
	if onto == "" || strings.HasPrefix(onto, "-") || len(args.Steps) == 0 {
		return nil, agentFail("invalid_params", "onto and steps are required")
	}
	if branch := strings.TrimPrefix(strings.TrimSpace(args.Branch), "refs/heads/"); branch != "" {
		if moved, err := c.switchForRebase(args.Repo, branch, onto, args.Note, args.Steps); err != nil {
			return nil, err
		} else if !moved {
			result, _ := dismissed()
			return &result, nil
		}
	}
	var plan repository.RebasePlan
	text := ""
	a, _, err := c.show(args.Repo, agentPage{name: "Rebase TODO", note: args.Note, section: -1,
		check: func(ctx context.Context, session repository.Session, jj bool) error {
			plans, ok := session.(repository.RebasePlanSession)
			if jj || !ok {
				return agentFail("unsupported", "this repository has no rebase plans")
			}
			if _, err := resolveRef(ctx, session, onto); err != nil {
				return err
			}
			var err error
			if plan, err = plans.PrepareRebasePlan(ctx, repository.RebasePlanOptions{TargetRef: onto}); err != nil {
				return agentFail("unsupported", "%s", shorten(redactDiagnostics(err.Error()), 600))
			}
			text, err = planRebase(plan, args.Steps)
			return err
		},
		open: func(a *app) error {
			if a.actionBusy || a.activeRebaseState() != nil {
				return agentFail("busy", "another operation is under way in this repository")
			}
			a.rebaseTargetRef, a.rebaseDraft, a.rebaseModalOpen = onto, &plan, true
			a.openDraftRebasePlan()
			a.rebasePlanText = text
			a.changed()
			return nil
		}})
	if err != nil {
		return nil, err
	}
	c.waiting(agentPrepared, nil)
	var result preparedResult
	last := text
	return &result, c.until(func() (bool, error) {
		if a.rebasePlanEditorOpen && a.rebasePlan != nil {
			last = a.rebasePlanText
		}
		started := a.rebaseStarted.draft == &plan
		switch {
		case a.actionBusy:
		case started && a.activeRebaseState() != nil:
			result = preparedResult{Outcome: "started_and_stopped", Edited: last != text}
			return true, nil
		case started && a.rebaseStarted.done:
			result = preparedResult{Outcome: "rebased", Commit: a.snapshot.HeadHash, Edited: last != text}
			return true, nil
		case !a.rebaseModalOpen && !a.rebasePlanEditorOpen || a.rebaseDraft != &plan:
			if a.rebaseDraft == &plan {
				a.rebaseDraft = nil
			}
			result, _ = dismissed()
			return true, nil
		case a.activeRebaseState() != nil || a.snapshot.HeadHash != plan.HeadSHA:
			return false, agentFail("failed", "HEAD moved before the user started the plan, so it no longer fits; nothing was rebased")
		}
		return false, nil
	})
}

// switchForRebase has the user check a branch out, as the rebase editor works on
// that one alone. The steps are looked at before. It is false where the user
// stayed where they are.
func (c *agentCall) switchForRebase(repo, branch, onto, note string, steps []plannedStep) (bool, error) {
	there, agreed := false, false
	a, _, err := c.show(repo, agentPage{name: "Rebase TODO", note: note, section: -1,
		check: func(ctx context.Context, session repository.Session, jj bool) error {
			plans, ok := session.(interface {
				PreviewRebasePlan(ctx context.Context, target, branch string) (repository.RebasePlan, error)
			})
			if jj || !ok {
				return agentFail("unsupported", "this repository has no rebase plans")
			}
			if _, err := resolveRef(ctx, session, onto); err != nil {
				return err
			}
			plan, err := plans.PreviewRebasePlan(ctx, onto, branch)
			if err != nil {
				return agentFail("invalid_params", "%s", shorten(redactDiagnostics(err.Error()), 600))
			}
			_, err = planRebase(plan, steps)
			return err
		},
		open: func(a *app) error {
			if there = a.snapshot.Branch == branch; there {
				return nil
			}
			if a.actionBusy || a.confirm != nil || a.snapshot.Operation != "" {
				return agentFail("busy", "another operation is under way in this repository")
			}
			if a.checkoutBlocked(branch) {
				return agentFail("unsupported", "%s is checked out in another worktree; open that one and ask there", branch)
			}
			a.askConfirm(confirmRequest{
				title: "Switch branch", message: trf("Switch to %s?", branch),
				detail:       "The rebase editor works on the branch that is checked out. You stay on it afterwards. Nothing is rebased before you start the plan.",
				confirmLabel: "Switch", run: func() { agreed = true; a.checkoutBranch(branch) },
			})
			return nil
		}})
	if err != nil || there {
		return there, err
	}
	c.waiting(agentPrepared, nil)
	err = c.until(func() (bool, error) {
		switch {
		case c.shell.tabOf(a) == nil || a.state != stateReady:
			return false, agentFail("repo_not_found", "the repository was closed")
		case a.confirm != nil || a.actionBusy:
			return false, nil
		case a.snapshot.Branch == branch:
			there = true
			return true, nil
		case agreed:
			return false, agentFail("failed", "Git did not switch to %s; the app shows why. Nothing was rebased", branch)
		}
		return true, nil
	})
	return there, err
}

func prepareHookAction(c *agentCall) (any, error) {
	var args struct {
		Hook json.RawMessage
		Note string
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	list, err := parseHooksJSON(string(args.Hook))
	if err != nil || len(list) != 1 {
		return nil, agentFail("invalid_params", "hook must be one hook: %v", cmp.Or(err, agentFail("invalid_params", "none or several were given")))
	}
	h := list[0]
	h.ID, h.Enabled = "", true
	if err := hooks.Validate(h); err != nil {
		return nil, agentFail("invalid_params", "%s", err.Error())
	}
	var a *app
	before := map[string]bool{}
	open := func() bool { return a.settingsUI.open && a.settingsUI.hookForm.open }
	err = c.ask("New hook", args.Note, agentPrepared, func(front *app) error {
		a = front
		for _, there := range a.hookList() {
			before[there.ID] = true
		}
		a.openSettingsSection(settingsPageHooks)
		a.settingsUI.hookForm = hookFormFrom(h, -1)
		a.changed()
		return nil
	}, func() bool { return !open() })
	if err != nil {
		return nil, err
	}
	var result preparedResult
	return &result, c.onMain(func() error {
		result, _ = dismissed()
		for _, there := range a.hookList() {
			if !before[there.ID] {
				result = preparedResult{Outcome: "saved", Hook: there.ID, Subject: there.Name}
			}
		}
		return nil
	})
}

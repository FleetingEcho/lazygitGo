package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// An agent that needs something of the user which only the page can give: a choice
// made on it, or work done there.

var agentPickKinds = []string{"commit", "file", "lines"}

var agentPickHints = map[string]string{
	"commit": "Choose a commit in the Graph or in History, then hand it over.",
	"file":   "Choose a file in the Editor, among the changes or in a commit, then hand it over.",
	"lines":  "Select lines in the Editor, then hand them over.",
}

// pickedNow is what is chosen on the page, in words, "" where it is not of the
// kind asked for.
func (a *app) pickedNow(kind, address string) string {
	now := a.selectedNow(address, false)
	switch {
	case kind == "commit" && now.Commit != "":
		return now.Commit[:min(len(now.Commit), 8)] + " " + now.Subject
	case kind == "file":
		return now.File
	case kind == "lines" && a.workspaceTab == sectionCode && now.File != "":
		if document := a.code.documents[a.code.active]; !document.state.Selection().Empty() {
			return fmt.Sprintf("%s:%d–%d", now.File, now.First, now.Last)
		}
	}
	return ""
}

func requestSelectionAction(c *agentCall) (any, error) {
	var args struct{ Kind, Question, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	question, err := agentProse(args.Question, agentTitleMost)
	if err != nil {
		return nil, err
	}
	if question == "" || !slices.Contains(agentPickKinds, args.Kind) {
		return nil, agentFail("invalid_params", "question is required, and kind must be one of %s", strings.Join(agentPickKinds, ", "))
	}
	target, err := c.openTarget(args.Repo)
	if err != nil {
		return nil, err
	}
	t := target.tab
	var picked *selectedNow
	card := &agentCard{head: "A coding agent asks you to choose", title: question,
		hint: repoName(target.path) + ": " + tr(agentPickHints[args.Kind]), check: c.stillOpen(t)}
	card.pick = func() (string, func()) {
		window := c.shell.windowOf(t)
		if window == nil || window.activeTab() != t || t.app.state != stateReady {
			return "", nil
		}
		words := t.app.pickedNow(args.Kind, target.path)
		if words == "" {
			return "", nil
		}
		return words, func() {
			// The press is the user's leave, for the code of the lines too.
			now := t.app.selectedNow(target.path, args.Kind == "lines")
			now.Note = ""
			if args.Kind == "file" {
				now.First, now.Last, now.Picked = 0, 0, nil
			}
			picked = &now
		}
	}
	answer, err := c.converse(card, "The user is asked to choose in lazygitGo. get_task waits for the choice.")
	if err != nil {
		return nil, err
	}
	return struct {
		Outcome   string       `json:"outcome"`
		Selection *selectedNow `json:"selection,omitempty"`
	}{answer.Outcome, picked}, nil
}

// stillOpen fails once a repository was closed.
func (c *agentCall) stillOpen(t *tab) func() error {
	return func() error {
		if c.shell.windowOf(t) == nil {
			return agentFail("repo_not_found", "the repository was closed")
		}
		return nil
	}
}

const (
	waitConflicts = "resolve_conflicts"
	waitOperation = "finish_operation"
	waitCommit    = "commit"
	waitPush      = "push"
)

var agentWaitActions = []string{waitConflicts, waitOperation, waitCommit, waitPush}

// agentWaitWords are what the user is asked to do, and when the agent goes on.
var agentWaitWords = map[string][2]string{
	waitConflicts: {"Please resolve the conflicts", "The agent goes on when no file has a conflict."},
	waitOperation: {"Please finish what Git is in the middle of", "The agent goes on when the merge or rebase has ended."},
	waitCommit:    {"Please commit", "The agent goes on when there is a new commit."},
	waitPush:      {"Please push the branch", "The agent goes on when the remote has all commits of the branch."},
}

// agentStandingPause is how often Git is asked at most. Where it answers slowly it
// is asked less.
var agentStandingPause = 3 * time.Second

type waitedFor struct {
	Outcome   string   `json:"outcome"`
	Branch    string   `json:"branch,omitempty"`
	Head      string   `json:"head,omitempty"`
	Before    string   `json:"head_before,omitempty"`
	Operation string   `json:"operation_under_way,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
}

// waitOutcome says how what was waited for ended, "" while it has not. Commits
// that are only gone, or came from elsewhere, are not the ones waited for.
func waitOutcome(ctx context.Context, session repository.AgentSession, action string, before, now repository.Standing) (string, error) {
	if action == waitConflicts || action == waitOperation {
		return operationOutcome(action, before, now), nil
	}
	switch {
	case before.Operation == "" && now.Operation != "":
		return "", nil // a rebase leaves the branch until it ends
	case now.Branch != before.Branch:
		return "branch_changed", nil
	case action == waitPush && (now.Upstream == "" || now.Ahead != 0):
		return "", nil
	case now.Head == before.Head && action == waitPush:
		return "done", nil
	case now.Head == before.Head:
		return "", nil
	}
	moved, err := session.MovedSince(ctx, before, now)
	switch {
	case err != nil:
		return "", err
	case action == waitPush && moved.Delivered:
		return "done", nil
	case moved.Rewound:
		return "rewound", nil
	case action == waitPush && moved.Pushed, action == waitCommit && moved.Committed:
		return "done", nil
	}
	return "history_changed", nil
}

func operationOutcome(action string, before, now repository.Standing) string {
	over := before.Operation != "" && now.Operation == ""
	givenUp := over && now.Head == cmp.Or(before.Origin, before.Head)
	if action == waitConflicts {
		switch {
		case len(now.Conflicts) > 0:
			return ""
		case givenUp:
			return "unchanged"
		}
		return "done"
	}
	switch {
	case now.Operation != "":
		return ""
	case givenUp:
		return "unchanged"
	}
	return "done"
}

func waitForUserAction(c *agentCall) (any, error) {
	var args struct{ Action, Message, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	words, ok := agentWaitWords[args.Action]
	if !ok {
		return nil, agentFail("invalid_params", "action must be one of %s", strings.Join(agentWaitActions, ", "))
	}
	message, err := agentProse(args.Message, agentTitleMost)
	if err != nil {
		return nil, err
	}
	target, err := c.openTarget(args.Repo)
	if err != nil {
		return nil, err
	}
	a := target.tab.app
	var session repository.AgentSession
	if err := c.onMain(func() error {
		if session, ok = a.session.(repository.AgentSession); !ok || a.jjMode() {
			return agentFail("unsupported", "this works in Git repositories only")
		}
		return nil
	}); err != nil {
		return nil, err
	}
	before, err := session.Standing(c.ctx)
	if err != nil {
		return nil, err
	}
	if args.Action == waitOperation && before.Operation == "" {
		return nil, agentFail("target_not_found", "no merge, rebase or the like is under way")
	}
	tell := func(outcome string, now repository.Standing) waitedFor {
		return waitedFor{outcome, now.Branch, now.Head, before.Head, now.Operation, firstOf(now.Conflicts, 40)}
	}
	if outcome, err := waitOutcome(c.ctx, session, args.Action, before, before); err != nil {
		return nil, err
	} else if outcome != "" {
		return tell(outcome, before), nil
	}
	if message == "" {
		message = tr(words[0])
	}
	card := &agentCard{head: "A coding agent is waiting for you", title: message, hint: repoName(target.path) + ": " + tr(words[1]), waits: true, check: c.stillOpen(target.tab)}
	now, outcome := before, ""
	var failure error
	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	go func() {
		defer a.recoverBackground()
		for failures, pause := 0, agentStandingPause; ; {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pause):
			}
			began := time.Now()
			read, err := session.Standing(ctx)
			pause = max(agentStandingPause, 10*time.Since(began))
			ended := ""
			if err == nil {
				ended, err = waitOutcome(ctx, session, args.Action, before, read)
			}
			if err == nil {
				failures = 0
			} else if failures++; failures < 3 {
				continue // one bad answer in an hour of waiting is no reason to stop
			}
			if ctx.Err() != nil {
				return
			}
			if ended != "" || err != nil {
				c.shell.postMain(func() {
					if !card.gone {
						now, outcome, failure = read, ended, err
						c.shell.endCard(card, ended, "")
					}
				})
				return
			}
		}
	}()
	answer, err := c.converse(card, "The user is asked to do it in lazygitGo. get_task waits until it is done.")
	if err != nil {
		return nil, err
	}
	if failure != nil {
		return nil, failure
	}
	if outcome == "" {
		return waitedFor{Outcome: answer.Outcome}, nil
	}
	return tell(outcome, now), nil
}

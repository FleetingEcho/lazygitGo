package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

// What the app can do for whoever asks: a coding agent over MCP (mcp_cli.go), or
// the app itself. An action does not know which of them called it.

// agentAction is one of them.
type agentAction struct {
	name, group string
	// help is written for the model that chooses among them.
	help string
	// input is the JSON Schema of its arguments.
	input map[string]any
	// reads says that it changes nothing, not even what is on screen.
	reads bool
	limit time.Duration
	// run does it, away from the UI thread. nil is for those about tasks, which
	// agentDesk answers itself.
	run func(*agentCall) (any, error)
}

// The groups that `mcp serve --tools` chooses among. Tasks belong to them all.
const (
	agentGroupShow  = "show"
	agentGroupLogs  = "logs"
	agentGroupTasks = "tasks"
)

var agentGroups = []string{agentGroupShow, agentGroupLogs}

func agentInput(required []string, properties map[string]any) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func agentText(help string) map[string]any {
	return map[string]any{"type": "string", "description": help}
}

const (
	agentRepoHelp = "Full path of the repository. Leave it out for the one you were started in."
	agentNoteHelp = "A short note shown to the user beside the page, such as what to look at. Plain text."
)

// agentActions lists every action, in the order an agent sees them.
func agentActions() []agentAction {
	return []agentAction{
		{
			name: "show_compare", group: agentGroupShow, limit: agentShowLimit, run: showCompareAction,
			help: "Open lazygitGo's comparison of two refs for the user: commits, changed files and diffs. " +
				"It returns counts, not the diff itself. A large comparison is opened at once and goes on loading as a task.",
			input: agentInput([]string{"base"}, map[string]any{
				"base": agentText("The older side: a branch, tag or commit."),
				"head": agentText("The newer side. HEAD if left out; \"working-tree\" for the files as they are now."),
				"mode": map[string]any{"type": "string", "enum": []string{"since_diverged", "exact"},
					"description": "since_diverged (default) shows what head changed since it left base, as a pull request does. exact shows every difference between the two."},
				"file": agentText("Path of a changed file to select, relative to the repository."),
				"note": agentText(agentNoteHelp),
				"repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_graph", group: agentGroupShow, limit: agentShowLimit, run: showGraphAction,
			help: "Open lazygitGo's commit graph for the user: as it is, narrowed to one branch, or with one commit selected. Give branch or commit, not both.",
			input: agentInput(nil, map[string]any{
				"branch": agentText("Show only the history of this branch, such as main or origin/main."),
				"commit": agentText("Select this commit."),
				"note":   agentText(agentNoteHelp),
				"repo":   agentText(agentRepoHelp),
			}),
		},
		{
			name: "get_command_log", group: agentGroupLogs, limit: 10 * time.Second, reads: true, run: commandLogAction,
			help: "Read the Git commands lazygitGo itself ran in an open repository, newest first, with output and duration. " +
				"Use it to find out why something failed or was slow in the app. Secrets are removed.",
			input: agentInput(nil, map[string]any{
				"failed_only": map[string]any{"type": "boolean", "description": "Only commands that failed."},
				"min_seconds": map[string]any{"type": "number", "minimum": 0, "description": "Only commands that took at least this long. Quick reads are not timed and are left out."},
				"contains":    agentText("Only commands whose text or output contains this."),
				"limit":       map[string]any{"type": "integer", "minimum": 1, "maximum": agentLogMost, "description": "How many to return. 20 if left out."},
				"repo":        agentText(agentRepoHelp),
			}),
		},
		{
			name: "get_task", group: agentGroupTasks, reads: true,
			help: "Ask how a call that returned a task_id is going. It waits for news for up to wait_seconds.",
			input: agentInput([]string{"task_id"}, map[string]any{
				"task_id": agentText("The task_id you were given."),
				"wait_seconds": map[string]any{"type": "integer", "minimum": 0, "maximum": agentWaitMost,
					"description": "How long to wait for it to end or change. 20 if left out."},
			}),
		},
		{
			name: "cancel_task", group: agentGroupTasks,
			help:  "Stop a call that is still running or still waits for the user.",
			input: agentInput([]string{"task_id"}, map[string]any{"task_id": agentText("The task_id you were given.")}),
		},
	}
}

func agentActionByName(name string) (agentAction, bool) {
	for _, action := range agentActions() {
		if action.name == name {
			return action, true
		}
	}
	return agentAction{}, false
}

// agentCaller is who asks.
type agentCaller struct {
	// Session is one run of `mcp serve`: what the user allows lasts as long.
	Session string `json:"session"`
	// Folder is where it was started, and Pane the terminal it runs in, if that
	// is one of the app's.
	Folder string `json:"folder"`
	Pane   string `json:"pane,omitempty"`
	// own is the app itself, which needs no permission.
	own bool
}

// agentError is why something was not done.
type agentError struct {
	Code       string           `json:"code"`
	Message    string           `json:"message"`
	Candidates []agentCandidate `json:"candidates,omitempty"`
}

// agentCandidate is one of several things a name may stand for.
type agentCandidate struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject,omitempty"`
}

func (e *agentError) Error() string { return e.Message }

func agentFail(code, format string, args ...any) error {
	return &agentError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// agentCall is one use of an action.
type agentCall struct {
	shell *shell
	ctx   context.Context
	task  *agentTask
	who   agentCaller
	args  json.RawMessage
}

// read takes the arguments apart. One it does not know is refused by name, since
// it would otherwise be ignored without a word.
func (c *agentCall) read(into any) error {
	if len(bytes.TrimSpace(c.args)) == 0 {
		return nil
	}
	return readAgentArguments(c.args, into)
}

func readAgentArguments(args json.RawMessage, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(args))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return agentFail("invalid_params", "%s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

// onMain runs fn where the window's state may be used. Once the call has ended
// it is not run any more.
func (c *agentCall) onMain(fn func() error) error {
	err := agentFail("internal_error", "lazygitGo could not finish this")
	if !c.shell.runOnMain(c.ctx.Done(), func() { err = fn() }) {
		return c.ctx.Err()
	}
	return err
}

// until asks done where the window's state may be used, now and then, till it
// says so.
func (c *agentCall) until(done func() (bool, error)) error {
	for pause := 30 * time.Millisecond; ; pause = min(pause*3/2, 300*time.Millisecond) {
		over := false
		if err := c.onMain(func() (err error) { over, err = done(); return err }); err != nil || over {
			return err
		}
		select {
		case <-c.ctx.Done():
			return c.ctx.Err()
		case <-time.After(pause):
		}
	}
}

// runOnMain runs fn on the UI thread and waits for it, or for giveUp. It is false
// when fn was not run, and then fn never will be.
func (s *shell) runOnMain(giveUp <-chan struct{}, fn func()) bool {
	var taken atomic.Bool
	ran := make(chan struct{})
	s.postMain(func() {
		if taken.CompareAndSwap(false, true) {
			defer close(ran)
			fn()
		}
	})
	select {
	case <-ran:
		return true
	case <-giveUp:
		if taken.CompareAndSwap(false, true) {
			return false
		}
		<-ran
		return true
	}
}

// asAgentError is what the caller is told of any error.
func asAgentError(err error) *agentError {
	var told *agentError
	switch {
	case errors.As(err, &told):
		return told
	case errors.Is(err, context.DeadlineExceeded):
		return &agentError{Code: "timed_out", Message: "it took too long and was stopped"}
	case errors.Is(err, context.Canceled):
		return &agentError{Code: "canceled", Message: "it was canceled"}
	}
	return &agentError{Code: "failed", Message: shorten(redactDiagnostics(err.Error()), 600)}
}

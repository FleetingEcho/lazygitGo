package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Every use of an action is a task, so that one that takes long can be answered
// at once and asked about later (get_task). The window keeps them: an agent that
// loses its connection finds them again.

const (
	agentShowLimit = 10 * time.Minute
	// agentConfirmLimit is how long the user has to confirm something.
	agentConfirmLimit = 30 * time.Minute
	// agentAnswerWait is how long a call may keep its caller waiting, and
	// agentSettle how long one that has opened its page is given to finish
	// loading, so that most need no second call.
	agentAnswerWait = 8 * time.Second
	agentSettle     = 1500 * time.Millisecond
	agentTaskKept   = 10 * time.Minute
	// agentTasksMost is how many calls of one caller may be at work, and
	// agentWaitingMost how many may wait for the user, who takes much longer.
	agentTasksMost   = 4
	agentWaitingMost = 4
	agentTaskWait    = 20
	agentWaitMost    = 50
	// agentWireVersion changes when an older `mcp serve` could not talk to this
	// window any more.
	agentWireVersion = 1
)

// The states of a task. The first four go on.
const (
	agentRunning  = "running"
	agentOpened   = "opened"
	agentQueued   = "queued"
	agentAsking   = "waiting_for_user"
	agentDone     = "done"
	agentFailed   = "failed"
	agentReplaced = "superseded"
	agentCanceled = "canceled"
	agentTimedOut = "timed_out"
)

// agentAnswer is what a caller is told.
type agentAnswer struct {
	Status string `json:"status"`
	// Task is there while it goes on.
	Task    string      `json:"task_id,omitempty"`
	Loading bool        `json:"loading,omitempty"`
	Hint    string      `json:"hint,omitempty"`
	Result  any         `json:"result,omitempty"`
	Error   *agentError `json:"error,omitempty"`
}

// agentRequest is a call on its way to the window.
type agentRequest struct {
	Version int             `json:"version"`
	Action  string          `json:"action"`
	Args    json.RawMessage `json:"args,omitempty"`
	Caller  agentCaller     `json:"caller"`
	// Until is when the caller stops waiting, in Unix milliseconds. A window that
	// comes to it later leaves it undone.
	Until int64 `json:"until"`
}

func agentRefusal(code, message string) agentAnswer {
	return agentAnswer{Status: agentFailed, Error: &agentError{Code: code, Message: message}}
}

type agentTask struct {
	id, key string
	action  string
	caller  agentCaller
	cancel  context.CancelFunc

	// The desk's lock guards these. changed is closed at each change.
	status  string
	result  any
	failure *agentError
	since   time.Time
	ended   bool
	changed chan struct{}
	// hint says what the user has to do, "" for allowing a repository.
	hint string
	// open shows the page the user was offered.
	open func()
	// told is the task in the list the user sees.
	told *agentUse
	// callers is how many calls wait for the first answer now, and given says
	// that one of them has the task's ID.
	callers int
	// homes are the repositories it needed the user's leave for.
	homes []string
	given bool
}

// agentDesk keeps the tasks and what the user allowed.
type agentDesk struct {
	mu    sync.Mutex
	tasks map[string]*agentTask
	// allowed are the repositories the user let a caller use, denied those they
	// refused it, and asking the questions about them that are open.
	allowed map[string]bool
	denied  map[string]bool
	asking  map[string]*agentQuestion

	// Only the UI thread uses these. jumped is when jumper last changed the
	// page, trail the pages that lead back to where the user was, the last one
	// on top, and left where that one led.
	jumped time.Time
	jumper string
	trail  []agentStep
	left   agentPlace
	// pinned is what an agent had the folder panel show last.
	pinned *tab

	// cards are what agents wait for the user to answer, the first on screen.
	cards      []*agentCard
	cardSerial uint64
	// gates are the remote terminals, by which agents there come in.
	gates map[*remoteTerminalConn]*agentGate

	// uses are the last calls, the newest last.
	uses []*agentUse
	// tell has the window show how they stand. It may be called from anywhere.
	tell func()

	// known is the permission as last read, for a window that hangs.
	known atomic.Pointer[agentPermission]
}

// agentPermission is what the settings let agents do.
type agentPermission struct {
	on, logs, selection, workbench, mcpOff bool
	parts                                  []string
}

func (d *agentDesk) set(t *agentTask, status string, result any, failure *agentError) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if t.ended {
		return
	}
	t.status, t.failure, t.since = status, failure, time.Now()
	if result != nil {
		t.result = result
	}
	switch status {
	case agentRunning, agentOpened, agentQueued, agentAsking:
	default:
		t.ended = true
	}
	close(t.changed)
	t.changed = make(chan struct{})
	d.note(t)
}

// answer is how the task stands. The desk is locked.
func (t *agentTask) answer() agentAnswer {
	answer := agentAnswer{Status: t.status, Result: t.result, Error: t.failure}
	if !t.ended {
		answer.Task = t.id
	}
	switch t.status {
	case agentOpened:
		answer.Loading = true
		answer.Hint = "The page is open and still loading. Call get_task for the summary."
	case agentRunning:
		answer.Hint = "Not finished yet. Call get_task to wait for it."
	case agentQueued:
		answer.Hint = "The user is busy, so they got a notification and the page opens when they choose it. Nothing has opened yet."
	case agentAsking:
		if answer.Hint = t.hint; t.hint == "" {
			answer.Hint = "The user is asked in lazygitGo to allow this repository. Nothing has happened yet."
		}
	case agentReplaced:
		answer.Hint = "The user went to something else before it had loaded."
	}
	return answer
}

// errAgentFull is the refusal of a call beyond agentTasksMost.
var errAgentFull = &agentError{Code: "rate_limited", Message: "4 of your calls are still running; wait for one of them, or cancel it"}

// beginInTurn is begin for a caller that makes many calls at once, as models do
// that write a program of them: one too many waits for its turn until end.
func (d *agentDesk) beginInTurn(gone context.Context, end time.Time, s *shell, action agentAction, who agentCaller, args json.RawMessage) (*agentTask, *agentError) {
	for {
		t, failure := d.begin(s, action, who, args)
		if failure != errAgentFull || time.Until(end) < time.Second {
			return t, failure
		}
		select {
		case <-gone.Done():
			return nil, failure
		case <-time.After(30 * time.Millisecond):
		}
	}
}

// begin starts an action, or finds the same one of the same caller still at it.
func (d *agentDesk) begin(s *shell, action agentAction, who agentCaller, args json.RawMessage) (*agentTask, *agentError) {
	key := who.Session + "\x00" + action.name + "\x00" + agentSameCall(action, args)
	d.mu.Lock()
	defer d.mu.Unlock()
	busy, waiting := 0, 0
	for id, t := range d.tasks {
		switch {
		case t.ended && time.Since(t.since) > agentTaskKept:
			delete(d.tasks, id)
		case t.ended:
		case t.key == key:
			t.callers++
			return t, nil
		case t.caller.Session != who.Session:
		case t.status == agentAsking || t.status == agentQueued:
			waiting++
		default:
			busy++
		}
	}
	if waiting >= agentWaitingMost && action.needsUser() {
		return nil, &agentError{Code: "rate_limited", Message: "4 of your calls already wait for the user; get_task tells when they answered one, or cancel_task takes one back"}
	}
	if busy >= agentTasksMost {
		return nil, errAgentFull
	}
	ctx, cancel := context.WithTimeout(context.Background(), action.limit)
	t := &agentTask{id: rand.Text(), key: key, action: action.name, caller: who, cancel: cancel,
		status: agentRunning, since: time.Now(), changed: make(chan struct{}), callers: 1}
	if d.tasks == nil {
		d.tasks = map[string]*agentTask{}
	}
	d.tasks[t.id] = t
	d.record(t, s, args)
	call := &agentCall{shell: s, ctx: ctx, task: t, who: who, args: args}
	go func() {
		defer cancel()
		failure := agentFail("internal_error", "lazygitGo could not finish this")
		var result any
		// It is told of even where the action panics.
		defer func() { d.finish(t, result, failure) }()
		defer safego.Recover()
		result, failure = action.run(call)
		result = call.withPlace(result)
	}()
	return t, nil
}

func (d *agentDesk) finish(t *agentTask, result any, err error) {
	if err == nil {
		d.set(t, agentDone, result, nil)
		return
	}
	failure := asAgentError(err)
	switch failure.Code {
	case agentReplaced, agentCanceled, agentTimedOut:
		d.set(t, failure.Code, result, failure)
	default:
		// What an action returns beside an error is not filled in.
		d.set(t, agentFailed, nil, failure)
	}
}

// wait answers once the task has news for its caller, at the latest by end.
// settle says that a page that just opened may still finish loading; anew that
// the caller knows how it stands and waits for a change.
func (d *agentDesk) wait(gone context.Context, t *agentTask, end time.Time, settle, anew bool) agentAnswer {
	d.mu.Lock()
	defer d.mu.Unlock()
	known := t.status
	for {
		stop := end
		switch {
		case t.ended, gone.Err() != nil, !time.Now().Before(end):
			return t.answer()
		case t.status == agentRunning, anew && t.status == known:
		case t.status == agentOpened && settle:
			if stop = t.since.Add(agentSettle); !time.Now().Before(stop) {
				return t.answer()
			}
			if stop.After(end) {
				stop = end
			}
		default:
			return t.answer()
		}
		changed := t.changed
		d.mu.Unlock()
		timer := time.NewTimer(time.Until(stop))
		select {
		case <-changed:
		case <-timer.C:
		case <-gone.Done():
		}
		timer.Stop()
		d.mu.Lock()
	}
}

// find is a task the caller may ask about.
func (d *agentDesk) find(id string, who agentCaller) *agentTask {
	d.mu.Lock()
	defer d.mu.Unlock()
	t := d.tasks[id]
	if t == nil || t.ended && time.Since(t.since) > agentTaskKept ||
		!t.owns(who) {
		return nil
	}
	return t
}

// leave is the end of a call that began a task or came to it. Where the caller
// went before it had the task's ID, and nobody else waits, nobody could ask about
// the task or stop it any more, so it is stopped.
func (d *agentDesk) leave(gone context.Context, t *agentTask, answer agentAnswer) {
	d.mu.Lock()
	t.callers--
	if gone.Err() == nil {
		t.given = t.given || answer.Task != ""
		d.mu.Unlock()
		return
	}
	stop := t.callers == 0 && !t.given && !t.ended
	d.mu.Unlock()
	if stop {
		// Said first, or the task may end by itself with an error.
		d.set(t, agentCanceled, nil, nil)
		t.cancel()
	}
}

// answerAgent carries a request out, away from the UI thread. It answers by the
// time the caller gives up, done or not. gone ends when the caller does not wait
// any more.
func (s *shell) answerAgent(gone context.Context, ask agentRequest) agentAnswer {
	if ask.Version != agentWireVersion {
		return agentRefusal("version_mismatch", "lazygitGo was updated; restart the agent to go on using it")
	}
	action, known := agentActionByName(ask.Action)
	if !known || ask.Caller.bound != "" && !action.reachable() {
		return agentRefusal("unsupported", "lazygitGo has no "+ask.Action)
	}
	end := time.UnixMilli(ask.Until)
	if most := time.Now().Add((agentWaitMost + 5) * time.Second); end.After(most) {
		end = most
	}
	ctx, cancel := context.WithDeadline(gone, end)
	defer cancel()
	giveUp := ctx
	if action.away {
		var stop context.CancelFunc
		giveUp, stop = context.WithTimeout(ctx, time.Second)
		defer stop()
	}
	if ctx.Err() == nil {
		s.runOnMain(giveUp.Done(), func() {
			settings := s.currentSettings()
			s.agents.known.Store(&agentPermission{settings.mcpOn(), settings.AgentLogs, settings.AgentSelection, settings.AgentWorkbench, settings.MCPOff, settings.AgentTools})
		})
	}
	may := s.agents.known.Load()
	if may == nil || giveUp.Err() != nil && !action.away {
		return agentRefusal("busy", "the window did not answer in time; nothing was done")
	}
	switch {
	case may.mcpOff:
		return agentRefusal("disabled", "the user has turned off MCP: \"Use MCP\" in Settings > AI")
	case !may.on:
		return agentRefusal("disabled", "the user has not started MCP: the button at the bottom of the home page, or \"Run MCP now\" in Settings > AI")
	case may.parts != nil && !agentPartOpen(may.parts, action):
		return agentRefusal("disabled", "the user has not opened this part of MCP to agents: "+agentPartTitle(agentPart(action))+", under Tools in MCP at the bottom of the home page")
	case action.group == agentGroupLogs && !may.logs:
		return agentRefusal("disabled", "the user has not turned on \"Let them read the command log\" in Settings > AI")
	case action.name == "get_selection" && !may.selection:
		return agentRefusal("disabled", "the user has not turned on \"Let them see what I have selected\" in Settings > AI")
	case action.group == agentGroupWorkbench && !may.workbench:
		return agentRefusal("disabled", "the user has not turned on \"Let agents and AI chats search the Workbench\" in Settings > AI")
	case action.run == nil:
		return s.agents.answerAboutTask(gone, ask, end)
	}
	t, failure := s.agents.beginInTurn(gone, end, s, action, ask.Caller, ask.Args)
	if failure != nil {
		return agentAnswer{Status: agentFailed, Error: failure}
	}
	answer := s.agents.wait(gone, t, end, true, false)
	s.agents.leave(gone, t, answer)
	return answer
}

// owns says that a caller may ask about a task: its own, or that of one started
// in the same folder, as an agent that was started again has another session.
func (t *agentTask) owns(who agentCaller) bool {
	return t.caller.Session == who.Session || who.Folder != "" && t.caller.Folder == who.Folder
}

// usesLeave notes a repository that a task needs the user's leave for. The desk is
// locked.
func (t *agentTask) usesLeave(home string) {
	if t != nil && !slices.Contains(t.homes, home) {
		t.homes = append(t.homes, home)
	}
}

// mayRead says that a caller may have what came of a task. The user's leave is for
// one session, so that of an agent started again in the same folder needs its own.
func (d *agentDesk) mayRead(t *agentTask, who agentCaller) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return who.own || t.caller.Session == who.Session || !slices.ContainsFunc(t.homes, func(home string) bool {
		return !d.allowed[who.Session+"\x00"+home]
	})
}

// list are the tasks of a caller, the newest first.
func (d *agentDesk) list(who agentCaller) agentAnswer {
	type listed struct {
		Task    string `json:"task_id"`
		Tool    string `json:"tool"`
		Status  string `json:"status"`
		Seconds int    `json:"seconds_in_this_status"`
		since   time.Time
	}
	tasks := []listed{}
	d.mu.Lock()
	for _, t := range d.tasks {
		if age := time.Since(t.since); t.owns(who) && !(t.ended && age > agentTaskKept) {
			tasks = append(tasks, listed{t.id, t.action, t.status, int(age.Seconds()), t.since})
		}
	}
	d.mu.Unlock()
	slices.SortFunc(tasks, func(a, b listed) int { return b.since.Compare(a.since) })
	return agentAnswer{Status: agentDone, Result: map[string]any{"tasks": tasks[:min(len(tasks), 50)]}}
}

func (d *agentDesk) answerAboutTask(gone context.Context, ask agentRequest, end time.Time) agentAnswer {
	if ask.Action == "list_tasks" {
		if err := readAgentArguments(ask.Args, &struct{}{}); err != nil && len(ask.Args) > 0 {
			return agentAnswer{Status: agentFailed, Error: asAgentError(err)}
		}
		return d.list(ask.Caller)
	}
	var args struct {
		Task string `json:"task_id"`
		Wait *int   `json:"wait_seconds"`
	}
	if err := readAgentArguments(ask.Args, &args); err != nil {
		return agentAnswer{Status: agentFailed, Error: asAgentError(err)}
	}
	t := d.find(args.Task, ask.Caller)
	if t == nil {
		return agentRefusal("task_not_found", "there is no such task; results are kept for 10 minutes, and end with the app")
	}
	if ask.Action == "cancel_task" {
		// Said first, or the task may end by itself with an error.
		d.set(t, agentCanceled, nil, nil)
		t.cancel()
		answer := d.wait(gone, t, end, false, false)
		if !d.mayRead(t, ask.Caller) {
			answer.Result, answer.Error = nil, nil
		}
		return answer
	}
	wait := agentTaskWait
	if args.Wait != nil {
		wait = min(max(*args.Wait, 0), agentWaitMost)
	}
	if by := time.Now().Add(time.Duration(wait) * time.Second); by.Before(end) {
		end = by
	}
	answer := d.wait(gone, t, end, true, true)
	// The leave is looked at last, as the task may have come to need it meanwhile.
	if (answer.Result != nil || answer.Error != nil) && !d.mayRead(t, ask.Caller) {
		return agentRefusal("repo_not_allowed", "this task is about a repository that the user has not allowed you since you were started; call "+t.action+" yourself, which asks them")
	}
	return answer
}

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/app/proc"
	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const (
	// hookCheckTimeout bounds one whole check of a push, commands included.
	hookCheckTimeout = 90 * time.Second
	// hookDialogDelay is how long a check may run before a dialog says so. A
	// check that ends sooner never shows one, so the usual push is not slowed
	// or interrupted by a window that opens and closes.
	hookDialogDelay = 350 * time.Millisecond
	// hookLogLimit is how many runs the hook history remembers.
	hookLogLimit = 500
	// hookOutputLimit is the most of a command's output that is kept.
	hookOutputLimit = 64 << 10
)

// defaultHooks are the built-in hooks, shared: nothing edits them in place.
var defaultHooks = hooks.Defaults()

// hookLogEntry is one run of the hooks, kept for the Hooks page.
type hookLogEntry struct {
	when    time.Time
	branch  string
	hooks   []string
	outcome string
	// source says what ran the hooks: a "Push" or a "Test".
	source string
	// lines is what the hooks said, as the push dialog shows it.
	lines []string
}

// hooksRuntime is what the hooks keep while the app runs.
type hooksRuntime struct {
	// checking is set while a push's hooks run, so a second push waits.
	checking bool
	log      []*hookLogEntry

	test hookTestRun
}

// hookTestRun is the test the hook test dialog shows.
type hookTestRun struct {
	running, done bool
	token         uint64
	title, branch string
	outcome       string
	lines         []string
	err           string
	again         func()
}

// rememberHookRun keeps a run at the top of the history.
func (a *app) rememberHookRun(entry *hookLogEntry) {
	a.hooksRun.log = append([]*hookLogEntry{entry}, a.hooksRun.log...)
	if len(a.hooksRun.log) > hookLogLimit {
		a.hooksRun.log = a.hooksRun.log[:hookLogLimit]
	}
}

// hookOutcomeOf names what a push would do with a result.
func hookOutcomeOf(result hooks.Result, err error) string {
	worst := result.Worst()
	switch {
	case err != nil:
		return "Could not run"
	case worst == hooks.Block:
		return "Blocked"
	case worst == "" && len(result.Failures) == 0:
		return "Passed"
	case worst == hooks.Info && len(result.Failures) == 0:
		return "Noted"
	}
	return "Asked"
}

// hookList is the hooks in force: the user's, or the defaults while the user
// has never changed them.
func (a *app) hookList() []hooks.Hook {
	if a.settings.Hooks == nil {
		return defaultHooks
	}
	return a.settings.Hooks
}

// hooksAvailable says the open repository can be checked: a Git one, with a
// branch checked out.
func (a *app) hooksAvailable() bool {
	_, ok := a.session.(repository.PushHookSession)
	return ok && a.snapshot.Branch != "" && !a.jjMode()
}

// activePushHooks are the hooks a push of the current branch runs. With none,
// a push costs nothing extra: no process is started and no window is made.
func (a *app) activePushHooks(branch string) []hooks.Hook {
	if a.settings.HooksOff || a.session == nil || a.jjMode() || branch == "" {
		return nil
	}
	return hooks.Active(a.hookList(), branch)
}

// evaluatePushHooks reads the facts the hooks need, once, and runs them.
func (a *app) evaluatePushHooks(ctx context.Context, session repository.PushHookSession, active []hooks.Hook,
	req repository.PushHookRequest, root string, remote bool) (hooks.Facts, hooks.Result, error) {
	needs := hooks.NeedsOf(active)
	req.Behind, req.Diff = needs.Behind, needs.Diff
	facts, err := session.PushHookFacts(ctx, req)
	if err != nil {
		return facts, hooks.Result{}, err
	}
	facts.Root = root
	return facts, hooks.Evaluate(ctx, active, facts, hookCommandRunner(root, remote)), nil
}

// guardPush runs the push hooks, then proceed. Hooks that find nothing, or only
// something to mention, let the push go on its way at once; one that finds
// something to confirm asks first, and one that blocks stops the push. Every
// push made from the app goes through it, with or without the push review.
func (a *app) guardPush(branch string, force, followTags bool, proceed func()) {
	active := a.activePushHooks(branch)
	session, ok := a.session.(repository.PushHookSession)
	if len(active) == 0 || !ok {
		proceed()
		return
	}
	if a.hooksRun.checking {
		return
	}
	a.hooksRun.checking = true
	generation, root, remote := a.generation, a.snapshot.Root, a.location.IsRemote()
	ctx, cancel := context.WithTimeout(a.repositoryWork.Context(), hookCheckTimeout)
	pending := true
	var shown *confirmRequest
	// Only the update callbacks below touch pending and shown: they run in turn
	// on the window's thread.
	timer := time.AfterFunc(hookDialogDelay, func() {
		a.update(func() {
			if !pending || generation != a.generation || a.confirm != nil {
				return
			}
			a.askConfirm(confirmRequest{
				title: "Push checks", message: tr("Checking the new commits before they are pushed."),
				confirmLabel: "Push anyway", disabled: true, checkingLabel: tr("Running the push hooks…"),
				cancelCheck: func() {
					cancel()
					pending = false
					a.hooksRun.checking = false
				},
			})
			shown = a.confirm
		})
	})
	go func() {
		defer a.recoverBackground()
		defer cancel()
		facts, result, err := a.evaluatePushHooks(ctx, session, active, repository.PushHookRequest{Branch: branch, Force: force, FollowTags: followTags}, root, remote)
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		if ctx.Err() != nil && err == nil {
			err = ctx.Err()
		}
		a.update(func() {
			timer.Stop()
			if !pending {
				return
			}
			pending = false
			a.hooksRun.checking = false
			if generation != a.generation {
				return
			}
			if shown != nil && a.confirm == shown {
				a.cancelConfirm()
			}
			a.finishPushHooks(branch, facts, result, err, proceed)
		})
	}()
}

// finishPushHooks acts on what the hooks said.
func (a *app) finishPushHooks(branch string, facts hooks.Facts, result hooks.Result, err error, proceed func()) {
	entry := &hookLogEntry{when: time.Now(), branch: branch, source: "Push"}
	for _, f := range result.Findings {
		entry.hooks = append(entry.hooks, f.HookName)
	}
	if err == nil {
		entry.lines = hookFindingLines(result)
	} else {
		entry.lines = []string{safeError(err)}
	}
	remember := func(outcome string) {
		entry.outcome = outcome
		a.rememberHookRun(entry)
	}
	worst := result.Worst()
	switch {
	case err == nil && worst == "" && len(result.Failures) == 0:
		remember("Passed")
		proceed()
		return
	case err == nil && worst == hooks.Info && len(result.Failures) == 0:
		remember("Noted")
		lines := hookFindingLines(result)
		a.notify("", "Push hooks", strings.Join(lines, "\n"))
		proceed()
		return
	}
	request := confirmRequest{title: "Push checks", confirmLabel: "Push anyway"}
	var lines []string
	switch {
	case err != nil:
		lines = []string{trf("The hooks could not check this push: %s", safeError(err))}
		request.message = tr("The push could not be checked.")
		entry.hooks = nil
		remember("Could not run")
	default:
		lines = hookFindingLines(result)
		request.message = trf("Pushing %s to %s/%s. New commits: %d", facts.Branch, facts.Remote, facts.Target, facts.Total)
		if worst == hooks.Block {
			remember("Blocked")
		} else {
			remember("Asked")
		}
	}
	found := confirmNotice{title: tr("What the hooks found"), items: lines, warn: true}
	request.notice = func() confirmNotice { return found }
	if worst == hooks.Block && err == nil {
		request.warning, request.disabled, request.settled = true, true, true
		request.confirmLabel = "Blocked by a hook"
		request.alternativeLabel = "Hook settings"
		request.alternative = func() { a.openSettingsSection(settingsPageHooks) }
	} else {
		request.run = func() {
			entry.outcome = "Pushed after asking"
			proceed()
		}
	}
	if a.confirm != nil {
		a.notify("warning", "Push checks", tr("The push hooks found something, but another question is open. Push again to see it."))
		return
	}
	a.askConfirm(request)
}

// hookFindingLines is what the hooks said, one line each: a heading for every
// finding with its items indented under it.
func hookFindingLines(result hooks.Result) []string {
	var lines []string
	for _, f := range result.Findings {
		lines = append(lines, "▸ "+hookFindingTitle(f))
		for _, it := range f.Items {
			lines = append(lines, "      "+hookItemText(f, it))
		}
		if f.More > 0 {
			lines = append(lines, "      "+trf("and %d more", f.More))
		}
	}
	for _, failure := range result.Failures {
		lines = append(lines, "▸ "+trf("%s could not run: %s", failure.HookName, failure.Reason))
	}
	return lines
}

func hookFindingTitle(f hooks.Finding) string {
	switch f.Kind {
	case hooks.KindAuthors:
		return trf("Authors and co-authors of the new commits (%d commits, %d people)", f.Count, f.Limit)
	case hooks.KindIdentity:
		return trf("Commits not under %s: %d", f.Subject, f.Count)
	case hooks.KindProtected:
		if f.Force {
			return trf("Force push to the protected branch %s", f.Subject)
		}
		return trf("%s is a protected branch", f.Subject)
	case hooks.KindWIP:
		return trf("Unfinished commits: %d", f.Count)
	case hooks.KindMessage:
		return trf("Commit subjects that break the format: %d", f.Count)
	case hooks.KindCount:
		return trf("This push has %d commits; the usual limit is %d", f.Count, f.Limit)
	case hooks.KindBehind:
		return trf("%s has %d commits this branch does not", f.Subject, f.Count)
	case hooks.KindSecrets:
		return trf("Possible keys or tokens: %d", f.Count)
	case hooks.KindCommand:
		return trf("%s reported a problem (exit %d)", f.HookName, f.Count)
	}
	return f.HookName
}

func hookItemText(f hooks.Finding, it hooks.Item) string {
	switch f.Kind {
	case hooks.KindAuthors:
		switch {
		case it.CoAuthored == 0:
			return trf("%s · authored %d", it.Primary, it.Authored)
		case it.Authored == 0:
			return trf("%s · co-authored %d", it.Primary, it.CoAuthored)
		}
		return trf("%s · authored %d · co-authored %d", it.Primary, it.Authored, it.CoAuthored)
	case hooks.KindIdentity, hooks.KindSecrets:
		if it.Extra != "" {
			return it.Primary + "  —  " + it.Extra
		}
	case hooks.KindMessage:
		if it.Extra != "" {
			return trf("%s (longer than %d)", it.Primary, f.Limit)
		}
	}
	return it.Primary
}

// hookCommandRunner runs a command hook with the push in its environment and
// its facts as JSON on its standard input. The command's output is kept to a
// limit, and it is stopped when its time is up.
func hookCommandRunner(root string, remote bool) hooks.Runner {
	return func(ctx context.Context, h hooks.Hook, f hooks.Facts) (string, int, error) {
		if remote {
			return "", 0, errors.New(tr("Commands run on this computer and cannot act on an SSH workspace."))
		}
		timeout := time.Duration(h.Timeout) * time.Second
		if timeout <= 0 {
			timeout = hooks.DefaultCommandTime * time.Second
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		cmd := repository.ShellCommand(ctx, h.Command)
		cmd.Dir = root
		repository.ConfigureBackgroundCommand(cmd)
		proc.ConfigureCustomCancellation(cmd)
		force := "0"
		if f.Force {
			force = "1"
		}
		cmd.Env = append(os.Environ(),
			"LAZYGITGO_HOOK=pre-push", "LAZYGITGO_ROOT="+root,
			"LAZYGITGO_BRANCH="+f.Branch, "LAZYGITGO_REMOTE="+f.Remote, "LAZYGITGO_TARGET="+f.Target,
			"LAZYGITGO_HEAD="+f.Head, "LAZYGITGO_REMOTE_HEAD="+f.RemoteHead,
			"LAZYGITGO_COMMITS="+strconv.Itoa(f.Total), "LAZYGITGO_FORCE="+force)
		cmd.Stdin = bytes.NewReader(hookFactsJSON(f))
		out := &cappedBuffer{limit: hookOutputLimit}
		cmd.Stdout, cmd.Stderr = out, out
		err := cmd.Run()
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "", 0, fmt.Errorf("%s", trf("it did not finish in %d seconds", int(timeout/time.Second)))
			}
			return "", 0, ctx.Err()
		}
		var exit *exec.ExitError
		switch {
		case err == nil:
			return out.String(), 0, nil
		case errors.As(err, &exit):
			return out.String(), max(exit.ExitCode(), 1), nil
		}
		return "", 0, err
	}
}

// hookFactsJSON is the push as a command reads it from its input.
func hookFactsJSON(f hooks.Facts) []byte {
	type person struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	type commit struct {
		Hash      string   `json:"hash"`
		Subject   string   `json:"subject"`
		Author    person   `json:"author"`
		Committer person   `json:"committer"`
		CoAuthors []person `json:"coAuthors"`
	}
	payload := struct {
		Branch, Remote, Target, Head, RemoteHead string
		NewBranch, Force, FollowTags             bool
		User                                     person
		Total                                    int
		Commits                                  []commit
	}{Branch: f.Branch, Remote: f.Remote, Target: f.Target, Head: f.Head, RemoteHead: f.RemoteHead,
		NewBranch: f.NewBranch, Force: f.Force, FollowTags: f.FollowTags, User: person(f.User), Total: f.Total}
	for _, c := range f.Commits {
		item := commit{Hash: c.Hash, Subject: c.Subject, Author: person(c.Author), Committer: person(c.Committer)}
		for _, co := range c.CoAuthors {
			item.CoAuthors = append(item.CoAuthors, person(co))
		}
		payload.Commits = append(payload.Commits, item)
	}
	data, _ := json.Marshal(payload)
	return data
}

// cappedBuffer keeps the start of what is written to it.
type cappedBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if room := c.limit - c.buf.Len(); room > 0 {
		c.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (c *cappedBuffer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()
}

// runHookTest checks the current branch the way a push would, without pushing,
// with the hooks given, and keeps what they said for the test dialog and the
// hook history.
func (a *app) runHookTest(list []hooks.Hook, title string) {
	state := &a.hooksRun.test
	*state = hookTestRun{title: title, branch: a.snapshot.Branch, token: state.token + 1}
	session, ok := a.session.(repository.PushHookSession)
	switch {
	case !ok || a.snapshot.Branch == "" || a.jjMode():
		state.done, state.err = true, tr("Open a repository with a branch checked out to test hooks.")
		return
	case len(list) == 0:
		state.done, state.err = true, tr("No hook is turned on for this branch.")
		return
	}
	state.running = true
	token, generation, root, remote, branch := state.token, a.generation, a.snapshot.Root, a.location.IsRemote(), a.snapshot.Branch
	ctx, cancel := context.WithTimeout(a.repositoryWork.Context(), hookCheckTimeout)
	go func() {
		defer a.recoverBackground()
		defer cancel()
		_, result, err := a.evaluatePushHooks(ctx, session, list, repository.PushHookRequest{}, root, remote)
		a.update(func() {
			entry := &hookLogEntry{when: time.Now(), branch: branch, source: "Test", outcome: hookOutcomeOf(result, err)}
			for _, h := range list {
				entry.hooks = append(entry.hooks, h.Name)
			}
			if err != nil {
				entry.lines = []string{safeError(err)}
			} else {
				entry.lines = hookFindingLines(result)
			}
			a.rememberHookRun(entry)
			if token != a.hooksRun.test.token || generation != a.generation {
				return
			}
			run := &a.hooksRun.test
			run.running, run.done, run.outcome = false, true, entry.outcome
			if err != nil {
				run.err = safeError(err)
				return
			}
			run.lines = entry.lines
		})
	}()
}

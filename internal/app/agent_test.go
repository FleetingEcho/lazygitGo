package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// agentWindow is an open window with a repository of two branches, and an agent
// started in it.
type agentWindow struct {
	t       *testing.T
	s       *shell
	tt      *ui.Tester
	updated *updates
	root    string
	bridge  agentBridge
}

func agentGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func agentRepository(t *testing.T) string {
	t.Helper()
	root := cleanRepoPath(t.TempDir())
	agentGit(t, root, "init", "-b", "main")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("one.txt", "one\n")
	agentGit(t, root, "add", ".")
	agentGit(t, root, "commit", "-m", "first")
	agentGit(t, root, "checkout", "-b", "feature")
	write("one.txt", "one\ntwo\n")
	write("two.txt", "two\n")
	agentGit(t, root, "add", ".")
	agentGit(t, root, "commit", "-m", "second")
	return root
}

func newAgentWindow(t *testing.T) *agentWindow {
	t.Helper()
	return newAgentWindowAt(t, agentRepository(t))
}

func newAgentWindowAt(t *testing.T, root string) *agentWindow {
	t.Helper()
	data, _ := keptTerminalFolders(t)
	s := newShell(repository.Opener{})
	s.setWindowActivity(windowForeground)
	s.settings = legacyWorkflowPreferences(s.settings)
	s.settings.AgentControl, s.settings.AgentLogs = true, true
	s.pathUserData = data
	updated := newUpdates()
	s.update = func(fn func()) { updated.update(func() { fn(); redraw() }) }
	s.postMain = s.update
	s.invalidate = redraw
	s.start(root)
	tt := ui.NewTester(s.view, 1280, 800)
	t.Cleanup(tt.Close)
	t.Cleanup(s.shutdown)
	s.answerNotificationCommands()
	w := &agentWindow{t: t, s: s, tt: tt, updated: updated, root: root}
	w.bridge = agentBridge{data, agentCaller{Session: "first", Folder: root}}
	w.until("the repository opens", func() bool { return s.activeApp().state == stateReady && !s.activeApp().repositoryDetailsLoading })
	return w
}

func (w *agentWindow) frame() {
	w.updated.flushPending()
	redraw()
	w.tt.Frame()
}

func (w *agentWindow) until(what string, done func() bool) {
	w.t.Helper()
	for end := time.Now().Add(15 * time.Second); !done(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			w.t.Fatalf("timed out: %s; %q", what, w.tt.Texts())
		}
		w.frame()
	}
}

// ask uses a tool while the window goes on.
func (w *agentWindow) ask(bridge agentBridge, tool, arguments string) agentAnswer {
	w.t.Helper()
	answers := make(chan agentAnswer, 1)
	go func() { answers <- bridge.ask(w.t.Context(), tool, json.RawMessage(arguments)) }()
	for {
		select {
		case answer := <-answers:
			return answer
		case <-time.After(2 * time.Millisecond):
			w.frame()
		}
	}
}

func (w *agentWindow) want(answer agentAnswer, status, code string) map[string]any {
	w.t.Helper()
	got := ""
	if answer.Error != nil {
		got = answer.Error.Code
	}
	if answer.Status != status || got != code {
		w.t.Fatalf("answer %+v (error %+v), want %s %s", answer, answer.Error, status, code)
	}
	result, _ := answer.Result.(map[string]any)
	return result
}

func TestAgentShowsAComparisonAndTheUserGoesBack(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.settings.VisibleSections = slices.DeleteFunc(a.settings.VisibleSections, func(id string) bool { return id == "compare" })
	a.setWorkspaceTab(sectionBranches)
	kept := slices.Clone(a.settings.VisibleSections)

	result := w.want(w.ask(w.bridge, "show_compare", `{"base":"main","head":"feature","file":"two.txt","note":"look‮ here"}`), agentDone, "")
	for name, want := range map[string]any{"files": 2.0, "commits": 1.0, "lines_added": 2.0, "lines_deleted": 0.0, "file_selected": true} {
		if result[name] != want {
			t.Errorf("%s = %v, want %v", name, result[name], want)
		}
	}
	if a.workspaceTab != sectionCompare || !slices.Contains(a.visibleSections(), sectionCompare) {
		t.Fatalf("the comparison is not on screen: section %d", a.workspaceTab)
	}
	if !slices.Equal(a.settings.VisibleSections, kept) {
		t.Errorf("a hidden page was brought back for good: %v", a.settings.VisibleSections)
	}
	w.until("the notification", func() bool { return w.tt.HasText("The agent says: look‹U+202E› here") })
	if err := w.tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	w.until("the way back", func() bool { return a.workspaceTab == sectionBranches })
	if slices.Contains(a.visibleSections(), sectionCompare) {
		t.Error("the hidden page stayed after it was left")
	}
}

func TestAgentShowsTheGraphWithoutChangingPreferences(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.setWorkspaceTab(sectionHistory)
	if !a.settings.CommitsAsHistory {
		t.Fatal("History is not the mode in use")
	}
	before := a.graphFilter.applied
	result := w.want(w.ask(w.bridge, "show_graph", `{"branch":"main"}`), agentDone, "")
	if a.workspaceTab != sectionGraph || a.graphFilter.applied.Branch != "main" || result["commits_loaded"] != 1.0 {
		t.Fatalf("section %d, filter %+v, %v", a.workspaceTab, a.graphFilter.applied, result)
	}
	first := agentGit(t, w.root, "rev-parse", "main")
	if result = w.want(w.ask(w.bridge, "show_graph", `{"commit":"`+first[:8]+`"}`), agentDone, ""); result["commit"] != first {
		t.Errorf("commit: %v", result)
	}
	second := agentGit(t, w.root, "rev-parse", "feature")
	result = w.want(w.ask(w.bridge, "show_graph", `{"commit":"feature"}`), agentDone, "")
	if got := commitHashAt(a.visibleCommits(), a.selectedCommit); got != second || result["commits_loaded"] != 2.0 {
		t.Errorf("a commit the filter hid: %q is selected, want %q with its history: %v", got, second, result)
	}
	if !a.settings.CommitsAsHistory {
		t.Error("showing the Graph changed the mode the user prefers")
	}
	w.s.leaveAgentPage()
	w.until("the page before", func() bool { return !a.graphFilter.loading })
	if got := commitHashAt(a.visibleCommits(), a.selectedCommit); a.workspaceTab != sectionGraph || got != first {
		t.Errorf("one step back: section %d, commit %q, want %q", a.workspaceTab, got, first)
	}
	for range 3 {
		w.s.leaveAgentPage()
		w.until("the graph to be read", func() bool { return !a.graphFilter.loading })
	}
	w.until("the user's own graph", func() bool { return !a.graphFilter.loading })
	if a.workspaceTab != sectionHistory || !commitFiltersEqual(a.graphFilter.applied, before) {
		t.Errorf("back: section %d, filter %+v", a.workspaceTab, a.graphFilter.applied)
	}
	for arguments, code := range map[string]string{
		`{"branch":"nothing"}`:              "target_not_found",
		`{"branch":"main","commit":"HEAD"}`: "invalid_params",
		`{"brnch":"main"}`:                  "invalid_params",
		`{"repo":"relative"}`:               "invalid_params",
	} {
		w.want(w.ask(w.bridge, "show_graph", arguments), agentFailed, code)
	}
	if a.workspaceTab != sectionHistory {
		t.Error("a call that failed changed the page")
	}
}

func TestAgentIsRefusedUntilTheUserTurnsItOn(t *testing.T) {
	w := newAgentWindow(t)
	settings := &w.s.activeApp().settings
	settings.AgentLogs = false
	w.want(w.ask(w.bridge, "get_command_log", `{}`), agentFailed, "disabled")
	settings.AgentControl = false
	for _, tool := range []string{"show_graph", "get_task"} {
		w.want(w.ask(w.bridge, tool, `{}`), agentFailed, "disabled")
	}
	nowhere := w.bridge
	nowhere.data = t.TempDir()
	w.want(nowhere.ask(t.Context(), "show_graph", nil), agentFailed, "no_foreground_client")
}

func TestAgentReadsTheCommandLogWithoutSecrets(t *testing.T) {
	w := newAgentWindow(t)
	log := w.s.activeApp().commandLog
	home, _ := os.UserHomeDir()
	log.Record("git push https://me:hunter2secret@example.invalid/x.git", "rejected in "+filepath.Join(home, "work")+" token ghp_0123456789abcdefghijklmnopqrstuvwxyz", true)
	log.BeginUserCommand("printf mine")("typed by the user", true)
	answer := w.ask(w.bridge, "get_command_log", `{"failed_only":true}`)
	result := w.want(answer, agentDone, "")
	text, _ := json.Marshal(result)
	if commands := result["commands"].([]any); len(commands) != 1 || !strings.Contains(string(text), "rejected") {
		t.Fatalf("commands: %s", text)
	}
	for _, secret := range []string{"hunter2secret", "ghp_0123", home, "printf mine"} {
		if strings.Contains(string(text), secret) {
			t.Errorf("the log tells %q: %s", secret, text)
		}
	}
}

func TestAgentAsksForAnotherRepository(t *testing.T) {
	w := newAgentWindow(t)
	stranger := w.bridge
	stranger.caller = agentCaller{Session: "stranger", Folder: t.TempDir()}
	arguments := `{"repo":` + strconvQuote(w.root) + `}`
	answers := make(chan agentAnswer, 1)
	for _, yes := range []bool{false, true} {
		go func() { answers <- stranger.ask(t.Context(), "show_graph", json.RawMessage(arguments)) }()
		w.until("the question", func() bool { return w.tt.HasText("Let a coding agent use this repository?") })
		label := map[bool]string{true: "Allow", false: "Don't allow"}[yes]
		w.until("the button", func() bool { return w.tt.Click(label) == nil })
		var answer agentAnswer
		w.until("the answer", func() bool {
			select {
			case answer = <-answers:
				return true
			default:
				return false
			}
		})
		if answer.Status == agentAsking {
			answer = w.ask(stranger, "get_task", `{"task_id":"`+answer.Task+`"}`)
		}
		if yes {
			w.want(answer, agentDone, "")
		} else {
			w.want(answer, agentFailed, "repo_not_allowed")
		}
		w.until("the question is gone", func() bool { return !w.tt.HasText("Let a coding agent use this repository?") })
		if !yes {
			// The refusal stands, without another question.
			w.want(w.ask(stranger, "show_graph", arguments), agentFailed, "repo_not_allowed")
			w.want(w.ask(stranger, "show_changes", arguments), agentFailed, "repo_not_allowed")
			stranger.caller.Session = "started anew"
		}
	}
	// What was allowed lasts, and a worktree is the same repository.
	w.want(w.ask(stranger, "show_graph", arguments), agentDone, "")
	tree := filepath.Join(cleanRepoPath(t.TempDir()), "tree")
	agentGit(t, w.root, "worktree", "add", tree, "main")
	if gitHome(tree) != gitHome(w.root) || gitHome(tree) == "" {
		t.Errorf("a worktree is taken for another repository: %q, %q", gitHome(tree), gitHome(w.root))
	}
}

func TestAgentTakesItsQuestionBack(t *testing.T) {
	w := newAgentWindow(t)
	stranger := agentBridge{w.bridge.data, agentCaller{Session: "stranger", Folder: t.TempDir()}}
	answer := w.ask(stranger, "show_graph", `{"repo":`+strconvQuote(w.root)+`}`)
	w.want(answer, agentAsking, "")
	title := "Let a coding agent use this repository?"
	w.until("the question", func() bool { return w.tt.HasText(title) })
	// It outlives a change of page.
	w.s.activeApp().setWorkspaceTab(sectionTags)
	for range 5 {
		w.frame()
	}
	if !w.tt.HasText(title) {
		t.Fatal("the question went away with the page")
	}
	w.want(w.ask(stranger, "cancel_task", `{"task_id":"`+answer.Task+`"}`), agentCanceled, "")
	w.until("the question is taken back", func() bool { return !w.tt.HasText(title) })
}

// The terminal the user talks to an agent in comes along to the page it opens.
func TestAgentKeepsTheTerminalInTheDock(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.setWorkspaceTab(sectionTerminal)
	w.until("a terminal", func() bool { return a.activeTerminal() != nil && a.terminalFocused() })
	id := a.activeTerminal().id
	a.typedAt = time.Now()
	w.want(w.ask(w.bridge, "show_graph", `{}`), agentDone, "")
	w.until("the terminal keeps the keyboard", a.terminalFocused)
	if a.workspaceTab != sectionGraph || !a.term.panelOpen || a.activeTerminal().id != id {
		t.Errorf("section %d, dock %v, terminal %d, want %d", a.workspaceTab, a.term.panelOpen, a.activeTerminal().id, id)
	}
}

func TestAgentWaitsWhileTheUserTypes(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.setWorkspaceTab(sectionBranches)
	a.openCommandLog()
	w.frame()
	answer := w.ask(w.bridge, "show_graph", `{}`)
	w.want(answer, agentQueued, "")
	if a.workspaceTab != sectionBranches {
		t.Fatal("the page changed behind a dialog")
	}
	if again := w.ask(w.bridge, "show_graph", `{}`); again.Task != answer.Task {
		t.Errorf("the same call began again: %+v", again)
	}
	a.closeCommandLog()
	w.until("the page the user accepts", func() bool {
		_ = w.tt.Click("Show")
		return a.workspaceTab == sectionGraph
	})
	w.want(w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`"}`), agentDone, "")
	// Another agent does not take the page away at once.
	other := w.bridge
	other.caller.Session = "second"
	answer = w.ask(other, "show_compare", `{"base":"main"}`)
	w.want(answer, agentQueued, "")
	w.want(w.ask(other, "cancel_task", `{"task_id":"`+answer.Task+`"}`), agentCanceled, "")
	stranger := agentBridge{w.bridge.data, agentCaller{Session: "third", Folder: t.TempDir()}}
	w.want(w.ask(stranger, "get_task", `{"task_id":"`+answer.Task+`"}`), agentFailed, "task_not_found")
}

// An agent that was started again goes on with its tasks, but what came of one in
// another repository needs the user's leave anew.
func TestAgentTaskResultsNeedLeaveAnew(t *testing.T) {
	w := newAgentWindow(t)
	other := aNamedRepository(t, "other")
	key := func(session string) string { return session + "\x00" + gitHome(other) }
	w.s.agents.allowed = map[string]bool{key("first"): true}
	w.s.openTabWithPolicy(other, openGitOnly)
	w.until("the other repository", func() bool { return w.s.activeApp().state == stateReady && w.s.activeApp().snapshot.Root == other })
	again := w.bridge
	again.caller.Session = "again"
	// taskOf is the newest task of a tool, as list_tasks tells it to the new session.
	taskOf := func(tool string) string {
		t.Helper()
		tasks, _ := w.want(w.ask(again, "list_tasks", `{}`), agentDone, "")["tasks"].([]any)
		for _, one := range tasks {
			if task := one.(map[string]any); task["tool"] == tool {
				return fmt.Sprintf(`{"task_id":%q}`, task["task_id"])
			}
		}
		t.Fatalf("%s is not among %v", tool, tasks)
		return ""
	}
	w.want(w.follow(w.ask(w.bridge, "list_annotations", fmt.Sprintf(`{"repo":%q}`, other))), agentDone, "")
	theirs := taskOf("list_annotations")
	w.want(w.ask(w.bridge, "get_task", theirs), agentDone, "")
	for _, tool := range []string{"get_task", "cancel_task"} {
		answer := w.ask(again, tool, theirs)
		if tool == "get_task" {
			w.want(answer, agentFailed, "repo_not_allowed")
		}
		if answer.Result != nil || strings.Contains(fmt.Sprint(answer.Error), other) {
			t.Errorf("%s tells %+v", tool, answer)
		}
	}
	w.s.agents.mu.Lock()
	w.s.agents.allowed[key("again")] = true
	w.s.agents.mu.Unlock()
	w.want(w.ask(again, "get_task", theirs), agentDone, "")

	// A list that names the repository by that leave is no different.
	w.s.agents.mu.Lock()
	delete(w.s.agents.allowed, key("again"))
	w.s.agents.mu.Unlock()
	w.want(w.ask(w.bridge, "list_repositories", `{}`), agentDone, "")
	w.want(w.ask(again, "get_task", taskOf("list_repositories")), agentFailed, "repo_not_allowed")

	// Its own repository needs no leave.
	w.want(w.ask(w.bridge, "list_annotations", `{}`), agentDone, "")
	w.want(w.ask(again, "get_task", taskOf("list_annotations")), agentDone, "")
}

// A comparison that takes long is on screen at once, and one that the user
// replaces is not reported as done.
func TestAgentIsToldOfALongComparison(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	session := &slowCompareSession{wholeSession: a.session.(wholeSession), released: make(chan struct{})}
	a.session = session
	answer := w.ask(w.bridge, "show_compare", `{"base":"main"}`)
	w.want(answer, agentOpened, "")
	if !answer.Loading || a.workspaceTab != sectionCompare {
		t.Fatalf("not on screen yet: %+v", answer)
	}
	w.want(w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`","wait_seconds":0}`), agentOpened, "")
	a.startComparison("feature", "main", compareModeExact)
	w.want(w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`"}`), agentReplaced, agentReplaced)
	close(session.released)
	w.until("the user's comparison", func() bool { return !a.compare.filesLoading })
	if session.stopped.Load() != 1 {
		t.Errorf("%d reads were stopped, want that of the comparison replaced", session.stopped.Load())
	}
}

// What the window comes to after the caller gave up is left undone.
func TestABusyWindowDoesNothingLater(t *testing.T) {
	var later []func()
	s := newShell(pathOpener{})
	s.postMain = func(fn func()) { later = append(later, fn) }
	answer := s.answerAgent(t.Context(), agentRequest{Version: agentWireVersion, Action: "show_graph", Until: time.Now().Add(20 * time.Millisecond).UnixMilli()})
	if answer.Error == nil || answer.Error.Code != "busy" {
		t.Fatalf("answer: %+v", answer)
	}
	ran := false
	gone := make(chan struct{})
	close(gone)
	if s.runOnMain(gone, func() { ran = true }) {
		t.Error("it is said to have run")
	}
	for _, fn := range later {
		fn()
	}
	if ran || len(s.agents.tasks) != 0 {
		t.Error("the window did it after it was given up")
	}
	if answer = s.answerAgent(t.Context(), agentRequest{Version: agentWireVersion + 1}); answer.Error == nil || answer.Error.Code != "version_mismatch" {
		t.Errorf("another version: %+v", answer)
	}
}

func TestMCPCommand(t *testing.T) {
	for _, args := range [][]string{nil, {"mcp"}, {"."}} {
		if _, handled := runMCPCommand(args, nil, nil, nil); handled {
			t.Errorf("%q is no command", args)
		}
	}
	for want, args := range map[int][]string{0: {"mcp", "--help"}, 2: {"mcp", "serve", "--tools", "all"}} {
		var out strings.Builder
		if code, handled := runMCPCommand(args, nil, &out, &out); code != want || !handled || !strings.Contains(out.String(), "mcp serve") {
			t.Errorf("%q: %d, %q", args, code, out.String())
		}
	}
	names := func(groups ...string) (list []string) {
		for _, tool := range newAgentBridge(t.TempDir()).server(groups).Tools {
			list = append(list, tool.Name)
		}
		return list
	}
	// The definitions stay in the context of the model all the time.
	size := func(groups ...string) int {
		tools := newAgentBridge(t.TempDir()).server(groups).Tools
		for i := range tools {
			tools[i].Annotations = nil // which are for the client alone
		}
		text, _ := json.Marshal(tools)
		return len(text)
	}
	if all, common := size(agentGroups...), size(agentGroupsCommon...); all > 30800 || common > 20800 {
		t.Errorf("the tools take %d bytes, the common ones %d", all, common)
	} else {
		t.Logf("the tools take %d bytes, the common ones %d", all, common)
	}
	if got := names(agentGroupLogs); !slices.Equal(got, []string{"get_command_log", "get_app_errors", "get_hook_runs", "get_diagnostics", "get_resource_usage", "get_repository_health", "get_task", "cancel_task", "list_tasks"}) {
		t.Errorf("the tools of logs: %q", got)
	}
}

func strconvQuote(text string) string {
	quoted, _ := json.Marshal(text)
	return string(quoted)
}

// wholeSession is all that the pages ask of a repository.
type wholeSession interface {
	repository.Session
	repository.BranchRemoteSession
	repository.ChangesSession
	repository.HistorySession
	repository.HostingSession
	repository.ReflogSession
	repository.StashSession
	repository.WorktreeSession
}

// slowCompareSession lists the files of a comparison once it may go on.
type slowCompareSession struct {
	wholeSession
	released chan struct{}
	stopped  atomic.Int32
}

func (s *slowCompareSession) CompareFiles(ctx context.Context, from, to string, options repository.DiffOptions) ([]repository.CommitFile, error) {
	select {
	case <-s.released:
	case <-ctx.Done():
		s.stopped.Add(1)
		return nil, ctx.Err()
	}
	return s.wholeSession.CompareFiles(ctx, from, to, options)
}

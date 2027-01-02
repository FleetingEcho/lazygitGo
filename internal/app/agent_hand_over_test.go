package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestTheUserHandsAChoiceOver(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	w.want(w.ask(w.bridge, "request_selection", `{"kind":"branch","question":"Which?"}`), agentFailed, "invalid_params")
	w.want(w.ask(w.bridge, "show_graph", `{}`), agentDone, "")
	a.selectedCommit = -1
	answer := w.ask(w.bridge, "request_selection", `{"kind":"commit","question":"Which one broke it?"}`)
	w.want(answer, agentAsking, "")
	w.until("nothing is chosen", func() bool {
		return w.tt.HasText("Which one broke it?") && w.tt.HasText("Nothing that fits is chosen yet.")
	})
	_ = w.tt.Click("Hand over")
	w.frame()
	if w.s.agents.card() == nil {
		t.Fatal("nothing was handed over")
	}
	a.selectedCommit = 0
	want := a.visibleCommits()[0].Hash
	w.until("the choice shows", func() bool { return w.tt.HasText("Chosen: " + want[:8] + " second") })
	w.screenshot("hand-over")
	w.press("Hand over")
	result := w.want(w.follow(answer), agentDone, "")
	selection, _ := result["selection"].(map[string]any)
	if result["outcome"] != "selected" || selection["commit"] != want {
		t.Errorf("%v", result)
	}

	// The press is leave enough for the code, though agents may not see selections.
	w.want(w.ask(w.bridge, "show_file", `{"file":"one.txt"}`), agentDone, "")
	answer = w.ask(w.bridge, "request_selection", `{"kind":"lines","question":"Which lines?"}`)
	if words := a.pickedNow("lines", w.root); words != "" {
		t.Errorf("chosen without a selection: %q", words)
	}
	a.code.documents["one.txt"].state.Select(0, 3)
	w.until("the lines show", func() bool { return w.tt.HasText("Chosen: one.txt:1–1") })
	w.press("Hand over")
	selection, _ = w.want(w.follow(answer), agentDone, "")["selection"].(map[string]any)
	if selection["code"] != "one" || selection["file"] != "one.txt" {
		t.Errorf("%v", selection)
	}
	w.want(w.ask(w.bridge, "get_selection", `{}`), agentFailed, "disabled")
	answer = w.ask(w.bridge, "request_selection", `{"kind":"file","question":"Which file?"}`)
	w.press("Close")
	if result = w.want(w.follow(answer), agentDone, ""); result["outcome"] != "dismissed" || result["selection"] != nil {
		t.Errorf("%v", result)
	}
}

func TestAnAgentWaitsForWhatTheUserDoes(t *testing.T) {
	was := agentStandingPause
	t.Cleanup(func() { agentStandingPause = was })
	agentStandingPause = 50 * time.Millisecond
	w := newAgentWindow(t)
	wait := func(action string) agentAnswer {
		t.Helper()
		answer := w.ask(w.bridge, "wait_for_user_action", `{"action":"`+action+`"}`)
		w.want(answer, agentAsking, "")
		return answer
	}
	ended := func(answer agentAnswer, outcome string) map[string]any {
		t.Helper()
		result := w.want(w.follow(answer), agentDone, "")
		if result["outcome"] != outcome {
			t.Fatalf("%v, want %s", result, outcome)
		}
		return result
	}
	merge := func() {
		// It stops at the conflict, so its error says nothing.
		_ = exec.Command("git", "-C", w.root, "-c", "user.name=a", "-c", "user.email=a@b.c", "merge", "other").Run()
	}
	w.want(w.ask(w.bridge, "wait_for_user_action", `{"action":"dance"}`), agentFailed, "invalid_params")
	w.want(w.ask(w.bridge, "wait_for_user_action", `{"action":"finish_operation"}`), agentFailed, "target_not_found")
	ended(w.ask(w.bridge, "wait_for_user_action", `{"action":"resolve_conflicts"}`), "done")

	answer := wait("commit")
	w.until("what is asked", func() bool { return w.tt.HasText("Please commit") })
	w.screenshot("wait-commit")
	// A question comes before what only waits.
	question := w.ask(w.bridge, "ask_user", `{"question":"Which way?","options":[{"label":"Left"}]}`)
	w.press("Left")
	w.want(w.follow(question), agentDone, "")
	agentGit(t, w.root, "commit", "--allow-empty", "-m", "third")
	if result := ended(answer, "done"); result["head"] != agentGit(t, w.root, "rev-parse", "HEAD") || w.s.agents.card() != nil {
		t.Errorf("%v", result)
	}
	answer = wait("commit")
	agentGit(t, w.root, "checkout", "-q", "-b", "other", "main")
	ended(answer, "branch_changed")
	w.write("one.txt", "uno\n")
	agentGit(t, w.root, "commit", "-qam", "fourth")
	agentGit(t, w.root, "checkout", "-q", "feature")

	merge()
	answer = wait("resolve_conflicts")
	w.write("one.txt", "both\n")
	agentGit(t, w.root, "add", "one.txt")
	if result := ended(answer, "done"); result["operation_under_way"] != "merge" {
		t.Errorf("%v", result)
	}
	answer = wait("finish_operation")
	agentGit(t, w.root, "merge", "--abort")
	ended(answer, "unchanged")
	merge()
	answer = wait("finish_operation")
	w.write("one.txt", "both\n")
	agentGit(t, w.root, "commit", "-qam", "merged")
	ended(answer, "done")

	remote := t.TempDir()
	agentGit(t, remote, "init", "-q", "--bare")
	agentGit(t, w.root, "remote", "add", "origin", remote)
	answer = wait("push")
	agentGit(t, w.root, "push", "-q", "-u", "origin", "feature")
	ended(answer, "done")
	answer = wait("commit")
	w.press("I will not do this")
	ended(answer, "dismissed")
}

// Only a commit made here ends the wait for one, and only a push the wait for that.
// Each case begins with main pushed, and for a push with one commit that is not.
func TestAnAgentIsNotToldOfWorkThatWasNotDone(t *testing.T) {
	was := agentStandingPause
	t.Cleanup(func() { agentStandingPause = was })
	agentStandingPause = 50 * time.Millisecond
	w := newAgentWindow(t)
	session := w.s.activeApp().session.(repository.AgentSession)
	git := func(arguments ...string) string { t.Helper(); return agentGit(t, w.root, arguments...) }
	remote, elsewhere := t.TempDir(), t.TempDir()
	agentGit(t, remote, "init", "-q", "--bare")
	git("remote", "add", "origin", remote)
	git("checkout", "-q", "-B", "work")
	git("push", "-q", "-u", "origin", "work")
	agentGit(t, elsewhere, "clone", "-q", "-b", "work", remote, ".")
	theirs := func() {
		t.Helper()
		agentGit(t, elsewhere, "fetch", "-q")
		agentGit(t, elsewhere, "reset", "-q", "--hard", "origin/work")
		agentGit(t, elsewhere, "commit", "-q", "--allow-empty", "-m", "theirs")
		agentGit(t, elsewhere, "push", "-q")
	}
	empty := func(message string) { t.Helper(); git("commit", "-q", "--allow-empty", "-m", message) }
	for _, test := range []struct {
		name, action string
		// begin readies the repository, and do is what the user does.
		begin, do func()
		outcome   string
	}{
		{"a commit", waitCommit, nil, func() { empty("new") }, "done"},
		{"a commit that is pushed at once", waitCommit, nil, func() { empty("new"); git("push", "-q") }, "done"},
		{"an amended commit", waitCommit, func() { empty("old") }, func() { git("commit", "-q", "--amend", "--allow-empty", "-m", "better") }, "done"},
		{"undone and committed anew", waitCommit, func() { empty("old") }, func() { git("reset", "-q", "--soft", "HEAD~1"); empty("anew") }, "done"},
		{"an undone commit", waitCommit, func() { empty("old") }, func() { git("reset", "-q", "--soft", "HEAD~1") }, "rewound"},
		{"a pull", waitCommit, theirs, func() { git("pull", "-q", "--ff-only") }, "history_changed"},
		{"a rebase", waitCommit, func() { theirs(); empty("mine"); git("fetch", "-q") }, func() { git("rebase", "-q", "origin/work") }, "history_changed"},
		{"a reset to what others did", waitCommit, func() { theirs(); empty("mine"); git("fetch", "-q") }, func() { git("reset", "-q", "--hard", "origin/work") }, "history_changed"},

		{"a push", waitPush, func() { empty("mine") }, func() { git("push", "-q") }, "done"},
		{"a push with one more commit", waitPush, func() { empty("mine") }, func() { empty("more"); git("push", "-q") }, "done"},
		{"amended, then pushed", waitPush, func() { empty("mine") }, func() { git("commit", "-q", "--amend", "--allow-empty", "-m", "better"); git("push", "-q") }, "done"},
		{"rebased, then pushed", waitPush, func() { theirs(); empty("mine") }, func() { git("pull", "-q", "--rebase"); git("push", "-q") }, "done"},
		{"undone, not pushed", waitPush, func() { empty("mine") }, func() { git("reset", "-q", "--soft", "HEAD~1") }, "rewound"},
		{"given up for what others did", waitPush, func() { theirs(); empty("mine") }, func() { git("fetch", "-q"); git("reset", "-q", "--hard", "origin/work") }, "history_changed"},
		{"an amended commit given up for the pushed one", waitPush, func() {
			empty("pushed")
			git("push", "-q")
			git("commit", "-q", "--amend", "--allow-empty", "-m", "better")
		}, func() { git("reset", "-q", "--hard", "origin/work") }, "history_changed"},
	} {
		// What an earlier case left behind is not this one's.
		git("fetch", "-q")
		git("reset", "-q", "--hard", "origin/work")
		if test.begin != nil {
			test.begin()
		}
		before, err := session.Standing(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if outcome, err := waitOutcome(t.Context(), session, test.action, before, before); outcome != "" || err != nil {
			t.Errorf("%s: %q at first, %v", test.name, outcome, err)
		}
		test.do()
		now, err := session.Standing(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if outcome, err := waitOutcome(t.Context(), session, test.action, before, now); outcome != test.outcome || err != nil {
			t.Errorf("%s: %q, want %s, %v", test.name, outcome, test.outcome, err)
		}
	}

	// A push counts as well where it set no upstream, or the upstream is another branch.
	for _, upstream := range []string{"", "origin/work"} {
		name := "own" + strconv.Itoa(len(upstream))
		git("checkout", "-q", "--no-track", "-b", name, "origin/work")
		if upstream != "" {
			git("branch", "-q", "--set-upstream-to", upstream)
		}
		// The first push, one that is undone instead, and one to a branch that is there.
		for _, want := range []string{"done", "rewound", "done"} {
			empty("mine")
			before, err := session.Standing(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if outcome, err := waitOutcome(t.Context(), session, waitPush, before, before); outcome != "" || err != nil {
				t.Errorf("%s: %q at first, %v", name, outcome, err)
			}
			if want == "done" {
				git("push", "-q", "origin", "HEAD:refs/heads/"+name)
			} else {
				git("reset", "-q", "--soft", "HEAD~1")
			}
			now, err := session.Standing(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if outcome, err := waitOutcome(t.Context(), session, waitPush, before, now); outcome != want || err != nil {
				t.Errorf("%s: %q, want %s, %v", name, outcome, want, err)
			}
		}
	}
	git("checkout", "-q", "work")

	// The same through the tool, as an agent is told.
	for _, action := range []string{waitCommit, waitPush} {
		git("reset", "-q", "--hard", "origin/work")
		empty("undone")
		answer := w.ask(w.bridge, "wait_for_user_action", `{"action":"`+action+`"}`)
		w.want(answer, agentAsking, "")
		git("reset", "-q", "--soft", "HEAD~1")
		if result := w.want(w.follow(answer), agentDone, ""); result["outcome"] != "rewound" || result["head"] != git("rev-parse", "HEAD") {
			t.Errorf("%s: %v", action, result)
		}
	}

	// Without a record of the moves, commits that the remote lacks count as made here.
	git("config", "core.logAllRefUpdates", "false")
	if err := os.RemoveAll(filepath.Join(w.root, ".git", "logs")); err != nil {
		t.Fatal(err)
	}
	before, err := session.Standing(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	empty("unrecorded")
	now, err := session.Standing(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if outcome, err := waitOutcome(t.Context(), session, waitCommit, before, now); outcome != "done" || err != nil {
		t.Errorf("without a record: %q, %v", outcome, err)
	}
	git("config", "--unset", "core.logAllRefUpdates")

	// The branch is left while a rebase is stopped, and the wait goes on.
	w.write("one.txt", "base\n")
	git("commit", "-qam", "base")
	git("branch", "-f", "side")
	w.write("one.txt", "mine\n")
	git("commit", "-qam", "mine")
	git("checkout", "-q", "side")
	w.write("one.txt", "side\n")
	git("commit", "-qam", "side")
	git("checkout", "-q", "work")
	answer := w.ask(w.bridge, "wait_for_user_action", `{"action":"commit"}`)
	w.want(answer, agentAsking, "")
	_ = exec.Command("git", "-C", w.root, "rebase", "side").Run()
	for range 10 {
		time.Sleep(agentStandingPause)
		w.frame()
	}
	if w.s.agents.card() == nil {
		t.Fatal("a stopped rebase ended the wait")
	}
	git("rebase", "--abort")
	w.write("one.txt", "after\n")
	git("commit", "-qam", "after")
	if result := w.want(w.follow(answer), agentDone, ""); result["outcome"] != "done" {
		t.Errorf("after the rebase: %v", result)
	}
}

func TestACallThatIsGivenUpStopsItsTask(t *testing.T) {
	w := newAgentWindow(t)
	desk := &w.s.agents
	working := func() (count int) {
		desk.mu.Lock()
		defer desk.mu.Unlock()
		for _, task := range desk.tasks {
			if !task.ended {
				count++
			}
		}
		return count
	}
	started, ended := make(chan struct{}, 4), make(chan error, 4)
	slow := agentAction{name: "slow", group: agentGroupShow, limit: time.Minute, run: func(c *agentCall) (any, error) {
		started <- struct{}{}
		<-c.ctx.Done()
		ended <- c.ctx.Err()
		return nil, c.ctx.Err()
	}}
	begin := func() *agentTask {
		task, failure := desk.begin(w.s, slow, w.bridge.caller, json.RawMessage(`{}`))
		if failure != nil {
			t.Fatal(failure)
		}
		return task
	}
	gone, leave := context.WithCancel(t.Context())
	leave()
	// Two calls share a task: it goes on while one of them waits.
	first, second := begin(), begin()
	if first != second {
		t.Fatal("the same call began twice")
	}
	<-started
	desk.leave(gone, first, agentAnswer{})
	if working() != 1 {
		t.Fatal("a shared task was stopped")
	}
	desk.leave(gone, second, agentAnswer{})
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("it goes on for nobody")
	}
	// Once the caller has its ID, only cancel_task stops it.
	third := begin()
	<-started
	desk.leave(t.Context(), third, agentAnswer{Task: third.id})
	again := begin()
	desk.leave(gone, again, agentAnswer{})
	if again != third || working() != 1 {
		t.Error("a task whose ID was given was stopped")
	}
	desk.stopAll()

	// The connection tells that the caller is gone.
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.bridge.ask(ctx, "ask_user", json.RawMessage(`{"question":"Still there?"}`))
	}()
	w.until("the call arrives", func() bool { return working() == 1 })
	cancel()
	w.until("its task ends", func() bool { return working() == 0 && w.s.agents.card() == nil })
	<-done
}

func TestCommonToolsAndRepairs(t *testing.T) {
	var names []string
	for _, tool := range newAgentBridge(t.TempDir()).server(agentGroupsCommon).Tools {
		names = append(names, tool.Name)
	}
	for _, name := range []string{"get_selection", "request_selection", "wait_for_user_action", "get_task"} {
		if !slices.Contains(names, name) {
			t.Errorf("the common tools lack %s", name)
		}
	}
	if slices.Contains(names, "set_setting") || slices.Contains(names, "prepare_commit") {
		t.Errorf("too many: %q", names)
	}
	var command []string
	home := withAgentPrograms(t, []string{"pi"}, func(_ string, arguments []string) error { command = arguments; return nil })
	file := filepath.Join(home, ".pi", "agent", "mcp.json")
	w := newAgentWindow(t)
	a := w.s.activeApp()
	connect := func(label string) string {
		t.Helper()
		command = nil
		a.openAgentDialog()
		w.until(label, func() bool { return a.agentDialog.read && w.tt.Click(label) == nil })
		w.until("it ran", func() bool {
			return len(a.agentDialog.busy) == 0 && (command != nil || a.agentDialog.failed != nil || a.agentDialog.added["pi"])
		})
		kept, _ := os.ReadFile(file)
		return strings.Join(command, " ") + string(kept)
	}
	if got := connect("Add: Pi"); !strings.Contains(got, "common") {
		t.Errorf("a new agent got %q", got)
	}
	putAgentFile(t, file, `{"mcpServers":{"lazygitgo":{"command":"/gone/lazygitgo","args":["mcp","serve"]}}}`)
	if got := connect("Repair: Pi"); strings.Contains(got, "common") {
		t.Errorf("a repair took tools away: %q", got)
	}
}

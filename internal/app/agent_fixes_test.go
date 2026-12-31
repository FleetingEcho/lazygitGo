package app

import (
	"testing"
)

// TestPreparedCommitIsNotACheckout makes sure that a HEAD that moves for another
// reason is not taken for the commit that was prepared.
func TestPreparedCommitIsNotACheckout(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	answer := w.ask(w.bridge, "prepare_commit", `{"title":"feat: work"}`)
	w.want(answer, agentAsking, "")
	agentGit(t, w.root, "checkout", "main")
	a.refreshRepositoryCaches()
	w.until("the branch", func() bool { return a.snapshot.Branch == "main" })
	w.want(w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`","wait_seconds":1}`), agentAsking, "")
	// A pull brings the next commit onto the same branch.
	agentGit(t, w.root, "merge", "--ff-only", "feature")
	a.refreshRepositoryCaches()
	w.until("the pull", func() bool { return len(a.snapshot.Commits) == 2 })
	w.want(w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`","wait_seconds":1}`), agentAsking, "")

	agentGit(t, w.root, "commit", "--allow-empty", "-m", "feat: work")
	made := agentGit(t, w.root, "rev-parse", "HEAD")
	agentGit(t, w.root, "commit", "--allow-empty", "-m", "later")
	a.refreshRepositoryCaches()
	result := w.want(w.follow(answer), agentDone, "")
	if result["outcome"] != "committed" || result["commit"] != made || result["edited"] == true {
		t.Errorf("result: %v, want %s", result, made)
	}
}

func TestPreparedRebaseIsNotACheckout(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	head := agentGit(t, w.root, "rev-parse", "HEAD")
	answer := w.ask(w.bridge, "prepare_rebase_plan", `{"onto":"main","steps":[{"commit":"`+head+`","action":"drop"}]}`)
	w.want(answer, agentAsking, "")
	// Another HEAD is read while the plan is open and was never started.
	a.snapshot.HeadHash = agentGit(t, w.root, "rev-parse", "main")
	w.want(w.follow(answer), agentFailed, "failed")
}

func TestTasksThatWaitForTheUserBlockNoOther(t *testing.T) {
	w := newAgentWindow(t)
	first := ""
	for _, question := range []string{"a", "b", "c", "d"} {
		answer := w.ask(w.bridge, "ask_user", `{"question":"`+question+`"}`)
		w.want(answer, agentAsking, "")
		if first == "" {
			first = answer.Task
		}
	}
	w.want(w.ask(w.bridge, "list_repositories", `{}`), agentDone, "")
	w.want(w.ask(w.bridge, "get_command_log", `{}`), agentDone, "")
	w.want(w.ask(w.bridge, "ask_user", `{"question":"e"}`), agentFailed, "rate_limited")
	w.want(w.ask(w.bridge, "cancel_task", `{"task_id":"`+first+`"}`), agentCanceled, "")
	w.want(w.ask(w.bridge, "ask_user", `{"question":"e"}`), agentAsking, "")
}

func TestApprovalIsOfOneVersion(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	review := func(arguments string, meanwhile func()) map[string]any {
		t.Helper()
		answer := w.ask(w.bridge, "ask_user_review", arguments)
		for answer.Status == agentOpened || answer.Status == agentRunning {
			answer = w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`"}`)
		}
		w.want(answer, agentAsking, "")
		meanwhile()
		w.press("Approve")
		return w.want(w.follow(answer), agentDone, "")
	}
	w.write("one.txt", "changed\n")
	w.write("new.txt", "new\n")
	a.refreshRepositoryCaches()
	w.until("the changes", func() bool { return len(a.snapshot.Files) == 2 })

	// Staging what was reviewed changes nothing about it.
	result := review(`{"title":"One"}`, func() { agentGit(t, w.root, "add", ".") })
	reviewed, _ := result["reviewed"].(map[string]any)
	if result["outcome"] != "approved" || reviewed["changes_id"] == nil || reviewed["head"] != agentGit(t, w.root, "rev-parse", "HEAD") {
		t.Errorf("approved: %v", result)
	}
	if result = review(`{"title":"Two"}`, func() { w.write("new.txt", "other\n") }); result["outcome"] != "outdated" || result["reviewed"] != nil {
		t.Errorf("a file changed: %v", result)
	}

	// The working tree is no part of a comparison of commits, and a base that
	// moves on leaves what the branch has on top of it.
	result = review(`{"title":"Three","base":"main"}`, func() {
		w.write("new.txt", "again\n")
		agentGit(t, w.root, "branch", "-f", "main", agentGit(t, w.root, "commit-tree", "-p", "main", "-m", "on main", "main^{tree}"))
	})
	if result["outcome"] != "approved" {
		t.Errorf("only main moved: %v", result)
	}
	if result = review(`{"title":"Four","base":"main"}`, func() { agentGit(t, w.root, "commit", "-m", "more") }); result["outcome"] != "outdated" {
		t.Errorf("a commit came: %v", result)
	}
}

func TestAgentAsksBeforeASafeguardGoesOff(t *testing.T) {
	w := newAgentWindow(t)
	settings := w.s.currentSettings()
	settings.SimplePushConfirm, settings.PullWithoutAsking = false, false
	for _, yes := range []bool{false, true} {
		answer := w.ask(w.bridge, "set_setting", `{"key":"review_before_push","value":false}`)
		w.want(answer, agentAsking, "")
		if settings.SimplePushConfirm {
			t.Fatal("it went off before the user agreed")
		}
		if !yes {
			w.until("the question", func() bool { return w.s.activeApp().confirm != nil })
			w.s.activeApp().confirm = nil
			w.want(w.follow(answer), agentFailed, "denied")
			continue
		}
		w.press("Turn off")
		if result := w.want(w.follow(answer), agentDone, ""); result["value"] != false || !settings.SimplePushConfirm {
			t.Errorf("after a yes: %v, %v", result, settings.SimplePushConfirm)
		}
	}
	// Turning it on protects more, and needs no question.
	w.want(w.ask(w.bridge, "set_setting", `{"key":"review_before_push","value":true}`), agentDone, "")
	if settings.SimplePushConfirm {
		t.Error("it is still off")
	}
	w.want(w.ask(w.bridge, "set_setting", `{"key":"confirm_pull","value":false}`), agentAsking, "")
}

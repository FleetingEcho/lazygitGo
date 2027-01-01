package app

import (
	"fmt"
	"testing"
	"time"
)

// A page may not open behind a dialog, whichever it is, and not be told as shown.
func TestAgentPageWaitsForAnyDialog(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.setWorkspaceTab(sectionBranches)
	w.frame()
	for name, open := range map[string]*bool{
		"a new request": &a.newRequest.open, "a dialog that no list has": &a.cacheRepositories.open,
	} {
		*open = true
		w.until(name, func() bool { return shownModals[a.keyWindow] == 1 })
		answer := w.ask(w.bridge, "show_graph", `{}`)
		w.want(answer, agentQueued, "")
		if a.workspaceTab != sectionBranches {
			t.Fatalf("the page changed behind %s", name)
		}
		// A click on the system's notification leaves the dialog open.
		w.s.agents.accept(answer.Task)
		w.until("the word of when it opens", func() bool { return w.tt.HasText("It opens once you close what is open now.") })
		w.want(w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`","wait_seconds":0}`), agentQueued, "")
		if !*open || a.workspaceTab != sectionBranches {
			t.Fatalf("%s: open %v, section %d", name, *open, a.workspaceTab)
		}
		*open = false
		w.until("the page", func() bool { return a.workspaceTab == sectionGraph })
		w.want(w.follow(answer), agentDone, "")
		if len(shownModals) != 0 && shownModals[a.keyWindow] != 0 {
			t.Errorf("overlays left: %v", shownModals)
		}
		a.setWorkspaceTab(sectionBranches)
		w.frame()
	}
}

// A history that an agent opened is a page: the next takes its place, and the way
// back closes it, or leads to it. One of the user's stays.
func TestAgentHistoryIsAPage(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.setWorkspaceTab(sectionBranches)
	w.frame()
	for _, lines := range []bool{false, true} {
		args := `{"file":"one.txt"}`
		open := &a.fileHistoryOpen
		if lines {
			args, open = `{"file":"one.txt","first_line":1,"last_line":2}`, &a.lineHistory.open
		}
		w.want(w.follow(w.ask(w.bridge, "show_file_history", args)), agentDone, "")
		if !*open {
			t.Fatal("the history did not open")
		}
		w.want(w.follow(w.ask(w.bridge, "show_graph", `{}`)), agentDone, "")
		if *open || a.workspaceTab != sectionGraph {
			t.Fatalf("lines %v: the history covers the next page: %v, section %d", lines, *open, a.workspaceTab)
		}
		w.s.leaveAgentPage()
		w.frame()
		if !*open {
			t.Fatalf("lines %v: the way back does not lead to the history", lines)
		}
		w.s.leaveAgentPage()
		w.frame()
		if *open || a.workspaceTab != sectionBranches {
			t.Fatalf("lines %v: back from the history: %v, section %d", lines, *open, a.workspaceTab)
		}
	}
	a.openFileHistory("one.txt")
	w.frame()
	answer := w.ask(w.bridge, "show_graph", `{}`)
	w.want(answer, agentQueued, "")
	if !a.fileHistoryOpen || a.workspaceTab != sectionBranches {
		t.Error("the user's own history was taken away")
	}
	w.want(w.ask(w.bridge, "cancel_task", `{"task_id":"`+answer.Task+`"}`), agentCanceled, "")
}

// The settings are turned from page to page, but not what the user opened in them.
func TestAgentTurnsTheSettings(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	w.want(w.ask(w.bridge, "show_page", `{"page":"settings_terminal"}`), agentDone, "")
	w.frame()
	w.want(w.ask(w.bridge, "show_page", `{"page":"settings_ai"}`), agentDone, "")
	w.frame()
	a.cacheRepositories.open = true
	w.until("a dialog over them", func() bool { return shownModals[a.keyWindow] == 2 })
	w.want(w.ask(w.bridge, "show_page", `{"page":"settings_terminal"}`), agentQueued, "")
}

// Many calls at once take turns. They are refused only where none ends in time.
func TestAgentCallsTakeTurns(t *testing.T) {
	w := newAgentWindow(t)
	desk := &w.s.agents
	var tasks []*agentTask
	desk.mu.Lock()
	if desk.tasks == nil {
		desk.tasks = map[string]*agentTask{}
	}
	for n := range agentTasksMost {
		task := &agentTask{id: fmt.Sprint(n), caller: w.bridge.caller, cancel: func() {}, status: agentRunning, since: time.Now(), changed: make(chan struct{})}
		desk.tasks[task.id] = task
		tasks = append(tasks, task)
	}
	desk.mu.Unlock()
	w.want(w.ask(w.bridge, "list_repositories", `{}`), agentFailed, "rate_limited")
	time.AfterFunc(300*time.Millisecond, func() { desk.finish(tasks[0], nil, nil) })
	w.want(w.ask(w.bridge, "list_repositories", `{}`), agentDone, "")
}

package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// workingAgent is an agent in a terminal of the window's repository. do is its
// work: it is seen at work before, and at rest after.
func (w *agentWindow) workingAgent(title string, do func(git func(...string))) *agentWork {
	w.t.Helper()
	s, a := w.s, w.s.activeApp()
	entry := agentEntry{key: "1:1", terminals: w.root, path: w.root, pid: 7, title: title, ref: termhost.Ref{Host: "h", ID: "pane7"}, tab: s.activeTab(), open: true,
		run: agents.Running{Kind: agents.Kind{ID: "pi", Name: "Pi"}, PID: 70, Birth: 5}}
	status := &agentStatus{kind: entry.run.Kind, pid: 70, birth: 5, state: agents.Idle}
	s.followAgentWork(entry, status, time.Now())
	work := s.agentWork.live[7]
	if work == nil {
		w.t.Fatal("the agent is not followed")
	}
	status.state = agents.Working
	s.followAgentWork(entry, status, time.Now())
	settled := func() bool {
		select {
		case <-work.queue:
			return true
		default:
			return false
		}
	}
	w.until("the files before are kept", settled)
	traces := a.terminalStore()
	do(func(words ...string) {
		command := exec.Command("git", words...)
		command.Dir = w.root
		command.Env = append(append(os.Environ(), traces.GitNotes()...), termhost.PaneVariable+"=pane7")
		if out, err := command.CombinedOutput(); err != nil {
			w.t.Errorf("git %q: %v: %s", words, err, out)
		}
	})
	status.state = agents.Idle
	s.followAgentWork(entry, status, time.Now())
	w.until("the files after are kept", settled)
	return work
}

func TestWhatAnAgentDidIsShownAndTakenBack(t *testing.T) {
	root := agentRepository(t)
	lines := strings.Repeat("line\n", 20)
	file := filepath.Join(root, "two.txt")
	putAgentFile(t, file, "first\n"+lines+"last\n")
	for _, words := range [][]string{{"config", "core.autocrlf", "false"}, {"add", "."}, {"commit", "-qm", "two"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, words...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	w := newAgentWindowAt(t, root)
	a := w.s.activeApp()
	putAgentFile(t, filepath.Join(root, "mine.txt"), "the user's\n")
	snapshots := filepath.Join(t.TempDir(), "snapshots")
	work := w.workingAgent("Fix the login", func(git func(...string)) {
		putAgentFile(t, filepath.Join(root, "added.txt"), "new\n")
		git("add", "added.txt")
		git("commit", "-qm", "the agent's commit")
		git("status")
		git("init", "-q", "--bare", snapshots)
		git("-c", "core.quotepath=false", "--git-dir", snapshots, "config", "a.b", "c")
		putAgentFile(t, file, "FIRST\n"+lines+"LAST\n")
	})
	if work.Files != 2 || work.Commits != 1 || len(work.Commands) != 4 || agentChangingCommands(work) != 3 {
		t.Fatalf("%+v", work)
	}
	// An agent that did nothing leaves nothing.
	w.workingAgent("Only a question", func(git func(...string)) { git("status") })
	if list := w.s.shownAgentWork(a); len(list) != 1 {
		t.Fatalf("%d are listed", len(list))
	}

	a.openAgentWork("")
	loaded := func() bool { d := &a.agentWorkDialog; return !d.loading && !d.diffLoading && d.diff != nil }
	w.until("the files are listed", func() bool { return loaded() && w.tt.HasText("two.txt") && w.tt.HasText("Fix the login") })
	d := &a.agentWorkDialog
	if len(d.files) != 2 {
		t.Errorf("the agent's files are %+v", d.files)
	}
	for _, one := range d.files {
		if one.Path == "two.txt" {
			a.chooseAgentFile(one)
		}
	}
	w.until("its changes", func() bool { return loaded() && d.file == "two.txt" && len(d.diff.Hunks()) == 2 })
	w.screenshot("agent-work-files")
	d.page = agentWorkCommits
	w.until("the commits", func() bool { return w.tt.HasText("the agent's commit") })
	w.screenshot("agent-work-commits")
	d.page = agentWorkCommands
	w.until("the commands", func() bool {
		return w.tt.HasText(`git commit -qm "the agent's commit"`) && !w.tt.HasText("git status")
	})
	w.screenshot("agent-work-commands")
	d.page = agentWorkFiles

	// One change of two.
	w.frame()
	a.takeBackAgentHunk(0)
	w.until("one change is back", func() bool { return !a.actionBusy && loaded() && len(d.diff.Hunks()) == 1 })
	if now, _ := os.ReadFile(file); !strings.HasPrefix(string(now), "first\n") || !strings.HasSuffix(string(now), "LAST\n") {
		t.Errorf("%q", now)
	}
	// All of it, and back again from the journal.
	w.screenshot("agent-work-one-back")
	w.click("Roll everything back")
	w.until("it asks", func() bool { return a.confirm != nil })
	w.screenshot("agent-work-confirm")
	a.confirm.run()
	a.confirm = nil
	w.until("all is back", func() bool { return !a.actionBusy && !d.loading && len(d.files) == 0 })
	if _, err := os.Stat(filepath.Join(root, "added.txt")); err == nil {
		t.Error("the added file is still there")
	}
	records := a.snapshot.Operations
	w.until("it is in the journal", func() bool {
		records = a.snapshot.Operations
		return len(records) > 1 && records[0].Kind == "take-back"
	})
	if err := a.session.(interface {
		UndoOperation(context.Context, string) error
	}).UndoOperation(t.Context(), records[0].ID); err != nil {
		t.Fatal(err)
	}
	a.beginRefresh()
	w.until("they are listed again", func() bool { return !d.loading && len(d.files) == 2 })

	// It is there after a restart.
	w.s.agentWork = agentWorkDesk{}
	if list := w.s.shownAgentWork(a); len(list) != 1 || list[0].Title != "Fix the login" || len(list[0].Commands) != 4 {
		t.Errorf("%+v", list)
	}
	if mine, _ := os.ReadFile(filepath.Join(root, "mine.txt")); string(mine) != "the user's\n" {
		t.Errorf("the user's file is %q", mine)
	}
}

func TestAgentTroubleSaysWhatToDo(t *testing.T) {
	agent := agents.MCPAgent{Kind: agents.Kind{ID: "pi", Name: "Pi"}, Command: []string{"/gone/lazygitgo", "mcp", "serve"}}
	for name, test := range map[string]struct {
		err           error
		repair, start bool
		said          string
	}{
		"stopped":  {&agentError{Code: "disabled", Message: "x"}, false, true, "MCP is stopped"},
		"window":   {&agentError{Code: "no_foreground_client", Message: "x"}, false, false, "no window"},
		"version":  {&agentError{Code: "version_mismatch", Message: "x"}, true, false, "another version"},
		"slow":     {context.DeadlineExceeded, false, false, "15 seconds"},
		"ended":    {&agentServerEnded{"unknown command"}, true, false, "ended without an answer"},
		"gone":     {&os.PathError{Op: "fork", Path: "x", Err: os.ErrNotExist}, true, false, "/gone/lazygitgo"},
		"its own":  {&agentCannotReach{errors.New("timed out")}, true, false, "Pi could not connect"},
		"anything": {errors.New("odd"), true, false, "does not work"},
	} {
		got := explainAgentTrouble(agent, test.err)
		if got.repair != test.repair || got.start != test.start || !strings.Contains(got.what, test.said) || got.do == "" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// A shell of this process names itself to Git as the app knows it.
func TestGitNotesTheTerminalOfACommand(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.openTerminal()
	w.until("the shell is there", func() bool {
		session := a.activeTerminal()
		return session != nil && session.pane != nil && strings.TrimSpace(session.pane.ScreenText()) != ""
	})
	a.sendToTerminal(a.activeTerminal(), "git branch --show-current\r")
	var commands []agents.GitCommand
	w.until("the command is noted", func() bool {
		commands = append(commands, takeGitCommands(w.s.gitTraceFolder())...)
		return slices.ContainsFunc(commands, func(command agents.GitCommand) bool { return command.Name() == "branch" })
	})
	for _, command := range commands {
		if want := terminalTraceID(agentEntry{tab: w.s.activeTab(), session: a.activeTerminal().id}); command.Name() == "branch" && command.Terminal != want {
			t.Errorf("it ran in %q, not %q", command.Terminal, want)
		}
	}
}

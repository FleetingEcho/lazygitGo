package agents

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestGitNotesTheCommandsOfATerminal(t *testing.T) {
	folder, repository := t.TempDir(), t.TempDir()
	run := func(terminal string, words ...string) {
		command := exec.Command("git", words...)
		command.Dir = repository
		command.Env = append(append(os.Environ(), GitTraceVariables(folder, "LAZYGITGO_PANE_ID", GitTraceOwn)...), terminal)
		_ = command.Run()
	}
	run("LAZYGITGO_PANE_ID=one", "init", "-q")
	run(GitTraceOwn+"=two", "-c", "user.name=a", "-c", "user.email=b", "commit", "-q", "--allow-empty", "-m", "a message")
	run("LAZYGITGO_PANE_ID=one", "rev-parse", "nothing-here")
	run("OTHER=x", "status")
	commands := TakeGitCommands(folder)
	if len(commands) != 3 {
		t.Fatalf("%+v", commands)
	}
	commit := commands[1]
	if commit.Terminal != "two" || commit.Name() != "commit" || commit.Reads() || commit.Code != 0 || commit.Folder == "" || commit.At.IsZero() ||
		commit.Arguments[len(commit.Arguments)-1] != "a message" {
		t.Errorf("%+v", commit)
	}
	if failed := commands[2]; failed.Code == 0 || !failed.Reads() || failed.Terminal != "one" {
		t.Errorf("%+v", failed)
	}
	if left, _ := os.ReadDir(folder); len(left) != 0 {
		t.Errorf("%d notes are left", len(left))
	}
}

func TestGitCommandsThatOnlyRead(t *testing.T) {
	for line, reads := range map[string]bool{
		"status --short": true, "-C /x --no-pager log -3": true, "--version": true, "branch": true, "branch -vv": true, "branch --list x": true,
		"stash list": true, "tag": true, "remote -v": true, "config user.name": true, "config --get user.name": true, "worktree list": true,
		"push --dry-run": true, "symbolic-ref --short HEAD": true, "diff --cached": true,
		"commit -m status": false, "branch new": false, "branch -D old": false, "stash": false, "stash pop": false, "tag v1": false,
		"remote add o u": false, "config user.name me": false, "worktree add ../x": false, "push": false, "checkout -- .": false,
		"reset --hard": false, "-c a.b=log rebase main": false, "symbolic-ref HEAD refs/heads/x": false, "something-else": false,
	} {
		if got := (GitCommand{Arguments: strings.Fields(line)}).Reads(); got != reads {
			t.Errorf("git %s reads: %v", line, got)
		}
	}
}

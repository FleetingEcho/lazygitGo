package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestAgentCheckpointsAreKeptOnceAndPruned(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %q: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-b", "main")
	write(".gitignore", ".env\n")
	write("a.txt", "a\n")
	git("add", ".")
	git("commit", "-m", "first")
	write("a.txt", "changed\n")
	write("new.txt", "new\n")
	write(".env", "SECRET=1\n")
	opened, err := Opener{}.Open(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	session := opened.(AgentSession)
	before := git("status", "--porcelain")
	made, fresh, err := session.CreateAgentCheckpoint(t.Context(), "before a change")
	if err != nil || !fresh || made.Kind != AgentSnapshotKind {
		t.Fatalf("checkpoint: %+v %v %v", made, fresh, err)
	}
	if after := git("status", "--porcelain"); after != before {
		t.Errorf("status changed: %q, was %q", after, before)
	}
	for _, parent := range strings.Fields(git("rev-list", "--parents", "-1", made.Hash)) {
		if files := git("ls-tree", "-r", "--name-only", parent); strings.Contains(files, ".env") {
			t.Errorf("an ignored file is in it: %s", files)
		}
	}
	again, fresh, err := session.CreateAgentCheckpoint(t.Context(), "again")
	if err != nil || fresh || again.ID != made.ID {
		t.Errorf("the same work was kept twice: %+v %v %v", again, fresh, err)
	}
	staged, _ := session.StagedID(t.Context())
	git("add", "a.txt")
	if now, err := session.StagedID(t.Context()); err != nil || now == staged {
		t.Errorf("staging left the id at %s (%v)", now, err)
	}
	user, err := opened.CreateCheckpoint(t.Context(), "mine")
	if err != nil {
		t.Fatal(err)
	}
	for i := range agentSnapshotKeep + 2 {
		write("a.txt", strconv.Itoa(i)+"\n")
		if _, fresh, err := session.CreateAgentCheckpoint(t.Context(), "more"); err != nil || !fresh {
			t.Fatal(fresh, err)
		}
	}
	all, err := opened.(interface {
		WorkSnapshots(context.Context) ([]WorkSnapshot, error)
	}).WorkSnapshots(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	agents, mine := 0, false
	for _, one := range all {
		if one.Kind == AgentSnapshotKind {
			agents++
		}
		mine = mine || one.ID == user.ID
	}
	if agents != agentSnapshotKeep || !mine {
		t.Errorf("%d agent checkpoints are kept, the user's %v", agents, mine)
	}
}

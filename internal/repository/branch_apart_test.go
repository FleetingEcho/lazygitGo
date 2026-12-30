package repository

import (
	"context"
	"os/exec"
	"testing"
)

func TestBranchApart(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, session := newHistoryEditingSession(t)
	s := session.(BranchApartSession)
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	writeHistoryCommit(t, dir, "a", "first", "first")
	git("branch", "-f", "one")
	git("branch", "-f", "two")
	git("checkout", "-q", "one")
	writeHistoryCommit(t, dir, "b", "second", "second")
	writeHistoryCommit(t, dir, "c", "third", "third")
	git("checkout", "-q", "two")
	writeHistoryCommit(t, dir, "d", "fourth", "fourth")
	if ahead, behind, err := s.BranchApart(ctx, "refs/heads/one", "refs/heads/two"); ahead != 2 || behind != 1 || err != nil {
		t.Errorf("one against two: %d, %d, %v; want 2, 1", ahead, behind, err)
	}
	for _, name := range []string{"--all", "one", "refs/heads/none"} {
		if _, _, err := s.BranchApart(ctx, name, "refs/heads/two"); err == nil {
			t.Errorf("%q was compared", name)
		}
	}
}

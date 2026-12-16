package repository

import (
	"context"
	"strings"
	"testing"
)

// A branch's own commits are the ones its base does not have, without the
// merges: main's later commits pulled in by a merge are not the branch's work.
func TestCommitFilterNoMergesAndBaseListOnlyTheBranchsOwnCommits(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	commitFileForTest(t, dir, "base.txt", "base\n", "base work")
	runGit(t, dir, "checkout", "-b", "feature")
	commitFileForTest(t, dir, "f1.txt", "1\n", "feature one")
	runGit(t, dir, "checkout", "main")
	commitFileForTest(t, dir, "m1.txt", "1\n", "main one")
	runGit(t, dir, "checkout", "feature")
	runGit(t, dir, "merge", "--no-ff", "-m", "Merge main into feature", "main")
	commitFileForTest(t, dir, "f2.txt", "2\n", "feature two")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	subjects := func(filter CommitFilter) string {
		t.Helper()
		filter.Limit = 50
		commits, err := session.(*gitSession).SearchCommits(context.Background(), filter)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, commit := range commits {
			names = append(names, commit.Subject)
		}
		return strings.Join(names, "|")
	}
	if got := subjects(CommitFilter{Branch: "feature"}); !strings.Contains(got, "Merge main into feature") || !strings.Contains(got, "main one") {
		t.Fatalf("the plain list should be the messy one: %q", got)
	}
	if got := subjects(CommitFilter{Branch: "feature", NoMerges: true}); strings.Contains(got, "Merge main into feature") || !strings.Contains(got, "main one") {
		t.Fatalf("no merges should only drop the merge: %q", got)
	}
	if got := subjects(CommitFilter{Branch: "feature", Base: "main"}); strings.Contains(got, "main one") || strings.Contains(got, "base work") || !strings.Contains(got, "Merge main into feature") {
		t.Fatalf("a base should drop what main has: %q", got)
	}
	want := "feature two|feature one"
	if got := subjects(CommitFilter{Branch: "feature", Base: "main", NoMerges: true}); got != want {
		t.Fatalf("own commits: %q, want %q", got, want)
	}
	// With no branch named, the checked-out one is meant.
	if got := subjects(CommitFilter{Base: "main", NoMerges: true}); got != want {
		t.Fatalf("own commits of HEAD: %q, want %q", got, want)
	}
}

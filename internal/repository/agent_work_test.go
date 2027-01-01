package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// agentWorked is a repository in which an agent changed a file in two places,
// staged one, committed one, added one, removed one and wrote a binary one.
func agentWorked(t *testing.T) (dir string, session FullSession, before, after AgentWorkPoint, read func(string) string) {
	t.Helper()
	dir, session = recoveryRepository(t)
	runGit(t, dir, "config", "core.autocrlf", "false")
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lines := strings.Repeat("line\n", 20)
	write("two.txt", "first\n"+lines+"last\n")
	write("staged.txt", "old\n")
	write("committed.txt", "old\n")
	write("removed.txt", "was here\n")
	write("picture.bin", "\x00\x01old")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-qm", "before")
	write("mine.txt", "not the agent's\n")
	work := session.(AgentWorkSession)
	var err error
	if before, err = work.KeepAgentWork(t.Context(), "run1", "before"); err != nil {
		t.Fatal(err)
	}
	write("committed.txt", "new\n")
	runGit(t, dir, "commit", "-qm", "the agent's", "committed.txt")
	write("two.txt", "FIRST\n"+lines+"LAST\n")
	write("staged.txt", "new\n")
	write("added.txt", "new\n")
	runGit(t, dir, "add", "staged.txt", "added.txt")
	write("picture.bin", "\x00\x01new")
	if err := os.Remove(filepath.Join(dir, "removed.txt")); err != nil {
		t.Fatal(err)
	}
	if after, err = work.KeepAgentWork(t.Context(), "run1", "after"); err != nil {
		t.Fatal(err)
	}
	return dir, session, before, after, func(name string) string {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return "gone"
		}
		return string(data)
	}
}

func filesOf(t *testing.T, session FullSession, from, to string) []string {
	t.Helper()
	files, err := session.CompareFiles(context.Background(), from, to, DiffOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range files {
		names = append(names, file.Path)
	}
	slices.Sort(names)
	return names
}

func TestAgentWorkIsTakenBackAndUndone(t *testing.T) {
	dir, session, before, after, read := agentWorked(t)
	work := session.(AgentWorkSession)
	all := []string{"added.txt", "committed.txt", "picture.bin", "removed.txt", "staged.txt", "two.txt"}
	if got := filesOf(t, session, before.State, after.State); !slices.Equal(got, all) {
		t.Fatalf("it changed %q", got)
	}
	if before.Head == after.Head || after.Branch == "" {
		t.Errorf("%+v, %+v", before, after)
	}
	left, err := work.TakeBackAgentWork(t.Context(), "run1", AgentTakeBack{Before: before.State, After: after.State, Paths: all, Summary: "Take back"})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"added.txt": "gone", "committed.txt": "old\n", "picture.bin": "\x00\x01old", "removed.txt": "was here\n",
		"staged.txt": "old\n", "mine.txt": "not the agent's\n"} {
		if got := read(name); got != want {
			t.Errorf("%s is %q", name, got)
		}
	}
	if staged := gitOutput(t, dir, "diff", "--cached", "--name-only"); strings.TrimSpace(staged) != "" {
		t.Errorf("still staged: %s", staged)
	}
	if head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); head != after.Head {
		t.Error("the history was changed")
	}
	if got := filesOf(t, session, before.State, left); len(got) != 0 {
		t.Errorf("what remains: %q", got)
	}
	// It is in the journal, and comes back whole.
	records, err := session.Operations(t.Context())
	if err != nil || len(records) == 0 || records[0].Kind != OperationTakeBack {
		t.Fatalf("%+v, %v", records, err)
	}
	if err := session.UndoOperation(t.Context(), records[0].ID); err != nil {
		t.Fatal(err)
	}
	if read("added.txt") != "new\n" || read("removed.txt") != "gone" || read("committed.txt") != "new\n" {
		t.Error("undo did not bring it back")
	}
	review, err := work.ReviewAgentWork(t.Context(), "run1", before.State, after.State, left)
	if err != nil {
		t.Fatal(err)
	}
	if got := filesOf(t, session, before.State, review.Left); !slices.Equal(got, all) || len(review.Later)+len(review.Gone) != 0 {
		t.Errorf("after undo %q remain; %+v", got, review)
	}
	if err := work.ForgetAgentWork(t.Context(), "run1"); err != nil {
		t.Fatal(err)
	}
	if refs := gitOutput(t, dir, "for-each-ref", agentWorkRefPrefix); strings.TrimSpace(refs) != "" {
		t.Errorf("left behind: %s", refs)
	}
}

func TestPartOfAgentWorkIsTakenBack(t *testing.T) {
	dir, session, before, after, read := agentWorked(t)
	work := session.(AgentWorkSession)
	const first = "--- a/two.txt\n+++ b/two.txt\n@@ -1,4 +1,4 @@\n-first\n+FIRST\n line\n line\n line\n"
	part := AgentTakeBack{Before: before.State, After: after.State, Paths: []string{"two.txt"}, Patch: first, Summary: "Take back a change"}
	left, err := work.TakeBackAgentWork(t.Context(), "run1", part)
	if err != nil {
		t.Fatal(err)
	}
	if got := read("two.txt"); !strings.HasPrefix(got, "first\n") || !strings.HasSuffix(got, "LAST\n") {
		t.Errorf("%q", got)
	}
	diff, err := session.CompareFileDiff(t.Context(), before.State, left, CommitFile{Path: "two.txt"}, DiffOptions{})
	if err != nil || strings.Contains(diff.Patch, "FIRST") || !strings.Contains(diff.Patch, "+LAST") {
		t.Errorf("%v\n%s", err, diff.Patch)
	}
	// Later edits are told of, and keep a change under them from being taken.
	edited := strings.Replace(read("two.txt"), "LAST", "mine", 1)
	if err := os.WriteFile(filepath.Join(dir, "two.txt"), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	review, err := work.ReviewAgentWork(t.Context(), "run1", before.State, after.State, left)
	if err != nil || !slices.Equal(review.Later, []string{"two.txt"}) {
		t.Fatalf("%+v, %v", review, err)
	}
	part.After, part.Patch = review.Left, "--- a/two.txt\n+++ b/two.txt\n@@ -19,4 +19,4 @@\n line\n line\n line\n-last\n+LAST\n"
	if _, err := work.TakeBackAgentWork(t.Context(), "run1", part); !errors.Is(err, ErrChangedSinceAgent) {
		t.Errorf("a changed line was taken back: %v", err)
	}
	if read("two.txt") != edited {
		t.Error("a refused change was made")
	}
	// A file that the user undid is not the agent's any more.
	runGit(t, dir, "checkout", "-q", "--", "picture.bin")
	if review, err = work.ReviewAgentWork(t.Context(), "run1", before.State, after.State, review.Left); err != nil || !slices.Equal(review.Gone, []string{"picture.bin"}) {
		t.Errorf("%+v, %v", review, err)
	}
}

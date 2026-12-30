package repository

import (
	"slices"
	"testing"
)

func TestHashScanCountsAcrossWrites(t *testing.T) {
	stopped := 0
	scan := &hashScan{want: []byte("ccc"), at: -1, found: func() { stopped++ }}
	for _, part := range []string{"aa", "a\nbbb", "\nc", "cc", "\nccc\nddd\n"} {
		if n, err := scan.Write([]byte(part)); n != len(part) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", part, n, err)
		}
	}
	if scan.at != 2 || stopped != 1 {
		t.Errorf("found at %d and stopped %d times, want 2 and once", scan.at, stopped)
	}
}

// What it answers has to be the row of the list SearchCommits reads.
func TestCommitPositionIsTheRowInTheList(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	commit := func(message string) { runGit(t, dir, "commit", "-q", "--allow-empty", "-m", message) }
	commit("root")
	runGit(t, dir, "checkout", "-q", "-b", "side")
	commit("side 1")
	commit("side 2")
	runGit(t, dir, "checkout", "-q", "main")
	commit("main 1")
	runGit(t, dir, "merge", "-q", "--no-ff", "-m", "merge", "side")
	runGit(t, dir, "checkout", "-q", "side")
	commit("side 3")
	opened, err := (Opener{}).Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	session := opened.(*gitSession)
	for _, filter := range []CommitFilter{
		{Order: CommitOrderDate}, {Order: CommitOrderTopological}, {Branch: "main"},
		{Order: CommitOrderDate, IncludeInternalRefs: true},
	} {
		listed := filter
		listed.Limit = 50
		commits, err := session.SearchCommits(t.Context(), listed)
		if err != nil || len(commits) < 5 {
			t.Fatalf("%+v: %d commits, %v", filter, len(commits), err)
		}
		for row, commit := range commits {
			if at, err := session.CommitPosition(t.Context(), filter, commit.Hash); at != row || err != nil {
				t.Errorf("%+v: %q is at %d (%v), want %d", filter, commit.Subject, at, err, row)
			}
		}
	}
	all, _ := session.SearchCommits(t.Context(), CommitFilter{Limit: 50})
	absent := all[slices.IndexFunc(all, func(c Commit) bool { return c.Subject == "side 3" })].Hash
	if at, err := session.CommitPosition(t.Context(), CommitFilter{Branch: "main"}, absent); at != -1 || err != nil {
		t.Errorf("a commit the branch does not have is at %d, %v", at, err)
	}
	if _, err := session.CommitPosition(t.Context(), CommitFilter{Query: "side"}, absent); err == nil {
		t.Error("a search was answered")
	}
}

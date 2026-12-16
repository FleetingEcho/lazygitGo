package repository

import (
	"context"
	"strings"
	"testing"
)

func TestPushHookFactsReadsAuthorsCoAuthorsAndTotals(t *testing.T) {
	session, _, _, git, write := pushFixture(t)
	write("a.txt", "a\n")
	git("add", "-A")
	git("commit", "-qm", "feat: add a\n\nBody.\n\nCo-authored-by: Bob Builder <bob@example.com>\nCo-Authored-By: Cy <cy@example.com>")
	write("b.txt", "b\n")
	git("add", "-A")
	git("-c", "user.name=Ada", "-c", "user.email=ada@example.com", "commit", "-qm", "fix: b", "--author=Ada <ada@example.com>")

	facts, err := session.PushHookFacts(context.Background(), PushHookRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if facts.Branch != "main" || facts.Remote != "origin" || facts.Target != "main" || facts.NewBranch {
		t.Fatalf("destination = %+v", facts)
	}
	if facts.Total != 2 || len(facts.Commits) != 2 {
		t.Fatalf("commits = %d of %d", len(facts.Commits), facts.Total)
	}
	if facts.User.Email != "test@example.com" || facts.User.Name != "Test" {
		t.Fatalf("user = %+v", facts.User)
	}
	newest, older := facts.Commits[0], facts.Commits[1]
	if newest.Subject != "fix: b" || newest.Author.Email != "ada@example.com" || len(newest.CoAuthors) != 0 {
		t.Fatalf("newest = %+v", newest)
	}
	if older.Subject != "feat: add a" || len(older.CoAuthors) != 2 ||
		older.CoAuthors[0].Email != "bob@example.com" || older.CoAuthors[0].Name != "Bob Builder" ||
		older.CoAuthors[1].Email != "cy@example.com" {
		t.Fatalf("older = %+v", older)
	}
	if facts.Behind != 0 || facts.Added != "" {
		t.Fatalf("extras were read without being asked: behind=%d added=%q", facts.Behind, facts.Added)
	}
}

func TestPushHookFactsReadsTheAddedLinesAndBehindOnlyOnRequest(t *testing.T) {
	session, _, remote, git, write := pushFixture(t)
	write("src/config.go", "package x\nconst key = \"AKIAABCDEFGHIJKLMNOP\"\n")
	git("add", "-A")
	git("commit", "-qm", "add config")
	// Another clone moves the remote ahead.
	other := t.TempDir()
	runGit(t, other, "clone", "-q", remote, ".")
	runGit(t, other, "-c", "user.email=o@x", "-c", "user.name=O", "commit", "-q", "--allow-empty", "-m", "remote work")
	runGit(t, other, "push", "-q", "origin", "main")
	git("fetch", "-q")

	facts, err := session.PushHookFacts(context.Background(), PushHookRequest{Diff: true, Behind: true})
	if err != nil {
		t.Fatal(err)
	}
	if facts.Behind != 1 {
		t.Fatalf("behind = %d", facts.Behind)
	}
	if !strings.Contains(facts.Added, "+++ b/src/config.go") || !strings.Contains(facts.Added, "AKIAABCDEFGHIJKLMNOP") ||
		strings.Contains(facts.Added, "base") {
		t.Fatalf("added = %q", facts.Added)
	}
}

func TestPushHookFactsCapsTheDiffRead(t *testing.T) {
	session, _, _, git, write := pushFixture(t)
	old := PushHookDiffBytes
	PushHookDiffBytes = 200
	defer func() { PushHookDiffBytes = old }()
	write("big.txt", strings.Repeat("line of text that is long enough\n", 100))
	git("add", "-A")
	git("commit", "-qm", "big")
	facts, err := session.PushHookFacts(context.Background(), PushHookRequest{Diff: true})
	if err != nil {
		t.Fatal(err)
	}
	if !facts.AddedTruncated || len(facts.Added) > 300 {
		t.Fatalf("truncated=%v len=%d", facts.AddedTruncated, len(facts.Added))
	}
}

func TestPushHookFactsLimitsTheCommitsButCountsThemAll(t *testing.T) {
	session, _, _, git, _ := pushFixture(t)
	old := PushHookCommitLimit
	PushHookCommitLimit = 3
	defer func() { PushHookCommitLimit = old }()
	for range 5 {
		git("commit", "-q", "--allow-empty", "-m", "empty")
	}
	facts, err := session.PushHookFacts(context.Background(), PushHookRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(facts.Commits) != 3 || facts.Total != 5 {
		t.Fatalf("read %d, total %d", len(facts.Commits), facts.Total)
	}
}

func TestPushHookFactsForANewBranchAndANamedBranch(t *testing.T) {
	session, _, _, git, _ := pushFixture(t)
	git("switch", "-q", "-c", "topic")
	git("commit", "-q", "--allow-empty", "-m", "on topic")
	git("switch", "-q", "main")
	facts, err := session.PushHookFacts(context.Background(), PushHookRequest{Branch: "topic", Diff: true})
	if err != nil {
		t.Fatal(err)
	}
	if facts.Branch != "topic" || !facts.NewBranch || facts.Total != 1 || facts.Commits[0].Subject != "on topic" {
		t.Fatalf("topic = %+v", facts)
	}
	if _, err := session.PushHookFacts(context.Background(), PushHookRequest{Branch: "nope"}); err == nil {
		t.Fatal("an unknown branch was accepted")
	}
}

func TestPushHookFactsStopsWhenCancelled(t *testing.T) {
	session, _, _, _, _ := pushFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := session.PushHookFacts(ctx, PushHookRequest{}); err == nil {
		t.Fatal("a cancelled read returned")
	}
}

func TestParsePerson(t *testing.T) {
	for in, want := range map[string]string{
		"Bob <b@x.io>":     "Bob <b@x.io>",
		"  <only@x.io>":    "only@x.io",
		"No Email":         "No Email",
		"A <b> C <c@x.io>": "A <b> C <c@x.io>",
	} {
		got, ok := parsePerson(in)
		if !ok || got.String() != want {
			t.Errorf("parsePerson(%q) = %v %v, want %q", in, got, ok, want)
		}
	}
	if _, ok := parsePerson("  "); ok {
		t.Error("blank accepted")
	}
}

package hooks

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func commit(hash, subject, author, email string, co ...Person) Commit {
	return Commit{Hash: hash, Subject: subject, Author: Person{author, email}, Committer: Person{author, email}, CoAuthors: co, Parents: 1}
}

func hook(kind Kind, params map[string]string) Hook {
	h := Template(kind)
	h.ID, h.Enabled, h.Params = string(kind), true, params
	return h
}

func facts(commits ...Commit) Facts {
	return Facts{Branch: "feature", Remote: "origin", Target: "feature", User: Person{"Me", "me@example.com"},
		Commits: commits, Total: len(commits)}
}

func one(t *testing.T, h Hook, f Facts) *Finding {
	t.Helper()
	got := Evaluate(context.Background(), []Hook{h}, f, nil)
	if len(got.Findings) > 1 {
		t.Fatalf("%d findings", len(got.Findings))
	}
	if len(got.Findings) == 0 {
		return nil
	}
	return &got.Findings[0]
}

func TestAuthorsListsEveryAuthorAndCoAuthor(t *testing.T) {
	bob := Person{"Bob", "bob@example.com"}
	f := facts(
		commit("a1", "one", "Me", "me@example.com", bob),
		commit("a2", "two", "Me", "me@example.com"),
		commit("a3", "three", "Ada", "ada@example.com"),
	)
	got := one(t, hook(KindAuthors, nil), f)
	if got == nil || got.Count != 3 || got.Limit != 3 {
		t.Fatalf("finding = %+v", got)
	}
	first := got.Items[0]
	if first.Primary != "Me <me@example.com>" || first.Authored != 2 || first.CoAuthored != 0 {
		t.Fatalf("most prolific = %+v", first)
	}
	var sawBob bool
	for _, it := range got.Items {
		if it.Primary == bob.String() && it.CoAuthored == 1 && it.Authored == 0 {
			sawBob = true
		}
	}
	if !sawBob {
		t.Fatalf("co-author missing: %+v", got.Items)
	}
}

func TestAuthorsForeignOnlyStaysQuietForMyOwnCommits(t *testing.T) {
	h := hook(KindAuthors, map[string]string{ParamForeignOnly: "true"})
	if got := one(t, h, facts(commit("a1", "x", "Me", "me@example.com"))); got != nil {
		t.Fatalf("own commits reported: %+v", got)
	}
	if got := one(t, h, facts(commit("a1", "x", "Me", "me@example.com", Person{"Bob", "b@x"}))); got == nil {
		t.Fatal("a co-author was not reported")
	}
	if got := one(t, h, facts(commit("a1", "x", "Ada", "ada@example.com"))); got == nil {
		t.Fatal("another author was not reported")
	}
	if got := one(t, hook(KindAuthors, nil), facts()); got != nil {
		t.Fatal("nothing to push still reported")
	}
}

func TestIdentityFlagsOtherEmailsExceptAllowed(t *testing.T) {
	f := facts(commit("a1", "mine", "Me", "me@example.com"),
		commit("a2", "other", "Ada", "ada@corp.example"),
		commit("a3", "bot", "CI", "ci@bots.dev"))
	got := one(t, hook(KindIdentity, map[string]string{ParamAllow: "*@bots.dev"}), f)
	if got == nil || got.Count != 1 || !strings.Contains(got.Items[0].Primary, "other") {
		t.Fatalf("finding = %+v", got)
	}
	// A committer under another address counts too.
	c := commit("a4", "rebased", "Me", "me@example.com")
	c.Committer = Person{"Zed", "zed@elsewhere"}
	if got := one(t, hook(KindIdentity, nil), facts(c)); got == nil {
		t.Fatal("committer under another email not flagged")
	}
}

func TestProtectedBranchMatchesTargetAndForce(t *testing.T) {
	f := facts()
	f.Branch, f.Target = "work", "main"
	if got := one(t, hook(KindProtected, nil), f); got == nil || got.Subject != "main" {
		t.Fatalf("push to main not caught: %+v", got)
	}
	f.Target = "release/1.2"
	if got := one(t, hook(KindProtected, nil), f); got == nil {
		t.Fatal("release/* not matched")
	}
	f.Target = "feature"
	if got := one(t, hook(KindProtected, nil), f); got != nil {
		t.Fatal("feature is not protected")
	}
	f.Target, f.Branch = "main", "main"
	forceOnly := hook(KindProtected, map[string]string{ParamForceOnly: "true"})
	if got := one(t, forceOnly, f); got != nil {
		t.Fatal("ordinary push flagged by a force-only hook")
	}
	f.Force = true
	if got := one(t, forceOnly, f); got == nil || !got.Force {
		t.Fatal("force push not flagged")
	}
}

func TestWIPFindsUnfinishedSubjects(t *testing.T) {
	f := facts(commit("a1", "WIP: login", "Me", "m"), commit("a2", "fixup! earlier", "Me", "m"),
		commit("a3", "feat: done", "Me", "m"), commit("a4", "Wipe the cache", "Me", "m"),
		commit("a5", "tidy (do not push)", "Me", "m"))
	got := one(t, hook(KindWIP, nil), f)
	if got == nil || got.Count != 3 {
		t.Fatalf("finding = %+v", got)
	}
}

func TestMessageFormatAndLength(t *testing.T) {
	f := facts(commit("a1", "feat(ui): add a button", "Me", "m"), commit("a2", "added stuff", "Me", "m"),
		commit("a3", "fixup! feat: x", "Me", "m"))
	if got := one(t, hook(KindMessage, nil), f); got == nil || got.Count != 1 {
		t.Fatalf("default format: %+v", got)
	}
	long := facts(commit("a1", strings.Repeat("x", 30), "Me", "m"))
	got := one(t, hook(KindMessage, map[string]string{ParamRegex: ".*", ParamMaxSubject: "20"}), long)
	if got == nil || got.Items[0].Extra == "" {
		t.Fatalf("long subject: %+v", got)
	}
	// A pattern that does not compile finds nothing instead of everything.
	if got := one(t, hook(KindMessage, map[string]string{ParamRegex: "("}), f); got != nil {
		t.Fatalf("broken pattern reported %+v", got)
	}
}

func TestCountBehindAndNewBranch(t *testing.T) {
	f := facts()
	f.Total = 80
	if got := one(t, hook(KindCount, nil), f); got == nil || got.Count != 80 || got.Limit != DefaultMaxCommits {
		t.Fatalf("count: %+v", got)
	}
	f.Total = 50
	if got := one(t, hook(KindCount, nil), f); got != nil {
		t.Fatal("at the limit is fine")
	}
	f.Behind = 3
	if got := one(t, hook(KindBehind, nil), f); got == nil || got.Count != 3 {
		t.Fatalf("behind: %+v", got)
	}
	f.Force = true
	if got := one(t, hook(KindBehind, nil), f); got != nil {
		t.Fatal("a force push is allowed to be behind")
	}
}

func TestSecretsReadsAddedLinesWithoutQuotingThem(t *testing.T) {
	f := facts(commit("a1", "x", "Me", "m"))
	f.Added = "+++ b/config.go\n+key := \"AKIAABCDEFGHIJKLMNOP\"\n+ordinary := 1\n+++ b/deploy.sh\n+token=\"abcdefghijklmnop1234\"\n"
	got := one(t, hook(KindSecrets, nil), f)
	if got == nil || got.Count != 2 {
		t.Fatalf("finding = %+v", got)
	}
	for _, it := range got.Items {
		if strings.Contains(it.Primary+it.Extra, "AKIA") || strings.Contains(it.Primary+it.Extra, "abcdefghijklmnop") {
			t.Fatalf("the secret itself is shown: %+v", it)
		}
	}
	if got.Items[0].Primary != "config.go" || got.Items[0].Extra != "AWS access key" {
		t.Fatalf("first item = %+v", got.Items[0])
	}
	f.Added = "+++ b/x\n+nothing here\n"
	if got := one(t, hook(KindSecrets, nil), f); got != nil {
		t.Fatalf("clean diff reported: %+v", got)
	}
}

func TestCommandExitCodesMapToSeverity(t *testing.T) {
	h := hook(KindCommand, nil)
	h.Command, h.Severity = "check", Block
	run := func(code int, out string, err error) Runner {
		return func(context.Context, Hook, Facts) (string, int, error) { return out, code, err }
	}
	cases := []struct {
		code int
		want Severity
	}{{1, Warn}, {2, Block}, {7, Block}}
	for _, c := range cases {
		got := Evaluate(context.Background(), []Hook{h}, facts(), run(c.code, "bad thing\n", nil))
		if len(got.Findings) != 1 || got.Findings[0].Severity != c.want || got.Findings[0].Items[0].Primary != "bad thing" {
			t.Fatalf("exit %d: %+v", c.code, got)
		}
	}
	if got := Evaluate(context.Background(), []Hook{h}, facts(), run(0, "fine", nil)); len(got.Findings) != 0 || got.Ran != 1 {
		t.Fatalf("exit 0: %+v", got)
	}
	got := Evaluate(context.Background(), []Hook{h}, facts(), run(0, "", errors.New("timed out")))
	if len(got.Failures) != 1 || got.Worst() != "" {
		t.Fatalf("a command that could not run must not block: %+v", got)
	}
}

func TestScopeAndEnabled(t *testing.T) {
	h := hook(KindCount, nil)
	h.Branches = []string{"release/*"}
	h.Remotes = []string{"origin"}
	if !h.Applies("release/1", "release/1", "origin") || h.Applies("feature", "feature", "origin") ||
		h.Applies("release/1", "release/1", "fork") {
		t.Fatal("scope not honoured")
	}
	h.Enabled = false
	if h.Applies("release/1", "release/1", "origin") {
		t.Fatal("a disabled hook applies")
	}
	if len(Active([]Hook{hook(KindCount, nil), h}, "x")) != 1 {
		t.Fatal("Active did not drop the disabled hook")
	}
}

func TestEvaluateStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got := Evaluate(ctx, []Hook{hook(KindAuthors, nil)}, facts(commit("a", "x", "Me", "m")), nil)
	if got.Ran != 0 {
		t.Fatalf("ran %d hooks after cancel", got.Ran)
	}
}

func TestNeedsOnlyWhatEnabledHooksAsk(t *testing.T) {
	if n := NeedsOf([]Hook{hook(KindAuthors, nil)}); n.Diff || n.Behind {
		t.Fatalf("authors needs nothing extra: %+v", n)
	}
	if n := NeedsOf([]Hook{hook(KindSecrets, nil), hook(KindBehind, nil)}); !n.Diff || !n.Behind {
		t.Fatalf("needs = %+v", n)
	}
}

func TestGlob(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{{"main", "main", true}, {"main", "mainline", false}, {"release/*", "release/1.2/x", true},
		{"*", "", true}, {"a?c", "abc", true}, {"a?c", "ac", false}, {"*@x.dev", "me@x.dev", true}, {"*@x.dev", "me@x.com", false}} {
		if got := Glob(c.pattern, c.name); got != c.want {
			t.Errorf("Glob(%q, %q) = %v", c.pattern, c.name, got)
		}
	}
}

func TestDefaultsAndNormalize(t *testing.T) {
	defaults := Defaults()
	on := 0
	for _, h := range defaults {
		if h.Enabled {
			on++
			if h.Kind != KindAuthors {
				t.Fatalf("%s is on by default", h.Kind)
			}
		}
	}
	if on != 1 || len(defaults) != len(Kinds)-1 {
		t.Fatalf("defaults: %d on of %d", on, len(defaults))
	}
	if Normalize(nil) != nil {
		t.Fatal("nil must stay nil: it means the defaults")
	}
	if got := Normalize([]Hook{}); got == nil || len(got) != 0 {
		t.Fatal("an emptied list must stay empty, not become the defaults")
	}
	got := Normalize([]Hook{
		{Kind: "bogus", Name: "x"},
		{Kind: KindCommand, Name: " ", Command: " run ", Timeout: 9999, Enabled: true},
		{ID: "dup", Kind: KindCount, Severity: "loud"},
		{ID: "dup", Kind: KindBehind},
	})
	if len(got) != 3 {
		t.Fatalf("normalized %d hooks", len(got))
	}
	if got[0].Name == "" || got[0].Command != "run" || got[0].Timeout != MaxCommandTime || got[0].Severity != Warn {
		t.Fatalf("command hook = %+v", got[0])
	}
	if got[1].Severity != Warn || got[2].ID == "dup" || got[0].ID == got[1].ID || got[0].ID == got[2].ID {
		t.Fatalf("ids/severity: %+v", got)
	}
}

func TestUniqueName(t *testing.T) {
	list := []Hook{{Name: "Check"}, {Name: "Check 2"}}
	if got := UniqueName(list, "check", -1); got != "check 3" {
		t.Fatalf("got %q", got)
	}
	if got := UniqueName(list, "Check", 0); got != "Check" {
		t.Fatalf("editing keeps its own name, got %q", got)
	}
}

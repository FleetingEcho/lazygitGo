package hooks

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func run(t *testing.T, h Hook, f Facts) Result {
	t.Helper()
	h.Enabled = true
	if err := Validate(h); err != nil {
		t.Fatalf("validate: %v", err)
	}
	return Evaluate(context.Background(), []Hook{h}, f, nil)
}

func commits(subjects ...string) []Commit {
	var out []Commit
	for i, s := range subjects {
		out = append(out, Commit{Hash: strings.Repeat(string(rune('a'+i)), 10), Subject: s, Author: Person{"Me", "me@x.com"}, Committer: Person{"Me", "me@x.com"}})
	}
	return out
}

func TestEveryPresetExpandsIntoValidRules(t *testing.T) {
	for _, kind := range Kinds {
		h := Template(kind)
		if len(h.Rules) == 0 {
			t.Errorf("%s has no rules", kind)
			continue
		}
		if err := Validate(h); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

func TestWIPRulesFindUnfinishedSubjects(t *testing.T) {
	r := run(t, Template(KindWIP), Facts{Commits: commits("feat: ok", "WIP: half", "fixup! x", "wipe the disk")})
	if len(r.Findings) != 1 || r.Findings[0].Count != 2 {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestMessageRuleAcceptsFormatAndFlagsTheRest(t *testing.T) {
	r := run(t, Template(KindMessage), Facts{Commits: commits("feat: add", "random words", "fixup! x")})
	if len(r.Findings) != 1 || r.Findings[0].Count != 1 || r.Findings[0].Items[0].Primary == "" {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestSecretsRuleReadsAddedLines(t *testing.T) {
	added := "+++ b/a.go\n+key := \"AKIAABCDEFGHIJKLMNOP\"\n+nothing\n+++ b/b.go\n+x := 1\n"
	r := run(t, Template(KindSecrets), Facts{Added: added})
	if len(r.Findings) != 1 || r.Findings[0].Rule != "AWS access key" || r.Findings[0].Items[0].Primary != "a.go" {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestFilesRuleSeesDeletionsAndFolders(t *testing.T) {
	h := Template(KindFiles)
	h.Rules[0].Glob = []string{".env", "legacy/*"}
	r := run(t, h, Facts{Paths: []string{"src/a.go", "deploy/.env", "legacy/old/x.go"}})
	if len(r.Findings) != 1 || r.Findings[0].Count != 2 {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestExpressionRuleSeesTheFacts(t *testing.T) {
	h := Hook{Name: "x", Severity: Warn, Rules: []Rule{{Message: "big", Expr: "total > 2 && branch == 'main' && !force"}}}
	if r := run(t, h, Facts{Branch: "main", Total: 3}); len(r.Findings) != 1 {
		t.Fatalf("findings = %+v", r.Findings)
	}
	if r := run(t, h, Facts{Branch: "dev", Total: 3}); len(r.Findings) != 0 {
		t.Fatalf("findings = %+v", r.Findings)
	}
	bad := Hook{Name: "x", Rules: []Rule{{Expr: "totl > 2"}}}
	if err := Validate(bad); err == nil {
		t.Fatal("a misspelt name was accepted")
	}
}

func TestPerCommitExpression(t *testing.T) {
	h := Hook{Name: "x", Severity: Warn, Rules: []Rule{{Targets: []string{TargetCommits}, Expr: "len(commit.coAuthors) > 0"}}}
	cs := commits("a", "b")
	cs[1].CoAuthors = []Person{{"Bob", "bob@x.com"}}
	r := run(t, h, Facts{Commits: cs})
	if len(r.Findings) != 1 || r.Findings[0].Count != 1 {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestStagesSelectHooks(t *testing.T) {
	push := Template(KindWIP)
	push.Events = []Event{EventPrePush}
	commit := Template(KindWIP)
	commit.Events = []Event{EventPreCommit}
	both := Template(KindWIP)
	list := Normalize([]Hook{push, commit, both})
	if n := len(ActiveAt(EventPreCommit, list, "main")); n != 2 {
		t.Fatalf("commit hooks = %d", n)
	}
	if n := len(Active(list, "main")); n != 2 {
		t.Fatalf("push hooks = %d", n)
	}
}

func TestLegacyHooksAreExpandedIntoRules(t *testing.T) {
	var list []Hook
	text := `[{"id":"x","name":"Small","kind":"commit-count","event":"pre-push","enabled":true,"severity":"warn","params":{"max":"3"}},
	  {"id":"y","name":"Mine","kind":"command","enabled":true,"severity":"block","command":"./c.sh","timeout":10},
	  {"id":"z","name":"Odd","kind":"nonsense","enabled":true}]`
	if err := json.Unmarshal([]byte(text), &list); err != nil {
		t.Fatal(err)
	}
	list = Normalize(list)
	if len(list) != 2 || list[0].Kind != "" || list[0].Rules[0].Expr != "total > 3" || list[1].Rules[0].Command != "./c.sh" || list[1].Rules[0].Timeout != 10 {
		t.Fatalf("list = %+v", list)
	}
}

func TestDefaultsAndNormalize(t *testing.T) {
	defaults := Defaults()
	on := 0
	for _, h := range defaults {
		if h.Enabled {
			on++
		}
		if err := Validate(h); err != nil {
			t.Fatalf("%s: %v", h.Name, err)
		}
	}
	if on != 1 || len(defaults) < len(Kinds)-1 {
		t.Fatalf("defaults: %d on of %d", on, len(defaults))
	}
	if Normalize(nil) != nil {
		t.Fatal("nil must stay nil: it means the defaults")
	}
	if got := Normalize([]Hook{}); got == nil || len(got) != 0 {
		t.Fatalf("an emptied list must stay empty: %v", got)
	}
}

func TestPromptExamplesAreValidHooks(t *testing.T) {
	prompt := Prompt()
	start := strings.Index(prompt, "Examples:\n") + len("Examples:\n")
	end := strings.Index(prompt, "\n\nWhat I want")
	var list []Hook
	if err := json.Unmarshal([]byte(prompt[start:end]), &list); err != nil {
		t.Fatal(err)
	}
	for _, h := range Normalize(list) {
		if err := Validate(h); err != nil {
			t.Errorf("%s: %v", h.Name, err)
		}
	}
	if len(Normalize(list)) != len(list) {
		t.Fatal("an example was dropped")
	}
}

func TestGlobAndLists(t *testing.T) {
	if !Glob("release/*", "release/1.0/x") || Glob("main", "mainline") || !MatchAnyFold([]string{"*@X.com"}, "a@x.COM") {
		t.Fatal("glob")
	}
	if got := List("a, b;c\n d"); len(got) != 4 {
		t.Fatalf("list = %v", got)
	}
}

func TestFileSizeRuleUsesTheSizesOfFiles(t *testing.T) {
	h := Template(KindBigFiles)
	f := Facts{Paths: []string{"a.bin", "b.txt", "gone.bin"}, Sizes: map[string]int64{"a.bin": 6 << 20, "b.txt": 10}}
	r := run(t, h, f)
	if len(r.Findings) != 1 || r.Findings[0].Count != 1 || r.Findings[0].Items[0].Extra != "6.0 MB" {
		t.Fatalf("findings = %+v", r.Findings)
	}
	if n := NeedsOf([]Hook{h}); !n.Sizes || !n.Paths {
		t.Fatalf("needs = %+v", n)
	}
	if n := NeedsOf([]Hook{Template(KindFiles)}); n.Sizes {
		t.Fatal("a glob rule asked for sizes")
	}
}

package flit

import (
	"strings"
	"testing"
)

func TestWorkspaceSearchReplacementLiteralPreserveCaseAndMultipleMatches(t *testing.T) {
	content := "Needle needle NEEDLE\r\nΣ ς\n"
	options := Options{Query: "needle"}
	plan, err := PlanReplacement(content, options, "other $1", true)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := plan.Text, "Other $1 other $1 OTHER $1\r\nΣ ς\n"; got != want {
		t.Fatalf("literal replacement = %q, want %q", got, want)
	}
	if plan.Count != 3 || len(plan.Edits) != 3 {
		t.Fatalf("literal replacements = %d edits = %d, want 3", plan.Count, len(plan.Edits))
	}

	plan, err = PlanReplacement(content, Options{Query: "σ"}, "δelta", true)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := plan.Text, "Needle needle NEEDLE\r\nΔELTA δelta\n"; got != want {
		t.Fatalf("Unicode preserved-case replacement = %q, want %q", got, want)
	}
}

func TestWorkspaceSearchReplacementRegexCapturesWholeWordAndZeroWidth(t *testing.T) {
	plan, err := PlanReplacement(
		"cat écat category cat\n",
		Options{Query: `cat`, RegularExpr: true, WholeWord: true, CaseSensitive: true},
		"dog", false,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := plan.Text, "dog écat category dog\n"; got != want {
		t.Fatalf("whole-word replacement = %q, want %q", got, want)
	}

	plan, err = PlanReplacement(
		"Alpha beta\n",
		Options{Query: `(?P<first>[A-Z])([a-z]+)`, RegularExpr: true, CaseSensitive: true},
		"${first}${2}-$1", false,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := plan.Text, "Alpha-A beta\n"; got != want {
		t.Fatalf("named/numbered capture replacement = %q, want %q", got, want)
	}

	plan, err = PlanReplacement("ab\n", Options{Query: "$", RegularExpr: true, CaseSensitive: true}, "X", false)
	if err != nil || plan.Text != "abX\n" || plan.Count != 1 {
		t.Fatalf("zero-width end replacement = %q, count %d, err %v", plan.Text, plan.Count, err)
	}
	plan, err = PlanReplacement("ab\n", Options{Query: "x*", RegularExpr: true, CaseSensitive: true}, "-", false)
	if err != nil || plan.Text != "-a-b-\n" || plan.Count != 3 {
		t.Fatalf("zero-width repetition replacement = %q, count %d, err %v; want every non-overlapping match", plan.Text, plan.Count, err)
	}
}

func TestWorkspaceSearchReplacementIsNotLimitedByVisibleResults(t *testing.T) {
	content := strings.Repeat("needle needle ", 600)
	plan, err := PlanReplacement(content, Options{Query: "needle", CaseSensitive: true}, "x", false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Count != 1200 || len(plan.Edits) != 1200 {
		t.Fatalf("bulk replacement count = %d, edits = %d; want 1200", plan.Count, len(plan.Edits))
	}
	if got := strings.Count(plan.Text, "x"); got != 1200 {
		t.Fatalf("replacement text contains %d replacements, want 1200", got)
	}
	if strings.Contains(plan.Text, "needle") {
		t.Fatal("lazy result limit left matches unreplaced")
	}
}

func TestWorkspaceSearchReplacementRejectsInvalidRegexBeforeEditing(t *testing.T) {
	if _, err := PlanReplacement("content", Options{Query: "(", RegularExpr: true}, "x", false); err == nil {
		t.Fatal("invalid regular expression produced a replacement plan")
	}
}

func TestWorkspaceSearchWholeWordAlternatives(t *testing.T) {
	o := Options{Query: "(foo|foobar)", RegularExpr: true, WholeWord: true}
	plan, err := PlanReplacement("foobar foo foobarx", o, "[$1]", false)
	if err != nil || plan.Text != "[foobar] [foo] foobarx" {
		t.Fatalf("%q %v", plan.Text, err)
	}
}

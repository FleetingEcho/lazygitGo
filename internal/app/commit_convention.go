package app

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// commitSummaryLimit is the length past which a summary line gets cut off by
// most Git hosts and log views.
const commitSummaryLimit = 72

// commitType is one Conventional Commits type the commit form offers as a
// one-click prefix.
type commitType struct {
	Name string
	Hint string
}

// commitTypes lists the types in the order the chips show them.
var commitTypes = []commitType{
	{"feat", "Add, adjust or remove a feature"},
	{"fix", "Fix a bug"},
	{"refactor", "Restructure code without changing behaviour"},
	{"perf", "Improve performance"},
	{"style", "Formatting only, no change in meaning"},
	{"test", "Add or correct tests"},
	{"build", "Build tooling, CI or dependencies"},
	{"ci", "CI configuration and pipelines"},
	{"docs", "Documentation only"},
	{"chore", "Miscellaneous upkeep"},
	{"revert", "Revert an earlier commit"},
}

// commitPrefixPattern matches the "type(scope)!: " lead of a summary.
var commitPrefixPattern = regexp.MustCompile(`^(\w+)(\([^()]*\))?(!)?:\s*`)

// summaryCommitType names the known type a summary starts with, or "".
func summaryCommitType(summary string) string {
	m := commitPrefixPattern.FindStringSubmatch(summary)
	if m == nil {
		return ""
	}
	for _, t := range commitTypes {
		if t.Name == m[1] {
			return t.Name
		}
	}
	return ""
}

// withCommitType sets the type prefix of a summary. A prefix of another known
// type is replaced and keeps its scope and breaking mark; choosing the type
// the summary already has takes the prefix off again.
func withCommitType(summary, name string) string {
	if m := commitPrefixPattern.FindStringSubmatch(summary); m != nil && summaryCommitType(summary) != "" {
		rest := summary[len(m[0]):]
		if m[1] == name {
			return rest
		}
		return name + m[2] + m[3] + ": " + rest
	}
	return name + ": " + summary
}

// summaryLength counts the characters of the summary line.
func summaryLength(summary string) int {
	return utf8.RuneCountInString(strings.TrimSpace(summary))
}

// commitTypeChips is the row of type prefixes above the summary field.
func (a *app) commitTypeChips() {
	// uiport: stub. Original: git show a64f6cf:internal/app/commit_convention.go
}

// commitSummaryCounter shows the summary length against the usual limit, and
// says what the summary and the description are for.
func (a *app) commitSummaryCounter() {
	// uiport: stub. Original: git show a64f6cf:internal/app/commit_convention.go
}

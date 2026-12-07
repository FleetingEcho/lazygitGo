package app

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/legacy/ui"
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
func (a *app) commitTypeChips(c *ui.Context) {
	current := summaryCommitType(a.commitSummary)
	ui.Row(c).Gap(6).Wrap().Children(func() {
		for _, t := range commitTypes {
			c.Key("commit-type:" + t.Name)
			chip := settingsChoiceChip(c, t.Name, tr(t.Hint), current == t.Name)
			chip.Children(func() { ui.Text(c, t.Name).SingleLine() })
			chip.OnClick(func() { a.commitSummary = withCommitType(a.commitSummary, t.Name) })
		}
	})
}

// commitSummaryCounter shows the summary length against the usual limit, and
// says what the summary and the description are for.
func (a *app) commitSummaryCounter(c *ui.Context) {
	theme := c.Theme()
	n := summaryLength(a.commitSummary)
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		if a.summaryMissesPattern() {
			ui.Text(c, tr("Doesn't match your commit format")).
				TextColor(theme.Warning).FontSize(theme.FontSize - 1)
		} else {
			ui.Text(c, tr("Summary says what changed; the description says why.")).
				TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
		}
		ui.Spacer(c).Grow(1)
		flatIconButton(c, "Commit format check", tr("Check summaries against this repository's own pattern"), filterIcon, 13, 4, false, a.openCommitPattern)
		counter := ui.Textf(c, "%d/%d", n, commitSummaryLimit).FontSize(theme.FontSize - 1).TextColor(theme.TextMuted)
		if n > commitSummaryLimit {
			counter.TextColor(theme.Danger).Bold()
		}
		counter.Tooltip(tr("Summaries over 72 characters get cut off in most Git tools"))
	})
}

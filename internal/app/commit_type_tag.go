package app

import (
	"regexp"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// commitTypeTag is how a commit list shows one Conventional Commits type: a
// word, in a color of its own for dark and for light themes.
type commitTypeTag struct {
	label       string
	dark, light s.Color
}

// commitTypeTags has every type the commit form offers.
var commitTypeTags = map[string]commitTypeTag{
	"feat":     {"Feature", s.Hex("#8fe3dc"), s.Hex("#0f766e")},
	"fix":      {"Fix", s.Hex("#f0959c"), s.Hex("#b42332")},
	"refactor": {"Refactor", s.Hex("#8ab8ff"), s.Hex("#1f5fbf")},
	"perf":     {"Performance", s.Hex("#c4b5fd"), s.Hex("#6d3fc4")},
	"style":    {"Style", s.Hex("#f5a3d0"), s.Hex("#ad2f78")},
	"test":     {"Test", s.Hex("#f5c518"), s.Hex("#8a6100")},
	"build":    {"Build", s.Hex("#f7a96b"), s.Hex("#a34e0b")},
	"ci":       {"CI", s.Hex("#9fb4d8"), s.Hex("#47608c")},
	"docs":     {"Docs", s.Hex("#9fdb8b"), s.Hex("#3f7a1f")},
	"chore":    {"Chore", s.Hex("#aeb6c2"), s.Hex("#5b6470")},
	"revert":   {"Revert", s.Hex("#e0a08a"), s.Hex("#8f4226")},
}

// commitTypeAliases are other spellings people write for the types.
var commitTypeAliases = map[string]string{
	"feature": "feat", "bugfix": "fix", "hotfix": "fix", "tests": "test", "doc": "docs", "performance": "perf",
}

// taggedSubjectPattern is a "type(scope)!: words" subject. A second colon or a
// slash after the first makes it code or an address, as in test::run.
var taggedSubjectPattern = regexp.MustCompile(`^(\w+)(?:\(([^()]+)\))?(!)?[:：]\s*([^:/\s].*)$`)

// splitTaggedSubject takes the type off a subject. rest keeps the scope, so
// the tag stands for the type alone and nothing written is lost.
func splitTaggedSubject(subject string) (tag commitTypeTag, breaking bool, rest string, ok bool) {
	m := taggedSubjectPattern.FindStringSubmatch(subject)
	if m == nil {
		return tag, false, subject, false
	}
	name := strings.ToLower(m[1])
	if alias := commitTypeAliases[name]; alias != "" {
		name = alias
	}
	if tag, ok = commitTypeTags[name]; !ok {
		return tag, false, subject, false
	}
	rest = m[4]
	if m[2] != "" {
		rest = m[2] + ": " + rest
	}
	return tag, m[3] != "", rest, true
}

// commitRowsFace is what the rows of a commit list are made for; the list is
// made again when it changes, since each row is made once.
type commitRowsFace struct{ compact, plainSubjects bool }

func (a *app) graphRowsFace() commitRowsFace {
	return commitRowsFace{a.settings.GraphRowsCompact, a.settings.HideCommitTypeTags}
}

func (a *app) historyRowsFace() commitRowsFace {
	return commitRowsFace{a.settings.HistoryRowsCompact, a.settings.HideCommitTypeTags}
}

// commitSubjectText is a listed commit's subject, tagged.
func (a *app) commitSubjectText(commit repository.Commit, row ui.ListRow, style ...s.Attr) {
	a.taggedSubject(commitSubject(commit), row.Selected, smallText(2), nil).Style(style...)
}

// taggedSubject draws a commit's subject, its type as a tag of tagSize unless
// Settings leaves subjects as written. selected is nil off a list; text styles
// the words.
func (a *app) taggedSubject(subject string, selected func() bool, tagSize s.Attr, text []s.Attr) ui.Element {
	tag, breaking, rest, ok := splitTaggedSubject(subject)
	if !ok || a.settings.HideCommitTypeTags {
		return ui.Text(subject).Style(s.SingleLine(true), s.MinWidth(0)).Style(text...).Tooltip(subject)
	}
	return ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
		commitTypePill(tag, breaking, selected, tagSize)
		ui.Text(rest).Style(s.SingleLine(true), s.MinWidth(0)).Style(text...).Tooltip(subject)
	})
}

// commitTypePill draws the tag. On the chosen row's accent fill it takes the
// row's own text color; a breaking change ends in "!".
func commitTypePill(tag commitTypeTag, breaking bool, selected func() bool, size s.Attr) {
	color := func(t *ui.Theme) s.Color {
		switch {
		case selected != nil && selected():
			return t.AccentText
		case t.Dark:
			return tag.dark
		}
		return tag.light
	}
	text := tr(tag.label)
	if breaking {
		text += " !"
	}
	pill := ui.Row().Style(s.Align(s.Center), s.Padding(0, 7), s.NoShrink(true), cornerRadius(9), restyled(func(t *ui.Theme) s.Attr {
		c := color(t)
		return s.Of(s.Background(c.Alpha(0.18)), s.BorderWidth(1), s.BorderColor(c.Alpha(0.45)))
	}))
	if breaking {
		pill.Tooltip(tr("Breaking change"))
	}
	pill.Children(func() {
		ui.Text(text).Style(s.FontWeight(s.Bold), s.SingleLine(true), size,
			restyled(func(t *ui.Theme) s.Attr { return s.TextColor(color(t)) }))
	})
}

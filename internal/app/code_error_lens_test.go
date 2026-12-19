package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestErrorLensLinesKeepsTheWorstMessageAndCountsTheRest(t *testing.T) {
	diagnostics := []editor.Diagnostic{
		{Start: 12, Severity: editor.SeverityWarning, Message: "declared and not used"},
		{Start: 15, Severity: editor.SeverityError, Message: "undefined: foo\nsecond line"},
		{Start: 2, Severity: editor.SeverityHint, Message: "a hint"},
		{Start: 40, Severity: editor.SeverityWarning, Message: "   "},
	}
	lineOf := func(offset int) int { return offset / 10 }

	lines := errorLensLines(diagnostics, lineOf, 1<<editor.SeverityError|1<<editor.SeverityWarning)
	if len(lines) != 1 {
		t.Fatalf("lines = %+v, want one: the hint and the blank message are hidden", lines)
	}
	if got := lines[0]; got.line != 1 || got.severity != editor.SeverityError || got.message != "undefined: foo" || got.more != 1 {
		t.Fatalf("line = %+v, want the error on line 1 with one more", got)
	}

	withHints := errorLensLines(diagnostics, lineOf, 0b1111)
	if len(withHints) != 2 || withHints[0].line != 0 {
		t.Fatalf("lines with hints = %+v, want lines 0 and 1 in order", withHints)
	}
}

func TestErrorLensMessageIsCut(t *testing.T) {
	got := errorLensMessage(strings.Repeat("x", errorLensMaxMessage+30))
	if runes := []rune(got); len(runes) != errorLensMaxMessage+1 || runes[len(runes)-1] != '…' {
		t.Fatalf("message length = %d, want it cut with an ellipsis", len(runes))
	}
}

func TestErrorLensSeveritiesDefaultToErrorsAndWarnings(t *testing.T) {
	if !errorLensHas(nil, "error") || !errorLensHas(nil, "warning") || errorLensHas(nil, "info") || errorLensHas(nil, "hint") {
		t.Fatal("unset severities should mean errors and warnings")
	}
	chosen := errorLensToggle(nil, "hint", true)
	if got := strings.Join(chosen, ","); got != "error,warning,hint" {
		t.Fatalf("after turning hints on = %q", got)
	}
	chosen = errorLensToggle(chosen, "error", false)
	chosen = errorLensToggle(chosen, "warning", false)
	chosen = errorLensToggle(chosen, "hint", false)
	if chosen == nil || len(chosen) != 0 {
		t.Fatalf("all off = %#v, want an empty, non-nil list so it is not read as the default", chosen)
	}
}

func TestErrorLensTooltipListsTheWorstFirstAndCapsTheRest(t *testing.T) {
	diagnostics := []editor.Diagnostic{{Start: 1, Severity: editor.SeverityWarning, Message: "w"}, {Start: 2, Severity: editor.SeverityError, Message: "e"}}
	lines := errorLensLines(diagnostics, func(int) int { return 0 }, 0b1111)
	if got := errorLensTooltip(lines[0].all); got != "error: e\nwarning: w" {
		t.Fatalf("tooltip = %q", got)
	}
	many := make([]errorLensTip, 8)
	if got := errorLensTooltip(many); !strings.HasSuffix(got, "…and 2 more") || strings.Count(got, "\n") != 6 {
		t.Fatalf("tooltip = %q, want six lines then a count", got)
	}
}

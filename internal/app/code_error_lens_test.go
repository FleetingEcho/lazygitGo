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

	lines := errorLensLines(diagnostics, lineOf, editor.SeverityWarning)
	if len(lines) != 1 {
		t.Fatalf("lines = %+v, want one: the hint and the blank message are hidden", lines)
	}
	if got := lines[0]; got.line != 1 || got.severity != editor.SeverityError || got.message != "undefined: foo" || got.more != 1 {
		t.Fatalf("line = %+v, want the error on line 1 with one more", got)
	}

	withHints := errorLensLines(diagnostics, lineOf, editor.SeverityHint)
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

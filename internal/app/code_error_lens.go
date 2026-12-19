package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/editor"
)

// errorLensLine is what Error Lens shows for one line: the message of its most
// severe diagnostic, and how many more the line has.
type errorLensLine struct {
	line     int
	severity editor.Severity
	message  string
	more     int
}

// errorLensMaxMessage keeps a long message from pushing the code away; the
// whole message stays in the hover card.
const errorLensMaxMessage = 120

// errorLensLines groups diagnostics by the line they start on. Severities
// above the lowest one wanted are left out, so hints can stay hidden while
// errors show.
func errorLensLines(diagnostics []editor.Diagnostic, lineOf func(offset int) int, worst editor.Severity) []errorLensLine {
	byLine := map[int]*errorLensLine{}
	var order []int
	for _, d := range diagnostics {
		if d.Severity > worst || strings.TrimSpace(d.Message) == "" {
			continue
		}
		line := lineOf(d.Start)
		shown, ok := byLine[line]
		if !ok {
			byLine[line] = &errorLensLine{line: line, severity: d.Severity, message: errorLensMessage(d.Message)}
			order = append(order, line)
			continue
		}
		shown.more++
		if d.Severity < shown.severity {
			shown.severity, shown.message = d.Severity, errorLensMessage(d.Message)
		}
	}
	slices.Sort(order)
	out := make([]errorLensLine, 0, len(order))
	for _, line := range order {
		out = append(out, *byLine[line])
	}
	return out
}

// errorLensMessage is the first line of a message, cut to a readable length.
func errorLensMessage(message string) string {
	message = strings.TrimSpace(message)
	if i := strings.IndexByte(message, '\n'); i >= 0 {
		message = strings.TrimSpace(message[:i])
	}
	if runes := []rune(message); len(runes) > errorLensMaxMessage {
		message = string(runes[:errorLensMaxMessage]) + "…"
	}
	return message
}

func errorLensColor(severity editor.Severity) style.Color {
	switch severity {
	case editor.SeverityError:
		return style.Palette.Danger
	case editor.SeverityWarning:
		return style.Palette.Warning
	default:
		return style.Palette.TextMuted
	}
}

// errorLensWorst is the least severe diagnostic the settings ask to see, and
// whether Error Lens is on at all.
func (a *app) errorLensWorst() (editor.Severity, bool) {
	switch {
	case !a.settings.EditorErrorLens:
		return 0, false
	case a.settings.EditorErrorLensHints:
		return editor.SeverityHint, true
	default:
		return editor.SeverityWarning, true
	}
}

// syncErrorLens tints the lines that have diagnostics and ends each with its
// message, as the Error Lens extension does. It does nothing while neither the
// text, the diagnostics nor the settings have changed.
func (a *app) syncErrorLens(document *codeDocument) {
	if document == nil || document.state == nil || document.state.Buffer == nil {
		return
	}
	worst, on := a.errorLensWorst()
	var diagnostics []editor.Diagnostic
	if on {
		diagnostics = document.state.Diagnostics()
	}
	version := document.state.Buffer.Version()
	if document.lensVersion == version && document.lensOn == on && document.lensWorst == worst &&
		slices.Equal(document.lensSource, diagnostics) {
		return
	}
	document.lensVersion, document.lensOn, document.lensWorst, document.lensSource = version, on, worst, diagnostics

	var inlays []editor.Inlay
	var backgrounds []editor.LineBackground
	if on {
		snapshot := document.state.Buffer.Snapshot()
		lines := errorLensLines(diagnostics, func(offset int) int { return document.state.Buffer.Pos(offset).Line }, worst)
		for _, shown := range lines {
			text := "  " + shown.message
			if shown.more > 0 {
				text += fmt.Sprintf("  +%d", shown.more)
			}
			color := errorLensColor(shown.severity)
			inlays = append(inlays, editor.Inlay{
				Offset: snapshot.LineEnd(shown.line), Text: text, Trailing: true, Ellipsis: "…", Color: color,
			})
			backgrounds = append(backgrounds, editor.LineBackground{First: shown.line, Last: shown.line, Color: color.Alpha(0.10)})
		}
	}
	document.lensInlays = inlays
	document.state.LineBackgrounds = backgrounds
	syncCodeDocumentInlays(document)
}

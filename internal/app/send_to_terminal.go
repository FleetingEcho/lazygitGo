package app

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

const sendToTerminalLabel = "Send to terminal"

// terminalReference names lines of a file the way coding agents and people
// read them: path:12 or path:12-20, or the path alone when first is 0. It ends
// in a space so the user goes straight on typing their question. A path with a
// control character is refused: typed into a shell, a line feed would run it.
func terminalReference(path string, first, last int) (string, bool) {
	if path == "" || strings.ContainsFunc(path, unicode.IsControl) {
		return "", false
	}
	if first > 0 {
		path += fmt.Sprintf(":%d", first)
		if last > first {
			path += fmt.Sprintf("-%d", last)
		}
	}
	plain := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("/._-:+@,", r)
	}
	if strings.IndexFunc(path, func(r rune) bool { return !plain(r) }) >= 0 {
		path = sshworkspace.ShellQuote(path)
	}
	return path + " ", true
}

// sendReferenceToTerminal types the reference into the terminal without
// pressing Enter, opening the terminal if it has to.
func (a *app) sendReferenceToTerminal(path string, first, last int) {
	text, ok := terminalReference(path, first, last)
	if !ok {
		return
	}
	a.openTerminal()
	session := a.activeTerminal()
	if session == nil {
		return
	}
	if session.pane == nil {
		session.pendingInput += text
		return
	}
	session.pane.Send([]byte(text))
	// The user's next keys are the question about these lines.
	if handle := a.keyboardHandles[fmt.Sprintf("terminal-%d", session.id)]; handle != nil && handle.Valid() {
		handle.Focus()
	}
}

func (a *app) sendDocumentToTerminal(document *codeDocument) {
	if document == nil || document.state == nil || document.state.Buffer == nil {
		return
	}
	first, last := codeSelectedLines(document)
	a.sendReferenceToTerminal(document.path, first, last)
}

// sendChangeToTerminal sends the chosen changed file, with the lines picked in
// its diff or the one the caret is on.
func (a *app) sendChangeToTerminal() {
	change, ok := a.selectedChange()
	if !ok {
		return
	}
	first, last := 0, 0
	_, editing := a.diffEditing()
	switch {
	case editing && a.diffEdit.diff != nil:
		first = a.diffEdit.diff.CursorPos().Line + 1
		last = first
	// Only a diff holding the whole file counts its lines as the file does.
	case a.diffState != nil && a.diffWhole != "":
		if lines, ok := a.diffState.SelectedLines(); ok {
			if lines.Side == editor.DiffNew {
				first, last = lines.Start+1, lines.End+1
			}
		} else if a.diffState.ActiveSide() == editor.DiffNew {
			first = a.diffState.CursorPos().Line + 1
			last = first
		}
	}
	a.sendReferenceToTerminal(change.file.Path, first, last)
}

// sendSelectionToTerminal is the shortcut: it sends from whichever of the
// editor and the Changes diff is on screen.
func (a *app) sendSelectionToTerminal() {
	switch a.workspaceTab {
	case sectionCode:
		a.sendDocumentToTerminal(a.activeCodeDocument())
	case sectionChanges:
		a.sendChangeToTerminal()
	}
}

package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestTerminalReference(t *testing.T) {
	for _, c := range []struct {
		path        string
		first, last int
		want        string
	}{
		{"src/app.go", 0, 0, "src/app.go "},
		{"src/app.go", 12, 12, "src/app.go:12 "},
		{"src/app.go", 12, 20, "src/app.go:12-20 "},
		{"文档/说明.md", 3, 3, "文档/说明.md:3 "},
		{"my file.go", 1, 2, "'my file.go:1-2' "},
		{"a;rm -rf x", 0, 0, "'a;rm -rf x' "},
	} {
		if got, ok := terminalReference(c.path, c.first, c.last); !ok || got != c.want {
			t.Errorf("terminalReference(%q, %d, %d) = %q, %v; want %q", c.path, c.first, c.last, got, ok, c.want)
		}
	}
	// A line feed typed into a shell would run what came before it.
	if got, ok := terminalReference("a\nrm -rf x", 0, 0); ok {
		t.Errorf("a path with a line feed was accepted: %q", got)
	}
}

// The reference waits for a shell that is still starting, and is not run.
func TestSendDocumentToTerminalDoesNotPressEnter(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{{Path: "data.json", Status: "??", Unstaged: true, Added: true}})
	h.app.openTerminal()
	session := h.app.activeTerminal()
	if session == nil {
		t.Fatal("no terminal opened")
	}
	if session.pane != nil {
		t.Skip("the shell started at once; its input cannot be read back")
	}
	h.app.sendReferenceToTerminal("data.json", 2, 4)
	if got := h.app.activeTerminal().pendingInput; got != "data.json:2-4 " || strings.ContainsAny(got, "\r\n") {
		t.Fatalf("typed %q", got)
	}
}

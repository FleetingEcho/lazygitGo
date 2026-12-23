package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The hosting dialog lists the tools, says which path wins, and opens a dialog
// for each on top of itself.
func TestHostingToolRows(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	t.Cleanup(func() { repository.SetJJPath("") })
	h.app.openHostingAccess()
	h.refresh()
	for _, want := range []string{"Command-line tools", "gh · glab", "git-lfs", "Jujutsu (jj)"} {
		if !h.tester.HasText(want) {
			t.Fatalf("missing %q: %q", want, h.texts())
		}
	}
	issueShot(t, h, "hosting-tools")

	name := "jj"
	if runtime.GOOS == "windows" {
		name = "jj.exe"
	}
	command := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(command, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := h.tester.Click("Set jj path"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.jjPathDialog.open || h.tester.HasText("Saved configurations") {
		t.Fatalf("the second dialog: %q", h.texts())
	}
	h.app.jjPathDialog.value = command
	h.refresh()
	issueShot(t, h, "hosting-jj-path")
	if err := h.tester.Click("Save"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if h.app.jjPathDialog.open || h.app.settings.JJPath != command {
		t.Fatalf("not saved: %q", h.app.settings.JJPath)
	}
	if !h.tester.HasText("Custom") || !h.tester.HasText(command) {
		t.Errorf("the row does not show the chosen path: %q", h.texts())
	}
	issueShot(t, h, "hosting-tools-custom")
}

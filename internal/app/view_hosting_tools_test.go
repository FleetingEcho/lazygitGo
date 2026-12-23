package app

import (
	"fmt"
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
	// Both sections start folded.
	if h.tester.HasText("Jujutsu (jj)") || h.tester.HasText(tr(requestWritesLabel)) {
		t.Fatalf("not folded: %q", h.texts())
	}
	for _, section := range []string{"Beta features", "Command-line tools"} {
		if err := h.tester.Click(section); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	for _, want := range []string{tr(requestWritesLabel), "gh · glab", "git-lfs", "Jujutsu (jj)"} {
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
	// It opens over the settings, which stay.
	if !h.app.jjPathDialog.open || !h.tester.HasText("Saved configurations") {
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

// Many configurations scroll in the list; the sections below stay in reach.
func TestHostingListWithManyConfigurations(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	for i := range 20 {
		h.app.settings.HostingAccounts = append(h.app.settings.HostingAccounts, hostingAccount{
			ID: fmt.Sprintf("host-%d", i), Name: fmt.Sprintf("team-%02d", i), Provider: hostingProviderGitHub,
			URL: fmt.Sprintf("https://github.com/team/repo-%02d", i),
		})
	}
	h.app.openHostingAccess()
	h.refresh()
	h.refresh()
	issueShot(t, h, "hosting-many")
	for _, want := range []string{"Beta features", "Command-line tools", "Saved configurations"} {
		if !testControlFullyVisible(h.tester, want) && !h.tester.HasText(want) {
			t.Errorf("%q is out of reach", want)
		}
	}
	for _, section := range []string{"Beta features", "Command-line tools"} {
		if !testControlFullyVisible(h.tester, section) {
			t.Errorf("%q is pushed off the dialog", section)
		}
		if err := h.tester.Click(section); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	h.refresh()
	issueShot(t, h, "hosting-many-open")
}

// The beta switches are in Settings too, and search finds them there.
func TestBetaSwitchesInSettings(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	h.app.openSettingsSection(settingsPageWorkspace)
	soughtSetting = issuesSwitchLabel
	h.refresh()
	h.refresh()
	for _, label := range []string{requestWritesLabel, issuesSwitchLabel} {
		if !h.tester.HasText(tr(label)) {
			t.Fatalf("no %q: %q", label, h.texts())
		}
	}
	issueShot(t, h, "settings-beta")
	if err := h.tester.Click(tr(issuesSwitchLabel)); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.settings.Issues {
		t.Error("the switch did not turn Issues on")
	}
}

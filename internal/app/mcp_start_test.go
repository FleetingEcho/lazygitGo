package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// When the app opens, MCP is as it was left unless the user chose otherwise. An
// agent that would open the app goes by the same.
func TestMCPStartsWithTheAppAsChosen(t *testing.T) {
	for _, one := range []struct {
		left   bool
		choice string
		off    bool
		want   bool
	}{
		{false, mcpStartAsLeft, false, false}, {true, mcpStartAsLeft, false, true},
		{false, mcpStartOn, false, true}, {true, mcpStartOn, false, true},
		{false, mcpStartOff, false, false}, {true, mcpStartOff, false, false},
		{false, mcpStartOn, true, false}, {true, "nonsense", false, true},
	} {
		s := newShell(pathOpener{snapshot: repository.Snapshot{Root: "/work/project"}})
		s.pathUserData = t.TempDir()
		text, _ := json.Marshal(appSettings{AgentControl: one.left, AgentControlAtStart: one.choice, MCPOff: one.off})
		if err := os.WriteFile(filepath.Join(s.pathUserData, settingsFile), text, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := newAgentBridge(s.pathUserData).allowed(); got != one.want {
			t.Errorf("%+v: an agent may open the app: %v", one, got)
		}
		s.loadPreferences()
		if got := s.settings.mcpOn(); got != one.want {
			t.Errorf("%+v: MCP runs: %v", one, got)
		}
	}
}

// The choice is there while MCP is stopped, is kept, and changes nothing until the
// app opens again.
func TestMCPStartIsChosenInSettings(t *testing.T) {
	sh, tt, updated := newShellTester(t, repository.Snapshot{Root: "/work/project"})
	w := &agentWindow{t: t, s: sh, tt: tt, updated: updated}
	a := sh.activeApp()
	soughtSetting = "MCP when the app opens"
	a.openSettingsSection(settingsPageTerminal)
	w.until("the row", func() bool { return w.sees("MCP when the app opens: Start MCP") })
	w.screenshot("mcp-at-start")
	w.click("MCP when the app opens: Start MCP")
	w.until("the choice", func() bool { return a.settings.AgentControlAtStart == mcpStartOn })
	if a.settings.AgentControl {
		t.Error("MCP started at once")
	}
	w.until("the file", func() bool { return loadAppSettings(sh.pathUserData).AgentControlAtStart == mcpStartOn })
	w.click("MCP when the app opens: Keep it stopped")
	w.until("the other choice", func() bool { return a.settings.AgentControlAtStart == mcpStartOff })
	w.click("MCP when the app opens: As I left it")
	w.until("the usual", func() bool { return a.settings.AgentControlAtStart == mcpStartAsLeft })
}

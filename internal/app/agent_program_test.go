package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// The copilot of VS Code only offers to install the agent, so it is not taken for
// it, and does not hide the real one behind it.
func TestAnOfferToInstallCopilotIsNotCopilot(t *testing.T) {
	name := "copilot"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for _, shim := range []string{"copilot-shim", "copilotCli"} {
		t.Run(shim, func(t *testing.T) {
			root := t.TempDir()
			offer, real := filepath.Join(root, "bin", shim), filepath.Join(root, "npm")
			for _, folder := range []string{offer, real} {
				if err := os.MkdirAll(folder, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(offer, name), nil, 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("COPILOT_HOME", filepath.Join(root, "settings"))
			t.Setenv("PATH", strings.Join([]string{offer, real}, string(os.PathListSeparator)))
			here := func() bool {
				list := agents.MCPTools{Find: agentTools.Find}.MCPAgents()
				return list[slices.IndexFunc(list, func(agent agents.MCPAgent) bool { return agent.ID == "copilot" })].Here
			}
			if path, err := agentTools.Find("copilot"); err == nil || here() {
				t.Errorf("the offer is taken for the agent: %q", path)
			}
			want := filepath.Join(real, name)
			if err := os.WriteFile(want, nil, 0o755); err != nil {
				t.Fatal(err)
			}
			if path, err := agentTools.Find("copilot"); err != nil || !strings.EqualFold(path, want) || !here() {
				t.Errorf("%q, %v", path, err)
			}
		})
	}
}

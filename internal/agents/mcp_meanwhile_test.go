package agents

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Another program may write to the settings while an agent's own command does.
func TestMCPKeepsWhatAnotherProgramWrote(t *testing.T) {
	home := mcpHome(t)
	file := filepath.Join(home, ".pi", "agent", "mcp.json")
	const before = `{"mcpServers":{"mine":{"command":"x"}}}`
	both := strings.Replace(before, `"mine"`, `"lazygitgo":{"command":"/new","args":["mcp","serve"]},"mine"`, 1)
	both = strings.Replace(both, `"x"`, `"y"`, 1)
	putFile(t, file, before)
	tools := MCPTools{Backups: filepath.Join(t.TempDir(), "copies"), Find: func(name string) (string, error) { return name, nil },
		Run: func(context.Context, string, ...string) error { putFile(t, file, both); return nil }}
	err := tools.ConnectMCP(t.Context(), "pi", []string{"/new", "mcp", "serve"})
	var failure *MCPFailure
	if !errors.As(err, &failure) || failure.Replaced == "" {
		t.Fatalf("told %#v", err)
	}
	if kept, _ := os.ReadFile(failure.Replaced); string(kept) != both {
		t.Errorf("what the other program wrote is lost: %s", kept)
	}
	if now, _ := os.ReadFile(file); string(now) != before {
		t.Errorf("the settings are %s", now)
	}
}

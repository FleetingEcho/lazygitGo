package agents

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var dshWords = []string{`C:\it's here\lazygitgo.exe`, "mcp", "serve"}

func TestDSHKeepsTheRestOfItsPatches(t *testing.T) {
	const mine = "# my own\n- id: llm\n  config:\n    model: x # this one\n"
	for name, before := range map[string]string{
		"nothing":  "",
		"empty":    "[]\n",
		"comment":  "# only words\n",
		"patches":  mine,
		"no end":   strings.TrimSuffix(mine, "\n"),
		"windows":  strings.ReplaceAll(mine, "\n", "\r\n"),
		"indented": "  - id: llm\n    disabled: true\n",
		"inserts":  "- insert:\n    - id: other\n      name: x\n",
	} {
		with, err := dshWith([]byte(before), dshWords)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := dshCommand(with); !slices.Equal(got, dshWords) {
			t.Errorf("%s: it starts %q in\n%s", name, got, with)
		}
		if err := dshKeeps([]byte(before), with); err != nil {
			t.Errorf("%s: %v\n%s", name, err, with)
		}
		again, err := dshWith(with, []string{"/other", "mcp", "serve"})
		if err != nil || strings.Count(string(again), dshEntry) != 1 {
			t.Errorf("%s: added twice: %v\n%s", name, err, again)
		}
		without, err := dshWithout(with)
		if err != nil || dshCommand(without) != nil || strings.Contains(string(without), dshEntry) {
			t.Errorf("%s: %v\n%s", name, err, without)
		}
	}
	for name, before := range map[string]string{"an object": "a: 1\n", "brackets": "[{id: a}]\n", "broken": "- a: [\n"} {
		if made, err := dshWith([]byte(before), dshWords); err == nil {
			t.Errorf("%s was changed to\n%s", name, made)
		}
	}
}

func TestDSHIsConnectedAndRemoved(t *testing.T) {
	home := mcpHome(t)
	t.Setenv("DSH_HOME", "")
	file := filepath.Join(home, ".dsh", "cordis.patch.yml")
	putFile(t, file, "# mine\n- id: llm\n  disabled: false\n")
	tools := MCPTools{Backups: filepath.Join(home, "copies"), Find: func(name string) (string, error) {
		if name == "dsh" {
			return name, nil
		}
		return "", os.ErrNotExist
	}}
	if err := tools.ConnectMCP(context.Background(), "dsh", dshWords); err != nil {
		t.Fatal(err)
	}
	found := tools.MCPAgents()
	at := slices.IndexFunc(found, func(agent MCPAgent) bool { return agent.ID == "dsh" })
	if at < 0 || !found[at].Here || !slices.Equal(found[at].Command, dshWords) {
		t.Fatalf("%+v", found)
	}
	if err := tools.DisconnectMCP(context.Background(), "dsh"); err != nil {
		t.Fatal(err)
	}
	if now, _ := os.ReadFile(file); string(now) != "# mine\n- id: llm\n  disabled: false\n" {
		t.Errorf("it is now\n%s", now)
	}
}

// The first OpenCode has no command that adds a server by itself, and does not
// start with settings in the form of the second.
func TestOpenCodeIsAddedAsItsVersionNeeds(t *testing.T) {
	for _, test := range []struct {
		help   string
		byFile bool
	}{
		{"opencode mcp add\n\nadd an MCP server\n", true},
		{"opencode mcp add [name]\n  --global  for all projects\n", false},
	} {
		home := mcpHome(t)
		file := filepath.Join(home, ".config", "opencode", "opencode.json")
		putFile(t, file, `{"theme":"x","mcp":{"mine":{"type":"remote","url":"u"}}}`)
		ran := false
		program := filepath.Join(home, "opencode")
		tools := MCPTools{Backups: filepath.Join(home, "copies"),
			Find: func(name string) (string, error) { return program, nil },
			Ask:  func(context.Context, string, ...string) (string, error) { return test.help, nil },
			Run: func(context.Context, string, ...string) error {
				ran = true
				return errors.New("it does not know how")
			}}
		err := tools.ConnectMCP(context.Background(), "opencode", []string{"/app", "mcp", "serve"})
		if ran == test.byFile || (err == nil) != test.byFile {
			t.Errorf("%q: ran %v, %v", test.help, ran, err)
		}
		if !test.byFile {
			continue
		}
		data, _ := os.ReadFile(file)
		settings, err := readObject(data)
		if err != nil {
			t.Fatal(err)
		}
		if text := string(data); !strings.Contains(text, `"local"`) || strings.Contains(text, `"servers"`) || !strings.Contains(text, `"mine"`) || settings == nil {
			t.Errorf("%s", text)
		}
		client, _ := mcpClientOf("opencode")
		if got := client.command(file); !slices.Equal(got, []string{"/app", "mcp", "serve"}) {
			t.Errorf("it starts %q", got)
		}
		if manual := MCPManual("opencode", []string{"/app"}, true); strings.Contains(manual, "servers") || !strings.Contains(manual, `"local"`) {
			t.Errorf("%s", manual)
		}
	}
}

// What the versions tried print.
func TestAgentsSayHowTheServerIs(t *testing.T) {
	for _, test := range []struct {
		id, out    string
		fine, said bool
		why        string
	}{
		{"pi", `{"servers":[{"name":"lazygitgo","enabled":true,"state":"connected","tools":["a"]}]}`, true, true, ""},
		{"pi", `{"servers":[{"name":"lazygitgo","enabled":true,"state":"failed","error":"timed out"}]}`, false, true, "timed out"},
		{"pi", `{"servers":[{"name":"lazygitgo","enabled":false,"state":"disabled"}]}`, false, true, "the server is turned off in its settings"},
		{"pi", "unknown command", false, false, ""},
		{"opencode", "┌  MCP Servers\n│\n●  ✓ lazygitgo \x1b[90mconnected\n│      \x1b[90m/app mcp serve\n", true, true, ""},
		{"opencode", "●  ✗ lazygitgo failed\n│      Connection closed\n│      /app\n", false, true, "Connection closed"},
		{"opencode", "●  ✓ other connected\n", false, false, ""},
		{"claude", "lazygitgo:\n  Scope: User config\n  Status: ✔ Connected\n", true, true, ""},
		{"claude", "lazygitgo:\n  Status: ✗ Failed to connect\n", false, true, "Failed to connect"},
	} {
		tools := MCPTools{Find: func(name string) (string, error) { return name, nil },
			Ask: func(context.Context, string, ...string) (string, error) { return test.out, errors.New("exit 1") }}
		err := tools.CheckMCP(context.Background(), test.id)
		switch {
		case !test.said && !errors.Is(err, ErrNoMCPCheck), test.fine && err != nil, test.said && !test.fine && (err == nil || err.Error() != test.why):
			t.Errorf("%s %q: %v", test.id, test.out, err)
		}
	}
}

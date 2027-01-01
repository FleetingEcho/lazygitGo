package agents

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func mcpHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "OPENCODE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "COPILOT_HOME", "CURSOR_CONFIG_DIR", "XDG_CONFIG_HOME", "DSH_HOME"} {
		t.Setenv(name, "")
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func putFile(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// What each agent's own command writes, as of the versions tried.
func TestMCPCommandIsReadFromEachAgent(t *testing.T) {
	home := mcpHome(t)
	want := []string{"/opt/my app/lazygitgo", "mcp", "serve"}
	putFile(t, filepath.Join(home, ".claude.json"), `{"numStartups":3,"mcpServers":{"lazygitgo":{"type":"stdio","command":"/opt/my app/lazygitgo","args":["mcp","serve"],"env":{}}}}`)
	putFile(t, filepath.Join(home, ".codex", "config.toml"), "model = \"x\"\n\n[mcp_servers.other]\ncommand = \"no\"\n\n[mcp_servers.lazygitgo]\ncommand = \"/opt/my app/lazygitgo\"\nargs = [\n  \"mcp\",\n  'serve', # it\n]\n\n[mcp_servers.lazygitgo.env]\ncommand = \"no\"\n")
	putFile(t, filepath.Join(home, ".config", "opencode", "opencode.jsonc"), "{\n  // mine\n  \"mcp\": {\"lazygitgo\": {\"type\": \"local\", \"command\": [\"/opt/my app/lazygitgo\", \"mcp\", \"serve\"],},},\n}")
	putFile(t, filepath.Join(home, ".pi", "agent", "mcp.json"), `{"mcpServers":{}}`)
	tools := MCPTools{Find: func(name string) (string, error) {
		if name == "gemini" {
			return "", os.ErrNotExist
		}
		return name, nil
	}}
	for _, agent := range tools.MCPAgents() {
		has := slices.Contains([]string{"claude", "codex", "opencode"}, agent.ID)
		if has && !slices.Equal(agent.Command, want) || !has && agent.Command != nil {
			t.Errorf("%s: %q", agent.ID, agent.Command)
		}
		if here := agent.ID != "gemini" && agent.ID != "cursor"; agent.Here != here {
			t.Errorf("%s is here: %v", agent.ID, agent.Here)
		}
	}
	putFile(t, filepath.Join(home, ".config", "opencode", "opencode.json"), `{"mcp":{"servers":{"lazygitgo":{"type":"local","command":["/opt/my app/lazygitgo","mcp","serve"]}}}}`)
	client, _ := mcpClientOf("opencode")
	if got := client.command(client.file()); !slices.Equal(got, want) {
		t.Errorf("the second OpenCode: %q", got)
	}
}

func TestMCPIsAddedByFileAndByCommand(t *testing.T) {
	home := mcpHome(t)
	file := filepath.Join(home, ".cursor", "mcp.json")
	putFile(t, file, `{"z": 1, "mcpServers": {"other": {"command": "a<b"}}}`)
	var ran []string
	claude := filepath.Join(home, ".claude.json")
	tools := MCPTools{Find: func(name string) (string, error) { return "/bin/" + name, nil },
		Run: func(_ context.Context, path string, arguments ...string) error {
			ran = append(ran, path+" "+strings.Join(arguments, " "))
			switch arguments[1] {
			case "add":
				putFile(t, claude, `{"mcpServers":{"lazygitgo":{"command":"/new","args":["mcp","serve"]}}}`)
			case "remove":
				putFile(t, claude, `{}`)
			}
			return nil
		}}
	tools.Backups = filepath.Join(home, "copies")
	command := []string{"/new", "mcp", "serve"}
	if err := tools.ConnectMCP(t.Context(), "cursor", command); err != nil {
		t.Fatal(err)
	}
	text, _ := os.ReadFile(file)
	if got := string(text); !strings.Contains(got, `"a<b"`) || strings.Index(got, `"z"`) > strings.Index(got, "mcpServers") || !strings.Contains(got, `"/new"`) {
		t.Errorf("Cursor's file: %s", got)
	}
	if err := tools.DisconnectMCP(t.Context(), "cursor"); err != nil {
		t.Fatal(err)
	}
	if text, _ = os.ReadFile(file); strings.Contains(string(text), MCPName) || !strings.Contains(string(text), "other") {
		t.Errorf("after removing: %s", text)
	}
	putFile(t, file, "{ // mine\n}")
	if err := tools.ConnectMCP(t.Context(), "cursor", command); err == nil {
		t.Error("a file with comments was written over")
	}

	// Claude Code refuses a name it has, so the old one goes first.
	putFile(t, claude, `{"mcpServers":{"lazygitgo":{"command":"/old","args":["mcp","serve"]}}}`)
	if err := tools.ConnectMCP(t.Context(), "claude", command); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/bin/claude mcp remove --scope user lazygitgo", "/bin/claude mcp add --scope user lazygitgo -- /new mcp serve"}; !slices.Equal(ran, want) {
		t.Errorf("ran %q", ran)
	}
	// An agent that says yes and does nothing is not connected.
	if err := tools.ConnectMCP(t.Context(), "codex", command); err == nil {
		t.Error("nothing was added, and nothing said")
	}
	tools.Run = func(context.Context, string, ...string) error { return errors.New("no") }
	if err := tools.ConnectMCP(t.Context(), "pi", command); err == nil {
		t.Error("the failure is lost")
	}
}

func TestMCPClientNames(t *testing.T) {
	for name, want := range map[string]string{"claude-code": "claude", "codex-mcp-client": "codex", "opencode": "opencode", "pi": "pi", "pi-coding-agent": "pi",
		"cursor-vscode": "cursor", "gemini-cli-mcp-client": "gemini", "github-copilot-developer": "copilot", "Pilot": "", "zed": ""} {
		if kind, _ := KindOfClient(name); kind.ID != want {
			t.Errorf("%s is %q, want %q", name, kind.ID, want)
		}
	}
}

// Whatever an agent's command does to the settings, they end as they were
// unless only the server changed.
func TestMCPNeverLosesSettings(t *testing.T) {
	home := mcpHome(t)
	command := []string{"/new", "mcp", "serve"}
	added := `"lazygitgo":{"command":"/new","args":["mcp","serve"]}`
	const secret = `{"mcpServers":{"mine":{"command":"x","env":{"KEY":"secret"}}},"n":12345678901234567890}`
	claude, pi, codex := filepath.Join(home, ".claude.json"), filepath.Join(home, ".pi", "agent", "mcp.json"), filepath.Join(home, ".codex", "config.toml")
	open := filepath.Join(home, ".config", "opencode", "opencode.json")
	toml := "# mine\nmodel = \"x\"\n\n[mcp_servers.other]\ncommand = \"y\"\n"
	for name, one := range map[string]struct {
		agent, file, before string
		// writes are what each run of the command leaves, "" for nothing.
		writes []string
		fails  bool
		runs   int
	}{
		"begins the file anew":        {"pi", pi, secret, []string{`{"mcpServers":{` + added + `}}`}, false, 1},
		"changes another server":      {"pi", pi, secret, []string{strings.Replace(secret, `"mine"`, added+`,"mine2"`, 1)}, false, 1},
		"changes a key":               {"pi", pi, secret, []string{strings.Replace(strings.Replace(secret, "secret", "other", 1), `"mine"`, added+`,"mine"`, 1)}, false, 1},
		"leaves half a file":          {"pi", pi, secret, []string{`{"mcpServers":{"mi`}, true, 1},
		"empties the file":            {"pi", pi, secret, []string{" "}, true, 1},
		"says yes and does nothing":   {"pi", pi, secret, []string{""}, false, 1},
		"fails":                       {"pi", pi, secret, []string{""}, true, 1},
		"drops a comment":             {"opencode", open, "{\n// mine\n\"theme\":\"x\"}", []string{`{"theme":"x","mcp":{"servers":{"lazygitgo":{"type":"local","command":["/new","mcp","serve"]}}}}`}, false, 1},
		"adding fails after removing": {"claude", claude, `{"projects":{"a":1},"mcpServers":{"lazygitgo":{"command":"/old","args":[],"env":{"A":"b"}}}}`, []string{`{"projects":{"a":1},"mcpServers":{}}`}, true, 1},
		"drops Codex's lines":         {"codex", codex, toml, []string{"[mcp_servers.lazygitgo]\ncommand = \"/new\"\nargs = [\"mcp\", \"serve\"]\n"}, false, 1},
		"is not run on broken JSON":   {"pi", pi, `{"mcpServers": {`, nil, false, 0},
		"is not run on another form":  {"pi", pi, `{"mcpServers": []}`, nil, false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			putFile(t, one.file, one.before)
			runs := 0
			tools := MCPTools{Backups: filepath.Join(t.TempDir(), "copies"), Find: func(name string) (string, error) { return name, nil },
				Run: func(context.Context, string, ...string) error {
					if runs < len(one.writes) && one.writes[runs] != "" {
						putFile(t, one.file, one.writes[runs])
					}
					if runs++; one.fails {
						return errors.New("no")
					}
					return nil
				}}
			err := tools.ConnectMCP(t.Context(), one.agent, command)
			var failure *MCPFailure
			if !errors.As(err, &failure) || failure.Kept != "" || failure.File != one.file {
				t.Errorf("told %#v", err)
			}
			if now, _ := os.ReadFile(one.file); string(now) != one.before {
				t.Errorf("the settings are now %s", now)
			}
			if runs != one.runs {
				t.Errorf("ran %d times", runs)
			}
			copies, _ := os.ReadDir(tools.Backups)
			want := min(one.runs, 1)
			if want == 1 && one.writes[0] != "" {
				want = 2 // with what was there before they were put back
				if kept, _ := os.ReadFile(failure.Replaced); string(kept) != one.writes[0] {
					t.Errorf("kept of what was replaced: %q", kept)
				}
			}
			if len(copies) != want {
				t.Errorf("%d copies", len(copies))
			}
			for _, one := range copies {
				if info, _ := one.Info(); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
					t.Errorf("others can read the copy: %v", info.Mode())
				}
			}
			if info, _ := os.Stat(one.file); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
				t.Errorf("others can read the settings: %v", info.Mode())
			}
			_ = os.Remove(one.file)
		})
	}

	// Without a place for the copy nothing is begun, and the second step of a
	// repair that fails brings the old entry back.
	putFile(t, claude, `{"projects":{"a":1},"mcpServers":{"lazygitgo":{"command":"/old","args":[]}}}`)
	tools := MCPTools{Find: func(name string) (string, error) { return name, nil }, Run: func(_ context.Context, _ string, arguments ...string) error {
		if arguments[1] == "add" {
			return errors.New("no")
		}
		putFile(t, claude, `{"projects":{"a":1},"mcpServers":{}}`)
		return nil
	}}
	if err := tools.ConnectMCP(t.Context(), "claude", command); err == nil {
		t.Error("it began without a copy")
	}
	tools.Backups = filepath.Join(home, "copies")
	_ = tools.ConnectMCP(t.Context(), "claude", command)
	if client, _ := mcpClientOf("claude"); !slices.Equal(client.command(claude), []string{"/old"}) {
		t.Errorf("after a failed repair: %q", client.command(claude))
	}
	for range 8 {
		_ = tools.ConnectMCP(t.Context(), "claude", command)
	}
	if copies, _ := os.ReadDir(tools.Backups); len(copies) != backupsKept {
		t.Errorf("%d copies are kept", len(copies))
	}
}

func TestSkillGoesToAllAgentsOrToOne(t *testing.T) {
	home := mcpHome(t)
	for _, folder := range []string{".claude", ".codex"} {
		if err := os.Mkdir(filepath.Join(home, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	states := func() (told string) {
		for _, place := range MCPGuide.Places() {
			told += place.ID + "=" + string(place.State) + " "
		}
		return told
	}
	absent, present := string(ReporterAbsent), string(ReporterPresent)
	if got := states(); got != "="+absent+" claude="+absent+" codex="+absent+" " {
		t.Fatal(got)
	}
	if err := MCPGuide.Put(MCPGuide.Places()[2].Files); err != nil {
		t.Fatal(err)
	}
	if got := states(); got != "="+absent+" claude="+absent+" codex="+present+" " {
		t.Error(got)
	}
	if err := MCPGuide.Install(); err != nil {
		t.Fatal(err)
	}
	if got := states(); got != "="+present+" claude="+present+" codex="+present+" " {
		t.Error(got)
	}
	// What the user wrote into it is kept.
	mine := filepath.Join(home, ".codex", "skills", "lazygitgo-mcp", "SKILL.md")
	putFile(t, mine, "mine")
	if err := MCPGuide.Put([]string{mine}); err != nil {
		t.Fatal(err)
	}
	if old, _ := os.ReadFile(mine + ".old"); string(old) != "mine" {
		t.Errorf("kept %q", old)
	}
}

package app

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// agentAccessSettings is what coding agents may do here, and how to tell them of
// it.
func (a *app) agentAccessSettings() {
	settings := &a.settings
	choice := func(label, tooltip string, field *bool) {
		settingsSwitch(label, tooltip, bindFunc(func() bool { return *field }, func(on bool) {
			*field = on
			a.settingsChanged()
		}))
	}
	choice("Let coding agents use lazygitGo", "An agent such as Claude Code can open a comparison or the Graph here to show you something. It changes nothing in your repositories, and asks before it uses one it was not started in.",
		&settings.AgentControl)
	ui.Show(liveBool(func() bool { return settings.AgentControl }), func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			choice("Let them read the command log", "The Git commands lazygitGo ran and their output, without passwords and keys", &settings.AgentLogs)
			settingRow("Connect an agent", "Add this to the agent once and start it again. lazygitGo has to be open when the agent uses it.", func() {
				copied := func(label string, text func(string) string) {
					navButton(tr(label)).OnClick(handler(func() {
						a.notifyCopied(currentServices(), "command", text(agentServerProgram()))
					}))
				}
				copied("Copy for Claude Code", agentClaudeCommand)
				copied("Copy as JSON", agentConfiguration)
			})
		})
	})
}

// agentServerProgram is the path an agent starts the app by. An AppImage runs from a
// folder that is another one each time.
func agentServerProgram() string {
	if image := os.Getenv("APPIMAGE"); image != "" && runtime.GOOS == "linux" {
		return image
	}
	program, err := os.Executable()
	if err != nil {
		return "lazygitgo"
	}
	return program
}

func agentClaudeCommand(program string) string {
	quoted := `"` + program + `"`
	if runtime.GOOS != "windows" {
		quoted = "'" + strings.ReplaceAll(program, "'", `'\''`) + "'"
	}
	return "claude mcp add --scope user lazygitgo -- " + quoted + " mcp serve"
}

func agentConfiguration(program string) string {
	text, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{
		"lazygitgo": map[string]any{"command": program, "args": []string{"mcp", "serve"}},
	}}, "", "  ")
	return string(text)
}

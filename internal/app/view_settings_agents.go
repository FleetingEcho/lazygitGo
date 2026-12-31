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
			if a.agentWindow != nil {
				a.agentWindow.keepAgentGates(a.settings)
			}
		}))
	}
	choice("Let coding agents use lazygitGo", "An agent such as Claude Code can show you pages here, ask you questions, fill in forms and change some settings. It cannot commit, push or merge through lazygitGo, and asks before it uses a repository it was not started in.",
		&settings.AgentControl)
	ui.Show(liveBool(func() bool { return settings.AgentControl }), func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			choice("Let them read the command log", "The Git commands lazygitGo ran and their output, without passwords and keys", &settings.AgentLogs)
			choice("Let them see what I have selected", "The page, commit, file and lines you have chosen, with the code", &settings.AgentSelection)
			settingRow("Connect an agent", "Add this to the agent once and start it again. lazygitGo has to be open when the agent uses it.", func() {
				program := agentServerProgram()
				a.copyForAgents(agentClaudeCommand(program), agentConfiguration(program, "mcp", "serve"))
			})
			settingRow("Connect an agent with fewer tools", "For a model with a small context: it can show you pages, read pull requests, issues and CI logs, and ask you, but not change settings, read logs of the app or fill in forms.", func() {
				program := agentServerProgram()
				a.copyForAgents(agentClaudeCommand(program)+" --tools common", agentConfiguration(program, "mcp", "serve", "--tools", "common"))
			})
			a.agentHostSettings()
		})
	})
}

func (a *app) copyForAgents(claude, configuration string) {
	for _, one := range [][2]string{{"Copy for Claude Code", claude}, {"Copy as JSON", configuration}} {
		navButton(tr(one[0])).OnClick(handler(func() { a.notifyCopied(currentServices(), "command", one[1]) }))
	}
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

func agentConfiguration(program string, arguments ...string) string {
	text, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{
		"lazygitgo": map[string]any{"command": program, "args": arguments},
	}}, "", "  ")
	return string(text)
}

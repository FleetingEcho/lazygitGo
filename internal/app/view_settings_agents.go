package app

import (
	"encoding/json"
	"os"
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// agentAccessSettings is what coding agents may do here, and how to tell them of
// it.
func (a *app) agentAccessSettings() {
	ui.Show(liveBool(func() bool { return a.settings.MCPOff }), func() {
		settingsNote(tr("MCP is turned off in Settings > AI."), 1)
	})
	ui.Show(liveBool(func() bool { return !a.settings.MCPOff }), func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(a.agentAccessChoices)
	})
	ui.Show(liveBool(func() bool { return !a.settings.MCPOff || !a.settings.AIOff }), func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(a.agentSharedChoices)
	})
}

func (a *app) agentAccessChoices() {
	settings := &a.settings
	settingsSwitch("Let coding agents use lazygitGo", "An agent such as Claude Code can show you pages here, ask you questions, fill in forms and change some settings. It cannot commit, push or merge through lazygitGo, and asks before it uses a repository it was not started in.",
		bindFunc(func() bool { return settings.AgentControl }, a.setAgentControl))
	settingRow("MCP when the app opens", "Whether coding agents can use lazygitGo as soon as it opens. You can start and stop MCP at any time.", func() {
		for i, label := range []string{"As I left it", "Start MCP", "Keep it stopped"} {
			choice := mcpStartChoices[i]
			settingsOptionButton(tr(label), func() bool { return settings.AgentControlAtStart == choice }).
				Label(tr("MCP when the app opens") + ": " + tr(label)).
				OnClick(handler(func() {
					settings.AgentControlAtStart = choice
					a.settingsChanged()
				}))
		}
	})
	ui.Show(liveBool(func() bool { return settings.AgentControl }), func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			settingsSwitch("Let them see what I have selected", "The page, commit, file and lines you have chosen, with the code", a.agentFlag(&settings.AgentSelection, agentPartSelection))
			settingRow("Connect an agent", "Add lazygitGo to Claude Code, Codex, OpenCode, Pi and others in one step, see what the tools do, and what agents did lately.", func() {
				navButton(tr("Connect coding agents")).OnClick(handler(a.openAgentDialog))
			})
			a.agentHostSettings()
		})
	})
}

// agentFlag is the switch of something that agents may read.
func (a *app) agentFlag(field *bool, part string) *ui.Signal[bool] {
	return bindFunc(func() bool { return *field }, func(on bool) { a.setAgentPermission(field, part, on) })
}

// agentSharedChoices are those that the AI chats go by too, which need no agent.
func (a *app) agentSharedChoices() {
	settings := &a.settings
	settingsSwitch("Let them read the command log", "The Git commands lazygitGo ran and their output, without passwords and keys", a.agentFlag(&settings.AgentLogs, agentGroupLogs))
	settingsSwitch("Let agents and AI chats search the Workbench", "Names, folders and branches of all repositories there, how many files are uncommitted, and the subjects and authors of commits, but no code. The model they use gets this.", a.agentFlag(&settings.AgentWorkbench, agentGroupWorkbench))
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

func agentConfiguration(program string, arguments ...string) string {
	text, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{
		"lazygitgo": map[string]any{"command": program, "args": arguments},
	}}, "", "  ")
	return string(text)
}

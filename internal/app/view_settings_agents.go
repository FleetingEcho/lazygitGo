package app

import (
	"encoding/json"
	"os"
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// agentAccessSettings is what coding agents may do here, how to tell them of it,
// and what the AI chats may read as well.
func (a *app) agentAccessSettings() {
	settingsSection(func() {
		settingsGroup(plugIcon, "MCP", "Coding agents such as Claude Code and Codex use lazygitGo over MCP.")
		settingsSwitch(mcpSwitchLabel, mcpSwitchHint, bindFunc(func() bool { return !a.settings.MCPOff }, func(on bool) { a.setMCPOff(!on) }))
		ui.Show(liveBool(func() bool { return !a.settings.MCPOff }), func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(a.agentAccessChoices)
		})
	})
	ui.Divider()
	ui.Show(liveBool(func() bool { return !a.settings.MCPOff || !a.settings.AIOff }), func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(24)).Children(func() {
			settingsSection(func() {
				settingsGroup(eyeIcon, "What AI may read", "For the AI chat, and for coding agents over MCP")
				a.agentSharedChoices()
			})
			ui.Divider()
		})
	})
	settingsSection(a.agentProgramSetting)
}

// agentProgramSetting names more coding agents for the lists of the terminals.
func (a *app) agentProgramSetting() {
	settingsGroup(terminalIcon, "Agents in terminals", "Coding agents that run in the terminals are listed beside them, with or without MCP.")
	settingRow("Other coding agents", "Programs to list as agents besides those lazygitGo knows, by name, with commas between them", func() {
		textInput(bindFunc(func() string { return a.settings.AgentPrograms }, func(v string) {
			a.settings.AgentPrograms = v
			a.settingsChanged()
		})).Placeholder(tr("Program names")).Label(tr("Other coding agents")).Style(s.Width(260))
	})
}

func (a *app) agentAccessChoices() {
	settings := &a.settings
	settingsSwitch("Run MCP now", "An agent such as Claude Code can show you pages here, ask you questions, fill in forms and change some settings. It cannot commit, push or merge through lazygitGo, and asks before it uses a repository it was not started in.",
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

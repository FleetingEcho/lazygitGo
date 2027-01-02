package app

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// What the MCP dialog does: connect the agents of this computer, and look at how
// they stand.

const (
	agentProgramWait = 30 * time.Second
	agentTryWait     = 15 * time.Second
	agentCheckWait   = 30 * time.Second
)

// agentTools finds and runs the agents' programs; tests have their own.
var agentTools = agents.MCPTools{Find: findAgentProgram, Run: runAgentProgram, Ask: askAgentProgram}

// findAgentProgram finds an agent that is installed. VS Code puts a copilot on the
// PATH that only offers to install the real one, which may stand behind it.
func findAgentProgram(program string) (string, error) {
	path, err := lookPathLanguageServerProgram(program)
	if err != nil || !offersAgent(path) {
		return path, err
	}
	for _, folder := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(folder) {
			continue
		}
		if path, err := exec.LookPath(filepath.Join(folder, program)); err == nil && !offersAgent(path) {
			return path, nil
		}
	}
	return "", &exec.Error{Name: program, Err: exec.ErrNotFound}
}

// offersAgent says that a program is the one of VS Code, or of its older Copilot
// extension. Both are told by their folder.
func offersAgent(path string) bool {
	folder := filepath.Base(filepath.Dir(path))
	return strings.EqualFold(folder, "copilot-shim") || strings.EqualFold(folder, "copilotCli")
}

// agentSettingsTools are agentTools with a place for copies of the settings.
func (a *app) agentSettingsTools() agents.MCPTools {
	tools := agentTools
	if a.pathUserData != "" {
		tools.Backups = filepath.Join(a.pathUserData, "agent-backups")
	}
	return tools
}

// tryAgentServer starts the server as an agent would.
var tryAgentServer = tryMCPServer

func runAgentProgram(ctx context.Context, path string, arguments ...string) error {
	command := agentProgramCommand(ctx, path, arguments...)
	out, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if said := strings.TrimSpace(string(out)); said != "" {
			return errors.New(shorten(redactDiagnostics(said), 600))
		}
	}
	return err
}

// askAgentProgram gives what a program says, whether it fails or not.
func askAgentProgram(ctx context.Context, path string, arguments ...string) (string, error) {
	out, err := agentProgramCommand(ctx, path, arguments...).CombinedOutput()
	return string(out), err
}

func agentProgramCommand(ctx context.Context, path string, arguments ...string) *exec.Cmd {
	command := executil.CommandContext(ctx, path, arguments...)
	command.Env = languageServerCommandEnvironment(os.Environ(), path, nil)
	// Not in a repository, whose own settings an agent might read.
	command.Dir, _ = os.UserHomeDir()
	command.WaitDelay = time.Second
	return command
}

// tryMCPServer asks the server for the caller's tasks, which goes all the way to
// the window and does nothing there.
func tryMCPServer(ctx context.Context, words []string) error {
	command := agentProgramCommand(ctx, words[0], words[1:]...)
	var said limitedText
	command.Stderr = &said
	in, err := command.StdinPipe()
	if err != nil {
		return err
	}
	out, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return err
	}
	over := sync.OnceFunc(func() { _ = in.Close(); _ = command.Wait() })
	defer over()
	for _, line := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"lazygitGo","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_tasks","arguments":{}}}`,
	} {
		if _, err := in.Write([]byte(line + "\n")); err != nil {
			break // it has ended, and what it said tells why
		}
	}
	lines := bufio.NewScanner(out)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var reply struct {
			ID     int `json:"id"`
			Result struct {
				Content []struct{ Text string }
			}
		}
		if json.Unmarshal(lines.Bytes(), &reply) != nil || reply.ID != 2 || len(reply.Result.Content) == 0 {
			continue
		}
		var answer agentAnswer
		if err := json.Unmarshal([]byte(reply.Result.Content[0].Text), &answer); err != nil {
			return err
		}
		if answer.Error != nil {
			return answer.Error
		}
		return nil
	}
	if err := cmp.Or(ctx.Err(), lines.Err()); err != nil {
		return err
	}
	over()
	return &agentServerEnded{shorten(redactDiagnostics(strings.TrimSpace(said.String())), 600)}
}

// agentServerEnded is a server that ended before it answered, and what it said.
type agentServerEnded struct{ said string }

func (e *agentServerEnded) Error() string {
	return strings.TrimSuffix("the server ended without an answer: "+e.said, ": ")
}

// limitedText keeps the start of what is written to it.
type limitedText struct{ bytes.Buffer }

func (t *limitedText) Write(data []byte) (int, error) {
	t.Buffer.Write(data[:min(len(data), max(0, 4096-t.Len()))])
	return len(data), nil
}

// The pages of the dialog.
const (
	agentPageConnect = iota
	agentPageTools
	agentPageSkill
	agentPageUses
)

type agentDialog struct {
	open bool
	page int
	// guide is the agent whose steps are shown, and group the tools that are, one
	// more than its place.
	guide  string
	group  int
	filter string
	// few is how agents are added: with the common tools until the user ticks
	// others, and not with all. A repair keeps what the agent had.
	few     bool
	preview bool

	// reading is set while the agents are looked for, and read once they were.
	read, reading bool
	list          []agents.MCPAgent
	// connected is how many of them reach this lazygitGo.
	connected int
	skill     []agents.SkillPlace
	// failed is why the agent of the guide was not connected.
	failed error
	// busy are the agents something is done to, and added those that need a
	// restart.
	busy, added map[string]bool
	// trouble is what the last test of an agent found.
	trouble map[string]agentTrouble
}

func (a *app) openAgentDialog() {
	if a.settings.MCPOff {
		return
	}
	if a.settingsUI.open {
		a.closeSettings()
	}
	a.agentDialog = agentDialog{open: true, few: true, busy: map[string]bool{}, added: map[string]bool{}, trouble: map[string]agentTrouble{}}
	a.readAgentDialog()
}

func (a *app) closeAgentDialog() { a.agentDialog.open = false }

// refreshAgentDialog looks for the agents again. What was said of them before, as
// that one has to be started again, goes: the user may have done so.
func (a *app) refreshAgentDialog() {
	d := &a.agentDialog
	clear(d.added)
	clear(d.trouble)
	a.readAgentDialog()
}

func (a *app) readAgentDialog() {
	a.agentDialog.reading = true
	safego.Go(func() {
		list := agentTools.MCPAgents()
		skill, connected := agents.MCPGuide.Places(), 0
		for _, agent := range list {
			if agentStanding(agent.Command) == agentConnected {
				connected++
			}
		}
		a.update(func() {
			d := &a.agentDialog
			d.list, d.connected, d.skill, d.read, d.reading = list, connected, skill, true, false
		})
	})
}

// setAgentControl is the switch: with it off every call is refused, and what is
// under way ends.
func (a *app) setAgentControl(on bool) {
	a.settings.AgentControl = on
	a.settingsChanged()
	if a.shell() != nil {
		a.shell().keepAgentGates(a.settings)
		if !on {
			a.shell().agents.stopAll()
		}
	}
}

// What the user can choose for MCP when the app opens.
const (
	mcpStartAsLeft = ""
	mcpStartOn     = "on"
	mcpStartOff    = "off"
)

var mcpStartChoices = []string{mcpStartAsLeft, mcpStartOn, mcpStartOff}

// mcpAtStart says whether MCP runs once the app has opened. left is how it was
// when the app was last used.
func mcpAtStart(left bool, choice string) bool {
	switch choice {
	case mcpStartOn:
		return true
	case mcpStartOff:
		return false
	}
	return left
}

// mcpOn says that coding agents may call.
func (s *appSettings) mcpOn() bool { return s.AgentControl && !s.MCPOff }

// setMCPOff takes MCP out of the app, or brings it back as it was. What agents
// have under way ends.
func (a *app) setMCPOff(off bool) {
	a.settings.MCPOff = off
	a.settingsChanged()
	if off {
		a.closeAgentDialog()
	}
	if sh := a.shell(); sh != nil {
		sh.keepAgentGates(a.settings)
		if off {
			sh.agents.stopAll()
			sh.invalidate()
		}
	}
}

// setAIOff takes the AI chat out of the app, or brings it back as it was. Answers
// that are being written end.
func (a *app) setAIOff(off bool) {
	a.settings.AIOff = off
	a.settingsChanged()
	sh := a.shell()
	if sh == nil || !off {
		return
	}
	sh.ai.view.open, sh.ai.clearing = false, false
	for _, chat := range sh.ai.chats {
		if chat.busy() {
			sh.endAIAnswer(chat, "")
		}
	}
	sh.invalidate()
}

// agentServerCommand is what an agent starts.
func agentServerCommand(few bool) []string {
	command := []string{agentServerProgram(), "mcp", "serve"}
	if few {
		command = append(command, "--tools", "common")
	}
	return command
}

func fewAgentTools(command []string) bool { return slices.Contains(command, "--tools") }

// How an agent stands with the server.
const (
	agentMissing   = iota // it does not have it
	agentMoved            // it starts a file that is gone
	agentOtherCopy        // it starts another lazygitGo
	agentConnected
)

func agentStanding(command []string) int {
	if len(command) == 0 {
		return agentMissing
	}
	program := agentServerProgram()
	if command[0] == program {
		return agentConnected
	}
	there, err := filepath.EvalSymlinks(command[0])
	if err != nil {
		// A bare name is looked for on the PATH.
		if there, err = agentTools.Find(command[0]); err != nil {
			return agentMoved
		}
	}
	mine, err := filepath.EvalSymlinks(program)
	if err != nil {
		mine = program
	}
	if there == mine || runtime.GOOS == "windows" && strings.EqualFold(there, mine) {
		return agentConnected
	}
	return agentOtherCopy
}

// onAgent does something to an agent away from the UI thread, one at a time.
func (a *app) onAgent(agent agents.MCPAgent, wait time.Duration, work func(context.Context) error, after func(error)) {
	d := &a.agentDialog
	if d.busy[agent.ID] {
		return
	}
	d.busy[agent.ID] = true
	busy := d.busy
	safego.Go(func() {
		err := errors.New("lazygitGo could not finish this")
		defer func() {
			a.update(func() {
				delete(busy, agent.ID)
				after(err)
			})
			a.readAgentDialog()
		}()
		defer safego.Recover()
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		err = work(ctx)
	})
}

// repairAgent has an agent start this lazygitGo, with the tools it had.
func (a *app) repairAgent(agent agents.MCPAgent) {
	command := agentServerCommand(a.agentDialog.few)
	if at := slices.Index(agent.Command, "serve"); at > 0 {
		command = append(agentServerCommand(false), agent.Command[at+1:]...)
	}
	a.connectAgent(agent, command)
}

func (a *app) connectAgent(agent agents.MCPAgent, command []string) {
	tools := a.agentSettingsTools()
	added := a.agentDialog.added
	delete(a.agentDialog.trouble, agent.ID)
	a.onAgent(agent, agentProgramWait, func(ctx context.Context) error {
		return tools.ConnectMCP(ctx, agent.ID, command)
	}, func(err error) {
		if err != nil {
			// Nothing more is tried: its steps do the same by hand.
			d := &a.agentDialog
			d.page, d.guide, d.failed = agentPageConnect, agent.ID, err
			d.few = fewAgentTools(command) // in the steps too
			if !d.open {
				a.notify("error", trf("%s could not be connected", agent.Name), agentFailureText(err))
			}
			return
		}
		added[agent.ID] = true
	})
}

func (a *app) disconnectAgent(agent agents.MCPAgent) {
	added, tools := a.agentDialog.added, a.agentSettingsTools()
	delete(a.agentDialog.trouble, agent.ID)
	a.onAgent(agent, agentProgramWait, func(ctx context.Context) error {
		return tools.DisconnectMCP(ctx, agent.ID)
	}, func(err error) {
		if err != nil {
			a.notify("error", trf("%s could not be disconnected", agent.Name), agentFailureText(err))
			return
		}
		delete(added, agent.ID)
	})
}

func (a *app) tryAgent(agent agents.MCPAgent) {
	command, tools := slices.Clone(agent.Command), agentTools
	trouble := a.agentDialog.trouble
	delete(trouble, agent.ID)
	checked := false
	a.onAgent(agent, agentTryWait+agentCheckWait, func(ctx context.Context) error {
		first, cancel := context.WithTimeout(ctx, agentTryWait)
		defer cancel()
		if err := tryAgentServer(first, command); err != nil {
			return err
		}
		// The server is well. Whether the agent gets to it, it knows itself.
		err := tools.CheckMCP(ctx, agent.ID)
		if errors.Is(err, agents.ErrNoMCPCheck) || ctx.Err() != nil {
			return nil
		}
		checked = true
		if err != nil {
			return &agentCannotReach{err}
		}
		return nil
	}, func(err error) {
		if err != nil {
			trouble[agent.ID] = explainAgentTrouble(agent, err)
			return
		}
		text := tr("What it starts reaches this window. If the agent does not see the tools, start it again.")
		if checked {
			text = trf("%s itself reached this window. One that is open already has to be started again.", agent.Name)
		}
		a.notify("success", trf("The connection of %s works", agent.Name), text)
	})
}

// agentCannotReach is a server that works, but not for the agent.
type agentCannotReach struct{ error }

// agentTrouble is why an agent has no connection: in words, what to do about it,
// and what was said to lazygitGo.
type agentTrouble struct {
	what, do, said string
	// repair and start are buttons that do it.
	repair, start bool
}

func explainAgentTrouble(agent agents.MCPAgent, err error) agentTrouble {
	var refused *agentError
	var ended *agentServerEnded
	var alone *agentCannotReach
	said := shorten(redactDiagnostics(safeError(err)), 600)
	switch {
	case errors.As(err, &alone):
		return agentTrouble{what: trf("lazygitGo answers, but %s could not connect to it", agent.Name),
			do: trf("Start %s again. If that does not help, remove lazygitGo from it and add it again.", agent.Name), said: said, repair: true}
	case errors.As(err, &refused) && refused.Code == "disabled":
		return agentTrouble{what: tr("MCP is stopped"), do: tr("Start it: every call is refused until then."), start: true}
	case errors.As(err, &refused) && refused.Code == "no_foreground_client":
		return agentTrouble{what: tr("It reached no window of lazygitGo"),
			do: tr("It may run as another user, or with another data folder, than this window."), said: said}
	case errors.As(err, &refused) && refused.Code == "version_mismatch":
		return agentTrouble{what: tr("It starts another version of lazygitGo"), do: tr("Repair it to use this one, or restart lazygitGo after an update."), said: said, repair: true}
	case errors.Is(err, context.DeadlineExceeded):
		return agentTrouble{what: trf("No answer came within %d seconds", int(agentTryWait/time.Second)),
			do: tr("A virus scanner may be looking at the program for the first time. Test it again.")}
	case errors.As(err, &ended):
		return agentTrouble{what: tr("The program started, and ended without an answer"), do: tr("It may be an older lazygitGo without MCP. Repair it to use this one."), said: ended.said, repair: true}
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, exec.ErrNotFound), errors.Is(err, fs.ErrPermission):
		return agentTrouble{what: trf("This program cannot be started: %s", strings.Join(agent.Command[:min(1, len(agent.Command))], "")),
			do: tr("It was moved or removed, or may not be run. Repair it to use this lazygitGo."), said: said, repair: true}
	}
	return agentTrouble{what: trf("The connection of %s does not work", agent.Name), do: tr("Repair it, or start the agent again."), said: said, repair: true}
}

// agentFailureText says what went wrong, and what became of the settings.
func agentFailureText(err error) string {
	text := safeError(err)
	var failure *agents.MCPFailure
	if errors.As(err, &failure) {
		if failure.Kept != "" {
			return text + "\n" + trf("Your settings could not be put back. This is the copy made before: %s", failure.Kept)
		}
		text += "\n" + tr("Your settings are as they were.")
		if failure.Replaced != "" {
			text += "\n" + trf("What the file had in between is kept here, in case another program wrote to it: %s", failure.Replaced)
		}
	}
	return text
}

func (a *app) setAgentSkill(place agents.SkillPlace, on bool) {
	run := agents.MCPGuide.Take
	if on {
		run = agents.MCPGuide.Put
	}
	if err := run(place.Files); err != nil {
		a.notify("error", tr("lazygitGo skill"), safeError(err))
	}
	a.agentDialog.skill = agents.MCPGuide.Places()
}

// agentSteps is how to connect one by hand.
type agentSteps struct {
	kind  agents.Kind
	steps []string
	// text is what to copy, and shell says that it is a command.
	text  string
	shell bool
}

// agentGuides are the steps for the agents that are not on this computer or
// cannot be connected in one step, given those that were looked at.
func agentGuides(list []agents.MCPAgent, few bool, failed string) []agentSteps {
	command := agentServerCommand(few)
	put := tr("Put this into it. Keep what is there already.")
	again := tr("Start it again.")
	var guides []agentSteps
	for _, agent := range list {
		// Where the agent's own command failed, its file is left.
		if words := agents.MCPAddCommand(agent.ID, command); words != nil && agent.ID != failed && !agent.ByFile {
			guides = append(guides, agentSteps{agent.Kind, []string{trf("Install %s if it is not there yet.", agent.Name), tr("Run this in a terminal."), again}, shellLine(words), true})
		} else {
			guides = append(guides, agentSteps{agent.Kind, []string{trf("Open the file %s, or make it.", agent.File), put, again}, agents.MCPManual(agent.ID, command, agent.ByFile), false})
		}
	}
	return append(guides,
		agentSteps{agents.Kind{ID: "vscode", Name: "VS Code"}, []string{tr("Open the command palette and choose “MCP: Open User Configuration”."), put, tr("Choose Start above the entry.")}, agents.MCPEntry("servers", command, "type", "stdio"), false},
		agentSteps{agents.Kind{ID: "windsurf", Name: "Windsurf"}, []string{trf("Open the file %s, or make it.", filepath.FromSlash("~/.codeium/windsurf/mcp_config.json")), put, again}, agents.MCPEntry("mcpServers", command), false},
		agentSteps{agents.Kind{ID: "zed", Name: "Zed"}, []string{tr("Open Zed's settings.json."), put, tr("Look under Settings > AI > MCP Servers whether it runs.")}, agents.MCPEntry("context_servers", command), false})
}

// shellLine is a command to paste into a terminal.
func shellLine(words []string) string {
	line := make([]string, len(words))
	for i, word := range words {
		if line[i] = word; strings.Trim(word, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./:\\") == "" && (runtime.GOOS == "windows" || !strings.Contains(word, `\`)) {
			continue
		}
		if runtime.GOOS == "windows" {
			line[i] = `"` + word + `"`
		} else {
			line[i] = "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
		}
	}
	return strings.Join(line, " ")
}

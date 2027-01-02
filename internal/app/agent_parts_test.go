package app

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// agentWire is an agent's end of a server that runs.
type agentWire struct {
	t     *testing.T
	to    io.Writer
	heard chan map[string]any
}

// wireAgentTools starts `mcp serve` as an agent of the app has it, which was added
// with the common tools, or with all where usual says so.
func wireAgentTools(t *testing.T, bridge agentBridge, usual []string) *agentWire {
	t.Helper()
	look := agentToolsLook
	agentToolsLook = 10 * time.Millisecond
	server := bridge.server(agentGroups)
	followAgentTools(server, bridge.data, usual)
	in, to := io.Pipe()
	from, out := io.Pipe()
	wire := &agentWire{t, to, make(chan map[string]any, 20)}
	ended := make(chan struct{})
	go func() { defer close(ended); _ = server.Serve(context.Background(), in, out); out.Close() }()
	go func() {
		for lines := bufio.NewReader(from); ; {
			line, err := lines.ReadBytes('\n')
			if err != nil {
				return
			}
			var told map[string]any
			_ = json.Unmarshal(line, &told)
			wire.heard <- told
		}
	}()
	t.Cleanup(func() { to.Close(); <-ended; agentToolsLook = look })
	wire.say(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	wire.hear()
	wire.say(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	return wire
}

func (w *agentWire) say(line string) { _, _ = io.WriteString(w.to, line+"\n") }

func (w *agentWire) hear() map[string]any {
	w.t.Helper()
	select {
	case told := <-w.heard:
		return told
	case <-time.After(10 * time.Second):
		w.t.Fatal("nothing was heard")
		return nil
	}
}

// changed waits for word of other tools.
func (w *agentWire) changed() {
	w.t.Helper()
	if told := w.hear(); told["method"] != "notifications/tools/list_changed" {
		w.t.Fatalf("instead of a change: %v", told)
	}
}

func (w *agentWire) tools() (names []string) {
	w.t.Helper()
	w.say(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	result, _ := w.hear()["result"].(map[string]any)
	for _, tool := range result["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	return names
}

func TestAgentsHaveTheToolsThatAreTicked(t *testing.T) {
	withAgentPrograms(t, nil, nil)
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.settings.AgentLogs, a.settings.AgentSelection = false, false
	a.saveSettings()
	w.bridge.data = a.dataDir()
	wire := wireAgentTools(t, w.bridge, agentGroupsCommon)
	if names := wire.tools(); len(names) != 35 || len(names) != len(a.agentToolsOpen()) {
		t.Fatalf("before anything is ticked there are %d: %v", len(names), names)
	}

	a.openAgentDialog()
	a.agentDialog.page = agentPageTools
	w.until("the page", func() bool { return a.agentDialog.read && w.tt.HasText("Tick what agents may use") })
	w.screenshot("parts")
	tick := func(title string) {
		t.Helper()
		w.frame()
		if err := w.tt.ScrollIntoView("Agents may use: " + title); err != nil {
			t.Fatal(err)
		}
		w.click("Agents may use: " + title)
	}
	w.want(w.ask(w.bridge, "ask_user", `{"question":"Go on?"}`), agentAsking, "")

	tick("Pull requests, issues and CI")
	wire.changed()
	if names := wire.tools(); len(names) != 28 || slices.Contains(names, "get_issue") || !slices.Contains(names, "show_graph") || !slices.Contains(names, "get_task") {
		t.Errorf("without those of the server: %d, %v", len(names), names)
	}
	wire.say(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_issue","arguments":{"issue":"1"}}}`)
	if told := wire.hear(); told["error"] == nil {
		t.Errorf("a tool that is not there was called: %v", told)
	}
	// One that has not noticed is refused by the window.
	if answer := w.ask(w.bridge, "get_issue", `{"issue":"1"}`); answer.Error == nil || answer.Error.Code != "disabled" || !strings.Contains(answer.Error.Message, "Pull requests, issues and CI") {
		t.Errorf("the window says %+v", answer)
	}
	w.want(w.ask(w.bridge, "list_tasks", `{}`), agentDone, "")

	// What needs the user's leave gets it with the tick.
	tick("Troubleshooting")
	wire.changed()
	if !a.settings.AgentLogs || !slices.Contains(wire.tools(), "get_command_log") {
		t.Error("the command log is not there")
	}
	w.want(w.ask(w.bridge, "get_command_log", `{}`), agentDone, "")
	tick("Troubleshooting")
	wire.changed()
	if !a.settings.AgentLogs || a.agentPartTicked(agentGroupLogs) {
		t.Error("the AI chats lost the command log too, or agents still have it")
	}
	still := "Closed to agents. The AI chat can still read this, until you turn it off in Settings → Terminal."
	w.until("the card says who still reads it", func() bool { return w.tt.HasText(still) })
	if err := w.tt.ScrollIntoView(still); err != nil {
		t.Fatal(err)
	}
	w.screenshot("parts-still")
	w.want(w.ask(w.bridge, "get_command_log", `{}`), agentFailed, "disabled")
	// And the switch in Settings brings it back.
	a.setAgentPermission(&a.settings.AgentLogs, agentGroupLogs, true)
	wire.changed()
	w.until("the card is as before", func() bool { return !w.tt.HasText(still) })
	tick("What you have selected")
	wire.changed()
	w.want(w.ask(w.bridge, "get_selection", `{}`), agentDone, "")
	tick("What you have selected")
	wire.changed()
	if a.settings.AgentSelection {
		t.Error("the switch in Settings still says that agents see the selection")
	}

	// The recommended ones are a click away, and leave what the user lets be read.
	tick("Fill in")
	wire.changed()
	if a.agentPartsAsRecommended() || !w.tt.HasText("The agent's model gets Git commands and their output, without passwords and keys.") {
		t.Error("the dialog takes this for the recommended, or does not say what is read")
	}
	if err := w.tt.ScrollIntoView("Use the recommended"); err != nil {
		t.Fatal(err)
	}
	w.screenshot("parts-other")
	w.click("Use the recommended")
	wire.changed()
	w.until("the recommended ones", func() bool { return len(wire.toolsNow()) == 35 })
	if w.sees("Use the recommended") || !a.settings.AgentLogs || a.settings.AgentSelection {
		t.Errorf("command log %v, selection %v, or the button stays", a.settings.AgentLogs, a.settings.AgentSelection)
	}

	// What goes on in a part that closes ends.
	tick("Ask and review")
	wire.changed()
	w.s.agents.mu.Lock()
	for _, task := range w.s.agents.tasks {
		if !task.ended {
			t.Errorf("%s goes on", task.action)
		}
	}
	w.s.agents.mu.Unlock()

	// Nothing ticked is not the same as nothing chosen.
	for _, part := range agentParts {
		if a.agentPartTicked(part) {
			a.tickAgentPart(part, false)
		}
	}
	wire.changed()
	if kept := loadAppSettings(a.dataDir()).AgentTools; kept == nil || len(kept) != 0 {
		t.Errorf("kept as %v", kept)
	}
	w.until("only the tasks", func() bool { return slices.Equal(wire.toolsNow(), []string{"get_task", "cancel_task", "list_tasks"}) })

	a.tickAgentPart(agentGroupShow, true)
	wire.changed()
	a.setMCPOff(true)
	wire.changed()
	if names := wire.tools(); len(names) != 0 {
		t.Errorf("turned off there are %v", names)
	}
}

// toolsNow are the tools, past any word of a change on the way.
func (w *agentWire) toolsNow() (names []string) {
	w.say(`{"jsonrpc":"2.0","id":9,"method":"tools/list"}`)
	for {
		told := w.hear()
		result, ok := told["result"].(map[string]any)
		if !ok {
			continue
		}
		for _, tool := range result["tools"].([]any) {
			names = append(names, tool.(map[string]any)["name"].(string))
		}
		return names
	}
}

func TestAnAgentAddedWithAllToolsKeepsThemUntilTheUserTicks(t *testing.T) {
	a := &app{}
	if a.agentPartTicked(agentGroupPrepare) || !a.agentPartTicked(agentGroupFind) || !a.agentPartTicked(agentGroupTasks) {
		t.Error("at first it is not the common ones")
	}
	a.agentDialog.list = []agents.MCPAgent{{Command: agentServerCommand(false)}}
	if !a.agentPartTicked(agentGroupPrepare) || a.agentPartTicked(agentGroupLogs) {
		t.Error("the dialog does not show what the agent has")
	}
	a.tickAgentPart(agentGroupFind, false)
	if !a.agentPartTicked(agentGroupPrepare) || a.agentPartTicked(agentGroupFind) || slices.Contains(agentGroupsCommon, agentGroupPrepare) || !slices.Contains(agentParts, agentGroupFind) {
		t.Errorf("one tick changed others: %v", a.settings.AgentTools)
	}

	data := t.TempDir()
	count := func(usual []string, settings string) (n int) {
		if settings != "" {
			if err := os.WriteFile(filepath.Join(data, settingsFile), []byte(settings), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		server := newAgentBridge(data).server(agentGroups)
		followAgentTools(server, data, usual)
		for _, tool := range server.Tools {
			if server.Offered(tool.Name) {
				n++
			}
		}
		return n
	}
	for _, one := range []struct {
		usual    []string
		settings string
		want     int
	}{
		{agentGroups, "", 50}, {agentGroupsCommon, "", 35}, {agentGroups, `{"agentTools":null}`, 50},
		{agentGroups, `{"agentLogs":true,"agentSelection":true,"agentWorkbench":true}`, 60}, {agentGroupsCommon, `{"agentSelection":true}`, 36},
		{agentGroups, `{"agentTools":["ask"]}`, 11}, {agentGroupsCommon, `{"agentTools":["ask"]}`, 11},
		{agentGroups, `{"agentTools":["ask","workbench"]}`, 11}, {agentGroups, `{"agentTools":["ask","workbench"],"agentWorkbench":true}`, 14},
	} {
		if got := count(one.usual, one.settings); got != one.want {
			t.Errorf("%v with %s: %d, want %d", one.usual, one.settings, got, one.want)
		}
	}
}

// A settings file that cannot be read opens nothing that the user closed.
func TestAgentToolsStayAsTheyWereWhileTheSettingsCannotBeRead(t *testing.T) {
	data := t.TempDir()
	file := filepath.Join(data, settingsFile)
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tasks := []string{"get_task", "cancel_task", "list_tasks"}
	asks := 11

	write(`{"agentTools":["ask"]}`)
	wire := wireAgentTools(t, newAgentBridge(data), agentGroups)
	if names := wire.tools(); len(names) != asks {
		t.Fatalf("there are %v", names)
	}
	for _, broken := range []string{"", `{"agentTools":["ask"`, `{"agentTools":7}`} {
		write(broken)
		time.Sleep(5 * agentToolsLook)
		if names := wire.tools(); len(names) != asks {
			t.Errorf("with %q there are %v", broken, names)
		}
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if names := wire.tools(); len(names) != asks {
		t.Errorf("without the file there are %v", names)
	}
	write(`{"agentTools":[]}`)
	wire.changed()
	if names := wire.tools(); !slices.Equal(names, tasks) {
		t.Errorf("read again there are %v", names)
	}

	// Nor does one that was broken from the start, and it is read once it is whole.
	write(`{"agentTools":["ask"`)
	late := wireAgentTools(t, newAgentBridge(data), agentGroups)
	if names := late.tools(); !slices.Equal(names, tasks) {
		t.Errorf("broken from the start there are %v", names)
	}
	write(`{"agentTools":["ask"]}`)
	late.changed()
	if names := late.tools(); len(names) != asks {
		t.Errorf("whole again there are %v", names)
	}
}

package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/datadir"
	"github.com/FleetingEcho/lazygitGo/internal/mcpserver"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// `lazygitgo mcp serve` is what a coding agent starts to use the app. It passes
// each call to the open window, over the socket of `notification show`, and
// decides nothing itself: what is allowed is the window's to say.

const mcpUsage = `usage:
  lazygitgo mcp serve [--tools show,logs]
      let a coding agent use the open window, over MCP on its standard input
      and output. Agents start it themselves; Settings > Terminal has the lines
      for their configuration, and the switch that allows it.
`

const mcpInstructions = "lazygitGo is a Git app the user has open on this computer. " +
	"Use these tools to show them something in it, or to read what it recorded; do Git work with your own tools. " +
	"Calls answer within 10 seconds. If the answer has a task_id, the work goes on: call get_task to see how it ends. " +
	"Status opened means the page is on screen, queued that the user still has to accept it, waiting_for_user that they are being asked. " +
	"Do not repeat a call that is queued or waiting."

// agentVersion is shown to the client.
func agentVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "dev"
}

func runMCPCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) (code int, handled bool) {
	// The word alone is a folder to open.
	if len(args) < 2 || args[0] != "mcp" {
		return 0, false
	}
	if len(args) == 2 && slices.Contains([]string{"help", "--help", "-h"}, args[1]) {
		stdout, _, done := commandOutput(stdout, stderr)
		defer done()
		fmt.Fprint(stdout, mcpUsage)
		return 0, true
	}
	wrong := func(reason string) (int, bool) {
		_, stderr, done := commandOutput(stdout, stderr)
		defer done()
		fmt.Fprintf(stderr, "%s\n%s", reason, mcpUsage)
		return 2, true
	}
	if args[1] != "serve" {
		return wrong("there is no mcp " + args[1])
	}
	words, err := (cliCommand{name: "mcp serve", values: []string{"tools"}}).read(args[2:])
	if err != nil {
		return wrong(err.Error())
	}
	groups := agentGroups
	if given, ok := words.last("tools"); ok {
		groups = strings.FieldsFunc(given, func(r rune) bool { return r == ',' || r == ' ' })
		for _, group := range groups {
			if !slices.Contains(agentGroups, group) {
				return wrong("there is no group of tools " + group + " (expected " + strings.Join(agentGroups, ", ") + ")")
			}
		}
	}
	data, err := datadir.ResolveDataDir("")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1, true
	}
	// It mostly waits, so it need not hold on to much.
	debug.SetGCPercent(20)
	debug.FreeOSMemory()
	if err := newAgentBridge(data).server(groups).Serve(context.Background(), stdin, stdout); err != nil {
		fmt.Fprintln(stderr, err)
		return 1, true
	}
	return 0, true
}

// agentBridge carries the calls of one agent to the window.
type agentBridge struct {
	data   string
	caller agentCaller
}

func newAgentBridge(data string) agentBridge {
	folder, _ := os.Getwd()
	return agentBridge{data, agentCaller{Session: rand.Text(), Folder: folder, Pane: os.Getenv(termhost.PaneVariable)}}
}

func (b agentBridge) server(groups []string) *mcpserver.Server {
	server := &mcpserver.Server{Name: "lazygitgo", Version: agentVersion(), Instructions: mcpInstructions}
	for _, action := range agentActions() {
		if action.group != agentGroupTasks && !slices.Contains(groups, action.group) {
			continue
		}
		server.Tools = append(server.Tools, mcpserver.Tool{Name: action.name, Description: action.help, InputSchema: action.input,
			Annotations: &mcpserver.Annotations{ReadOnly: action.reads}})
	}
	server.Call = func(ctx context.Context, tool string, arguments json.RawMessage) (string, bool) {
		answer := b.ask(ctx, tool, arguments)
		var text strings.Builder
		out := json.NewEncoder(&text)
		out.SetEscapeHTML(false)
		if err := out.Encode(answer); err != nil {
			return err.Error(), true
		}
		return strings.TrimSpace(text.String()), answer.Status == agentFailed
	}
	return server
}

// ask has the window carry a call out. It answers in time even when the window
// does not.
func (b agentBridge) ask(ctx context.Context, tool string, arguments json.RawMessage) agentAnswer {
	wait := agentAnswerWait
	if tool == "get_task" {
		wait += agentWaitMost * time.Second
	}
	until := time.Now().Add(wait)
	ctx, cancel := context.WithDeadline(ctx, until.Add(time.Second))
	defer cancel()
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", noticeCommandSocket(b.data))
	if err != nil {
		return agentRefusal("no_foreground_client", "lazygitGo has no open window; ask the user to open it")
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	ask := noticeCommand{Agent: &agentRequest{Version: agentWireVersion, Action: tool, Args: arguments, Caller: b.caller, Until: until.UnixMilli()}}
	var answer agentAnswer
	if err = json.NewEncoder(conn).Encode(ask); err == nil {
		err = json.NewDecoder(conn).Decode(&answer)
	}
	switch {
	case ctx.Err() != nil:
		return agentRefusal("busy", "the window did not answer in time")
	case err != nil:
		return agentRefusal("no_foreground_client", "lazygitGo closed before it answered")
	case answer.Status == "":
		return agentRefusal("version_mismatch", "the open lazygitGo is another version; the user has to restart it")
	}
	return answer
}

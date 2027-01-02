package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/datadir"
	"github.com/FleetingEcho/lazygitGo/internal/mcpserver"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// `lazygitgo mcp serve` is what a coding agent starts to use the app. It passes
// each call to the open window, over the socket of `notification show`, and
// decides nothing itself: what is allowed is the window's to say.

const mcpUsage = `usage:
  lazygitgo mcp serve [--tools common | show,find,workbench,app,logs,guard,prepare,ask]
      let a coding agent use the open window, over MCP on its standard input
      and output. Agents start it themselves; MCP at the bottom of the home page
      adds it to them, and has the switch that allows it.
      What is ticked under Tools in MCP decides which tools there are, with
      --tools only those of its groups. Until something is ticked, common is
      show,find,ask and get_selection, and all are there without --tools. The
      command log, the Workbench and the selection need the user's leave.
`

const mcpInstructions = "lazygitGo is a Git app the user has open on this computer. " +
	"Use these tools to show them something in it, or to read what it recorded; do Git work with your own tools. " +
	mcpHowTo

const mcpHowTo = "repo is the full path of a repository; leave it out for the one you were started in. note is a short plain text shown to the user beside the page. " +
	"where is panel, at the right of the terminals, or tab. Set it to panel whenever the user asks for the right or side panel, also while they are on another page. " +
	"Leave it out if they do not say where: a page then opens in the panel while they are at the terminals. " +
	"shown_in tells where it opened. requested_line means that the line you asked for is not there: the page is at line, or at none without it. " +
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
	groups, within := agentGroups, agentGroups
	if given, ok := words.last("tools"); ok {
		groups = strings.FieldsFunc(given, func(r rune) bool { return r == ',' || r == ' ' })
		for _, group := range groups {
			if group != "common" && !slices.Contains(agentGroups, group) {
				return wrong("there is no group of tools " + group + " (expected " + strings.Join(agentGroups, ", ") + ")")
			}
		}
		if at := slices.Index(groups, "common"); at >= 0 {
			groups = slices.Replace(groups, at, at+1, agentGroupsCommon...)
		}
		// The app adds agents with common, which goes by what is ticked there.
		if given != "common" {
			within = groups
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
	server := newAgentBridge(data).server(within)
	followAgentTools(server, data, groups)
	if err := server.Serve(context.Background(), stdin, stdout); err != nil {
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
	var name atomic.Pointer[string]
	server := agentServer(mcpInstructions, func(action agentAction) bool {
		return action.group == agentGroupTasks || slices.Contains(groups, action.group) || slices.Contains(groups, action.name)
	}, func(ctx context.Context, tool string, arguments json.RawMessage) agentAnswer {
		from := b
		if client := name.Load(); client != nil {
			from.caller.Agent = *client
		}
		return from.ask(ctx, tool, arguments)
	})
	server.Greet = func(client string) { name.Store(&client) }
	return server
}

// agentServer has the tools that offered lets through, and answers with ask.
func agentServer(instructions string, offered func(agentAction) bool, ask func(context.Context, string, json.RawMessage) agentAnswer) *mcpserver.Server {
	server := &mcpserver.Server{Name: "lazygitgo", Version: agentVersion(), Instructions: instructions}
	for _, action := range agentActions() {
		if !offered(action) {
			continue
		}
		server.Tools = append(server.Tools, mcpserver.Tool{Name: action.name, Description: action.help, InputSchema: action.input,
			Annotations: &mcpserver.Annotations{ReadOnly: action.reads}})
	}
	server.Call = func(ctx context.Context, tool string, arguments json.RawMessage) (string, bool) {
		answer := ask(ctx, tool, arguments)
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

func (b agentBridge) dial(ctx context.Context) (net.Conn, error) {
	return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", noticeCommandSocket(b.data))
}

// allowed says whether the user lets agents use the app once it has opened, without
// the app.
func (b agentBridge) allowed() bool {
	content, err := os.ReadFile(filepath.Join(b.data, settingsFile))
	var kept struct {
		AgentControl bool   `json:"agentControl"`
		AtStart      string `json:"agentControlAtStart"`
		MCPOff       bool   `json:"mcpOff"`
	}
	return err == nil && json.Unmarshal(content, &kept) == nil && mcpAtStart(kept.AgentControl, kept.AtStart) && !kept.MCPOff
}

// start opens the app. It is there for open_repository only: anything else is of
// no use to a user who has no window open.
func (b agentBridge) start() error {
	command := exec.Command(agentServerProgram())
	if err := command.Start(); err != nil {
		return err
	}
	go func() { _ = command.Wait() }()
	return nil
}

// agentCallTime is how long a caller waits for the answer.
func agentCallTime(tool string) time.Duration {
	if tool == "get_task" {
		return agentAnswerWait + agentWaitMost*time.Second
	}
	return agentAnswerWait
}

// ask has the window carry a call out. It answers in time even when the window
// does not.
func (b agentBridge) ask(ctx context.Context, tool string, arguments json.RawMessage) agentAnswer {
	until := time.Now().Add(agentCallTime(tool))
	ctx, cancel := context.WithDeadline(ctx, until.Add(time.Second))
	defer cancel()
	const starting = "lazygitGo is starting; call open_repository again in a few seconds"
	started := false
	conn, err := b.dial(ctx)
	if err != nil && tool == "open_repository" && b.allowed() && b.start() == nil {
		started = true
		for err != nil && ctx.Err() == nil && time.Until(until) > 2*time.Second {
			time.Sleep(100 * time.Millisecond)
			conn, err = b.dial(ctx)
		}
		if err != nil {
			return agentRefusal("no_foreground_client", starting)
		}
	}
	if err != nil {
		if b.allowed() {
			return agentRefusal("no_foreground_client", "lazygitGo is closed; open_repository starts it")
		}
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
	case started && answer.Error != nil && answer.Error.Code == "busy":
		return agentRefusal("busy", starting)
	case answer.Status == "":
		return agentRefusal("version_mismatch", "the open lazygitGo is another version; the user has to restart it")
	}
	return answer
}

package app

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestAgentOnAnotherMachineHasItsRepositoryOnly(t *testing.T) {
	w := newAgentWindow(t)
	folder, err := os.MkdirTemp("", "gate")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(folder) })
	listener, err := net.Listen("unix", filepath.Join(folder, "s"))
	if err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan struct{})
	go func() { defer close(served); w.s.serveAgents(ctx, listener, w.root, t.TempDir()) }()
	conn, err := net.Dial("unix", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	answers := json.NewDecoder(conn)
	type reply struct {
		Result struct {
			Tools   []struct{ Name string }
			Content []struct{ Text string }
		}
		Error *struct{ Message string }
	}
	say := func(method string, params any) reply {
		t.Helper()
		if err := json.NewEncoder(conn).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}); err != nil {
			t.Fatal(err)
		}
		got := make(chan reply, 1)
		go func() {
			var one reply
			_ = answers.Decode(&one)
			got <- one
		}()
		var one reply
		w.until(method, func() bool {
			select {
			case one = <-got:
				return true
			default:
				return false
			}
		})
		return one
	}
	call := func(tool, arguments string) agentAnswer {
		t.Helper()
		one := say("tools/call", map[string]any{"name": tool, "arguments": json.RawMessage(arguments)})
		var answer agentAnswer
		if one.Error != nil || len(one.Result.Content) == 0 || json.Unmarshal([]byte(one.Result.Content[0].Text), &answer) != nil {
			t.Fatalf("%s: %+v", tool, one)
		}
		return answer
	}
	var names []string
	for _, tool := range say("tools/list", nil).Result.Tools {
		names = append(names, tool.Name)
	}
	for _, name := range []string{"show_graph", "ask_user", "get_task", "create_checkpoint"} {
		if !slices.Contains(names, name) {
			t.Errorf("%s is missing", name)
		}
	}
	for _, name := range []string{"open_repository", "list_repositories", "set_setting", "set_safety_journal", "get_command_log", "get_selection", "prepare_hook"} {
		if slices.Contains(names, name) {
			t.Errorf("%s is offered", name)
		}
		// Nor by a caller that knows of it.
		answer := w.s.answerAgent(t.Context(), agentRequest{Version: agentWireVersion, Action: name, Until: time.Now().Add(time.Second).UnixMilli(), Caller: agentCaller{Session: "x", bound: w.root}})
		if answer.Error == nil || answer.Error.Code != "unsupported" {
			t.Errorf("%s: %+v", name, answer)
		}
	}
	w.want(call("show_graph", `{}`), agentDone, "")
	w.want(call("list_annotations", `{"repo":`+strconvQuote(w.root)+`}`), agentDone, "")
	w.want(call("list_annotations", `{"repo":"/somewhere/else"}`), agentFailed, "denied")

	// A request over the local socket cannot say that it is bound, or free itself.
	var ask agentRequest
	if err := json.Unmarshal([]byte(`{"caller":{"session":"x","bound":"/","own":true}}`), &ask); err != nil || ask.Caller.bound != "" || ask.Caller.own {
		t.Errorf("caller: %+v %v", ask.Caller, err)
	}
	cancel()
	select {
	case <-served:
	case <-time.After(10 * time.Second):
		t.Error("the agents were not let go")
	}
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Error("the agent is still connected")
	}
}

type gateClient struct {
	remoteWorkspaceClient
	asked chan string
}

func (g gateClient) ListenForAgents(ctx context.Context, id string) (net.Listener, error) {
	g.asked <- id
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestAgentGateFollowsItsSwitch(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	location, err := workspace.Parse("ssh://devbox/srv/app")
	if err != nil {
		t.Fatal(err)
	}
	client := gateClient{asked: make(chan string, 4)}
	conn := &remoteTerminalConn{client: client, mark: "TERMINAL1"}
	w.s.addAgentGate(conn, location)
	gate := w.s.agents.gates[conn]
	if gate.close != nil {
		t.Fatal("it is open before anybody allowed it")
	}
	a.allowAgentHost("devbox", true)
	if id := <-client.asked; id != "TERMINAL1" || gate.close == nil {
		t.Fatalf("asked for %q", id)
	}
	if hosts := w.s.agentHosts(a.settings); len(hosts) != 1 || hosts[0].id != "devbox" {
		t.Errorf("hosts: %v", hosts)
	}
	a.allowAgentHost("devbox", false)
	if gate.close != nil {
		t.Error("it is still open")
	}
	a.allowAgentHost("devbox", true)
	<-client.asked
	off := a.settings
	off.AgentControl = false
	w.s.keepAgentGates(off)
	if gate.close != nil {
		t.Error("it stays open without agents")
	}
	w.s.keepAgentGates(a.settings)
	<-client.asked
	a.setMCPOff(true)
	if gate.close != nil {
		t.Error("it stays open with MCP turned off")
	}
	if !strings.Contains(agentRemoteConfiguration(), "lazygitgo/mcp") || strings.Count(agentClaudeRemote, "'") != 2 {
		t.Error("the lines for the agent are wrong")
	}
}

type noSocketsClient struct{ remoteWorkspaceClient }

func (noSocketsClient) ListenForAgents(context.Context, string) (net.Listener, error) {
	return nil, sshworkspace.ErrNoSockets
}

// A container has no SSH server to blame.
func TestAgentGateSaysWhatIsInTheWay(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	for host, want := range map[string]string{
		"devbox": "The SSH server does not allow forwarding",
		sshworkspace.ContainerProfile("docker", "web").ID: "The socket for agents could not be opened in the container",
	} {
		conn := &remoteTerminalConn{client: noSocketsClient{}, mark: "TERMINAL1"}
		w.s.addAgentGate(conn, workspace.Location{Kind: workspace.SSH, ProfileID: host, Root: "/srv/app"})
		a.allowAgentHost(host, true)
		w.until("why agents on "+host+" cannot get in", func() bool { return w.s.agentGateFailure(host) != "" })
		if said := w.s.agentGateFailure(host); !strings.HasPrefix(said, want) {
			t.Errorf("%s: %q", host, said)
		}
	}
}

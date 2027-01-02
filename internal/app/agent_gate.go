package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/mcpserver"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// The way in for a coding agent on an SSH host or in a container. The app
// listens there, for each of its terminals, on a socket that its own connection
// passes on, and speaks MCP itself: the host only has a script that carries the
// bytes. Such an agent has the terminal's repository and nothing else, since the
// app cannot know who else can start programs there.

const (
	agentGateAgents = 6
	agentGateWait   = 30 * time.Second
)

// agentGate is a remote terminal, and the way in from it if there is one.
type agentGate struct {
	conn *remoteTerminalConn
	// host is the ID of the connection's profile, and repo the terminal's
	// repository.
	host, repo string
	// close ends it, nil while it is shut.
	close  context.CancelFunc
	failed string
}

type agentListener interface {
	ListenForAgents(ctx context.Context, id string) (net.Listener, error)
}

// reachable says whether an agent on another machine may use the action. Its
// programs run there, not here, and the settings and logs of this computer are
// none of its business.
func (action agentAction) reachable() bool {
	switch action.group {
	case agentGroupApp, agentGroupLogs, agentGroupWorkbench:
		return false
	}
	// The one opens what is on this computer, and what the other writes would run
	// here.
	switch action.name {
	case "open_repository", "prepare_hook", agentTerminalsTool, "show_terminal":
		return false
	}
	return true
}

func agentHostAllowed(settings appSettings, host string) bool {
	return settings.mcpOn() && slices.Contains(settings.AgentHosts, host)
}

// addAgentGate notes a remote terminal that has just connected.
func (sh *shell) addAgentGate(conn *remoteTerminalConn, location workspace.Location) {
	d := &sh.agents
	gate := &agentGate{conn: conn, host: location.ProfileID, repo: location.String()}
	if d.gates == nil {
		d.gates = map[*remoteTerminalConn]*agentGate{}
	}
	d.gates[conn] = gate
	conn.afterClose(func() {
		sh.postMain(func() {
			gate.shut()
			delete(d.gates, conn)
		})
	})
	sh.keepAgentGates(*sh.currentSettings())
}

// keepAgentGates opens and shuts them as the settings now have it.
func (sh *shell) keepAgentGates(settings appSettings) {
	for _, gate := range sh.agents.gates {
		switch allowed := agentHostAllowed(settings, gate.host); {
		case allowed && gate.close == nil:
			sh.openAgentGate(gate)
		case !allowed:
			gate.shut()
			gate.failed = ""
		}
	}
}

func (gate *agentGate) shut() {
	if gate.close != nil {
		gate.close()
		gate.close = nil
	}
}

func (sh *shell) openAgentGate(gate *agentGate) {
	client, ok := gate.conn.client.(agentListener)
	if !ok {
		return
	}
	data := sh.sharedDataDir()
	ctx, cancel := context.WithCancel(context.Background())
	gate.close, gate.failed = cancel, ""
	go func() {
		defer safego.Recover()
		opening, opened := context.WithTimeout(ctx, agentGateWait)
		listener, err := client.ListenForAgents(opening, gate.conn.mark)
		opened()
		if err != nil {
			sh.postMain(func() {
				// Only here: ended before, it looks shut, and nobody hears why.
				defer cancel()
				if ctx.Err() == nil {
					if gate.failed = safeError(err); errors.Is(err, sshworkspace.ErrNoSockets) {
						gate.failed = tr("The SSH server does not allow forwarding, so agents there cannot reach lazygitGo.")
						if _, container := sshworkspace.ContainerProfileFromID(gate.host); container {
							gate.failed = tr("The socket for agents could not be opened in the container, so agents there cannot reach lazygitGo.")
						}
					}
					sh.invalidate()
				}
			})
			return
		}
		defer cancel()
		sh.serveAgents(ctx, listener, gate.repo, data)
	}()
}

// serveAgents speaks with the agents that come to a listener, until ctx ends or
// the connection does.
func (sh *shell) serveAgents(ctx context.Context, listener net.Listener, repo, data string) {
	var agents sync.WaitGroup
	defer agents.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	closing := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { defer close(closing); _ = listener.Close() })
	defer func() {
		if stop() {
			_ = listener.Close()
		} else {
			<-closing
		}
	}()
	places := make(chan struct{}, agentGateAgents)
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		select {
		case places <- struct{}{}:
		default:
			_ = conn.Close()
			continue
		}
		agents.Go(func() {
			defer safego.Recover()
			defer func() { <-places }()
			defer conn.Close()
			defer context.AfterFunc(ctx, func() { conn.Close() })()
			_ = sh.remoteAgentServer(repo, data).Serve(ctx, conn, conn)
		})
	}
}

const mcpRemoteInstructions = "lazygitGo is a Git app on the user's own computer, connected to this machine. " +
	"It uses the repository of this terminal only. " + mcpHowTo

// remoteAgentServer is `mcp serve` for one agent on another machine.
func (sh *shell) remoteAgentServer(repo, data string) *mcpserver.Server {
	caller := agentCaller{Session: rand.Text(), Folder: repo, bound: repo}
	var name atomic.Pointer[string]
	server := agentServer(mcpRemoteInstructions, func(action agentAction) bool { return action.reachable() },
		func(ctx context.Context, tool string, arguments json.RawMessage) agentAnswer {
			who := caller
			if client := name.Load(); client != nil {
				who.Agent = *client
			}
			return sh.answerAgent(ctx, agentRequest{Version: agentWireVersion, Action: tool, Args: arguments, Caller: who, Until: time.Now().Add(agentCallTime(tool)).UnixMilli()})
		})
	followAgentTools(server, data, agentGroups)
	server.Greet = func(client string) { name.Store(&client) }
	return server
}

// boundTarget is the repository of an agent on another machine. It may name it by
// the path it has there.
func (c *agentCall) boundTarget(name string) (agentTarget, error) {
	location, err := workspace.Parse(c.who.bound)
	if err != nil {
		return agentTarget{}, err
	}
	if name != "" && cleanRepoPath(name) != cleanRepoPath(c.who.bound) && strings.TrimRight(name, "/") != location.Root {
		return agentTarget{}, agentFail("denied", "an agent on another machine can use the repository of its own terminal only: %s", location.Root)
	}
	found := agentTarget{path: c.who.bound}
	err = c.onMain(func() error {
		if found.tab = c.shell.tabForPath(c.who.bound, nil); found.tab == nil {
			return agentFail("repo_not_found", "the repository of this terminal is no longer open in lazygitGo")
		}
		return nil
	})
	return found, err
}

// agentHost is a connection in the settings.
type agentHost struct{ id, name string }

// agentHosts are the connections with an open repository, and those allowed.
func (sh *shell) agentHosts(settings appSettings) []agentHost {
	var hosts []agentHost
	add := func(id string) {
		if id == "" || slices.ContainsFunc(hosts, func(host agentHost) bool { return host.id == id }) {
			return
		}
		name := id
		if profile, ok := sshworkspace.ContainerProfileFromID(id); ok {
			name = profile.Container + " (" + profile.Engine + ")"
		} else if at := slices.IndexFunc(settings.SSHProfiles, func(profile sshworkspace.Profile) bool { return profile.ID == id }); at >= 0 {
			name = cmp.Or(settings.SSHProfiles[at].Name, settings.SSHProfiles[at].Host)
		}
		hosts = append(hosts, agentHost{id, name})
	}
	for _, t := range sh.allTabs() {
		if location, err := workspace.Parse(t.path()); err == nil && location.IsRemote() {
			add(location.ProfileID)
		}
	}
	for _, id := range settings.AgentHosts {
		add(id)
	}
	return hosts
}

// agentGateFailure is why agents on a host cannot get in, "" if they can.
func (sh *shell) agentGateFailure(host string) string {
	for _, gate := range sh.agents.gates {
		if gate.host == host && gate.failed != "" {
			return gate.failed
		}
	}
	return ""
}

func (a *app) allowAgentHost(id string, on bool) {
	hosts := slices.DeleteFunc(slices.Clone(a.settings.AgentHosts), func(host string) bool { return host == id })
	if on {
		hosts = append(hosts, id)
	}
	a.settings.AgentHosts = hosts
	a.settingsChanged()
	a.shell().keepAgentGates(a.settings)
}

// agentHostSettings is which other machines' agents may come in.
func (a *app) agentHostSettings() {
	sh := a.shell()
	if sh == nil {
		return
	}
	settingRow("On other machines", "An agent in a terminal of an SSH host or a container can use the repository of that terminal, over the app's own connection. It gets no other repository, no settings and no logs.", func() {
		ui.DynamicOn(live(func() string {
			var key strings.Builder
			for _, host := range sh.agentHosts(a.settings) {
				key.WriteString(host.id + "\x00" + host.name + "\x00")
			}
			return key.String()
		}), func(string) {
			hosts := sh.agentHosts(a.settings)
			if len(hosts) == 0 {
				mutedNote(tr("Open a repository on an SSH host or in a container to choose it here."))
				return
			}
			ui.Column().Style(s.Gap(8)).Children(func() {
				for _, host := range hosts {
					ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
						value := bindFunc(func() bool { return slices.Contains(a.settings.AgentHosts, host.id) }, func(on bool) { a.allowAgentHost(host.id, on) })
						recordedInput(ui.Switch(value, "")).Label(trf("Let agents on %s use lazygitGo", host.name))
						ui.Text(host.name).Style(s.SingleLine(true), smallText(1))
						ui.DynamicOn(live(func() string { return sh.agentGateFailure(host.id) }), func(failure string) {
							if failure != "" {
								ui.Text(failure).Style(s.TextColor(s.Palette.Warning), smallText(1))
							}
						})
					})
				}
			})
		})
	})
	ui.Show(liveBool(func() bool { return len(a.settings.AgentHosts) > 0 }), func() {
		settingRow("Connect an agent there", "Add this once to the agent on that machine. It needs Python 3 there, except in a container. Start the agent in a terminal of lazygitGo.", func() {
			a.copyForAgents(agentClaudeRemote, agentRemoteConfiguration())
		})
	})
}

const agentClaudeRemote = "claude mcp add --scope user lazygitgo -- sh -c '" + sshworkspace.AgentCommand + "'"

func agentRemoteConfiguration() string {
	return agentConfiguration("sh", "-c", sshworkspace.AgentCommand)
}

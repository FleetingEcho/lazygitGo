package sshworkspace

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"
)

// agentScript connects a coding agent on the host to the app.
//
//go:embed agent.sh
var agentScript string

// AgentCommand is how an agent on a host starts the script, whoever it runs as.
const AgentCommand = `exec sh "$HOME/.cache/lazygitgo/mcp"`

// HelperVariable tells the commands in a container where the helper is.
const HelperVariable = "LAZYGITGO_HELPER"

// agentSetup makes sure of the folder for the socket, which only this user may
// enter, and puts the script in place.
const agentSetup = `umask 077
folder=/tmp/lazygitgo-$(id -u)
mkdir "$folder" 2>/dev/null
id=$1 script=$2
set -- $(ls -ldn "$folder")
case $1:$3 in drwx------*:"$(id -u)") ;; *) echo "$folder is not private" >&2; exit 1 ;; esac
rm -f "$folder/$id.mcp"
at=$HOME/.cache/lazygitgo
mkdir -p "$at" && printf "helper='%s'\n%s" "$` + HelperVariable + `" "$script" >"$at/mcp.$$" && mv -f "$at/mcp.$$" "$at/mcp" || exit 1
printf 'folder:%s:' "$folder"`

var (
	terminalID  = regexp.MustCompile(`^[0-9A-Za-z]{8,64}$`)
	agentFolder = regexp.MustCompile(`folder:(/tmp/lazygitgo-[0-9]+):`)
)

// ErrNoSockets means the other side passes no sockets on. For an SSH server,
// AllowStreamLocalForwarding, AllowTcpForwarding and DisableForwarding of its
// settings decide; in a container, the helper could not listen there.
var ErrNoSockets = errors.New("the host does not pass on the socket for coding agents")

// ListenForAgents takes the connections of coding agents in the terminal with that
// ID: over a socket on the host, passed on by this connection. It opens no port.
func (c *Client) ListenForAgents(ctx context.Context, id string) (net.Listener, error) {
	if !terminalID.MatchString(id) {
		return nil, fmt.Errorf("not a terminal: %q", id)
	}
	result, err := c.Run(ctx, "/", "sh", "-c", agentSetup, "sh", id, strings.ReplaceAll(agentScript, "\r\n", "\n"))
	if err != nil {
		return nil, fmt.Errorf("prepare the host for coding agents: %w", err)
	}
	folder := agentFolder.FindStringSubmatch(string(result.Output))
	if folder == nil {
		return nil, errors.New("prepare the host for coding agents: no folder")
	}
	name := folder[1] + "/" + id + ".mcp"
	listener, err := openCancelable(ctx, func() (net.Listener, error) { return c.ssh.ListenUnix(name) }, func(listener net.Listener) {
		if listener != nil {
			_ = listener.Close()
		}
	})
	if err != nil {
		if ctx.Err() == nil && c.alive() {
			err = ErrNoSockets
		}
		return nil, err
	}
	return &agentListener{Listener: listener, client: c, name: name}, nil
}

func (c *Client) alive() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

// agentListener leaves no socket behind.
type agentListener struct {
	net.Listener
	client *Client
	name   string
	once   sync.Once
}

func (l *agentListener) Close() error {
	err := net.ErrClosed
	l.once.Do(func() {
		err = l.Listener.Close()
		if l.client.alive() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _ = l.client.Run(ctx, "/", "rm", "-f", l.name)
		}
	})
	return err
}

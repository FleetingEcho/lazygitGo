package sshworkspace_test

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// testOpenSSHAgents has an agent on a host with OpenSSH reach the app.
func testOpenSSHAgents(t *testing.T, ctx context.Context, client *sshworkspace.Client) {
	run := func(script string) string {
		result, err := client.Run(ctx, "/", "sh", "-c", script)
		if err != nil {
			t.Fatalf("%s: %v %s", script, err, result.Output)
		}
		return strings.TrimSpace(string(result.Output))
	}
	if run(`command -v python3 || true`) == "" {
		t.Skip("no Python 3")
	}
	if run(`[ -e "$HOME/.cache/lazygitgo/mcp" ] && echo there || true`) == "" {
		defer run(`rm -f "$HOME/.cache/lazygitgo/mcp"; rmdir "$HOME/.cache/lazygitgo" 2>/dev/null || true`)
	}
	const id = "OPENSSHTEST0123456789"
	for range 2 { // a second time over what the first left
		listener, err := client.ListenForAgents(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				asked, _ := io.ReadAll(conn)
				_, _ = conn.Write(append([]byte("heard "), asked...))
			}(conn)
		}()
		if got := run(`printf hello | LAZYGITGO_TERMINAL_ID=` + id + ` sh -c '` + sshworkspace.AgentCommand + `'`); got != "heard hello" {
			t.Errorf("answer: %q", got)
		}
		_ = listener.Close()
		if left := run(`ls /tmp/lazygitgo-$(id -u) | grep ` + id + ` || true`); left != "" {
			t.Errorf("left behind: %s", left)
		}
	}
}

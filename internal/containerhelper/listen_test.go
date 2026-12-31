//go:build linux || darwin

package containerhelper_test

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/containerhelper"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// The program that runs the tests stands in for the helper in the container.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "connect" {
		if containerhelper.Connect(os.Args[2], os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestAgentsReachTheAppFromAContainer(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	client := connect(t)
	const id = "HELPERTEST0123456789"
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	listener, err := client.ListenForAgents(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				for lines := bufio.NewScanner(conn); lines.Scan(); {
					_, _ = io.WriteString(conn, "heard "+lines.Text()+"\n")
				}
			}(conn)
		}
	}()
	agent := func(name string, environment ...string) (string, string) {
		command := exec.CommandContext(ctx, "sh", "-c", name)
		command.Env = append(environment, "HOME="+home, "PATH="+os.Getenv("PATH"))
		command.Stdin = strings.NewReader("one\ntwo\n")
		var said bytes.Buffer
		command.Stderr = &said
		answer, _ := command.Output()
		return string(answer), said.String()
	}
	want := "heard one\nheard two\n"
	if got, said := agent(sshworkspace.AgentCommand, "LAZYGITGO_TERMINAL_ID="+id); got != want {
		t.Errorf("through the helper: %q %s", got, said)
	}
	if _, err := os.Stat("/proc/self/environ"); err == nil {
		// An agent that hands no environment on.
		if got, said := agent("env -u LAZYGITGO_TERMINAL_ID sh -c '"+sshworkspace.AgentCommand+"'; true", "LAZYGITGO_TERMINAL_ID="+id); got != want {
			t.Errorf("without the variable: %q %s", got, said)
		}
	}
	if _, err := exec.LookPath("python3"); err == nil {
		script := home + "/.cache/lazygitgo/mcp"
		text, err := os.ReadFile(script)
		if err != nil {
			t.Fatal(err)
		}
		_, rest, _ := strings.Cut(string(text), "\n")
		if err := os.WriteFile(script, []byte("helper=''\n"+rest), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, said := agent(sshworkspace.AgentCommand, "LAZYGITGO_TERMINAL_ID="+id); got != want {
			t.Errorf("through Python: %q %s", got, said)
		}
	}
	if got, said := agent(sshworkspace.AgentCommand, "LAZYGITGO_TERMINAL_ID=ANOTHERTERMINAL"); got != "" || !strings.Contains(said, "does not let agents") {
		t.Errorf("another terminal: %q %q", got, said)
	}
	if _, err := client.ListenForAgents(ctx, "../../etc"); err == nil {
		t.Error("took a path for a terminal")
	}
	_ = listener.Close()
	if got, said := agent(sshworkspace.AgentCommand, "LAZYGITGO_TERMINAL_ID="+id); got != "" || !strings.Contains(said, "does not let agents") {
		t.Errorf("once shut: %q %q", got, said)
	}
}

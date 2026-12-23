//go:build linux || darwin

// Package containerhelper is the program copied into a container: an SSH and
// SFTP server over its own standard input and output. The app reaches it with
// "docker exec -i" or "podman exec -i", so a container is one more SSH host to
// everything above the connection. It listens on no port and runs only while
// that exec does.
package containerhelper

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// outputDelay is how long a command that has ended waits for processes it left
// behind to close its output.
const outputDelay = 2 * time.Second

// Serve speaks SSH on conn until the other end goes away. Every process it
// started is killed before it returns.
func Serve(conn net.Conn) error {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		return err
	}
	// Whoever can write to these pipes already runs commands in the container,
	// so there is nothing to authenticate.
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	transport, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return err
	}
	defer transport.Close()
	go ssh.DiscardRequests(requests)

	server := &server{home: homeDirectory(), running: map[*process]struct{}{}}
	var sessions sync.WaitGroup
	for next := range channels {
		if next.ChannelType() != "session" {
			_ = next.Reject(ssh.UnknownChannelType, "only sessions are served")
			continue
		}
		channel, in, err := next.Accept()
		if err != nil {
			continue
		}
		sessions.Go(func() { server.session(channel, in) })
	}
	server.killAll()
	sessions.Wait()
	return nil
}

type server struct {
	home string

	mu      sync.Mutex
	running map[*process]struct{}
}

// process is one command or shell, the leader of its own process group so that
// ending it ends what it started too.
type process struct {
	pid   int
	mu    sync.Mutex
	ended bool
}

func (p *process) signal(signal syscall.Signal) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// A group that has been waited for may have given its number to another.
	if !p.ended {
		_ = syscall.Kill(-p.pid, signal)
	}
}

func (s *server) track(p *process) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running[p] = struct{}{}
}

func (s *server) finished(p *process) {
	p.mu.Lock()
	p.ended = true
	p.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.running, p)
}

func (s *server) killAll() {
	s.mu.Lock()
	all := make([]*process, 0, len(s.running))
	for p := range s.running {
		all = append(all, p)
	}
	s.mu.Unlock()
	for _, p := range all {
		p.signal(syscall.SIGKILL)
	}
}

// session serves one channel: one command, one shell, or SFTP.
func (s *server) session(channel ssh.Channel, requests <-chan *ssh.Request) {
	var (
		environment []string
		window      *pty.Winsize
		term        string
		terminal    *os.File
		current     *process
		started     bool
		done        sync.WaitGroup
	)
	for request := range requests {
		ok := false
		switch request.Type {
		case "env":
			var value struct{ Name, Value string }
			if ssh.Unmarshal(request.Payload, &value) == nil && value.Name != "" && !strings.ContainsAny(value.Name, "=\x00") {
				environment = append(environment, value.Name+"="+value.Value)
				ok = true
			}
		case "pty-req":
			var value struct {
				Term                                   string
				Columns, Rows, PixelWidth, PixelHeight uint32
				Modes                                  string
			}
			if ssh.Unmarshal(request.Payload, &value) == nil {
				term, window, ok = value.Term, size(value.Columns, value.Rows), true
			}
		case "window-change":
			var value struct{ Columns, Rows, PixelWidth, PixelHeight uint32 }
			if ssh.Unmarshal(request.Payload, &value) == nil {
				window = size(value.Columns, value.Rows)
				if terminal != nil {
					ok = pty.Setsize(terminal, window) == nil
				}
			}
		case "signal":
			var value struct{ Name string }
			if ssh.Unmarshal(request.Payload, &value) == nil && current != nil {
				current.signal(signalNamed(value.Name))
				ok = true
			}
		case "subsystem":
			var value struct{ Name string }
			if ssh.Unmarshal(request.Payload, &value) == nil && value.Name == "sftp" && !started {
				started, ok = true, true
				done.Go(func() { s.serveFiles(channel) })
			}
		case "exec", "shell":
			var value struct{ Command string }
			if started || request.Type == "exec" && ssh.Unmarshal(request.Payload, &value) != nil {
				break
			}
			started = true
			// Answered before the command starts: one that ends at once closes
			// the channel, and the other end must not be left waiting.
			_ = request.Reply(true, nil)
			command := s.command(value.Command, environment)
			var err error
			if window != nil {
				command.Env = append(command.Env, "TERM="+term)
				terminal, current, err = s.startTerminal(channel, command, window, &done)
			} else {
				current, err = s.startCommand(channel, command, &done)
			}
			if err != nil {
				_, _ = io.WriteString(channel.Stderr(), err.Error()+"\n")
				sendExit(channel, 127)
			}
			continue
		}
		if request.WantReply {
			_ = request.Reply(ok, nil)
		}
	}
	// The other end closed the channel: whatever still runs for it is stopped.
	if current != nil {
		if terminal != nil {
			current.signal(syscall.SIGHUP)
		}
		current.signal(syscall.SIGKILL)
	}
	done.Wait()
	_ = channel.Close()
}

// command runs line in a shell, or the user's own login shell with no line.
func (s *server) command(line string, environment []string) *exec.Cmd {
	shell := loginShell()
	var command *exec.Cmd
	if line == "" {
		command = exec.Command(shell, "-l")
	} else {
		command = exec.Command("/bin/sh", "-c", line)
	}
	command.Dir = s.home
	command.Env = append(os.Environ(), "SHELL="+shell, "HOME="+s.home)
	command.Env = append(command.Env, environment...)
	return command
}

func (s *server) startCommand(channel ssh.Channel, command *exec.Cmd, done *sync.WaitGroup) (*process, error) {
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	command.Stdout, command.Stderr = channel, channel.Stderr()
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.WaitDelay = outputDelay
	if err := command.Start(); err != nil {
		return nil, err
	}
	current := &process{pid: command.Process.Pid}
	s.track(current)
	go func() {
		_, _ = io.Copy(stdin, channel)
		_ = stdin.Close()
	}()
	done.Go(func() {
		err := command.Wait()
		s.finished(current)
		sendExit(channel, exitCode(command, err))
	})
	return current, nil
}

func (s *server) startTerminal(channel ssh.Channel, command *exec.Cmd, window *pty.Winsize, done *sync.WaitGroup) (*os.File, *process, error) {
	terminal, err := pty.StartWithSize(command, window)
	if err != nil {
		return nil, nil, err
	}
	current := &process{pid: command.Process.Pid}
	s.track(current)
	go func() { _, _ = io.Copy(terminal, channel) }()
	output := make(chan struct{})
	go func() {
		defer close(output)
		_, _ = io.Copy(channel, terminal)
	}()
	done.Go(func() {
		err := command.Wait()
		s.finished(current)
		select {
		case <-output:
		case <-time.After(outputDelay):
		}
		_ = terminal.Close()
		sendExit(channel, exitCode(command, err))
	})
	return terminal, current, nil
}

func (s *server) serveFiles(channel ssh.Channel) {
	defer channel.Close()
	files, err := sftp.NewServer(channel, sftp.WithServerWorkingDirectory(s.home))
	if err != nil {
		return
	}
	if err := files.Serve(); err != nil && !errors.Is(err, io.EOF) {
		_, _ = io.WriteString(os.Stderr, "sftp: "+err.Error()+"\n")
	}
	_ = files.Close()
}

// sendExit reports how the command ended and closes its channel.
func sendExit(channel ssh.Channel, code int) {
	_, _ = channel.SendRequest("exit-status", false, binary.BigEndian.AppendUint32(nil, uint32(code)))
	_ = channel.Close()
}

// exitCode is the command's status, a signal counting as a shell counts it.
func exitCode(command *exec.Cmd, err error) int {
	if command.ProcessState == nil {
		return 255
	}
	if status, ok := command.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	if code := command.ProcessState.ExitCode(); code >= 0 {
		return code
	}
	if err != nil {
		return 255
	}
	return 0
}

func size(columns, rows uint32) *pty.Winsize {
	return &pty.Winsize{Cols: uint16(min(max(columns, 1), 1000)), Rows: uint16(min(max(rows, 1), 1000))}
}

func signalNamed(name string) syscall.Signal {
	switch name {
	case "INT":
		return syscall.SIGINT
	case "TERM":
		return syscall.SIGTERM
	case "HUP":
		return syscall.SIGHUP
	}
	return syscall.SIGKILL
}

// homeDirectory is where commands start, as an SSH server starts them.
func homeDirectory() string {
	for _, home := range []string{os.Getenv("HOME"), accountHome()} {
		if info, err := os.Stat(home); err == nil && info.IsDir() {
			return home
		}
	}
	return "/"
}

func accountHome() string {
	if account, err := user.Current(); err == nil {
		return account.HomeDir
	}
	return ""
}

// loginShell is the user's shell. An exec has no login, so SHELL is often unset.
func loginShell() string {
	for _, shell := range []string{os.Getenv("SHELL"), "/bin/bash", "/bin/sh"} {
		if shell == "" {
			continue
		}
		if info, err := os.Stat(shell); err == nil && !info.IsDir() {
			return shell
		}
	}
	return "/bin/sh"
}

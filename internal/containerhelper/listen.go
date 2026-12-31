//go:build linux || darwin

package containerhelper

import (
	"io"
	"net"
	"os"
	"sync"

	"golang.org/x/crypto/ssh"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// listeners are the sockets the app listens on in the container, as OpenSSH's
// streamlocal-forward has it (PROTOCOL, 2.4). Coding agents reach the app there.
type listeners struct {
	transport *ssh.ServerConn
	mu        sync.Mutex
	open      map[string]net.Listener
}

// serve answers the requests of the connection until it ends.
func (l *listeners) serve(requests <-chan *ssh.Request) {
	defer l.close()
	for request := range requests {
		var asked struct{ Path string }
		ok := false
		switch request.Type {
		case "streamlocal-forward@openssh.com":
			ok = ssh.Unmarshal(request.Payload, &asked) == nil && l.listen(asked.Path) == nil
		case "cancel-streamlocal-forward@openssh.com":
			if ssh.Unmarshal(request.Payload, &asked) == nil {
				l.mu.Lock()
				listener := l.open[asked.Path]
				delete(l.open, asked.Path)
				l.mu.Unlock()
				if ok = listener != nil; ok {
					_ = listener.Close()
				}
			}
		}
		if request.WantReply {
			_ = request.Reply(ok, nil)
		}
	}
}

func (l *listeners) listen(path string) error {
	listener, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	_ = os.Chmod(path, 0o600)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open == nil {
		l.open = map[string]net.Listener{}
	}
	l.open[path] = listener
	safego.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			safego.Go(func() { l.pass(conn, path) })
		}
	})
	return nil
}

func (l *listeners) pass(conn net.Conn, path string) {
	defer conn.Close()
	channel, requests, err := l.transport.OpenChannel("forwarded-streamlocal@openssh.com", ssh.Marshal(struct{ Path, Reserved string }{path, ""}))
	if err != nil {
		return
	}
	defer channel.Close()
	safego.Go(func() { ssh.DiscardRequests(requests) })
	safego.Go(func() {
		_, _ = io.Copy(channel, conn)
		_ = channel.CloseWrite()
	})
	_, _ = io.Copy(conn, channel)
}

func (l *listeners) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, listener := range l.open {
		_ = listener.Close()
	}
	l.open = nil
}

// Connect passes in and out to a socket until the other end closes it.
func Connect(path string, in io.Reader, out io.Writer) error {
	conn, err := net.Dial("unix", path)
	if err != nil {
		return err
	}
	defer conn.Close()
	go func() {
		_, _ = io.Copy(conn, in)
		_ = conn.(*net.UnixConn).CloseWrite()
	}()
	_, err = io.Copy(out, conn)
	return err
}

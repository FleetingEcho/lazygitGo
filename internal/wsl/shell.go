package wsl

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// StartTimeout covers starting a distribution that is not yet running.
const StartTimeout = 30 * time.Second

// Starting wsl.exe costs about 100ms, far more than Git takes to answer. A few
// shells stay running in each distribution and run the commands that only read,
// so those, and small batches of file reads, are not billed for the start.
// Everything else, and any command whose shell fails, starts wsl.exe itself.

// shellScript reads requests of NUL-terminated fields: the folder, whether
// stderr joins stdout, the number of arguments, the arguments and the size of
// the input, followed by that many bytes of it. It
// answers with a line "code stdout-size stderr-size" followed by both. It ends
// when the app does, or after five idle minutes so the distribution can stop.
const shellScript = `export LC_ALL=C
t=$(mktemp -d) || exit 1
trap 'rm -f "$t/i" "$t/o" "$t/e"; rmdir "$t"' EXIT
echo ready
while IFS= read -r -t 300 -d '' dir; do
	IFS= read -r -d '' merge && IFS= read -r -d '' n || break
	args=()
	for ((i = 0; i < n; i++)); do
		IFS= read -r -d '' a || exit
		args+=("$a")
	done
	IFS= read -r -d '' size || break
	: >"$t/e"
	: >"$t/i"
	if [ "$size" -gt 0 ]; then head -c "$size" >"$t/i" || exit; fi
	if [ "$merge" = 1 ]; then
		(cd -- "$dir" || exit 125; exec "${args[@]}") <"$t/i" >"$t/o" 2>&1
	else
		(cd -- "$dir" || exit 125; exec "${args[@]}") <"$t/i" >"$t/o" 2>"$t/e"
	fi
	code=$?
	sizes=$(stat -c %s "$t/o" "$t/e") || exit
	echo $code $sizes
	cat "$t/o" "$t/e"
done`

const (
	shellsPerDistro = 4
	shellRetryAfter = time.Minute
)

type shell struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
}

func (h *shell) stop() {
	_ = h.stdin.Close()
	if h.cmd.Process != nil {
		_ = h.cmd.Process.Kill()
	}
	_ = h.cmd.Wait()
}

// Result is what a command that ran on a running shell printed.
type Result struct {
	Code           int
	Stdout, Stderr []byte
}

// run sends one request. An error means the shell can no longer be used.
func (h *shell) run(dir string, merge bool, argv []string, input string) (Result, error) {
	var request strings.Builder
	flag := "0"
	if merge {
		flag = "1"
	}
	for _, field := range append([]string{dir, flag, strconv.Itoa(len(argv))}, argv...) {
		request.WriteString(field)
		request.WriteByte(0)
	}
	request.WriteString(strconv.Itoa(len(input)))
	request.WriteByte(0)
	request.WriteString(input)
	var result Result
	if _, err := io.WriteString(h.stdin, request.String()); err != nil {
		return result, err
	}
	line, err := h.stdout.ReadString('\n')
	if err != nil {
		return result, err
	}
	var out, diagnostics int
	if _, err := fmt.Sscan(line, &result.Code, &out, &diagnostics); err != nil || out < 0 || diagnostics < 0 {
		return result, fmt.Errorf("unexpected answer from the WSL shell: %q", line)
	}
	result.Stdout, result.Stderr = make([]byte, out), make([]byte, diagnostics)
	if _, err := io.ReadFull(h.stdout, result.Stdout); err != nil {
		return result, err
	}
	_, err = io.ReadFull(h.stdout, result.Stderr)
	return result, err
}

type shellPool struct {
	mu     sync.Mutex
	idle   []*shell
	live   int
	failed time.Time
}

var shells sync.Map // distribution name to *shellPool

func startShell(distro string) (*shell, error) {
	cmd := exec.Command("wsl.exe", "--distribution", distro, "--exec", "bash", "--noprofile", "--norc", "-c", shellScript)
	executil.ConfigureBackgroundCommand(cmd)
	cmd.WaitDelay = time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	h := &shell{cmd: cmd, stdin: stdin, stdout: bufio.NewReader(stdout)}
	// A distribution that is starting up takes a while; one that hangs does not
	// keep the caller.
	timer := time.AfterFunc(StartTimeout, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	if line, err := h.stdout.ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
		h.stop()
		return nil, fmt.Errorf("start a shell in %s: %q %v", distro, line, err)
	}
	return h, nil
}

// take hands out an idle shell or starts one. It answers nil when all are busy
// or the distribution cannot run one, rather than making the caller wait.
func (p *shellPool) take(distro string) (h *shell, reused bool) {
	p.mu.Lock()
	if n := len(p.idle); n > 0 {
		h, p.idle = p.idle[n-1], p.idle[:n-1]
		p.mu.Unlock()
		return h, true
	}
	if p.live >= shellsPerDistro || time.Since(p.failed) < shellRetryAfter {
		p.mu.Unlock()
		return nil, false
	}
	p.live++
	p.mu.Unlock()
	h, err := startShell(distro)
	if err != nil {
		p.mu.Lock()
		p.live--
		p.failed = time.Now()
		p.mu.Unlock()
		return nil, false
	}
	return h, false
}

func (p *shellPool) put(h *shell) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.idle = append(p.idle, h)
}

func (p *shellPool) discard(h *shell) {
	h.stop()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.live--
}

// Run runs argv in dir on a running shell. ran is false when the
// command has to be started the ordinary way instead; it is safe to repeat
// because only commands that read come here.
func Run(ctx context.Context, distro, dir string, merge bool, argv []string, input string) (result Result, ran bool) {
	value, _ := shells.LoadOrStore(distro, &shellPool{})
	pool := value.(*shellPool)
	// An idle shell may have ended since it was last used, so try once more.
	for range shellsPerDistro + 1 {
		if ctx.Err() != nil {
			return result, false
		}
		h, reused := pool.take(distro)
		if h == nil {
			return result, false
		}
		// Cancelling ends the shell, and with it the command.
		cancelled := make(chan struct{})
		stop := context.AfterFunc(ctx, func() {
			defer safego.Recover()
			defer close(cancelled)
			_ = h.cmd.Process.Kill()
		})
		result, err := h.run(dir, merge, argv, input)
		if !stop() {
			<-cancelled
			pool.discard(h)
			return Result{}, false
		}
		if err == nil {
			pool.put(h)
			// 125 is the folder that could not be entered.
			return result, result.Code != 125
		}
		pool.discard(h)
		if !reused {
			break
		}
	}
	return Result{}, false
}

// ExitError is a command of a running shell that failed.
type ExitError struct{ code int }

func (e *ExitError) Error() string { return "exit status " + strconv.Itoa(e.code) }
func (e *ExitError) ExitCode() int { return e.code }

// Err is an *ExitError for a command that failed.
func (r Result) Err() error {
	if r.Code == 0 {
		return nil
	}
	return &ExitError{r.Code}
}

package repository

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

// Starting wsl.exe costs about 100ms, far more than Git takes to answer. A few
// shells stay running in each distribution and run the commands that only read,
// so those, and small batches of file reads, are not billed for the start. Everything else, and any command whose
// shell fails, starts wsl.exe as before.

// wslHelperScript reads requests of NUL-terminated fields: the folder, whether
// stderr joins stdout, the number of arguments, the arguments and the size of
// the input, followed by that many bytes of it. It
// answers with a line "code stdout-size stderr-size" followed by both. It ends
// when the app does, or after five idle minutes so the distribution can stop.
const wslHelperScript = `export LC_ALL=C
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
	wslHelpersPerDistro = 4
	wslHelperRetryAfter = time.Minute
	// wslBoundedLogLimit is the longest log whose answer is held whole.
	wslBoundedLogLimit = 5000
)

type wslHelper struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
}

func (h *wslHelper) stop() {
	_ = h.stdin.Close()
	if h.cmd.Process != nil {
		_ = h.cmd.Process.Kill()
	}
	_ = h.cmd.Wait()
}

type wslResult struct {
	code           int
	stdout, stderr []byte
}

// run sends one request. An error means the shell can no longer be used.
func (h *wslHelper) run(dir string, merge bool, argv []string, input string) (wslResult, error) {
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
	var result wslResult
	if _, err := io.WriteString(h.stdin, request.String()); err != nil {
		return result, err
	}
	line, err := h.stdout.ReadString('\n')
	if err != nil {
		return result, err
	}
	var out, diagnostics int
	if _, err := fmt.Sscan(line, &result.code, &out, &diagnostics); err != nil || out < 0 || diagnostics < 0 {
		return result, fmt.Errorf("unexpected answer from the WSL shell: %q", line)
	}
	result.stdout, result.stderr = make([]byte, out), make([]byte, diagnostics)
	if _, err := io.ReadFull(h.stdout, result.stdout); err != nil {
		return result, err
	}
	_, err = io.ReadFull(h.stdout, result.stderr)
	return result, err
}

type wslHelperPool struct {
	mu     sync.Mutex
	idle   []*wslHelper
	live   int
	failed time.Time
}

var wslHelpers sync.Map // distribution name to *wslHelperPool

func startWSLHelper(distro string) (*wslHelper, error) {
	cmd := exec.Command("wsl.exe", "--distribution", distro, "--exec", "bash", "--noprofile", "--norc", "-c", wslHelperScript)
	configureBackgroundCommand(cmd)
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
	h := &wslHelper{cmd: cmd, stdin: stdin, stdout: bufio.NewReader(stdout)}
	// A distribution that is starting up takes a while; one that hangs does not
	// keep the caller.
	timer := time.AfterFunc(wslModeTimeout, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	if line, err := h.stdout.ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
		h.stop()
		return nil, fmt.Errorf("start a shell in %s: %q %v", distro, line, err)
	}
	return h, nil
}

// take hands out an idle shell or starts one. It answers nil when all are busy
// or the distribution cannot run one, rather than making the caller wait.
func (p *wslHelperPool) take(distro string) (h *wslHelper, reused bool) {
	p.mu.Lock()
	if n := len(p.idle); n > 0 {
		h, p.idle = p.idle[n-1], p.idle[:n-1]
		p.mu.Unlock()
		return h, true
	}
	if p.live >= wslHelpersPerDistro || time.Since(p.failed) < wslHelperRetryAfter {
		p.mu.Unlock()
		return nil, false
	}
	p.live++
	p.mu.Unlock()
	h, err := startWSLHelper(distro)
	if err != nil {
		p.mu.Lock()
		p.live--
		p.failed = time.Now()
		p.mu.Unlock()
		return nil, false
	}
	return h, false
}

func (p *wslHelperPool) put(h *wslHelper) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.idle = append(p.idle, h)
}

func (p *wslHelperPool) discard(h *wslHelper) {
	h.stop()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.live--
}

// runInWSLHelper runs argv in dir on a running shell. ran is false when the
// command has to be started the ordinary way instead; it is safe to repeat
// because only commands that read come here.
func runInWSLHelper(ctx context.Context, distro, dir string, merge bool, argv []string, input string) (result wslResult, ran bool) {
	value, _ := wslHelpers.LoadOrStore(distro, &wslHelperPool{})
	pool := value.(*wslHelperPool)
	// An idle shell may have ended since it was last used, so try once more.
	for range wslHelpersPerDistro + 1 {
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
			return wslResult{}, false
		}
		if err == nil {
			pool.put(h)
			// 125 is the folder that could not be entered.
			return result, result.code != 125
		}
		pool.discard(h)
		if !reused {
			break
		}
	}
	return wslResult{}, false
}

// wslReadOnlyGit reports that a Git command line, "git" left out, only reads.
func wslReadOnlyGit(args []string) bool {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if args[0] == "-c" || args[0] == "-C" {
			if len(args) < 2 {
				return false
			}
			args = args[1:]
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return false
	}
	name, rest := args[0], args[1:]
	for _, arg := range rest {
		// These read their input or write a file.
		if arg == "--" {
			break
		}
		if arg == "--stdin" || strings.HasPrefix(arg, "--batch") || strings.HasPrefix(arg, "--output=") || arg == "--output" {
			return false
		}
	}
	first := ""
	if len(rest) > 0 {
		first = rest[0]
	}
	switch name {
	case "status", "diff", "diff-tree", "diff-index", "diff-files", "log", "show", "rev-parse", "rev-list",
		"for-each-ref", "ls-files", "ls-tree", "cat-file", "merge-base", "show-ref", "name-rev", "describe",
		"blame", "count-objects", "version", "check-ignore":
		return true
	case "config":
		reads := func(arg string) bool {
			return arg == "--get" || arg == "--get-all" || arg == "--get-regexp" || arg == "--list" || arg == "-l"
		}
		return slices.ContainsFunc(rest, reads)
	case "symbolic-ref":
		names := 0
		for _, arg := range rest {
			switch {
			case arg == "-d" || arg == "--delete" || arg == "-m":
				return false
			case !strings.HasPrefix(arg, "-"):
				names++
			}
		}
		return names == 1
	case "stash":
		return first == "list" || first == "show"
	case "worktree":
		return first == "list"
	case "tag":
		return slices.Contains(rest, "--list") || slices.Contains(rest, "-l")
	case "reflog":
		return first == "show"
	case "remote":
		return first == "" || first == "-v" || first == "get-url"
	}
	return false
}

// wslExitError is a command of a running shell that failed.
type wslExitError struct{ code int }

func (e *wslExitError) Error() string { return "exit status " + strconv.Itoa(e.code) }
func (e *wslExitError) ExitCode() int { return e.code }

func (r wslResult) err() error {
	if r.code == 0 {
		return nil
	}
	return &wslExitError{r.code}
}

// wslShellArgs takes apart a command that routeWSLGit has sent to a
// distribution: wsl.exe --distribution D --cd DIR --exec env NAME=value... git
// and its arguments. git is where "git" stands in argv.
func wslShellArgs(cmd *exec.Cmd) (distro, dir string, argv []string, git int, ok bool) {
	a := cmd.Args
	if cmd.Err != nil || len(a) < 7 || a[1] != "--distribution" || a[3] != "--cd" || a[5] != "--exec" {
		return "", "", nil, 0, false
	}
	git = slices.Index(a[6:], "git")
	return a[2], a[4], a[6:], git, git >= 0
}

// countInWSLShell runs a diff-tree that is told its commits on its input, which
// runWSLCommand leaves alone because a Git command given input may write.
func countInWSLShell(ctx context.Context, cmd *exec.Cmd, input string) (wslResult, bool) {
	distro, dir, argv, git, ok := wslShellArgs(cmd)
	if !ok || git+1 >= len(argv) || argv[git+1] != "diff-tree" {
		return wslResult{}, false
	}
	return runInWSLHelper(ctx, distro, dir, false, argv, input)
}

// runWSLCommand runs on a running shell a command that routeWSLGit has sent to
// a distribution, when it only reads.
func runWSLCommand(ctx context.Context, cmd *exec.Cmd, merge bool) (wslResult, bool) {
	distro, dir, argv, git, ok := wslShellArgs(cmd)
	if !ok || cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil || !wslReadOnlyGit(argv[git+1:]) {
		return wslResult{}, false
	}
	return runInWSLHelper(ctx, distro, dir, merge, argv, "")
}

// wslRead answers a lazygit command from a running shell. A command that asks
// for a password or streams its output is left to lazygit.
func wslRead(ctx context.Context, command *oscommands.CmdObj, merge bool) (wslResult, bool) {
	if command.ShouldStreamOutput() || command.GetCredentialStrategy() != oscommands.NONE {
		return wslResult{}, false
	}
	return runWSLCommand(ctx, command.GetCmd(), merge)
}

// combined is the result as lazygit's RunWithOutput gives it: a failure is
// named by what it printed.
func (r wslResult) combined() (string, error) {
	output, err := string(r.stdout), r.err()
	if err != nil && output != "" {
		err = &wslOutputError{output, r.code}
	}
	return output, err
}

// separate is the result as lazygit's RunWithOutputs gives it.
func (r wslResult) separate() (string, string, error) {
	stderr, err := string(r.stderr), r.err()
	if err != nil && stderr != "" {
		err = &wslOutputError{stderr, r.code}
	}
	return string(r.stdout), stderr, err
}

type wslOutputError struct {
	output string
	code   int
}

func (e *wslOutputError) Error() string { return e.output }
func (e *wslOutputError) ExitCode() int { return e.code }

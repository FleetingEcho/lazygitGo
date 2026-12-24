package wsl

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// StartScript runs a script that reports until nobody reads it, and returns
// its output split into records by split. The first is read before it returns, so a
// script that cannot run is an error here.
func StartScript(ctx context.Context, distro, dir, script string, split bufio.SplitFunc) (records *bufio.Scanner, stop func(), err error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, "wsl.exe", "--distribution", distro, "--cd", dir, "--exec", "sh", "-c", script)
	executil.ConfigureBackgroundCommand(cmd)
	cmd.WaitDelay = 5 * time.Second
	diagnostics := &executil.BoundedOutput{Limit: diagnosticLimit}
	cmd.Stderr = diagnostics
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		cancel()
		return nil, nil, err
	}
	records = bufio.NewScanner(out)
	records.Buffer(make([]byte, 0, 64<<10), 1<<20)
	records.Split(split)
	stop = func() {
		cancel()
		_ = cmd.Wait()
	}
	if !records.Scan() {
		cancel()
		err := cmd.Wait()
		return nil, nil, fmt.Errorf("watch %s in %s: %v: %s", dir, distro, err, strings.TrimSpace(diagnostics.String()))
	}
	return records, stop, nil
}

// filesScript lists, every two seconds, each file that differs from HEAD
// with its time and size ("-" when it is gone), then "@" and HEAD.
const filesScript = `export GIT_OPTIONAL_LOCKS=0 LC_ALL=C
git rev-parse --git-dir >/dev/null || exit 1
while :; do
	{ git diff -z --relative --name-only --diff-filter=D HEAD; git ls-files -z --deleted; } 2>/dev/null |
		xargs -0 -r printf -- '-/%s\0'
	{ git diff -z --relative --name-only HEAD; git ls-files -z --others --exclude-standard; } 2>/dev/null |
		xargs -0 -r stat --printf '%y %s/%n\0' -- 2>/dev/null
	printf '@%s\0' "$(git rev-parse -q --verify HEAD)" || exit
	sleep 2
done`

// FileChange is one file that changed. Structural means it may have
// appeared or gone.
type FileChange struct {
	Name       string
	Structural bool
}

// WatchFiles reports the files that change in a repository folder inside
// WSL, starting with those that already differ from HEAD. Ignored files are not
// reported. The channel closes when ctx ends or the watch is lost.
func WatchFiles(ctx context.Context, root string) (<-chan FileChange, error) {
	distro, dir, ok := Location(root)
	if !ok {
		return nil, fmt.Errorf("%s is not inside WSL", root)
	}
	records, stop, err := StartScript(ctx, distro, dir, filesScript, splitRecords)
	if err != nil {
		return nil, err
	}
	changes := make(chan FileChange, 64)
	go func() {
		defer safego.Recover()
		defer close(changes)
		defer stop()
		send := func(name string, structural bool) bool {
			select {
			case changes <- FileChange{Name: name, Structural: structural}:
				return true
			case <-ctx.Done():
				return false
			}
		}
		last, next := map[string]string{}, map[string]string{}
		head := ""
		for more := true; more; more = records.Scan() {
			record := records.Text()
			current, end := strings.CutPrefix(record, "@")
			if !end {
				if stamp, name, ok := strings.Cut(record, "/"); ok {
					next[name] = stamp
				}
				continue
			}
			// A commit or checkout changes files that end up matching HEAD.
			if head != "" && current != head {
				out, err := gitDiffNames(ctx, distro, dir, head, current)
				if err != nil {
					return
				}
				for _, name := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
					if name != "" && !send(name, true) {
						return
					}
				}
			}
			head = current
			for name, stamp := range next {
				before, known := last[name]
				if before != stamp && !send(name, !known || stamp == "-" || before == "-") {
					return
				}
			}
			for name := range last {
				if _, ok := next[name]; !ok && !send(name, true) {
					return
				}
			}
			last, next = next, map[string]string{}
		}
	}()
	return changes, nil
}

func gitDiffNames(ctx context.Context, distro, dir, from, to string) ([]byte, error) {
	return executil.CommandContext(ctx, "wsl.exe", "--distribution", distro, "--cd", dir, "--exec",
		"env", "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "git", "diff", "-z", "--relative", "--name-only", from, to).Output()
}

func splitRecords(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexByte(data, 0); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

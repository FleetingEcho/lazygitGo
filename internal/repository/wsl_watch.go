package repository

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// wslWatchScript prints one checksum of the repository's state every two
// seconds: what Git reports, the refs, the changed files' times and sizes, and
// the Git directory's entries. Git leaves ignored folders alone, so their size
// costs nothing. It ends when nobody reads it any more.
const wslWatchScript = `export GIT_OPTIONAL_LOCKS=0 LC_ALL=C
g=$(git rev-parse --git-dir) || exit 1
while :; do
	sum=$({
		git status --porcelain=v2 --branch -z
		git for-each-ref
		git ls-files -z --modified --others --exclude-standard | xargs -0 -r stat -c '%y %s %a %n' --
		ls "$g"
		stat -L -c '%y %s' "$g/config"
	} 2>/dev/null | cksum)
	echo "$sum" || exit
	sleep 2
done`

// startWSLScript runs a script that reports until nobody reads it, and returns
// its output split into records by split. first is read before it returns, so a
// script that cannot run is an error here.
func startWSLScript(ctx context.Context, distro, dir, script string, split bufio.SplitFunc) (records *bufio.Scanner, stop func(), err error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, "wsl.exe", "--distribution", distro, "--cd", dir, "--exec", "sh", "-c", script)
	configureBackgroundCommand(cmd)
	cmd.WaitDelay = 5 * time.Second
	diagnostics := &boundedDiagnostic{limit: cloneDiagnosticLimit}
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

// watchWSLRepository watches from inside the distribution, because Windows
// cannot watch a folder on its share. It needs nothing beyond Git and the
// shell's own tools.
func watchWSLRepository(ctx context.Context, distro, dir string) (<-chan struct{}, error) {
	lines, stop, err := startWSLScript(ctx, distro, dir, wslWatchScript, bufio.ScanLines)
	if err != nil {
		return nil, err
	}
	changes := make(chan struct{}, 1)
	go func() {
		defer safego.Recover()
		defer close(changes)
		defer stop()
		for last := lines.Text(); lines.Scan(); {
			if state := lines.Text(); state != last {
				last = state
				select {
				case changes <- struct{}{}:
				default:
				}
			}
		}
	}()
	return debounceRepositoryEvents(changes), nil
}

// wslFilesScript lists, every two seconds, each file that differs from HEAD
// with its time and size ("-" when it is gone), then "@" and HEAD.
const wslFilesScript = `export GIT_OPTIONAL_LOCKS=0 LC_ALL=C
git rev-parse --git-dir >/dev/null || exit 1
while :; do
	{ git diff -z --relative --name-only --diff-filter=D HEAD; git ls-files -z --deleted; } 2>/dev/null |
		xargs -0 -r printf -- '-/%s\0'
	{ git diff -z --relative --name-only HEAD; git ls-files -z --others --exclude-standard; } 2>/dev/null |
		xargs -0 -r stat --printf '%y %s/%n\0' -- 2>/dev/null
	printf '@%s\0' "$(git rev-parse -q --verify HEAD)" || exit
	sleep 2
done`

// WSLFileChange is one file that changed. Structural means it may have
// appeared or gone.
type WSLFileChange struct {
	Name       string
	Structural bool
}

// WatchWSLFiles reports the files that change in a repository folder inside
// WSL, starting with those that already differ from HEAD. ignored files are not
// reported. The channel closes when ctx ends or the watch is lost.
func WatchWSLFiles(ctx context.Context, root string) (<-chan WSLFileChange, error) {
	distro, dir, ok := WSLLocation(root)
	if !ok {
		return nil, fmt.Errorf("%s is not inside WSL", root)
	}
	records, stop, err := startWSLScript(ctx, distro, dir, wslFilesScript, splitRecords)
	if err != nil {
		return nil, err
	}
	changes := make(chan WSLFileChange, 64)
	go func() {
		defer safego.Recover()
		defer close(changes)
		defer stop()
		send := func(name string, structural bool) bool {
			select {
			case changes <- WSLFileChange{Name: name, Structural: structural}:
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
				out, err := GitCommand(ctx, root, "diff", "-z", "--relative", "--name-only", head, current).Output()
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

func splitRecords(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexByte(data, 0); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

// wslIdentityTimeout covers a WSL distribution that has to start first.
const wslIdentityTimeout = 5 * time.Second

// wslIdentity is who WSL's Git would commit as in a repository opened through
// \\wsl.localhost. Git for Windows runs the commands there and reads only the
// Windows configuration, so the two settings are read inside the distribution
// and handed to every Git command. A nil value is any other repository.
type wslIdentity struct {
	distribution, directory string

	mu          sync.Mutex
	name, email string
}

// newWSLIdentity is nil unless path is inside a WSL distribution on Windows.
func newWSLIdentity(path string) *wslIdentity {
	if runtime.GOOS != "windows" {
		return nil
	}
	distribution, directory, ok := parseWSLPath(path)
	if !ok {
		return nil
	}
	return &wslIdentity{distribution: distribution, directory: directory}
}

// parseWSLPath splits \\wsl.localhost\Ubuntu\home\me into the distribution and
// the folder as Linux names it. \\wsl$ is the older spelling of the same share.
func parseWSLPath(path string) (distribution, directory string, ok bool) {
	rest, ok := strings.CutPrefix(strings.ReplaceAll(path, `\`, "/"), "//")
	if !ok {
		return "", "", false
	}
	host, rest, _ := strings.Cut(rest, "/")
	if !strings.EqualFold(host, "wsl.localhost") && !strings.EqualFold(host, "wsl$") {
		return "", "", false
	}
	distribution, directory, _ = strings.Cut(rest, "/")
	if distribution == "" {
		return "", "", false
	}
	return distribution, "/" + strings.TrimRight(directory, "/"), true
}

// runWSLGitConfig asks the distribution's own Git, in the repository's folder,
// so its global, local and conditional settings apply as they do in its shell.
// Tests replace it.
var runWSLGitConfig = func(ctx context.Context, distribution, directory string) (string, error) {
	// CommandContext keeps wsl.exe from flashing a console window.
	output, err := executil.CommandContext(ctx, "wsl.exe", "--distribution", distribution,
		"--cd", directory, "--exec", "git", "config", "--null", "--get-regexp", `^user\.(name|email)$`).Output()
	var exit *exec.ExitError
	// Git exits 1 when neither is set.
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}
	return string(output), err
}

// refresh rereads the identity. A failed read keeps the last answer.
func (w *wslIdentity) refresh(ctx context.Context) {
	if w == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, wslIdentityTimeout)
	defer cancel()
	output, err := runWSLGitConfig(ctx, w.distribution, w.directory)
	if err != nil {
		return
	}
	var name, email string
	for entry := range strings.SplitSeq(output, "\x00") {
		// The last value of a key wins, as it does for Git.
		switch key, value, _ := strings.Cut(entry, "\n"); key {
		case "user.name":
			name = strings.TrimSpace(value)
		case "user.email":
			email = strings.TrimSpace(value)
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.name, w.email = name, email
}

// env gives Git the identity as command-line configuration, which outranks the
// Windows files, after any such configuration the app inherited. A setting WSL
// does not have is left to Windows.
func (w *wslIdentity) env() []string {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	count, err := strconv.Atoi(os.Getenv("GIT_CONFIG_COUNT"))
	if err != nil || count < 0 {
		count = 0
	}
	var env []string
	for _, setting := range [...][2]string{{"user.name", w.name}, {"user.email", w.email}} {
		if setting[1] == "" {
			continue
		}
		index := strconv.Itoa(count)
		env = append(env, "GIT_CONFIG_KEY_"+index+"="+setting[0], "GIT_CONFIG_VALUE_"+index+"="+setting[1])
		count++
	}
	if env == nil {
		return nil
	}
	return append(env, "GIT_CONFIG_COUNT="+strconv.Itoa(count))
}

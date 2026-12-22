package repository

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func isWSLDir(dir string) bool {
	_, _, ok := WSLLocation(dir)
	return ok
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

// RouteWSLGit runs a Git command inside the distribution when its folder is
// there. Set cmd.Dir first.
func RouteWSLGit(cmd *exec.Cmd) { routeWSLGit(cmd) }

// Route the existing command in place to preserve its context and I/O.
// Only forward Git options that make sense in the Linux process.
func routeWSLGit(cmd *exec.Cmd) {
	if !isWSLDir(cmd.Dir) || len(cmd.Args) == 0 {
		return
	}
	base := filepath.Base(cmd.Args[0])
	if !strings.EqualFold(base, "git") && !strings.EqualFold(base, "git.exe") {
		return
	}
	distro, dir, _ := parseWSLPath(cmd.Dir)
	args := []string{"--distribution", distro, "--cd", dir, "--exec", "env", "LC_ALL=C", "GIT_TERMINAL_PROMPT=0"}
	for _, entry := range cmd.Env {
		key, value, _ := strings.Cut(entry, "=")
		switch key {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR":
			if d, path, ok := parseWSLPath(value); ok && strings.EqualFold(d, distro) {
				args = append(args, key+"="+path)
			} else if !filepath.IsAbs(value) {
				args = append(args, entry)
			} else {
				cmd.Err = fmt.Errorf("cannot use %s outside WSL distribution %s", key, distro)
				return
			}
		case "GIT_EDITOR", "GIT_SEQUENCE_EDITOR", "EDITOR", "VISUAL":
			args = append(args, key+"="+wslEditor(value))
		case "GIT_NO_LAZY_FETCH", GitHookJudgedEnv, "GIT_REFLOG_ACTION", "GIT_LITERAL_PATHSPECS", "GIT_OPTIONAL_LOCKS", "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_AUTHOR_DATE", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_COMMITTER_DATE", "GIT_PAGER":
			args = append(args, entry)
		}
	}
	args = append(args, "git")
	for _, arg := range cmd.Args[1:] {
		// A path is an argument of its own or an option's value.
		option, value := "", arg
		if strings.HasPrefix(arg, "--") {
			if name, rest, found := strings.Cut(arg, "="); found {
				option, value = name+"=", rest
			}
		}
		if d, path, ok := parseWSLPath(value); ok && strings.EqualFold(d, distro) {
			arg = option + path
		}
		args = append(args, arg)
	}
	forwardDaemonEnv(cmd)
	wsl := exec.Command("wsl.exe", args...)
	cmd.Path, cmd.Args, cmd.Err = wsl.Path, wsl.Args, wsl.Err
	configureBackgroundCommand(cmd)
}

// wslEditor turns an editor that is a Windows program, as this app is when a
// rebase calls it back, into one Git inside WSL can run. Git gives it a Linux
// path, which is handed over as Windows names it. Other editors are unchanged.
func wslEditor(value string) string {
	// A script written through the share has no execute bit, so sh reads it.
	if script, quoted := strings.CutPrefix(value, "'"); quoted {
		if _, linux, ok := parseWSLPath(strings.TrimSuffix(script, "'")); ok {
			return "sh " + posixQuote(linux)
		}
	}
	program, quoted := strings.CutPrefix(value, `"`)
	program, closed := strings.CutSuffix(program, `"`)
	if !quoted || !closed || len(program) < 3 || program[1] != ':' || !strings.EqualFold(filepath.Ext(program), ".exe") {
		return value
	}
	return `f() { "$(wslpath -u ` + posixQuote(program) + `)" "$(wslpath -w "$1")"; }; f`
}

// scriptPath is a file as a script run by Git names it.
func scriptPath(name string) string {
	if _, linux, ok := WSLLocation(name); ok {
		return linux
	}
	return name
}

// forwardDaemonEnv carries what the rebase callback reads through WSL and back
// out to Windows. It goes by WSLENV, as a todo list is too long for arguments.
func forwardDaemonEnv(cmd *exec.Cmd) {
	daemon := false
	existing := os.Getenv("WSLENV")
	for _, entry := range cmd.Env {
		key, value, _ := strings.Cut(entry, "=")
		switch key {
		case "LAZYGIT_DAEMON_KIND":
			daemon = true
		case "WSLENV":
			existing = value
		}
	}
	if !daemon {
		return
	}
	list := "LAZYGIT_DAEMON_KIND:LAZYGIT_DAEMON_INSTRUCTION:DEBUG"
	if existing != "" {
		list += ":" + existing
	}
	cmd.Env = append(cmd.Env, "WSLENV="+list)
}

// HostPath is a path Git printed for dir, as this computer names it.
func HostPath(dir, path string) string {
	if !isWSLDir(dir) {
		return path
	}
	return wslRevParsePaths(dir, path)
}

// Lazygit uses these absolute paths for Windows filesystem access.
func wslRevParsePaths(dir, output string) string {
	lines := strings.Split(output, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "/") {
			lines[i] = filepath.Join(filepath.VolumeName(dir), filepath.FromSlash(line))
		}
	}
	return strings.Join(lines, "\n")
}

// WSLLocation resolves Windows shares only on the Windows host.
func WSLLocation(root string) (string, string, bool) {
	if runtime.GOOS != "windows" {
		return "", "", false
	}
	return parseWSLPath(root)
}

// WorkspaceShell runs trusted commands in the same environment as the repository.
func WorkspaceShell(ctx context.Context, root, line string, env ...string) *exec.Cmd {
	if distro, dir, ok := WSLLocation(root); ok {
		args := []string{"--distribution", distro, "--cd", dir, "--exec", "env"}
		args = append(args, env...)
		cmd := exec.CommandContext(ctx, "wsl.exe", append(args, "sh", "-c", line)...)
		configureBackgroundCommand(cmd)
		return cmd
	}
	cmd := ShellCommand(ctx, line)
	cmd.Dir = root
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	return cmd
}

func wslGitOutput(dir string, args []string, output string) string {
	if !isWSLDir(dir) || len(args) < 2 {
		return output
	}
	if slices.Contains(args, "rev-parse") && (slices.Contains(args, "--path-format=absolute") || slices.Contains(args, "--show-toplevel") || slices.Contains(args, "--absolute-git-dir") || slices.Contains(args, "--git-path")) {
		return wslRevParsePaths(dir, output)
	}
	if !slices.Contains(args, "worktree") || !slices.Contains(args, "list") || !slices.Contains(args, "--porcelain") {
		return output
	}
	lines := strings.Split(output, "\n")
	for i, line := range lines {
		if path, ok := strings.CutPrefix(line, "worktree "); ok && strings.HasPrefix(path, "/") {
			lines[i] = "worktree " + wslRevParsePaths(dir, path)
		}
	}
	return strings.Join(lines, "\n")
}

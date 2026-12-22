package repository

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func isWSLDir(dir string) bool {
	_, _, ok := parseWSLPath(dir)
	return runtime.GOOS == "windows" && ok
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
			}
		case "GIT_LITERAL_PATHSPECS", "GIT_OPTIONAL_LOCKS", "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_AUTHOR_DATE", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_COMMITTER_DATE", "GIT_PAGER", "GIT_EDITOR", "GIT_SEQUENCE_EDITOR":
			args = append(args, entry)
		}
	}
	args = append(args, "git")
	for _, arg := range cmd.Args[1:] {
		if d, path, ok := parseWSLPath(arg); ok && strings.EqualFold(d, distro) {
			arg = path
		}
		args = append(args, arg)
	}
	wsl := exec.Command("wsl.exe", args...)
	cmd.Path, cmd.Args, cmd.Err = wsl.Path, wsl.Args, wsl.Err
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

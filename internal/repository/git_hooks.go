package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// GitHookNames are the Git hooks lazygitGo's own hooks can stand behind: a
// push is checked by pre-push, and a commit by commit-msg, the one Git hook
// that sees both the message and the staged changes.
var GitHookNames = []string{"pre-push", "commit-msg"}

// gitHookMarker is the line that tells a hook file lazygitGo wrote from one
// somebody else did. Only files that carry it are ever replaced or removed.
const gitHookMarker = "lazygitGo-managed-hook"

// GitHookJudgedEnv is set on the commits and pushes lazygitGo runs itself. They
// were judged by the app's own hooks, with a dialog to answer, so the Git hooks
// stand aside rather than judge the same thing twice with no one to ask.
const GitHookJudgedEnv = "LAZYGITGO_APP_JUDGED"

// GitHookProbeEnv makes the app answer a hook file's call at once with
// GitHookProbeReply, without judging anything. It is how an install checks that
// Git's file really reaches the app.
const (
	GitHookProbeEnv   = "LAZYGITGO_HOOK_PROBE"
	GitHookProbeReply = "lazygitGo-hook-ready"
)

// GitHookState says whose a hook file in the repository is.
type GitHookState string

const (
	// GitHookMissing: there is no such file.
	GitHookMissing GitHookState = "missing"
	// GitHookOurs: lazygitGo wrote it and it points at the app now running.
	GitHookOurs GitHookState = "ours"
	// GitHookStale: lazygitGo wrote it, but it points somewhere else, as when
	// the app was moved or updated into another folder.
	GitHookStale GitHookState = "stale"
	// GitHookForeign: someone else's file, which is never touched.
	GitHookForeign GitHookState = "foreign"
)

// GitHookFile is one hook file of the repository.
type GitHookFile struct {
	Name  string
	Path  string
	State GitHookState
}

// GitHooksStatus is where the repository's Git hooks stand.
type GitHooksStatus struct {
	// Dir is the folder Git reads hooks from.
	Dir   string
	Files []GitHookFile
	// Blocked says why lazygitGo will not write there, when it will not: Git
	// is told to read hooks from a folder of its own choosing, which another
	// tool owns and which may be shared by every repository or the whole team.
	Blocked string
}

// Installed reports whether every hook file is ours and current.
func (st GitHooksStatus) Installed() bool {
	for _, f := range st.Files {
		if f.State != GitHookOurs {
			return false
		}
	}
	return len(st.Files) > 0
}

// Any reports whether at least one hook file is lazygitGo's.
func (st GitHooksStatus) Any() bool {
	for _, f := range st.Files {
		if f.State == GitHookOurs || f.State == GitHookStale {
			return true
		}
	}
	return false
}

// Foreign lists the hook files somebody else wrote.
func (st GitHooksStatus) Foreign() []string {
	var out []string
	for _, f := range st.Files {
		if f.State == GitHookForeign {
			out = append(out, f.Name)
		}
	}
	return out
}

// GitHookSession installs lazygitGo's hooks as real Git hooks, so a commit or a
// push made on the command line, by a script or by an agent is checked too.
type GitHookSession interface {
	GitHooksStatus(ctx context.Context, binary string) (GitHooksStatus, error)
	InstallGitHooks(ctx context.Context, binary string) error
	RemoveGitHooks(ctx context.Context) error
	// VerifyGitHooks runs each of the repository's hook files once, the way Git
	// would, and says what is wrong with the first that does not reach the app.
	VerifyGitHooks(ctx context.Context) error
}

func (s *gitSession) GitHooksStatus(ctx context.Context, binary string) (GitHooksStatus, error) {
	var st GitHooksStatus
	if err := ctx.Err(); err != nil {
		return st, err
	}
	dir, err := s.gitHooksDir()
	if err != nil {
		return st, err
	}
	st.Dir = dir
	if custom, _ := s.gitText("config", "--get", "core.hooksPath"); custom != "" {
		st.Blocked = custom
	}
	for _, name := range GitHookNames {
		path := filepath.Join(dir, name)
		file := GitHookFile{Name: name, Path: path, State: GitHookMissing}
		if data, err := os.ReadFile(path); err == nil {
			switch {
			case !strings.Contains(string(data), gitHookMarker):
				file.State = GitHookForeign
			case string(data) == gitHookScript(name, binary):
				file.State = GitHookOurs
			default:
				file.State = GitHookStale
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return st, fmt.Errorf("read %s: %w", path, err)
		}
		st.Files = append(st.Files, file)
	}
	return st, nil
}

func (s *gitSession) InstallGitHooks(ctx context.Context, binary string) error {
	if binary == "" {
		return errors.New("the app's own path is not known")
	}
	st, err := s.GitHooksStatus(ctx, binary)
	if err != nil {
		return err
	}
	if st.Blocked != "" {
		return fmt.Errorf("git reads its hooks from core.hooksPath (%s), which another tool manages", st.Blocked)
	}
	// Check every file before writing any, so a refusal leaves nothing half done.
	if foreign := st.Foreign(); len(foreign) > 0 {
		return fmt.Errorf("%s already exists and was not written by lazygitGo; it was left as it is", strings.Join(foreign, ", "))
	}
	if err := os.MkdirAll(st.Dir, 0o755); err != nil {
		return err
	}
	for _, f := range st.Files {
		if err := writeGitHook(f.Path, gitHookScript(f.Name, binary)); err != nil {
			return err
		}
	}
	return nil
}

func (s *gitSession) RemoveGitHooks(ctx context.Context) error {
	st, err := s.GitHooksStatus(ctx, "")
	if err != nil {
		return err
	}
	for _, f := range st.Files {
		if f.State != GitHookOurs && f.State != GitHookStale {
			continue
		}
		if err := os.Remove(f.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// gitHooksDir is the folder Git reads this repository's hooks from. In a linked
// worktree it is the main repository's, as Git has it.
func (s *gitSession) gitHooksDir() (string, error) {
	dir, err := s.gitText("rev-parse", "--git-path", "hooks")
	if err != nil || dir == "" {
		return "", errors.New("could not find the repository's hooks folder")
	}
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir), nil
	}
	root, err := s.gitText("rev-parse", "--show-toplevel")
	if err != nil || root == "" {
		return "", errors.New("could not find the repository's folder")
	}
	return filepath.Join(root, dir), nil
}

// gitHookScript is the file Git runs. It hands over to the app, and when the
// app is gone it does nothing, so a removed or moved app never stops a commit.
func gitHookScript(name, binary string) string {
	path := binary
	if runtime.GOOS == "windows" {
		path = filepath.ToSlash(path)
	}
	quoted := "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	return "#!/bin/sh\n" +
		"# " + gitHookMarker + " v1\n" +
		"# Written by lazygitGo, which runs its hooks here too. Turn it off on the Hooks\n" +
		"# page of lazygitGo, or delete this file.\n" +
		"bin=" + quoted + "\n" +
		"if [ ! -x \"$bin\" ]; then\n" +
		"  echo \"lazygitGo was not found at $bin, so its hooks did not run.\" >&2\n" +
		"  exit 0\n" +
		"fi\n" +
		"exec \"$bin\" hook run " + name + " \"$@\"\n"
}

// writeGitHook writes the file whole or not at all, and marks it runnable.
func writeGitHook(path, script string) error {
	tmp := path + ".lazygitgo-tmp"
	if err := os.WriteFile(tmp, []byte(script), 0o755); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *gitSession) VerifyGitHooks(ctx context.Context) error {
	st, err := s.GitHooksStatus(ctx, "")
	if err != nil {
		return err
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		return errors.New("there is no sh to run Git hooks with on this computer")
	}
	root, err := s.gitText("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	for _, f := range st.Files {
		if f.State != GitHookOurs && f.State != GitHookStale {
			continue
		}
		cmd := exec.CommandContext(ctx, sh, f.Path, "probe")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), GitHookProbeEnv+"=1")
		configureBackgroundCommand(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), GitHookProbeReply) {
			detail := strings.TrimSpace(string(out))
			if detail == "" && err != nil {
				detail = err.Error()
			}
			return fmt.Errorf("%s did not reach lazygitGo: %s", f.Name, detail)
		}
	}
	return nil
}

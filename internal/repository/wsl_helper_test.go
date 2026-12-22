package repository

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestWSLReadOnlyGit(t *testing.T) {
	for line, want := range map[string]bool{
		"status --porcelain":                  true,
		"-c core.quotepath=false log -p":      true,
		"--no-optional-locks diff -- --stdin": true,
		"config --get user.name":              true,
		"symbolic-ref --quiet HEAD":           true,
		"stash list":                          true,
		"worktree list --porcelain":           true,
		"cat-file blob HEAD:a":                true,
		"tag --list -n":                       true,
		"tag v1":                              false,
		"cat-file --batch":                    false,
		"diff --output=x":                     false,
		"config user.name Test":               false,
		"symbolic-ref HEAD refs/heads/x":      false,
		"stash":                               false,
		"stash push":                          false,
		"worktree add x":                      false,
		"remote add a b":                      false,
		"branch -D x":                         false,
		"commit -m status":                    false,
		"push":                                false,
		"-c":                                  false,
	} {
		if got := wslReadOnlyGit(strings.Fields(line)); got != want {
			t.Errorf("read only %q = %v, want %v", line, got, want)
		}
	}
}

// Nothing but a repository inside WSL may start a shell there: not an ordinary
// folder, and no folder at all on macOS or Linux.
func TestWSLHelperOnlyForWSL(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command("git", "status")
	cmd.Dir = dir
	routeWSLGit(cmd)
	if _, ran := runWSLCommand(context.Background(), cmd, false); ran {
		t.Fatal("an ordinary folder ran in WSL")
	}
	if _, ran := wslNamesInShell(context.Background(), dir, []string{"a"}, "true"); ran {
		t.Fatal("files of an ordinary folder were read in WSL")
	}
	if _, _, ok := WSLLocation(`\\wsl.localhost\Ubuntu\home`); ok != (runtime.GOOS == "windows") {
		t.Fatalf("a WSL path is one = %v on %s", ok, runtime.GOOS)
	}
}

// A running shell must answer as wsl.exe does, and survive being cancelled.
func TestWSLHelperMatchesWSL(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	distro, dir, ok := WSLLocation(root)
	if !ok {
		t.Fatalf("%s is not inside WSL", root)
	}
	ctx := context.Background()
	for _, args := range [][]string{
		{"git", "status", "--porcelain=v2", "--branch", "-z"},
		{"git", "log", "-3", "--format=%H%x00%an%n%s"},
		{"git", "show", "HEAD", "--stat", "-p"},
		{"git", "rev-parse", "--verify", "no-such-ref"},
		{"git", "show-ref", "--verify", "--quiet", "refs/heads/no-such-branch"},
		{"printf", `%s\n`, "a b", "", "'\"$x", "中文\nline"},
	} {
		var stdout, stderr bytes.Buffer
		plain := exec.Command("wsl.exe", append([]string{"--distribution", distro, "--cd", dir, "--exec"}, args...)...)
		plain.Stdout, plain.Stderr = &stdout, &stderr
		configureBackgroundCommand(plain)
		_ = plain.Run()
		result, ran := runInWSLHelper(ctx, distro, dir, false, args, "")
		if !ran {
			t.Fatalf("%q did not run on a shell", args)
		}
		if result.code != plain.ProcessState.ExitCode() || !bytes.Equal(result.stdout, stdout.Bytes()) || !bytes.Equal(result.stderr, stderr.Bytes()) {
			t.Errorf("%q = %d %q %q, wsl.exe gives %d %q %q", args, result.code, result.stdout, result.stderr,
				plain.ProcessState.ExitCode(), stdout.Bytes(), stderr.Bytes())
		}
	}
	// Input arrives whole, NULs and all, and does not spill into the next request.
	input := "one\x00two words\x00中文\x00"
	for range 2 {
		if result, ran := runInWSLHelper(ctx, distro, dir, false, []string{"cat"}, input); !ran || string(result.stdout) != input {
			t.Fatalf("input came back as %q, ran=%v", result.stdout, ran)
		}
	}
	cancelled, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, ran := runInWSLHelper(cancelled, distro, dir, false, []string{"sleep", "20"}, ""); ran || time.Since(started) > 10*time.Second {
		t.Fatalf("a cancelled command ran=%v after %s", ran, time.Since(started))
	}
	if _, ran := runInWSLHelper(ctx, distro, "/no/such/folder", false, []string{"true"}, ""); ran {
		t.Error("a missing folder was reported as run")
	}
	const runs = 20
	started = time.Now()
	for range runs {
		if _, ran := runInWSLHelper(ctx, distro, dir, false, []string{"git", "status", "--porcelain"}, ""); !ran {
			t.Fatal("status did not run on a shell")
		}
	}
	t.Logf("git status on a running shell: %s each", time.Since(started)/runs)
}

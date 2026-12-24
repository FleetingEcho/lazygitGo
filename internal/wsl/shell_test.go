package wsl

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

func TestOrdinaryFolderIsNotRead(t *testing.T) {
	dir := t.TempDir()
	if _, ran := namesInShell(context.Background(), dir, []string{"a"}, "true"); ran {
		t.Fatal("files of an ordinary folder were read in WSL")
	}
}

// A running shell must answer as wsl.exe does, and survive being cancelled.
func TestShellMatchesWSL(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	distro, dir, ok := Location(root)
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
		executil.ConfigureBackgroundCommand(plain)
		_ = plain.Run()
		result, ran := Run(ctx, distro, dir, false, args, "")
		if !ran {
			t.Fatalf("%q did not run on a shell", args)
		}
		if result.Code != plain.ProcessState.ExitCode() || !bytes.Equal(result.Stdout, stdout.Bytes()) || !bytes.Equal(result.Stderr, stderr.Bytes()) {
			t.Errorf("%q = %d %q %q, wsl.exe gives %d %q %q", args, result.Code, result.Stdout, result.Stderr,
				plain.ProcessState.ExitCode(), stdout.Bytes(), stderr.Bytes())
		}
	}
	// Input arrives whole, NULs and all, and does not spill into the next request.
	input := "one\x00two words\x00中文\x00"
	for range 2 {
		if result, ran := Run(ctx, distro, dir, false, []string{"cat"}, input); !ran || string(result.Stdout) != input {
			t.Fatalf("input came back as %q, ran=%v", result.Stdout, ran)
		}
	}
	cancelled, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, ran := Run(cancelled, distro, dir, false, []string{"sleep", "20"}, ""); ran || time.Since(started) > 10*time.Second {
		t.Fatalf("a cancelled command ran=%v after %s", ran, time.Since(started))
	}
	if _, ran := Run(ctx, distro, "/no/such/folder", false, []string{"true"}, ""); ran {
		t.Error("a missing folder was reported as run")
	}
	const runs = 20
	started = time.Now()
	for range runs {
		if _, ran := Run(ctx, distro, dir, false, []string{"git", "status", "--porcelain"}, ""); !ran {
			t.Fatal("status did not run on a shell")
		}
	}
	t.Logf("git status on a running shell: %s each", time.Since(started)/runs)
}

package repository

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// Exercise the host program without requiring an SSH daemon in the test suite.
type localStatsExecutor struct{ calls int }

func (e *localStatsExecutor) RunStreaming(ctx context.Context, options sshworkspace.ExecOptions, name string, args ...string) (sshworkspace.ExecResult, error) {
	e.calls++
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = options.Dir, options.Stdin, options.Stdout, options.Stderr
	err := cmd.Run()
	return sshworkspace.ExecResult{ExitCode: cmd.ProcessState.ExitCode()}, err
}

func TestSSHBackgroundFileStats(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the host helper runs on a POSIX SSH host")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("host helper needs Python 3")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, path), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("tracked", []byte("one\n"))
	runGit(t, dir, "add", "tracked")
	runGit(t, dir, "commit", "-m", "base")
	write("tracked", []byte("two\n"))
	runGit(t, dir, "add", "tracked")
	write("tracked", []byte("two\nthree"))
	files := []File{{Path: "tracked", Tracked: true, Staged: true, Unstaged: true}}
	for name, data := range map[string][]byte{
		"empty":           nil,
		"odd\n\xff' name": []byte("a\nb"),
		"cached":          []byte("abcd"),
		"binary":          append(bytes.Repeat([]byte("x"), 7999), 0),
		"late-nul":        append(bytes.Repeat([]byte("x"), 8000), 0, '\n'),
		"pointer":         []byte("version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.Repeat("a", 64) + "\nsize 2\n"),
		"oversize":        bytes.Repeat([]byte("x"), maxUntrackedLineStatsBytes+1),
	} {
		write(name, data)
		files = append(files, File{Path: name})
	}
	for path, target := range map[string]string{"file-link": "cached", "dir-link": ".", "broken-link": "missing"} {
		if err := os.Symlink(target, filepath.Join(dir, path)); err != nil {
			t.Fatal(err)
		}
		files = append(files, File{Path: path})
	}
	ctx := context.Background()
	session, err := (Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	repo := session.(*gitSession)
	want, err := repo.OpeningFileStats(ctx, files)
	if err != nil {
		t.Fatal(err)
	}
	executor := &localStatsExecutor{}
	repo.sshClient = &sshworkspace.Client{}
	repo.remote = sshRunnerForTest(executor)
	// The accelerated path must not stat or open any untracked path over SFTP.
	repo.files = errorInjectedSessionFiles{statErr: os.ErrPermission, openErr: os.ErrPermission}
	for i := 1; i <= 2; i++ {
		got, err := repo.OpeningFileStats(ctx, files)
		if err != nil || !reflect.DeepEqual(got, want) || executor.calls != i {
			t.Fatalf("pass %d, %d host calls, err %v; counts match = %v", i, executor.calls, err, reflect.DeepEqual(got, want))
		}
		if repo.sshUntrackedCache["cached"].Stamp == "" {
			t.Fatal("host counts were not cached")
		}
	}
	// Preserve both size and mtime. Replacing the inode still invalidates the count.
	info, err := os.Stat(filepath.Join(dir, "cached"))
	if err != nil {
		t.Fatal(err)
	}
	write("replacement", []byte("a\nb\n"))
	replacement := filepath.Join(dir, "replacement")
	if err := os.Chtimes(replacement, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, filepath.Join(dir, "cached")); err != nil {
		t.Fatal(err)
	}
	got, err := repo.OpeningFileStats(ctx, []File{{Path: "cached"}, {Path: "file-link"}})
	if err != nil || got[0].LinesAdded != 2 || got[1].LinesAdded != 2 {
		t.Fatalf("replaced file: %+v, %v", got, err)
	}

	t.Run("missing interpreter falls back once", func(t *testing.T) {
		missing := &fakeSSHExecutor{hook: func(context.Context, sshworkspace.ExecOptions) (sshworkspace.ExecResult, error) {
			return sshworkspace.ExecResult{ExitCode: 127}, errors.New("python3 not found")
		}}
		repo.remote = sshRunnerForTest(missing)
		repo.files = localSessionFiles{}
		for range 2 {
			got, err := repo.OpeningFileStats(ctx, []File{{Path: "odd\n\xff' name"}})
			if err != nil || got[0].LinesAdded != 2 {
				t.Fatalf("fallback: %+v, %v", got, err)
			}
		}
		if len(missing.calls) != 1 {
			t.Fatalf("missing interpreter probed %d times", len(missing.calls))
		}
	})
	t.Run("cancellation avoids fallback", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		repo.sshBatchUnavailable.Store(false)
		repo.remote = sshRunnerForTest(&fakeSSHExecutor{hook: func(context.Context, sshworkspace.ExecOptions) (sshworkspace.ExecResult, error) {
			cancel()
			return sshworkspace.ExecResult{ExitCode: -1}, io.ErrClosedPipe
		}})
		got, err := repo.OpeningFileStats(ctx, files)
		if got != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled SSH read = %v, %v", got, err)
		}
	})
}

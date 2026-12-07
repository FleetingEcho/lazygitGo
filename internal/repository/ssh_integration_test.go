package repository

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"

	"github.com/stefanhaller/git-todo-parser/todo"
)

func TestOpenSSHWorkspaceRealOpenSSH(t *testing.T) {
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) {
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	t.Run("partial core snapshots", func(t *testing.T) {
		if _, err := exec.LookPath("python3"); err != nil {
			t.Skip("optional SSH batch helper needs Python 3")
		}
		dir := t.TempDir()
		runGit(t, dir, "init", "--initial-branch=main")
		session, err := OpenSSHWorkspace(ctx, client, workspace.Location{Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: dir}, nil)
		if err != nil {
			t.Fatal(err)
		}
		repo := session.(*gitSession)
		counter := &countingSSHExecutor{sshCommandExecutor: repo.remote.client}
		repo.remote.client = counter
		check := func(t *testing.T, branch, head string, files int) {
			t.Helper()
			for range 2 {
				counter.calls = 0
				snapshot, err := repo.CoreSnapshot(ctx)
				if err != nil || snapshot.Branch != branch || snapshot.Head != head || snapshot.HeadHash != head ||
					snapshot.HeadBranch != nil || len(snapshot.Files) != files {
					t.Fatalf("branch=%q head=%q hash=%q headBranch=%+v files=%+v err=%v",
						snapshot.Branch, snapshot.Head, snapshot.HeadHash, snapshot.HeadBranch, snapshot.Files, err)
				}
				if files == 1 && (snapshot.Files[0].LinesAdded != 2 || snapshot.Files[0].LinesDeleted != 1) {
					t.Fatalf("unexpected line counts: %+v", snapshot.Files[0])
				}
				if counter.calls != 1 {
					t.Errorf("core snapshot used %d SSH commands, want 1", counter.calls)
				}
			}
		}
		t.Run("unborn", func(t *testing.T) { check(t, "main", "", 0) })

		file := filepath.Join(dir, "tracked")
		if err := os.WriteFile(file, []byte("old\n"), 0600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "tracked")
		t.Run("staged before first commit", func(t *testing.T) {
			snapshot, err := repo.CoreSnapshot(ctx)
			if err != nil || len(snapshot.Files) != 1 || !snapshot.Files[0].Staged ||
				snapshot.Files[0].LinesAdded != 1 || snapshot.Files[0].LinesDeleted != 0 {
				t.Fatalf("unborn branch lost its staged line counts: files=%+v err=%v", snapshot.Files, err)
			}
		})
		runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "base")
		runGit(t, dir, "checkout", "--detach")
		head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
		if err := os.WriteFile(file, []byte("new\nlines\n"), 0600); err != nil {
			t.Fatal(err)
		}
		t.Run("detached", func(t *testing.T) { check(t, head, head, 1) })

		t.Run("failed numstat", func(t *testing.T) {
			runGit(t, dir, "switch", "main")
			runGit(t, dir, "add", "tracked")
			// Status can compare the two blob IDs. Numstat needs the old contents.
			blob := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD:tracked"))
			if err := os.Remove(filepath.Join(dir, ".git", "objects", blob[:2], blob[2:])); err != nil {
				t.Fatal(err)
			}
			counter.calls = 0
			batch := repo.readSSHCoreBatch(ctx, true)
			if batch == nil || batch.Numstat != nil || string(batch.Status) != "M  tracked\x00" {
				t.Fatalf("failed line count discarded status or supplied an empty diff: %+v", batch)
			}
			if _, err := repo.coreSnapshot(ctx, batch, false); err == nil || !strings.Contains(err.Error(), "load tracked line statistics") {
				t.Fatalf("expected the line statistics reader to report the missing blob, got %v", err)
			}
			if counter.calls > 3 {
				t.Errorf("handling a failed numstat took %d SSH commands; expected only the batch, diff and HEAD check", counter.calls)
			}
		})
	})

	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "lazygitGo Test")
	runGit(t, dir, "config", "user.email", "lazygitgo@example.com")
	binary := []byte{0, 0xff, 0xfe, 'P', 'N', 'G', 0, 1, 2, '\n'}
	if err := os.WriteFile(filepath.Join(dir, "image.bin"), binary, 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "image.bin")
	runGit(t, dir, "commit", "-m", "root")
	for _, name := range []string{"middle", "head"} {
		if err := os.WriteFile(filepath.Join(dir, "history.txt"), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "history.txt")
		runGit(t, dir, "commit", "-m", name)
	}
	if err := os.WriteFile(filepath.Join(dir, "untracked.bin"), []byte{0, 1, 0xff}, 0o600); err != nil {
		t.Fatal(err)
	}

	// A GUI launched from another checkout must never send its repository
	// location through the SSH environment.
	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), "not-a-repository"))
	t.Setenv("GIT_WORK_TREE", t.TempDir())
	session, err := openFullRepositorySessionForTest(OpenSSHWorkspace(ctx, client, workspace.Location{
		Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: dir,
	}, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer session.(interface{ Close() error }).Close()
	if session.(interface{ SSHClient() *sshworkspace.Client }).SSHClient() != client {
		t.Fatal("session did not retain its SSH client")
	}
	if got := session.(interface{ Workspace() workspace.Location }).Workspace(); got.ProfileID != server.Profile.ID || got.Root != dir {
		t.Fatalf("Workspace() = %#v", got)
	}

	t.Run("batched Changes reads match individual commands", func(t *testing.T) {
		if _, err := exec.LookPath("python3"); err != nil {
			t.Skip("optional SSH batch helper needs Python 3")
		}
		path := filepath.Join(dir, "new\nfile.txt")
		if err := os.WriteFile(path, []byte("staged\n"), 0600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "--git-dir", filepath.Join(dir, ".git"), "--work-tree", dir, "add", "--", filepath.Base(path))
		t.Cleanup(func() {
			runGit(t, dir, "--git-dir", filepath.Join(dir, ".git"), "--work-tree", dir, "reset", "--quiet", "HEAD", "--", filepath.Base(path))
			if err := os.Remove(path); err != nil {
				t.Error(err)
			}
		})
		if err := os.WriteFile(path, []byte("both\nstates\n"), 0600); err != nil {
			t.Fatal(err)
		}
		repo := session.(*gitSession)
		batch := repo.readSSHCoreBatch(ctx, true)
		if batch == nil || batch.Numstat == nil {
			t.Fatal("expected batched status and tracked line counts")
		}
		got, err := repo.coreSnapshot(ctx, batch, false)
		if err != nil {
			t.Fatal(err)
		}
		openBatch := repo.readSSHCoreBatch(ctx, false)
		if openBatch == nil || openBatch.Numstat != nil {
			t.Fatal("initial SSH read computed line counts")
		}
		opening, err := repo.OpeningSnapshot(ctx)
		if err != nil || !opening.FileStatsDeferred {
			t.Fatalf("opening SSH snapshot deferred = %v; err = %v", opening.FileStatsDeferred, err)
		}
		enriched, err := repo.OpeningFileStats(ctx, opening.Files)
		if err != nil || !reflect.DeepEqual(enriched, got.Files) {
			t.Fatalf("deferred SSH counts differ from the core snapshot: %v", err)
		}
		repo.sshBatchUnavailable.Store(true)
		defer repo.sshBatchUnavailable.Store(false)
		want, err := repo.coreSnapshot(ctx, nil, false)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("batched and individual snapshots differ: error %v", err)
		}
	})

	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Branch != "main" || len(snapshot.Commits) != 3 {
		t.Fatalf("snapshot = branch %q, commits %d", snapshot.Branch, len(snapshot.Commits))
	}
	var untracked File
	for _, file := range snapshot.Files {
		if file.Path == "untracked.bin" {
			untracked = file
		}
	}
	patch, err := session.WorkingTreeFilePatch(ctx, untracked)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(patch, "GIT binary patch") || !strings.Contains(patch, "untracked.bin") {
		t.Fatalf("untracked binary patch = %q", patch)
	}

	// Exercise the SSH session's byte stream directly with invalid UTF-8.
	blob, err := session.(*gitSession).gitBlobMedia("HEAD:image.bin")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(blob.Data, binary) {
		t.Fatalf("binary blob = %v, want %v", blob.Data, binary)
	}
	var middle Commit
	for _, commit := range snapshot.Commits {
		if commit.Subject == "middle" {
			middle = commit
		}
	}
	if middle.Hash == "" {
		t.Fatal("middle commit not found")
	}
	if err := session.RewordCommit(ctx, middle, "middle reworded", "remote body"); err != nil {
		t.Fatal(err)
	}
	history, err := session.RecentCommits(ctx, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 3 || history[1].Subject != "middle reworded" {
		t.Fatalf("history after remote reword = %#v", history)
	}

	concrete := session.(*gitSession)
	if err := concrete.runRemoteRebase("HEAD~2", remoteRebaseOptions{
		transform: func(todos []todo.Todo) ([]todo.Todo, error) {
			for i := range todos {
				if todos[i].Commit != "" {
					todos[i].Command = todo.Edit
					break
				}
			}
			return todos, nil
		},
	}); err != nil {
		stdout, stderr, _ := concrete.cmd.New([]string{"git", "status", "--short", "--branch"}).RunWithOutputs()
		t.Fatalf("remote edit rebase: %v; state: %#v; status: %q / %q", err, concrete.workingTreeState(), stdout, stderr)
	}
	if !concrete.workingTreeState().Rebasing {
		t.Fatal("edit stop did not leave a rebase in progress")
	}
	withTodo, err := concrete.recentCommits(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(withTodo) == 0 || !withTodo[0].IsTODO() || withTodo[0].Name != "head" {
		t.Fatalf("remote pending rebase history = %#v", withTodo)
	}
	if err := concrete.finishGitOperation("rebase", "abort"); err != nil {
		t.Fatal(err)
	}
}

type countingSSHExecutor struct {
	sshCommandExecutor
	calls int
}

func (c *countingSSHExecutor) RunStreaming(ctx context.Context, options sshworkspace.ExecOptions, name string, args ...string) (sshworkspace.ExecResult, error) {
	c.calls++
	return c.sshCommandExecutor.RunStreaming(ctx, options, name, args...)
}

func TestOpenSSHWorkspaceRecoveryRealOpenSSH(t *testing.T) {
	t.Parallel()
	enableSafetyJournalForTest(t)
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) {
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "lazygitGo Test")
	runGit(t, dir, "config", "user.email", "lazygitgo@example.com")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt")
	runGit(t, dir, "commit", "-m", "root")
	if err := os.WriteFile(filepath.Join(dir, "untracked.bin"), []byte{0, 1, 0xff}, 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest(OpenSSHWorkspace(ctx, client, workspace.Location{
		Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: dir,
	}, nil))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var untracked File
	for _, file := range snapshot.Files {
		if file.Path == "untracked.bin" {
			untracked = file
		}
	}
	if untracked.Path == "" {
		t.Fatal("untracked recovery fixture was not loaded")
	}
	if err := session.Discard(ctx, untracked); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Stat(filepath.Join(dir, "untracked.bin")); !os.IsNotExist(err) {
		t.Fatalf("remote untracked file still exists, Stat error = %v", err)
	}
	snapshots, err := session.WorkSnapshots(ctx)
	if err != nil || len(snapshots) == 0 {
		t.Fatalf("WorkSnapshots() = %#v, %v", snapshots, err)
	}
	record := onlyOperation(t, session)
	if record.Snapshot == nil {
		t.Fatal("SSH recovery is missing its before snapshot")
	}
	if err := session.RestoreWorkSnapshot(ctx, *record.Snapshot); err != nil {
		t.Fatal(err)
	}
	restored, err := client.ReadFile(filepath.Join(dir, "untracked.bin"))
	if err != nil || !bytes.Equal(restored, []byte{0, 1, 0xff}) {
		t.Fatalf("restored binary = %v, %v", restored, err)
	}

	exclude := filepath.Join(dir, ".git", "info", "exclude")
	if err := client.WriteFileAtomic(exclude, []byte("existing-without-newline"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.ExcludeFile(ctx, untracked); err != nil {
		t.Fatal(err)
	}
	excludeContent, err := client.ReadFile(exclude)
	if err != nil || string(excludeContent) != "existing-without-newline\n/untracked.bin\n" {
		t.Fatalf("remote exclude = %q, %v", excludeContent, err)
	}

	// Exercise the remote status replacement's conflict and attribute reads.
	runGit(t, dir, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("tracked.txt conflict-marker-size=12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt", ".gitattributes")
	runGit(t, dir, "commit", "-m", "feature")
	runGit(t, dir, "checkout", "main")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt")
	runGit(t, dir, "commit", "-m", "main")
	mergeOutput, mergeErr := exec.Command("git", "-C", dir, "merge", "feature").CombinedOutput()
	if mergeErr == nil {
		t.Fatalf("conflicting merge unexpectedly succeeded: %s", mergeOutput)
	}
	conflictSnapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	foundConflict := false
	for _, file := range conflictSnapshot.Files {
		if file.Path == "tracked.txt" && file.HasMergeConflicts && file.HasInlineMergeConflicts && file.ConflictMarkerSize == 12 {
			foundConflict = true
		}
	}
	if !foundConflict {
		t.Fatalf("remote conflict status = %#v", conflictSnapshot.Files)
	}
}

//go:build windows

package repository

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
)

func TestWindowsWatchSurvivesWorkerThreadExit(t *testing.T) {
	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	// Keep the test driver off the thread used to submit the read.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	root := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	ready := make(chan error)
	retiring := make(chan struct{})
	done := make(chan struct{})
	edited := make(chan struct{})
	sawEdit := sync.OnceFunc(func() { close(edited) })
	go func() {
		defer close(done)
		// Let this worker run when the reader blocks on ready,
		// between submitting its first read and waiting for completion.
		go func() {
			runtime.LockOSThread() // exit with the thread, like MyGo's D3D11 waiter
			close(retiring)
		}()
		readDirectoryTree(ctx, root, func(name string) bool {
			// An aborted read also requests a refresh. Require the actual filename.
			if name == "edit.txt" {
				sawEdit()
			}
			return true
		}, make(chan struct{}, 1), ready)
	}()
	<-retiring
	err := <-ready
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			t.Error("watch did not stop after cancellation")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "edit.txt"), []byte("edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-edited:
	case <-done:
		t.Fatal("watch stopped while its context was live")
	case <-time.After(4 * time.Second):
		t.Fatal("watch missed the edit after worker exit")
	}
}

func TestWindowsWatchNotificationBatch(t *testing.T) {
	// The object and the source edit can arrive in the same completion.
	record := func(name string, last bool) []byte {
		units := utf16.Encode([]rune(name))
		buf := make([]byte, (12+2*len(units)+3)&^3)
		if !last {
			binary.LittleEndian.PutUint32(buf, uint32(len(buf)))
		}
		binary.LittleEndian.PutUint32(buf[8:], uint32(2*len(units)))
		for i, unit := range units {
			binary.LittleEndian.PutUint16(buf[12+2*i:], unit)
		}
		return buf
	}
	relevant := func(name string) bool { return name == `src\日本語.go` }
	ignored := record(`objects\pack\one`, true)
	if hasRepositoryChange(ignored, relevant) {
		t.Fatal("an excluded path requested a refresh")
	}
	batch := append(record(`objects\pack\one`, false), record(`src\日本語.go`, true)...)
	if !hasRepositoryChange(batch, relevant) {
		t.Fatal("a source edit following an excluded path was lost")
	}
	if !hasRepositoryChange(ignored[:13], relevant) {
		t.Fatal("incomplete notification did not request a refresh")
	}
}

func TestWindowsWatchLinkedWorktree(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	repo, linked := filepath.Join(dir, "main"), filepath.Join(dir, "linked")
	runGit(t, dir, "init", "--initial-branch=main", repo)
	runGit(t, repo, "-c", "user.name=Watcher", "-c", "user.email=watch@example.org", "commit", "--allow-empty", "-m", "base")
	runGit(t, repo, "worktree", "add", "-b", "linked", linked)

	common := filepath.Join(repo, ".git")
	private := filepath.Join(common, "worktrees", "linked")
	nested := filepath.Join(linked, "src", "deep")
	for _, path := range []string{nested, filepath.Join(private, fsmonitorDaemonDir)} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	session, err := (Opener{}).Open(context.Background(), linked)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events, err := session.(WatchingSession).Watch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	write := func(path string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("test"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The common watch also covers the linked worktree's private metadata.
	// Neither root should turn fsmonitor's own writes into a refresh loop.
	write(filepath.Join(private, fsmonitorDaemonDir, "cookie"))
	write(filepath.Join(common, "objects", "ignored-object"))
	select {
	case <-events:
		t.Fatal("object or fsmonitor activity requested a refresh")
	case <-time.After(3 * repositoryEventDelay):
	}

	for _, path := range []string{
		filepath.Join(nested, "file.txt"),
		filepath.Join(private, "ORIG_HEAD"),
		filepath.Join(common, "refs", "heads", "external"),
	} {
		write(path)
		waitRepositoryEvent(t, events)
	}
	cancel()
	select {
	case _, ok := <-events:
		if ok {
			t.Fatal("unexpected event after cancellation")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("cancellation did not release the linked worktree watches")
	}
}

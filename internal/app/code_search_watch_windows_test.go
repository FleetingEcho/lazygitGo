package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWindowsFlitWatchFollowsListedFolders(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"src", "build"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	l := &liveFlit{
		ctx: ctx, base: codeSearchIndexManifest{Root: root}, pending: map[string]uint64{},
		wake: make(chan struct{}, 1), watchPaths: make(chan []string, 1),
	}
	ready, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		l.watch([]string{"src/main.go"}, ready)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	<-ready

	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte("text"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The ignored folder's file comes first: once the listed one is seen, its
	// event would have been too.
	write(`build\out.o`)
	write(`src\main.go`)
	deadline := time.Now().Add(5 * time.Second)
	for {
		l.queue.Lock()
		_, seen := l.pending["src/main.go"]
		_, ignored := l.pending["build/out.o"]
		l.queue.Unlock()
		if ignored {
			t.Fatal("an unlisted folder's file was followed")
		}
		if seen {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the listed file's change was missed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

//go:build !windows

package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/fsnotify/fsnotify"
)

func TestAddWatchTreeHonorsCancellation(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	watcher, err := fsnotify.NewBufferedWatcher(1)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = addWatchTree(ctx, watcher, nil, root, func(string, os.DirEntry) bool { return false })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the cancelled walk returned %v, want context.Canceled", err)
	}
	if paths := watcher.WatchList(); len(paths) != 0 {
		t.Fatalf("the cancelled walk installed watches: %v", paths)
	}
}

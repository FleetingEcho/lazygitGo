package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFolderWatchTellsOfChanges(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "nested", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events, err := FolderWatch{Root: root}.Watch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	quiet := func() {
		for {
			select {
			case <-events:
			case <-time.After(400 * time.Millisecond):
				return
			}
		}
	}
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	told := func(what string) {
		t.Helper()
		select {
		case <-events:
		case <-time.After(5 * time.Second):
			t.Fatalf("not told of %s", what)
		}
		quiet()
	}
	quiet() // what the folder's own creation may still send
	write("new.txt")
	told("a new file")
	if err := os.Mkdir(filepath.Join(root, "made"), 0o755); err != nil {
		t.Fatal(err)
	}
	told("a new folder")
	write("made/inner.txt")
	told("a file in the new folder")
	if err := os.Remove(filepath.Join(root, "new.txt")); err != nil {
		t.Fatal(err)
	}
	told("a file that went")
	cancel()
	for range events {
	}
}

package dirwatch

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFollowNamesChanges(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "src", "deep")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	type change struct {
		name       string
		structural bool
	}
	seen := make(chan change, 64)
	ready, done := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(done)
		_ = Follow(ctx, root, ready, func(name string, structural bool) {
			seen <- change{name, structural}
		}, func() {})
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	if err := <-ready; err != nil {
		t.Fatal(err)
	}
	wait := func(want change) {
		t.Helper()
		deadline := time.After(4 * time.Second)
		for {
			select {
			case got := <-seen:
				if got == want {
					return
				}
			case <-deadline:
				t.Fatalf("no change %+v", want)
			}
		}
	}
	file := filepath.Join(nested, "file.txt")
	if err := os.WriteFile(file, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	wait(change{`src\deep\file.txt`, true})
	wait(change{`src\deep\file.txt`, false})
	// A folder above a watched file can still be renamed.
	if err := os.Rename(filepath.Join(root, "src"), filepath.Join(root, "moved")); err != nil {
		t.Fatal(err)
	}
	wait(change{"moved", true})
}

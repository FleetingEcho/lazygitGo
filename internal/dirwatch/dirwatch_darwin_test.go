package dirwatch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFollowNamesChanges(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "src", "deep")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	seen := make(chan string, 256)
	stop, err := Follow(root, func(path string, structural bool) {
		if structural {
			seen <- path
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	wait := func(want string) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for {
			select {
			case got := <-seen:
				if got == want {
					return
				}
			case <-deadline:
				t.Fatalf("no change to %s", want)
			}
		}
	}
	file := filepath.Join(nested, "file.txt")
	if err := os.WriteFile(file, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	wait(file)
	// A folder above a watched file can still be renamed.
	moved := filepath.Join(root, "moved")
	if err := os.Rename(filepath.Join(root, "src"), moved); err != nil {
		t.Fatal(err)
	}
	wait(moved)
}

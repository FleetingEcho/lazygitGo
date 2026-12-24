package wsl

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

func TestWatchFiles(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	distro, dir, _ := Location(root)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes, err := WatchFiles(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	in := func(line string) {
		if out, err := executil.CommandContext(context.Background(), "wsl.exe", "--distribution", distro, "--cd", dir, "--exec", "sh", "-c", line).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	wait := func(line, name string) {
		in(line)
		deadline := time.After(10 * time.Second)
		for {
			select {
			case change := <-changes:
				if change.Name == name {
					t.Log(line, change.Structural)
					return
				}
			case <-deadline:
				t.Fatalf("%q did not report %s", line, name)
			}
		}
	}
	t.Cleanup(func() { in("rm -f 'new file'; git checkout -q HEAD -- a") })
	wait("echo x >'new file'", "new file")
	wait("echo yy >>'new file'", "new file")
	wait("rm 'new file'", "new file")
	wait("echo z >>a", "a")
	wait("git checkout -q -- a", "a")
}

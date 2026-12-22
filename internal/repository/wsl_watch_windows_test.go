package repository

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestWSLWatch(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	distro, dir, ok := WSLLocation(root)
	if !ok {
		t.Fatal(root)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events, err := watchWSLRepository(ctx, distro, dir)
	if err != nil {
		t.Fatal(err)
	}
	in := func(line string) {
		if out, err := hidden(exec.Command("wsl.exe", "--distribution", distro, "--cd", dir, "--exec", "sh", "-c", line)).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	t.Cleanup(func() { in("git checkout -q -- a; git branch -qD lazygitgo-watch-test") })
	for _, step := range []string{"echo one >>a", "echo two >>a", "git branch lazygitgo-watch-test"} {
		started := time.Now()
		in(step)
		select {
		case <-events:
			t.Log(step, time.Since(started))
		case <-time.After(10 * time.Second):
			t.Fatalf("no event after %q", step)
		}
	}
	select {
	case <-events:
		t.Fatal("an event with nothing changed")
	case <-time.After(5 * time.Second):
	}
	cancel()
	for range events {
	}
}

func TestWSLWatchFiles(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	distro, dir, _ := WSLLocation(root)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes, err := WatchWSLFiles(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	in := func(line string) {
		if out, err := hidden(exec.Command("wsl.exe", "--distribution", distro, "--cd", dir, "--exec", "sh", "-c", line)).CombinedOutput(); err != nil {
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

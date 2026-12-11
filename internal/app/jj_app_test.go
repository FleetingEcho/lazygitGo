package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func runJJIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.Command("jj", append([]string{"--quiet"}, args...)...)
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("jj %v: %v\n%s", args, err, output)
	}
}

// A colocated jj repository opens with jj: History shows the working-copy
// commit with its jj marks, and the head is named by the parent's bookmark.
func TestJJRepositoryOpensWithJJHistory(t *testing.T) {
	if _, err := exec.LookPath("jj"); err != nil {
		t.Skip("jj is not installed")
	}
	config := filepath.Join(t.TempDir(), "jj.toml")
	if err := os.WriteFile(config, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JJ_CONFIG", config)
	t.Setenv("JJ_USER", "Desktop Test")
	t.Setenv("JJ_EMAIL", "desktop@example.com")
	dir := t.TempDir()
	runJJIn(t, dir, "git", "init", "--colocate")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runJJIn(t, dir, "commit", "-m", "first")
	runJJIn(t, dir, "bookmark", "create", "main", "-r", "@-")

	repository.SetJJEnabled(true)
	t.Cleanup(func() { repository.SetJJEnabled(false) })
	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.workspaceTab = sectionHistory
	updated := newUpdates()
	a.update = updated.update
	a.path = dir
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)
	h.waitFor(t, "the jj history", func() bool {
		return len(a.snapshot.Commits) == 2 && a.snapshot.Commits[0].WorkingCopy
	})
	h.tester.Frame()
	if a.errMessage != "" || a.snapshot.Branch != "main" {
		t.Fatalf("error %q, branch %q; want no error and the bookmark main", a.errMessage, a.snapshot.Branch)
	}
	for _, label := range []string{"jj", "Working copy", "(no description set)", "first"} {
		if !h.tester.HasText(label) {
			t.Errorf("History has no %q: %q", label, h.texts())
		}
	}
}

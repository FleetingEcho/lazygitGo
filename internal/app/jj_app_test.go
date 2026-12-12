package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
		if os.Getenv("LAZYGITGO_TEST_REQUIRE_JJ") == "1" {
			t.Fatalf("jj is required: %v", err)
		}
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

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed in the working copy\n"), 0o600); err != nil {
		t.Fatal(err)
	}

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
	for _, section := range []int{sectionStash, sectionWorktrees, sectionSubmodules, sectionPullRequests} {
		if a.sectionVisible(section) {
			t.Errorf("the sidebar shows %s in a jj repository", workspaceSections[section])
		}
	}
	for section, want := range map[int]string{sectionBranches: "Bookmarks", sectionReflog: "Operation log"} {
		if got := a.sectionLabel(section); got != want {
			t.Errorf("the %s page is called %q in a jj repository; want %q", workspaceSections[section], got, want)
		}
	}
	a.setWorkspaceTab(sectionGraph)
	h.tester.Frame()
	h.waitFor(t, "the jj graph", func() bool {
		rows := a.visibleCommits()
		return len(rows) > 0 && rows[0].WorkingCopy
	})
	a.setWorkspaceTab(sectionChanges)
	h.tester.Frame()
	h.waitFor(t, "the jj working-copy diff", func() bool { return a.diffPatch != "" })
	if !strings.Contains(a.diffPatch, "+changed in the working copy") || h.tester.HasText("Staged Changes") {
		t.Fatalf("expected a working-copy diff without a staging section, got %q; text: %q", a.diffPatch, h.texts())
	}

	if !h.tester.HasText("Describe") || h.tester.HasText("Commit message") {
		t.Errorf("Changes has no description box for jj: %q", h.texts())
	}
	a.commitSummary = "described in the window"
	a.jjWrite(false)
	h.waitFor(t, "the new description", func() bool {
		return len(a.snapshot.Commits) > 0 && a.snapshot.Commits[0].Subject == "described in the window"
	})
	if a.commitSummary != "" {
		t.Errorf("the description stays in the box: %q", a.commitSummary)
	}

	h.waitFor(t, "the jj operation log", func() bool { return len(a.snapshot.Reflog) > 0 })
	a.setWorkspaceTab(sectionReflog)
	h.tester.Frame()
	h.waitFor(t, "the jj operation detail", func() bool {
		return a.operationDetail.view != nil || a.operationDetail.text != "" || a.operationDetail.failure != ""
	})
	h.tester.Frame()
	if a.operationDetail.failure != "" || !h.tester.HasText("A jj operation") {
		t.Fatalf("operation detail failed: %+v; text: %q", a.operationDetail, h.texts())
	}

}

// jjFakeSession is a session that says jj reads its repository.
type jjFakeSession struct{ repository.Session }

func (jjFakeSession) JJ() bool { return true }

// History is jj's own list. The branch filter that commit pages open with would
// give it to Git, which has neither the working copy nor the change IDs; the
// Graph, which Git reads, keeps it.
func TestJJHistoryOpensWithoutABranchFilter(t *testing.T) {
	for _, allBranches := range []bool{false, true} {
		for _, jj := range []bool{false, true} {
			testJJHistoryFilter(t, jj, allBranches)
		}
	}
}

func testJJHistoryFilter(t *testing.T, jj, allBranches bool) {
	t.Helper()
	h := menuTestApp(t)
	h.app.settings.GraphAllBranches = allBranches
	if jj {
		h.app.session = jjFakeSession{h.app.session}
	}
	// Opening the fixture already gave both pages their default.
	h.app.commitQueryFor(sectionHistory).reset()
	h.app.commitQueryFor(sectionGraph).reset()
	h.app.applyDefaultCommitFilters(h.app.snapshot)
	if history := h.app.commitQueryFor(sectionHistory).narrows(); history == jj {
		t.Errorf("jj %v, all branches %v: History opened with a branch filter = %v", jj, allBranches, history)
	}
	if graph := h.app.commitQueryFor(sectionGraph); graph.narrows() != true || graph.all != allBranches {
		t.Errorf("jj %v, all branches %v: the Graph opened with all = %v, narrows = %v", jj, allBranches, graph.all, graph.narrows())
	}
}

// A page that manages Git-only state leaves the sidebar of a jj repository,
// and the one on screen gives way to another.
func TestJJHidesPagesWithoutAJJCounterpart(t *testing.T) {
	h := menuTestApp(t)
	h.app.setWorkspaceTab(sectionStash)
	if h.app.workspaceTab != sectionStash {
		t.Fatalf("a Git repository does not show the Stash page")
	}
	h.app.session = jjFakeSession{h.app.session}
	h.app.ensureVisibleSection()
	for _, section := range []int{sectionStash, sectionWorktrees, sectionSubmodules, sectionPullRequests} {
		if h.app.sectionVisible(section) {
			t.Errorf("%s is shown in a jj repository", workspaceSections[section])
		}
	}
	if h.app.workspaceTab == sectionStash {
		t.Errorf("the Stash page stays on screen in a jj repository")
	}
}

// A jj directory with no Git beside it is a jj repository this app cannot read.
func TestPlainFolderHasJJ(t *testing.T) {
	dir := t.TempDir()
	if plainFolderHasJJ(dir) {
		t.Fatal("an empty folder is not a jj repository")
	}
	if err := os.Mkdir(filepath.Join(dir, ".jj"), 0o700); err != nil {
		t.Fatal(err)
	}
	if !plainFolderHasJJ(dir) {
		t.Fatal("a folder with .jj is a jj repository")
	}
}

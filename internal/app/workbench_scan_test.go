package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	"github.com/egoist/mygo/ui"
)

func TestWorkbenchScanFolder(t *testing.T) {
	repo, _ := workbenchFixture(t)
	root := filepath.Dir(repo)
	for _, name := range []string{"omega", "beta"} {
		path := filepath.Join(root, "team", name)
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
		workbenchGit(t, path, "init", "-q", "-b", "main")
	}
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	redraw()
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("Scan folder")
	finishFrames(tt)
	if _, ok := tt.Find("Workbench header"); !ok {
		t.Fatal("scan replaced Workbench")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "workbench-scan-start", tt)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.scan != nil {
		t.Fatal("escape left scan open")
	}
	scan := func() {
		t.Helper()
		click("Scan folder")
		click("Folder path")
		tt.Type(root)
		tt.Frame()
		click("Scan")
		updated.pump(t, tt, "scan", func() bool { return w.scan != nil && w.scan.done })
		if len(w.scan.choices) != 2 || w.scan.existing != 1 || len(w.repos) != 1 {
			t.Fatalf("review: %+v", w.scan)
		}
	}
	scan()
	click("Cancel")
	if w.scan != nil || len(w.repos) != 1 {
		t.Fatal("cancel imported repositories")
	}
	scan()
	click("Select all")
	if w.scan.selected() != 0 {
		t.Fatal("select all failed")
	}
	click("beta")
	if w.scan.selected() != 1 {
		t.Fatal("single selection failed")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "workbench-scan", tt)
	}
	click("Add selected")
	if w.scan != nil || len(w.repos) != 2 || w.repos[1].Path != workbench.CleanPath(filepath.Join(root, "team", "beta")) {
		t.Fatalf("selected repository not imported: %+v", w.repos)
	}
	updated.pump(t, tt, "read imported repository", func() bool { return w.repos[1].Meta.At != 0 })
}

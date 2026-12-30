package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A repository something else is writing to refreshes over and over; an open
// context menu must outlast that.
func TestContextMenuOutlastsBackgroundRefresh(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"main.go": "package main\n"})
	h.rightClick(t, "Open main.go")
	if !h.app.menuShowing {
		t.Fatal("the open menu was not noticed")
	}
	if err := os.WriteFile(filepath.Join(root, "added.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.requestCodeFiles()
	h.refresh()
	if h.app.code.filesLoading || !h.app.codeFilesDeferred {
		t.Fatal("the file list was read under an open menu")
	}
	if !h.tester.HasText("Rename") {
		t.Fatal("the menu closed")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.menuShowing || h.app.codeFilesDeferred {
		t.Fatal("closing the menu did not run the refresh that waited")
	}
}

// The commits are listed first and their line counts come after, which makes
// the rows anew: a menu opened in between must outlast that.
func TestContextMenuOutlastsACommitRead(t *testing.T) {
	h, _ := workHarness(t)
	a := h.app
	h.waitFor(t, "the first read", func() bool { h.refresh(); return !a.graphFilter.loading })
	h.rightClick(t, "side 1")
	if !a.menuShowing {
		t.Fatal("the open menu was not noticed")
	}
	a.graphFilter.matches = a.graphFilter.matches[:4]
	a.readCommitQueries("", false, 0, sectionGraph)
	h.waitFor(t, "the read to wait", func() bool { h.refresh(); return len(a.menuWaits) > 0 })
	if !h.menuOffers("Highlight") || !a.graphFilter.loading {
		t.Fatal("the read closed the menu or went in under it")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.waitFor(t, "the commits", func() bool { h.refresh(); return !a.graphFilter.loading })
	if len(a.menuWaits) > 0 || len(a.graphFilter.matches) != 9 {
		t.Errorf("%d reads wait and %d commits are listed after the menu closed", len(a.menuWaits), len(a.graphFilter.matches))
	}
}

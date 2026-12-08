//go:build uiport

package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The Code sidebar shows whether the repository is indexed, and a click on an
// unindexed one starts the index.
func TestCodeSearchIndexButtonShowsStateAndBuilds(t *testing.T) {
	requireCodeSearchIndex(t)
	h := menuTestApp(t)
	h.app.snapshot.Root = t.TempDir()
	h.app.setWorkspaceTab(sectionCode)
	h.app.pathCache = t.TempDir()
	h.tester.SetSize(1100, 800)
	h.tester.Frame()
	if _, ok := h.tester.Find("Code search is not indexed"); !ok {
		t.Fatal("an unindexed repository does not say so")
	}
	h.app.code.searchIndex.status = codeSearchIndexReady
	h.app.code.searchIndex.documents = 12
	h.tester.Frame()
	if _, ok := h.tester.Find("Code search index is ready"); !ok {
		t.Fatal("an indexed repository does not say so")
	}
	h.app.code.searchIndex.status = codeSearchIndexUnavailable
	h.tester.Frame()
	if _, ok := h.tester.Find("Code search index is too large"); !ok {
		t.Fatal("a too-large repository does not say so")
	}

	// Clicking while there is no index asks to build one.
	h.app.code.searchIndex.status = codeSearchIndexMissing
	h.app.code.filesLoaded = false
	h.app.startCodeSearchIndex()
	if !h.app.code.filesLoading && !h.app.code.filesLoaded {
		t.Fatal("starting the index did not read the file list first")
	}
}

func TestTruncatedPlainFolderSkipsCodeSearchIndex(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.session = nil
	a.snapshot.Root = t.TempDir()
	a.pathCache = t.TempDir()
	previous := listPlainCodeFiles
	t.Cleanup(func() { listPlainCodeFiles = previous })
	listPlainCodeFiles = func(string) (plainFileList, error) {
		return plainFileList{Paths: []string{"first.txt"}, Truncated: true}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.code.searchIndex = codeSearchIndexState{status: codeSearchIndexChecking, busy: true, cancel: cancel}
	a.setWorkspaceTab(sectionCode)
	a.ensureCodeFiles()
	h.waitFor(t, "the truncated file list", func() bool { return a.code.filesLoaded })
	a.startCodeSearchIndex()
	a.invalidateCodeSearchIndex()
	h.tester.Frame()
	state := a.code.searchIndex
	if !a.code.filesTruncated || ctx.Err() == nil || state.busy || state.requested || state.rebuildScheduled || state.refreshScheduled {
		t.Fatalf("the truncated listing left indexing active: truncated=%v, state=%+v", a.code.filesTruncated, state)
	}
	if _, found := h.tester.Find("Building the code search index"); found {
		t.Fatal("the truncated listing still appears to be indexing")
	}
}

func TestCodeSearchIndexDoubleClickStopsAndRestarts(t *testing.T) {
	if !codeSearchIndexingSupported() {
		t.Skip("Zoekt is unavailable on this platform")
	}
	h := menuTestApp(t)
	a := h.app
	a.snapshot.Root = t.TempDir()
	a.pathCache = t.TempDir()
	if err := os.WriteFile(filepath.Join(a.snapshot.Root, "main.txt"), []byte("searchable content"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.code.replaceFiles([]string{"main.txt"})
	a.code.filesLoaded = true
	t.Cleanup(a.resetCodeSearchIndex)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.code.searchIndex = codeSearchIndexState{status: codeSearchIndexChecking, busy: true, cancel: cancel}
	a.setWorkspaceTab(sectionCode)
	h.tester.Frame()
	doubleClick := func(label string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		h.tester.Frame()
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		h.tester.Frame()
	}
	doubleClick("Building the code search index")
	if !a.code.searchIndexPaused || ctx.Err() == nil {
		t.Fatal("double-click did not stop the active index build")
	}
	a.resumeCodeSearchIndex()
	a.invalidateCodeSearchIndex()
	if state := a.code.searchIndex; state.busy || state.refreshScheduled || state.rebuildScheduled {
		t.Fatalf("background refresh restarted a paused index: %+v", state)
	}
	h.tester.Advance(time.Second)
	doubleClick("Code search indexing paused")
	if a.code.searchIndexPaused {
		t.Fatal("double-click did not resume indexing")
	}
	h.waitFor(t, "the restarted index", func() bool { return a.codeSearchIndexDirectory() != "" })
}

// Opening a repository does not read its files or start the search index: that
// waits until the user enters the Code page, so a codebase nobody searches is
// never indexed.
func TestOpeningARepositoryDoesNotStartTheSearchIndex(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.snapshot.Root = t.TempDir()
	a.code.filesLoaded, a.code.filesLoading = false, false
	a.code.searchIndexWanted = false
	h.tester.Frame()
	h.tester.Advance(3 * time.Second)
	if a.code.filesLoading || a.code.filesLoaded || a.code.searchIndex.busy || a.code.searchIndex.requested {
		t.Fatalf("a repository nobody searched was prepared for indexing: loading %v, loaded %v, index %+v",
			a.code.filesLoading, a.code.filesLoaded, a.code.searchIndex)
	}
}

// The Code page, a code search and the index button each mark the index wanted.
func TestEnteringCodeOrSearchingWantsTheSearchIndex(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.code.searchIndexWanted = false
	a.beginCodeSearch()
	if !a.code.searchIndexWanted {
		t.Fatal("searching code did not ask for the index")
	}
	a.code.searchIndexWanted = false
	a.startCodeSearchIndex()
	if !a.code.searchIndexWanted {
		t.Fatal("the index button did not ask for the index")
	}
	a.code.searchIndexWanted = false
	a.setWorkspaceTab(sectionCode)
	h.tester.Frame()
	if !a.code.searchIndexWanted {
		t.Fatal("entering the Code page did not ask for the index")
	}
}

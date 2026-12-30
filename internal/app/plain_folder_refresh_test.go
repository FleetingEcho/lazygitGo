package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

type plainFolderHarness struct {
	a       *app
	tt      *ui.Tester
	updated *updates
	root    string
}

func plainFolderApp(t *testing.T, files ...string) *plainFolderHarness {
	t.Helper()
	h := &plainFolderHarness{a: newApp(&recordedOpener{notRepository: true}), updated: newUpdates(), root: t.TempDir()}
	for _, name := range files {
		h.write(t, name, "first\n")
	}
	h.a.pathUserData = t.TempDir()
	h.a.gitAvailable = func() bool { return true }
	h.a.detectGit = func(context.Context) repository.GitInfo { return healthyGit }
	h.a.update = h.updated.update
	h.a.repositoryWatchActive = func() bool { return true }
	h.tt = ui.NewTester(h.a.view, 1280, 800)
	t.Cleanup(h.tt.Close)
	t.Cleanup(h.a.stopRepositoryWatch)
	h.tt.Frame()
	h.a.path = h.root
	h.a.beginOpenWithPolicy(openAllowPlainEditor)
	h.wait(t, "the list", func() bool { return h.a.editorOnlyWorkspace() && h.a.code.filesLoaded })
	return h
}

func (h *plainFolderHarness) write(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join(h.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (h *plainFolderHarness) wait(t *testing.T, what string, ready func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		h.updated.flushPending()
		redraw()
		h.tt.Frame()
		if ready() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no sign of %s: %q", what, h.a.code.files)
		}
	}
}

// look has the refresh timer come round, and waits for what it reads.
func (h *plainFolderHarness) look(t *testing.T) {
	t.Helper()
	h.a.plainFolder.took = 0
	h.a.requestAmbientRefresh()
	h.wait(t, "the end of the read", func() bool { return !h.a.plainFolder.busy })
}

// What another program makes or removes shows without a refresh by hand.
func TestPlainFolderShowsWhatOthersChange(t *testing.T) {
	h := plainFolderApp(t, "notes.md")
	h.wait(t, "the watch", func() bool { return h.a.cancelRepositoryWatch != nil })
	h.write(t, "made/by-agent.md", "new\n")
	h.wait(t, "the new file", func() bool { return slices.Contains(h.a.code.files, "made/by-agent.md") })
	h.wait(t, "its folder in the tree", func() bool { return h.tt.HasText("made") })
	if err := os.Remove(filepath.Join(h.root, "notes.md")); err != nil {
		t.Fatal(err)
	}
	h.wait(t, "the file to go", func() bool { return !slices.Contains(h.a.code.files, "notes.md") })
}

// Where nothing can watch the folder, the timer finds the changes.
func TestPlainFolderIsLookedAtWithoutAWatch(t *testing.T) {
	h := plainFolderApp(t, "notes.md")
	h.a.repositoryWatchRetryAt = time.Now().Add(time.Hour)
	h.a.stopRepositoryWatch()
	h.look(t)
	version := h.a.code.filesVersion
	h.look(t)
	if h.a.code.filesVersion != version {
		t.Error("a look that finds nothing new makes the list anew")
	}
	h.write(t, "later.md", "new\n")
	h.look(t)
	if !slices.Contains(h.a.code.files, "later.md") {
		t.Errorf("the timer missed the new file: %q", h.a.code.files)
	}
	// Not under an open menu, but as soon as that closes.
	h.a.menuShowing = true
	h.write(t, "menu.md", "new\n")
	h.a.requestQuietRefresh()
	if h.a.plainFolder.busy {
		t.Error("read under an open menu")
	}
	h.a.menuShowing = false
	h.a.menuClosed()
	h.wait(t, "the file made under the menu", func() bool { return slices.Contains(h.a.code.files, "menu.md") })
}

// An open file follows the disk, unless it has edits of the user's own.
func TestPlainFolderOpenFilesFollowTheDisk(t *testing.T) {
	h := plainFolderApp(t, "clean.txt", "edited.txt")
	open := func(name string) *codeDocument {
		h.a.openBuiltInEditor(filepath.Join(h.root, name), 1)
		h.wait(t, name, func() bool { d := h.a.code.documents[name]; return d != nil && d.loaded && d.localStampKnown })
		return h.a.code.documents[name]
	}
	clean, edited := open("clean.txt"), open("edited.txt")
	h.look(t)
	edited.state.Insert("mine ")
	mine := edited.state.Buffer.String()
	if !codeDocumentModified(edited) {
		t.Fatal("the edit does not count as one")
	}
	h.write(t, "clean.txt", "second, by an agent\n")
	h.write(t, "edited.txt", "second, by an agent\n")
	h.wait(t, "the new text", func() bool { return clean.state.Buffer.String() == "second, by an agent\n" })
	if got := edited.state.Buffer.String(); got != mine {
		t.Errorf("the user's edit was replaced by %q", got)
	}
}

// A folder too big to list whole is looked at where its tree is open.
func TestHugePlainFolderFollowsItsOpenFolders(t *testing.T) {
	old := listPlainCodeFiles
	t.Cleanup(func() { listPlainCodeFiles = old })
	listPlainCodeFiles = func(root string) (plainFileList, error) { return scanPlainCodeFolder(root, 3) }
	h := plainFolderApp(t, "a.txt", "b.txt", "sub/c.txt", "sub/d.txt", "sub/e.txt")
	if !h.a.code.lazy || !h.a.code.filesTruncated || h.a.cancelRepositoryWatch != nil {
		t.Fatalf("lazy %v, cut short %v, watched %v", h.a.code.lazy, h.a.code.filesTruncated, h.a.cancelRepositoryWatch != nil)
	}
	h.a.fileTreeCollapsed[fileTreeCollapseKey(codeFileTreeScope, "sub")] = false
	h.a.syncCodeTree()
	h.look(t)
	h.write(t, "sub/new.txt", "new\n")
	h.write(t, "top.txt", "new\n")
	h.look(t)
	if !slices.Contains(h.a.code.ignoredFiles, "sub/new.txt") || !slices.Contains(h.a.code.topFiles, "top.txt") || !h.a.code.filesTruncated {
		t.Errorf("top %q, opened %q", h.a.code.topFiles, h.a.code.ignoredFiles)
	}
}

func BenchmarkPlainFolderRead(b *testing.B) {
	root := b.TempDir()
	for i := range 20000 {
		dir := filepath.Join(root, fmt.Sprintf("d%03d", i/50))
		if i%50 == 0 {
			_ = os.Mkdir(dir, 0o755)
		}
		_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d.txt", i)), nil, 0o644)
	}
	for b.Loop() {
		if read, err := readPlainFolder(b.Context(), root, nil, false, nil); err != nil || len(read.paths) != 20000 {
			b.Fatal(len(read.paths), err)
		}
	}
}

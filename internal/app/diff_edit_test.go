package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// editableSession shows real files of a temporary folder as changed, with the
// index holding what index says.
type editableSession struct {
	fakeSession
	index map[string]string
}

func (e editableSession) IndexText(_ context.Context, path string) (string, error) {
	return e.index[path], nil
}

func (e editableSession) Diff(_ context.Context, file repository.File, _ repository.DiffOptions) (repository.Diff, error) {
	patch := "diff --git a/" + file.Path + " b/" + file.Path + "\n--- a/" + file.Path + "\n+++ b/" + file.Path +
		"\n@@ -1,3 +1,3 @@\n one\n-two\n+TWO\n three\n"
	return repository.Diff{Kind: "Unstaged", Patch: patch, Whole: patch}, nil
}

const (
	editedBefore = "one\ntwo\nthree\n"
	editedAfter  = "one\nTWO\nthree\n"
)

type diffEditFixture struct {
	*harness
	calls *callRecorder
	root  string
}

func newDiffEditFixture(t *testing.T, files ...repository.File) diffEditFixture {
	t.Helper()
	if len(files) == 0 {
		files = []repository.File{
			{Path: "notes.txt", Status: " M", Tracked: true, Unstaged: true},
			{Path: "other.txt", Status: " M", Tracked: true, Unstaged: true},
		}
	}
	root := t.TempDir()
	index := map[string]string{}
	for _, file := range files {
		if !file.Deleted {
			if err := os.WriteFile(filepath.Join(root, file.Path), []byte(editedAfter), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		index[file.Path] = editedBefore
	}
	h, calls := changesTestApp(t, files)
	session := h.app.session.(fakeSession)
	session.snapshot.Root = root
	h.app.snapshot.Root = root
	h.app.session = editableSession{session, index}
	h.app.resetFileDiff()
	h.refresh()
	h.app.beginDiff()
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.refresh()
	return diffEditFixture{h, calls, root}
}

// edit opens the chosen file for editing through the pencil button.
func (f diffEditFixture) edit(t *testing.T) {
	t.Helper()
	if err := f.tester.Click("Edit in diff"); err != nil {
		t.Fatalf("no button to edit in the diff: %v: %q", err, f.texts())
	}
	f.waitFor(t, "the editable diff", func() bool { f.tester.Frame(); return f.app.diffEdit.diff != nil })
	f.refresh()
}

// replace types over the whole of the open file.
func (f diffEditFixture) replace(text string) {
	buffer := f.app.diffEdit.diff.New
	buffer.Edit(markdownBufferEdit(buffer.String(), text))
	f.refresh()
}

func (f diffEditFixture) disk(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (f diffEditFixture) staged() []string {
	var staged []string
	for _, call := range f.calls.all() {
		if strings.HasPrefix(call, "stage") || strings.HasPrefix(call, "discard") || strings.HasPrefix(call, "unstage") {
			staged = append(staged, call)
		}
	}
	return staged
}

// Typing changes nothing on disk until saved, and the tab shows a dot meanwhile.
func TestDiffEditSavesOnlyWhenAsked(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	if f.app.unsavedFile("notes.txt") || slices.Contains(f.texts(), "Unsaved changes") {
		t.Fatal("opening the editor already marked the file unsaved")
	}
	f.replace("one\nTWO!\nthree\n")
	if !f.app.unsavedFile("notes.txt") || !slices.Contains(f.texts(), "Unsaved changes") {
		t.Fatalf("no dot for unsaved text: %q", f.texts())
	}
	if got := f.disk(t, "notes.txt"); got != editedAfter {
		t.Fatalf("typing wrote the file: %q", got)
	}
	if !slices.Contains(f.app.dirtyCodePaths(), "notes.txt") {
		t.Fatal("quitting would not ask about the unsaved text")
	}
	f.tester.Key(ui.Cmd, ui.KeyS)
	f.refresh()
	if got := f.disk(t, "notes.txt"); got != "one\nTWO!\nthree\n" {
		t.Fatalf("Cmd+S wrote %q", got)
	}
	if f.app.unsavedFile("notes.txt") || slices.Contains(f.texts(), "Unsaved changes") {
		t.Fatal("the dot stayed after saving")
	}
	if _, editing := f.app.diffEditing(); !editing {
		t.Fatal("saving left the editor")
	}
}

// Letters typed into the diff are text, not the Changes page's shortcuts for
// staging, discarding or committing.
func TestDiffEditKeysAreText(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.app.diffEdit.diff.Focus()
	f.refresh()
	f.tester.Type("adsc")
	f.tester.Key(0, ui.KeySpace)
	f.refresh()
	if !f.app.unsavedFile("notes.txt") {
		t.Fatal("typing did not reach the file")
	}
	if calls := f.staged(); len(calls) > 0 || f.app.confirm != nil {
		t.Fatalf("typing ran Git actions: %q, confirm %v", calls, f.app.confirm)
	}
}

// Done asks about unsaved text: Cancel keeps editing, Don't Save reverts and
// Save writes.
func TestDiffEditDoneAsksAboutUnsavedText(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	f.app.finishDiffEdit("notes.txt")
	f.refresh()
	if f.app.confirm == nil {
		t.Fatal("Done did not ask")
	}
	f.app.cancelConfirm()
	f.refresh()
	if _, editing := f.app.diffEditing(); !editing || !f.app.unsavedFile("notes.txt") {
		t.Fatal("Cancel lost the editor or the text")
	}

	f.app.finishDiffEdit("notes.txt")
	f.app.confirm.alternative()
	f.app.confirm = nil
	f.waitFor(t, "the file read again", func() bool {
		f.tester.Frame()
		return !f.app.unsavedFile("notes.txt")
	})
	if _, editing := f.app.diffEditing(); editing || f.disk(t, "notes.txt") != editedAfter {
		t.Fatalf("Don't Save wrote %q or stayed editing %v", f.disk(t, "notes.txt"), editing)
	}

	f.waitFor(t, "the diff again", func() bool { f.tester.Frame(); return f.app.diffState != nil })
	f.refresh()
	f.edit(t)
	f.replace("kept\n")
	f.app.finishDiffEdit("notes.txt")
	f.app.acceptConfirm()
	f.refresh()
	if _, editing := f.app.diffEditing(); editing || f.disk(t, "notes.txt") != "kept\n" {
		t.Fatalf("Save wrote %q, still editing %v", f.disk(t, "notes.txt"), editing)
	}
}

// Looking at another file keeps the typed text, and its tab, for later; closing
// the tab asks first.
func TestDiffEditSurvivesSwitchingFiles(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	src, ok := f.app.diffFileSource()
	if !ok {
		t.Fatal("no file list")
	}
	src.choose(src.indexOf("other.txt", false))
	f.refresh()
	if path, editing := f.app.diffEditing(); editing {
		t.Fatalf("the other file opened as edited: %q", path)
	}
	if f.app.diffTabs.index("notes.txt") < 0 || !slices.Contains(f.texts(), "Unsaved changes") {
		t.Fatalf("the unsaved file lost its tab or its dot: %+v", f.app.diffTabs.tabs)
	}
	src, _ = f.app.diffFileSource()
	f.app.closeDiffTab(src, "one", "notes.txt", false)
	f.refresh()
	if f.app.confirm == nil || f.app.diffTabs.index("notes.txt") < 0 {
		t.Fatal("closing the tab did not ask first")
	}
	f.app.cancelConfirm()
	src.choose(src.indexOf("notes.txt", false))
	f.waitFor(t, "the editor again", func() bool { f.tester.Frame(); return f.app.diffEditViewer("notes.txt") != nil })
	if got := f.app.diffEdit.diff.New.String(); got != "mine\n" {
		t.Fatalf("came back to %q", got)
	}
}

// Undoing a change, adding another and emptying the file all stay editable.
func TestDiffEditFollowsTheChanges(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	diff := f.app.diffEdit.diff
	count := func() int {
		diff.Refresh()
		f.refresh()
		return len(diff.Hunks())
	}
	if got := count(); got != 1 {
		t.Fatalf("%d changes to start with", got)
	}
	for _, c := range []struct {
		name, text string
		changes    int
	}{
		{"the change typed away", editedBefore, 0},
		{"a second change added", "ONE\ntwo\nthree\nfour\n", 2},
		{"everything deleted", "", 1},
		{"no final newline", "one\ntwo\nthree", 1},
	} {
		f.replace(c.text)
		if got := count(); got != c.changes {
			t.Errorf("%s: %d changes, want %d", c.name, got, c.changes)
		}
		f.app.saveDiffEdit()
		if got := f.disk(t, "notes.txt"); got != c.text {
			t.Errorf("%s: saved %q, want %q", c.name, got, c.text)
		}
		if _, editing := f.app.diffEditing(); !editing {
			t.Errorf("%s: saving left the editor", c.name)
		}
	}
}

// Saving after another program rewrote the file asks instead of overwriting it.
func TestDiffEditDoesNotOverwriteAChangeOnDisk(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	if err := os.WriteFile(filepath.Join(f.root, "notes.txt"), []byte("the agent's\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.saveDiffEdit()
	f.refresh()
	if f.app.confirm == nil || f.disk(t, "notes.txt") != "the agent's\n" {
		t.Fatalf("overwrote the file: %q", f.disk(t, "notes.txt"))
	}
	if !f.app.unsavedFile("notes.txt") {
		t.Fatal("the typed text was dropped")
	}
}

// Git stages what is on disk, so staging unsaved text asks first.
func TestDiffEditStagingAsksToSave(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	file := f.app.snapshot.Files[0]
	for name, stage := range map[string]func(){
		"one file": func() { f.app.beginStageFile(file, true) },
		"all":      f.app.stageAllShown,
		"selected": func() { f.app.beginBatchStage([]repository.File{file}, true) },
	} {
		stage()
		if f.app.confirm == nil || len(f.staged()) > 0 {
			t.Fatalf("staging %s did not ask first: %q", name, f.staged())
		}
		f.app.cancelConfirm()
	}
	f.app.beginStageFile(file, true)
	f.app.acceptConfirm()
	f.waitFor(t, "the stage", func() bool { return slices.Contains(f.calls.all(), "stage:notes.txt") })
	if got := f.disk(t, "notes.txt"); got != "mine\n" {
		t.Fatalf("staged without saving: %q", got)
	}
}

// Discarding a file warns that unsaved text goes too.
func TestDiffEditDiscardWarnsAboutUnsavedText(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	f.app.confirmDiscardFile(f.app.snapshot.Files[0])
	if f.app.confirm == nil || !strings.Contains(f.app.confirm.detail, "unsaved edits") {
		t.Fatalf("no warning: %+v", f.app.confirm)
	}
}

// Only working-tree text is edited: not the staged side, a deleted file or a
// conflict.
func TestDiffEditIsOfferedOnlyForWorkingTreeText(t *testing.T) {
	for name, file := range map[string]repository.File{
		"staged":   {Path: "a.txt", Status: "M ", Tracked: true, Staged: true},
		"deleted":  {Path: "a.txt", Status: " D", Tracked: true, Unstaged: true, Deleted: true},
		"conflict": {Path: "a.txt", Status: "UU", Tracked: true, Unstaged: true, HasMergeConflicts: true},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := changesTestApp(t, []repository.File{file})
			h.app.session = editableSession{h.app.session.(fakeSession), nil}
			h.refresh()
			if h.hasNamed("Edit in diff") {
				t.Fatalf("offered to edit a %s file", name)
			}
		})
	}
}

// Other pages show the same files but never edit them.
func TestDiffEditStaysOnTheChangesPage(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	f.app.workspaceTab = sectionHistory
	f.refresh()
	if _, editing := f.app.diffEditing(); editing || f.hasNamed("Edit in diff") {
		t.Fatal("History offers editing")
	}
}

package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// answerSaveDialog makes the Save dialog answer with *path, "" for Cancel.
func answerSaveDialog(t *testing.T, path *string) *[]string {
	t.Helper()
	offered := &[]string{}
	original := chooseSavePath
	t.Cleanup(func() { chooseSavePath = original })
	chooseSavePath = func(options mygo.SaveDialogOptions) (string, error) {
		*offered = append(*offered, filepath.Base(options.DefaultPath))
		return *path, nil
	}
	return offered
}

func newScratchTestApp(t *testing.T) (*harness, map[string]string) {
	t.Helper()
	written := stubCodeWorkspace(t, map[string]string{"note.txt": "original\n"})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 1)
	return h, written
}

func TestEditorDoubleClickOpensUntitledFiles(t *testing.T) {
	h, written := newScratchTestApp(t)

	// With nothing open, the empty editor takes the double click.
	doubleClickAt(t, h.tester, "Empty editor")
	h.refresh()
	first := h.app.activeCodeDocument()
	if first == nil || codePathLabel(first.path) != "Untitled-1" {
		t.Fatalf("after a double click on the empty editor: %+v", h.app.code.tabs)
	}
	// Then the room beside the tabs does.
	doubleClickAt(t, h.tester, "Empty tab bar")
	h.refresh()
	second := h.app.activeCodeDocument()
	if codePathLabel(second.path) != "Untitled-2" || len(h.app.code.tabs) != 2 || h.app.code.preview != "" {
		t.Fatalf("second new file: tabs %q preview %q", h.app.code.tabs, h.app.code.preview)
	}
	if codeDocumentModified(second) {
		t.Fatal("an empty new file counts as unsaved")
	}
	second.state.Insert("x")
	if !codeDocumentModified(second) {
		t.Fatal("a new file with text counts as saved")
	}
	h.tester.Key(ui.Cmd, ui.KeyN)
	h.refresh()
	if got := codePathLabel(h.app.activeCodeDocument().path); got != "Untitled-3" {
		t.Fatalf("after %s+N the file in front is %q", cmdShortcutChord(), got)
	}
	if len(written) != 0 {
		t.Fatalf("wrote %v with no save", written)
	}
}

func TestEditorSavesUntitledFileWhereTheDialogSays(t *testing.T) {
	h, written := newScratchTestApp(t)
	chosen := ""
	offered := answerSaveDialog(t, &chosen)
	h.app.newUntitledCodeFile()
	h.refresh()
	document := h.app.activeCodeDocument()
	document.state.Insert(`{"a": 1}`)

	if err := h.tester.Click("Select Language Mode"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.app.code.languagePicker.query = "json"
	h.refresh()
	if err := h.tester.Click("Language JSON"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if language := document.state.Buffer.Language(); language == nil || language.Name != "JSON" {
		t.Fatalf("chosen language: %+v", language)
	}

	// Cancelling the dialog leaves the tab as it was.
	h.app.saveCodeDocument(document)
	h.waitFor(t, "the cancelled dialog", func() bool { return !document.saving })
	if len(written) != 0 || !isUntitledCodePath(document.path) || !codeDocumentModified(document) {
		t.Fatalf("after Cancel: path %q written %v", document.path, written)
	}
	if len(*offered) != 1 || (*offered)[0] != "Untitled-1.json" {
		t.Fatalf("offered names %q", *offered)
	}

	chosen = "/work/project/data.json"
	h.tester.Key(ui.Cmd, ui.KeyS)
	h.waitFor(t, "the save", func() bool { return document.path == "data.json" })
	h.refresh()
	if written["data.json"] != `{"a": 1}` || codeDocumentModified(document) {
		t.Fatalf("saved: %v", written)
	}
	if h.app.code.active != "data.json" || h.app.code.documents["data.json"] != document || len(h.app.code.tabs) != 1 {
		t.Fatalf("tab after the save: %q", h.app.code.tabs)
	}
}

func TestEditorSavesUntitledFileOutsideTheWorkspace(t *testing.T) {
	h, written := newScratchTestApp(t)
	outside := filepath.Join(t.TempDir(), "outside.txt")
	answerSaveDialog(t, &outside)
	h.app.newUntitledCodeFile()
	h.refresh()
	document := h.app.activeCodeDocument()
	document.state.Insert("one\n")
	h.app.saveCodeDocument(document)
	h.waitFor(t, "the save", func() bool { return isExternalCodePath(document.path) })
	h.refresh()
	if written[filepath.ToSlash(outside)] != "one\n" || document.diskPath != outside {
		t.Fatalf("saved: %v", written)
	}
	// Later saves go to the same file, with no dialog and nothing in the workspace.
	writeWorkingFileChecked = func(name string, data []byte, _ localFileStamp, _ bool) error {
		return os.WriteFile(name, data, 0o600)
	}
	document.state.Insert("two\n")
	h.app.saveCodeDocument(document)
	if content, err := os.ReadFile(outside); err != nil || string(content) != "one\ntwo\n" {
		t.Fatalf("second save: %q %v", content, err)
	}
	if codeDocumentModified(document) || len(written) != 1 {
		t.Fatalf("second save wrote %v", written)
	}
}

func TestEditorAsksBeforeClosingAnUntitledFileWithText(t *testing.T) {
	for _, choice := range []string{"Cancel", "Don't Save", "Save", "Save then cancel the dialog"} {
		t.Run(choice, func(t *testing.T) {
			h, written := newScratchTestApp(t)
			chosen := "/work/project/kept.txt"
			if choice == "Save then cancel the dialog" {
				chosen = ""
			}
			answerSaveDialog(t, &chosen)
			h.app.newUntitledCodeFile()
			h.refresh()
			document := h.app.activeCodeDocument()
			document.state.Insert("draft")
			h.app.closeCodeFile(document.path)
			h.refresh()
			if h.app.confirm == nil {
				t.Fatal("closing did not ask")
			}
			button := choice
			if choice == "Save then cancel the dialog" {
				button = "Save"
			}
			if err := h.tester.Click(button); err != nil {
				t.Fatal(err)
			}
			h.refresh()
			if button == "Save" {
				h.waitFor(t, "the dialog", func() bool { return !document.saving })
			}
			open := len(h.app.code.tabs) == 1
			if want := choice == "Cancel" || choice == "Save then cancel the dialog"; open != want {
				t.Fatalf("tabs %q", h.app.code.tabs)
			}
			if want := choice == "Save"; (written["kept.txt"] == "draft") != want || len(written) > 1 {
				t.Fatalf("written %v", written)
			}
		})
	}
}

func TestUntitledFilesAreRecovered(t *testing.T) {
	h, _ := newScratchTestApp(t)
	h.app.restoreUntitledCodeFile(codeRecoveryEntry{Path: untitledCodePrefix + "Untitled-3", Content: []byte("kept"), Language: "Go"})
	h.refresh()
	document := h.app.activeCodeDocument()
	if document == nil || document.state.Buffer.String() != "kept" || !codeRecoverable(document) {
		t.Fatalf("restored: %+v", h.app.code.tabs)
	}
	if language := document.state.Buffer.Language(); language == nil || language.Name != "Go" {
		t.Fatalf("restored language: %+v", language)
	}
}

func TestUntitledFileStaysSavedAfterAStoppedClose(t *testing.T) {
	h, _ := newScratchTestApp(t)
	h.app.newUntitledCodeFile()
	document := h.app.activeCodeDocument()
	document.state.Insert("draft")
	document.state.Buffer.MarkSaved()
	document.saved = true
	if codeDocumentModified(document) {
		t.Fatal("a written file counts as unsaved")
	}
	document.state.Insert("more")
	if !codeDocumentModified(document) {
		t.Fatal("typing after the save is not unsaved")
	}
}

func TestEditorLanguageModeByKeyboard(t *testing.T) {
	h, written := newScratchTestApp(t)
	h.app.openPinnedCodeFile("note.txt", 0)
	document := waitForCodeDocument(t, h, "note.txt")
	for _, step := range []struct{ query, want string }{{"yaml", "YAML"}, {"auto", ""}} {
		if err := h.tester.Click("Select Language Mode"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		h.tester.Type(step.query)
		h.refresh()
		h.tester.Key(0, ui.KeyEnter)
		h.refresh()
		got := ""
		if language := document.state.Buffer.Language(); language != nil {
			got = language.Name
		}
		if h.app.code.languagePicker.open || got != step.want {
			t.Fatalf("after choosing %q: language %q, picker open %v", step.query, got, h.app.code.languagePicker.open)
		}
	}
	if codeDocumentModified(document) || len(written) != 0 {
		t.Fatal("choosing a language changed the file")
	}
}

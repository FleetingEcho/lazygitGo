//go:build uiport

package app

import "testing"

func TestChangeSelectionActsOnlyOnCheckedFiles(t *testing.T) {
	h, calls := changesTestApp(t, sectionedFiles())
	a := h.app
	a.changeSelectionMode = true
	a.changeSelection = map[string]bool{"work.txt": true, "untracked.txt": true, "gone.txt": true}
	files := a.selectedChangeFiles()
	if len(files) != 2 || files[0].Path != "work.txt" || files[1].Path != "untracked.txt" {
		t.Fatalf("selected = %+v", files)
	}
	a.beginBatchStage(files, true)
	h.waitFor(t, "batch stage", func() bool { return calls.has("stage-files:work.txt,untracked.txt") && !a.actionBusy })
	if a.changeSelectionMode || a.changeSelection != nil {
		t.Fatal("a finished batch action must leave the mode")
	}
	a.changeSelectionMode = true
	a.changeSelection = map[string]bool{"work.txt": true, "untracked.txt": true}
	a.beginBatchIgnore(a.selectedChangeFiles(), false)
	h.waitFor(t, "batch ignore", func() bool { return calls.has("ignore:untracked.txt") && !a.actionBusy })
	if calls.has("ignore:work.txt") {
		t.Fatal("a tracked file must not be added to .gitignore")
	}
}

func TestChangeSelectionIsOffUntilTurnedOn(t *testing.T) {
	h, _ := changesTestApp(t, sectionedFiles())
	h.app.changeSelection = map[string]bool{"work.txt": true}
	if got := h.app.selectedChangeFiles(); got != nil {
		t.Fatalf("a selection outside the mode must not count: %+v", got)
	}
}

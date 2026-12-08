package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/legacy/ui"
)

func TestChangeMarksCoverEveryParentFolder(t *testing.T) {
	a := &app{}
	theme := ui.LightTheme()
	a.snapshot.Files = []repository.File{
		{Path: "a/b/c.go", Status: " M"},
		{Path: "x/clash.go", Status: "UU", HasMergeConflicts: true},
		{Path: "top.go", Status: " M"},
	}
	marks := a.codeChangeMarks()
	for folder, want := range map[string]ui.Color{"a": theme.Warning, "a/b": theme.Warning, "x": theme.Danger} {
		if got, changed := marks.folderColor(theme, folder); !changed || got != want {
			t.Errorf("folder %q = %v %v, want %v", folder, got, changed, want)
		}
	}
	if _, changed := marks.folderColor(theme, "other"); changed {
		t.Error("an untouched folder is highlighted")
	}

	// A reloaded status replaces the marks.
	a.snapshot.Files = []repository.File{{Path: "other/new.go", Status: "??", Added: true}}
	marks = a.codeChangeMarks()
	if _, changed := marks.folderColor(theme, "a"); changed {
		t.Error("a folder keeps its highlight after the status is reloaded")
	}
	if _, changed := marks.folderColor(theme, "other"); !changed {
		t.Error("the reloaded change is not marked")
	}
	a.snapshot.Files = nil
	if marks = a.codeChangeMarks(); len(marks.files) != 0 || len(marks.folders) != 0 {
		t.Error("a clean tree keeps marks")
	}
}

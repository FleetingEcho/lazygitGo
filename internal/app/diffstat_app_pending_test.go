//go:build uiport

// Tests of diffstat_app_test.go that wait for views not ported yet.

package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"testing"
)

func TestFileInfoCountsAreGreenAndRed(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{
		{Path: "new.c", Status: "??", Unstaged: true, LinesAdded: 154},
	})
	if h.tester.HasText("+154 −0") {
		t.Fatal("the file info still draws its counts as one muted text element")
	}
	if !h.tester.HasText("Open file in editor") {
		t.Fatalf("the selected file's details did not render: %q", h.texts())
	}
	theme := themeForSettings(h.app.settings, true)
	if !rectHasColor(h.tester, "Diff statistics for new.c: 154 additions, 0 deletions", theme.Success) {
		t.Error("the file-info additions are not drawn in the theme's success color")
	}
	if !rectHasColor(h.tester, "Diff statistics for new.c: 154 additions, 0 deletions", theme.Danger) {
		t.Error("the file-info deletions are not drawn in the theme's danger color")
	}
}

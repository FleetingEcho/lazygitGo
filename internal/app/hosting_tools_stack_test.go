package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A tool's path dialog opens over the hosting settings, and closing it leaves
// them there.
func TestToolPathDialogsStackOverHostingSettings(t *testing.T) {
	h := menuTestApp(t)
	h.app.openHostingAccess()
	h.app.hostingAccess.toolsOpen = true
	h.refresh()
	for _, one := range []struct {
		row  string
		open *bool
	}{
		{"Set gh/glab path", &h.app.hostingToolPaths.open},
		{"Set git-lfs path", &h.app.gitLFSPathDialog.open},
		{"Set jj path", &h.app.jjPathDialog.open},
	} {
		if err := h.tester.Click(one.row); err != nil {
			t.Fatal(one.row, err)
		}
		h.refresh()
		h.refresh()
		if !*one.open || !h.tester.HasText("Git hosting settings") && !h.tester.HasText("Command-line tools") {
			t.Fatalf("%s: open=%v %q", one.row, *one.open, h.texts())
		}
		issueShot(t, h, "stack-"+one.row[4:6])
		h.tester.Key(0, ui.KeyEscape)
		h.refresh()
		if *one.open || !h.app.hostingAccess.open {
			t.Fatalf("Escape after %s: dialog=%v settings=%v", one.row, *one.open, h.app.hostingAccess.open)
		}
	}
}

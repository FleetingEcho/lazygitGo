package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// Double-clicking the repository path in the status bar copies it, in place,
// so the path can go to a terminal without a menu.
func TestDoubleClickingTheRepositoryPathCopiesIt(t *testing.T) {
	h := menuTestApp(t)

	path, ok := h.tester.Find("/work/project")
	if !ok {
		t.Fatalf("the status bar shows no repository path: %q", h.texts())
	}
	h.tester.ClickAt(ui.Point{X: path.X + 4, Y: path.Y + path.H/2})
	h.tester.ClickAt(ui.Point{X: path.X + 4, Y: path.Y + path.H/2})
	h.refresh()

	if got := h.tester.Clipboard(); got != "/work/project" {
		t.Fatalf("the double click copied %q", got)
	}
	if _, ok := h.tester.Find("Copied"); !ok {
		t.Fatalf("the bar does not say the path was copied: %q", h.texts())
	}

	// The copy is a moment, not a mode: after half a second the path is back.
	if pathCopiedFor != 500*time.Millisecond {
		t.Fatalf("copied confirmation duration = %v, want 500ms", pathCopiedFor)
	}
	h.tester.Advance(pathCopiedFor)
	h.refresh()
	if _, ok := h.tester.Find("Copied"); ok {
		t.Fatalf("the bar still says \"Copied\" after %v", pathCopiedFor)
	}
	if _, ok := h.tester.Find("/work/project"); !ok {
		t.Fatalf("the path did not come back: %q", h.texts())
	}
}

// A single click on the path copies it too: the path is one piece of text,
// so a click and a double click are the same act.
func TestClickingTheRepositoryPathCopiesIt(t *testing.T) {
	h := menuTestApp(t)

	path, ok := h.tester.Find("/work/project")
	if !ok {
		t.Fatalf("the status bar shows no repository path: %q", h.texts())
	}
	h.tester.ClickAt(ui.Point{X: path.X + 4, Y: path.Y + path.H/2})
	h.refresh()

	if got := h.tester.Clipboard(); got != "/work/project" {
		t.Fatalf("the click copied %q", got)
	}
	if _, ok := h.tester.Find("Copied"); !ok {
		t.Fatalf("the bar does not say the path was copied: %q", h.texts())
	}
}

// A path up to five folders deep shows in full, a deeper one only its last two.
func TestOnlyADeepRepositoryPathIsShortened(t *testing.T) {
	for path, want := range map[string]string{
		"/work/project":                       "/work/project",
		"/private/tmp/linux":                  "/private/tmp/linux",
		"/Users/someone/work/code/project":    "/Users/someone/work/code/project",
		"/Users/someone/work/code/go/project": ".../go/project",
		`C:\Users\someone\work\code\go\app`:   `...\go\app`,
	} {
		if got := shortPath(path); got != want {
			t.Errorf("shortPath(%q) = %q, want %q", path, got, want)
		}
	}
}

// Resting the pointer on the badge shows the whole path. The toolkit shows no
// tip for an element without a description, which is easy to leave out.
func TestHoveringTheRepositoryPathShowsAllOfIt(t *testing.T) {
	h := menuTestApp(t)
	const full = "/private/tmp/scratchpad/clones/tmp/linux"
	h.app.snapshot.Root = full
	redraw()
	for range 4 {
		h.refresh()
	}
	badge, ok := h.tester.Find(".../tmp/linux")
	if !ok {
		t.Fatalf("no path badge: %q", h.texts())
	}
	h.tester.MoveTo(ui.Point{X: badge.X + 4, Y: badge.Y + badge.H/2})
	h.refresh()
	h.tester.Advance(2 * time.Second)
	for range 3 {
		h.refresh()
	}
	if !h.tester.HasText(full) {
		t.Fatalf("hovering the badge shows no full path: %q", h.texts())
	}
}

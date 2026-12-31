package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A comment can be written in a large dialog, as text or as source. The draft is
// one: closing the dialog keeps it, and posting from there closes it.
func TestCommentIsWrittenInALargeDialog(t *testing.T) {
	h, session := openIssuesHarness(t)
	click := func(label string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		h.refresh()
	}
	open := func() bool {
		_, found := h.tester.AccessByRole(ui.RoleDialog, "Add comment")
		return found
	}
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	issueShot(t, h, "large-writing-inline")
	click("Open in a larger editor")
	if !open() {
		t.Fatalf("no dialog: %q", h.texts())
	}
	h.tester.Type("Written large")
	h.refresh()
	issueShot(t, h, "large-writing")
	if h.app.issues.comment != "Written large" {
		t.Fatalf("the draft is %q", h.app.issues.comment)
	}
	click("Markdown")
	issueShot(t, h, "large-writing-source")
	if !open() {
		t.Fatal("choosing the source closed the dialog")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if open() {
		t.Fatal("Escape in the source did not close the dialog")
	}
	click("Open in a larger editor")
	click("Rich text")

	// The first Escape is the editor's, here to close its menu.
	h.tester.Key(0, ui.KeyEnd)
	h.tester.Type(" /")
	h.refresh()
	issueShot(t, h, "large-writing-menu")
	h.refresh()
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if !open() {
		t.Fatal("closing the menu of blocks closed the dialog")
	}
	h.tester.Key(0, ui.KeyBackspace)
	h.tester.Key(0, ui.KeyBackspace)
	h.tester.Key(0, ui.KeyEscape)
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if open() || h.app.issues.comment != "Written large" {
		t.Fatalf("after Escape: open %v, draft %q", open(), h.app.issues.comment)
	}
	issueShot(t, h, "large-writing-closed")
	h.refresh()
	h.tester.Type("r")
	h.refresh()
	if got := h.app.issues.comment; len(got) != len("Written larger") || !strings.Contains(got, "Written large") {
		t.Fatalf("typing on in the page left %q", got)
	}

	click("Open in a larger editor")
	click("Post comment")
	h.waitFor(t, "the comment to be posted", func() bool { return h.app.issues.busy == "" && h.app.issues.comment == "" })
	h.refresh()
	if open() {
		t.Fatal("the dialog stayed after posting")
	}
	if got := session.written(); len(got) != 1 || !strings.Contains(got[0], "issues/12/comments") {
		t.Fatalf("wrote %v", got)
	}
}

package app

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// uploadingSession is an issueSession that takes pictures.
type uploadingSession struct {
	*issueSession
	uploads []string
	fail    error
}

func (s *uploadingSession) HostingUploads(context.Context) bool { return true }

func (s *uploadingSession) HostingUpload(_ context.Context, name string, data []byte) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return "", s.fail
	}
	s.uploads = append(s.uploads, name)
	return "https://github.com/user-attachments/assets/abc", nil
}

func TestCommentEditorPastesAndUploadsPictures(t *testing.T) {
	h, issues := openIssuesHarness(t)
	session := &uploadingSession{issueSession: issues}
	h.app.session = session
	h.app.issues.comment = "See **this** screenshot:"
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	issueShot(t, h, "draft-editor")
	if err := h.tester.Click("Add comment"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.issues.comment != "See **this** screenshot:" {
		t.Fatalf("showing and clicking the editor changed the draft: %q", h.app.issues.comment)
	}
	h.tester.Key(ui.Cmd, ui.KeyEnd)
	h.tester.Type(" done c g ? 1")
	h.refresh()
	if !strings.Contains(h.app.issues.comment, "done c g ? 1") {
		t.Fatalf("typing did not reach the draft: %q", h.app.issues.comment)
	}
	picture, err := os.ReadFile("testdata/paste.png")
	if err != nil {
		t.Fatal(err)
	}
	h.tester.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, picture))))
	h.tester.Key(ui.Cmd, ui.KeyEnd)
	h.tester.Key(ui.Cmd, ui.KeyV)
	// The editor reads the picture off the UI thread and posts it to the window.
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(h.app.issues.comment, draftImagePrefix); h.tester.Frame() {
		if time.Now().After(deadline) {
			t.Fatalf("the pasted picture never reached the draft: %q", h.app.issues.comment)
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	issueShot(t, h, "draft-pasted")
	if len(session.uploads) != 0 {
		t.Fatal("uploaded before posting")
	}

	// A failed upload posts nothing and keeps the draft.
	session.fail = context.DeadlineExceeded
	draft := h.app.issues.comment
	h.app.postIssueComment()
	h.waitFor(t, "the failure", func() bool { return h.app.issues.busy == "" })
	if len(session.written()) != 0 || h.app.issues.comment != draft || h.app.issues.writeErr == "" {
		t.Fatalf("after a failed upload: wrote %v, draft %q, error %q", session.written(), h.app.issues.comment, h.app.issues.writeErr)
	}

	session.fail = nil
	h.app.postIssueComment()
	h.waitFor(t, "the comment", func() bool { return h.app.issues.busy == "" && h.app.issues.comment == "" })
	got := session.written()
	if len(session.uploads) != 1 || len(got) != 1 || !strings.Contains(got[0], "user-attachments/assets/abc") || strings.Contains(got[0], draftImagePrefix) {
		t.Fatalf("uploads %v, wrote %q", session.uploads, got)
	}
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	issueShot(t, h, "draft-cleared")

	// The Markdown tab edits the same draft.
	h.app.issues.comment = "# Title\n\n- one"
	if err := h.tester.Click("Markdown"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	issueShot(t, h, "draft-source")
	if h.app.issues.comment != "# Title\n\n- one" {
		t.Fatalf("the source tab changed the draft: %q", h.app.issues.comment)
	}
}

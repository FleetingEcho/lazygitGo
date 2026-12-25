package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func writeJournalFile(t *testing.T, dir, name, text string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A reset by mistake: the journal shows what it threw away, and after more work
// one file can still be taken back while undoing it all cannot.
func TestJournalPreviewTakesOneFileBackAfterNewWork(t *testing.T) {
	const before = "package index\n\nfunc (i *Index) Search(q string) []Hit {\n\treturn i.scan(q)\n}\n"
	const work = "package index\n\nfunc (i *Index) Search(q string) []Hit {\n\tterms := tokenize(q)\n\tif len(terms) == 0 {\n\t\treturn nil\n\t}\n\treturn i.rank(i.lookup(terms))\n}\n"
	ctx := context.Background()
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Ada")
	runGitIn(t, dir, "config", "user.email", "ada@example.com")
	runGitIn(t, dir, "config", "core.autocrlf", "false")
	writeJournalFile(t, dir, "internal/index/search.go", before)
	writeJournalFile(t, dir, "README.md", "# Index\n")
	runGitIn(t, dir, "add", ".")
	runGitIn(t, dir, "commit", "-m", "Start")
	base := strings.TrimSpace(runGitIn(t, dir, "rev-parse", "HEAD"))
	writeJournalFile(t, dir, "config.yaml", "size: 1\n")
	runGitIn(t, dir, "add", ".")
	runGitIn(t, dir, "commit", "-m", "Read the size from a file")
	writeJournalFile(t, dir, "internal/index/search.go", work)
	writeJournalFile(t, dir, "internal/index/search_test.go", "package index\n")
	runGitIn(t, dir, "add", ".")
	writeJournalFile(t, dir, "README.md", "# Index\n\nSearch is ranked.\n")
	writeJournalFile(t, dir, "config.yaml", "size: 2\n")
	writeJournalFile(t, dir, "notes.txt", "try it\n")

	opened, err := (repository.Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	session := opened.(repository.FullSession)
	if err := session.ResetToCommit(ctx, repository.Commit{Hash: base, ShortHash: base[:7]}, repository.ResetHard); err != nil {
		t.Fatal(err)
	}
	h := newFileRecoveryApp(t, dir, opened)
	shots := os.Getenv("LAZYGITGO_JOURNAL_SHOTS")
	shot := func(name string) {
		h.refresh()
		if shots != "" {
			saveScreenshot(t, shots, name, h.tester)
		}
	}
	ready := func() bool {
		v := &h.app.journal
		return v.preview != nil && !v.loading && !v.diff.loading && v.previewOf.id == v.id
	}
	h.app.openActivityRecovery()
	h.refresh()
	h.waitFor(t, "the preview", ready)
	h.refresh()
	shot("journal-reset")
	for _, want := range []string{"search.go", "notes.txt", "1 commit to regain", "Undo it all"} {
		if !hasTextContaining(h.texts(), want) {
			t.Errorf("the preview does not say %q: %q", want, h.texts())
		}
	}
	id := h.app.journal.id

	writeJournalFile(t, dir, "internal/index/search.go", before+"\n// newer\n")
	writeJournalFile(t, dir, "other.txt", "x\n")
	runGitIn(t, dir, "add", "other.txt")
	runGitIn(t, dir, "commit", "-m", "Later work")
	h.app.beginRepositoryAction("", func(context.Context, repository.Session) error { return nil }, nil)
	h.waitFor(t, "the preview after new work", func() bool { return ready() && h.app.journal.preview.UndoBlocked != "" })
	shot("journal-blocked")
	if err := h.tester.Click("Undo " + id); err == nil && h.app.confirm != nil {
		t.Fatal("undoing it all is offered over newer commits")
	}
	h.refresh()
	if h.app.journal.ticked["internal/index/search.go"] {
		t.Fatal("a file with newer work is ticked without being asked for")
	}
	h.app.journal.ticked = map[string]bool{"internal/index/search.go": true}
	h.app.confirmTakeBack()
	h.refresh()
	shot("journal-confirm")
	h.app.acceptConfirm()
	h.waitFor(t, "the file taken back", func() bool {
		data, _ := os.ReadFile(filepath.Join(dir, "internal", "index", "search.go"))
		return string(data) == work && !h.app.actionBusy
	})
	if got := strings.TrimSpace(runGitIn(t, dir, "log", "-1", "--format=%s")); got != "Later work" {
		t.Fatalf("HEAD moved to %q", got)
	}
	// Taking back is an entry of its own, which undoes it.
	h.waitFor(t, "the entry of taking back", func() bool {
		return len(h.app.snapshot.Operations) == 2 && h.app.snapshot.Operations[0].CanUndo() && ready()
	})
	h.refresh()
	shot("journal-taken-back")
	h.app.confirmUndoOperation(h.app.snapshot.Operations[0])
	h.app.acceptConfirm()
	h.waitFor(t, "the newer text again", func() bool {
		data, _ := os.ReadFile(filepath.Join(dir, "internal", "index", "search.go"))
		return string(data) == before+"\n// newer\n" && !h.app.actionBusy
	})
	h.waitFor(t, "the preview to follow", func() bool {
		return ready() && h.app.journal.preview.Files[0].State == repository.PreviewNewer
	})
	if shots == "" {
		return
	}
	h.app.settings.Theme = "System"
	h.tester.SetDark(false)
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	currentLanguage = "zh-Hans"
	redraw()
	h.waitFor(t, "the preview in Chinese", ready)
	h.app.journal.id = id
	h.app.syncJournal()
	h.waitFor(t, "the reset again", ready)
	shot("journal-light-zh")
	h.tester.Resize(900, 680)
	h.refresh()
	shot("journal-narrow")
}

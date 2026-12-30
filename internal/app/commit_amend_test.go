package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// amendHarness opens a repository with one commit that has a description, and
// a changed file that is not staged.
func amendHarness(t *testing.T) (*harness, func(args ...string) string) {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "--initial-branch=main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	write("one\n")
	git("add", ".")
	git("commit", "-qm", "first title", "-m", "why it was made")
	write("two\n")

	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.path = root
	updated := newUpdates()
	a.update = updated.update
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)
	a.workspaceTab = sectionChanges
	h.refresh()
	h.waitFor(t, "the changed file", func() bool { return a.snapshot.HeadHash != "" && len(a.snapshot.Files) == 1 && !a.actionBusy })
	return h, git
}

func (h *harness) tickAmend(t *testing.T) {
	t.Helper()
	h.app.settings.CommitBoxOpen = true
	h.refresh()
	if err := h.tester.Click("Amend last commit"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the last message", func() bool { return h.app.commitAmend && !h.app.amend.loading })
	h.refresh()
}

func TestAmendTickFillsTheMessageAndBringsTheDraftBack(t *testing.T) {
	h, git := amendHarness(t)
	a := h.app
	a.setCommitWords(commitWords{"a draft", "its details"})
	h.tickAmend(t)
	if got := a.commitWords(); got != (commitWords{"first title", "why it was made"}) {
		t.Fatalf("filled in %+v", got)
	}
	if a.canCommit() {
		t.Error("an unchanged message with nothing staged can be amended")
	}
	a.commitSummary = "edited title"
	h.refresh()
	a.setCommitAmend(false)
	if got := a.commitWords(); got != (commitWords{"a draft", "its details"}) {
		t.Fatalf("the draft came back as %+v", got)
	}
	// The edit is there again with the tick.
	a.setCommitAmend(true)
	if a.commitSummary != "edited title" || !a.canCommit() {
		t.Fatalf("the edited message = %q, can amend = %v", a.commitSummary, a.canCommit())
	}

	// With nothing staged only the message changes, description included.
	before := git("rev-parse", "HEAD")
	h.refresh()
	if err := h.tester.Click("Amend"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the amended commit", func() bool {
		if a.confirm != nil {
			t.Fatalf("amending a commit that is only here asked: %q", a.confirm.title)
		}
		return !a.commitAmend && !a.actionBusy
	})
	if after := git("rev-parse", "HEAD"); after == before || git("rev-list", "--count", "HEAD") != "1" {
		t.Errorf("HEAD went from %s to %s", before, after)
	}
	if got := git("log", "-1", "--format=%B"); got != "edited title\n\nwhy it was made" {
		t.Errorf("message = %q", got)
	}
	if got := git("show", "HEAD:a.txt"); got != "one" {
		t.Errorf("the unstaged change was committed: %q", got)
	}
	if got := a.commitWords(); got != (commitWords{"a draft", "its details"}) {
		t.Errorf("after amending the box holds %+v", got)
	}
}

// A commit made elsewhere takes the tick off, and nothing written is lost.
func TestAmendTickFollowsTheLastCommit(t *testing.T) {
	draft, edited := commitWords{"a draft", "its details"}, commitWords{"edited", "new reasons"}
	for name, c := range map[string]struct{ draft, edited, want commitWords }{
		"draft and edits": {draft, edited, commitWords{"a draft", "its details\n\nedited\n\nnew reasons"}},
		"only edits":      {commitWords{}, edited, edited},
		"only a draft":    {draft, commitWords{"first title", "why it was made"}, draft},
		"only a body":     {commitWords{"", "its details"}, commitWords{"first title", "why it was made"}, commitWords{"", "its details"}},
	} {
		t.Run(name, func(t *testing.T) {
			h, git := amendHarness(t)
			a := h.app
			a.setCommitWords(c.draft)
			h.tickAmend(t)
			a.setCommitWords(c.edited)
			git("commit", "-qam", "made elsewhere")
			a.beginRefresh()
			h.waitFor(t, "the tick to go", func() bool { return !a.commitAmend })
			if got := a.commitWords(); got != c.want {
				t.Errorf("the box holds %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestAmendTickNeverMakesANewCommitWithoutHooks(t *testing.T) {
	h, git := amendHarness(t)
	git("add", ".")
	h.app.beginRefresh()
	h.waitFor(t, "the staged file", func() bool { return hasStagedFiles(h.app.snapshot.Files) && !h.app.actionBusy })
	h.tickAmend(t)
	h.app.beginCommitWithoutHooks()
	h.refresh()
	if h.app.confirm != nil || h.app.actionBusy {
		t.Fatal("a commit without hooks began with the last commit's message")
	}
}

func TestPastedMessageIsSplit(t *testing.T) {
	h, _ := amendHarness(t)
	a := h.app
	paste := func(text string) {
		t.Helper()
		if err := h.tester.Click("Commit message"); err != nil {
			t.Fatal(err)
		}
		h.tester.SetClipboard(text)
		h.tester.Key(ui.Cmd, ui.KeyV)
		h.refresh()
	}
	paste("one line")
	if got := a.commitWords(); got != (commitWords{"one line", ""}) {
		t.Fatalf("one line: %+v", got)
	}
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.SetClipboard("\r\nfix: title\r\n\r\nfirst\r\nsecond\r\n")
	h.tester.Key(ui.Cmd, ui.KeyV)
	h.refresh()
	if got := a.commitWords(); got != (commitWords{"fix: title", "first\nsecond"}) {
		t.Fatalf("several lines: %+v", got)
	}
	if _, found := h.tester.Find("Commit description"); !found || a.settings.CommitBoxOpen {
		t.Error("a pasted description does not open the box, or changes how it stays")
	}
	// What was written stays.
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.SetClipboard("other\nthird")
	h.tester.Key(ui.Cmd, ui.KeyV)
	h.refresh()
	if got := a.commitWords(); got != (commitWords{"other", "first\nsecond\n\nthird"}) {
		t.Fatalf("over a description: %+v", got)
	}
}

func TestSplitPastedMessage(t *testing.T) {
	blank := strings.Repeat("\n", 51)
	for name, c := range map[string]struct {
		text string
		want commitWords
	}{
		"far below":               {"title" + blank + "one line", commitWords{"title", "one line"}},
		"lines of spaces between": {"title\n" + strings.Repeat("  \t \n", 50) + "one line", commitWords{"title", "one line"}},
		"a gap in the body":       {"title\n\na" + blank + "b", commitWords{"title", "a\n\nb"}},
		"blank lines first":       {"\n\n\n  title", commitWords{"title", ""}},
		"blank lines last":        {"title\n\n \n", commitWords{"title", ""}},
		"only blank lines":        {"\n \n\n", commitWords{}},
		"no blank line":           {"title\n- a\n- b", commitWords{"title", "- a\n- b"}},
		"indented":                {"title\n\n    code\n      more", commitWords{"title", "    code\n      more"}},
		"Windows":                 {"title\r\n\r\na\r\nb\r\n", commitWords{"title", "a\nb"}},
		"old Mac":                 {"title\r\ra\rb", commitWords{"title", "a\nb"}},
		"Unicode":                 {"\ufefftitle\u2028a\u2029b", commitWords{"title", "a\nb"}},
		"unseen characters":       {"title\n\u00a0\n\u200b\nbody", commitWords{"title", "body"}},
		"hashes":                  {"title\n\n# heading\n#33", commitWords{"title", "# heading\n#33"}},
	} {
		if got, lines := splitPastedMessage(c.text); !lines || got != c.want {
			t.Errorf("%s: %+v, split %v, want %+v", name, got, lines, c.want)
		}
	}
	if _, lines := splitPastedMessage("  one line "); lines {
		t.Error("text without a line break is not left to the field")
	}
}

func TestCommitBoxFolds(t *testing.T) {
	h, git := amendHarness(t)
	a := h.app
	shown := func() bool {
		h.refresh()
		_, description := h.tester.Find("Commit description")
		_, amend := h.tester.Find("Amend last commit")
		_, hooks := h.tester.Find("Skip hooks")
		if description != amend || amend != hooks {
			t.Fatalf("shown: description %v, amend %v, hooks %v", description, amend, hooks)
		}
		return description
	}
	click := func(label string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	if shown() {
		t.Fatal("the box is open at first")
	}
	hostedShot(t, "commit-box-folded", h.tester)
	arrow, _ := h.tester.Find("Show the description and options")
	message := requireRect(t, h.tester, "Commit message")
	if arrow.X+arrow.W > message.X {
		t.Errorf("the arrow at %v is not before the message at %v", arrow, message)
	}
	click("Show the description and options")
	if !shown() || !a.settings.CommitBoxOpen {
		t.Fatal("the arrow did not open the box, or it is not remembered")
	}

	// The hook refuses every commit, so only one without hooks gets through.
	hook := filepath.Join(a.path, ".git", "hooks", "pre-commit")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	a.beginRefresh()
	h.waitFor(t, "the staged file", func() bool { return hasStagedFiles(a.snapshot.Files) && !a.actionBusy })
	a.setCommitWords(commitWords{"second", "details"})
	h.refresh()
	click("Skip hooks")
	hostedShot(t, "commit-box-open", h.tester)
	click("Hide the description and options")
	if shown() || !a.skipsHooks() {
		t.Fatal("folding did not hide the options, or cleared one")
	}
	hostedShot(t, "commit-box-in-use", h.tester)
	a.beginCommit()
	if a.confirm != nil {
		t.Fatal("the tick was the decision, and it asked again")
	}
	h.waitFor(t, "the commit", func() bool { return git("rev-list", "--count", "HEAD") == "2" && !a.actionBusy })
	if got := git("log", "-1", "--format=%B"); got != "second\n\ndetails" {
		t.Errorf("message = %q", got)
	}
	if a.commitSkipHooks {
		t.Error("Skip hooks stays ticked for the next commit")
	}
}

// A commit a remote has is not replaced without asking, whichever branch there
// holds it and whether or not this one has an upstream.
func TestAmendAsksForAPushedCommit(t *testing.T) {
	h, git := amendHarness(t)
	a := h.app
	remote := filepath.Join(t.TempDir(), "remote.git")
	git("init", "-q", "--bare", remote)
	git("remote", "add", "origin", remote)
	git("push", "-q", "origin", "main:elsewhere")
	before := git("rev-parse", "HEAD")
	h.tickAmend(t)
	a.commitSummary = "edited title"
	h.refresh()
	a.beginCommit()
	h.waitFor(t, "the question", func() bool { return a.confirm != nil })
	if !strings.Contains(a.confirm.detail, "already on a remote") || git("rev-parse", "HEAD") != before {
		t.Fatalf("asked %+v", a.confirm)
	}
	for range 3 {
		h.refresh()
	}
	hostedShot(t, "amend-pushed", h.tester)
	run := a.confirm.run
	a.confirm = nil
	run()
	h.waitFor(t, "the amended commit", func() bool { return !a.commitAmend && !a.actionBusy })
	if after := git("rev-parse", "HEAD"); after == before || git("log", "-1", "--format=%s") != "edited title" {
		t.Errorf("HEAD is %s, %q", after, git("log", "-1", "--format=%s"))
	}
}

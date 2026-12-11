package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// guardedSession is the menu fixture that can also foretell a merge, check the
// staged changes and read a line history.
type guardedSession struct {
	fakeSession
	risks []repository.CommitRisk
}

func (guardedSession) PreviewMerge(context.Context, string) (repository.MergePreview, error) {
	return repository.MergePreview{Incoming: 2, Conflicts: []string{"src/app.go", "README.md"}}, nil
}

func (g guardedSession) StagedRisks(context.Context) ([]repository.CommitRisk, error) {
	return g.risks, nil
}

func guardedTestApp(t *testing.T, risks []repository.CommitRisk) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.session = guardedSession{fakeSession: h.app.session.(fakeSession), risks: risks}
	return h, calls
}

func TestMergeConfirmationNamesTheFilesThatWillConflict(t *testing.T) {
	h, _ := guardedTestApp(t, nil)
	h.app.confirmMergeBranch(h.app.snapshot.Branches[1])
	h.waitFor(t, "the merge preview", func() bool {
		notice := h.app.confirm.notice()
		return notice.warn && strings.Contains(notice.text(), "src/app.go") && strings.Contains(notice.text(), "README.md")
	})
}

func TestCommitAsksWhenTheStagedChangesHoldASecret(t *testing.T) {
	h, calls := guardedTestApp(t, []repository.CommitRisk{
		{Kind: repository.RiskSecretContent, Path: "config.go", Line: 4, What: "GitHub token"},
	})
	h.app.commitSummary = "add config"
	h.app.beginCommit()
	h.waitFor(t, "the question", func() bool { return h.app.confirm != nil })
	if slices.ContainsFunc(calls.all(), func(call string) bool { return strings.HasPrefix(call, "commit") }) {
		t.Fatalf("committed before asking: %q", calls.all())
	}
	if text := h.app.confirm.notice().text(); !strings.Contains(text, "config.go line 4") {
		t.Fatalf("the question does not say where: %q", text)
	}
	h.refresh()
	h.clickButton(t, "Commit anyway")
	h.waitFor(t, "the commit", func() bool {
		return slices.ContainsFunc(calls.all(), func(call string) bool { return strings.HasPrefix(call, "commit") })
	})
}

func TestCommitGoesStraightThroughWhenNothingIsFound(t *testing.T) {
	h, calls := guardedTestApp(t, nil)
	h.app.commitSummary = "add config"
	h.app.beginCommit()
	h.waitFor(t, "the commit", func() bool {
		return slices.ContainsFunc(calls.all(), func(call string) bool { return strings.HasPrefix(call, "commit") })
	})
	if h.app.confirm != nil {
		t.Fatalf("asked with nothing found: %+v", h.app.confirm)
	}
}

func (g guardedSession) LineHistory(_ context.Context, path string, first, last int, _ func([]repository.LineChange)) ([]repository.LineChange, error) {
	g.calls.record(fmt.Sprintf("lines:%s:%d-%d", path, first, last))
	return []repository.LineChange{{Commit: repository.Commit{Hash: "a1", ShortHash: "a1", Subject: "Add upload"},
		Patch: "diff --git a/up.go b/up.go\n--- a/up.go\n+++ b/up.go\n@@ -2,2 +2,2 @@\n two\n-three\n+THREE"}}, nil
}

// Opening the history of a selection asks about the lines it touches: one that
// ends at the start of a line leaves that line out.
func TestLineHistoryReadsTheSelectedLines(t *testing.T) {
	h, calls := guardedTestApp(t, nil)
	state := &editor.State{Buffer: editor.NewBuffer("one\ntwo\nthree\nfour\n")}
	state.SetSelections(editor.Selection{Anchor: 4, Head: 14})
	h.app.openLineHistory(&codeDocument{path: "up.go", state: state})
	h.waitFor(t, "the line history", func() bool { return len(h.app.lineHistory.changes) == 1 })
	if !calls.has("lines:up.go:2-3") {
		t.Fatalf("asked for the wrong lines: %q", calls.all())
	}
	h.refresh()
	if !slices.Contains(h.texts(), "up.go, lines 2–3") {
		t.Fatalf("the dialog does not name the lines: %q", h.texts())
	}
	// The change is drawn by the shared diff viewer, so its toggles apply.
	if h.app.lineHistory.diff == nil {
		t.Fatalf("no diff for the chosen commit: %q", h.app.lineHistory.diffFault)
	}
	split := h.app.diffSplit
	if err := h.tester.Click("Toggle diff layout"); err != nil {
		t.Fatalf("toggle the layout: %v", err)
	}
	h.refresh()
	if h.app.diffSplit == split || h.app.lineHistory.diff.Layout != h.app.diffLayout() {
		t.Fatal("the layout toggle did not reach the line history's diff")
	}
}

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type codeBlameTestSession struct {
	fakeSession
	lines           []repository.BlameLine
	commits         []repository.Commit
	blameStarted    chan struct{}
	blameRelease    chan struct{}
	revisions       map[string]repository.RevisionBlame
	revisionStarted chan struct{}
	revisionRelease chan struct{}
	revisionError   error
	searchStarted   chan struct{}
	searchRelease   chan struct{}
	message         *repository.CommitMessage
	messageError    error
	files           []repository.CommitFile
	filesError      error
	filesStarted    chan struct{}
	filesRelease    chan struct{}
}

func (s *codeBlameTestSession) CommitMessage(ctx context.Context, commit repository.Commit) (repository.CommitMessage, error) {
	if s.messageError != nil {
		return repository.CommitMessage{}, s.messageError
	}
	if s.message != nil {
		return *s.message, nil
	}
	return s.fakeSession.CommitMessage(ctx, commit)
}

func (s *codeBlameTestSession) CommitFiles(ctx context.Context, commit repository.Commit) ([]repository.CommitFile, error) {
	if s.filesStarted != nil {
		close(s.filesStarted)
	}
	if s.filesRelease != nil {
		<-s.filesRelease
	}
	if s.filesError != nil {
		return nil, s.filesError
	}
	if s.files != nil {
		return append([]repository.CommitFile(nil), s.files...), nil
	}
	return s.fakeSession.CommitFiles(ctx, commit)
}

func (s *codeBlameTestSession) BlameWorkingTreeFile(_ context.Context, path string) ([]repository.BlameLine, error) {
	s.calls.record("code-blame-read:" + path)
	if s.blameStarted != nil {
		close(s.blameStarted)
	}
	if s.blameRelease != nil {
		<-s.blameRelease
	}
	return append([]repository.BlameLine(nil), s.lines...), nil
}

func (s *codeBlameTestSession) BlameFileRevision(ctx context.Context, revision, path string) (repository.RevisionBlame, error) {
	s.calls.record("code-blame-revision:" + revision + ":" + path)
	if s.revisionStarted != nil {
		close(s.revisionStarted)
	}
	if s.revisionRelease != nil {
		select {
		case <-s.revisionRelease:
		case <-ctx.Done():
			return repository.RevisionBlame{}, ctx.Err()
		}
	}
	if s.revisionError != nil {
		return repository.RevisionBlame{}, s.revisionError
	}
	if revisionBlame, ok := s.revisions[revision+"\x00"+path]; ok {
		revisionBlame.Lines = append([]repository.BlameLine(nil), revisionBlame.Lines...)
		return revisionBlame, nil
	}
	return repository.RevisionBlame{}, fmt.Errorf("historical blame fixture missing for %s:%s", revision, path)
}

func (s *codeBlameTestSession) SearchCommits(_ context.Context, filter repository.CommitFilter) ([]repository.Commit, error) {
	s.calls.record("code-blame-commit:" + filter.Query)
	if s.searchStarted != nil {
		close(s.searchStarted)
	}
	if s.searchRelease != nil {
		<-s.searchRelease
	}
	if filter.Query != "" {
		for _, commit := range s.commits {
			if commit.Hash == filter.Query {
				return []repository.Commit{commit}, nil
			}
		}
		return nil, nil
	}
	return append([]repository.Commit(nil), s.commits...), nil
}

type codeBlameHistoryTestSession struct {
	*codeBlameTestSession
	files []repository.CommitFile
	diff  repository.Diff
}

func (s *codeBlameHistoryTestSession) CommitFiles(_ context.Context, commit repository.Commit) ([]repository.CommitFile, error) {
	s.calls.record("code-blame-history-files:" + commit.Hash)
	return append([]repository.CommitFile(nil), s.files...), nil
}

func (s *codeBlameHistoryTestSession) CommitFileDiff(_ context.Context, _ repository.Commit, file repository.CommitFile, _ repository.DiffOptions) (repository.Diff, error) {
	s.calls.record("code-blame-history-diff:" + file.Path)
	return s.diff, nil
}

func openCodeBlameDocument(t *testing.T, session *codeBlameTestSession) (*harness, *codeDocument) {
	t.Helper()
	return openCodeBlameTextDocument(t, session, "first\nsecond\n")
}

func openCodeBlameTextDocument(t *testing.T, session *codeBlameTestSession, content string) (*harness, *codeDocument) {
	t.Helper()
	stubCodeWorkspace(t, map[string]string{"notes.txt": content})
	h, calls := menuTestAppWithCalls(t)
	openCodePageForTest(t, h, 1)
	h.app.openCodeFile("notes.txt", 0)
	document := waitForCodeDocument(t, h, "notes.txt")
	session.fakeSession = fakeSession{calls: calls}
	h.app.session = session
	h.app.requestCodeBlame(document)
	return h, document
}

// showBlameFiles asks the card for its changed files, which it never loads by
// itself, and waits for them.
func showBlameFiles(t *testing.T, h *harness) {
	t.Helper()
	if err := h.tester.Click("Show changed files"); err != nil {
		t.Fatalf("the card offers no way to load its files: %v", err)
	}
	h.waitFor(t, "the changed files", func() bool {
		return h.app.codeBlameHover.filesLoaded || (!h.app.codeBlameHover.filesLoading && h.app.codeBlameHover.loadError != "")
	})
	h.refresh()
}

func TestCodeBlameAnnotationsOpenCommitAndJumpToHistory(t *testing.T) {
	hash := strings.Repeat("a", 40)
	uncommitted := strings.Repeat("0", 40)
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{
			{Hash: hash, Author: "Ada Lovelace", Date: "2026-01-02", UnixTimestamp: timeNow() - 60*86400, Subject: "Explain the blame model", Current: true, Text: "first"},
			{Hash: uncommitted, Author: "Not Committed Yet", Date: "2026-11-10", Text: "second"},
		},
		commits: []repository.Commit{{
			Hash: hash, ShortHash: "aaaaaaa", Subject: "Explain the blame model",
			AuthorName: "Ada Lovelace", AuthorEmail: "ada@example.com", UnixTimestamp: 1767312000,
		}},
	}
	h, document := openCodeBlameDocument(t, session)
	if !h.tester.HasText("Git Blame") {
		t.Fatal("the editor title bar has no Git Blame control")
	}
	if !document.blameEnabled {
		t.Fatal("Git Blame is not enabled for a newly opened editable document")
	}
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	if document.state.HoverDelay != codeBlameHoverDelay {
		t.Fatalf("blame hover delay = %v", document.state.HoverDelay)
	}
	if len(document.blameInlays) != 1 || !strings.Contains(document.blameInlays[0].Text, "You, 2 months ago • Explain the blame model") {
		t.Fatalf("active-line blame annotation = %#v (active %d caret %+v lines %#v versions %d/%d modified %v)", document.blameInlays, document.blameActiveLine, document.state.CursorPos(), document.blameLines, document.blameVersion, document.state.Buffer.Version(), document.state.Buffer.Modified())
	}
	if !document.blameInlays[0].Trailing {
		t.Fatal("blame annotation must keep the caret and line-end selection before its decoration")
	}
	if document.blameInlays[0].Ellipsis != "…" {
		t.Fatal("blame annotation must ellipsize instead of wrapping onto another line")
	}
	if calls := session.calls.all(); !session.calls.has("code-blame-read:notes.txt") {
		t.Fatalf("working-tree blame was not requested for notes.txt: %v", calls)
	}
	document.state.GoTo(editor.Pos{Line: 1})
	h.app.syncCodeBlameActiveLine(document)
	if len(document.blameInlays) != 1 || document.blameActiveLine != 1 ||
		!strings.Contains(document.blameInlays[0].Text, "Uncommitted changes") {
		t.Fatalf("blame did not follow the active line: %#v", document.blameInlays)
	}
	document.state.GoTo(editor.Pos{Line: 0})
	h.app.syncCodeBlameActiveLine(document)

	snapshot := document.state.Buffer.Snapshot()
	document.state.OnHover(editor.HoverRequest{Offset: snapshot.LineEnd(0), Version: snapshot.Version()})
	h.waitFor(t, "commit details", func() bool {
		return h.app.codeBlameHover.open && !h.app.codeBlameHover.loading
	})
	h.refresh()
	if h.app.codeBlameHover.path != "notes.txt" || h.app.codeBlameHover.line != 1 ||
		h.app.codeBlameHover.commit.Hash != hash {
		t.Fatalf("blame commit dialog = %#v", h.app.codeBlameHover)
	}
	if !h.tester.HasText("Explain the blame model") || !h.tester.HasText("ada@example.com") {
		t.Fatalf("commit details are incomplete: %q", h.texts())
	}

	h.app.session = &codeBlameHistoryTestSession{
		codeBlameTestSession: session,
		files:                []repository.CommitFile{{Path: "other.txt", Status: "M"}, {Path: "notes.txt", Status: "M"}},
		diff:                 repository.Diff{OldText: "old first\nold second\n", NewText: "first\nsecond\n", Kind: "Commit"},
	}
	if err := h.tester.Click("Open in History"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the blamed commit in History", func() bool {
		return h.app.workspaceTab == sectionHistory && h.app.selectedCommit == 0 &&
			len(h.app.historyFilter.matches) == 1 && !h.app.historyFilter.loading &&
			h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	if h.app.codeBlameHover.open || h.app.historyFilter.applied.Query != hash ||
		h.app.historyFilter.applied.Branch != "" || h.app.historyFilter.matches[0].Hash != hash {
		t.Fatalf("History did not select exact blame commit: dialog=%#v query=%#v commits=%#v",
			h.app.codeBlameHover, h.app.historyFilter.applied, h.app.historyFilter.matches)
	}
	// BlameLine coordinates added later may be absent in older/incomplete
	// data; the hover's current path and one-based line are the fallback.
	if h.app.selectedCommitFile != 1 || h.app.commitDiffPath != "notes.txt" || h.app.commitDiffState.ScrollY() != 0 {
		t.Fatalf("History fallback opened file %d %q at scroll %v, want notes.txt line 1",
			h.app.selectedCommitFile, h.app.commitDiffPath, h.app.commitDiffState.ScrollY())
	}
}

func TestCodeBlameHistoryScrollsBlamedFileIntoView(t *testing.T) {
	hash := strings.Repeat("e", 40)
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{{Hash: hash, Text: "first"}},
		commits: []repository.Commit{{
			Hash: hash, ShortHash: "eeeeeee", Subject: "A commit with many files",
		}},
	}
	h, document := openCodeBlameDocument(t, session)
	// The file list shares its height with the diff only in the top/bottom
	// layout; this test asserts against the height the divider stores.
	h.app.commitDetailsLayout = commitDetailsTopBottom
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	snapshot := document.state.Buffer.Snapshot()
	document.state.OnHover(editor.HoverRequest{Offset: snapshot.LineEnd(0), Version: snapshot.Version()})
	h.waitFor(t, "commit details", func() bool {
		return h.app.codeBlameHover.open && !h.app.codeBlameHover.loading
	})

	files := make([]repository.CommitFile, 4)
	for index := range files {
		files[index] = repository.CommitFile{Path: fmt.Sprintf("file-%02d.txt", index), Status: "M"}
	}
	const targetSource = 4
	files = append(files, repository.CommitFile{Path: "notes.txt", Status: "M"})
	h.app.session = &codeBlameHistoryTestSession{
		codeBlameTestSession: session,
		files:                files,
		diff:                 repository.Diff{NewText: "first\nsecond\n", Kind: "Commit"},
	}
	if err := h.tester.Click("Open in History"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the blamed file in a long commit file list", func() bool {
		return h.app.workspaceTab == sectionHistory && h.app.selectedCommitFile == targetSource &&
			h.app.selectedCommitFileRow >= 0 && h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	first, last := h.app.commitFileList.Visible()
	if selected := h.app.selectedCommitFileRow; selected < first || selected > last {
		t.Fatalf("selected file row %d is outside the visible rows %d-%d", selected, first, last)
	}
	row, ok := h.tester.Find("notes.txt")
	if !ok {
		t.Fatal("the selected file was not rendered in the visible list")
	}
	header, ok := h.tester.Find("Commit files")
	if !ok {
		t.Fatal("the commit file list header is missing")
	}
	if row.Y < header.Y || row.Y+row.H > header.Y+h.app.commitFilesHeight {
		t.Fatalf("selected file bounds %v are outside the commit file pane ending at %v", row, header.Y+h.app.commitFilesHeight)
	}

	// Reveal the choice when it changes, without pulling the list back after
	// the user deliberately scrolls to another part of it.
	h.app.commitFileList.ScrollIntoView(0)
	h.refresh()
	if first, _ := h.app.commitFileList.Visible(); first != 0 {
		t.Fatalf("a later frame overrode manual scrolling: visible rows start at %d, want 0", first)
	}
}

func TestCodeBlameHistoryOpensBlamedFileAtCommitLine(t *testing.T) {
	hash := strings.Repeat("f", 40)
	var content, oldContent strings.Builder
	blame := make([]repository.BlameLine, 40)
	for index := range blame {
		line := index + 1
		fmt.Fprintf(&content, "line %d\n", line)
		fmt.Fprintf(&oldContent, "old line %d\n", line)
		blame[index] = repository.BlameLine{
			Hash: hash, CommitPath: "dir/notes.txt", CommitLine: line + 3,
			Author: "Ada", Text: fmt.Sprintf("line %d", line),
		}
	}
	session := &codeBlameTestSession{
		lines: blame,
		commits: []repository.Commit{{
			Hash: hash, ShortHash: "fffffff", Subject: "Track the blamed line",
			AuthorName: "Ada", AuthorEmail: "ada@example.com",
		}},
	}
	h, document := openCodeBlameTextDocument(t, session, content.String())
	h.waitFor(t, "blame for the source file", func() bool { return document.blameLoaded })
	history := &codeBlameHistoryTestSession{
		codeBlameTestSession: session,
		files:                []repository.CommitFile{{Path: "other.txt", Status: "M"}, {Path: "dir/notes.txt", Status: "M"}},
		diff: repository.Diff{
			OldText: "history 1\nhistory 2\nhistory 3\n" + oldContent.String(),
			NewText: "history 1\nhistory 2\nhistory 3\n" + content.String(),
			Kind:    "Commit",
		},
	}
	h.app.session = history
	h.app.fileTreeCollapsed[fileTreeCollapseKey(fileTreeCommitScope, "dir")] = true

	document.state.GoTo(editor.Pos{Line: 11})
	h.app.syncCodeBlameActiveLine(document)
	snapshot := document.state.Buffer.Snapshot()
	document.state.OnHover(editor.HoverRequest{Offset: snapshot.LineEnd(11), Version: snapshot.Version()})
	h.waitFor(t, "the blamed line's commit details", func() bool {
		return h.app.codeBlameHover.open && !h.app.codeBlameHover.loading
	})
	if h.app.codeBlameHover.line != 12 {
		t.Fatalf("hover line = %d, want 12", h.app.codeBlameHover.line)
	}
	if err := h.tester.Click("Open in History"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the blamed file's diff", func() bool {
		return h.app.workspaceTab == sectionHistory && h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	if h.app.selectedCommitFile != 1 || h.app.commitDiffPath != "dir/notes.txt" || h.app.historyFilter.matches[0].Hash != hash {
		t.Fatalf("History opened file %d %q for %v, want the pre-rename dir/notes.txt at %s",
			h.app.selectedCommitFile, h.app.commitDiffPath, h.app.historyFilter.matches, hash)
	}
	if h.app.fileTreeCollapsed[fileTreeCollapseKey(fileTreeCommitScope, "dir")] {
		t.Fatal("History left the blamed file's parent directory folded")
	}
	state := h.app.commitDiffState
	if got, want := state.ScrollY(), state.LineTop(editor.DiffNew, 14); got != want {
		t.Fatalf("diff scroll = %v, blamed commit line 15 top = %v, height = %v, viewport = %v; target=%#v", got, want,
			state.LineTop(editor.DiffNew, state.New.LineCount()), state.ViewportHeight(), h.app.historyDiffTarget)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "code-blame-history-commit-line", h.tester)
	}
}

func TestCodeBlameUncommittedDialogHasNoHistoryAction(t *testing.T) {
	uncommitted := strings.Repeat("0", 40)
	session := &codeBlameTestSession{lines: []repository.BlameLine{
		{Hash: uncommitted, Author: "Not Committed Yet", Text: "first"},
		{Hash: uncommitted, Author: "Not Committed Yet", Text: "second"},
	}}
	h, document := openCodeBlameDocument(t, session)
	h.waitFor(t, "uncommitted blame", func() bool { return document.blameLoaded })
	snapshot := document.state.Buffer.Snapshot()
	document.state.OnHover(editor.HoverRequest{Offset: snapshot.LineEnd(0), Version: snapshot.Version()})
	h.refresh()
	if !h.app.codeBlameHover.open || h.app.codeBlameHover.loading {
		t.Fatalf("uncommitted dialog = %#v", h.app.codeBlameHover)
	}
	if h.tester.HasText("Open in History") {
		t.Fatalf("an uncommitted line has no History to open, yet the card offers it: %q", h.texts())
	}
	if session.calls.has("code-blame-commit:" + uncommitted) {
		t.Fatal("uncommitted blame attempted to load a zero commit hash")
	}
}

func TestCodeBlameRefreshesAfterSameBranchRepositoryMutation(t *testing.T) {
	hash := strings.Repeat("b", 40)
	session := &codeBlameTestSession{lines: []repository.BlameLine{
		{Hash: hash, Author: "Ada", Text: "first"},
		{Hash: hash, Author: "Ada", Text: "second"},
	}}
	h, document := openCodeBlameDocument(t, session)
	h.waitFor(t, "blame before mutation", func() bool { return document.blameLoaded })
	h.app.codeBlameHover.open = true
	h.app.codeBlameHover.path = document.path
	h.app.codeBlameHover.blame = session.lines[0]
	h.app.beginRepositoryActionMessage("", "", func(context.Context, repository.Session) error { return nil }, nil)
	if h.app.codeBlameHover.open || document.blameLoaded || len(document.blameInlays) != 0 {
		t.Fatal("same-branch mutation retained stale blame while Git was running")
	}
	h.waitFor(t, "blame after mutation", func() bool {
		return !h.app.actionBusy && h.app.workspaceTab == sectionCode && document.blameLoaded
	})
}

func TestCodeBlameGutterUsesAbsoluteAuthorDate(t *testing.T) {
	date, text := formatCodeBlameGutter(repository.BlameLine{
		Hash: strings.Repeat("a", 40), Author: "Ada", Subject: "A change",
		Date: "2020-03-05", UnixTimestamp: 1,
	})
	if date != "Mar 5,2020" || text != "Ada • A change" {
		t.Fatalf("blame gutter = %q %q, want Mar 5,2020 Ada • A change", date, text)
	}
}

func TestCodeBlameFullGutterGroupsRangesAndKeepsActiveLine(t *testing.T) {
	firstHash := strings.Repeat("a", 40)
	secondHash := strings.Repeat("b", 40)
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{
			{Hash: firstHash, Author: "Ada", Subject: "First change", Date: "2026-01-02", Text: "one"},
			{Hash: firstHash, Author: "Ada", Subject: "First change", Date: "2026-01-02", Text: "two"},
			{Hash: secondHash, Author: "Grace", Subject: "Second change", Date: "2026-02-03", Text: "three", PreviousHash: firstHash, PreviousPath: "notes.txt"},
			{Hash: secondHash, Author: "Grace", Subject: "Second change", Date: "2026-02-03", Text: "four", PreviousHash: firstHash, PreviousPath: "notes.txt"},
		},
		commits: []repository.Commit{
			{Hash: firstHash, ShortHash: "aaaaaaa", Subject: "First change", AuthorName: "Ada"},
			{Hash: secondHash, ShortHash: "bbbbbbb", Subject: "Second change", AuthorName: "Grace"},
		},
	}
	h, document := openCodeBlameTextDocument(t, session, "one\ntwo\nthree\nfour\n")
	h.waitFor(t, "selected-line blame before the full gutter", func() bool { return document.blameLoaded })
	if document.blameFull || len(document.blameInlays) != 1 || len(document.state.LineAnnotations()) != 0 {
		t.Fatalf("default blame mode = full %v inlays %#v annotations %#v", document.blameFull, document.blameInlays, document.state.LineAnnotations())
	}

	h.clickAndSettle(t, "Git Blame")
	annotations := document.state.LineAnnotations()
	if !document.blameFull || len(annotations) != 2 || len(document.blameGutterOffsets) != 2 {
		t.Fatalf("full gutter annotations = %#v offsets = %#v", annotations, document.blameGutterOffsets)
	}
	if annotations[0].Line != 0 || annotations[0].LastLine != 1 ||
		annotations[0].Date != "Jan 2,2026" || annotations[0].Text != "Ada • First change" ||
		annotations[1].Line != 2 || annotations[1].LastLine != 3 ||
		annotations[1].Date != "Feb 3,2026" || annotations[1].Text != "Grace • Second change" {
		t.Fatalf("blame ranges were not grouped by commit: %#v", annotations)
	}
	if annotations[0].Border == (style.Color{}) || annotations[1].Border == (style.Color{}) ||
		annotations[0].Border == annotations[1].Border {
		t.Fatalf("neighbouring blame ranges need their own border colors: %#v", annotations)
	}
	if annotations[0].DetailsClick == nil || annotations[1].DetailsClick == nil ||
		annotations[0].Click != nil || annotations[1].Click != nil {
		t.Fatalf("range starts should open details from a button, not a summary click: %#v", annotations)
	}
	if annotations[0].Avatar == nil || annotations[0].Avatar.Initial != "A" ||
		annotations[1].Avatar == nil || annotations[1].Avatar.Initial != "G" ||
		annotations[0].Avatar.Bitmap == nil || annotations[1].Avatar.Bitmap == nil {
		t.Fatalf("range authors have no avatar or fallback: %#v", annotations)
	}
	if len(document.blameInlays) != 1 {
		t.Fatal("the full gutter removed the selected-line blame")
	}
	document.state.OnLineAnnotationResize(285)
	if document.blameGutterWidth != 285 || document.state.LineAnnotationWidth != 285 {
		t.Fatalf("resized width was not retained by the document: %v / %v",
			document.blameGutterWidth, document.state.LineAnnotationWidth)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "code-blame-full-gutter", h.tester)
	}

	annotations[1].DetailsClick()
	h.waitFor(t, "the full-gutter commit details", func() bool {
		return h.app.codeBlameHover.open && !h.app.codeBlameHover.loading
	})
	if h.app.codeBlameHover.line != 3 || h.app.codeBlameHover.blame.Hash != secondHash ||
		h.app.codeBlameHover.commit.Hash != secondHash {
		t.Fatalf("full-gutter click opened the wrong commit: %#v", h.app.codeBlameHover)
	}
	h.app.closeCodeBlameDetails()

	document.state.GoTo(editor.Pos{Line: 3})
	h.app.syncCodeBlameActiveLine(document)
	if document.blameActiveLine != 3 || len(document.blameInlays) != 1 ||
		!strings.Contains(document.blameInlays[0].Text, "Second change") || len(document.state.LineAnnotations()) != 2 {
		t.Fatalf("moving the selection disturbed full or selected-line blame: active=%d inlays=%#v annotations=%#v",
			document.blameActiveLine, document.blameInlays, document.state.LineAnnotations())
	}

	h.clickAndSettle(t, "Git Blame")
	if document.blameFull || !document.blameEnabled || !document.blameLoaded ||
		len(document.blameInlays) != 1 || len(document.state.LineAnnotations()) != 0 {
		t.Fatalf("hiding the full gutter did not preserve selected-line blame: full=%v enabled=%v loaded=%v inlays=%#v annotations=%#v",
			document.blameFull, document.blameEnabled, document.blameLoaded, document.blameInlays, document.state.LineAnnotations())
	}
}

func TestCodeBlameFullModeOffRestoresFinalCode(t *testing.T) {
	workingHash, initialHash := strings.Repeat("c", 40), strings.Repeat("a", 40)
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{{
			Hash: workingHash, Author: "Current Author", Subject: "Current change", Text: "final",
			PreviousHash: initialHash, PreviousPath: "old.txt",
		}},
		revisions: map[string]repository.RevisionBlame{
			initialHash + "\x00old.txt": {
				Content: "original\n",
				Lines: []repository.BlameLine{{
					Hash: initialHash, Author: "Initial Author", Subject: "Initial change", Text: "original",
				}},
			},
		},
	}
	h, document := openCodeBlameTextDocument(t, session, "final\n")
	h.waitFor(t, "working blame before its historical snapshot", func() bool { return document.blameLoaded })
	h.clickAndSettle(t, "Git Blame")
	annotations := document.state.LineAnnotations()
	if len(annotations) != 1 || annotations[0].ActionClick == nil {
		t.Fatalf("working blame has no historical action: %#v", annotations)
	}
	annotations[0].ActionClick()
	h.waitFor(t, "the historical code", func() bool { return document.blameRevision == initialHash })
	if document.state.Buffer.String() != "original\n" || !document.state.ReadOnly {
		t.Fatalf("expected a read-only historical buffer, got %q read-only %v",
			document.state.Buffer.String(), document.state.ReadOnly)
	}

	h.clickAndSettle(t, "Git Blame")
	h.waitFor(t, "final-code blame after closing the full gutter", func() bool {
		return !document.blameFull && document.blameRevision == "" && document.blameLoaded
	})
	if document.state.Buffer.String() != "final\n" || document.state.ReadOnly || len(document.blameNewer) != 0 {
		t.Fatalf("closing full mode did not restore final code: %q read-only %v history %d",
			document.state.Buffer.String(), document.state.ReadOnly, len(document.blameNewer))
	}
	if len(document.state.LineAnnotations()) != 0 || len(document.blameInlays) != 1 ||
		!strings.Contains(document.blameInlays[0].Text, "Current change") {
		t.Fatalf("final code does not retain selected-line blame: %q inlays %#v annotations %#v",
			document.state.Buffer.String(), document.blameInlays, document.state.LineAnnotations())
	}
}

func TestCodeBlameNavigatesPreviousRevisionsAndBack(t *testing.T) {
	workingHash := strings.Repeat("c", 40)
	middleHash := strings.Repeat("b", 40)
	initialHash := strings.Repeat("a", 40)
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{
			{Hash: workingHash, Author: "Current Author", Subject: "Current change", Text: "current", PreviousHash: middleHash, PreviousPath: "middle.txt"},
			{Hash: workingHash, Author: "Current Author", Subject: "Current change", Text: "second", PreviousHash: middleHash, PreviousPath: "middle.txt"},
		},
		revisions: map[string]repository.RevisionBlame{
			middleHash + "\x00middle.txt": {
				Content: "middle\n",
				Lines:   []repository.BlameLine{{Hash: middleHash, Author: "Middle Author", Subject: "Middle change", Text: "middle", PreviousHash: initialHash, PreviousPath: "old.txt"}},
			},
			initialHash + "\x00old.txt": {
				Content: "original\n",
				Lines:   []repository.BlameLine{{Hash: initialHash, Author: "Initial Author", Subject: "Initial change", Text: "original"}},
			},
		},
	}
	h, document := openCodeBlameTextDocument(t, session, "current\nsecond\n")
	h.waitFor(t, "working-tree blame before history navigation", func() bool { return document.blameLoaded })
	h.clickAndSettle(t, "Git Blame")
	annotations := document.state.LineAnnotations()
	if len(annotations) != 1 || annotations[0].ActionClick == nil {
		t.Fatalf("working blame has no previous-version action: %#v", annotations)
	}

	annotations[0].ActionClick()
	h.waitFor(t, "the middle revision", func() bool { return document.blameRevision == middleHash })
	if got := document.state.Buffer.String(); got != "middle\n" || !document.state.ReadOnly || currentCodeBlamePath(document) != "middle.txt" {
		t.Fatalf("middle snapshot = %q read-only %v path %q", got, document.state.ReadOnly, currentCodeBlamePath(document))
	}
	if len(document.blameInlays) != 1 || !strings.Contains(document.blameInlays[0].Text, "Middle change") {
		t.Fatalf("middle selected-line blame = %#v", document.blameInlays)
	}
	annotations = document.state.LineAnnotations()
	if len(annotations) != 1 || annotations[0].ActionClick == nil || !session.calls.has("code-blame-revision:"+middleHash+":middle.txt") {
		t.Fatalf("middle revision cannot continue backwards: %#v calls %v", annotations, session.calls.all())
	}

	annotations[0].ActionClick()
	h.waitFor(t, "the initial file addition", func() bool { return document.blameRevision == initialHash })
	annotations = document.state.LineAnnotations()
	if got := document.state.Buffer.String(); got != "original\n" || currentCodeBlamePath(document) != "old.txt" {
		t.Fatalf("initial snapshot = %q path %q", got, currentCodeBlamePath(document))
	}
	if !session.calls.has("code-blame-revision:" + initialHash + ":old.txt") {
		t.Fatalf("initial revision did not follow the rename: %v", session.calls.all())
	}
	if len(annotations) != 1 || annotations[0].ActionClick != nil {
		t.Fatalf("initial file addition still offers an older version: %#v", annotations)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		h.refresh()
		saveScreenshot(t, dir, "code-blame-history-initial", h.tester)
	}

	h.clickAndSettle(t, "Newer blame")
	if document.blameRevision != middleHash || document.state.Buffer.String() != "middle\n" {
		t.Fatalf("newer blame did not restore the middle snapshot: revision %q text %q", document.blameRevision, document.state.Buffer.String())
	}
	h.clickAndSettle(t, "Newer blame")
	if document.blameRevision != "" || document.state.Buffer.String() != "current\nsecond\n" || document.state.ReadOnly || len(document.blameNewer) != 0 {
		t.Fatalf("return to working tree = revision %q text %q read-only %v stack %d",
			document.blameRevision, document.state.Buffer.String(), document.state.ReadOnly, len(document.blameNewer))
	}
	if len(document.blameInlays) != 1 || !strings.Contains(document.blameInlays[0].Text, "Current change") {
		t.Fatalf("working selected-line blame was not restored: %#v", document.blameInlays)
	}
}

func TestCodeBlameRejectsLatePreviousRevisionAfterCancel(t *testing.T) {
	workingHash, initialHash := strings.Repeat("c", 40), strings.Repeat("a", 40)
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{{Hash: workingHash, Author: "Current", Subject: "Current change", Text: "current", PreviousHash: initialHash, PreviousPath: "notes.txt"}},
		revisions: map[string]repository.RevisionBlame{
			initialHash + "\x00notes.txt": {
				Content: "original\n",
				Lines:   []repository.BlameLine{{Hash: initialHash, Author: "Initial", Text: "original"}},
			},
		},
		revisionStarted: started,
		revisionRelease: release,
	}
	h, document := openCodeBlameTextDocument(t, session, "current\n")
	h.waitFor(t, "working blame before cancellation", func() bool { return document.blameLoaded })
	h.clickAndSettle(t, "Git Blame")
	document.state.LineAnnotations()[0].ActionClick()
	<-started
	h.app.openNewerCodeBlame(document)
	close(release)
	h.settle(t)
	if document.blameRevision != "" || document.state.Buffer.String() != "current\n" || document.state.ReadOnly ||
		document.blameNavigationLoading || len(document.blameNewer) != 0 {
		t.Fatalf("late revision replaced the canceled working view: %#v", document)
	}
}

func TestCodeBlamePreviousRevisionFailureKeepsCurrentSnapshot(t *testing.T) {
	workingHash, initialHash := strings.Repeat("c", 40), strings.Repeat("a", 40)
	session := &codeBlameTestSession{
		lines:         []repository.BlameLine{{Hash: workingHash, Author: "Current", Subject: "Current change", Text: "current", PreviousHash: initialHash, PreviousPath: "old.txt"}},
		revisionError: errors.New("history unavailable"),
	}
	h, document := openCodeBlameTextDocument(t, session, "current\n")
	h.waitFor(t, "working blame before failed navigation", func() bool { return document.blameLoaded })
	h.clickAndSettle(t, "Git Blame")
	document.state.LineAnnotations()[0].ActionClick()
	h.waitFor(t, "failed previous version", func() bool { return document.blameNavigationError != "" })
	if document.blameRevision != "" || document.state.Buffer.String() != "current\n" || document.state.ReadOnly ||
		document.blameNavigationLoading || len(document.blameNewer) != 0 {
		t.Fatalf("failed navigation discarded the current snapshot: revision %q text %q", document.blameRevision, document.state.Buffer.String())
	}
	if document.state.LineAnnotations()[0].ActionClick == nil {
		t.Fatal("failed navigation did not restore the previous-version action")
	}
}

func TestCodeBlameRejectsLateLoadAfterDisable(t *testing.T) {
	hash := strings.Repeat("b", 40)
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{
		lines:        []repository.BlameLine{{Hash: hash, Author: "Ada", Date: "2026-01-02", Text: "first"}},
		blameStarted: started,
		blameRelease: release,
	}
	h, document := openCodeBlameDocument(t, session)
	<-started
	// Simulate disabling blame at the document boundary. The toolbar's
	// full-file toggle intentionally no longer performs this disabling.
	document.blameEnabled = false
	document.state.HoverDelay = 0
	invalidateCodeBlame(document)
	close(release)
	h.settle(t)
	if document.blameEnabled || document.blameLoaded || document.blameLoading || len(document.blameInlays) != 0 {
		t.Fatalf("disabled document accepted late blame: %#v", document)
	}
	if document.state.HoverDelay != 0 {
		t.Fatalf("disabled blame retained hover delay %v", document.state.HoverDelay)
	}
}

func TestCodeBlameInvalidatesAfterEditAndPreservesOtherHover(t *testing.T) {
	hash := strings.Repeat("c", 40)
	document := &codeDocument{
		path:  "notes.txt",
		state: &editor.State{Buffer: editor.NewBuffer("first\n"), LineNumbers: editor.LineNumbersOn},
	}
	snapshot := document.state.Buffer.Snapshot()
	document.blameEnabled = true
	document.blameLoaded = true
	document.blameVersion = snapshot.Version()
	document.blameLines = []repository.BlameLine{{Hash: hash, Author: "Ada", Text: "first"}}
	document.blameOffsets = map[int]int{snapshot.LineEnd(0): 0}
	document.blameInlays = []editor.Inlay{{Offset: snapshot.LineEnd(0), Text: "Ada"}}
	document.state.SetInlays(document.blameInlays)

	a := &app{}
	a.code.documents = map[string]*codeDocument{document.path: document}
	called := 0
	document.state.OnHover = func(editor.HoverRequest) { called++ }
	a.configureCodeBlame(document)
	request := editor.HoverRequest{Offset: snapshot.LineEnd(0), Version: snapshot.Version() + 1}
	document.state.OnHover(request)
	if called != 1 {
		t.Fatal("stale blame did not preserve the previous hover handler")
	}

	document.state.Insert("edited\n")
	a.syncCodeBlame(document)
	if document.blameLoaded || len(document.blameInlays) != 0 || len(document.blameOffsets) != 0 {
		t.Fatal("edited document retained stale blame annotations")
	}
	document.state.OnHover(editor.HoverRequest{Offset: snapshot.LineEnd(0), Version: snapshot.Version()})
	if called != 2 {
		t.Fatal("invalidated blame did not fall through to the previous hover handler")
	}
}

func TestCodeBlameRejectsLateCommitDetailsAfterEdit(t *testing.T) {
	hash := strings.Repeat("d", 40)
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{
		lines:         []repository.BlameLine{{Hash: hash, Author: "Ada", Text: "first"}},
		commits:       []repository.Commit{{Hash: hash, ShortHash: "ddddddd", Subject: "Late details"}},
		searchStarted: started,
		searchRelease: release,
	}
	h, document := openCodeBlameDocument(t, session)
	document.blameEnabled = true
	document.blameLoaded = true
	document.blameVersion = document.state.Buffer.Version()
	document.blameLines = append([]repository.BlameLine(nil), session.lines...)
	h.app.openCodeBlameDetails(document, 0)
	<-started
	document.state.Insert("newer\n")
	h.app.syncCodeBlame(document)
	if h.app.codeBlameHover.open {
		t.Fatal("editing the source document left its stale commit dialog open")
	}
	close(release)
	h.settle(t)
	if h.app.codeBlameHover.commit.Hash != "" {
		t.Fatal("edited document accepted late commit details")
	}
}

func TestCodeBlameRejectsLateCommitDetailsAfterClose(t *testing.T) {
	hash := strings.Repeat("d", 40)
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{
		lines:         []repository.BlameLine{{Hash: hash, Author: "Ada", Text: "first"}},
		commits:       []repository.Commit{{Hash: hash, ShortHash: "ddddddd", Subject: "Late details"}},
		searchStarted: started,
		searchRelease: release,
	}
	h, document := openCodeBlameDocument(t, session)
	document.blameEnabled = true
	document.blameLoaded = true
	document.blameVersion = document.state.Buffer.Version()
	document.blameLines = append([]repository.BlameLine(nil), session.lines...)
	h.app.openCodeBlameDetails(document, 0)
	<-started
	h.app.closeCodeBlameDetails()
	close(release)
	h.settle(t)
	if h.app.codeBlameHover.open || h.app.codeBlameHover.commit.Hash != "" || h.app.codeBlameHover.loading {
		t.Fatalf("closed dialog accepted late commit details: %#v", h.app.codeBlameHover)
	}
}

func TestCodeBlameReloadsWhenUndoRestoresSavedBuffer(t *testing.T) {
	hash := strings.Repeat("e", 40)
	session := &codeBlameTestSession{lines: []repository.BlameLine{
		{Hash: hash, Author: "Ada", Text: "first"},
		{Hash: hash, Author: "Ada", Text: "second"},
	}}
	h, document := openCodeBlameDocument(t, session)
	h.waitFor(t, "initial blame", func() bool { return document.blameLoaded })

	document.state.Insert("edited\n")
	h.app.syncCodeBlame(document)
	if document.blameLoaded || document.blameLoading || len(document.blameInlays) != 0 {
		t.Fatal("editing did not invalidate saved-buffer blame")
	}
	if !document.state.Buffer.Undo() || document.state.Buffer.Modified() {
		t.Fatal("undo did not restore the saved buffer")
	}
	h.app.syncCodeBlame(document)
	h.waitFor(t, "blame after undo to saved buffer", func() bool { return document.blameLoaded })
	if len(document.blameInlays) != 1 || !document.blameInlays[0].Trailing {
		t.Fatalf("restored blame annotation = %#v", document.blameInlays)
	}
}

func TestCodeBlameStaleAnnotationsDoNotRepaint(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{blameStarted: started, blameRelease: release}
	document := &codeDocument{path: "notes.txt", state: &editor.State{Buffer: editor.NewBuffer("first\n")}, blameEnabled: true}
	a := newApp(fakeOpener{})
	a.session = session
	a.workspaceTab = sectionCode
	a.code.documents = map[string]*codeDocument{document.path: document}
	a.code.active = document.path
	acknowledged := acknowledgeAsyncPublications(a)

	a.requestCodeBlame(document)
	<-started
	document.generation++
	close(release)
	if <-acknowledged {
		t.Fatal("stale editor blame annotations requested a repaint")
	}
	if document.blameLoaded || len(document.blameLines) != 0 {
		t.Fatal("stale editor blame annotations were installed")
	}
}

func TestCodeBlameStaleCommitDetailsDoNotRepaint(t *testing.T) {
	hash := strings.Repeat("d", 40)
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{
		commits:       []repository.Commit{{Hash: hash, ShortHash: "ddddddd", Subject: "Late details"}},
		searchStarted: started,
		searchRelease: release,
	}
	document := &codeDocument{path: "notes.txt", state: &editor.State{Buffer: editor.NewBuffer("first\n")}, blameEnabled: true}
	document.blameLoaded = true
	document.blameVersion = document.state.Buffer.Version()
	document.blameLines = []repository.BlameLine{{Hash: hash, Text: "first"}}
	a := newApp(fakeOpener{})
	a.session = session
	a.workspaceTab = sectionCode
	a.code.documents = map[string]*codeDocument{document.path: document}
	a.code.active = document.path
	acknowledged := acknowledgeAsyncPublications(a)

	a.openCodeBlameDetails(document, 0)
	<-started
	a.closeCodeBlameDetails()
	close(release)
	if <-acknowledged {
		t.Fatal("stale editor blame commit details requested a repaint")
	}
	if a.codeBlameHover.commit.Hash != "" {
		t.Fatal("stale editor blame commit details were installed")
	}
}

func TestCodeBlameHoverBelongsToOneDocument(t *testing.T) {
	uncommitted := strings.Repeat("0", 40)
	newDocument := func(path string) *codeDocument {
		state := &editor.State{Buffer: editor.NewBuffer("first\n")}
		return &codeDocument{
			path: path, state: state, blameEnabled: true, blameLoaded: true,
			blameVersion: state.Buffer.Version(),
			blameLines:   []repository.BlameLine{{Hash: uncommitted, Text: "first"}},
		}
	}
	first, second := newDocument("first.txt"), newDocument("second.txt")
	a := &app{}
	a.code.documents = map[string]*codeDocument{first.path: first, second.path: second}
	a.openCodeBlameDetails(first, 0)
	a.openCodeBlameDetails(second, 0)
	if !a.codeBlameHover.open || a.codeBlameHover.source != second || a.codeBlameHover.path != second.path {
		t.Fatalf("replacement blame hover = %#v", a.codeBlameHover)
	}
	a.closeCodeBlameDetailsFor(first)
	if !a.codeBlameHover.open || a.codeBlameHover.source != second {
		t.Fatal("closing the previous document dismissed the current document's hover")
	}
}

func TestCodeBlameCardLoadsMessageFilesAndExactTotals(t *testing.T) {
	hash := strings.Repeat("c", 40)
	session := &codeBlameTestSession{
		lines:   []repository.BlameLine{{Hash: hash, Author: "Ada Lovelace", Current: true, UnixTimestamp: timeNow() - 3*86400, Subject: "Improve server errors", Text: "first"}},
		commits: []repository.Commit{{Hash: hash, Subject: "Improve server errors", AuthorName: "Ada Lovelace", AuthorEmail: "ada@example.com", UnixTimestamp: timeNow() - 3*86400, Parents: []string{strings.Repeat("d", 40)}, Tags: []string{"v2.0"}}},
		message: &repository.CommitMessage{Summary: "Improve server errors", Description: "Include the original error for better debugging."},
		files: []repository.CommitFile{
			{Path: "server/server.go", LinesAdded: 2, LinesDeleted: 1},
			{Path: "server/config.go", PreviousPath: "old/config.go", LinesAdded: 4},
			{Path: "docs/server.md", LinesAdded: 12, LinesDeleted: 3},
		},
	}
	h, document := openCodeBlameDocument(t, session)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.snapshot.HeadHash = hash
	h.app.openCodeBlameDetails(document, 0)
	h.waitFor(t, "rich commit details", func() bool { return !h.app.codeBlameHover.loading })
	h.refresh()
	showBlameFiles(t, h)
	if h.app.codeBlameHover.filesCollapsed || !h.app.codeBlameHover.infoExpanded {
		t.Fatal("the changed files and More info both default to open")
	}
	if bounds, ok := h.tester.Find("Changed files"); !ok || bounds.H != codeBlameFilesHeight {
		t.Fatalf("file list does not retain its fixed height: %+v", bounds)
	}
	for _, text := range []string{"Improve server errors", "Include the original error for better debugging.", "You", "v2.0", "Changes in this commit (3)", "server/server.go", "old/config.go → server/config.go", "+18", "−4"} {
		if !h.tester.HasText(text) {
			t.Errorf("card missing %q: %v", text, h.texts())
		}
	}
	if err := h.tester.Click("Changes in this commit (3)"); err != nil {
		t.Fatal(err)
	}
	if h.tester.HasText("server/server.go") || !h.tester.HasText("+18") {
		t.Fatal("collapsing files lost totals or retained file rows")
	}
	if err := h.tester.Click("Changes in this commit (3)"); err != nil {
		t.Fatal(err)
	}
	if !h.tester.HasText("ada@example.com") || !h.tester.HasText("ddddddd") {
		t.Fatal("expanded metadata missing author or parent")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "blame-commit-card-editor", h.tester)
	}
}

func TestCodeBlameCardKeepsPartialDetailsOnReadFailure(t *testing.T) {
	for _, part := range []string{"message", "files"} {
		t.Run(part, func(t *testing.T) {
			hash := strings.Repeat("c", 40)
			session := &codeBlameTestSession{
				lines:   []repository.BlameLine{{Hash: hash, Author: "Ada", Text: "first"}},
				commits: []repository.Commit{{Hash: hash, Subject: "Keep the commit visible"}},
			}
			if part == "message" {
				session.messageError = errors.New("message unavailable")
			} else {
				session.filesError = errors.New("files unavailable")
			}
			h, document := openCodeBlameDocument(t, session)
			h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
			h.app.openCodeBlameDetails(document, 0)
			h.waitFor(t, "partial details", func() bool { return !h.app.codeBlameHover.loading })
			h.refresh()
			showBlameFiles(t, h)
			if h.app.codeBlameHover.commit.Hash != hash || !h.tester.HasText(part+" unavailable") {
				t.Fatal("partial failure discarded the commit or error")
			}
			if part == "message" && !h.tester.HasText("Changes in this commit (2)") {
				t.Fatal("message failure discarded files")
			}
			if part == "files" && (!h.tester.HasText("Existing body") || h.tester.HasText("Changes in this commit (0)")) {
				t.Fatal("file failure lost body or presented a false empty commit")
			}
		})
	}
}

func TestCodeBlameRejectsLateFileDetailsAfterClose(t *testing.T) {
	hash := strings.Repeat("c", 40)
	session := &codeBlameTestSession{
		lines:        []repository.BlameLine{{Hash: hash, Text: "first"}},
		commits:      []repository.Commit{{Hash: hash, Subject: "Old commit"}},
		filesStarted: make(chan struct{}), filesRelease: make(chan struct{}),
	}
	h, document := openCodeBlameDocument(t, session)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.openCodeBlameDetails(document, 0)
	h.waitFor(t, "the commit details", func() bool { return !h.app.codeBlameHover.loading })
	h.refresh()
	completed := make(chan bool, 1)
	updateChanged := h.app.updateChanged
	h.app.updateChanged = func(fn func() bool) {
		updateChanged(func() bool {
			changed := fn()
			completed <- changed
			return changed
		})
	}
	if err := h.tester.Click("Show changed files"); err != nil {
		t.Fatal(err)
	}
	<-session.filesStarted
	h.app.closeCodeBlameDetails()
	close(session.filesRelease)
	h.waitFor(t, "late file detail publication", func() bool {
		select {
		case changed := <-completed:
			if changed {
				t.Error("stale file details requested a repaint")
			}
			return true
		default:
			return false
		}
	})
	if h.app.codeBlameHover.open || h.app.codeBlameHover.filesLoaded {
		t.Fatal("closed card accepted late file details")
	}
}

func TestCodeBlameCardFitsSmallWindowsAndLargeFonts(t *testing.T) {
	for _, size := range []struct {
		width, height int
		font          float32
	}{{720, 680, 14}, {360, 320, 20}} {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			a := newApp(fakeOpener{})
			a.codeBlameHover = codeBlameHoverState{
				open: true, path: "server/server.go", line: 42,
				blame:       repository.BlameLine{Hash: strings.Repeat("a", 40), Current: true, UnixTimestamp: timeNow() - 3*86400},
				commit:      repository.Commit{Subject: "Improve server errors", AuthorName: "Ada Lovelace", AuthorEmail: "ada@example.com", Parents: []string{strings.Repeat("b", 40)}},
				description: "Include the original error for better debugging.", filesLoaded: true, infoExpanded: true,
			}
			for i := 0; i < 30; i++ {
				a.codeBlameHover.files = append(a.codeBlameHover.files, repository.CommitFile{Path: fmt.Sprintf("server/very-long-folder-name/config-%02d.go", i), LinesAdded: i, LinesDeleted: 1})
			}
			tt := ui.NewTester(func() {
				c := ui.Current()
				theme := *c.Theme()
				theme.FontSize = size.font
				// TODO(mygo 1.0): ui.Themed takes a signal in 1.0, not a pointer: keep theme in a *ui.Signal and pass it
				ui.Themed(&theme).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Background(style.Palette.Background)).Children(func() {
						ui.Column().Style(style.Padding(8), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(10)).Children(func() { a.codeBlameDetailsCard() })
					})
				})
			}, float32(size.width), float32(size.height))
			t.Cleanup(tt.Close)
			for _, label := range []string{"Copy commit hash", "Open in History", "Changes in this commit (30)"} {
				bounds, ok := tt.Find(label)
				if !ok || bounds.X < 0 || bounds.Y < 0 || bounds.X+bounds.W > float32(size.width) || bounds.Y+bounds.H > float32(size.height) {
					t.Fatalf("%s outside viewport: %+v", label, bounds)
				}
			}
			if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
				saveScreenshot(t, dir, fmt.Sprintf("blame-card-%dx%d-light", size.width, size.height), tt)
				tt.SetDark(true)
				saveScreenshot(t, dir, fmt.Sprintf("blame-card-%dx%d-dark", size.width, size.height), tt)
			}
			// Scroll over the header, outside the nested file list, to reach
			// metadata even when large text makes the entire card overflow.
			tt.Scroll(ui.Point{X: 40, Y: 50}, 0, 1600)
			tt.Frame()
			bounds, ok := tt.Find("server/server.go:42")
			if !ok || bounds.Y < 0 || bounds.Y+bounds.H > float32(size.height) {
				t.Fatalf("card footer remains unreachable after scrolling: %+v", bounds)
			}
			a.codeBlameHover.token++ // a newly opened card starts at its author header
			redraw()
			tt.Frame()
			bounds, ok = tt.Find("Copy commit hash")
			if !ok || bounds.Y < 0 || bounds.Y+bounds.H > float32(size.height) {
				t.Fatalf("new card retained the old scroll position: %+v", bounds)
			}
		})
	}
}

func TestCodeBlameFileListHasFixedHeightAndScrollsIndependently(t *testing.T) {
	a := newApp(fakeOpener{})
	a.codeBlameHover = codeBlameHoverState{
		open: true, path: "server/server.go", line: 42,
		blame:       repository.BlameLine{Hash: strings.Repeat("a", 40)},
		commit:      repository.Commit{Subject: "Improve server errors", AuthorName: "Ada", AuthorEmail: "ada@example.com", UnixTimestamp: timeNow() - 86400},
		filesLoaded: true, infoExpanded: true,
	}
	for i := 0; i < 30; i++ {
		a.codeBlameHover.files = append(a.codeBlameHover.files, repository.CommitFile{Path: fmt.Sprintf("server/file-%02d.go", i)})
	}
	a.codeBlameHover.files[0].LinesAdded = 1100
	a.codeBlameHover.files[0].LinesDeleted = 10
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Background(style.Palette.Background)).Children(func() {
			ui.Column().Style(style.Padding(8), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(10)).Children(func() { a.codeBlameDetailsCard() })
		})
	}, 720, 780)
	t.Cleanup(tt.Close)
	list, ok := tt.Find("Changed files")
	if !ok || list.H != codeBlameFilesHeight {
		t.Fatalf("file list height = %+v, want %v", list, codeBlameFilesHeight)
	}
	info, _ := tt.Find("More info")
	insertions, _ := tt.Find("Insertions")
	if !tt.HasText("+1100") || !tt.HasText("−10") || !tt.HasText("Deletions") {
		t.Fatal("exact commit totals missing")
	}
	tt.Scroll(ui.Point{X: list.X + list.W/2, Y: list.Y + list.H/2}, 0, 2400)
	tt.Frame()
	last, ok := tt.Find("server/file-29.go")
	if !ok || last.Y < list.Y || last.Y+last.H > list.Y+list.H {
		t.Fatalf("last file is not reachable inside its scroll region: %+v list %+v", last, list)
	}
	afterInfo, _ := tt.Find("More info")
	afterInsertions, _ := tt.Find("Insertions")
	if afterInfo != info || afterInsertions != insertions {
		t.Fatal("scrolling files moved the metadata or commit totals")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "blame-fixed-file-list-scrolled", tt)
	}
	a.codeBlameHover.files = a.codeBlameHover.files[:1]
	tt.Frame()
	shortList, _ := tt.Find("Changed files")
	shortInfo, _ := tt.Find("More info")
	if shortList.H != codeBlameFilesHeight || shortInfo != info {
		t.Fatalf("one file changed the fixed layout: list %+v info %+v, want %+v", shortList, shortInfo, info)
	}
}

func TestCodeBlameCardFitsExpandedContentWithinWindow(t *testing.T) {
	a := newApp(fakeOpener{})
	a.codeBlameHover = codeBlameHoverState{
		open: true, path: "server/server.go", line: 42,
		blame:       repository.BlameLine{Hash: strings.Repeat("a", 40)},
		commit:      repository.Commit{Subject: "Improve server errors", AuthorName: "Ada", AuthorEmail: "ada@example.com", Parents: []string{strings.Repeat("b", 40)}, UnixTimestamp: timeNow() - 86400},
		description: strings.Repeat("Explain another part of the server change.\n", 16),
		filesLoaded: true, infoExpanded: true,
		files: []repository.CommitFile{{Path: "server/server.go", LinesAdded: 1100, LinesDeleted: 10}},
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Background(style.Palette.Background)).Children(func() {
			ui.Column().Style(style.Padding(8), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(10)).Children(func() { a.codeBlameDetailsCard() })
		})
	}, 720, 1000)
	t.Cleanup(tt.Close)
	card, ok := tt.Find("Commit details")
	if !ok || card.H <= 0 || card.Y < 0 || card.Y+card.H > 1000 {
		t.Fatalf("expanded card does not fit within the window: %+v", card)
	}
	for _, label := range []string{"Copy commit hash", "Changed files", "Insertions", "Deletions", "server/server.go:42"} {
		bounds, ok := tt.Find(label)
		if !ok || bounds.Y < card.Y || bounds.Y+bounds.H > card.Y+card.H || bounds.Y+bounds.H > 1000 {
			t.Fatalf("%s is not visible without scrolling: %+v card %+v", label, bounds, card)
		}
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "blame-expanded-card-full-height", tt)
	}
}

func TestCodeBlameNativeGoHoverFitsAndPrioritizesCurrentFile(t *testing.T) {
	for _, tc := range []struct {
		width, height int
		font          float64
		line          int
	}{{1280, 800, 13, 0}, {1280, 1000, 18, 0}, {900, 900, 16, 0}, {1280, 800, 13, 16}} {
		t.Run(fmt.Sprintf("%dx%d-font%.0f-line%d", tc.width, tc.height, tc.font, tc.line), func(t *testing.T) {
			h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{"main.go": "package main\n" + strings.Repeat("// source line\n", 40)}, func(method string, _ any, result func(json.RawMessage, error)) {
				if method == "textDocument/hover" {
					result(json.RawMessage(`{"contents":{"kind":"plaintext","value":"Language-server documentation"}}`), nil)
				}
			})
			h.app.settings.FontSize = tc.font
			h.tester.Resize(float32(tc.width), float32(tc.height))
			hash := strings.Repeat("9", 40)
			subject := "Add expandable branch views and refresh bilingual documentation with complete descriptions"
			session := &codeBlameTestSession{
				fakeSession: fakeSession{calls: &callRecorder{}},
				lines:       []repository.BlameLine{{Hash: hash, Author: "JakeZT", AuthorEmail: "author@example.com", Subject: subject, Current: true, Text: "package main"}},
				commits:     []repository.Commit{{Hash: hash, Subject: subject, AuthorName: "JakeZT", AuthorEmail: "author@example.com", UnixTimestamp: timeNow() - 7*86400, Parents: []string{strings.Repeat("7", 40)}}},
				message:     &repository.CommitMessage{Summary: subject},
			}
			for i := 0; i < 21; i++ {
				session.files = append(session.files, repository.CommitFile{Path: fmt.Sprintf("internal/app/a-very-long-directory-name/changed-file-%02d_test.go", i)})
			}
			session.files[17] = repository.CommitFile{Path: "main.go", LinesAdded: 1100, LinesDeleted: 10}
			first := session.lines[0]
			for len(session.lines) < 41 {
				line := first
				line.Text = "// source line"
				session.lines = append(session.lines, line)
			}
			h.app.session = session
			document.state.GoTo(editor.Pos{Line: tc.line})
			h.app.requestCodeBlame(document)
			h.waitFor(t, "Go working-tree blame", func() bool { return document.blameLoaded })
			document.state.GoTo(editor.Pos{Line: tc.line})
			h.app.syncCodeBlameActiveLine(document)
			h.refresh()
			snapshot := document.state.Buffer.Snapshot()
			document.state.OnHover(editor.HoverRequest{Offset: snapshot.LineEnd(tc.line), Version: snapshot.Version()})
			h.waitFor(t, "native Go blame card", func() bool { return h.app.codeBlameHover.open && !h.app.codeBlameHover.loading })
			h.refresh()
			showBlameFiles(t, h)
			panel, ok := h.tester.AccessByRole(ui.RoleTooltip, "")
			if !ok {
				t.Fatal("native editor hover not shown")
			}
			if panel.Bounds.Y < 0 || panel.Bounds.Y+panel.Bounds.H > float32(tc.height) {
				t.Fatalf("hover outside window: %+v", panel.Bounds)
			}
			for _, label := range []string{"Copy commit hash", "Open in History", "Insertions", "Deletions", "+1100", "−10", fmt.Sprintf("main.go:%d", tc.line+1)} {
				bounds, ok := h.tester.Find(label)
				if !ok || bounds.X < panel.Bounds.X || bounds.X+bounds.W > panel.Bounds.X+panel.Bounds.W || bounds.Y < panel.Bounds.Y || bounds.Y+bounds.H > panel.Bounds.Y+panel.Bounds.H {
					t.Fatalf("%s clipped by native hover: %+v panel %+v", label, bounds, panel.Bounds)
				}
			}
			title, ok := h.tester.Find(subject)
			if !ok || title.W > panel.Bounds.W-24+0.5 || title.H < float32(tc.font)*2 {
				t.Fatalf("long subject did not wrap inside the card: %+v", title)
			}
			current, ok := h.tester.Find("Current file: main.go")
			next, found := h.tester.Find(session.files[0].Path)
			if !ok || !found || current.Y >= next.Y {
				t.Fatalf("current file was not placed first: %+v %+v", current, next)
			}

			photo := h.tester.Image()
			sample := func(r ui.Rect) color.RGBA {
				return color.RGBAModel.Convert(photo.At(int(r.X+3), int(r.Y+r.H/2))).(color.RGBA)
			}
			if sample(current) == sample(next) {
				t.Fatal("current file has no distinct background")
			}
			if document.hoverScroll != nil && document.hoverScroll.MaxY() != 0 {
				t.Fatalf("blame still inherits the LSP scroller: %+v", document.hoverScroll)
			}
			if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
				saveScreenshot(t, dir, fmt.Sprintf("native-go-blame-%dx%d-font%.0f-line%d", tc.width, tc.height, tc.font, tc.line), h.tester)
			}
			// Returning to symbol hover must still use the document's LSP renderer.
			document.state.OnHover(editor.HoverRequest{Offset: 1, Version: snapshot.Version()})
			h.waitFor(t, "language hover after blame", func() bool {
				return document.hoverState != nil && document.hoverState.Buffer.String() == "Language-server documentation"
			})
			if h.app.codeBlameHover.open {
				t.Fatal("symbol hover retained the blame card")
			}
		})
	}
}

func TestCodeBlameCurrentFileMatchesHistoricalAndRenamedPaths(t *testing.T) {
	for _, tc := range []struct {
		name, current, historical string
		files                     []repository.CommitFile
		want                      int
	}{
		{"working path", "current.go", "", []repository.CommitFile{{Path: "other.go"}, {Path: "current.go"}}, 1},
		{"historical path", "new.go", "old.go", []repository.CommitFile{{Path: "other.go"}, {Path: "old.go"}}, 1},
		{"rename in commit", "latest.go", "old.go", []repository.CommitFile{{Path: "other.go"}, {Path: "renamed.go", PreviousPath: "old.go"}}, 1},
		{"no matching file", "missing.go", "", []repository.CommitFile{{Path: "other.go"}}, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hover := codeBlameHoverState{path: tc.current, blame: repository.BlameLine{CommitPath: tc.historical}, files: tc.files}
			if got := codeBlameCurrentFileIndex(&hover); got != tc.want {
				t.Fatalf("current file = %d, want %d", got, tc.want)
			}
		})
	}
}

// codeBlameCountSession reports how many files the commit changed, and counts
// how many times the files and their line counts were read.
type codeBlameCountSession struct {
	*codeBlameTestSession
	count int
	reads atomic.Int32
	// countRelease, when set, holds the count back, and countErr makes it fail,
	// as a commit with too many files to count in time does.
	countRelease chan struct{}
	countErr     error
	counted      atomic.Int32
}

func (s *codeBlameCountSession) CommitFileCount(ctx context.Context, _ repository.Commit) (int, error) {
	if s.countRelease != nil {
		select {
		case <-s.countRelease:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	if s.countErr != nil {
		return 0, s.countErr
	}
	return s.count, nil
}

// CommitFilesCapped lists a big commit's first paths only, as the real session does.
func (s *codeBlameCountSession) CommitFilesCapped(ctx context.Context, commit repository.Commit) ([]repository.CommitFile, bool, error) {
	if s.count > repository.LargeCommitFileLimit {
		files := make([]repository.CommitFile, repository.LargeCommitFileLimit)
		for i := range files {
			files[i] = repository.CommitFile{Path: fmt.Sprintf("bulk/file-%04d.txt", i), Status: "A"}
		}
		return files, true, nil
	}
	files, err := s.CommitFiles(ctx, commit)
	return files, false, err
}

// CommitFileStats counts how often the lines were counted.
func (s *codeBlameCountSession) CommitFileStats(context.Context, repository.Commit) (map[string]repository.CommitLineCount, error) {
	s.counted.Add(1)
	return map[string]repository.CommitLineCount{"one.txt": {Added: 1}, "two.txt": {Added: 2}}, nil
}

func (s *codeBlameCountSession) CommitFiles(ctx context.Context, commit repository.Commit) ([]repository.CommitFile, error) {
	s.reads.Add(1)
	return s.codeBlameTestSession.CommitFiles(ctx, commit)
}

func blameCountFixture(t *testing.T, count int) (*harness, *codeBlameCountSession) {
	t.Helper()
	hash := strings.Repeat("c", 40)
	base := &codeBlameTestSession{
		lines:   []repository.BlameLine{{Hash: hash, Author: "Ada", Subject: "Big import", Text: "first"}},
		commits: []repository.Commit{{Hash: hash, Subject: "Big import", AuthorName: "Ada", AuthorEmail: "ada@example.com", UnixTimestamp: timeNow() - 86400}},
		message: &repository.CommitMessage{Summary: "Big import"},
		files:   []repository.CommitFile{{Path: "one.txt", LinesAdded: 1}, {Path: "two.txt", LinesAdded: 2}},
	}
	session := &codeBlameCountSession{codeBlameTestSession: base, count: count}
	h, document := openCodeBlameDocument(t, base)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.session = session
	h.app.openCodeBlameDetails(document, 0)
	h.waitFor(t, "the commit details", func() bool { return !h.app.codeBlameHover.loading })
	h.waitFor(t, "the file count", func() bool { return !h.app.codeBlameHover.filesCounting })
	h.refresh()
	return h, session
}

// A commit of up to 100 files lists them, and counts their lines, by itself.
func TestCodeBlameCardLoadsASmallCommitsFilesByItself(t *testing.T) {
	h, session := blameCountFixture(t, codeBlameAutoLoadFiles)
	h.waitFor(t, "the files", func() bool { return h.app.codeBlameHover.filesLoaded })
	h.waitFor(t, "the line counts", func() bool { return h.app.codeBlameHover.linesCounted })
	h.refresh()
	if h.tester.HasText("Show changed files") || !h.tester.HasText("one.txt") || !h.tester.HasText("+1") {
		t.Fatalf("the files were not listed by themselves: %q", h.texts())
	}
	if session.reads.Load() != 1 {
		t.Fatalf("the files were read %d times, want once", session.reads.Load())
	}
}

// A bigger commit says how many files it changed and waits: nothing is read
// until the user asks.
func TestCodeBlameCardWaitsForAClickOnAMoreThanAHundredFiles(t *testing.T) {
	h, session := blameCountFixture(t, codeBlameAutoLoadFiles+1)
	if !h.tester.HasText("Changed files") || !h.tester.HasText("101") || !h.tester.HasText("Show changed files") {
		t.Fatalf("the card shows no count badge and button: %q", h.texts())
	}
	time.Sleep(50 * time.Millisecond)
	if h.app.codeBlameHover.filesLoaded || session.reads.Load() != 0 {
		t.Fatalf("the files were read without being asked: loaded=%v reads=%d", h.app.codeBlameHover.filesLoaded, session.reads.Load())
	}
	showBlameFiles(t, h)
	if h.tester.HasText("Show changed files") || !h.tester.HasText("one.txt") {
		t.Fatalf("the click did not list the files: %q", h.texts())
	}
	if session.reads.Load() != 1 {
		t.Fatalf("the files were read %d times, want once", session.reads.Load())
	}
}

// A commit of more than 500 files lists the first 500, with no line counts, and
// says there are more.
func TestCodeBlameCardListsOnlyTheFirstFiveHundredOfABigCommit(t *testing.T) {
	h, session := blameCountFixture(t, 1200)
	if !h.tester.HasText("1200") || !h.tester.HasText("Only the first 500 of 1200 files are listed, and their lines are not counted.") {
		t.Fatalf("the card does not warn about a big commit: %q", h.texts())
	}
	showBlameFiles(t, h)
	hover := h.app.codeBlameHover
	if !hover.filesLarge || len(hover.files) != 500 || hover.statsLoading {
		t.Fatalf("large=%v files=%d counting=%v, want 500 files and no line counts", hover.filesLarge, len(hover.files), hover.statsLoading)
	}
	if session.counted.Load() != 0 {
		t.Fatal("the lines of a huge commit were counted")
	}
	if h.tester.HasText("+0") || h.tester.HasText("−0") {
		t.Fatalf("lines that were never counted are shown as zeros: %q", h.texts())
	}
	if !h.tester.HasText("Only the first 500 of 1200 files are listed, and their lines are not counted.") {
		t.Fatalf("the list does not say there are more: %q", h.texts())
	}
}

// Once the pointer leaves the card the editor drops it, and what it was reading
// stops at once.
func TestCodeBlameCardStopsItsWorkWhenTheEditorDropsIt(t *testing.T) {
	h, _ := blameCountFixture(t, 3)
	if !h.app.codeBlameHover.open {
		t.Fatal("the card is not open")
	}
	if h.app.codeBlameHover.cancel == nil {
		t.Fatal("the card has nothing to cancel")
	}
	// The editor drops its hover when the pointer has left it, without a word.
	h.app.codeBlameHover.source.state.ShowHover(-1, -1, "", nil)
	h.refresh()
	h.refresh()
	if h.app.codeBlameHover.open || h.app.codeBlameHover.cancel != nil {
		t.Fatalf("the card is still open after the editor dropped it: open=%v", h.app.codeBlameHover.open)
	}
}

// The description is Markdown, drawn by the toolkit's renderer, and an icon
// beside it swaps to the source and back. Both forms are selectable text.
func TestCodeBlameCardRendersTheDescriptionAsMarkdownWithARawToggle(t *testing.T) {
	hash := strings.Repeat("c", 40)
	base := &codeBlameTestSession{
		lines:   []repository.BlameLine{{Hash: hash, Author: "Ada", Subject: "Docs", Text: "first"}},
		commits: []repository.Commit{{Hash: hash, Subject: "Docs", AuthorName: "Ada", AuthorEmail: "ada@example.com", UnixTimestamp: timeNow() - 86400}},
		message: &repository.CommitMessage{Summary: "Docs", Description: "Use **bold words** here."},
	}
	h, document := openCodeBlameDocument(t, base)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.openCodeBlameDetails(document, 0)
	h.waitFor(t, "the commit details", func() bool { return !h.app.codeBlameHover.loading })
	h.refresh()
	if h.tester.HasText("**bold words**") || !h.tester.HasText("bold words") {
		t.Fatalf("the description was not rendered as Markdown: %q", h.texts())
	}
	if err := h.tester.Click("Show raw commit message"); err != nil {
		t.Fatalf("the card has no raw Markdown button: %v", err)
	}
	h.refresh()
	if !h.app.codeBlameHover.descriptionRaw || !h.tester.HasText("Use **bold words** here.") {
		t.Fatalf("the raw source is not shown: %q", h.texts())
	}
	if err := h.tester.Click("Show rendered commit message"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.codeBlameHover.descriptionRaw {
		t.Fatal("the button did not go back to the rendered text")
	}
}

// The loading line sits in the middle of the card.
func TestCodeBlameCardCentersItsLoadingLine(t *testing.T) {
	hash := strings.Repeat("c", 40)
	base := &codeBlameTestSession{
		lines:         []repository.BlameLine{{Hash: hash, Author: "Ada", Subject: "Docs", Text: "first"}},
		commits:       []repository.Commit{{Hash: hash, Subject: "Docs", AuthorName: "Ada", UnixTimestamp: timeNow() - 86400}},
		searchRelease: make(chan struct{}),
	}
	h, document := openCodeBlameDocument(t, base)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.openCodeBlameDetails(document, 0)
	h.refresh()
	loading, found := h.tester.Find("Loading commit details…")
	panel, panelFound := h.tester.AccessByRole(ui.RoleTooltip, "")
	if !found || !panelFound {
		t.Fatalf("no loading line or card: found=%v card=%v %q", found, panelFound, h.texts())
	}
	// The spinner and its text are one centered pair: the text's middle sits
	// to the right of the card's middle by about half the spinner, never at
	// the card's left edge where an unaligned row would put it.
	middle := panel.Bounds.X + panel.Bounds.W/2
	if textMiddle := loading.X + loading.W/2; textMiddle < middle-10 || textMiddle > middle+40 {
		t.Fatalf("the loading line is not centered: text middle %.0f, card middle %.0f (card %+v, text %+v)",
			textMiddle, middle, panel.Bounds, loading)
	}
	close(base.searchRelease)
}

// Until the files are asked for the section is only its header: no empty area
// is kept below it for the list.
func TestCodeBlameFilesSectionIsCollapsedToItsHeaderUntilAsked(t *testing.T) {
	h, _ := blameCountFixture(t, codeBlameAutoLoadFiles+1)
	button, found := h.tester.Find("Show changed files")
	if !found {
		t.Fatalf("no button: %q", h.texts())
	}
	more, found := h.tester.Find("More info")
	if !found {
		t.Fatal("no More info row")
	}
	// The next section starts right below the header's button, not a list's
	// height further down.
	if gap := more.Y - (button.Y + button.H); gap > 40 {
		t.Fatalf("%.0f of empty space under the collapsed files section", gap)
	}
	if h.tester.HasText("Files are listed only when you ask.") {
		t.Fatal("the empty placeholder is still shown")
	}
}

// The card shows its details at once; counting the files, which reads every
// changed path, follows on its own and never holds the card back.
func TestCodeBlameCardShowsItsDetailsBeforeTheFilesAreCounted(t *testing.T) {
	hash := strings.Repeat("c", 40)
	base := &codeBlameTestSession{
		lines:   []repository.BlameLine{{Hash: hash, Author: "Ada", Subject: "Huge import", Text: "first"}},
		commits: []repository.Commit{{Hash: hash, Subject: "Huge import", AuthorName: "Ada", AuthorEmail: "ada@example.com", UnixTimestamp: timeNow() - 86400}},
		message: &repository.CommitMessage{Summary: "Huge import"},
	}
	session := &codeBlameCountSession{codeBlameTestSession: base, count: 120000, countRelease: make(chan struct{})}
	h, document := openCodeBlameDocument(t, base)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.session = session
	h.app.openCodeBlameDetails(document, 0)
	h.waitFor(t, "the commit details", func() bool { return !h.app.codeBlameHover.loading })
	h.refresh()
	if h.tester.HasText("Loading commit details…") {
		t.Fatal("the card still says it is loading its details while the files are being counted")
	}
	if !h.tester.HasText("Counting files…") || !h.tester.HasText("Show changed files") {
		t.Fatalf("no separate counting line and button: %q", h.texts())
	}
	if session.reads.Load() != 0 {
		t.Fatal("the files were read while counting")
	}
	close(session.countRelease)
	h.waitFor(t, "the count", func() bool { return h.app.codeBlameHover.fileCount == 120000 })
	h.refresh()
	if !h.tester.HasText("120000") || h.tester.HasText("Counting files…") {
		t.Fatalf("the count did not replace the counting line: %q", h.texts())
	}
}

// A count that takes too long gives up and says so; the files still list on request.
func TestCodeBlameCardSaysWhenThereAreTooManyFilesToCount(t *testing.T) {
	base := &codeBlameTestSession{
		lines:   []repository.BlameLine{{Hash: strings.Repeat("c", 40), Author: "Ada", Text: "first"}},
		commits: []repository.Commit{{Hash: strings.Repeat("c", 40), Subject: "Huge import", AuthorName: "Ada", UnixTimestamp: timeNow() - 86400}},
		message: &repository.CommitMessage{Summary: "Huge import"},
	}
	session := &codeBlameCountSession{codeBlameTestSession: base, count: 5, countErr: context.DeadlineExceeded}
	h, document := openCodeBlameDocument(t, base)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.session = session
	h.app.openCodeBlameDetails(document, 0)
	h.waitFor(t, "the commit details", func() bool { return !h.app.codeBlameHover.loading })
	h.waitFor(t, "giving up the count", func() bool { return h.app.codeBlameHover.fileCountUnknown })
	h.refresh()
	if !h.tester.HasText("Too many to count") || !h.tester.HasText("Show changed files") {
		t.Fatalf("the card does not say the files are too many to count: %q", h.texts())
	}
}

// While the details load the card is as tall as its content: no empty space is
// kept below it for what has not arrived.
func TestCodeBlameCardKeepsNoEmptySpaceWhileLoading(t *testing.T) {
	hash := strings.Repeat("c", 40)
	base := &codeBlameTestSession{
		lines:         []repository.BlameLine{{Hash: hash, Author: "Ada", Subject: "Docs", Text: "first"}},
		commits:       []repository.Commit{{Hash: hash, Subject: "Docs", AuthorName: "Ada", UnixTimestamp: timeNow() - 86400}},
		searchRelease: make(chan struct{}),
	}
	h, document := openCodeBlameDocument(t, base)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.openCodeBlameDetails(document, 0)
	h.refresh()
	card, found := h.tester.AccessByRole(ui.RoleTooltip, "")
	if !found {
		t.Fatal("the card is not shown")
	}
	last, found := h.tester.Find("notes.txt:1")
	if !found {
		t.Fatalf("the card's last line is missing: %q", h.texts())
	}
	// Only the card's padding lies below its last line.
	if gap := card.Bounds.Y + card.Bounds.H - (last.Y + last.H); gap > 24 {
		t.Fatalf("%.0f of empty space under the loading card's last line (card %+v, line %+v)", gap, card.Bounds, last)
	}
	close(base.searchRelease)
}

package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A minimized window lets go of what its page read, and does not read it again
// until it is back, though other windows go on.
func TestMinimizedWindowGivesUpItsPage(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.setWorkspaceTab(sectionCode)
	w.until("the files", func() bool { return a.code.filesLoaded })
	a.openCodeFile("one.txt", 0)
	w.until("the file", func() bool { return a.activeCodeDocument() != nil && a.activeCodeDocument().loaded })
	w.frame()
	document := a.activeCodeDocument()
	document.state.Insert("unsaved ")
	a.code.searchQuery, a.code.searchResults = "x", []flit.Match{{}}
	a.focusPane("code-editor")
	w.until("the editor has the keyboard", func() bool { return a.focusedKeyboardPane() == "code-editor" })

	a.commitDiffHash, a.commitDiffState = "c", &editor.DiffState{}
	w.s.setWindowActivity(windowHidden)
	for range 5 {
		w.frame()
	}
	if !a.putAway || a.commitDiffState != nil || a.keyboardHandles["code-editor"] != nil {
		t.Fatalf("away %v, diff %v, editor built %v", a.putAway, a.commitDiffState, a.keyboardHandles["code-editor"] != nil)
	}
	if len(a.code.searchResults) != 1 {
		t.Error("the results of the search are gone")
	}

	w.s.setWindowActivity(windowForeground)
	w.until("the editor is back with the keyboard", func() bool { return a.focusedKeyboardPane() == "code-editor" })
	if a.putAway || a.activeCodeDocument() != document || !codeDocumentModified(document) {
		t.Error("the unsaved text is gone")
	}
}

// The diff a minimized window showed is read again as it comes back, not before.
func TestMinimizedWindowReadsItsDiffAgain(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.setWorkspaceTab(sectionHistory)
	w.until("a commit's diff", func() bool { return a.commitDiffState != nil })
	w.s.setWindowActivity(windowHidden)
	for range 5 {
		w.frame()
	}
	if a.commitDiffState != nil || a.commitDiffLoading {
		t.Fatal("the diff was read for a window nobody sees")
	}
	w.s.setWindowActivity(windowBackground)
	w.until("the diff again", func() bool { return a.commitDiffState != nil })
}

// What the user has under way stays: a dialog with what it is over, and terminals.
func TestMinimizedWindowKeepsWhatIsUnderWay(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.showTagForm = true
	w.s.setWindowActivity(windowHidden)
	if a.putAway {
		t.Error("the page under a dialog was put away")
	}
	a.showTagForm = false
	w.s.setWindowActivity(windowForeground)

	a.setWorkspaceTab(sectionTerminal)
	w.until("a terminal", func() bool { return a.activeTerminal() != nil && a.terminalFocused() })
	id := a.activeTerminal().id
	w.s.setWindowActivity(windowHidden)
	for range 5 {
		w.frame()
	}
	if !a.terminalFocused() {
		t.Error("the terminal lost the keyboard")
	}
	w.s.setWindowActivity(windowForeground)
	w.frame()
	if a.activeTerminal() == nil || a.activeTerminal().id != id || !a.terminalFocused() {
		t.Error("the terminal is another, or without the keyboard")
	}
}

// A window the user has not been in for long keeps what is to be seen, and lets go
// of the commits far below and the files of an Editor not on show.
func TestUnusedWindowGivesUpWhatIsNotSeen(t *testing.T) {
	var stop func()
	old := scheduleLanguageServerStop
	scheduleLanguageServerStop = func(run func()) func() { stop = run; return func() {} }
	t.Cleanup(func() { scheduleLanguageServerStop = old })
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.setWorkspaceTab(sectionHistory)
	many := make([]repository.Commit, 3*commitListKept)
	for i := range many {
		many[i] = repository.Commit{Hash: fmt.Sprintf("%040d", i), Subject: "many"}
	}
	files := make([]string, codeReleaseMinFiles)
	for _, deep := range []bool{true, false} {
		// Coming forward reads the repository again, which would take the place of
		// the commits made up here. Nothing starts another read in the background.
		w.s.setWindowActivity(windowBackground)
		w.until("the repository read and a commit's diff", func() bool {
			return !a.refreshBusy && !a.refreshPending && !a.repositoryDetailsLoading && !a.code.filesLoading && a.commitDiffState != nil
		})
		diff, shown := a.commitDiffState, a.selectedCommit
		copy(many, a.snapshot.Commits)
		a.snapshot.Commits = many
		a.code.files, a.code.filesLoaded, a.code.released = files, true, false
		if deep {
			a.selectedCommit = 2 * commitListKept
		}
		stop()
		w.updated.flushPending()
		if got := len(a.snapshot.Commits); deep && got != len(many) || !deep && got != commitListKept {
			t.Fatalf("deep %v: %d commits", deep, got)
		}
		if !a.code.released || a.code.files != nil {
			t.Fatal("the files of the Editor are still held")
		}
		if a.commitDiffState != diff {
			t.Error("the diff on show was dropped")
		}
		a.selectedCommit = shown
		w.s.setWindowActivity(windowForeground)
		if a.code.released {
			t.Fatal("the files are not read again")
		}
	}
}

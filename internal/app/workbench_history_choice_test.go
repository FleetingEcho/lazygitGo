package app

import (
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s2 "github.com/egoist/mygo/style"
)

// A refresh drops the history of the chosen row and reads it again. The commit
// the user chose, and the diff open for it, stay: it is not the first that is
// chosen and opened.
func TestWorkbenchKeepsTheChosenCommitWhenTheHistoryIsReadAgain(t *testing.T) {
	repo, _ := workbenchFixture(t)
	for _, message := range []string{"second", "third", "fourth", "fifth"} {
		workbenchGit(t, repo, "commit", "-q", "--allow-empty", "-m", message)
	}
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	tt.Resize(1280, 700)
	if err := tt.Click("main"); err != nil {
		t.Fatal(err)
	}
	updated.pump(t, tt, "history", func() bool { l := w.currentLog(); return l != nil && len(l.commits) >= 4 })
	a := s.activeApp()
	log := w.currentLog()
	w.logList.chooseRow(2)
	a.openWorkbenchCommit(w, log.commits[2])
	for range 30 {
		updated.flushPending()
		redraw()
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
	if w.logSel != 2 || w.cv == nil || w.cv.commit.Hash != log.commits[2].Hash {
		t.Fatalf("the third commit was chosen, but logSel=%d and the open commit is %v", w.logSel, w.cv)
	}
}

// Opening a commit far down the history leaves the list where it was scrolled.
func TestWorkbenchHistoryStaysScrolledWhenACommitOpens(t *testing.T) {
	repo, _ := workbenchFixture(t)
	for i := range 60 {
		workbenchGit(t, repo, "commit", "-q", "--allow-empty", "-m", "commit "+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	tt.Resize(1280, 600)
	if err := tt.Click("main"); err != nil {
		t.Fatal(err)
	}
	updated.pump(t, tt, "history", func() bool { l := w.currentLog(); return l != nil && len(l.commits) >= 50 })
	a := s.activeApp()
	settle := func(n int) {
		for range n {
			updated.flushPending()
			redraw()
			tt.Frame()
			time.Sleep(20 * time.Millisecond)
		}
	}
	settle(10)
	w.logList.ScrollTo(40, s2.Start)
	settle(5)
	first, _ := w.logList.Visible()
	if first < 20 {
		t.Fatalf("could not scroll: first visible %d", first)
	}
	log := w.currentLog()
	row := first + 3
	w.logList.chooseRow(row)
	a.openWorkbenchCommit(w, log.commits[row])
	settle(40)
	after, _ := w.logList.Visible()
	if after < first-3 {
		t.Fatalf("the list jumped from row %d to row %d when the commit opened", first, after)
	}
}

// The open commit's maximize button shuts the list and the details, reads
// Restore with both shut by hand too, and gives them back.
func TestWorkbenchCommitMaximizeFollowsTheFoldedPanes(t *testing.T) {
	repo, _ := workbenchFixture(t)
	workbenchGit(t, repo, "commit", "-q", "--allow-empty", "-m", "second")
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	tt.Resize(1280, 700)
	if err := tt.Click("main"); err != nil {
		t.Fatal(err)
	}
	updated.pump(t, tt, "history", func() bool { l := w.currentLog(); return l != nil && len(l.commits) >= 2 })
	a := s.activeApp()
	a.openWorkbenchCommit(w, w.currentLog().commits[0])
	settle := func() {
		for range 20 {
			updated.flushPending()
			redraw()
			tt.Frame()
			time.Sleep(20 * time.Millisecond)
		}
	}
	settle()
	if err := tt.Click("Maximize panel"); err != nil {
		t.Fatal(err)
	}
	settle()
	if !w.mem.listCollapsed || !w.mem.detailsCollapsed {
		t.Fatalf("maximize left list=%v details=%v", w.mem.listCollapsed, w.mem.detailsCollapsed)
	}
	if err := tt.Click("Restore panel"); err != nil {
		t.Fatal(err)
	}
	settle()
	if w.mem.listCollapsed || w.mem.detailsCollapsed {
		t.Fatalf("restore left list=%v details=%v", w.mem.listCollapsed, w.mem.detailsCollapsed)
	}
	// Both shut by hand: the button reads Restore and opens them.
	w.mem.listCollapsed, w.mem.detailsCollapsed = true, true
	settle()
	if err := tt.Click("Restore panel"); err != nil {
		t.Fatalf("with both panes shut by hand the button should read Restore: %v", err)
	}
	settle()
	if w.mem.listCollapsed || w.mem.detailsCollapsed {
		t.Fatal("the button did not open the panes shut by hand")
	}
}

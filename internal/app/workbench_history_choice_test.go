package app

import (
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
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

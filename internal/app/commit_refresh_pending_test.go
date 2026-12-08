//go:build uiport

// Tests of commit_refresh_test.go that wait for views not ported yet.

package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// TestCommitRefreshButtonReloadsCommits clicks the pane's own refresh button in
// both commit lists and requires a re-read, and that the button is disabled
// while another repository action is running.
func TestCommitRefreshButtonReloadsCommits(t *testing.T) {
	for _, tab := range []struct {
		name    string
		section int
	}{
		{"history", sectionHistory},
		{"graph", sectionGraph},
		{"branches", sectionBranches},
	} {
		t.Run(tab.name, func(t *testing.T) {
			opener := &countingLiveOpener{liveOpener: liveOpener{snapshot: repository.Snapshot{
				Root:     "/work/repo",
				Branch:   "main",
				Branches: []repository.Branch{{Name: "main", Head: true, Subject: "second"}},
				Commits:  testCommits("second", "first"),
			}}}
			s, tt, updated := newLiveShell(t, opener)
			s.activeApp().workspaceTab = tab.section
			openShellRepo(t, s, tt, updated, "/work/repo")
			a := s.activeApp()
			opener.resetReads()

			// The button is disabled while another action has the repository.
			a.actionBusy = true
			a.changed()
			tt.Frame()
			_ = tt.Click("Refresh commits") // a disabled button does not run
			tt.Frame()
			if got := opener.readCount(); got != 0 {
				t.Fatalf("the disabled refresh read the repository %d time(s)", got)
			}
			a.actionBusy = false
			a.changed()
			tt.Frame()

			// An external commit: only a re-read can see it.
			external := repository.Snapshot{
				Root:     "/work/repo",
				Branch:   "main",
				Branches: []repository.Branch{{Name: "main", Head: true, Subject: "made elsewhere"}},
				Commits:  testCommits("made elsewhere", "second", "first"),
			}
			opener.set(external)
			if err := tt.Click("Refresh commits"); err != nil {
				t.Fatalf("click Refresh commits: %v", err)
			}
			for range 20 {
				if !a.actionBusy {
					break
				}
				updated.waitForUpdate(t)
			}
			if a.actionBusy {
				t.Fatal("the refresh never finished")
			}
			if got := opener.readCount(); got == 0 {
				t.Fatal("Refresh commits did not re-read the repository")
			}
			found := false
			for _, commit := range a.snapshot.Commits {
				if commit.Subject == "made elsewhere" {
					found = true
				}
			}
			if !found {
				t.Fatalf("the refresh did not pick up the external commit: %+v", a.snapshot.Commits)
			}
		})
	}
}

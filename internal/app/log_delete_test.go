package app

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestCommandLogRecordsAreDeletedOneByOne(t *testing.T) {
	a, tester, _ := realCommandHarness(t)
	a.commandLog.Clear()
	a.commandLog.Record("git first", "one\n", false)
	a.commandLog.Record("git second", "two\n", true)
	a.commandLog.BeginUserCommand("make mine")("", false)
	failed := a.commandLog.Entries()[1].ID()
	a.actionError, a.actionFailure = "it failed", &commandLogFailureTarget{log: a.commandLog, id: failed}
	a.openCommandLog()
	frame := func() { redraw(); tester.Frame() }
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
		frame()
	}
	frame()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "command-log-delete", tester)
	}
	// The newest is the first row.
	click("Delete command record")
	if tester.HasText("$ git second") || !tester.HasText("$ git first") || a.actionError != "" || a.actionFailure != nil {
		t.Fatalf("after deleting one: error %q, shows %q", a.actionError, tester.Texts())
	}
	click("Delete command record")
	if !tester.HasText("No commands in this section yet.") {
		t.Fatalf("after deleting all: %q", tester.Texts())
	}
	click(commandLogTabTitle(tester, "Your commands"))
	if !tester.HasText("$ make mine") {
		t.Fatalf("another tab lost its record: %q", tester.Texts())
	}
	click("Delete command record")
	if got := a.commandLog.Entries(); len(got) != 0 {
		t.Fatalf("left: %+v", got)
	}

	// Clearing the whole log still works, through its question.
	a.commandLog.BeginUserCommand("make again")("", false)
	frame()
	click("Clear log")
	if a.confirm == nil {
		t.Fatal("clearing did not ask")
	}
	a.acceptConfirm()
	if got := a.commandLog.Entries(); len(got) != 0 {
		t.Fatalf("clear left: %+v", got)
	}
}

func TestNotificationsAreDeletedOneByOne(t *testing.T) {
	s, tt, updated, notifier := noticeShell(t)
	a := s.activeApp()
	frame := func() { redraw(); tt.Frame(); finishFrames(tt) }
	a.notify("success", "Fetched branches", "")
	frame()
	for _, id := range []string{"a", "b"} {
		s.notices.show(desktopNotice{id: id, title: "System " + id})
		settleNotices(t, s, updated)
	}
	a.openCommandLog()
	a.commandLogNotifications = true
	frame()
	for i, want := range []struct{ left, takenBack int }{{2, 0}, {1, 1}, {0, 1}} {
		if err := tt.Click("Delete notification"); err != nil {
			t.Fatal(err)
		}
		frame()
		if got := len(a.notificationRecords()); got != want.left || notifier.cleared != want.takenBack {
			t.Fatalf("delete %d: %d left, taken back %d times, want %+v", i, got, notifier.cleared, want)
		}
	}
	if !tt.HasText("No notifications yet.") {
		t.Fatalf("shows %q", tt.Texts())
	}
}

func TestHookRunsAreDeletedForGood(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	now := time.Now()
	for i, branch := range []string{"oldest", "older"} {
		appendGitHookRun(a.pathUserData, gitHookRunRecord{When: now.Add(time.Duration(i-5) * time.Minute),
			Source: "Git push", Branch: branch, Outcome: "Passed"})
	}
	a.hooksRun.log = nil
	a.rememberHookRun(&hookLogEntry{when: now, branch: "newest", source: "Test", outcome: "Passed", hooks: []string{"One"}})
	branches := func() []string {
		var names []string
		for _, run := range a.hooksRun.log {
			names = append(names, run.branch)
		}
		return names
	}
	a.openCommandLog()
	a.commandLogHooks = true
	h.refresh()
	if got := branches(); !slices.Equal(got, []string{"newest", "older", "oldest"}) {
		t.Fatalf("runs = %v", got)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "hook-history-delete", h.tester)
	}
	for range 2 {
		if err := h.tester.Click("Delete hook run"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	a.syncGitHookRuns()
	if got := branches(); !slices.Equal(got, []string{"oldest"}) {
		t.Fatalf("after deleting two and reading the file again: %v", got)
	}
	if err := h.tester.Click("Clear hook history"); err != nil {
		t.Fatal(err)
	}
	a.acceptConfirm()
	a.syncGitHookRuns()
	if got := branches(); len(got) != 0 {
		t.Fatalf("after clearing: %v", got)
	}
}

func TestDeletedRunningCommandStaysDeleted(t *testing.T) {
	log := repository.NewCommandLog()
	id, done := log.BeginUserCommandEntry("make long")
	log.Record("git status", "clean", false)
	if !log.Remove(id) || log.Remove(id) {
		t.Fatal("a record is removed once")
	}
	log.AppendOutput(id, "late\n")
	done("late", true)
	if got := log.Entries(); len(got) != 1 || got[0].Command != "git status" || got[0].Output != "clean" || got[0].Failed {
		t.Fatalf("entries = %+v", got)
	}
}

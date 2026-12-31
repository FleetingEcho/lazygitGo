package app

import (
	"fmt"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// compactCommitsApp has a repository of count commits, one every three hours,
// open on a page of one-line rows above the commit.
func compactCommitsApp(section, count int) *app {
	a := newApp(fakeOpener{})
	a.path, a.state, a.workspaceTab = "/work/large-repository", stateReady, section
	a.settings.GraphRowsCompact, a.settings.HistoryRowsCompact, a.settings.CommitsStacked = true, true, true
	a.snapshot = repository.Snapshot{Root: a.path, Branch: "main", Commits: make([]repository.Commit, count)}
	a.session = fakeSession{snapshot: a.snapshot}
	for i := range a.snapshot.Commits {
		a.snapshot.Commits[i] = repository.Commit{
			Hash: fmt.Sprintf("%040x", i+1), ShortHash: fmt.Sprintf("%07x", i+1), Parents: []string{fmt.Sprintf("%040x", i+2)},
			Subject: fmt.Sprintf("A representative commit subject %05d", i), AuthorName: fmt.Sprintf("Author %02d", i%97),
			UnixTimestamp: timeNow() - int64(i+1)*3*3600,
		}
	}
	return a
}

// BenchmarkCompactCommitRows scrolls a long list of one-line rows in a window
// wide enough for all they can show.
func BenchmarkCompactCommitRows(b *testing.B) {
	const count = 20_000
	for name, section := range map[string]int{"graph": sectionGraph, "commits": sectionHistory} {
		b.Run(name, func(b *testing.B) {
			a := compactCommitsApp(section, count)
			tester := ui.NewTester(a.view, 1600, 1400)
			b.Cleanup(tester.Close)
			for range 3 {
				tester.Frame()
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				a.commitList.ScrollTo((i*997+123)%(count-60), s.Start)
				tester.Frame()
			}
		})
	}
}

// timedCommits opens a page of commits made three hours apart, newest first.
func timedCommits(t *testing.T, section int, width float32) *harness {
	t.Helper()
	a := compactCommitsApp(section, 40)
	h := &harness{app: a, updates: newUpdates()}
	a.update = h.updates.update
	h.tester = ui.NewTester(a.view, width, 900)
	t.Cleanup(h.tester.Close)
	h.refresh()
	h.refresh()
	return h
}

func TestCompactRowsSayWhenIfTheListIsWide(t *testing.T) {
	for name, section := range map[string]int{"graph": sectionGraph, "commits": sectionHistory} {
		t.Run(name, func(t *testing.T) {
			h := timedCommits(t, section, 1500)
			commit := h.app.visibleCommits()[0]
			when := requireRect(t, h.tester, "3h ago")
			author := requireRect(t, h.tester, commit.AuthorName)
			if when.X < author.X+author.W {
				t.Errorf("the time at %v is not after the author at %v", when, author)
			}
			hostedShot(t, "compact-time-"+name, h.tester)

			h.app.setCommitDatesExact(true)
			h.refresh()
			clock := commitClock(commit.UnixTimestamp)
			if !h.tester.HasText(clock) || h.tester.HasText("3h ago") {
				t.Fatalf("no date and time %q: %q", clock, h.texts())
			}
			exact := requireRect(t, h.tester, clock)
			if author := requireRect(t, h.tester, commit.AuthorName); exact.X < author.X+author.W {
				t.Errorf("the date at %v is not after the author at %v", exact, author)
			}
			hostedShot(t, "compact-date-"+name, h.tester)

			h.tester.Resize(820, 900)
			h.refresh()
			h.refresh()
			if h.tester.HasText(clock) {
				t.Error("a narrow list gives its room to the time")
			}
			hostedShot(t, "compact-narrow-"+name, h.tester)
		})
	}
}

func TestACommitsMenuChoosesHowTimeShows(t *testing.T) {
	h := timedCommits(t, sectionHistory, 1500)
	h.app.toggleHistoryRows()
	h.refresh()
	h.refresh()
	commit := h.app.visibleCommits()[0]
	clock := commitClock(commit.UnixTimestamp)
	// The page of the commit chosen has its whole date too.
	next := commitClock(h.app.visibleCommits()[1].UnixTimestamp)
	choose := func(item string) {
		t.Helper()
		if err := h.tester.RightClick(commit.Subject); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		if !clickDrawnItem(h.tester, "Show time as") {
			t.Fatalf("no choice of the time in the menu: %q", h.texts())
		}
		hostedShot(t, "commit-time-menu", h.tester)
		if !clickDrawnItem(h.tester, item) {
			t.Fatalf("the menu does not offer %q: %q", item, h.texts())
		}
		h.refresh()
		h.refresh()
	}
	choose(clock)
	if !h.app.settings.CommitDatesExact || !h.tester.HasText(next) {
		t.Fatalf("roomy rows do not show %q: %q", next, h.texts())
	}
	choose("3h ago")
	if h.app.settings.CommitDatesExact || h.tester.HasText(next) {
		t.Fatal("the lists do not go back to how long ago")
	}
}

//go:build uiport

// Tests of history_paging_test.go that wait for views not ported yet.

package app

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// History and the Graph page older commits in when their list reaches the
// end, so a repository is not cut off at the snapshot's first page.
func TestHistoryPagesOlderCommits(t *testing.T) {
	page := repository.SnapshotCommitLimit
	total := 2*page + 7
	first := make([]repository.Commit, 0, page)
	for i := 0; i < page; i++ {
		first = append(first, repository.Commit{
			Hash:      fmt.Sprintf("%040d", i),
			ShortHash: fmt.Sprintf("%07d", i),
			Subject:   fmt.Sprintf("Commit %d", i),
		})
	}
	session := &pagedCommitSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{
			Root:    "/work/project",
			Branch:  "main",
			Commits: first,
		}},
		total: total,
	}
	a := newApp(fixedSessionOpener{session: session})
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1280, 800)
	a.update = h.updates.update
	a.path = "/work/project"
	openFixture(t, h.tester)
	h.settle(t)

	if !a.commitsMore {
		t.Fatal("a full snapshot page did not report more commits")
	}
	a.requestMoreCommits()
	h.waitFor(t, "the second page of commits", func() bool {
		return !a.commitsLoading && len(a.snapshot.Commits) == 2*page
	})
	a.requestMoreCommits()
	h.waitFor(t, "the last page of commits", func() bool {
		return len(a.snapshot.Commits) == total
	})
	if a.commitsMore {
		t.Fatal("a short page still reported more commits")
	}
	want := fmt.Sprint([]int{page, 2 * page})
	if got := fmt.Sprint(session.skipsRead()); got != want {
		t.Fatalf("the commit list skipped %s, want %s", got, want)
	}

	// The History screen marks the end of the history once nothing is left.
	a.workspaceTab = sectionHistory
	h.tester.Frame()
	if !slices.Contains(h.texts(), "Beginning of history") {
		t.Fatalf("the History screen does not show the end of history: %q", h.texts())
	}
}

func TestHistoryEndReachedLoadsTheNextPage(t *testing.T) {
	for _, section := range []struct {
		name string
		tab  int
		view func(*app)
	}{
		{"History", sectionHistory, (*app).historyView},
		{"Graph", sectionGraph, (*app).graphView},
	} {
		t.Run(section.name, func(t *testing.T) {
			const page = 50
			session := &pagedCommitSession{fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "main"}}, total: 2*page + 1}
			a := newApp(fakeOpener{})
			a.session = session
			a.snapshot.Commits, _ = requireHistorySession(session).RecentCommits(context.Background(), repository.SnapshotCommitLimit, 0)
			a.resetCommitPaging(a.snapshot)
			updated := newUpdates()
			a.update = updated.update
			a.workspaceTab = section.tab
			// Short enough that a page of commits overflows the list on every
			// platform's fonts, Graph's roomy rows included: the end is reached
			// only by scrolling.
			tester := ui.NewTester(func() { section.view(a) }, 3840, 1200)
			tester.SetPreferences(ui.Preferences{ReduceMotion: true})
			tester.Frame()

			if len(a.snapshot.Commits) != page || !a.commitsMore {
				t.Fatalf("initial page = %d commits and more=%v, want %d and true", len(a.snapshot.Commits), a.commitsMore, page)
			}
			first, ok := tester.Find("Commit 0")
			if !ok {
				t.Fatal("the first commit is missing from the list")
			}
			tester.Scroll(ui.Point{X: first.X + first.W/2, Y: first.Y + first.H/2}, 0, 10000)
			updated.waitForUpdate(t)
			if got := len(a.snapshot.Commits); got != 2*page {
				t.Fatalf("end reached loaded %d commits, want %d", got, 2*page)
			}
			tester.Frame()
			tester.Scroll(ui.Point{X: first.X + first.W/2, Y: first.Y + first.H/2}, 0, 10000)
			updated.waitForUpdate(t)
			if got := len(a.snapshot.Commits); got != 2*page+1 || a.commitsMore {
				t.Fatalf("last page left %d commits and more=%v", got, a.commitsMore)
			}
		})
	}
}

func TestBranchUpdatesResetCommitScrollToTop(t *testing.T) {
	for _, test := range []struct {
		name  string
		apply func(*app, *updates)
	}{
		{name: "switch branch", apply: func(a *app, _ *updates) {
			a.selectedBranch = 1
			a.resetBranchCommits()
		}},
		{name: "apply filter", apply: func(a *app, _ *updates) {
			a.filterTarget = sectionBranches
			a.branchFilterDraft.Query = "needle"
			a.applyCommitFilter()
		}},
		{name: "clear filter", apply: func(a *app, _ *updates) {
			a.branchFilter.Query = "needle"
			a.branchFilterDraft.Query = "needle"
			a.clearCommitFilter(sectionBranches)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, updated, tester := branchScrollFixture(t)
			test.apply(a, updated)
			h := &harness{app: a, tester: tester, updates: updated}
			h.waitFor(t, test.name+" to reset branch commits", func() bool {
				first, _ := a.branchCommitList.Visible()
				return !a.branchCommitsLoading && first == 0
			})
		})
	}
}

func TestQuietBranchRefreshKeepsVisibleCommit(t *testing.T) {
	a, updated, tester := branchScrollFixture(t)
	first, _ := a.branchCommitList.Visible()
	if first < 0 || first >= len(a.branchCommits) {
		t.Fatalf("branch scroll fixture has no visible commit: first=%d", first)
	}
	wantHash := a.branchCommits[first].Hash
	loaded := len(a.branchCommits)
	requestedLimit := a.branchCommitsLimit
	token := a.branchCommitsToken
	next := a.snapshot
	next.Commits = append([]repository.Commit(nil), a.branchCommits[:repository.SnapshotCommitLimit]...)
	next.HeadHash = "new-head"
	a.applyQuietSnapshot(next, snapshotSigns{}, snapshotSigns{refs: "changed"})
	h := &harness{app: a, tester: tester, updates: updated}
	h.waitFor(t, "the quiet branch history reload", func() bool {
		return a.branchCommitsToken != token && !a.branchCommitsLoading &&
			a.branchCommitsLimit >= requestedLimit && len(a.branchCommits) >= loaded
	})
	tester.Frame()
	assertListCommitVisible(t, &a.branchCommitList, a.branchCommits, wantHash)
	if len(a.branchCommits) < loaded {
		t.Fatalf("quiet branch refresh discarded loaded pages: got %d, want at least %d", len(a.branchCommits), loaded)
	}
}

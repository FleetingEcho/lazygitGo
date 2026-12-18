package app

import (
	"context"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestProgressiveOpenShowsCommitPagesBeforeDetailsFinish(t *testing.T) {
	a, updated, session := progressiveOpenFixtureWithHead(t, nil, "detail-commit")
	defer close(session.detailsRelease)
	a.setWorkspaceTab(sectionChanges)
	tester := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tester.Close)
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for {
		updated.flushPending()
		if len(a.historyFilter.matches) > 0 {
			break
		}
		select {
		case <-updated.done:
		case <-timer.C:
			t.Fatalf("History waited for the repository details: %q", tester.Texts())
		}
	}
	a.setWorkspaceTab(sectionHistory)
	redraw()
	tester.Frame()
	if !a.repositoryDetailsLoading || !tester.HasText("Deferred history") {
		t.Fatalf("History waited for the repository details: %q", tester.Texts())
	}
	if a.selectedCommit != 0 || tester.HasText("Select a commit") {
		t.Fatalf("entering History did not select its first commit: index=%d", a.selectedCommit)
	}
	h := &harness{app: a, tester: tester, updates: updated}
	h.waitFor(t, "the first commit's diff", func() bool {
		return a.commitDiffHash == "detail-commit" && a.commitDiffState != nil
	})
	a.setWorkspaceTab(sectionGraph)
	redraw()
	tester.Frame()
	if !tester.HasText("Deferred history") {
		t.Fatalf("Graph did not reuse the loaded branch page: %q", tester.Texts())
	}
	searches := 0
	for _, call := range session.calls.all() {
		if call == "search-commits" {
			searches++
		}
	}
	if searches != 1 {
		t.Fatalf("initial History and Graph needed %d branch searches, want one", searches)
	}
}

func TestProgressiveOpenShowsHistoryLoadingInsteadOfEmpty(t *testing.T) {
	for _, target := range []int{sectionHistory, sectionGraph} {
		t.Run(workspaceSections[target], func(t *testing.T) {
			a, updated, session := progressiveOpenFixture(t, nil)
			a.workspaceTab = target
			tester := ui.NewTester(a.view, 1280, 800)
			t.Cleanup(tester.Close)
			redraw()
			tester.Frame()
			tester.Advance(spinnerDelay)
			tester.Frame()
			if !tester.HasText("Reading the branch's history…") || tester.HasText("No commits yet") {
				t.Fatalf("deferred history does not look like loading: %q", tester.Texts())
			}

			close(session.detailsRelease)
			for range 8 {
				redraw()
				tester.Frame()
				query := a.commitQueryFor(target)
				if !a.repositoryDetailsLoading && !query.loading && len(query.matches) > 0 {
					break
				}
				updated.waitForUpdate(t)
			}
			query := a.commitQueryFor(target)
			if a.repositoryDetailsLoading || query.loading || len(query.matches) == 0 {
				t.Fatal("deferred repository history did not finish")
			}
			if tester.HasText("Reading the branch's history…") || !tester.HasText("Deferred history") {
				t.Fatalf("loaded history did not replace loading state: %q", tester.Texts())
			}
		})
	}
}

type previewCoreSession struct{ blockedCoreCloseSession }

func (s *previewCoreSession) OpeningPreview() (string, func(context.Context) []repository.Commit) {
	return s.snapshot.Root, func(context.Context) []repository.Commit {
		return []repository.Commit{{ShortHash: "abc123", Subject: "preview subject"}}
	}
}

func TestProgressiveOpenWorkspaceBeforeStatus(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		session := &previewCoreSession{blockedCoreCloseSession{
			closeTrackingSession: closeTrackingSession{fakeSession: fakeSession{calls: &callRecorder{}, snapshot: repository.Snapshot{Root: "/work/preview", Branch: "main"}}},
			started:              make(chan struct{}), release: make(chan struct{}),
		}}
		a := newApp(fixtureOpener{session})
		a.path = session.snapshot.Root
		a.pathUserData = t.TempDir()
		a.settings.AutoFetchInterval = 0
		h := &harness{app: a, updates: newUpdates(), tester: ui.NewTester(a.view, 1280, 800)}

		a.update = h.updates.update
		h.tester.Frame()
		a.beginOpen()
		a.changed()
		<-session.started
		h.waitFor(t, "preview", func() bool { return a.openingPreview != nil && len(a.openingPreview.commits) > 0 })
		if a.session != nil || a.state != stateLoading || !h.tester.HasText("abc123   preview subject") {
			t.Fatalf("unexpected preview %v", h.texts())
		}
		label := "Changes"
		if cancel {
			label = "Cancel"
		}
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		close(session.release)
		if cancel {
			h.waitFor(t, "cancelled core", func() bool { return session.closeCalls > 0 })
			if a.state != stateEmpty || a.openingPreview != nil || a.session != nil {
				t.Fatal("cancelled open installed")
			}
		} else {
			h.waitFor(t, "workspace", func() bool { return a.state == stateReady && !a.repositoryDetailsLoading })
			if a.workspaceTab != sectionChanges || a.openingPreview != nil {
				t.Fatalf("lost choice %d", a.workspaceTab)
			}
		}
		a.shutdown()
		h.tester.Close()
	}
}

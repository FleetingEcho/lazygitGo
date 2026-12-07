package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type worktreeStatusRequest struct {
	ctx   context.Context
	rows  []repository.Worktree
	reply chan []repository.Worktree
}

type worktreeStatusFixture struct {
	fakeSession
	requests chan worktreeStatusRequest
}

func (s *worktreeStatusFixture) LoadWorktreeStatuses(ctx context.Context, rows []repository.Worktree) ([]repository.Worktree, error) {
	request := worktreeStatusRequest{ctx: ctx, rows: slices.Clone(rows), reply: make(chan []repository.Worktree, 1)}
	s.requests <- request
	return <-request.reply, nil // A late result must also be safe after cancellation.
}

func (s *worktreeStatusFixture) next(t *testing.T) worktreeStatusRequest {
	t.Helper()
	select {
	case request := <-s.requests:
		return request
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for worktree status")
		return worktreeStatusRequest{}
	}
}

func TestWorktreeStatusLoadsOnlyForItsViewAndUpdatesFilters(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	session := &worktreeStatusFixture{fakeSession: a.session.(fakeSession), requests: make(chan worktreeStatusRequest, 4)}
	a.session = session
	a.snapshot.Worktrees = []repository.Worktree{
		{Name: "feature", Path: "/feature", Head: "abcd", StatusDeferred: true},
	}
	a.selectedWorktreeRow, a.selectedWorktree = 0, 0
	before := refsSignature(a.snapshot)
	a.refreshVisibleWorktreeStatuses()
	h.tester.Frame()
	if a.worktreeStatuses != nil {
		t.Fatal("Changes requested linked worktree status")
	}

	a.setWorkspaceTab(sectionWorktrees)
	h.tester.Frame()
	request := session.next(t)
	if !h.tester.HasText("Loading…") || h.tester.HasText("No uncommitted changes") {
		t.Fatalf("pending worktree status was ambiguous: %v", h.texts())
	}
	a.compareSelectedWorktree()
	if a.workspaceTab != sectionWorktrees {
		t.Fatal("Compare treated the pending worktree as clean")
	}
	firstRead := a.worktreeStatuses
	a.refreshVisibleWorktreeStatuses()
	h.tester.Frame()
	if a.worktreeStatuses != firstRead {
		t.Fatal("a pending read was restarted")
	}
	a.worktreeFilterState.applied.Choices = map[string]map[string]bool{"state": {"Has changes": true}}
	request.rows[0].StatusDeferred = false
	request.rows[0].Modified = 2
	request.reply <- request.rows
	h.waitFor(t, "changed worktree", func() bool { return h.tester.HasText("2 changes") })
	if !slices.Equal(a.visibleWorktrees(), []int{0}) || a.selectedWorktree != 0 {
		t.Fatal("filter lost the newly discovered dirty worktree")
	}
	if refsSignature(a.snapshot) != before || !a.snapshot.Worktrees[0].StatusDeferred {
		t.Fatal("a view read changed the shared snapshot")
	}

	a.refreshVisibleWorktreeStatuses()
	refresh := session.next(t)
	refresh.reply <- refresh.rows // The status was unavailable on this read.
	h.waitFor(t, "unavailable status", func() bool { return h.tester.HasText("Status unavailable") })
	h.tester.Frame()
	if a.worktreeStatuses.cancel != nil || h.tester.HasText("No uncommitted changes") {
		t.Fatal("the unreadable worktree was retried or presented as clean")
	}
	a.refreshVisibleWorktreeStatuses()
	late := session.next(t)
	a.setWorkspaceTab(sectionChanges)
	if late.ctx.Err() == nil {
		t.Fatal("leaving Worktrees did not cancel its read")
	}
	late.rows[0].StatusDeferred = false
	late.reply <- late.rows
	h.updates.waitForUpdate(t)
	if a.worktreeStatuses != nil || !a.displayedWorktrees()[0].StatusDeferred {
		t.Fatal("a closed view accepted a late status read")
	}
}

func TestAgentWorktreeStatusRejectsLateResultAfterChangingTask(t *testing.T) {
	a := newApp(fakeOpener{})
	updates := newUpdates()
	a.update = updates.update
	session := &worktreeStatusFixture{requests: make(chan worktreeStatusRequest, 2)}
	a.session = session
	a.snapshot.Worktrees = []repository.Worktree{{Path: "/one", StatusDeferred: true}, {Path: "/two", StatusDeferred: true}}
	a.requestWorktreeStatuses("/one", false)
	old := session.next(t)
	a.requestWorktreeStatuses("/two", false)
	next := session.next(t)
	if old.ctx.Err() == nil || len(next.rows) != 1 || next.rows[0].Path != "/two" {
		t.Fatal("switching tasks did not cancel and scope the new read")
	}
	next.rows[0].StatusDeferred = false
	next.rows[0].Ahead = 4
	next.reply <- next.rows
	updates.waitForUpdate(t)
	old.rows[0].StatusDeferred = false
	old.reply <- old.rows
	updates.waitForUpdate(t)
	if rows := a.displayedWorktrees(); !rows[0].StatusDeferred || rows[1].Ahead != 4 || rows[1].StatusDeferred {
		t.Fatalf("stale results reached the selected task: %+v", rows)
	}
}

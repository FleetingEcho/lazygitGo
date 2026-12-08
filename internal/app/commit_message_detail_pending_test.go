//go:build uiport

// Tests of commit_message_detail_test.go that wait for views not ported yet.

package app

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestCommitDetailsDelayLoadingAndReuseReadMessages(t *testing.T) {
	const loading = "Loading the full commit message…"
	var reads atomic.Int32
	release := make(chan struct{})
	session := &commitMessageDetailSession{read: func(ctx context.Context, commit repository.Commit) (repository.CommitMessage, error) {
		reads.Add(1)
		if commit.Hash == "bbbbbbbb" {
			select {
			case <-release:
			case <-ctx.Done():
				return repository.CommitMessage{}, ctx.Err()
			}
		}
		return repository.CommitMessage{Description: "Body for " + commit.Hash}, nil
	}}
	h, selected := commitMessageDetailHarness(t, sectionHistory, session)
	first := *selected
	h.tester.Frame()
	h.waitFor(t, "first commit message", func() bool {
		return h.tester.HasText("Body for aaaaaaaa")
	})

	selected.Hash = "bbbbbbbb"
	h.tester.Frame()
	if h.tester.HasText(loading) || h.tester.HasText("Body for aaaaaaaa") {
		t.Fatalf("new selection rendered a loading flash or the previous commit: %q", h.texts())
	}
	h.waitFor(t, "slow commit message loading indicator", func() bool {
		return h.tester.HasText(loading)
	})
	close(release)
	h.waitFor(t, "second commit message", func() bool {
		return h.tester.HasText("Body for bbbbbbbb")
	})

	*selected = first
	h.tester.Frame()
	if !h.tester.HasText("Body for aaaaaaaa") || h.tester.HasText(loading) || reads.Load() != 2 {
		t.Fatalf("revisiting a commit did not render its cached message immediately: %q", h.texts())
	}
}

func TestCommitMessageDividerUsesUserChosenHeight(t *testing.T) {
	session := &commitMessageDetailSession{read: func(_ context.Context, commit repository.Commit) (repository.CommitMessage, error) {
		return repository.CommitMessage{Summary: commit.Subject, Description: "A short body."}, nil
	}}
	h, _ := commitMessageDetailHarness(t, sectionHistory, session)
	h.tester.Frame()
	h.waitFor(t, "the short body", func() bool { return h.tester.HasText("A short body.") })
	h.tester.Frame()
	h.tester.Frame()
	before, found := h.tester.Find("Commit message")
	if !found {
		t.Fatal("the short commit body is missing")
	}
	height := h.app.commitDetailMessage.height
	grip := gripRect(t, h.tester, true)
	centerY := grip.Y + grip.H/2
	filesHeader, found := h.tester.Find("Commit files")
	if !found {
		t.Fatal("the changed-files header is missing")
	}
	topGap := centerY - (before.Y + before.H)
	bottomGap := filesHeader.Y - centerY
	if topGap < commitDetailsPaneGap/2-1 || bottomGap < commitDetailsPaneGap/2-1 {
		t.Fatalf("middle divider is pressed against the panes: top=%.1f bottom=%.1f, want about %.1f DIP on both sides",
			topGap, bottomGap, commitDetailsPaneGap/2)
	}
	dragVerticalPaneGrip(t, h.tester, ui.Rect{X: before.X, W: before.W}, before.Y+before.H, 160)
	chosen := h.app.commitDetailMessage.height
	if chosen <= height {
		t.Fatalf("the user could not enlarge an already-complete body: before=%v after=%v", height, chosen)
	}
	for range 3 {
		h.tester.Frame()
		if h.app.commitDetailMessage.height != chosen {
			t.Fatalf("the outer divider changed the user's height without further dragging: chosen=%v after=%v", chosen, h.app.commitDetailMessage.height)
		}
	}
}

func TestCommitMessageSelectionCancelsAndRejectsStaleReads(t *testing.T) {
	started := make(chan string, 2)
	cancelled := make(chan string, 1)
	completed := make(chan string, 2)
	responses := map[string]chan repository.CommitMessage{
		"aaaaaaaa": make(chan repository.CommitMessage),
		"bbbbbbbb": make(chan repository.CommitMessage),
	}
	session := &commitMessageDetailSession{read: func(ctx context.Context, commit repository.Commit) (repository.CommitMessage, error) {
		started <- commit.Hash
		response := responses[commit.Hash]
		select {
		case message := <-response:
			completed <- commit.Hash
			return message, nil
		case <-ctx.Done():
			cancelled <- commit.Hash
		}
		message := <-response
		completed <- commit.Hash
		return message, nil
	}}
	h, selected := commitMessageDetailHarness(t, sectionHistory, session)
	h.tester.Frame()
	awaitCommitMessageSignal(t, started, "aaaaaaaa")

	*selected = repository.Commit{Hash: "bbbbbbbb", ShortHash: "bbbbbbb", Subject: "Newer selection"}
	h.tester.Frame()
	awaitCommitMessageSignal(t, started, "bbbbbbbb")
	awaitCommitMessageSignal(t, cancelled, "aaaaaaaa")
	responses["bbbbbbbb"] <- repository.CommitMessage{Summary: selected.Subject, Description: "Body of the newer selection."}
	awaitCommitMessageSignal(t, completed, "bbbbbbbb")
	h.waitFor(t, "the selected commit's body", func() bool {
		return h.tester.HasText("Body of the newer selection.")
	})

	// This backend deliberately completes after cancellation. The request token
	// must still reject its stale result instead of replacing the visible body.
	responses["aaaaaaaa"] <- repository.CommitMessage{Summary: "Old selection", Description: "Stale body from the old selection."}
	awaitCommitMessageSignal(t, completed, "aaaaaaaa")
	h.updates.waitForUpdate(t)
	h.tester.Frame()
	if h.tester.HasText("Stale body from the old selection.") || !h.tester.HasText("Body of the newer selection.") {
		t.Fatalf("a cancelled read replaced the selected commit's body: %q", h.texts())
	}
}

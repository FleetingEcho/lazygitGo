package app

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// slowSpinnerClock lets a test pass the wait before a spinner shows.
func slowSpinnerClock(t *testing.T) (pass func(time.Duration)) {
	t.Helper()
	now := time.Now()
	spinnerClock = func() time.Time { return now }
	t.Cleanup(func() { spinnerClock = time.Now })
	return func(d time.Duration) { now = now.Add(d) }
}

func TestHeaderNamesTheRunningAction(t *testing.T) {
	pass := slowSpinnerClock(t)
	h := menuTestApp(t)
	release := make(chan struct{})
	h.app.beginRepositoryActionMessage(tr("Pushed the branch"), "", func(context.Context, repository.Session) error {
		<-release
		return nil
	}, nil)
	h.refresh()
	if h.tester.HasText("Pushing the branch…") {
		t.Fatal("a quick action would flicker")
	}
	pass(spinnerDelay)
	h.refresh()
	badge, ok := h.tester.Find("Repository header: Pushing the branch…")
	if !ok || badge.Y > 60 {
		t.Fatalf("the header does not name the action: %v %v; %q", badge, ok, h.texts())
	}
	// The header alone names it.
	named := 0
	for _, text := range h.texts() {
		if text == "Pushing the branch…" {
			named++
		}
	}
	if named != 1 {
		t.Fatalf("the action is named %d times", named)
	}
	if !h.app.remoteActionRunning("Pushed")() || h.app.remoteActionRunning("Fetched")() {
		t.Fatal("the wrong header button turns")
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		h.app.actionStarted = time.Now().Add(-8 * time.Second)
		for _, language := range []string{"en", "zh-Hans"} {
			h.app.settings.Language = language
			currentLanguage = language
			h.app.actionVerb, h.app.actionDoing = workingVerb(tr("Pushed the branch"))
			h.refresh()
			h.tester.Advance(time.Second)
			h.refresh()
			saveScreenshot(t, shots, "working-"+language, h.tester)
		}
		h.app.settings.Language, currentLanguage = "en", "en"
	}
	close(release)
	h.waitFor(t, "the action to end", func() bool { return !h.app.actionBusy })
	pass(spinnerMinShown)
	h.refresh()
	for _, text := range h.texts() {
		if strings.Contains(text, "Pushing the branch") && !strings.Contains(text, "git") {
			t.Fatalf("still shown: %q", text)
		}
	}
}

func TestAPressedButtonTurnsWhileItsActionIsSlow(t *testing.T) {
	pass := slowSpinnerClock(t)
	h := menuTestApp(t)
	var none *actionRun
	if none.slow() {
		t.Fatal("a button nobody pressed turns")
	}
	release := make(chan struct{})
	h.app.beginRepositoryActionMessage("", "", func(context.Context, repository.Session) error {
		<-release
		return nil
	}, nil)
	run := startedAction
	h.app.workingShown()
	if run.slow() {
		t.Fatal("it turns at once")
	}
	pass(spinnerDelay)
	if !run.slow() {
		t.Fatal("it does not turn")
	}
	h.app.actionStarted = h.app.actionStarted.Add(time.Second)
	if run.slow() {
		t.Fatal("it turns for another action")
	}
	close(release)
	h.waitFor(t, "the action to end", func() bool { return !h.app.actionBusy })
}

func TestWorkingLineRunsAcrossItsWidth(t *testing.T) {
	for ms := int64(0); ms < 1600; ms += 50 {
		x, length := workingLineSegment(100, time.UnixMilli(ms))
		if x < 0 || length < 0 || x+length > 100.01 {
			t.Fatalf("at %d ms: %v + %v", ms, x, length)
		}
	}
	if x, length := workingLineSegment(100, time.UnixMilli(800)); x < 20 || length < 25 {
		t.Fatalf("half way: %v + %v", x, length)
	}
}

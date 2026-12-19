package app

import (
	"testing"
	"time"
)

func TestHomeGreetingFollowsTheHour(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 18, h, 0, 0, 0, time.UTC) }
	for h, want := range map[int]string{6: "Good morning", 13: "Good afternoon", 20: "Good evening", 2: "Working late"} {
		if got := homeGreeting(at(h)); got != want {
			t.Errorf("hour %d: %q, want %q", h, got, want)
		}
	}
}

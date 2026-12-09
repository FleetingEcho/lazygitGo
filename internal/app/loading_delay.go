package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// A read that ends inside spinnerDelay never shows its spinner: most reads
	// are that quick, and a spinner that blinks for a frame reads as a flicker.
	spinnerDelay = 250 * time.Millisecond
	// A spinner that did appear stays at least this long, so it is not gone as
	// soon as it is seen.
	spinnerMinShown = 400 * time.Millisecond
)

// spinnerClock is the time the delayed spinners read; a test replaces it.
var spinnerClock = time.Now

// spinnerAfter runs a spinner's repaint when its time comes. Tests stop it: an
// app one of them makes runs its updates where they are called, so a timer left
// over would redraw a later test's views from a thread of its own.
var spinnerAfter = func(d time.Duration, fn func()) { time.AfterFunc(d, fn) }

// spinnerGate is one loading indicator's timing.
type spinnerGate struct {
	since, shown time.Time
}

// loadingVisible says whether the indicator named key should be on screen now,
// given whether its read is running. It schedules the repaint that shows or
// removes the indicator when its time comes.
func (a *app) loadingVisible(key string, loading bool) bool {
	if a.spinnerGates == nil {
		a.spinnerGates = map[string]*spinnerGate{}
	}
	gate := a.spinnerGates[key]
	if gate == nil {
		gate = &spinnerGate{}
		a.spinnerGates[key] = gate
	}
	now := spinnerClock()
	repaintIn := func(d time.Duration) {
		if d < time.Millisecond {
			d = time.Millisecond
		}
		update := a.update
		spinnerAfter(d, func() {
			if update != nil {
				update(func() { a.changed() })
			}
		})
	}
	if loading {
		if gate.since.IsZero() {
			gate.since = now
			repaintIn(spinnerDelay)
			return false
		}
		if gate.shown.IsZero() {
			if wait := spinnerDelay - now.Sub(gate.since); wait > 0 {
				return false
			}
			gate.shown = now
			repaintIn(spinnerMinShown)
		}
		return true
	}
	if !gate.shown.IsZero() {
		if wait := spinnerMinShown - now.Sub(gate.shown); wait > 0 {
			repaintIn(wait)
			return true
		}
	}
	gate.since, gate.shown = time.Time{}, time.Time{}
	return false
}

// delayedSpinner draws the small spinner of a header while its read runs, but
// only once the read has been slow for a moment. loading is read again after
// every change.
func (a *app) delayedSpinner(key string, loading func() bool, label string) {
	ui.Show(live(func() bool { return a.loadingVisible(key, loading()) }), func() {
		ui.Spinner().Label(tr(label))
	})
}

// delayedLoadingPane is loadingPane that waits for the read to prove slow: until
// then the pane is simply empty. Make it only while the read runs.
func (a *app) delayedLoadingPane(key, label, message string) {
	ui.Show(live(func() bool { return a.loadingVisible(key, true) }), func() {
		loadingPane(label, message)
	}, func() {
		ui.Column().Style(s.Grow(1))
	})
}

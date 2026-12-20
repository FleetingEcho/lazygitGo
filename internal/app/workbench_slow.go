package app

import (
	"time"
)

// wbSlowAfter is how long a read must take before its "Reading…" notice shows.
// A read that lands sooner never flashes one.
const wbSlowAfter = 300 * time.Millisecond

// wbSlow tells whether a read of one row has been going on long enough to be
// announced. It is asked from live() while the row is chosen and unread.
type wbSlow struct {
	key   workbenchKey
	since time.Time
	shown bool
	timer *time.Timer
}

// reading is called each time the notice is asked about. It returns false
// until the same row has been waiting for wbSlowAfter, and false again once
// the read is over or another row is chosen.
func (a *app) wbSlowReading(w *workbenchState, s *wbSlow, key workbenchKey, reading bool) bool {
	if !reading {
		s.reset()
		return false
	}
	if s.timer == nil || s.key != key {
		s.reset()
		s.key = key
		s.timer = time.AfterFunc(wbSlowAfter, func() {
			a.updateChanged(func() bool {
				if a.workbench != w || s.key != key || s.timer == nil {
					return false
				}
				s.shown = true
				return true
			})
		})
	}
	return s.shown
}

func (s *wbSlow) reset() {
	if s.timer != nil {
		s.timer.Stop()
	}
	*s = wbSlow{}
}

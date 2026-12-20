package app

import (
	"testing"
	"time"
)

func TestWorkbenchReadingNoticeWaitsForASlowRead(t *testing.T) {
	a := newApp(fakeOpener{})
	changed := make(chan struct{}, 4)
	a.updateChanged = func(fn func() bool) {
		if fn() {
			changed <- struct{}{}
		}
	}
	w := &workbenchState{}
	a.workbench = w
	key := workbenchKey{repo: "r"}
	if a.wbSlowReading(w, &w.slowLog, key, true) {
		t.Fatal("the notice showed before the read was slow")
	}
	// The read ends quickly: no notice, and the pending timer is dropped.
	if a.wbSlowReading(w, &w.slowLog, key, false) {
		t.Fatal("the notice showed after the read ended")
	}
	select {
	case <-changed:
		t.Fatal("a finished read still raised its notice")
	case <-time.After(wbSlowAfter + 100*time.Millisecond):
	}
	// A read that stays unfinished shows it once the delay has passed.
	a.wbSlowReading(w, &w.slowLog, key, true)
	select {
	case <-changed:
	case <-time.After(wbSlowAfter + time.Second):
		t.Fatal("a slow read never showed its notice")
	}
	if !a.wbSlowReading(w, &w.slowLog, key, true) {
		t.Fatal("the notice is not shown for a slow read")
	}
	if a.wbSlowReading(w, &w.slowLog, workbenchKey{repo: "other"}, true) {
		t.Fatal("another row inherited the notice")
	}
}

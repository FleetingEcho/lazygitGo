package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// harness drives an app in a tester window, running the app's updates on the
// test goroutine as MyGo's Window.Update runs them on the UI loop.
type harness struct {
	app     *app
	tester  *ui.Tester
	updates *updates
}

// settle runs the updates queued so far, building a frame each time, until
// none is left. It also waits for the repository to open, which completes on a
// goroutine a plain drain can miss.
func (h *harness) settle(t *testing.T) {
	t.Helper()
	for range 8 {
		if h.app.state == stateReady && len(h.updates.done) == 0 {
			break
		}
		h.updates.waitForUpdate(t)
		h.app.changed()
	}
	h.refresh()
}

// refresh shows state a test or an update changed directly.
func (h *harness) refresh() {
	if h.app != nil {
		h.app.changed()
	}
	h.tester.Frame()
}

// press presses a key and settles the frame it changed.
func (h *harness) press(t *testing.T, key ui.Key) {
	t.Helper()
	h.refresh()
	h.tester.Key(0, key)
	h.tester.Frame()
	h.settle(t)
}

// rightClick opens the context menu of the element showing label.
func (h *harness) rightClick(t *testing.T, label string) {
	t.Helper()
	r, found := h.tester.Find(label)
	if !found {
		t.Fatalf("no row shows %q", label)
	}
	h.tester.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	h.tester.Frame()
	h.settle(t)
}

func (h *harness) texts() []string { return h.tester.Texts() }

// waitFor runs updates and builds frames until cond holds.
func (h *harness) waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if !time.Now().Before(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		h.updates.waitForUpdate(t)
		h.refresh()
	}
}

// requireClean fails the test when the view read signals once, made effects
// that follow nothing, or wrote signals while it was being made.
func requireClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if found := tt.Untracked(); len(found) > 0 {
		t.Errorf("untracked signal reads: %v", found)
	}
	if found := tt.StaticEffects(); len(found) > 0 {
		t.Errorf("effects that follow nothing: %v", found)
	}
	if found := tt.OwnedWrites(); len(found) > 0 {
		t.Errorf("signals written by a view: %v", found)
	}
}

func saveScreenshot(t *testing.T, dir, name string, tt *ui.Tester) {
	t.Helper()
	tt.Frame()
	path := filepath.Join(dir, name+".png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The files are named, and only a yes repeats the action.
func TestIgnoredFilesAreAskedAbout(t *testing.T) {
	h := menuTestApp(t)
	again := 0
	h.app.notifyError(onIgnoredLost(&repository.IgnoredLostError{Files: []string{".env", "modules/"}}, func() { again++ }))
	asked := h.app.confirm
	if asked == nil || !strings.Contains(asked.message, ".env\nmodules/") || !asked.destructive || again != 0 {
		t.Fatalf("asked %+v, repeated %d times", asked, again)
	}
	asked.run()
	if again != 1 {
		t.Fatalf("repeated %d times", again)
	}
}

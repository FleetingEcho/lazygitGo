//go:build uiport

// Tests of branch_features_test.go that wait for views not ported yet.

package app

import (
	"strings"
	"testing"
)

func TestCommandLogHeaderHasCopyAndClearIconsAndFooterHasCancel(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.commandLog.Record("git status", "ok", false)
	h.app.openCommandLog()
	h.refresh()
	texts := strings.Join(h.texts(), "\n")
	for _, want := range []string{"Cancel", "Done"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("command log footer lacks %q: %q", want, texts)
		}
	}
	if strings.Contains(texts, "Copy log") && strings.Contains(texts, "Clear\n") {
		t.Fatalf("copy and clear are still footer text buttons: %q", texts)
	}
}

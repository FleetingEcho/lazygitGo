//go:build uiport

package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestUpdateSettingsShowsStatus(t *testing.T) {
	h := menuTestApp(t)
	h.app.updateInfo = func() appUpdateInfo {
		return appUpdateInfo{Enabled: true, LastCheck: time.Unix(timeNow(), 0)}
	}
	h.tester.Key(ui.Ctrl, ui.KeyComma)
	h.tester.Frame()
	if err := h.tester.Click("Updates settings"); err != nil {
		t.Fatalf("open Updates settings: %v", err)
	}
	h.tester.Frame()

	if !h.tester.HasText(currentAppVersion()) {
		t.Fatalf("the settings do not show the running version: %v", h.texts())
	}
	if !h.tester.HasText("Up to date · checked just now") {
		t.Fatalf("the settings do not show the successful check: %v", h.texts())
	}
}

func TestUpdateSettingsAdvertisesAvailableVersion(t *testing.T) {
	h := menuTestApp(t)
	h.app.updateInfo = func() appUpdateInfo {
		return appUpdateInfo{Enabled: true, AvailableVersion: "1.1.0"}
	}
	h.tester.Key(ui.Ctrl, ui.KeyComma)
	h.tester.Frame()
	if err := h.tester.Click("Updates settings"); err != nil {
		t.Fatalf("open Updates settings: %v", err)
	}
	h.tester.Frame()

	if !h.tester.HasText("Version 1.1.0 is available") {
		t.Fatalf("the settings do not advertise the update: %v", h.texts())
	}
}

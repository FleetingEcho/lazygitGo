package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/crashlog"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

func useFaultLog(t *testing.T, dir string) {
	t.Helper()
	before := faultLog
	faultLog = crashlog.Start(dir, "1.0", redactDiagnostics)
	safego.SetSink(faultLog.Fault)
	t.Cleanup(func() {
		faultLog = before
		safego.SetSink(func(any, []byte) {})
	})
}

func TestContainedFaultsReachTheExportedDiagnostics(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	useFaultLog(t, t.TempDir())
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home folder")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer a.recoverBackground()
		panic("read of " + filepath.Join(home, "private") + " failed at https://me:hunter2@example.com/x")
	}()
	<-done
	safeEvent0(func() { panic("click fault") })()

	target := filepath.Join(t.TempDir(), "out.txt")
	choose := chooseSavePath
	chooseSavePath = func(opts mygo.SaveDialogOptions) (string, error) { return target, nil }
	t.Cleanup(func() { chooseSavePath = choose })
	a.exportDiagnostics()
	var text string
	h.waitFor(t, "the file", func() bool {
		data, err := os.ReadFile(target)
		text = string(data)
		return err == nil
	})
	for _, want := range []string{"Version: ", "Git: git version", "read of ~", "click fault", "diagnostics_test.go", "== Goroutines =="} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in the diagnostics", want)
		}
	}
	if strings.Contains(text, home) || strings.Contains(text, "hunter2") {
		t.Error("the home folder or a secret is in the diagnostics")
	}
}

func TestFaultScreenRecordsAndOffersDiagnostics(t *testing.T) {
	h := menuTestApp(t)
	dir := t.TempDir()
	useFaultLog(t, dir)
	uiFaultHook = func() { panic("view fault") }
	t.Cleanup(func() { uiFaultHook = nil })
	h.app.crash = "x"
	h.refresh()
	h.app.crash = ""
	h.refresh()
	if !h.tester.HasText("Export diagnostics") {
		t.Fatalf("no export on the fault screen: %q", h.texts())
	}
	data, err := os.ReadFile(filepath.Join(dir, "faults.log"))
	if err != nil || !strings.Contains(string(data), "view fault") || !strings.Contains(string(data), "bodyView") && !strings.Contains(string(data), "diagnostics_test.go") {
		t.Fatalf("%v: %s", err, data)
	}
}

func TestNextStartTellsOfACrash(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	dir := t.TempDir()
	useFaultLog(t, dir)
	s.tellOfCrash()
	if len(s.activeApp().pendingToasts) != 0 {
		t.Fatal("a crash is told of without one")
	}
	if err := os.WriteFile(filepath.Join(dir, "crash.log"), []byte("panic: boom"), 0o600); err != nil {
		t.Fatal(err)
	}
	useFaultLog(t, dir)
	s.tellOfCrash()
	redraw()
	tt.Frame()
	if !tt.HasText("lazygitGo closed unexpectedly last time") || !tt.HasText("Export diagnostics") {
		t.Fatalf("not told: %q", tt.Texts())
	}
}

func TestDiagnosticsInSettings(t *testing.T) {
	h := menuTestApp(t)
	h.app.settingsUI.page = settingsPageUpdates
	h.app.settingsUI.open = true
	h.refresh()
	if !h.tester.HasText("Export diagnostics") {
		t.Fatalf("no button: %q", h.texts())
	}
	// What a row is about is in its badge, not under its label.
	const about = "Crash logs stay on this computer. The app never uploads them.\nExport saves one text file where you choose. You can read, edit or delete it, and nobody gets it unless you send it yourself.\nPasswords and tokens the app recognizes and your home folder's path are taken out. Error messages can still name files, branches and servers, so read it before you share it."
	if h.tester.HasText(about) {
		t.Error("the explanation is on the page")
	}
	hostedShot(t, "settings-diagnostics", h.tester)
	if err := h.tester.Click("Diagnostics information"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	if !h.tester.HasText(about) {
		t.Errorf("the badge does not explain: %q", h.texts())
	}
	hostedShot(t, "settings-diagnostics-badge", h.tester)
	h.app.settingsUI.page = settingsPageAppearance
	h.refresh()
	hostedShot(t, "settings-appearance", h.tester)
}

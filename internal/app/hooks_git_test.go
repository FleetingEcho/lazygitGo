package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
)

func gitHookTestApp(t *testing.T, verifyErr error) (*harness, *callRecorder) {
	t.Helper()
	previous := gitHookBinary
	gitHookBinary = func() (string, error) { return "/apps/lazygitGo", nil }
	t.Cleanup(func() { gitHookBinary = previous })
	h, calls := menuTestAppWithCalls(t)
	if verifyErr != nil {
		fake := h.app.session.(fakeSession)
		fake.gitHooksVerifyErr = verifyErr
		h.app.session = fake
	}
	h.app.settings.Hooks = []hooks.Hook{
		{ID: "a", Name: "Push check", Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{hooks.EventPrePush}},
		{ID: "b", Name: "Branch delete check", Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{hooks.EventPreDeleteBranch}},
		{ID: "c", Name: "Push and delete check", Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{hooks.EventPrePush, hooks.EventPreDeleteBranch}},
		{ID: "d", Name: "Switched off check", Enabled: false, Severity: hooks.Warn},
	}
	return h, calls
}

// What reaches Git and what does not is said before anything is written, and
// nothing is written until the question is accepted.
func TestInstallingGitHooksSaysWhatStaysInTheApp(t *testing.T) {
	h, calls := gitHookTestApp(t, nil)
	h.app.confirmInstallGitHooks()
	if h.app.confirm == nil {
		t.Fatal("no question was asked")
	}
	text := strings.Join(h.app.confirm.notice().items, "\n")
	text += "\n" + h.app.confirm.detail
	for _, want := range []string{"Run in Git too: Push check", "Branch delete check", "Push and delete check", "--no-verify"} {
		if !strings.Contains(text, want) {
			t.Errorf("the question does not say %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Switched off check") {
		t.Error("a hook that is off was listed")
	}
	if strings.Contains(strings.Join(calls.all(), "\n"), "git-hooks-install") {
		t.Fatal("files were written before the question was accepted")
	}
	h.app.confirm.run()
	h.waitFor(t, "the install", func() bool { return strings.Contains(strings.Join(calls.all(), "\n"), "git-hooks-verify") })
	recorded := strings.Join(calls.all(), "\n")
	if !strings.Contains(recorded, "git-hooks-install:/apps/lazygitGo") || strings.Contains(recorded, "git-hooks-remove") {
		t.Fatalf("calls = %s", recorded)
	}
}

// A hook file that does not reach the app is taken out again, and the user is told.
func TestGitHooksThatDoNotReachTheAppAreRemovedAgain(t *testing.T) {
	h, calls := gitHookTestApp(t, errors.New("pre-push did not reach lazygitGo"))
	h.app.confirmInstallGitHooks()
	h.app.confirm.run()
	h.waitFor(t, "the files to be removed", func() bool { return strings.Contains(strings.Join(calls.all(), "\n"), "git-hooks-remove") })
}

func TestInstallingGitHooksRefusesWhenNoEnabledHookCanRunThere(t *testing.T) {
	h, calls := gitHookTestApp(t, nil)
	h.app.settings.Hooks = []hooks.Hook{{ID: "b", Name: "Branch delete check", Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{hooks.EventPreDeleteBranch}}}
	h.app.confirmInstallGitHooks()
	if h.app.confirm != nil {
		t.Fatal("a question was asked although nothing could run in Git")
	}
	if strings.Contains(strings.Join(calls.all(), "\n"), "git-hooks-install") {
		t.Fatal("files were written for hooks that cannot run in Git")
	}
}

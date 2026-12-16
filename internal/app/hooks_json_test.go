package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
)

// The JSON tab applies a valid hook and refuses a broken one, and a broken one
// does not stop the form from coming back as it was.
func TestHookFormJSONTabAppliesOnlyValidJSON(t *testing.T) {
	a, h, _ := hookRepo(t)
	a.openSettingsSection(settingsPageHooks)
	h.refresh()

	a.openHookForm(-1, hooks.KindCount)
	a.settingsUI.hookForm.name = "Small pushes"
	a.showHookFormTab(1)
	form := &a.settingsUI.hookForm
	if !form.jsonMode || !strings.Contains(form.jsonText, "Small pushes") {
		t.Fatalf("json = %v %q", form.jsonMode, form.jsonText)
	}

	before := len(a.hookList())
	form.jsonText = `{"name": "x", "kind": `
	a.submitHookJSON()
	if form.err == "" || !form.open || len(a.hookList()) != before {
		t.Fatalf("broken JSON was applied: err=%q open=%v", form.err, form.open)
	}
	form.jsonText = strings.Replace(`{"name":"Few","kind":"commit-count","severity":"warn","enabled":true,"params":{"max":"0"}}`, "x", "x", 1)
	a.submitHookJSON()
	if form.err == "" || len(a.hookList()) != before {
		t.Fatalf("a value the form refuses was applied: err=%q", form.err)
	}

	// Back on Form with broken text: the fields are as they were.
	form.jsonText = "nope"
	a.showHookFormTab(0)
	if form.jsonMode || form.name != "Small pushes" || form.err != "" {
		t.Fatalf("form = %+v", *form)
	}

	a.showHookFormTab(1)
	a.settingsUI.hookForm.jsonText = `{"name":"Few","kind":"commit-count","severity":"block","enabled":false,"params":{"max":"3"}}`
	a.submitHookJSON()
	list := a.hookList()
	got := list[len(list)-1]
	if a.settingsUI.hookForm.open || got.Name != "Few" || got.Severity != hooks.Block || got.Enabled || got.Params[hooks.ParamMax] != "3" {
		t.Fatalf("saved = %+v", got)
	}
}

// A hook is tested alone, whether or not it is on, and the run is kept in the
// history that the command log lists.
func TestHookTestRunsOneHookAndIsRecorded(t *testing.T) {
	a, h, _ := hookRepo(t)
	one := hooks.Template(hooks.KindCount)
	one.ID, one.Enabled, one.Params = "t1", false, map[string]string{hooks.ParamMax: "1"}
	a.openSettingsSection(settingsPageHooks)
	a.openHookTest(&one)
	if !a.hooksRun.test.running {
		t.Fatal("the test did not start")
	}
	h.waitFor(t, "the hook test", func() bool { return !a.hooksRun.test.running })
	run := a.hooksRun.test
	if !run.done || run.err != "" || run.outcome == "" || len(a.hooksRun.log) == 0 || a.hooksRun.log[0].source != "Test" {
		t.Fatalf("run = %+v, log = %+v", run, a.hooksRun.log)
	}
	a.openCommandLog()
	a.commandLogHooks = true
	h.refresh()
	if !h.tester.HasText("Test") || a.commandLogTabEmpty() {
		t.Fatalf("history not shown: %q", h.tester.Texts())
	}
}

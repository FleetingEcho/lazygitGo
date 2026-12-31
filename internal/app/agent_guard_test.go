package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// follow asks how the task of an answer stands, until it has ended.
func (w *agentWindow) follow(answer agentAnswer) agentAnswer {
	w.t.Helper()
	for range 20 {
		if answer.Task == "" {
			return answer
		}
		answer = w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`","wait_seconds":1}`)
	}
	w.t.Fatalf("it does not end: %+v", answer)
	return answer
}

func (w *agentWindow) write(name, text string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.root, name), []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// TestAgentSettingsAreChosenOneByOne keeps every setting closed that nobody has
// decided to open.
func TestAgentSettingsAreChosenOneByOne(t *testing.T) {
	kind := reflect.TypeFor[appSettings]()
	never := []string{"Command", "Path", "Shell", "Hook", "SSH", "Account", "Agent", "LanguageServer", "Formatter", "Safety", "History", "Shortcut"}
	allowed := map[string]bool{"NotifyAgentWaitingOff": true, "NotifyAgentDoneOff": true, "AgentSoundsOff": true, "NotifyTerminalCommandsOff": true}
	seen := map[string]bool{}
	for _, one := range agentSettings {
		field, ok := kind.FieldByName(one.field)
		if !ok || seen[one.key] || one.label == "" {
			t.Errorf("%s is wrong", one.key)
			continue
		}
		seen[one.key] = true
		switch field.Type.Kind() {
		case reflect.Bool:
		case reflect.String:
			if one.choices == nil {
				t.Errorf("%s takes any text", one.key)
			}
		default:
			if one.most <= one.least {
				t.Errorf("%s has no range", one.key)
			}
		}
		for _, word := range never {
			if strings.Contains(one.field, word) && !allowed[one.field] {
				t.Errorf("%s must not be open to agents", one.field)
			}
		}
		if fields, ok := settingsChangedFields[one.label]; !ok || fields[0] != one.field {
			t.Errorf("Settings has no %q for %s", one.label, one.field)
		}
		// What it takes is what is kept.
		settings := normalizeSettings(defaultSettings())
		value, _ := json.Marshal(one.value(settings))
		if one.field == "StartSection" {
			value = []byte(`"changes"`)
		}
		if err := one.put(&settings, value); err != nil {
			t.Errorf("%s does not take its own value: %v", one.key, err)
		}
		if kept := one.value(normalizeSettings(settings)); one.field != "StartSection" && kept != one.value(settings) {
			t.Errorf("%s becomes %v", one.key, kept)
		}
	}
}

func TestAgentChangesASettingAndTheUserUndoesIt(t *testing.T) {
	w := newAgentWindow(t)
	settings := w.s.currentSettings()
	was := settings.DiffSplit
	result := w.want(w.ask(w.bridge, "set_setting", `{"key":"diff_side_by_side","value":`+map[bool]string{true: "false", false: "true"}[was]+`}`), agentDone, "")
	if settings.DiffSplit == was || result["before"] != was {
		t.Fatalf("split is %v, answer %v", settings.DiffSplit, result)
	}
	w.until("undo", func() bool { return w.tt.Click("Undo") == nil })
	w.until("it is back", func() bool { return settings.DiffSplit == was })
	w.want(w.ask(w.bridge, "set_setting", `{"key":"theme","value":"Nope"}`), agentFailed, "invalid_params")
	w.want(w.ask(w.bridge, "set_setting", `{"key":"diff_font_size","value":100}`), agentFailed, "invalid_params")
	w.want(w.ask(w.bridge, "set_setting", `{"key":"agentLogs","value":true}`), agentFailed, "invalid_params")
	list := w.want(w.ask(w.bridge, "list_settings", `{"search":"font size"}`), agentDone, "")
	if len(list["settings"].([]any)) != 4 {
		t.Errorf("settings: %v", list)
	}
}

func TestAgentAsksForTheSafetyJournalAndHooks(t *testing.T) {
	w := newAgentWindow(t)
	settings := w.s.currentSettings()
	settings.SafetyJournalOff, settings.EnableSafetyJournal = false, false
	for _, yes := range []bool{false, true} {
		answer := w.ask(w.bridge, "set_safety_journal", `{"level":"off"}`)
		w.want(answer, agentAsking, "")
		if settings.safetyLevel() != repository.SafetyEssential {
			t.Fatal("the level changed before the user agreed")
		}
		button := map[bool]string{true: "Turn it off", false: "Not now"}[yes]
		w.until(button, func() bool { return w.tt.Click(button) == nil })
		answer = w.follow(answer)
		if yes {
			w.want(answer, agentDone, "")
		} else {
			w.want(answer, agentFailed, "denied")
		}
	}
	if settings.safetyLevel() != repository.SafetyOff {
		t.Error("the level did not change")
	}

	list := w.want(w.ask(w.bridge, "list_hooks", `{}`), agentDone, "")["hooks"].([]any)
	enabled := func(id string) bool {
		for _, h := range w.s.activeApp().hookList() {
			if h.ID == id {
				return h.Enabled
			}
		}
		return false
	}
	id := ""
	for _, one := range list {
		if h := one.(map[string]any); h["enabled"] == true {
			id = h["id"].(string)
			break
		}
	}
	answer := w.ask(w.bridge, "set_hook_enabled", `{"hook":"`+id+`","enabled":false}`)
	w.want(answer, agentAsking, "")
	if !enabled(id) {
		t.Error("the hook is off before the user agreed")
	}
	w.until("Turn off", func() bool { return w.tt.Click("Turn off") == nil })
	w.want(w.follow(answer), agentDone, "")
	if enabled(id) {
		t.Error("the hook is still on")
	}
	w.want(w.ask(w.bridge, "set_hook_enabled", `{"hook":"`+id+`","enabled":true}`), agentDone, "")
	if !enabled(id) {
		t.Error("the hook is still off")
	}
}

func TestAgentTriesTheHooks(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.setHooks([]hooks.Hook{{ID: "wip", Name: "No WIP", Enabled: true, Severity: hooks.Block, Events: []hooks.Event{hooks.EventPreCommit},
		Rules: []hooks.Rule{{Name: "WIP", Targets: []string{hooks.TargetSubject}, Regex: "^WIP"}}}})
	w.write("one.txt", "staged\n")
	agentGit(t, w.root, "add", ".")
	before := agentGit(t, w.root, "status", "--porcelain=v2", "--branch")
	check := func(message, verdict string) map[string]any {
		t.Helper()
		result := w.want(w.follow(w.ask(w.bridge, "check_hooks", `{"stage":"pre-commit","message":`+strconvQuote(message)+`}`)), agentDone, "")
		if result["verdict"] != verdict || result["head"] == "" || result["staged_id"] == "" {
			t.Errorf("%q: %v, want %s", message, result, verdict)
		}
		return result
	}
	check("feat: fine", "passed")
	check("WIP later", "failed")
	list := a.editableHooks()
	list = append(list, hooks.Hook{ID: "run", Name: "Runs", Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{hooks.EventPreCommit},
		Rules: []hooks.Rule{{Name: "command", Command: "touch ran.txt"}}})
	a.setHooks(list)
	check("feat: fine", "incomplete")
	check("WIP later", "failed")
	if _, err := os.Stat(filepath.Join(w.root, "ran.txt")); err == nil {
		t.Error("the command ran without being allowed")
	}
	if after := agentGit(t, w.root, "status", "--porcelain=v2", "--branch"); after != before {
		t.Errorf("the repository changed: %s", after)
	}
	a.settings.HooksOff = true
	w.want(w.ask(w.bridge, "check_hooks", `{"stage":"pre-push"}`), agentFailed, "disabled")
	w.want(w.ask(w.bridge, "check_hooks", `{"stage":"pre-commit"}`), agentFailed, "invalid_params")
}

func TestAgentCheckpointIsInTheJournal(t *testing.T) {
	w := newAgentWindow(t)
	w.write("one.txt", "work\n")
	made := w.want(w.follow(w.ask(w.bridge, "create_checkpoint", `{"name":"before the refactoring"}`)), agentDone, "")
	list := w.want(w.ask(w.bridge, "list_journal", `{}`), agentDone, "")
	text, _ := json.Marshal(list)
	if !strings.Contains(string(text), made["id"].(string)) || !strings.Contains(string(text), "before the refactoring") {
		t.Errorf("journal: %s", text)
	}
	w.want(w.ask(w.bridge, "show_journal_entry", `{"id":"`+made["id"].(string)+`"}`), agentDone, "")
}

func TestAgentPreparesACommit(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	w.write("one.txt", "work\n")
	agentGit(t, w.root, "add", ".")
	answer := w.ask(w.bridge, "prepare_commit", `{"title":"feat: work","body":"because"}`)
	w.want(answer, agentAsking, "")
	if a.commitSummary != "feat: work" || a.commitBody != "because" || a.workspaceTab != sectionChanges {
		t.Fatalf("the form holds %q %q", a.commitSummary, a.commitBody)
	}
	// Another text asks before it takes the place of this one.
	second := w.ask(w.bridge, "prepare_commit", `{"title":"feat: other"}`)
	w.want(second, agentAsking, "")
	w.until("the question", func() bool { return a.confirm != nil })
	a.confirm = nil
	w.want(w.follow(second), agentFailed, "denied")
	if a.commitSummary != "feat: work" {
		t.Fatalf("the user's text is gone: %q", a.commitSummary)
	}
	agentGit(t, w.root, "commit", "-m", a.commitSummary)
	a.setCommitWords(commitWords{})
	a.refreshRepositoryCaches()
	w.until("the commit is read", func() bool { return len(a.snapshot.Commits) == 3 })
	result := w.want(w.follow(answer), agentDone, "")
	if result["outcome"] != "committed" || result["commit"] != agentGit(t, w.root, "rev-parse", "HEAD") || result["edited"] == true {
		t.Errorf("result: %v", result)
	}
	w.want(w.ask(w.bridge, "prepare_commit", `{"title":"a\u202eb"}`), agentFailed, "invalid_params")
}

func TestAgentPreparesARebase(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	w.write("three.txt", "three\n")
	agentGit(t, w.root, "add", ".")
	agentGit(t, w.root, "commit", "-m", "third")
	a.refreshRepositoryCaches()
	w.until("the commit is read", func() bool { return len(a.snapshot.Commits) == 3 })
	head, second := agentGit(t, w.root, "rev-parse", "HEAD"), agentGit(t, w.root, "rev-parse", "HEAD~1")
	w.want(w.ask(w.bridge, "prepare_rebase_plan", `{"onto":"main","steps":[{"commit":"`+head+`","action":"pick"}]}`), agentFailed, "invalid_params")
	answer := w.ask(w.bridge, "prepare_rebase_plan", `{"onto":"main","steps":[{"commit":"`+head+`","action":"pick"},{"commit":"`+second+`","action":"drop"}]}`)
	w.want(answer, agentAsking, "")
	if !a.rebasePlanEditorOpen || strings.Index(a.rebasePlanText, "third") > strings.Index(a.rebasePlanText, "drop") {
		t.Fatalf("the plan: %q", a.rebasePlanText)
	}
	if now := agentGit(t, w.root, "rev-parse", "HEAD"); now != head {
		t.Fatal("it was carried out")
	}
	a.saveRebasePlan()
	w.until("it is done", func() bool { return !a.actionBusy && a.snapshot.HeadHash != head })
	if result := w.want(w.follow(answer), agentDone, ""); result["outcome"] != "rebased" {
		t.Errorf("result: %v", result)
	}
	if log := agentGit(t, w.root, "log", "--format=%s"); log != "third\nfirst" {
		t.Errorf("log: %q", log)
	}
}

func TestAgentPreparesAHook(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	hook := `{"hook":{"name":"No WIP here","severity":"warn","events":["pre-push"],"rules":[{"name":"WIP","targets":["subject"],"regex":"^WIP"}]}}`
	count := len(a.hookList())
	for _, save := range []bool{false, true} {
		answer := w.ask(w.bridge, "prepare_hook", hook)
		w.want(answer, agentAsking, "")
		if !a.settingsUI.hookForm.open || a.settingsUI.hookForm.name != "No WIP here" || len(a.hookList()) != count {
			t.Fatalf("form: %+v", a.settingsUI.hookForm)
		}
		want := "dismissed"
		if save {
			want = "saved"
			a.submitHookForm()
		} else {
			a.closeHookForm()
		}
		a.settingsUI.open = false
		if result := w.want(w.follow(answer), agentDone, ""); result["outcome"] != want {
			t.Errorf("result: %v, want %s", result, want)
		}
	}
	w.want(w.ask(w.bridge, "prepare_hook", `{"hook":{"name":"x"}}`), agentFailed, "invalid_params")
}

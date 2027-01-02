package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
)

// aiKeychain is a keychain that can be locked.
type aiKeychain struct {
	sync.Mutex
	locked bool
	values map[string]string
}

func (k *aiKeychain) Set(account string, value []byte) error {
	k.Lock()
	defer k.Unlock()
	if k.locked {
		return errors.New("locked")
	}
	if k.values == nil {
		k.values = map[string]string{}
	}
	k.values[account] = string(value)
	return nil
}

func (k *aiKeychain) Get(account string) ([]byte, error) {
	k.Lock()
	defer k.Unlock()
	if value, ok := k.values[account]; ok && !k.locked {
		return []byte(value), nil
	} else if k.locked {
		return nil, errors.New("locked")
	}
	return nil, mygo.ErrSecretNotFound
}

func (k *aiKeychain) Delete(account string) error {
	k.Lock()
	defer k.Unlock()
	if k.locked {
		return errors.New("locked")
	}
	delete(k.values, account)
	return nil
}

func (k *aiKeychain) all() string {
	k.Lock()
	defer k.Unlock()
	return fmt.Sprint(k.values)
}

const aiTestKey = "test-key-of-no-service"

// aiServer answers as a service with two models, of which "plain" cannot call
// tools, and keeps the keys it was given.
type aiServer struct {
	*httptest.Server
	sync.Mutex
	keys []string
}

func newAIServer(t *testing.T) *aiServer {
	t.Helper()
	server := &aiServer{}
	server.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		server.Lock()
		server.keys = append(server.keys, key)
		server.Unlock()
		body, _ := io.ReadAll(r.Body)
		switch {
		case key != aiTestKey:
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprintf(w, `{"error":{"message":"wrong key %s"}}`, key)
		case strings.HasSuffix(r.URL.Path, "/models"):
			fmt.Fprint(w, `{"data":[{"id":"able","context_length":128000},{"id":"plain"}]}`)
		case strings.Contains(string(body), `"able"`):
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"echo","arguments":"{\"word\":\"lazygitgo\"}"}}]},"finish_reason":"tool_calls"}]}`+"\n\n")
		default:
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"echo"},"finish_reason":"stop"}]}`+"\n\n")
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func (s *aiServer) asked() int {
	s.Lock()
	defer s.Unlock()
	return len(s.keys)
}

func newAIWindow(t *testing.T) (*agentWindow, *app, *aiKeychain) {
	t.Helper()
	withAgentPrograms(t, nil, nil)
	w := newAgentWindow(t)
	a := w.s.activeApp()
	keychain := &aiKeychain{}
	a.sshSecretBackend = keychain
	// The whole form is on screen, with its buttons at the end.
	w.tt.Close()
	w.tt = ui.NewTester(w.s.view, 1280, 1000)
	t.Cleanup(func() { w.tt.Close() })
	a.openSettings()
	a.openSettingsSection(settingsPageAI)
	w.frame()
	return w, a, keychain
}

// settingsOnDisk is the settings file.
func settingsOnDisk(t *testing.T, a *app) string {
	t.Helper()
	content, err := os.ReadFile(settingsStorePath(a.dataDir()))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestAIServiceIsAddedTestedAndDeleted(t *testing.T) {
	server := newAIServer(t)
	w, a, keychain := newAIWindow(t)
	w.screenshot("ai-empty")
	w.click("Add service")
	d := a.settingsUI.ai
	// It begins without a known service, and with nothing wrong.
	if d.preset() >= 0 || d.address != "" || d.name != "" || !w.tt.HasText("Custom") || !w.tt.HasText("Base URL") || w.tt.HasText(a.aiError(aichat.NoScheme)) {
		t.Errorf("a new service begins as %+v", d)
	}
	w.screenshot("ai-form-new")
	d.name, d.format, d.address, d.key = "Mine", aichat.OpenAI, server.URL, aiTestKey
	w.frame()
	w.click("Get the list of models")
	w.until("the list", func() bool { return len(d.models) == 2 })
	if len(d.chosen()) != 0 || d.models[0].room != "128K" {
		t.Errorf("%+v", d.models[0])
	}
	w.click("Save the AI service")
	if d.err == "" || a.settingsUI.ai == nil {
		t.Error("it was saved without a model")
	}
	w.click("able")
	w.click("plain")
	w.click("Test the AI service")
	w.until("the test", func() bool { return d.report != nil })
	w.frame()
	if d.report.Tools != aichat.Good || !w.sees("Can call tools: Yes") {
		t.Errorf("%+v", d.report)
	}
	w.screenshot("ai-form")
	d.tried = "plain"
	w.click("Test the AI service")
	w.until("the other test", func() bool { return d.report != nil && d.report.Tools == aichat.Bad })
	if d.tryErr == "" {
		t.Error("it does not say what is missing")
	}
	w.click("Save the AI service")
	w.until("it is saved", func() bool { return a.settingsUI.ai == nil })
	service := a.settings.AIServices[0]
	if !service.Key || service.Models[0].Tested != aiWithTools || service.Models[1].Tested != aiChatOnly || a.settings.AIModel != aiModelRef(service.ID, "able") {
		t.Errorf("%+v, %s", service, a.settings.AIModel)
	}
	if !strings.Contains(settingsOnDisk(t, a), `"Mine"`) || strings.Contains(settingsOnDisk(t, a), aiTestKey) || !strings.Contains(keychain.all(), aiTestKey) {
		t.Error("the key or the service is in the wrong place")
	}
	w.frame()
	w.screenshot("ai-list")

	// The form does not have the kept key, and a test uses it all the same.
	w.click("Edit AI service Mine")
	d = a.settingsUI.ai
	if d.key != "" || !w.tt.HasText("Kept in the system keychain") {
		t.Error("the kept key is not told of")
	}
	w.click("Test the AI service")
	w.until("a test with the kept key", func() bool { return d.report != nil })
	if d.report.Key != aichat.Good {
		t.Errorf("%+v", d.report)
	}
	w.click("Cancel the AI service")
	w.frame()
	w.click("Delete AI service Mine")
	a.confirm.run()
	w.until("the key is gone", func() bool { return !strings.Contains(keychain.all(), aiTestKey) })
	if len(a.settings.AIServices) != 0 || a.settings.AIModel != "" {
		t.Errorf("%+v", a.settings.AIServices)
	}
}

// aSavedAIService puts a service and its key in force.
func aSavedAIService(t *testing.T, a *app, address string) aiService {
	t.Helper()
	service := aiService{ID: "serviceone", Name: "Mine", Format: aichat.OpenAI, Address: address, Key: true, Models: []aiModel{{ID: "able", Tested: aiWithTools}}}
	if err := errors.Join(a.sshSecrets().Set(aiKeyRef(service.ID), aichat.Origin(address)+"\n"+aiTestKey), a.putAIService(service)); err != nil {
		t.Fatal(err)
	}
	return service
}

func TestAIKeyDoesNotGoToAnotherServer(t *testing.T) {
	first, second := newAIServer(t), newAIServer(t)
	w, a, _ := newAIWindow(t)
	service := aSavedAIService(t, a, first.URL)
	a.openAIService(service.ID)
	d := a.settingsUI.ai
	d.address = second.URL
	w.frame()
	if !w.tt.HasText("This is another server, which does not get the old key. Enter the key again.") {
		t.Errorf("%q", w.tt.Texts())
	}
	w.click("Test the AI service")
	w.until("the test", func() bool { return d.report != nil })
	if second.asked() != 1 || second.keys[0] != "" || d.report.Key != aichat.Bad {
		t.Errorf("it was given %q", second.keys)
	}
	// Nor when another program changed the address in the settings file.
	if key, err := readAIKey(a.sshSecrets(), service.ID, second.URL); key != "" || err != errAIKeyGone {
		t.Errorf("%q, %v", key, err)
	}
	if key, err := readAIKey(a.sshSecrets(), service.ID, first.URL+"/v1"); key != aiTestKey || err != nil {
		t.Errorf("%q, %v", key, err)
	}
}

func TestAIKeyWithoutAKeychainStaysInMemory(t *testing.T) {
	w, a, keychain := newAIWindow(t)
	keychain.locked = true
	a.openAIService("")
	d := a.settingsUI.ai
	d.address, d.key, d.added = "https://llm.example.com", aiTestKey, "able"
	d.addAIModel()
	a.saveAIService(d)
	w.until("it is saved", func() bool { return a.settingsUI.ai == nil })
	service := a.settings.AIServices[0]
	if service.Key || !a.aiKeyInMemory(service.ID) || strings.Contains(settingsOnDisk(t, a), aiTestKey) {
		t.Errorf("%+v", service)
	}
	if key, err := readAIKey(a.sshSecrets(), service.ID, service.Address); key != aiTestKey || err != nil {
		t.Errorf("%q, %v", key, err)
	}
	a.openAIService(service.ID)
	w.until("the form tells", func() bool { return w.tt.HasText("Kept until you quit: the system keychain is unavailable") })
}

func TestAIServiceThatCannotBeWrittenChangesNothing(t *testing.T) {
	w, a, keychain := newAIWindow(t)
	service := aSavedAIService(t, a, "https://llm.example.com")
	before := keychain.all()
	// A folder where the file is written first makes the write fail.
	if err := os.Mkdir(settingsStorePath(a.dataDir())+".tmp", 0o755); err != nil {
		t.Fatal(err)
	}
	a.openAIService(service.ID)
	d := a.settingsUI.ai
	d.name, d.key = "Other", "another-key"
	a.saveAIService(d)
	w.until("it says so", func() bool { return d.err != "" })
	w.until("the old key is back", func() bool { return keychain.all() == before })
	if a.settingsUI.ai != d || d.key != "another-key" || a.settings.AIServices[0].Name != "Mine" {
		t.Error("what was typed is lost, or in force")
	}
}

func TestAIFormAsksBeforeItDropsChanges(t *testing.T) {
	_, a, _ := newAIWindow(t)
	service := aSavedAIService(t, a, "https://llm.example.com")
	a.openAIService(service.ID)
	a.leaveAIService()
	if a.settingsUI.ai != nil || a.confirm != nil {
		t.Error("it asks without a change")
	}
	a.openAIService(service.ID)
	a.settingsUI.ai.name = "Other"
	a.leaveAIService()
	if a.settingsUI.ai == nil || a.confirm == nil {
		t.Fatal("it does not ask")
	}
	a.confirm.run()
	if a.settingsUI.ai != nil || a.settings.AIServices[0].Name != "Mine" {
		t.Error("it did not leave")
	}
}

func TestAIFormIsADialogOverTheList(t *testing.T) {
	w, a, _ := newAIWindow(t)
	service := aSavedAIService(t, a, "https://llm.example.com")
	w.click("Edit AI service Mine")
	if !w.sees("Save the AI service") || !w.sees("Delete AI service Mine") || !w.tt.HasText("Edit AI service Mine") {
		t.Fatalf("%q", w.tt.Texts())
	}
	w.screenshot("ai-modal")
	escape := func() { w.tt.Key(0, ui.KeyEscape); w.frame() }
	if escape(); a.settingsUI.ai != nil || !a.settingsUI.open {
		t.Error("Escape closes the form alone")
	}
	w.click("Edit AI service Mine")
	a.settingsUI.ai.name = "Other"
	if escape(); a.confirm == nil || a.settingsUI.ai == nil {
		t.Fatal("it does not ask")
	}
	w.screenshot("ai-modal-asks")
	// The question is in front, so it takes the next one.
	if escape(); a.confirm != nil || a.settingsUI.ai == nil || a.settingsUI.ai.name != "Other" {
		t.Error("what was typed is lost")
	}
	a.settingsUI.ai.saving = true
	if escape(); a.settingsUI.ai == nil || a.confirm != nil {
		t.Error("it closes while it saves")
	}
	a.settingsUI.ai = nil
	w.click("Add service")
	w.screenshot("ai-modal-add")
	if w.click("Close"); a.settingsUI.ai != nil || !a.settingsUI.open || a.settings.AIServices[0].ID != service.ID {
		t.Error("it did not close")
	}
}

func TestAISettingsAreMadeUsable(t *testing.T) {
	good := aiService{ID: "serviceone", Format: aichat.OpenAI, Address: "https://llm.example.com", Models: []aiModel{{ID: "a/b"}, {}}}
	odd, far := good, good
	odd.ID, far.ID, far.Address = "../key", "servicetwo", "ftp://example.com"
	settings := normalizeSettings(appSettings{AIServices: []aiService{odd, good, good, far}, AIModel: "gone/x", AIChats: 1000, AIAtOnce: -1})
	if len(settings.AIServices) != 1 || len(settings.AIServices[0].Models) != 1 || settings.AIModel != "serviceone/a/b" || aiChatLimit(settings) != mostAIChats || aiAnswerLimit(settings) != leastAIAtOnce {
		t.Errorf("%+v %s %d %d", settings.AIServices, settings.AIModel, settings.AIChats, settings.AIAtOnce)
	}
	if _, model, ok := aiModelOf(settings.AIServices, settings.AIModel); !ok || model.ID != "a/b" {
		t.Errorf("%+v", model)
	}
	if empty := (appSettings{}); aiChatLimit(empty) != usualAIChats || aiAnswerLimit(empty) != usualAtOnce {
		t.Error("the usual limits are missing")
	}
	for text, want := range map[string]int{"128K": 128000, "1m": 1000000, "131072": 131072, "": 0, "1.5M": 1500000} {
		if got, ok := parseAIRoom(text); !ok || got != want {
			t.Errorf("%q is %d", text, got)
		}
		if again, _ := parseAIRoom(aiRoom(want)); again != want {
			t.Errorf("%d is written %q", want, aiRoom(want))
		}
	}
	for _, text := range []string{"many", "-1", "NaN", "12", "Inf"} {
		if _, ok := parseAIRoom(text); ok {
			t.Errorf("%q is taken", text)
		}
	}
}

func TestAIServicesStayOnThisComputer(t *testing.T) {
	for _, field := range []string{"AIServices", "AIModel"} {
		if settingRules[field].class != settingMachine {
			t.Errorf("%s would be exported", field)
		}
	}
	if slices.ContainsFunc(agentSettings, func(setting agentSetting) bool { return strings.HasPrefix(setting.field, "AI") }) {
		t.Error("coding agents can change the AI services")
	}
	raw, _ := json.Marshal(aiService{ID: "serviceone", Key: true})
	if !strings.Contains(string(raw), `"key":true`) {
		t.Errorf("%s", raw)
	}
}

func TestAIProblemsAreTranslated(t *testing.T) {
	for _, choice := range i18n.Choices[1:] {
		words := i18n.Catalog(choice.Code)
		for _, problem := range aichat.Problems {
			if words[string(problem)] == "" {
				t.Errorf("%s has no %q", choice.Code, problem)
			}
		}
	}
}

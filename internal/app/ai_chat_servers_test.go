package app

import (
	"fmt"
	"io"
	"os/exec"
	"strings"
	"testing"
)

// A chat lists the language servers, and installs, disables, enables and removes
// them, each only once the user has pressed the button.
func TestAIChatChangesLanguageServersByAButton(t *testing.T) {
	tool, arguments := "", ""
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if n%2 == 1 {
			aiUses(w, fmt.Sprint(n), tool, arguments)
			return
		}
		aiSays(w, "Press the button.")
	})
	look, install := languageServerLookPath, performLanguageServerInstall
	t.Cleanup(func() { languageServerLookPath, performLanguageServerInstall = look, install })
	languageServerLookPath = func(program string) (string, error) {
		if program == "server" {
			return program, nil
		}
		return "", exec.ErrNotFound
	}
	installed := 0
	performLanguageServerInstall = func(languageServerProfile, string) (languageServerInstallation, error) {
		installed++
		return languageServerInstallation{Path: "server"}, nil
	}
	w, _ := newAIChatWindow(t, talk)
	a := w.s.activeApp()
	ask := func(name, args string) (string, bool) {
		t.Helper()
		tool, arguments = name, args
		chat := w.put("Please")
		if chat.err != "" {
			t.Fatal(chat.err)
		}
		result := chat.Entries[len(chat.Entries)-2].Results[0]
		return result.Text, result.Failed
	}
	on := func() bool {
		return languageServerProfileEnabled(a.settings.LanguageServers, mustLanguageServerProfile(t, "basedpyright"))
	}
	settle := func(what string, done func() bool) {
		t.Helper()
		w.until(what, done)
		w.frame()
	}

	text, failed := ask(aiServersTool, `{"words":".py"}`)
	if failed || !strings.Contains(text, `"id":"basedpyright"`) || strings.Contains(text, `"id":"rust"`) {
		t.Fatalf("%s", text)
	}
	for _, args := range []string{
		`{"action":"install","servers":["nothing"]}`, `{"action":"install","servers":[]}`, `{"action":"burn","servers":["ruff"]}`,
		`{"action":"enable","servers":["basedpyright"]}`, `{"action":"remove","servers":["basedpyright"]}`, `{"action":"install","servers":["dart"]}`,
	} {
		if text, failed = ask(aiServerChangeTool, args); !failed {
			t.Errorf("%s: %s", args, text)
		}
	}

	if text, failed = ask(aiServerChangeTool, `{"action":"install","servers":["basedpyright"]}`); failed || text != aiOffered {
		t.Fatalf("%s", text)
	}
	if installed != 0 || on() {
		t.Fatal("it was installed without the user")
	}
	w.screenshot("chat-lsp-install")
	button := "Language servers · " + mustLanguageServerProfile(t, "basedpyright").Name
	w.click("Install: " + button)
	settle("the installation", func() bool { return on() && !a.lsp.installing["basedpyright"] })
	if installed != 1 {
		t.Errorf("installed %d times", installed)
	}

	ask(aiServerChangeTool, `{"action":"disable","servers":["basedpyright"]}`)
	if !on() {
		t.Fatal("it was disabled without the user")
	}
	if !w.tt.HasText("Applies to all your repositories") {
		t.Error("the button does not say how far it goes")
	}
	w.screenshot("chat-lsp-disable")
	w.click("Disable: " + button)
	settle("it to be off", func() bool { return !on() })
	ask(aiServerChangeTool, `{"action":"enable","servers":["basedpyright"]}`)
	w.click("Enable: " + button)
	settle("it to be on", on)

	// What lazygitGo downloaded is deleted after one more question.
	a.settings.LanguageServers["mine"] = languageServerSettings{Path: "server", Custom: &customLanguageServerDefinition{Name: "Mine", Extensions: map[string]string{".mine": "mine"}}}
	if text, failed = ask(aiServerChangeTool, `{"action":"remove","servers":["Mine"]}`); failed {
		t.Fatalf("%s", text)
	}
	w.click("Remove: Language servers · Mine")
	settle("the question", func() bool { return a.confirm != nil })
	w.screenshot("chat-lsp-remove")
	if _, there := a.settings.LanguageServers["mine"]; !there || a.confirm.message != "Mine" {
		t.Fatal("it was removed before the answer")
	}
	a.confirm.run()
	if _, there := a.settings.LanguageServers["mine"]; there {
		t.Error("it is still there")
	}
}

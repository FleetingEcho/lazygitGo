package app

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A new chat shows questions to try once there is a model to send them to, and
// others for a repository than for all of them.
func TestAIChatShowsWhatItCanDo(t *testing.T) {
	w, a, _ := newAIWindow(t)
	a.closeSettings()
	w.click("AI chat")
	w.until("the chats are read", func() bool { return w.s.ai.current != nil })
	w.frame()
	w.screenshot("chat-guide-no-model")
	chat := w.s.ai.current
	if _, there := w.tt.Find("Put this question in the field: " + w.s.aiAbilities(chat)[0].ask); there {
		t.Error("there are questions to try without a model")
	}
	for _, one := range w.s.aiAbilities(chat) {
		chat.draft = ""
		w.s.tryAIQuestion(chat, one.ask)
		if chat.draft != one.ask {
			t.Errorf("%q gives %q", one.ask, chat.draft)
		}
	}
	general, one := w.s.aiAbilities(&aiChat{}), w.s.aiAbilities(&aiChat{Repo: w.root})
	if len(general) != 3 || len(one) != 3 || general[0] == one[0] {
		t.Errorf("a chat about a repository shows %v, and a general one %v", one, general)
	}
}

// A click puts the question into the field without sending it or losing what is there.
func TestAIChatGuideFillsTheField(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Fine.") })
	w, _ := newAIChatWindow(t, talk)
	chat := w.s.ai.current
	w.frame()
	w.screenshot("chat-guide")
	ci, changes := "Why did CI fail?", "Are there mistakes in my uncommitted changes?"
	pick := func(question string) {
		t.Helper()
		w.click("Put this question in the field: " + question)
		w.frame()
	}
	pick(changes)
	if pick(ci); chat.draft != ci || len(chat.Entries) != 0 || !w.s.ai.view.writing() {
		t.Fatalf("%q, %d sent, keyboard in the field: %v", chat.draft, len(chat.Entries), w.s.ai.view.writing())
	}
	w.tt.Type(" On main?")
	w.frame()
	typed := chat.draft
	if pick(changes); !strings.Contains(typed, "On main?") || chat.draft != typed+"\n"+changes {
		t.Errorf("what was typed is lost: %q, then %q", typed, chat.draft)
	}
	chat.draft = ""
	pick(ci)
	w.tt.Key(0, ui.KeyEnter)
	w.until("the answer", func() bool { return len(chat.Entries) == 2 && !chat.busy() })
	w.frame()
	if _, there := w.tt.Find("Put this question in the field: " + ci); there || chat.Entries[0].Text != ci {
		t.Errorf("sent %q, and the guide is there: %v", chat.Entries[0].Text, there)
	}
}

// The full list leaves out nothing that a chat can do, says what is off, and is
// there in a chat that has begun.
func TestAIChatListsEverythingItCanDo(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Fine.") })
	w, _ := newAIChatWindow(t, talk)
	s, chat := w.s, w.s.ai.current
	on := *s.currentSettings()
	on.AgentLogs, on.AgentWorkbench = true, true
	general := &aiChat{}
	var listed []string
	for _, topic := range s.aiTopics(general) {
		for _, one := range topic.questions {
			listed = append(listed, one.tools...)
			if short, _ := aiMissing(general, on, one); short != "" {
				t.Errorf("%q cannot be asked with everything on: %s", one.ask, short)
			}
		}
	}
	for _, tool := range aiTools(general, on) {
		if !slices.Contains(listed, tool.name) {
			t.Errorf("%s is not in the list", tool.name)
		}
	}
	logs, workbench := aiQuestion{"", []string{"get_command_log"}}, aiQuestion{"", []string{"search_workbench"}}
	off := on
	off.AgentLogs, off.AgentWorkbench = false, false
	for _, one := range []struct {
		chat     *aiChat
		settings appSettings
		question aiQuestion
		want     string
	}{
		{general, off, logs, "Off in Settings"}, {general, off, workbench, "Off in Settings"},
		{&aiChat{Repo: w.root}, on, workbench, "Only in a General chat"}, {&aiChat{Repo: w.root}, on, logs, ""},
	} {
		if short, _ := aiMissing(one.chat, one.settings, one.question); short != one.want {
			t.Errorf("%v says %q, not %q", one.question.tools, short, one.want)
		}
	}

	w.put("Hello")
	w.click("What it can do")
	w.frame()
	w.screenshot("chat-everything")
	if !s.ai.view.guideShown() || !s.activeApp().dialogOpen(true, false) {
		t.Fatal("the list is not open")
	}
	if !slices.Contains(w.tt.Texts(), "Read-only: it never changes your files, repositories or settings.") {
		t.Error("the list does not say that a chat only reads")
	}
	w.tt.Key(0, ui.KeyEscape)
	w.frame()
	if s.ai.view.guide || !s.ai.view.shown() || !s.ai.view.writing() {
		t.Errorf("after Escape: list %v, chat %v, keyboard in the field %v", s.ai.view.guide, s.ai.view.shown(), s.ai.view.writing())
	}
	w.click("What it can do")
	w.frame()
	w.click("Put this question in the field: Which branches are not merged yet?")
	w.frame()
	if s.ai.view.guide || chat.draft != "Which branches are not merged yet?" || len(chat.Entries) != 2 || !s.ai.view.writing() {
		t.Errorf("list %v, %q, %d entries", s.ai.view.guide, chat.draft, len(chat.Entries))
	}
}

// A new chat can be about the repository in the folder panel, which has no tab: it is
// offered before there is a model, stays chosen, and the tools read it.
func TestAIChatIsAboutTheRepositoryInTheFolderPanel(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if n == 1 {
			aiUses(w, "a", "read_file", `{"file":"inside.txt"}`)
			return
		}
		aiSays(w, "Read.")
	})
	w, keychain := newAIChatWindow(t, talk)
	s := w.s
	known := aNamedRepository(t, "beside")
	if err := os.WriteFile(filepath.Join(known, "inside.txt"), []byte("only here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	s.activeApp().recentRepositories = []recentRepository{{Path: known}}
	go func() {
		action, _ := aiActionByName(aiPanelTool)
		_, err := s.aiCall(t.Context(), action, &aiChat{ID: "x"}, []byte(`{"repository":"beside"}`), true)
		ended <- err
	}()
	var err error
	w.until("the panel", func() bool {
		select {
		case err = <-ended:
			return true
		default:
			return false
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	services := s.currentSettings().AIServices
	s.settings.AIServices, s.activeApp().settings.AIServices = nil, nil
	s.ai.view.open = false
	s.openAIChat()
	w.frame()
	chat := s.ai.current
	if open := s.aiOpenRepositories(); len(open) == 0 || open[0] != known || chat.Repo != "" {
		t.Fatalf("%q, about %q", open, chat.Repo)
	}
	w.click("What the chat is about")
	w.frame()
	w.screenshot("chat-about-choices")
	w.click("beside")
	w.frame()
	w.screenshot("chat-about-panel")
	if chat.Repo != known || !s.aiRepoOpen(known) {
		t.Fatalf("about %q", chat.Repo)
	}
	s.toggleAIChat()
	s.toggleAIChat()
	if chat.Repo != known {
		t.Errorf("the choice is gone: %q", chat.Repo)
	}
	s.settings.AIServices, s.activeApp().settings.AIServices = services, services
	for _, tab := range s.allTabs() {
		tab.app.sshSecretBackend = keychain
	}
	if w.put("What is inside?"); chat.err != "" || !strings.Contains(chat.Entries[2].Results[0].Text, "only here") {
		t.Errorf("%s %+v", chat.err, chat.Entries)
	}
	if s.newAIChat(""); s.ai.current.Repo != "" {
		t.Errorf("a new chat there is about %q", s.ai.current.Repo)
	}
}

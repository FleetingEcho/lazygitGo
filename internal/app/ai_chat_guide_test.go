package app

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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
	asked := map[string]bool{}
	for _, topic := range s.aiTopics(general) {
		for _, one := range topic.questions {
			listed = append(listed, one.tools...)
			if asked[one.ask] {
				t.Errorf("%q is there twice", one.ask)
			}
			asked[one.ask] = true
			if _, short, _ := aiMissing(general, on, one); short != "" {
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
		if _, short, _ := aiMissing(one.chat, one.settings, one.question); short != one.want {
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
	if !slices.Contains(w.tt.Texts(), "Read-only: nothing changes unless you press a button for it.") {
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

// The list is searched by the words of a question or of its topic, in any order, and
// what was found is marked.
func TestAIChatGuideIsSearched(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Fine.") })
	w, _ := newAIChatWindow(t, talk)
	s, chat := w.s, w.s.ai.current
	put := "Put this question in the field: "
	there := func(question string) bool { _, found := w.tt.Find(put + question); return found }
	s.openAIGuide()
	w.frame()
	w.tt.Type("LATEST sum")
	w.frame()
	w.screenshot("chat-everything-found")
	if s.ai.view.guideQuery != "LATEST sum" || !there("Sum up the latest pull request") || there("Open the latest pull request") || there("Did CI pass on main?") {
		t.Fatalf("%q finds %q", s.ai.view.guideQuery, w.tt.Texts())
	}
	w.tt.Key(0, ui.KeyEscape)
	w.frame()
	if !s.ai.view.guide || s.ai.view.guideQuery != "" || !there("Did CI pass on main?") {
		t.Fatalf("after Escape: list %v, %q", s.ai.view.guide, s.ai.view.guideQuery)
	}
	w.tt.Type("issues and CI")
	w.frame()
	if !there("Which pull requests are mine?") || there("Is MCP on?") {
		t.Error("the name of a topic does not find its questions")
	}
	w.tt.Key(0, ui.KeyEscape)
	w.tt.Type("xyzzy")
	w.frame()
	w.screenshot("chat-everything-none")
	if !w.tt.HasText("Nothing in this list matches. You can still ask it in your own words.") {
		t.Error("it does not say that nothing was found")
	}
	w.tt.Key(0, ui.KeyEnter)
	w.tt.Key(0, ui.KeyEscape)
	w.tt.Key(0, ui.KeyEscape)
	w.frame()
	if s.ai.view.guide || chat.draft != "" {
		t.Fatalf("list %v, %q", s.ai.view.guide, chat.draft)
	}
	s.openAIGuide()
	w.frame()
	w.tt.Type("unmerged")
	s.closeAIGuide()
	w.frame()
	s.openAIGuide()
	w.frame()
	if s.ai.view.guideQuery != "" {
		t.Errorf("it opens with %q", s.ai.view.guideQuery)
	}
	w.tt.Type("not merged")
	w.frame()
	w.tt.Key(0, ui.KeyEnter)
	w.frame()
	if s.ai.view.guide || chat.draft != "Which branches are not merged yet?" || !s.ai.view.writing() {
		t.Errorf("list %v, %q", s.ai.view.guide, chat.draft)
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
	// The choice is there once a model is.
	s.settings.AIServices, s.activeApp().settings.AIServices = services, services
	w.frame()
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

// A question that cannot be answered now is not put in the field: a click leads to
// the switch or to a General chat.
func TestAIChatGuideLeadsToWhatIsMissing(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Fine.") })
	w, _ := newAIChatWindow(t, talk)
	s, a := w.s, w.s.activeApp()
	s.currentSettings().AgentControl, s.currentSettings().AgentLogs, s.currentSettings().AgentWorkbench = false, false, true
	began := w.put("Hello")
	s.openAIGuide()
	w.frame()
	w.tt.ScrollIntoView("Off in Settings: Why did my last push fail?")
	w.click("Off in Settings: Why did my last push fail?")
	w.frame()
	// The switch is there although no coding agent may use the app.
	if !a.settingsUI.open || a.settingsUI.page != settingsPageTerminal || s.ai.current.draft != "" || !w.tt.HasText("Let them read the command log") {
		t.Fatalf("settings open %v, page %d, draft %q", a.settingsUI.open, a.settingsUI.page, s.ai.current.draft)
	}
	a.closeSettings()
	s.openAIGuide()
	w.frame()
	ask := "Which repository did I last commit in?"
	w.tt.ScrollIntoView("Only in a General chat: " + ask)
	w.click("Only in a General chat: " + ask)
	w.frame()
	if now := s.ai.current; now == began || now.Repo != "" || now.draft != ask || s.ai.view.guide {
		t.Errorf("the chat about %q has %q", now.Repo, now.draft)
	}
}

// With a model that uses no tools, nothing is promised that takes one.
func TestAIChatGuideKnowsAModelThatOnlyChats(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Fine.") })
	w, _ := newAIChatWindow(t, talk)
	s, a := w.s, w.s.activeApp()
	s.currentSettings().AIServices[0].Models[0].Tested = aiChatOnly
	s.currentSettings().AgentLogs, s.currentSettings().AgentWorkbench = true, true
	chat := s.ai.current
	w.s.invalidate()
	w.frame()
	w.screenshot("chat-only")
	if found := s.aiAbilities(chat); len(found) != 1 || found[0].ask != "Explain the lines I selected" {
		t.Errorf("it offers %v", found)
	}
	free := 0
	for _, topic := range s.aiTopics(chat) {
		for _, one := range topic.questions {
			if lacks, _, _ := aiMissing(chat, *s.currentSettings(), one); lacks == aiLacksNothing {
				free++
			} else if lacks != aiLacksTools {
				t.Errorf("%q lacks %d", one.ask, lacks)
			}
		}
	}
	if free != 1 {
		t.Errorf("%d questions are said to work", free)
	}
	s.openAIGuide()
	w.frame()
	w.screenshot("chat-only-everything")
	w.tt.ScrollIntoView("Needs a model with tools: Why did CI fail?")
	w.click("Needs a model with tools: Why did CI fail?")
	w.frame()
	if !a.settingsUI.open || a.settingsUI.page != settingsPageAI {
		t.Error("it does not lead to the models")
	}
	a.closeSettings()
	w.put("Hello")
	if strings.Contains(talk.body(1), `"tools"`) {
		t.Error("it was given tools")
	}
}

// A chat begun long ago is told what day it is now.
func TestAIChatKnowsTheDate(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Fine.") })
	w, _ := newAIChatWindow(t, talk)
	began := time.Now().AddDate(0, 0, -14)
	w.s.ai.current.Began = began
	w.put("What changed in the last week?")
	day := func(at time.Time) string { return "Today is " + at.Format("Monday, 2 January 2006") }
	if body := talk.body(1); !strings.Contains(body, day(time.Now())) || strings.Contains(body, day(began)) {
		t.Error("the model is told another day")
	}
}

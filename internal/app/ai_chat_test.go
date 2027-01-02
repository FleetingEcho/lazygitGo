package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
)

// aiTalk is a service whose answers a test writes. say gets the count of the
// request, from 1, and what was sent.
type aiTalk struct {
	*httptest.Server
	mu     sync.Mutex
	bodies []string
	keys   []string
	say    func(w io.Writer, n int, body string)
}

func newAITalk(t *testing.T, say func(w io.Writer, n int, body string)) *aiTalk {
	t.Helper()
	talk := &aiTalk{say: say}
	talk.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		talk.mu.Lock()
		talk.bodies = append(talk.bodies, string(body))
		talk.keys = append(talk.keys, r.Header.Get("Authorization"))
		n := len(talk.bodies)
		talk.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		talk.say(w, n, string(body))
	}))
	t.Cleanup(talk.Close)
	return talk
}

func (talk *aiTalk) asked() int { talk.mu.Lock(); defer talk.mu.Unlock(); return len(talk.bodies) }

func (talk *aiTalk) body(n int) string {
	talk.mu.Lock()
	defer talk.mu.Unlock()
	return talk.bodies[n-1]
}

// aiSays writes an answer, in the way of OpenAI.
func aiSays(w io.Writer, text string) {
	word, _ := json.Marshal(text)
	fmt.Fprintf(w, `data: {"choices":[{"delta":{"content":%s},"finish_reason":"stop"}],"usage":{"prompt_tokens":1200,"completion_tokens":34}}`+"\n\n", word)
}

func aiUses(w io.Writer, id, tool, arguments string) {
	word, _ := json.Marshal(arguments)
	fmt.Fprintf(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":%q,"function":{"name":%q,"arguments":%s}}]},"finish_reason":"tool_calls"}]}`+"\n\n", id, tool, word)
}

func newAIChatWindow(t *testing.T, talk *aiTalk) (*agentWindow, *aiKeychain) {
	t.Helper()
	w, a, keychain := newAIWindow(t)
	aSavedAIService(t, a, talk.URL)
	a.closeSettings()
	w.s.toggleAIChat()
	w.until("the chats are read", func() bool { return w.s.ai.loaded && w.s.ai.current != nil })
	return w, keychain
}

// put asks something and waits for the end of the answer.
func (w *agentWindow) put(question string) *aiChat {
	w.t.Helper()
	chat := w.s.ai.current
	if !w.s.sendAIChat(chat, question) {
		w.t.Fatalf("%q was not sent", question)
	}
	w.until("the answer", func() bool { return !chat.busy() })
	w.frame()
	return chat
}

func TestAIChatLooksIntoItsRepositoryAndIsKept(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		switch n {
		case 1:
			aiUses(w, "a", "read_file", `{"file":"one.txt"}`)
		case 2:
			aiUses(w, "b", "show_commit", `{"commit":"feature"}`)
		case 3:
			aiSays(w, "It has **two** lines, see `one.txt:2`.\n\n```go\nfmt.Println(1)\n```")
		default:
			aiSays(w, "Again.")
		}
	})
	w, _ := newAIChatWindow(t, talk)
	w.screenshot("chat-empty")
	chat := w.s.ai.current
	if chat.Repo != w.s.activeTab().path() {
		t.Fatalf("it is about %q", chat.Repo)
	}
	w.put("What is in one.txt?\nTell me.")
	w.screenshot("chat")
	if chat.err != "" || chat.Name != "What is in one.txt?" || chat.Input != 1200 || chat.Output != 34 || len(chat.Entries) != 6 {
		t.Fatalf("%+v", chat)
	}
	if second := talk.body(2); !strings.Contains(second, `1\tone\n2\ttwo`) || strings.Contains(talk.body(1), `"repo"`) || !strings.Contains(talk.body(1), "looking_at") {
		t.Errorf("%s", second)
	}
	// What opens something waits for the user.
	if !strings.Contains(talk.body(3), "has not pressed it yet") || w.s.activeApp().workspaceTab == sectionHistory {
		t.Error("the model opened it")
	}
	w.click("Open: Commit · feature")
	w.until("it is open", func() bool { return w.s.activeApp().workspaceTab == sectionHistory && chat.opened["b"] == "" })
	if text := strings.Join(w.tt.Texts(), "\n"); !strings.Contains(text, "Read a file · one.txt") || !w.s.ai.view.shown() {
		t.Errorf("%s", text)
	}

	w.s.renameAIChat(chat, "  Lines ")
	w.s.ai.saver.flush()
	info, err := os.Stat(filepath.Join(w.s.ai.saver.dir, chat.ID+".json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	// A file that is no chat is left alone.
	broken := filepath.Join(w.s.ai.saver.dir, strings.Repeat("A", 26)+".json")
	if err := os.WriteFile(broken, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	chats, unread := readAIChats(w.s.ai.saver.dir)
	if len(chats) != 1 || unread != 1 || chats[0].Name != "Lines" || len(chats[0].Entries) != 6 || chats[0].Repo != chat.Repo {
		t.Fatalf("%d %d", len(chats), unread)
	}
	if kept, _ := os.ReadFile(broken); string(kept) != "{" {
		t.Error("the file was changed")
	}
	w.s.askDeleteAIChat(chat)
	w.s.activeApp().confirm.run()
	w.s.ai.saver.flush()
	if _, err := os.Stat(filepath.Join(w.s.ai.saver.dir, chat.ID+".json")); !os.IsNotExist(err) || w.s.ai.current == chat {
		t.Errorf("it is still there: %v", err)
	}
}

func TestAIChatStopsQueuesAndOutlivesItsTab(t *testing.T) {
	hold := make(chan struct{})
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if !strings.Contains(body, "slow one") {
			aiSays(w, "Quick.")
			return
		}
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"Half of "}}]}`+"\n\n")
		w.(http.Flusher).Flush()
		<-hold
	})
	defer close(hold)
	w, keychain := newAIChatWindow(t, talk)
	s := w.s
	settings := s.currentSettings()
	settings.AIAtOnce = 1
	first := s.ai.current
	s.sendAIChat(first, "slow one")
	w.until("it writes", func() bool { return first.partial != "" })
	if s.sendAIChat(first, "and another") {
		t.Error("a busy chat took a question")
	}
	second := s.newAIChat("")
	s.sendAIChat(second, "a quick one")
	w.frame()
	if second.state != aiQueued || first.state != aiAnswering {
		t.Fatalf("%d %d", first.state, second.state)
	}
	w.screenshot("chat-queued")
	// Neither another tab nor closing the window of the chats stops it.
	s.openTab(agentRepository(t))
	s.activeApp().sshSecretBackend = keychain
	w.until("another tab", func() bool { return s.activeTab().path() != first.Repo && s.activeApp().state == stateReady })
	s.toggleAIChat()
	w.frame()
	if first.state != aiAnswering || s.ai.view.shown() {
		t.Error("the answer ended with the tab")
	}
	s.openAIChat()
	if s.ai.current != second {
		t.Error("the chat changed with the tab")
	}
	if _, name := s.aiLookingAt(first, false); name != "" {
		t.Error("it is told of another repository")
	}
	s.stopAIChat(first)
	w.until("the next one is answered", func() bool { return !second.busy() })
	last := first.Entries[len(first.Entries)-1]
	if !last.Stopped || last.Text != "Half of" || first.err != "" || second.Entries[1].Text != "Quick." {
		t.Errorf("%+v, %+v", last, second.Entries)
	}
	// It goes on from there.
	s.showAIChat(first)
	w.frame()
	if messages := first.messages(first.Model); len(messages) != 2 || !messages[1].Assistant {
		t.Errorf("%+v", messages)
	}
}

func TestAIChatDeletedWhileAnsweringStaysDeleted(t *testing.T) {
	hold := make(chan struct{})
	talk := newAITalk(t, func(w io.Writer, n int, body string) { <-hold; aiSays(w, "Late.") })
	w, _ := newAIChatWindow(t, talk)
	chat := w.s.ai.current
	w.s.sendAIChat(chat, "one")
	w.until("it was asked", func() bool { return talk.asked() == 1 })
	w.s.deleteAIChat(chat)
	close(hold)
	for range 30 {
		w.frame()
		time.Sleep(5 * time.Millisecond)
	}
	w.s.ai.saver.flush()
	if files, _ := os.ReadDir(w.s.ai.saver.dir); len(files) != 0 || slices.Contains(w.s.ai.chats, chat) {
		t.Errorf("%v", files)
	}
}

// All chats go at once after a question, with those being answered. What is being
// written and was not sent stays.
func TestAIChatsAreAllDeleted(t *testing.T) {
	hold := make(chan struct{})
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if n == 3 {
			<-hold
		}
		aiSays(w, "Yes.")
	})
	w, _ := newAIChatWindow(t, talk)
	w.put("one")
	w.s.newAIChat("")
	w.put("two")
	w.s.newAIChat("")
	w.s.sendAIChat(w.s.ai.current, "three")
	w.until("it was asked", func() bool { return talk.asked() == 3 })
	w.s.newAIChat("")
	draft := w.s.ai.current
	draft.draft = "not sent"
	w.frame()
	w.screenshot("ai-delete-all-list")
	w.click("Delete all chats")
	a := w.s.activeApp()
	w.until("the question", func() bool { return w.tt.HasText("Delete all 3 chats?") })
	w.screenshot("ai-delete-all-question")
	if len(w.s.ai.kept()) != 3 {
		t.Fatal("they went before the answer")
	}
	a.acceptConfirm()
	close(hold)
	for range 30 {
		w.frame()
		time.Sleep(5 * time.Millisecond)
	}
	w.s.ai.saver.flush()
	if files, _ := os.ReadDir(w.s.ai.saver.dir); len(files) != 0 {
		t.Errorf("still on disk: %v", files)
	}
	if len(w.s.ai.chats) != 1 || w.s.ai.current != draft || draft.draft != "not sent" {
		t.Errorf("%d chats, the draft %q", len(w.s.ai.chats), draft.draft)
	}
	if _, ok := w.tt.Find("Delete all chats"); ok {
		t.Error("the button stayed without a chat")
	}
}

// From the palette the question comes as soon as the chats are read.
func TestAIChatsAreDeletedFromThePalette(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Yes.") })
	w, _ := newAIChatWindow(t, talk)
	w.put("one")
	w.s.newAIChat("")
	w.put("two")
	w.s.ai.saver.flush()
	w.s.ai = aiDesk{}
	runFromPalette(t, w.s, "ai-chat/delete-all")
	w.until("the question", func() bool { return w.tt.HasText("Delete all 2 chats?") })
	w.s.activeApp().acceptConfirm()
	w.s.ai.saver.flush()
	if files, _ := os.ReadDir(w.s.ai.saver.dir); len(files) != 0 || len(w.s.ai.kept()) != 0 {
		t.Errorf("still there: %v", files)
	}
}

func TestAIChatOnlyReads(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		switch n {
		case 1:
			aiUses(w, "a", "set_setting", `{"setting":"theme","value":"dark"}`)
		case 2:
			aiUses(w, "b", "read_file", `{"file":"../secret"}`)
		case 3:
			aiUses(w, "c", "git_status", `{"repo":"/etc"}`)
		case 4:
			aiUses(w, "d", "read_file", `{"file":"key.txt"}`)
		default:
			aiSays(w, "No.")
		}
	})
	w, _ := newAIChatWindow(t, talk)
	w.write("key.txt", "token = ghp_abcdefghijklmnopqrstuvwxyz0123456789\n")
	agentGit(t, w.root, "add", "key.txt")
	chat := w.put("Do it")
	for _, at := range []int{2, 4, 6} {
		if result := chat.Entries[at].Results[0]; !result.Failed {
			t.Errorf("%d: %+v", at, result)
		}
	}
	if result := chat.Entries[8].Results[0]; result.Failed || strings.Contains(result.Text, "ghp_") {
		t.Errorf("%+v", result)
	}
	var names []string
	isWorkbench := func(tool aiTool) bool { return tool.group == agentGroupWorkbench }
	if slices.ContainsFunc(aiTools(&aiChat{}, *w.s.currentSettings()), isWorkbench) {
		t.Error("the Workbench is searched without the user's leave")
	}
	w.s.currentSettings().AgentWorkbench = true
	if slices.ContainsFunc(aiTools(&aiChat{Repo: w.root}, *w.s.currentSettings()), isWorkbench) {
		t.Error("a chat about one repository searches them all")
	}
	for _, repo := range []string{"", w.root} {
		for _, tool := range aiTools(&aiChat{Repo: repo}, *w.s.currentSettings()) {
			names = append(names, tool.name)
			if !tool.reads && !tool.offer && tool.name != aiOpenTool && tool.name != aiPanelTool && tool.name != aiGoAgentTool && tool.name != aiScanTool && tool.name != aiServerChangeTool && tool.name != aiFetchTool {
				t.Errorf("%s runs by itself", tool.name)
			}
			if aiToolWords[tool.name] == "" {
				t.Errorf("%s has no words", tool.name)
			}
		}
	}
	for _, no := range []string{"set_setting", "set_hook_enabled", "set_safety_journal", "create_checkpoint", "check_hooks", "prepare_hook", "add_annotation", "ask_user", "list_places"} {
		if slices.Contains(names, no) {
			t.Errorf("it has %s", no)
		}
	}
	for _, shared := range aiShared {
		if !slices.Contains(names, shared) {
			t.Errorf("there is no %s", shared)
		}
	}
	// Nor do coding agents get what the chat reads with. The folder panel they turn by
	// a tool of their own, which asks before it shows another repository.
	for _, action := range aiOwnTools() {
		if _, ok := agentActionByName(action.name); ok && action.name != aiPanelTool {
			t.Errorf("agents have %s", action.name)
		}
	}
}

func TestAIChatFailuresAreToldAndTriedAgain(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if n == 1 {
			w.(http.ResponseWriter).WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":{"message":"it is out of order"}}`)
			return
		}
		aiSays(w, "Now.")
	})
	w, keychain := newAIChatWindow(t, talk)
	chat := w.put("Well?")
	if !strings.Contains(chat.err, "out of order") {
		t.Fatalf("%q", chat.err)
	}
	w.screenshot("chat-failed")
	w.click("Try again")
	w.until("it is answered", func() bool { return !chat.busy() })
	if chat.err != "" || len(chat.Entries) != 2 {
		t.Errorf("%q %+v", chat.err, chat.Entries)
	}
	// Without its key nothing is sent.
	asked := talk.asked()
	keychain.Lock()
	keychain.values = nil
	keychain.Unlock()
	if w.put("And now?"); chat.err == "" || talk.asked() != asked {
		t.Errorf("%q", chat.err)
	}
}

// aiRefuses answers with an error.
func aiRefuses(w io.Writer, message string) {
	w.(http.ResponseWriter).WriteHeader(http.StatusBadRequest)
	fmt.Fprintf(w, `{"error":{"message":%q}}`, message)
}

func TestAIChatSendsLessWhenTheServerRefuses(t *testing.T) {
	big := strings.Repeat("word ", 2000)
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		switch {
		case strings.Contains(body, "word word"):
			aiRefuses(w, "This model's maximum context length is 1000 tokens")
		case strings.Contains(body, "reasoning_content"):
			aiRefuses(w, "unknown field reasoning_content")
		default:
			aiSays(w, "Yes.")
		}
	})
	w, _ := newAIChatWindow(t, talk)
	chat := w.s.ai.current
	chat.Model = aiModelRef("serviceone", "able")
	chat.Entries = []aiEntry{{Message: aichat.Message{Text: big}}, {Model: chat.Model, Message: aichat.Message{Assistant: true, Text: "Hm"}}}
	if w.put("Short"); chat.err != "" || chat.Since != 2 || talk.asked() != 2 {
		t.Errorf("%q since %d, asked %d", chat.err, chat.Since, talk.asked())
	}
	chat.Entries[3].Thinking, chat.Entries[3].Reasoned = "I think", true
	asked := talk.asked()
	chat.Unsigned = 0
	if w.put("Again"); chat.err != "" || chat.Unsigned != 5 || talk.asked() != asked+2 {
		t.Errorf("%q before %d, asked %d", chat.err, chat.Unsigned, talk.asked())
	}
	// One question that is too long is told of, and not asked forever.
	asked = talk.asked()
	if w.put(big); chat.err != tr(string(errAITooLong)) || talk.asked() > asked+2 {
		t.Errorf("%q, asked %d", chat.err, talk.asked()-asked)
	}
}

func TestAIChatOfAnotherServerGetsNoKey(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Hm.") })
	other := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Hm.") })
	w, _ := newAIChatWindow(t, talk)
	w.s.currentSettings().AIServices[0].Address = other.URL
	if chat := w.put("Who are you?"); chat.err == "" || other.asked() != 0 {
		t.Errorf("%q, asked %d with %q", chat.err, other.asked(), other.keys)
	}
}

func TestAIChatsHaveALimit(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Yes.") })
	w, _ := newAIChatWindow(t, talk)
	w.s.currentSettings().AIChats = 5
	for i := range 5 {
		w.put(fmt.Sprint("Question ", i))
		w.s.newAIChat("")
	}
	w.frame()
	if w.s.sendAIChat(w.s.ai.current, "One more") || !w.tt.HasText("You have 5 chats, as many as are kept") || len(w.s.ai.kept()) != 5 {
		t.Errorf("%q", w.tt.Texts())
	}
	w.screenshot("chat-limit")
	if w.sees("Go to the list of chats") {
		t.Error("it leads to the list that is on screen")
	}
	w.s.foldAIChats(true)
	w.frame()
	w.click("Go to the list of chats")
	w.screenshot("chat-list")
	w.click("Question 2")
	if w.s.ai.current.Name != "Question 2" {
		t.Error(w.s.ai.current.Name)
	}
	// In one that is there it goes on.
	w.put("More")
}

func TestAIChatLeavesOutTheOldestOnly(t *testing.T) {
	big := strings.Repeat("x", 1000)
	ask := func(text string) aiEntry { return aiEntry{Message: aichat.Message{Text: text}} }
	use := aiEntry{Model: "m", Message: aichat.Message{Assistant: true, Thinking: "hm", Calls: []aichat.Call{{ID: "a", Name: "read_file", Arguments: json.RawMessage(`{}`)}}}}
	found := aiEntry{Message: aichat.Message{Results: []aichat.Result{{ID: "a", Text: big}}}}
	chat := &aiChat{Entries: []aiEntry{ask("old" + big), {Model: "m", Message: aichat.Message{Assistant: true, Text: "yes"}}, ask("new"), use, found, use, found}}
	if !chat.fit("m", 100_000) || chat.Since != 0 {
		t.Fatal("it left out what fits")
	}
	if !chat.fit("m", 2500) || chat.Since != 2 {
		t.Fatalf("since %d", chat.Since)
	}
	if !chat.fit("m", 1700) || chat.Blank != 5 {
		t.Fatalf("blank %d", chat.Blank)
	}
	messages := chat.messages("m")
	if messages[0].Text != "new" || messages[2].Results[0].Text != aiLeftOut || messages[4].Results[0].Text != big || messages[1].Thinking != "" {
		t.Errorf("%+v", messages)
	}
	if chat.fit("m", 100) {
		t.Error("it left out what the model has not seen")
	}
	// A chat that the app ended in the middle of.
	chat = &aiChat{Since: 99, Entries: []aiEntry{ask("q"), use, ask("r"), use}}
	chat.mend()
	if len(chat.Entries) != 6 || !chat.Entries[2].Results[0].Failed || chat.Entries[3].Text != "r" || len(chat.Entries[5].Results) != 1 || chat.Since > 6 {
		t.Errorf("%+v", chat.Entries)
	}
	if text := aiCut(strings.Repeat("é\n", 100), 50); !strings.Contains(text, "Cut here") || !strings.HasPrefix(text, "é\né") {
		t.Errorf("%q", text)
	}
}

func TestAIChatIsMovedResizedAndRemembered(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Yes.") })
	w, _ := newAIChatWindow(t, talk)
	v := &w.s.ai.view
	w.put("Is it there?")
	w.screenshot("chat-wide")
	if v.folded || !w.sees("Begin a new chat") {
		t.Error("there is no list at first")
	}
	w.click("Hide the list of chats")
	if !v.folded || w.sees("Begin a new chat") {
		t.Error("the list is not hidden")
	}
	size := ui.Size{Width: 1280, Height: 1000}
	right, below, width, height := v.box(size)
	corner := ui.Point{X: 1280 - right - width, Y: 1000 - below - height}
	head := ui.Point{X: corner.X + 150, Y: corner.Y + 14}
	w.tt.Drag(head, ui.Point{X: head.X - 200, Y: head.Y - 60})
	w.frame()
	if v.right != right+200 || v.below != below+60 {
		t.Errorf("moved to %v %v from %v %v", v.right, v.below, right, below)
	}
	corner = ui.Point{X: corner.X - 198, Y: corner.Y - 58}
	w.tt.Drag(corner, ui.Point{X: corner.X - 100, Y: corner.Y - 50})
	w.frame()
	width -= aiChatStripW // the rest is the chat's
	if v.width != width+100 || v.height != height+50 {
		t.Errorf("%v x %v from %v x %v", v.width, v.height, width, height)
	}
	// It does not leave the window, however small that is.
	if right, below, width, height := v.box(ui.Size{Width: 500, Height: 400}); width > 500 || right+width > 500 || below+height > 400 {
		t.Errorf("%v %v %v %v", right, below, width, height)
	}
	v.placed, v.right = false, 0
	w.s.placeAIChat()
	if v.right != right+200 || v.width != width+100 {
		t.Errorf("remembered %+v", v)
	}
	// The keyboard alone does it: a question, a new line, away and back.
	chat := w.s.newAIChat("")
	w.frame()
	w.tt.Type("One")
	w.tt.Key(ui.Shift, ui.KeyEnter)
	w.tt.Type("two")
	w.frame()
	if chat.draft != "One\ntwo" {
		t.Fatalf("%q", chat.draft)
	}
	w.tt.Key(0, ui.KeyEnter)
	w.until("it is answered", func() bool { return len(chat.Entries) == 2 && !chat.busy() })
	if chat.draft != "" || chat.Entries[0].Text != "One\ntwo" {
		t.Errorf("%q %+v", chat.draft, chat.Entries)
	}
	w.tt.Key(0, ui.KeyEscape)
	w.frame()
	if v.open {
		t.Error("Escape does not close it")
	}
	w.tt.Key(ui.Cmd|ui.Shift, ui.KeyI)
	w.frame()
	if !v.shown() {
		t.Error("the shortcut does not open it")
	}
}

func TestAIChatWithoutAServiceLeadsToTheSettings(t *testing.T) {
	w, a, _ := newAIWindow(t)
	a.closeSettings()
	w.click("AI chat")
	w.until("the chats are read", func() bool { return w.s.ai.current != nil })
	w.frame()
	w.screenshot("chat-none")
	// It stands in the middle between the header and the field.
	head, _ := w.tt.Find("Close the AI chat")
	title, _ := w.tt.Find("Add a model first")
	button, _ := w.tt.Find("Add service")
	field, _ := w.tt.Find("Your question")
	if above, below := title.Y-head.Y-head.H, field.Y-button.Y-button.H; above < 80 || above-below > 20 || below-above > 20 {
		t.Errorf("%.0f is free above it and %.0f below", above, below)
	}
	if w.sees("What the chat is about") {
		t.Error("a repository can be chosen with no model to ask about it")
	}
	w.click("Add service")
	if !a.settingsUI.open || a.settingsUI.ai == nil {
		t.Error("the form is not open")
	}
	a.settingsUI.ai = nil
	aSavedAIService(t, a, "http://127.0.0.1:9")
	a.closeSettings()
	w.until("the choice of a repository", func() bool { return w.sees("What the chat is about") })
}

func TestAIChatScreens(t *testing.T) {
	if os.Getenv("AGENT_SHOTS") == "" {
		t.Skip("only to look at")
	}
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		switch n % 6 {
		case 1:
			aiUses(w, fmt.Sprint(n), "search_code", `{"text":"retry"}`)
		case 2:
			aiUses(w, fmt.Sprint(n), "list_commits", `{"file":"one.txt"}`)
		case 3:
			aiUses(w, fmt.Sprint(n), "read_file", `{"file":"one.txt","first_line":1,"last_line":2}`)
		case 4:
			aiUses(w, fmt.Sprint(n), "read_file", `{"file":"missing.txt"}`)
		case 5:
			aiUses(w, fmt.Sprint(n), "show_file_history", `{"file":"one.txt","first_line":1,"last_line":2}`)
		default:
			aiSays(w, "第二行是在 `feature` 分支加上的，原因写在提交说明里：\n\n- 第一次提交只有 **一行**\n- 第二次提交加了 `two`\n\n```go\nfor i := range 3 {\n\tretry(i)\n}\n```\n\n要看这几行的历史，点上面的按钮。")
		}
	})
	w, _ := newAIChatWindow(t, talk)
	a := w.s.activeApp()
	a.settings.Language, w.s.settings.Language, currentLanguage = "zh-Hans", "zh-Hans", "zh-Hans"
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	for _, name := range []string{"Typewriter", "Dracula"} {
		theme := themeChoices[name].build()
		a.settings.Theme, w.s.settings.Theme = name, name
		w.tt.Close()
		w.tt = ui.NewTester(func() { ui.Current().SetTheme(theme); w.s.view() }, 1280, 860)
		w.s.ai.view.folded, w.s.ai.view.mini = true, false
		shot := func(what string) { w.screenshot(what + "-" + name) }
		w.s.newAIChat("")
		shot("zh-empty")
		w.s.openAIGuide()
		w.frame()
		shot("zh-everything")
		w.tt.Type("分支")
		w.frame()
		shot("zh-everything-found")
		w.s.closeAIGuide()
		w.frame()
		w.put("one.txt 的第二行是谁加的，为什么？")
		shot("zh-chat")
		w.s.ai.view.folded = false
		w.s.newAIChat("")
		w.put("通用问题")
		shot("zh-wide")
		w.s.askDeleteAIChat(w.s.ai.current)
		shot("zh-delete")
		w.s.activeApp().confirm = nil
		w.s.ai.view.mini = true
		shot("zh-pill")
	}
}

func TestAIChatThatCannotBeSavedIsToldOf(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Yes.") })
	w, _ := newAIChatWindow(t, talk)
	// A file is where the folder should be.
	if err := os.WriteFile(w.s.ai.saver.dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	chat := w.put("Is it kept?")
	w.until("it is told", func() bool { return w.tt.HasText("The AI chat is not saved") })
	if len(chat.Entries) != 2 || chat.err != "" {
		t.Errorf("%+v", chat)
	}
	// Once there is room again, the next answer keeps all of it.
	if err := os.Remove(w.s.ai.saver.dir); err != nil {
		t.Fatal(err)
	}
	w.put("And now?")
	w.s.ai.saver.flush()
	if chats, _ := readAIChats(w.s.ai.saver.dir); len(chats) != 1 || len(chats[0].Entries) != 4 {
		t.Errorf("%d chats", len(chats))
	}
}

package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// On the Terminals page a chat turns the folder panel to the repositories the user
// asks for, reads what is in it, and leads to its pages without leaving.
func TestAIChatTurnsTheFolderPanel(t *testing.T) {
	tool, arguments := "", ""
	var bodies []string
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		bodies = append(bodies, body)
		if n%2 == 1 {
			aiUses(w, fmt.Sprint(n), tool, arguments)
			return
		}
		aiSays(w, "Done.")
	})
	w, keychain := newAIChatWindow(t, talk)
	s := w.s
	s.toggleAIChat()
	known, other := aNamedRepository(t, "lazyThing"), aNamedRepository(t, "other")
	if err := os.WriteFile(filepath.Join(known, "inside.txt"), []byte("only here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	agentGit(t, known, "add", ".")
	agentGit(t, known, "commit", "-qm", "two")
	ask := func(name, args string) (string, bool) {
		t.Helper()
		tool, arguments = name, args
		for _, tab := range s.allTabs() {
			tab.app.sshSecretBackend = keychain
			tab.app.recentRepositories = []recentRepository{{Path: known}, {Path: other}}
		}
		chat := w.put("Please")
		if chat.err != "" {
			t.Fatal(chat.err)
		}
		result := chat.Entries[len(chat.Entries)-2].Results[0]
		return result.Text, result.Failed
	}
	// From elsewhere it goes to the page that has the panel.
	if text, failed := ask(aiPanelTool, `{"repository":"other"}`); failed || !s.activeTab().isTerminals() || s.terminals.card.app.snapshot.Root != other {
		t.Errorf("from elsewhere: %s", text)
	}
	s.terminals.card.pinned = nil
	s.terminals.card.setOpen(false)
	w.until("the panel to close", func() bool { return s.terminals.card.app == nil })
	s.newAIChat("").Repo = ""
	s.ai.view.open = false
	w.frame()
	w.click("AI chat")
	w.frame()
	c := &s.terminals.card
	if !s.ai.view.shown() || s.ai.current.Repo != "" {
		t.Fatalf("the button opens no chat for all: %q", s.ai.current.Repo)
	}
	tabs := len(s.allTabs())
	text, failed := ask(aiPanelTool, `{"repository":"lazything"}`)
	if failed || c.app == nil || c.app.snapshot.Root != known || c.pinned == nil || !s.activeTab().isTerminals() || len(s.allTabs()) != tabs {
		t.Fatalf("%s", text)
	}
	if !strings.Contains(bodies[len(bodies)-2], `folder_panel`) {
		t.Error("the model is not told of the panel")
	}
	w.screenshot("panel-chat")
	// The keyboard stays with the question.
	w.until("the shell", func() bool {
		shell := s.terminals.target.app.activeTerminal()
		return shell != nil && shell.pane != nil && !shell.loading
	})
	for range 5 {
		w.frame()
	}
	if w.tt.Type("go on"); s.ai.current.draft != "go on" {
		t.Errorf("the keyboard left the chat, which has %q", s.ai.current.draft)
	}
	s.ai.current.draft = ""
	if _, name := s.aiLookingAt(s.ai.current, false); name == "" || name == "Terminals" {
		t.Errorf("looking at %q", name)
	}
	// It has no tab, and is read all the same: as the one on screen, and by its path.
	for _, args := range []string{`{"file":"inside.txt"}`, fmt.Sprintf(`{"file":"inside.txt","repo":%q}`, known)} {
		if text, failed := ask("read_file", args); failed || !strings.Contains(text, "only here") {
			t.Errorf("%s: %s", args, text)
		}
	}
	if text, _ := ask(aiFindTool, `{"words":"lazything"}`); !strings.Contains(text, `"in_folder_panel":true`) {
		t.Errorf("%s", text)
	}
	if text, failed := ask(aiPanelTool, `{"page":"branches"}`); failed || c.app.workspaceTab != sectionBranches {
		t.Errorf("%s", text)
	}
	// What a button leads to opens in the panel.
	if text, _ := ask("show_file", `{"file":"inside.txt"}`); text != aiOffered {
		t.Fatalf("%s", text)
	}
	w.click("Open: File · inside.txt")
	w.until("the file", func() bool {
		return c.app != nil && c.app.workspaceTab == sectionCode && c.app.code.active == "inside.txt"
	})
	for range 20 {
		w.frame()
		time.Sleep(5 * time.Millisecond)
	}
	chat := s.ai.current
	for id, state := range chat.opened {
		if state != "" {
			t.Errorf("the button %s says %q", id, state)
		}
	}
	if !s.activeTab().isTerminals() || len(s.allTabs()) != tabs {
		t.Error("the page was left")
	}
	w.screenshot("panel-chat-file")
	if text, failed := ask(aiPanelTool, `{"repository":"other","page":"graph"}`); failed || c.app.snapshot.Root != other || cardTabOf(c.app.workspaceTab) != sectionGraph {
		t.Errorf("%s", text)
	}
	if text, failed := ask(aiPanelTool, `{"repository":"no-such-thing"}`); !failed {
		t.Errorf("%s", text)
	}
	for _, args := range []string{`{}`, `{"repository":"other","follow_terminals":true}`, `{"page":"overview"}`} {
		if text, failed := ask(aiPanelTool, args); !failed {
			t.Errorf("%s: %s", args, text)
		}
	}
	// It goes back to what the terminals are in.
	if _, _ = ask(aiPanelTool, `{"follow_terminals":true}`); c.pinned != nil {
		t.Error("it is still pinned")
	}
	c.setOpen(false)
	w.until("the panel to close", func() bool { return c.app == nil })
	if seen, name := s.aiLookingAt(s.ai.current, true); name != "Terminals" || !strings.Contains(seen, "closed") {
		t.Errorf("%q: %s", name, seen)
	}
	// A terminal that the user asks for takes the keyboard from the chat.
	w.tt.Click("Your question")
	w.click("New terminal tab")
	w.until("the new terminal to have the keyboard", func() bool { return s.terminals.target.app.terminalFocused() })
	s.terminals.foldRail(true)
	w.until("the strip", func() bool { _, ok := w.tt.Find("Expand the list"); return ok })
	// One button for the chats: left of the commands, and in the strip while the
	// terminals are away.
	places := func() (found []ui.Rect) {
		for _, one := range w.tt.AccessAll() {
			if one.Role == ui.RoleButton && one.Name == "AI chat" {
				found = append(found, one.Bounds)
			}
		}
		return found
	}
	chats := places()
	if commands, ok := w.tt.Find("Terminal commands"); !ok || len(chats) != 1 || chats[0].X >= commands.X || commands.X-chats[0].X > 2*chats[0].W {
		t.Errorf("the buttons for the chats are at %v, the commands at %v", chats, commands)
	}
	w.screenshot("terminals-bar")
	s.terminals.card.setOpen(true)
	w.until("the card", func() bool { return s.terminals.card.app != nil })
	s.terminals.card.setFolded(true)
	w.until("the button in the strip", func() bool { chats := places(); return len(chats) == 1 && chats[0].X < 60 })
}

// A repository that the app has never seen opens in the panel when the user names
// it, and is among the recent ones then. A page that they ask for opens at once.
func TestAIChatOpensAnyRepositoryBesideTheTerminals(t *testing.T) {
	tool, arguments := "", ""
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if n%2 == 1 {
			aiUses(w, fmt.Sprint(n), tool, arguments)
			return
		}
		aiSays(w, "Done.")
	})
	w, keychain := newAIChatWindow(t, talk)
	s := w.s
	known := aNamedRepository(t, "known-one")
	beside := filepath.Join(filepath.Dir(known), "never-seen")
	strange := aNamedRepository(t, "strange-place")
	if err := os.CopyFS(beside, os.DirFS(known)); err != nil {
		t.Fatal(err)
	}
	putAgentFile(t, filepath.Join(strange, "read.me"), "one\ntwo\nthree\n")
	s.showTerminals()
	dir := s.activeApp().dataDir()
	w.until("the lists to be read", func() bool {
		return !slices.ContainsFunc(s.allTabs(), func(tab *tab) bool { return !tab.app.historyLoaded })
	})
	// What the window found out about its own entries is stored a moment later.
	written := time.Time{}
	w.until("the list to stay", func() bool {
		if list := loadRecentRepositories(dir); len(list) != 1 || list[0].Name != "Mine" {
			written = time.Now()
			if err := saveRecentRepositories(dir, []recentRepository{{Path: known, LastOpened: 1767225600, Name: "Mine"}}); err != nil {
				t.Fatal(err)
			}
		}
		return time.Since(written) > 300*time.Millisecond
	})
	for _, tab := range s.allTabs() {
		tab.app.recentRepositories = loadRecentRepositories(dir)
	}
	s.openAIChat()
	s.newAIChat("")
	ask := func(question, name, args string) (string, bool) {
		t.Helper()
		tool, arguments = name, args
		for _, tab := range s.allTabs() {
			tab.app.sshSecretBackend = keychain
		}
		chat := w.put(question)
		if chat.err != "" {
			t.Fatal(chat.err)
		}
		result := chat.Entries[len(chat.Entries)-2].Results[0]
		return result.Text, result.Failed
	}
	c := &s.terminals.card
	recent := func(path string) bool {
		for _, list := range [][]recentRepository{loadRecentRepositories(dir), s.activeApp().recentRepositories} {
			if len(list) == 0 || list[0].Path != cleanRecentPath(path) || list[0].Branch != "main" {
				return false
			}
		}
		return true
	}
	// A text that the model read may name one too: that is for the user to press.
	if text, failed := ask("Please", aiPanelTool, fmt.Sprintf(`{"repository":%q}`, strange)); failed || text != aiOffered || c.app != nil {
		t.Fatalf("%s", text)
	}
	tabs := len(s.allTabs())
	if text, failed := ask("Show Never Seen here", aiPanelTool, `{"repository":"never seen","page":"branches"}`); failed || c.app == nil || c.app.snapshot.Root != beside || c.app.workspaceTab != sectionBranches {
		t.Fatalf("%s", text)
	}
	if !recent(beside) {
		t.Errorf("recent: %+v", loadRecentRepositories(dir))
	}
	if text, failed := ask("Open read.me of "+strange, "show_file", fmt.Sprintf(`{"file":"read.me","line":2,"repo":%q,"now":true}`, strange)); failed || c.app.snapshot.Root != strange || c.app.code.active != "read.me" {
		t.Fatalf("%s", text)
	}
	kept := 0
	for _, one := range loadRecentRepositories(dir) {
		if one.Path == cleanRecentPath(beside) || one.Path == cleanRecentPath(known) && one.Name == "Mine" {
			kept++
		}
	}
	if !recent(strange) || kept != 2 {
		t.Errorf("recent: %+v", loadRecentRepositories(dir))
	}
	for range 5 {
		w.frame()
	}
	if w.tt.Type("go on"); s.ai.current.draft != "go on" {
		t.Errorf("the keyboard left the chat, which has %q", s.ai.current.draft)
	}
	s.ai.current.draft = ""
	if !s.activeTab().isTerminals() || len(s.allTabs()) != tabs {
		t.Error("the page was left")
	}
	w.screenshot("panel-any-repository")
	// Settings need no repository, and a page without a place in the panel has a tab.
	if text, failed := ask("Open the AI settings", "show_page", `{"page":"settings_ai","now":true}`); failed || !s.activeApp().settingsUI.open {
		t.Errorf("%s", text)
	}
	s.activeApp().closeSettings()
	if text, failed := ask("Its overview", "show_page", `{"page":"overview","now":true}`); failed || s.activeTab().path() != strange || s.activeApp().workspaceTab != sectionOverview {
		t.Errorf("%s, on %s", text, s.activeTab().path())
	}
}

package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// aNamedRepository is a repository in a folder of this name.
func aNamedRepository(t *testing.T, name string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	agentGit(t, root, "init", "-b", "main")
	agentGit(t, root, "config", "user.name", "T")
	agentGit(t, root, "config", "user.email", "t@example.com")
	agentGit(t, root, "commit", "--allow-empty", "-m", "one")
	return root
}

func TestAIChatOpensRepositories(t *testing.T) {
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
	ask := func(name, args string) (string, bool) {
		t.Helper()
		tool, arguments = name, args
		for _, tab := range s.allTabs() {
			tab.app.sshSecretBackend = keychain
		}
		chat := w.put("Please")
		if chat.err != "" {
			t.Fatal(chat.err)
		}
		result := chat.Entries[len(chat.Entries)-2].Results[0]
		return result.Text, result.Failed
	}
	known, twin, other, strange := aNamedRepository(t, "lazyThing"), aNamedRepository(t, "twin"), aNamedRepository(t, "twin"), aNamedRepository(t, "strange")
	recent := func() {
		for _, tab := range s.allTabs() {
			tab.app.recentRepositories = []recentRepository{{Path: known, LastOpened: 1767225600}, {Path: twin}, {Path: other, InMore: true}, {Path: "/plain", EditorOnly: true}}
		}
	}
	first := s.activeTab()
	// A chat about one repository knows of the others too.
	for _, repo := range []string{w.root, ""} {
		recent()
		s.activateTab(first)
		s.newAIChat(repo)
		if text, failed := ask(aiFindTool, `{}`); failed || !strings.Contains(text, `"recent_count":3`) || !strings.Contains(text, `"open_count":1`) || strings.Contains(text, "/plain") {
			t.Errorf("%s", text)
		}
		if text, _ := ask(aiFindTool, `{"words":"lazy thing"}`); !strings.Contains(text, `"matching":1`) || !strings.Contains(text, "lazyThing") {
			t.Errorf("%s", text)
		}
		if text, failed := ask(aiOpenTool, `{"repository":"twin"}`); !failed || !strings.Contains(text, twin) || !strings.Contains(text, other) {
			t.Errorf("%s", text)
		}
		if text, failed := ask(aiOpenTool, `{"repository":"nothing-like-it"}`); !failed || !strings.Contains(text, aiFindTool) {
			t.Errorf("%s", text)
		}
		if text, failed := ask(aiOpenTool, `{"repository":"/no/such/place"}`); !failed {
			t.Errorf("%s", text)
		}
		before := len(s.allTabs())
		if text, failed := ask(aiOpenTool, `{"repository":"lazything"}`); failed || !strings.Contains(text, known) || s.activeTab().path() != known || len(s.allTabs()) != before+1 {
			t.Fatalf("%s, on %s", text, s.activeTab().path())
		}
		w.screenshot("chat-opened")
		// A page that comes up behind the chat leaves it the keyboard.
		s.activeApp().setWorkspaceTab(sectionHistory)
		for range 5 {
			w.frame()
		}
		if w.tt.Type("go on"); s.ai.current.draft != "go on" {
			t.Errorf("the keyboard left the chat, which has %q", s.ai.current.draft)
		}
		s.ai.current.draft = ""
		if !strings.Contains(strings.Join(w.tt.Texts(), "\n"), "Opened a repository · lazything") || !s.ai.view.shown() {
			t.Errorf("%q", w.tt.Texts())
		}
		// Again only goes there.
		s.activateTab(first)
		if _, failed := ask(aiOpenTool, fmt.Sprintf(`{"repository":%q}`, known)); failed || s.activeTab().path() != known || len(s.allTabs()) != before+1 {
			t.Error("it is open twice")
		}
		s.closeTab(s.activeTab())
		w.frame()
	}
	// What the app does not know waits for the user.
	recent()
	text, failed := ask(aiOpenTool, fmt.Sprintf(`{"repository":%q}`, strange))
	if failed || text != aiOffered || s.activeTab().path() == strange {
		t.Fatalf("%s", text)
	}
	w.screenshot("chat-offers-repository")
	w.click("Open: Repository · " + strange)
	w.until("it is open", func() bool { return s.activeTab().path() == strange })
}

func TestAIChatNamesPagesAsTheUserKnowsThem(t *testing.T) {
	for id, want := range map[string]string{"settings_workspace": "Settings > Workspace", "changes": "Changes", "odd": "odd"} {
		if got := agentPageTitle(id); got != want {
			t.Errorf("%s is %q", id, got)
		}
	}
}

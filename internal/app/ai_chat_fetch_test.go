package app

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// A chat fetches only once the user has pressed the button, the repository that the
// button names whatever tab is in front, and moves no branch of the user's.
func TestAIChatFetchesByAButton(t *testing.T) {
	arguments, tool := "", aiFetchTool
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if n%2 == 1 {
			aiUses(w, fmt.Sprint(n), tool, arguments)
			return
		}
		aiSays(w, "Press the button.")
	})
	w, keychain := newAIChatWindow(t, talk)
	s, first, firstTab := w.s, w.s.activeApp(), w.s.activeTab()
	ask := func() (string, bool) {
		t.Helper()
		for _, tab := range s.allTabs() {
			tab.app.sshSecretBackend = keychain
		}
		chat := w.put("Please fetch")
		if chat.err != "" {
			t.Fatal(chat.err)
		}
		result := chat.Entries[len(chat.Entries)-2].Results[0]
		return result.Text, result.Failed
	}
	arguments = `{}`
	if text, failed := ask(); !failed || !strings.Contains(text, "no remote to fetch from") {
		t.Errorf("without a remote: %s", text)
	}

	// Another one, with a commit and a branch on its server that it does not know.
	shop, server, elsewhere := aNamedRepository(t, "shop"), t.TempDir(), t.TempDir()
	agentGit(t, server, "init", "-q", "--bare", "-b", "main")
	agentGit(t, shop, "remote", "add", "origin", server)
	agentGit(t, shop, "push", "-q", "-u", "origin", "main")
	agentGit(t, elsewhere, "clone", "-q", server, ".")
	agentGit(t, elsewhere, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "from afar")
	agentGit(t, elsewhere, "push", "-q", "origin", "main", "main:news")
	known := func() string { return agentGit(t, shop, "for-each-ref", "--format=%(refname:short)", "refs/remotes") }
	was := agentGit(t, shop, "rev-parse", "main")
	// Otherwise the app fetches by itself as it opens a repository.
	s.settings.AutoFetchInterval, first.settings.AutoFetchInterval = 0, 0
	s.openTab(shop)
	w.until("it is open", func() bool {
		a := s.activeApp()
		return a != first && a.state == stateReady && len(a.snapshot.Remotes) == 1
	})
	a := s.activeApp()

	// A general chat has to say which: the button may be pressed with another tab.
	chat := s.newAIChat("")
	chat.Repo = ""
	w.frame()
	if text, failed := ask(); !failed || !strings.Contains(text, "full path") {
		t.Errorf("without a repository: %s", text)
	}
	arguments = fmt.Sprintf(`{"repo":%q}`, shop)
	if text, failed := ask(); failed || text != aiOffered {
		t.Fatalf("%s", text)
	}
	if a.fetching != nil || strings.Contains(known(), "news") {
		t.Fatal("it was fetched without the user")
	}
	if !w.tt.HasText("Your files and your own branches stay as they are") {
		t.Error("the button does not say what it leaves alone")
	}
	w.screenshot("chat-fetch")
	s.activateTab(firstTab)
	w.frame()
	button := "Fetch: Fetch from the remotes · shop"
	w.click(button)
	w.until("the fetch", func() bool { return slices.Contains(w.tt.Texts(), "Fetched from the remotes") })
	w.frame()
	w.screenshot("chat-fetch-done")
	if !strings.Contains(known(), "origin/news") || agentGit(t, shop, "rev-parse", "main") != was || a.lastFetched.IsZero() || !first.lastFetched.IsZero() {
		t.Errorf("knows %q, main moved: %v", known(), agentGit(t, shop, "rev-parse", "main") != was)
	}
	tool = "list_branches"
	if text, _ := ask(); !strings.Contains(text, "[behind 1]") || !strings.Contains(text, "last fetched all remotes at "+time.Now().Format("2006-01-02")) {
		t.Errorf("%s", text)
	}

	// A server that is gone is told under the button, and it can be pressed again.
	if err := os.Rename(server, server+"-gone"); err != nil {
		t.Fatal(err)
	}
	chat = s.newAIChat("")
	chat.Repo, tool = "", aiFetchTool
	w.frame()
	ask()
	call := chat.Entries[len(chat.Entries)-3].Calls[0].ID
	w.click(button)
	w.until("the failure", func() bool { said := chat.opened[call]; return said != "" && said != aiOpening })
	w.frame()
	if said := chat.opened[call]; said == aiFetched || said != a.fetchFailure() {
		t.Errorf("%q, and the app says %q", said, a.fetchFailure())
	}
	w.screenshot("chat-fetch-failed")
	if err := os.Rename(server+"-gone", server); err != nil {
		t.Fatal(err)
	}
	w.click(button)
	w.until("the second fetch", func() bool { return chat.opened[call] == aiFetched })

	// Nothing that changes a branch is there, whatever it is called.
	for _, one := range aiTools(chat, *s.currentSettings()) {
		if strings.Contains(one.name, "pull_") || strings.Contains(one.name, "push") || strings.Contains(one.name, "merge") {
			t.Errorf("a chat has %s", one.name)
		}
	}
}

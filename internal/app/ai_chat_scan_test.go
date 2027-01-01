package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A chat fills in and starts the scan of a folder; only the user's press on Add
// puts what was found into the Workbench.
func TestAIChatScansAFolderForTheWorkbench(t *testing.T) {
	arguments := ""
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if n%2 == 1 {
			aiUses(w, fmt.Sprint(n), aiScanTool, arguments)
			return
		}
		aiSays(w, "Press Add.")
	})
	w, keychain := newAIChatWindow(t, talk)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	s := w.s
	team := filepath.Join(filepath.Dir(aNamedRepository(t, "aside")), "团队 项目")
	for _, name := range []string{"alpha", filepath.Join("deep", "beta")} {
		root := filepath.Join(team, name)
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		agentGit(t, root, "init", "-b", "main")
	}
	s.openAIChat()
	s.newAIChat("")
	ask := func(question, folder string) (string, bool) {
		t.Helper()
		arguments = fmt.Sprintf(`{"folder":%q}`, folder)
		for _, tab := range s.allTabs() {
			tab.app.sshSecretBackend = keychain
			tab.app.recentRepositories = []recentRepository{{Path: filepath.Join(filepath.Dir(team), "aside")}}
		}
		chat := w.put(question)
		if chat.err != "" {
			t.Fatal(chat.err)
		}
		result := chat.Entries[len(chat.Entries)-2].Results[0]
		return result.Text, result.Failed
	}
	for _, folder := range []string{filepath.Join(team, "missing"), "no such folder", "ssh://me@host/work"} {
		if text, failed := ask("Add them", folder); !failed || s.activeApp().workbench != nil {
			t.Errorf("%s: %s", folder, text)
		}
	}
	// By its name, which is beside a repository that is known, and in any script.
	text, failed := ask("把团队项目目录下的所有仓库加到工作台", "团队项目")
	a := s.activeApp()
	if failed || a.workbench == nil || a.workbench.scan == nil || !strings.Contains(text, `"new_repositories":2`) || !strings.Contains(text, `"finished":true`) {
		t.Fatalf("%s", text)
	}
	t.Cleanup(a.stopWorkbench)
	wb := a.workbench
	if wb.scan.root != team || len(wb.config.Repos) != 0 {
		t.Errorf("%q, and %d are in the Workbench", wb.scan.root, len(wb.config.Repos))
	}
	for range 5 {
		w.frame()
	}
	w.screenshot("chat-scan")
	// The scan is in front of the chat, and so has the keyboard.
	if s.ai.view.writing() {
		t.Error("the chat behind the scan kept the keyboard")
	}
	// Asked again it begins anew, and leaves the choice to the user again.
	if text, failed = ask("Scan it again", team); failed || wb.scan == nil || wb.scan.selected() != 2 {
		t.Fatalf("%s", text)
	}
	s.ai.view.open = false
	w.frame()
	w.click("Add selected")
	w.frame()
	if wb.scan != nil || len(wb.config.Repos) != 2 {
		t.Errorf("%d are in the Workbench", len(wb.config.Repos))
	}
	if text, failed = ask("And once more", team); failed || !strings.Contains(text, `"new_repositories":0`) || !strings.Contains(text, `"already_in_workbench":2`) {
		t.Errorf("%s", text)
	}
}

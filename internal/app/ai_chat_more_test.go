package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// aiUse is what a tool of the chat gives the model.
func (w *agentWindow) aiUse(name, arguments string) aichat.Result {
	w.t.Helper()
	work := &aiWork{shell: w.s, chat: &aiChat{ID: "one", Repo: w.root}, ctx: w.t.Context()}
	done := make(chan aichat.Result, 1)
	go func() {
		done <- work.use(aichat.Call{ID: "a", Name: name, Arguments: json.RawMessage(arguments)}, aiResultMost)
	}()
	var result aichat.Result
	w.until(name, func() bool {
		select {
		case result = <-done:
			return true
		default:
			return false
		}
	})
	return result
}

func TestAIChatKnowsTheAppItself(t *testing.T) {
	w := newAgentWindow(t)
	w.s.activeApp().settings.AIServices = []aiService{{Name: "Mine", Address: "https://secret.example.com", Models: []aiModel{{ID: "m-1"}}}}
	for arguments, want := range map[string]string{
		`{"words":"how do I undo discarded lines"}`:     "Safety Journal",
		`{"words":"connect coding agent MCP"}`:          "at the\nbottom of Home",
		`{"words":"open command palette shortcut key"}`: "Cmd/Ctrl+Shift+P",
		`{}`:                            "- Resolving conflicts",
		`{"words":"zzzqqq frobnicate"}`: "says nothing about that",
	} {
		result := w.aiUse("app_help", arguments)
		if result.Failed || !strings.Contains(result.Text, want) || len(result.Text) > aiHelpMost+3000 {
			t.Errorf("%s: %d bytes without %q: %.300s", arguments, len(result.Text), want, result.Text)
		}
	}
	result := w.aiUse("app_settings", `{}`)
	if result.Failed || !strings.Contains(result.Text, `"mcp":{"on":true`) || !strings.Contains(result.Text, "Mine: m-1") || strings.Contains(result.Text, "secret.example") {
		t.Error(result.Text)
	}
	result = w.aiUse("app_settings", `{"search":"font size"}`)
	if !strings.Contains(result.Text, `"label":"Buffer font size"`) || strings.Contains(result.Text, "Start page") {
		t.Error(result.Text)
	}
}

// Every language of the guide has the parts of the English one, in its order.
func TestAIChatGuideInEveryLanguage(t *testing.T) {
	english := guideSections(readGuide(t, "en"))
	for _, choice := range languageChoices {
		if got := guideSections(readGuide(t, choice.Code)); len(got) != len(english) {
			t.Errorf("%s has %d parts of %d", choice.Code, len(got), len(english))
		}
	}
	if text := findHelp(aiGuides("zh-Hans"), aiHelpWords("resolve conflicts")); !strings.Contains(text, "冲突") {
		t.Errorf("%.300s", text)
	}
}

func readGuide(t *testing.T, language string) string {
	t.Helper()
	content, err := documentationFiles.ReadFile("docs/" + language + ".md")
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestShellPathsOfADrive(t *testing.T) {
	for name, want := range map[string]string{
		"/mnt/c/work/app": `C:\work\app`, "/c/work/app/": `C:\work\app\`, "/cygdrive/d/x": `D:\x`, "/mnt/c": `C:\`, "/C/a": `C:\a`,
		"/home/me/app": "", "/mnt/data/app": "", `C:\work`: "", "work/app": "", "/": "", "": "",
	} {
		if got, ok := shellDrivePath(name); got != want || ok != (want != "") {
			t.Errorf("%q: %q %v, not %q", name, got, ok, want)
		}
	}
	if runtime.GOOS != "windows" {
		return
	}
	// An agent in such a shell reaches its repository and the files in it.
	w := newAgentWindow(t)
	for _, mount := range []string{"/mnt/", "/"} {
		root := mount + strings.ToLower(w.root[:1]) + filepath.ToSlash(w.root[2:])
		for _, call := range [][2]string{
			{"show_file", `{"repo":"` + root + `","file":"` + root + `/one.txt"}`},
			{"open_repository", `{"path":"` + root + `"}`}, {"open_repository", `{"address":"` + root + `"}`},
		} {
			w.want(w.follow(w.ask(w.bridge, call[0], call[1])), agentDone, "")
		}
	}
}

func (w *agentWindow) agree() {
	w.t.Helper()
	a := w.s.activeApp()
	run := a.confirm.run
	a.confirm = nil
	run()
	w.until("it is done", func() bool { return !a.actionBusy && a.confirm == nil })
}

func TestAgentPlansTheRebaseOfAnotherBranch(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	second := strings.TrimSpace(agentGit(t, w.root, "rev-parse", "feature"))
	agentGit(t, w.root, "checkout", "-q", "main")
	a.beginRefresh()
	w.until("it is on main", func() bool { return a.snapshot.Branch == "main" && !a.actionBusy })
	// What does not fit is refused before anything is switched.
	w.want(w.follow(w.ask(w.bridge, "prepare_rebase_plan", `{"onto":"main","branch":"feature","steps":[{"commit":"abcdef12","action":"pick"}]}`)), agentFailed, "invalid_params")
	w.want(w.follow(w.ask(w.bridge, "prepare_rebase_plan", `{"onto":"main","branch":"nope","steps":[{"commit":"`+second+`","action":"pick"}]}`)), agentFailed, "invalid_params")

	arguments := `{"onto":"main","branch":"feature","steps":[{"commit":"` + second + `","action":"reword"}]}`
	w.ask(w.bridge, "prepare_rebase_plan", arguments)
	w.until("it asks", func() bool { return a.confirm != nil })
	a.confirm = nil // no
	w.until("it is over", func() bool { return !a.rebasePlanEditorOpen })
	if a.snapshot.Branch != "main" {
		t.Fatal("it switched without a yes")
	}
	w.ask(w.bridge, "prepare_rebase_plan", arguments)
	w.until("it asks again", func() bool { return a.confirm != nil })
	w.agree()
	w.until("the plan is open", func() bool { return a.rebasePlanEditorOpen && strings.Contains(a.rebasePlanText, "reword") })
	if a.snapshot.Branch != "feature" {
		t.Errorf("on %s", a.snapshot.Branch)
	}
}

func TestAgentShowsTheConflicts(t *testing.T) {
	root := agentRepository(t)
	agentGit(t, root, "checkout", "-q", "-b", "other", "main")
	if err := os.WriteFile(filepath.Join(root, "one.txt"), []byte("uno\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	agentGit(t, root, "commit", "-qam", "third")
	w := newAgentWindowAt(t, root)
	w.want(w.ask(w.bridge, "show_conflicts", `{}`), agentFailed, "target_not_found")
	a := w.s.activeApp()
	a.beginRepositoryActionMessage("", "", func(ctx context.Context, session repository.Session) error {
		return exec.CommandContext(ctx, "git", "-C", root, "-c", "user.name=a", "-c", "user.email=a@b.c", "merge", "feature").Run()
	}, nil)
	w.until("there is a conflict", func() bool { return hasConflictedFiles(a.snapshot.Files) && !a.actionBusy })
	result := w.want(w.follow(w.ask(w.bridge, "show_conflicts", `{}`)), agentDone, "")
	if result["file"] != "one.txt" || fmt.Sprint(result["conflicts"]) != "[one.txt]" {
		t.Errorf("%v", result)
	}
	w.until("the conflict is on screen", func() bool { return a.conflictState != nil })
	w.screenshot("conflict-shown")
	w.want(w.ask(w.bridge, "show_conflicts", `{"file":"two.txt"}`), agentFailed, "target_not_found")
}

func TestAgentReadsTheChecksOfACommit(t *testing.T) {
	w, session := newCheckedWindow(t)
	session.set("abcdef0", "failure", "success")
	session.log = "step\n##[error]Tests failed\n"
	head := strings.TrimSpace(agentGit(t, w.root, "rev-parse", "main"))
	result := w.want(w.follow(w.ask(w.bridge, "get_commit_checks", `{"commit":"main"}`)), agentDone, "")
	checks, _ := result["checks"].(map[string]any)
	if result["hash"] != head || checks["state"] != "failed" || checks["passed"] != 1.0 {
		t.Errorf("%v", result)
	}
	result = w.want(w.follow(w.ask(w.bridge, "get_check_log", `{"commit":"main"}`)), agentDone, "")
	if text, _ := result["log"].(string); result["head"] != head || !strings.Contains(text, "Tests failed") {
		t.Errorf("%v", result)
	}
	w.want(w.follow(w.ask(w.bridge, "get_commit_checks", `{"commit":"nowhere"}`)), agentFailed, "target_not_found")
	w.want(w.follow(w.ask(w.bridge, "get_check_log", `{"commit":"main","request":"42"}`)), agentFailed, "invalid_params")
}

func TestAIChatComesToAnEndAndCountsTheCache(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if strings.Contains(body, "Do not use a tool again") {
			fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"All I found."},"finish_reason":"stop"}],"usage":{"prompt_tokens":5000,"completion_tokens":100,"prompt_cache_hit_tokens":4000}}`+"\n\n")
			return
		}
		aiUses(w, fmt.Sprint("c", n), "read_file", `{"file":"one.txt"}`)
	})
	w, _ := newAIChatWindow(t, talk)
	chat := w.put("Look everywhere.")
	if last := chat.Entries[len(chat.Entries)-1]; chat.err != "" || last.Text != "All I found." || len(chat.Entries) != 2*aiRoundsMost {
		t.Fatalf("%q, %d entries", chat.err, len(chat.Entries))
	}
	if chat.Input != 5000 || chat.Cached != 4000 || !strings.Contains(strings.Join(w.tt.Texts(), "\n"), "1.1K tokens used") {
		t.Errorf("%d %d %q", chat.Input, chat.Cached, w.tt.Texts())
	}
}

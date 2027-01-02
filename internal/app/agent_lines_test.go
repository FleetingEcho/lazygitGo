package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"

	"github.com/egoist/mygo/ui/editor"
)

// An agent that asks for a line is told the one the page is at, also where the
// file has no such line, and a line folded away in the diff is unfolded.
func TestAgentIsToldTheLineThePageIsAt(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	w.until("a quiet repository", func() bool { return !a.refreshBusy && !a.repositoryDetailsLoading })
	text := func(changed ...int) []byte {
		lines := make([]string, 200)
		for i := range lines {
			lines[i] = fmt.Sprint("line ", i+1)
		}
		for _, line := range changed {
			lines[line-1] += " changed"
		}
		return []byte(strings.Join(lines, "\n") + "\n")
	}
	write := func(name string, content []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(w.root, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("long.txt", text())
	write("gone.txt", []byte("one\ntwo\n"))
	write("binary.dat", []byte{0, 1, 2})
	agentGit(t, w.root, "add", ".")
	agentGit(t, w.root, "commit", "-qm", "Files")
	write("long.txt", text(100))
	agentGit(t, w.root, "commit", "-qam", "Change line 100")
	write("long.txt", text(100, 20))
	agentGit(t, w.root, "add", "long.txt")
	write("long.txt", append(text(100, 20), "one more\n"...))
	if err := os.Remove(filepath.Join(w.root, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	write("binary.dat", []byte{0, 3, 4})
	write("fresh.txt", []byte("only\n"))

	// at is 0 where the page has no such line, and there the answer has none.
	show := func(tool, arguments string, asked, at int) {
		t.Helper()
		result := w.want(w.follow(w.ask(w.bridge, tool, arguments)), agentDone, "")
		line, _ := result["line"].(float64)
		requested, _ := result["requested_line"].(float64)
		want := 0
		if at != asked {
			want = asked
		}
		if int(line) != at || int(requested) != want {
			t.Errorf("%s %s: line %v, requested %v, want %d and %d", tool, arguments, line, requested, at, want)
		}
	}
	// inView waits for the line to be at the top, or as near as the diff scrolls.
	inView := func(line int) {
		t.Helper()
		w.until(fmt.Sprintf("line %d in view", line), func() bool {
			w.settle()
			state := a.diffState
			if a.workspaceTab == sectionHistory {
				state = a.commitDiffState
			}
			if a.changesDiffTarget != nil || a.historyDiffTarget != nil || state == nil || state.ViewportHeight() <= 0 {
				return false
			}
			index, _ := diffLineAt(state, line)
			top, next := state.LineTop(editor.DiffNew, index), state.LineTop(editor.DiffNew, index+1)
			return next > top && top >= state.ScrollY()-1 && next <= state.ScrollY()+state.ViewportHeight()+1
		})
	}

	show("show_changes", `{"file":"long.txt","side":"staged","line":20}`, 20, 20)
	inView(20)
	show("show_changes", `{"file":"long.txt","side":"staged","line":9999}`, 9999, 200)
	inView(200)
	show("show_changes", `{"file":"long.txt","side":"unstaged","line":9999}`, 9999, 201)
	inView(201)
	show("show_changes", `{"file":"long.txt","side":"unstaged","line":90}`, 90, 90)
	inView(90)
	show("show_changes", `{"file":"fresh.txt","line":99}`, 99, 1)
	show("show_changes", `{"file":"gone.txt","line":2}`, 2, 0)
	show("show_changes", `{"file":"binary.dat","line":1}`, 1, 0)
	if result := w.want(w.ask(w.bridge, "show_changes", `{"file":"long.txt"}`), agentDone, ""); result["line"] != nil || result["requested_line"] != nil {
		t.Errorf("without a line: %v", result)
	}

	show("show_commit", `{"commit":"HEAD","file":"long.txt","line":100}`, 100, 100)
	inView(100)
	show("show_commit", `{"commit":"HEAD","file":"long.txt","line":30}`, 30, 30)
	inView(30)
	show("show_commit", `{"commit":"HEAD","file":"long.txt","line":777}`, 777, 200)
	inView(200)

	show("show_file", `{"file":"fresh.txt","line":1}`, 1, 1)
	show("show_file", `{"file":"binary.dat","line":5}`, 5, 0)
	result := w.want(w.follow(w.ask(w.bridge, "show_file", `{"file":"long.txt","line":9999}`)), agentDone, "")
	if line, _ := result["line"].(float64); line < 201 || line > 202 || result["requested_line"] != 9999.0 {
		t.Errorf("show_file: %v", result)
	}
}

// A patch without its files has only some lines: the nearest one is taken.
func TestDiffLineAtOfAPatchAlone(t *testing.T) {
	build := func(patch string) *editor.DiffState {
		t.Helper()
		state, err := buildDiffState(editor.DiffUnified, false, repository.File{Path: "a.txt"}, repository.Diff{Patch: patch}, repository.DiffOptions{ContextLines: 3})
		if err != nil || state == nil {
			t.Fatal(state, err)
		}
		return state
	}
	head := "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n"
	state := build(head + "@@ -10,2 +10,3 @@\n ten\n+new\n eleven\n@@ -40,2 +41,1 @@\n-gone\n forty\n")
	for line, want := range map[int][2]int{1: {0, 10}, 10: {0, 10}, 11: {1, 11}, 12: {2, 12}, 20: {2, 12}, 35: {3, 41}, 41: {3, 41}, 900: {3, 41}, 0: {0, 0}} {
		if index, at := diffLineAt(state, line); index != want[0] || at != want[1] {
			t.Errorf("line %d: %d, %d, want %v", line, index, at, want)
		}
	}
	if _, at := diffLineAt(build(head+"@@ -1,2 +0,0 @@\n-one\n-two\n"), 1); at != 0 {
		t.Errorf("a file without lines has line %d", at)
	}
	if _, at := diffLineAt(nil, 3); at != 0 {
		t.Errorf("no diff has line %d", at)
	}
}

// Several pages that agents want to show can be told apart, and the same one is
// offered once, whatever is said beside it.
func TestAgentPagesAreOfferedByWhatTheyShow(t *testing.T) {
	w, inside := agentAtTerminals(t)
	folder := repoName(w.root)
	inside.caller.Agent, inside.caller.Folder = "claude-code", w.root
	outside := w.bridge
	outside.caller.Agent = "codex-mcp-client"
	text := []byte("one\nstaged\n")
	if err := os.WriteFile(filepath.Join(w.root, "one.txt"), text, 0o600); err != nil {
		t.Fatal(err)
	}
	agentGit(t, w.root, "add", "one.txt")
	if err := os.WriteFile(filepath.Join(w.root, "one.txt"), append(text, "later\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	w.want(w.follow(w.ask(inside, "show_file", `{"file":"two.txt","line":1}`)), agentDone, "")
	w.until("what was opened", func() bool { return w.tt.HasText("Claude Code · " + folder + " opened: Editor · two.txt:1") })

	first := w.ask(outside, "show_changes", `{"file":"one.txt","side":"staged","line":2,"note":"Look"}`)
	w.want(first, agentQueued, "")
	again := w.ask(outside, "show_changes", `{"note":"Look here", "line":2,"side":"staged","file":"one.txt"}`)
	w.want(again, agentQueued, "")
	if first.Task != again.Task {
		t.Error("the same page is offered twice")
	}
	other := w.ask(outside, "show_changes", `{"file":"one.txt","side":"unstaged"}`)
	w.want(other, agentQueued, "")
	if other.Task == first.Task {
		t.Error("the other side is taken for the same page")
	}
	wants := "Codex · " + folder + " wants to show you: Changes · one.txt"
	w.until("both offers", func() bool { return w.tt.HasText(wants+":2 · Staged") && w.tt.HasText(wants+" · Unstaged") })
}

func TestAgentPageTitle(t *testing.T) {
	root := t.TempDir()
	long := strings.Repeat("folder/", 20) + "end.go"
	for want, about := range map[string]func(string) string{
		"Editor": nil,
		"Editor · a/b.go:3": func(root string) string {
			return agentFileAt(root, filepath.Join(root, "a", "b.go"), 3, 0)
		},
		"Editor · a.go:3–7 · main": func(root string) string { return agentAbout(agentFileAt(root, "a.go", 3, 7), "", "main") },
		"Editor · 01234567":        func(string) string { return agentRefName(strings.Repeat("0123456789", 4)) },
		"Editor · deadbeef-branch": func(string) string { return agentRefName("deadbeef-branch") },
	} {
		if got := (agentPage{name: "Editor", about: about, root: root}).title(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	if got := agentFileAt(root, long, 12, 0); !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "/end.go:12") || len([]rune(got)) > agentTitleLimit+3 {
		t.Errorf("a long path: %q", got)
	}
}

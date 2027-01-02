package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"

	"github.com/egoist/mygo/ui/editor"
)

// What is on screen is told with the side of a change, and the lines that are
// selected in its diff, to agents and to the AI chat alike.
func TestTheSelectionSaysWhichDiffAndLinesAreOnScreen(t *testing.T) {
	w := newAgentWindow(t)
	s, a := w.s, w.s.activeApp()
	s.currentSettings().AgentSelection = true
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(w.root, "one.txt"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("one\nstaged text\n")
	agentGit(t, w.root, "add", "one.txt")
	write("one\nlater text\nmore\n")
	a.refreshRepositoryCaches()
	w.until("the change", func() bool {
		return len(a.snapshot.Files) == 1 && a.snapshot.Files[0].Staged && a.snapshot.Files[0].Unstaged
	})

	type seen struct {
		Side, Other, Code string
		Picked            []pickedLines
	}
	check := func(what string, want seen, name string) {
		t.Helper()
		result := w.want(w.ask(w.bridge, "get_selection", `{}`), agentDone, "")
		words, looking := s.aiLookingAt(&aiChat{}, true)
		var chat map[string]any
		if err := json.Unmarshal([]byte(words), &chat); err != nil {
			t.Fatal(err)
		}
		for who, told := range map[string]map[string]any{"an agent": result, "the chat": chat} {
			text, _ := json.Marshal(told)
			var now selectedNow
			if err := json.Unmarshal(text, &now); err != nil {
				t.Fatal(err)
			}
			if got := (seen{now.Side, now.Other, now.Code, now.Picked}); now.Page != "changes" || now.File != "one.txt" || !reflect.DeepEqual(got, want) {
				t.Errorf("%s: %s is told %s", what, who, text)
			}
		}
		if looking != name {
			t.Errorf("%s: the chat is looking at %q, want %q", what, looking, name)
		}
	}
	// The user chooses the sides here, without an agent.
	choose := func(staged bool, text string) {
		t.Helper()
		a.showChangedFileOn("one.txt", staged)
		w.until("the diff", func() bool {
			w.settle()
			return a.changesDiffRead("one.txt") && a.diffState != nil && strings.Contains(a.diffPatch, "+"+text)
		})
	}
	choose(true, "staged text")
	check("staged", seen{Side: "staged", Other: "unstaged"}, "one.txt · Staged")
	choose(false, "later text")
	check("unstaged", seen{Side: "unstaged", Other: "staged"}, "one.txt · Unstaged")

	a.diffState.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 2}, true)
	check("new lines", seen{"unstaged", "staged", " one\n+later text\n+more\n", []pickedLines{{1, 3, "new"}}}, "one.txt · Unstaged · 1–3")
	a.diffState.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffOld, Start: 1, End: 1}, true)
	check("an old line", seen{"unstaged", "staged", "-staged text\n", []pickedLines{{2, 2, "old"}}}, "one.txt · Unstaged · −2")
	// Several that are apart, as the button for it lets them be chosen.
	a.startLineSelection()
	a.lineSelectRanges = []editor.DiffLineRange{{Side: editor.DiffOld, Start: 1, End: 1}, {Side: editor.DiffNew, Start: 2, End: 2}}
	check("lines apart", seen{"unstaged", "staged", "-staged text\n+more\n", []pickedLines{{2, 2, "old"}, {3, 3, "new"}}}, "one.txt · Unstaged · −2, 3")
	a.stopLineSelection()
	// The other diff has nothing selected.
	choose(true, "staged text")
	check("staged again", seen{Side: "staged", Other: "unstaged"}, "one.txt · Staged")
}

// A diff without its files counts its own lines: what is told are the files'.
func TestPickedLinesOfAPatchAlone(t *testing.T) {
	state, err := buildDiffState(editor.DiffUnified, false, repository.File{Path: "a.txt"}, repository.Diff{Patch: "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n" +
		"@@ -10,2 +10,3 @@\n ten\n+new\n eleven\n@@ -40,2 +41,1 @@\n-gone\n forty\n"}, repository.DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	var now selectedNow
	now.pick(state, []editor.DiffLineRange{{Side: editor.DiffOld, Start: 2, End: 3}, {Side: editor.DiffNew, Start: 1, End: 1}, {Side: editor.DiffNew, Start: 50, End: 60}}, true)
	if want := []pickedLines{{40, 41, "old"}, {11, 11, "new"}}; !slices.Equal(now.Picked, want) || now.Code != "-gone\n forty\n+new\n" {
		t.Errorf("%v %q", now.Picked, now.Code)
	}
	now.pick(nil, nil, true)
}

// The notification of a page says where it is, not where it was asked to be, and
// does not come back once it was closed.
func TestAgentNotificationSaysWhereThePageWent(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	w.bridge.caller.Agent = "codex-mcp-client"
	w.bridge.caller.Folder = w.root
	if err := os.WriteFile(filepath.Join(w.root, "one.txt"), []byte("one\nchanged\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opened := "Codex · " + repoName(w.root) + " opened: "
	commit := strings.TrimSpace(agentRefName(a.snapshot.Commits[0].Hash))
	for _, one := range []struct{ tool, arguments, title string }{
		{"show_changes", `{"file":"one.txt","line":9999}`, "Changes · one.txt:2 · Unstaged"},
		{"show_changes", `{"file":"one.txt","line":1}`, "Changes · one.txt:1 · Unstaged"},
		{"show_commit", fmt.Sprintf(`{"commit":"HEAD","file":%q,"line":9999}`, "two.txt"), "Commit · " + commit + " · two.txt:"},
		{"show_file", `{"file":"one.txt","line":1}`, "Editor · one.txt:1"},
		{"show_file", `{"file":"one.txt","line":9999}`, "Editor · one.txt:"},
	} {
		w.want(w.follow(w.ask(w.bridge, one.tool, one.arguments)), agentDone, "")
		w.until(one.title, func() bool {
			return slices.ContainsFunc(w.tt.Texts(), func(text string) bool { return strings.HasPrefix(text, opened+one.title) })
		})
		for _, text := range w.tt.Texts() {
			if strings.Contains(text, "9999") {
				t.Errorf("%s: %s", one.arguments, text)
			}
		}
	}

	trail := w.s.agents.trail
	call := &agentCall{shell: w.s, task: &agentTask{id: trail[len(trail)-1].task}}
	a.withdrawToast(agentShownToast)
	for id := range a.activeToasts {
		a.keyWindow.CloseToast(id)
	}
	w.until("no notification", func() bool { return !a.toastShown(agentShownToast) })
	w.s.retitleAgentPage(call, a, agentPage{name: "Graph"})
	if a.toastShown(agentShownToast) {
		t.Error("the closed notification is back")
	}
	if got := trail[len(trail)-1].title; !strings.Contains(got, "Graph") {
		t.Errorf("the way back is called %q", got)
	}
}

// A page that waited for the user names the line asked for, and the real one once
// it is open.
func TestAgentPageThatWaitedSaysWhereItWent(t *testing.T) {
	w, inside := agentAtTerminals(t)
	folder := repoName(w.root)
	outside := w.bridge
	outside.caller.Agent = "codex-mcp-client"
	if err := os.WriteFile(filepath.Join(w.root, "one.txt"), []byte("one\nchanged\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.want(w.follow(w.ask(inside, "show_graph", `{}`)), agentDone, "")
	answer := w.ask(outside, "show_changes", `{"file":"one.txt","line":9999}`)
	w.want(answer, agentQueued, "")
	w.until("the offer", func() bool { return w.tt.HasText("Codex · " + folder + " wants to show you: Changes · one.txt:9999") })
	w.click("Show")
	if result := w.want(w.follow(answer), agentDone, ""); result["line"] != 2.0 || result["requested_line"] != 9999.0 {
		t.Errorf("%v", result)
	}
	w.until("where it went", func() bool { return w.tt.HasText("Codex · " + folder + " opened: Changes · one.txt:2 · Unstaged") })
}

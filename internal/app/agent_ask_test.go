package app

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func (w *agentWindow) press(label string) {
	w.t.Helper()
	w.until(label, func() bool { return w.tt.Click(label) == nil })
}

func TestAgentAsksTheUser(t *testing.T) {
	w := newAgentWindow(t)
	ask := `{"question":"Which way?","options":[{"label":"Left","detail":"The short one"},{"label":"Right"}]}`
	answer := w.ask(w.bridge, "ask_user", ask)
	w.want(answer, agentAsking, "")
	w.until("the question", func() bool { return w.tt.HasText("Which way?") && w.tt.HasText("The short one") })
	// The page stays usable beside it.
	w.want(w.ask(w.bridge, "show_graph", `{}`), agentDone, "")
	w.press("Collapse")
	w.until("only the head", func() bool { return !w.tt.HasText("Which way?") })
	w.press("Expand")
	w.press("Right")
	if result := w.want(w.follow(answer), agentDone, ""); result["outcome"] != "answered" || result["choice"] != "Right" {
		t.Errorf("answer: %v", result)
	}
	answer = w.ask(w.bridge, "ask_user", `{"question":"Why?"}`)
	w.s.agents.card().typed = "because"
	w.frame()
	w.press("Answer")
	if result := w.want(w.follow(answer), agentDone, ""); result["text"] != "because" {
		t.Errorf("answer: %v", result)
	}
	answer = w.ask(w.bridge, "ask_user", `{"question":"Forget it"}`)
	w.want(w.ask(w.bridge, "cancel_task", `{"task_id":"`+answer.Task+`"}`), agentCanceled, "")
	w.until("the question is gone", func() bool { return w.s.agents.card() == nil && !w.tt.HasText("Forget it") })
}

func TestAgentLeadsATour(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	answer := w.ask(w.bridge, "start_tour", `{"title":"The change","steps":[{"text":"It begins here.","file":"one.txt","line":2},{"text":"As a whole.","base":"main","file":"two.txt"},{"text":"No such.","commit":"nope"}]}`)
	w.want(answer, agentAsking, "")
	w.press("Start")
	w.until("the file", func() bool {
		return a.workspaceTab == sectionCode && a.code.active == "one.txt" && w.tt.HasText("It begins here.")
	})
	w.press("Next")
	w.until("the comparison", func() bool { return a.workspaceTab == sectionCompare && len(a.compare.files) == 2 })
	w.press("Next")
	w.until("why it did not open", func() bool { return w.s.agents.card().failed != "" })
	w.press("Finish")
	if result := w.want(w.follow(answer), agentDone, ""); result["outcome"] != "finished" || result["steps_seen"] != 3.0 {
		t.Errorf("answer: %v", result)
	}
}

func TestNotesGoBothWays(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	w.write("one.txt", "one\nchanged\nthree\n")
	a.refreshRepositoryCaches()
	w.until("the change is read", func() bool { return len(a.snapshot.Files) == 1 })
	before := agentGit(t, w.root, "status", "--porcelain")
	added := w.want(w.ask(w.bridge, "add_annotation", `{"file":"one.txt","line":2,"text":"Is this right?"}`), agentDone, "")
	w.want(w.ask(w.bridge, "add_annotation", `{"file":"one.txt","line":2,"side":"old","text":"This went"}`), agentDone, "")
	w.want(w.ask(w.bridge, "add_annotation", `{"file":"one.txt","line":99,"text":"x"}`), agentFailed, "invalid_params")
	w.want(w.ask(w.bridge, "add_annotation", `{"file":"../x","line":1,"text":"x"}`), agentFailed, "invalid_params")

	answer := w.ask(w.bridge, "ask_user_review", `{"title":"Please look"}`)
	if answer.Status == agentOpened {
		answer = w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`"}`)
	}
	w.want(answer, agentAsking, "")
	w.until("the file's diff", func() bool { return a.workspaceTab == sectionChanges && a.diffState != nil })
	w.until("the notes", func() bool { return w.tt.HasText("Is this right?") && w.tt.HasText("This went") })
	if len(a.diffState.Annotations) != 2 || a.diffState.OnGutterButton == nil {
		t.Fatalf("annotations: %+v", a.diffState.Annotations)
	}
	a.diffState.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 2, End: 2})
	w.until("the form", func() bool { return w.tt.HasText("Note for a coding agent") })
	a.noteDraft.text = "Say more"
	a.saveNote()
	w.press("Request changes")
	result := w.want(w.follow(answer), agentDone, "")
	notes, _ := result["annotations"].([]any)
	if result["outcome"] != "changes_requested" || len(notes) != 1 {
		t.Fatalf("answer: %v", result)
	}
	mine := notes[0].(map[string]any)
	if mine["line"] != 3.0 || mine["code"] != "three" || mine["by"] != "user" {
		t.Errorf("note: %v", mine)
	}

	// The lines move, and the note goes with them.
	w.write("one.txt", "zero\none\nchanged\nthree\n")
	listed := w.want(w.ask(w.bridge, "list_annotations", `{"file":"one.txt"}`), agentDone, "")["annotations"].([]any)
	if len(listed) != 3 || listed[0].(map[string]any)["line"] != 3.0 {
		t.Errorf("notes: %v", listed)
	}
	w.write("one.txt", "gone\n")
	listed = w.want(w.ask(w.bridge, "list_annotations", `{}`), agentDone, "")["annotations"].([]any)
	if listed[0].(map[string]any)["outdated"] != true {
		t.Errorf("notes: %v", listed)
	}
	w.want(w.ask(w.bridge, "resolve_annotation", `{"id":"`+mine["id"].(string)+`","reply":"Done so"}`), agentDone, "")
	a.openNotes()
	w.until("the reply", func() bool { return w.tt.HasText("The agent says: Done so") })
	a.setNoteState(added["id"].(string), noteClosed)
	a.noteListOpen = false
	w.want(w.ask(w.bridge, "resolve_annotation", `{"id":"`+added["id"].(string)+`","reply":"x"}`), agentFailed, "denied")

	kept := noteStore{path: w.s.notes.path}
	if notes := kept.of(noteHome(a)); len(notes) != 3 {
		t.Errorf("%d notes are on disk", len(notes))
	}
	w.write("one.txt", "one\nchanged\nthree\n")
	if after := agentGit(t, w.root, "status", "--porcelain"); after != before {
		t.Errorf("the repository changed: %q", after)
	}
	if err := os.Symlink("/etc/hostname", w.root+"/link"); err == nil {
		w.want(w.ask(w.bridge, "add_annotation", `{"file":"link","line":1,"text":"x"}`), agentFailed, "target_not_found")
	}
}

func TestDiffsAreLeftAloneWithoutAgents(t *testing.T) {
	w := newAgentWindow(t)
	a := w.s.activeApp()
	a.settings.AgentControl = false
	w.write("one.txt", "one\nchanged\n")
	a.refreshRepositoryCaches()
	w.until("the change is read", func() bool { return len(a.snapshot.Files) == 1 })
	a.setWorkspaceTab(sectionChanges)
	w.until("the diff", func() bool { return a.diffState != nil && strings.Contains(a.diffState.New.String(), "changed") })
	w.frame()
	if a.diffState.OnGutterButton != nil {
		t.Error("the diff has a + for notes")
	}
}

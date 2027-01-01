package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// agentAtTerminals is a window on the Terminals page with two kept shells of its
// repository, and an agent in the first, which has the keyboard.
func agentAtTerminals(t *testing.T) (w *agentWindow, inside agentBridge) {
	t.Helper()
	w = newAgentWindow(t)
	s, a := w.s, w.s.activeApp()
	s.settings.KeepTerminals, a.settings.KeepTerminals = true, true
	s.pushSettings(a)
	a.openTerminal()
	ready := func(n int) func() bool {
		return func() bool {
			return len(a.term.sessions) == n && a.term.sessions[n-1].pane != nil && a.term.sessions[n-1].keptRef.ID != ""
		}
	}
	w.until("a shell", ready(1))
	a.newTerminalTab()
	w.until("another shell", ready(2))
	a.showTerminalSession(a.term.sessions[0].id)
	s.showTerminals()
	w.until("the shell to have the keyboard", a.terminalFocused)
	inside = w.bridge
	inside.caller.Session, inside.caller.Pane = "inside", a.term.sessions[0].keptRef.ID
	return w, inside
}

func (w *agentWindow) settle() {
	w.t.Helper()
	for range 25 {
		w.frame()
		time.Sleep(4 * time.Millisecond)
	}
}

func TestAgentOpensPagesBesideTheTerminals(t *testing.T) {
	w, inside := agentAtTerminals(t)
	s := w.s
	repo := s.terminals.target.app
	card := &s.terminals.card
	stays := func(what string) {
		t.Helper()
		w.settle()
		if !s.activeTab().isTerminals() || !repo.terminalFocused() || card.app == nil {
			t.Fatalf("%s: on the page %v, the keyboard in the terminal %v, panel %v", what, s.activeTab().isTerminals(), repo.terminalFocused(), card.app != nil)
		}
	}
	// A ref that is not there changes nothing.
	w.want(w.follow(w.ask(inside, "show_compare", `{"base":"no-such-branch"}`)), agentFailed, "target_not_found")
	if card.open {
		t.Error("the panel opened for a mistake")
	}
	for _, one := range []struct {
		tool, arguments string
		section         int
	}{
		{"show_changes", `{}`, sectionChanges}, {"show_file", `{"file":"two.txt","line":1}`, sectionCode},
		{"show_compare", `{"base":"main","head":"feature","file":"two.txt"}`, sectionCompare}, {"show_commit", `{"commit":"feature"}`, sectionHistory},
		{"show_graph", `{}`, sectionGraph}, {"show_page", `{"page":"branches"}`, sectionBranches},
	} {
		result := w.want(w.follow(w.ask(inside, one.tool, one.arguments)), agentDone, "")
		if result["shown_in"] != "panel" || card.app != repo || repo.workspaceTab != one.section {
			t.Errorf("%s: %v, section %d", one.tool, result, repo.workspaceTab)
		}
		stays(one.tool)
	}
	w.screenshot("panel-agent")
	if !w.tt.HasText("A coding agent opened: Branches") {
		t.Errorf("the user is not told: %q", w.tt.Texts())
	}
	w.click("Back")
	w.until("the panel to be closed as it was", func() bool { return card.app == nil })
	if !s.activeTab().isTerminals() {
		t.Error("the page was left")
	}

	// What the panel has no page for.
	w.want(w.ask(inside, "show_page", `{"page":"overview","where":"panel"}`), agentFailed, "unsupported")
	w.want(w.ask(inside, "show_graph", `{"where":"left"}`), agentFailed, "invalid_params")
	// An agent in a terminal elsewhere is no different, once the other has let go.
	s.agents.jumper = ""
	if result := w.want(w.follow(w.ask(w.bridge, "show_graph", `{}`)), agentDone, ""); result["shown_in"] != "panel" {
		t.Errorf("from outside: %v", result)
	}
	stays("from outside")
	// The tab, where the user says so.
	answer := w.ask(inside, "show_graph", `{"where":"tab"}`)
	w.want(answer, agentQueued, "") // the other has just shown a page
	w.want(w.ask(inside, "cancel_task", `{"task_id":"`+answer.Task+`"}`), agentCanceled, "")
	s.agents.jumper = ""
	if result := w.want(w.follow(w.ask(inside, "show_page", `{"page":"tags","where":"tab"}`)), agentDone, ""); result["shown_in"] != nil || s.activeTab().isTerminals() || repo.workspaceTab != sectionTags {
		t.Errorf("in the tab: %v", result)
	}
	// And from there to the panel, with the terminal of the agent.
	w.until("the terminal beside the page", repo.terminalFocused)
	if result := w.want(w.follow(w.ask(inside, "show_graph", `{"where":"panel"}`)), agentDone, ""); result["shown_in"] != "panel" || !s.activeTab().isTerminals() {
		t.Errorf("from the tab: %v", result)
	}
	stays("from the tab")
}

// An agent does not take the panel from the user, and turns it back.
func TestAgentTurnsTheFolderPanel(t *testing.T) {
	w, inside := agentAtTerminals(t)
	s := w.s
	card := &s.terminals.card
	other := aNamedRepository(t, "other")
	s.agents.allowed = map[string]bool{"inside\x00" + gitHome(other): true}
	turn := func(arguments string) map[string]any {
		t.Helper()
		return w.want(w.follow(w.ask(inside, aiPanelTool, arguments)), agentDone, "")
	}
	tabs := len(s.allTabs())
	if result := turn(fmt.Sprintf(`{"repo":%q,"page":"branches"}`, other)); result["repository"] != other || result["page"] != "branches" || result["open"] != true || result["follows_terminals"] != false {
		t.Errorf("%v", result)
	}
	if card.app.snapshot.Root != other || len(s.allTabs()) != tabs {
		t.Errorf("it shows %s, with %d tabs", card.app.snapshot.Root, len(s.allTabs()))
	}
	// It has no tab, and can be shown and read all the same.
	w.want(w.follow(w.ask(inside, "show_graph", fmt.Sprintf(`{"repo":%q}`, other))), agentDone, "")
	w.want(w.ask(inside, "list_annotations", fmt.Sprintf(`{"repo":%q}`, other)), agentDone, "")
	// Another caller is not told which repository that is.
	outside := w.bridge
	if panel, _ := w.want(w.ask(outside, agentTerminalsTool, `{}`), agentDone, "")["panel"].(map[string]any); panel["other_repository"] != true || panel["repository"] != nil {
		t.Errorf("told: %v", panel)
	}
	if result := turn(`{"follow_terminals":true}`); result["follows_terminals"] != true || result["repository"] != w.root || card.pinned != nil {
		t.Errorf("%v", result)
	}
	if result := turn(`{"open":false}`); result["open"] != false || card.open && !card.closing {
		t.Errorf("%v", result)
	}
	if result := turn(`{}`); result["open"] != true || result["repository"] != w.root {
		t.Errorf("%v", result)
	}
	for _, arguments := range []string{`{"page":"overview"}`, `{"open":false,"page":"graph"}`, `{"follow_terminals":true,"repo":"/x"}`} {
		w.want(w.ask(inside, aiPanelTool, arguments), agentFailed, "invalid_params")
	}

	// What the user pinned stays until they say so.
	card.pinned = card.folderTab(other, true)
	w.until("the user's repository", func() bool { return card.app == card.pinned.app && card.app.state == stateReady })
	s.agents.pinned = nil
	answer := w.ask(inside, "show_changes", `{}`)
	w.want(answer, agentQueued, "")
	w.settle()
	if card.app.snapshot.Root != other {
		t.Fatal("the pinned repository was replaced")
	}
	w.click("Show")
	w.want(w.follow(answer), agentDone, "")
	if card.app.snapshot.Root != w.root {
		t.Errorf("it shows %s", card.app.snapshot.Root)
	}
	w.click("Back")
	w.until("the pinned repository to be back", func() bool { return card.app != nil && card.app.snapshot.Root == other && card.pinned != nil })
}

func TestAgentListsTheTerminalsAndGoesToOne(t *testing.T) {
	w, inside := agentAtTerminals(t)
	s := w.s
	repo := s.terminals.target.app
	first, second := repo.term.sessions[0], repo.term.sessions[1]
	list := func(bridge agentBridge) (map[string]any, []any) {
		t.Helper()
		result := w.want(w.ask(bridge, agentTerminalsTool, `{}`), agentDone, "")
		terminals, _ := result["terminals"].([]any)
		return result, terminals
	}
	result, terminals := list(inside)
	if len(terminals) != 2 || result["terminals_page_on_screen"] != true {
		t.Fatalf("%v", result)
	}
	mine, other := terminals[0].(map[string]any), terminals[1].(map[string]any)
	if mine["yours"] != true || mine["in_use"] != true || mine["pane_id"] != first.keptRef.ID || mine["repository"] != w.root || mine["branch"] != "feature" || other["yours"] != nil || other["in_use"] != nil {
		t.Errorf("%v", terminals)
	}
	// One from elsewhere learns only how many there are.
	stranger := agentBridge{w.bridge.data, agentCaller{Session: "stranger", Folder: t.TempDir()}}
	if result, terminals = list(stranger); len(terminals) != 0 || result["in_repositories_not_allowed"] != 2.0 || strings.Contains(fmt.Sprint(result), w.root) {
		t.Errorf("told: %v", result)
	}
	s.currentSettings().AgentWorkbench = true
	s.activeApp().settings.AgentWorkbench = true
	if _, terminals = list(stranger); len(terminals) != 2 || terminals[0].(map[string]any)["title"] != nil {
		t.Errorf("with the Workbench: %v", terminals)
	}
	w.want(w.ask(stranger, "show_terminal", fmt.Sprintf(`{"terminal":%q}`, second.keptRef.ID)), agentAsking, "")

	// While the user writes, the keyboard is not taken elsewhere.
	s.activeApp().typedAt = time.Now()
	answer := w.ask(inside, "show_terminal", fmt.Sprintf(`{"terminal":%q}`, other["id"]))
	w.want(answer, agentQueued, "")
	if repo.activeTerminal().id != first.id {
		t.Fatal("the terminal changed under the user's hands")
	}
	w.want(w.ask(inside, "cancel_task", `{"task_id":"`+answer.Task+`"}`), agentCanceled, "")
	s.activeApp().typedAt = time.Time{}
	if result = w.want(w.ask(inside, "show_terminal", fmt.Sprintf(`{"terminal":%q,"note":"Here"}`, other["id"])), agentDone, ""); repo.activeTerminal().id != second.id || result["in_use"] != true {
		t.Errorf("%v, in terminal %d", result, repo.activeTerminal().id)
	}
	w.settle()
	w.screenshot("terminal-agent")
	// The user is at another terminal now, and is not taken from it.
	w.want(w.ask(inside, "show_terminal", fmt.Sprintf(`{"terminal":%q}`, first.keptRef.ID)), agentQueued, "")
	w.click("Back")
	w.until("the first terminal", func() bool { return repo.activeTerminal().id == first.id })
	w.want(w.ask(inside, "show_terminal", `{"terminal":"9:9"}`), agentFailed, "target_not_found")
	w.want(w.ask(inside, "show_terminal", `{}`), agentFailed, "invalid_params")
}

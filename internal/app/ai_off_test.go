package app

import (
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The AI chat and MCP have a switch each. Turned off, nothing of either is on any
// page, none runs, and both come back as they were.
func TestTheAIChatAndMCPCanBeTurnedOff(t *testing.T) {
	end := make(chan struct{})
	defer close(end)
	talk := newAITalk(t, func(w io.Writer, _ int, _ string) {
		select {
		case <-end:
		case <-time.After(20 * time.Second):
		}
		aiSays(w, "Too late.")
	})
	w, _ := newAIChatWindow(t, talk)
	s := w.s
	a := s.activeApp()
	buttons := func() (found []string) {
		w.frame()
		for _, one := range w.tt.AccessAll() {
			if one.Role == ui.RoleButton && slices.Contains([]string{"AI chat", "MCP", "Open the AI chat"}, one.Name) {
				found = append(found, one.Name)
			}
		}
		return found
	}
	commands := func() (found []string) {
		for _, spec := range staticCommandSpecs() {
			if slices.Contains([]string{"ai-chat/open", "ai-chat/delete-all", "help/mcp"}, string(spec.ID)) &&
				spec.Resolve(commandContext{Shell: s, App: s.activeApp()}).Visible {
				found = append(found, string(spec.ID))
			}
		}
		return found
	}

	chat := s.ai.current
	if !s.sendAIChat(chat, "How are you?") {
		t.Fatal("the question was not sent")
	}
	w.until("the question to arrive", func() bool { return talk.asked() == 1 })
	asked := w.want(w.ask(w.bridge, "ask_user", `{"question":"Go on?"}`), agentAsking, "")
	if len(commands()) != 3 {
		t.Fatalf("commands at first: %v", commands())
	}

	a.openSettingsSection(settingsPageAI)
	w.until("the page", func() bool { return w.tt.HasText("AI services") })
	w.click(aiSwitchLabel)
	w.until("the rest of the page to go", func() bool { return !w.tt.HasText("AI services") })
	w.screenshot("ai-off")
	if !a.settings.AIOff || a.settings.MCPOff || !a.settings.AgentControl || len(a.settings.AIServices) != 1 {
		t.Errorf("off %v and %v, MCP as chosen %v, services %d", a.settings.AIOff, a.settings.MCPOff, a.settings.AgentControl, len(a.settings.AIServices))
	}
	if chat.busy() || s.ai.view.open {
		t.Errorf("the chat answers %v, is open %v", chat.busy(), s.ai.view.open)
	}
	// MCP goes on without the chat.
	if found := commands(); !slices.Equal(found, []string{"help/mcp"}) {
		t.Errorf("without the chat there are %v", found)
	}
	w.want(w.ask(w.bridge, "list_tasks", `{}`), agentDone, "")
	s.agents.mu.Lock()
	if !slices.ContainsFunc(slices.Collect(maps.Values(s.agents.tasks)), func(task *agentTask) bool { return !task.ended }) {
		t.Error("the question of the agent ended with the chat")
	}
	s.agents.mu.Unlock()

	w.click(mcpSwitchLabel)
	w.until("both to be off", func() bool { return a.settings.AIOff && a.settings.MCPOff })
	if answer := w.ask(w.bridge, "list_tasks", `{}`); answer.Error == nil || answer.Error.Code != "disabled" || !strings.Contains(answer.Error.Message, "Settings > AI") {
		t.Errorf("a call gets %+v", answer)
	}
	s.agents.mu.Lock()
	for _, task := range s.agents.tasks {
		if !task.ended {
			t.Errorf("a task goes on: %v", asked)
		}
	}
	s.agents.mu.Unlock()
	a.closeSettings()

	for _, page := range []struct {
		name string
		show func()
	}{{"the repository", func() {}}, {"the Terminals", s.showTerminals}, {"Home", s.showHome}} {
		page.show()
		if found := buttons(); len(found) > 0 {
			t.Errorf("%s has %v", page.name, found)
		}
		if found := commands(); len(found) > 0 {
			t.Errorf("%s: the palette has %v", page.name, found)
		}
	}
	home := s.activeApp()
	if !home.settings.AIOff || !home.settings.MCPOff {
		t.Fatal("another page does not know of it")
	}
	s.toggleAIChat()
	s.clearAIChats()
	home.openAgentDialog()
	if s.ai.view.open || s.ai.clearing || home.agentDialog.open {
		t.Error("something still opens")
	}
	for _, feature := range home.newsInOrder() {
		if strings.Contains(feature.title+feature.text, "AI chat") || strings.Contains(feature.text, "MCP") {
			t.Errorf("what's new tells of %s", feature.id)
		}
	}
	if kept := loadAppSettings(home.pathUserData); !kept.AIOff || !kept.MCPOff {
		t.Error("it is not saved")
	}

	// The chat comes back alone.
	home.setAIOff(false)
	if found := buttons(); !slices.Contains(found, "AI chat") || slices.Contains(found, "MCP") || slices.Contains(commands(), "help/mcp") {
		t.Errorf("with the chat alone: %v, %v", found, commands())
	}
	if answer := w.ask(w.bridge, "list_tasks", `{}`); answer.Error == nil {
		t.Error("an agent may call with the chat alone")
	}
	home.openSettingsSection(settingsPageTerminal)
	w.until("what the chat goes by", func() bool {
		return w.sees("Let them read the command log") && w.tt.HasText("MCP is turned off in Settings > AI.") && !w.sees("Let coding agents use lazygitGo")
	})
	home.closeSettings()
	home.setMCPOff(false)
	if found := buttons(); !slices.Contains(found, "AI chat") || !slices.Contains(found, "MCP") || len(commands()) != 3 {
		t.Errorf("back again: %v, %v", found, commands())
	}
	w.want(w.ask(w.bridge, "list_tasks", `{}`), agentDone, "")
	s.toggleAIChat()
	if !s.ai.view.shown() || !slices.Contains(s.ai.chats, chat) {
		t.Error("the chats did not come back")
	}
}

// A page that is hidden in the Status bar's choices stays so, and the choice is
// not offered for what is off.
func TestTheStatusBarDoesNotOfferAnAIChatThatIsOff(t *testing.T) {
	a := &app{}
	if !a.statusActionVisible("ai-chat") || !a.toolbarActionThere("ai-chat") {
		t.Error("it is gone without being turned off")
	}
	a.settings.AIOff = true
	if a.statusActionVisible("ai-chat") || a.toolbarActionThere("ai-chat") || !a.statusActionVisible("terminal") {
		t.Error("off, the bar shows the wrong ones")
	}
}

// Without a window the command of the agents reads the settings itself.
func TestAgentsDoNotStartAnAppWithMCPOff(t *testing.T) {
	for _, one := range []struct{ control, off, want bool }{{true, false, true}, {true, true, false}, {false, false, false}} {
		bridge := newAgentBridge(t.TempDir())
		text, _ := json.Marshal(appSettings{AgentControl: one.control, AIOff: !one.off, MCPOff: one.off})
		if err := os.WriteFile(filepath.Join(bridge.data, settingsFile), text, 0o600); err != nil {
			t.Fatal(err)
		}
		if bridge.allowed() != one.want {
			t.Errorf("%+v is wrong", one)
		}
	}
}

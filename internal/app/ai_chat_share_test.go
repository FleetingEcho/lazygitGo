package app

import (
	"io"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
)

func TestAIChatLeavesOutEarlierSelectionsToo(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Yes.") })
	w, _ := newAIChatWindow(t, talk)
	chat := w.put("What is this?")
	if !strings.Contains(talk.body(1), "looking_at\\u003e\\n") && !strings.Contains(talk.body(1), "looking_at>\\n") || chat.Entries[0].Seen == "" {
		t.Fatalf("nothing of the page went along: %q", talk.body(1))
	}
	seen := chat.Entries[0].Seen
	count := func(ref string) (found int) {
		for _, message := range chat.messages(ref) {
			if strings.Contains(message.Text, seen) {
				found++
			}
		}
		return found
	}
	if count(chat.Model) != 1 {
		t.Fatal("it is not sent again")
	}
	chat.setBlind(true)
	w.s.saveAIChat(chat)
	w.put("And now?")
	if count(chat.Model) != 0 || chat.Entries[2].Seen != "" {
		t.Error("what was on screen is still sent")
	}
	// The choice outlives the window, and can be taken back.
	w.until("it is kept", func() bool {
		kept, _ := readAIChats(w.s.ai.saver.dir)
		for _, one := range kept {
			if one.ID == chat.ID {
				return one.Blind && len(one.Entries) == 4
			}
		}
		return false
	})
	chat.setBlind(false)
	if count(chat.Model) != 1 {
		t.Error("it does not come back")
	}
}

func TestAIChatTellsOfAnotherAddress(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Yes.") })
	other := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Hm.") })
	w, _ := newAIChatWindow(t, talk)
	chat := w.put("What is in my code?")
	service := &w.s.currentSettings().AIServices[0]
	if chat.Entries[1].Server != aichat.Origin(talk.URL) {
		t.Fatalf("%+v", chat.Entries[1])
	}
	moved := func() string {
		return trf("With your next question, this whole chat and the code in it go to %s (%s).", service.Name, service.host())
	}
	if w.frame(); w.tt.HasText(moved()) {
		t.Error("it tells of the same address")
	}
	service.Address = other.URL
	if w.frame(); !w.tt.HasText(moved()) {
		t.Errorf("%q", w.tt.Texts())
	}
	// A chat of before, without the address, says nothing.
	chat.Entries[1].Server = ""
	if w.frame(); w.tt.HasText(moved()) {
		t.Error("it guesses")
	}
}

func TestAIChatWithoutToolsIsToldWhatItSees(t *testing.T) {
	text := aiInstructions(&aiChat{}, aiModel{Tested: aiChatOnly})
	if !strings.Contains(text, "<looking_at>") || strings.Contains(text, "show_") {
		t.Errorf("%s", text)
	}
	for _, tool := range aiTools(&aiChat{}, appSettings{AgentLogs: true}) {
		if strings.HasPrefix(tool.name, "prepare_") {
			t.Errorf("it has %s", tool.name)
		}
	}
	if text = aiInstructions(&aiChat{}, aiModel{Tested: aiWithTools}); strings.Contains(text, "prepare_") {
		t.Error("it is told of tools it does not have")
	}
	for _, rule := range []string{"read the state of the repository again", "Never promise that a commit", "hooks, signing, the Git identity"} {
		if !strings.Contains(text, rule) {
			t.Errorf("it is not told: %s", rule)
		}
	}
}

package app

import (
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The list beside the chat is there at first. It is searched, made wider and
// hidden, and the next start has it as it was left.
func TestAIChatListIsSearchedResizedAndRemembered(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) {
		if strings.Contains(body, "retry") {
			aiSays(w, "It waits for a Backoff first.")
			return
		}
		aiSays(w, "Yes.")
	})
	w, _ := newAIChatWindow(t, talk)
	v := &w.s.ai.view
	if v.folded || !w.sees("No chats yet") {
		t.Fatal("the list is not there at first")
	}
	retry := w.put("How does it retry?")
	w.s.newAIChat("")
	w.put("Who wrote this?")
	w.screenshot("list")

	// What was said counts, not the name alone.
	w.click("Search chats")
	w.tt.Type("backoff retry")
	w.frame()
	w.screenshot("list-search")
	if rows := w.s.ai.rows(); len(rows) != 2 || rows[1].chat != retry {
		t.Errorf("found %+v", rows)
	}
	w.tt.Key(0, ui.KeyEnter)
	w.frame()
	if w.s.ai.current != retry {
		t.Error("Enter does not open what was found")
	}
	v.query = "nowhere"
	w.frame()
	if !w.sees("No chats match") {
		t.Error("it does not say that nothing was found")
	}
	w.click("Search the chats")
	w.tt.Key(0, ui.KeyEscape)
	w.frame()
	if v.searching || v.query != "" || !v.open || len(w.s.ai.rows()) != 3 {
		t.Errorf("Escape leaves the search as %+v", v)
	}

	// The divider takes from the one what it gives to the other.
	size := ui.Size{Width: 1280, Height: 1000}
	right, below, width, height := v.box(size)
	line := ui.Point{X: size.Width - right - width + v.list + 1.5, Y: size.Height - below - height/2}
	list := v.list
	w.tt.Drag(line, ui.Point{X: line.X + 60, Y: line.Y})
	w.frame()
	if _, _, now, _ := v.box(size); v.list != list+60 || now != width {
		t.Errorf("the list is %v wide from %v, all %v from %v", v.list, list, now, width)
	}
	w.tt.Drag(ui.Point{X: line.X + 60, Y: line.Y}, ui.Point{X: 2, Y: line.Y})
	w.frame()
	if v.list != aiChatListLeast {
		t.Errorf("the list is %v wide at least", v.list)
	}

	chat := v.width
	w.click("Hide the list of chats")
	w.screenshot("list-hidden")
	if _, _, now, _ := v.box(size); now != chat {
		t.Errorf("without the list it is %v wide, not %v", now, chat)
	}
	again := func() {
		v.placed, v.folded, v.list, v.width = false, false, 0, 0
		w.s.placeAIChat()
	}
	again()
	if !v.folded || v.list != aiChatListLeast || v.width != chat {
		t.Errorf("remembered %+v", v)
	}
	w.click("Show the list of chats")
	again()
	if v.folded {
		t.Error("it does not remember that the list is shown")
	}

	// A window that an older version kept wide had the list in its width.
	w.s.layout = map[string]json.RawMessage{"ai.width": json.RawMessage("900"), "ai.wide": json.RawMessage("true")}
	again()
	if v.folded || v.width != 900-226 {
		t.Errorf("from an older version: %+v", v)
	}
}

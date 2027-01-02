package app

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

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
	if v.folded || w.sees("No chats yet") || len(w.s.ai.rows()) != 1 {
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
	before, _ := w.tt.Find("Hide the list of chats")
	w.click("Hide the list of chats")
	w.frame()
	if after, ok := w.tt.Find("Show the list of chats"); !ok || after != before {
		t.Errorf("the button goes from %+v to %+v", before, after)
	}
	w.screenshot("list-hidden")
	if _, _, now, _ := v.box(size); now != chat+aiChatStripW {
		t.Errorf("with the list folded it is %v wide, and the chat %v", now, chat)
	}
	// Each chat has a tile on the strip, which opens it.
	if !w.sees("Folded list of chats") || w.s.ai.current != retry {
		t.Fatal("no strip stays of the list")
	}
	w.click("Who wrote this?")
	w.frame()
	if w.s.ai.current == retry || !v.folded {
		t.Error("the tile does not open its chat")
	}
	w.click("Search chats")
	w.frame()
	if v.folded || !v.searching {
		t.Error("the strip does not lead to the search")
	}
	w.click("Hide the list of chats")
	w.frame()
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

// A new chat is in the list from the start, above the others, and is not counted.
// Left alone it goes; with words in its field it stays, and can be deleted.
func TestAIChatListShowsTheNewChat(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Yes.") })
	w, _ := newAIChatWindow(t, talk)
	d := &w.s.ai
	first := d.current
	if rows := d.rows(); len(rows) != 1 || rows[0].chat != first || !rows[0].on || rows[0].name != "New chat" || rows[0].when != repoName(w.root) || len(d.kept()) != 0 {
		t.Fatalf("the list begins with %+v", rows)
	}
	w.frame()
	w.screenshot("list-new")
	if w.sees("More for New chat") {
		t.Error("an empty chat has a menu")
	}
	first.Repo = ""
	if rows := d.rows(); rows[0].when != "General" {
		t.Errorf("for all repositories it is %+v", rows[0])
	}
	w.put("Who wrote this?")
	if rows := d.rows(); len(rows) != 2 || rows[1].chat != first || rows[1].empty {
		t.Errorf("with a question it is %+v", rows)
	}
	w.click("Begin a new chat")
	w.frame()
	second := d.current
	if rows := d.rows(); len(rows) != 3 || rows[0].chat != second || !rows[0].on || len(d.kept()) != 1 {
		t.Errorf("a second one: %+v", rows)
	}
	d.view.query = "wrote"
	if rows := d.rows(); len(rows) != 2 || rows[1].chat != first {
		t.Errorf("the search finds %+v", rows)
	}
	d.view.query = ""
	w.click("Who wrote this?")
	w.frame()
	if rows := d.rows(); d.current != first || len(rows) != 2 {
		t.Errorf("an empty one stays when it is left: %+v", rows)
	}
	w.click("Begin a new chat")
	d.current.draft = "And  who\nread it?"
	w.click("Who wrote this?")
	w.frame()
	w.screenshot("list-draft")
	rows := d.rows()
	if len(rows) != 3 || rows[0].on || rows[0].when != "And who read it?" || !w.sees("More for New chat") {
		t.Fatalf("what was written is not in the list: %+v", rows)
	}
	w.s.foldAIChats(true)
	w.frame()
	w.screenshot("list-draft-folded")
	w.click(joinWords("New chat", repoName(w.root)))
	w.frame()
	if d.current != rows[0].chat || d.current.draft == "" {
		t.Error("the tile does not go back to it")
	}
	w.s.deleteAIChat(d.current)
	if d.current.draft != "" || len(d.rows()) != 3 {
		t.Errorf("deleted, the list is %+v", d.rows())
	}
}

// The list slides away and back: the window's edge moves over it, while the chat
// and what is in the list stay where they are.
func TestAIChatListSlides(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Yes.") })
	w, _ := newAIChatWindow(t, talk)
	paneCollapseDuration = 200 * time.Millisecond
	t.Cleanup(func() { paneCollapseDuration = 0 })
	v := &w.s.ai.view
	w.frame()
	edge := func() ui.Rect {
		t.Helper()
		right, _, width, _ := v.box(ui.Size{Width: 1280, Height: 1000})
		return ui.Rect{X: 1280 - right - width, W: width}
	}
	open := edge()
	list, _ := w.tt.Find("Chats")
	step := func() ui.Rect {
		w.tt.Advance(10 * time.Millisecond)
		w.tt.Frame()
		return edge()
	}
	slide := func(away bool, most int) (steps int) {
		t.Helper()
		last := edge()
		for i := range most {
			now := step()
			if away && now.X < last.X-1 || !away && now.X > last.X+1 {
				t.Fatalf("the edge went from %.0f to %.0f, away=%v", last.X, now.X, away)
			}
			if end := now.X + now.W; end < open.X+open.W-1 || end > open.X+open.W+1 {
				t.Fatalf("the chat ends at %.0f", end)
			}
			if at, ok := w.tt.Find("Chats"); ok && v.sliding() && (at.W < list.W-1 || at.W > list.W+1 || at.X < list.X-1 || at.X > list.X+1) {
				t.Fatalf("the list is at %+v, not %+v", at, list)
			}
			if now.X != last.X {
				if steps++; steps == 2 && away {
					w.shot("list-slides-away")
				}
			}
			last = now
			if i > 2 && !v.sliding() {
				break
			}
		}
		return steps
	}
	w.s.foldAIChats(true)
	if steps := slide(true, 60); steps < 4 || v.sliding() {
		t.Errorf("it went away in %d steps", steps)
	}
	w.frame()
	if now := edge(); now.W > open.W-list.W+aiChatStripW+2 || w.sees("Begin a new chat") {
		t.Errorf("without the list it is %.0f wide, from %.0f", now.W, open.W)
	}
	// Turned around on the way it goes on from there.
	w.s.foldAIChats(false)
	slide(false, 2)
	w.s.foldAIChats(true)
	slide(true, 1)
	w.s.foldAIChats(false)
	slide(false, 60)
	w.frame()
	if now := edge(); v.sliding() || now.W != open.W || !w.sees("Begin a new chat") {
		t.Errorf("with the list it is %.0f wide, not %.0f", now.W, open.W)
	}
	// Changed twice at once, and closed on the way, it does not hang.
	w.s.foldAIChats(true)
	w.s.foldAIChats(false)
	w.tt.Frame()
	if v.sliding() {
		t.Error("it slides without going anywhere")
	}
	w.s.foldAIChats(true)
	step()
	v.open = false
	w.frame()
	if v.slide != nil || v.listPart() != 0 {
		t.Error("the slide outlives the window")
	}
}

// The window follows the pointer by its edge and by its header without
// all of the app being shown anew for each step.
func TestAIChatIsDraggedAlone(t *testing.T) {
	talk := newAITalk(t, func(w io.Writer, n int, body string) { aiSays(w, "Yes.") })
	w, _ := newAIChatWindow(t, talk)
	v := &w.s.ai.view
	size := ui.Size{Width: 1280, Height: 1000}
	for range 3 {
		w.frame()
	}
	list := func() ui.Rect {
		at, ok := w.tt.Find("Chats")
		if !ok {
			t.Fatal("the list is gone")
		}
		return at
	}
	drag := func(what string, x, y, dx, dy float32, moved func(from, to ui.Rect) bool) {
		t.Helper()
		right, below, width, height := v.box(size)
		at := ui.Point{X: size.Width - right - width + x, Y: size.Height - below - height + y}
		from, shown := list(), revision.Peek()
		w.tt.Drag(at, ui.Point{X: at.X + dx, Y: at.Y + dy})
		w.tt.Frame()
		if now := revision.Peek(); now != shown {
			t.Errorf("by its %s all is shown anew, %d times", what, now-shown)
		}
		if to := list(); !moved(from, to) {
			t.Errorf("by its %s the list went from %+v to %+v", what, from, to)
		}
	}
	drag("edge", 2, 300, -80, 0, func(from, to ui.Rect) bool { return to.X < from.X-78 && to.W == from.W })
	drag("header", v.list+80, 14, -50, -40, func(from, to ui.Rect) bool { return to.X < from.X-48 && to.Y < from.Y-38 })
}

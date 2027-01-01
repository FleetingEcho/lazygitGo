package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The foot of Home opens the AI chat, and has room for it beside the rest in
// every language, in the narrowest window too.
func TestHomeFootOpensTheAIChat(t *testing.T) {
	a, tt, _ := recentTester(t, recentRepository{Path: "/work/first", Branch: "main"})
	a.gitReady.read, a.gitReady.search.Current = true, readyGit
	a.gitReady.author.Name, a.gitReady.author.Email = "Ada Lovelace", "ada.lovelace@example.com"
	opened := 0
	a.showAIChat = func() { opened++ }
	if err := tt.Click("AI chat"); err != nil || opened != 1 {
		t.Fatalf("opened %d times, %v", opened, err)
	}
	t.Cleanup(func() { currentLanguage = "en" })
	for _, language := range []string{"en", "zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for _, width := range []float32{720, 900, 1040, 1280} {
			a.settings.Language, currentLanguage = language, language
			tt.Resize(width, 480)
			// The page is made again in the other language.
			a.state = stateLoading
			redraw()
			tt.Frame()
			a.state = stateEmpty
			redraw()
			tt.Frame()
			var last ui.Rect
			for _, label := range []string{"What's new", "Pull request inbox", "Keyboard shortcuts", "Git setup", "AI chat", "MCP", "Command line"} {
				if label == "Keyboard shortcuts" && width < pickerFooterWide {
					continue
				}
				var at ui.Rect
				for _, found := range tt.AccessAll() {
					if found.Name == tr(label) && found.Role == ui.RoleButton && found.Bounds.Y > 480-pickerFooterHeight {
						at = found.Bounds
						break
					}
				}
				if at.W == 0 {
					t.Errorf("%s %v: no %s", language, width, label)
				} else if at.X < last.X+last.W || at.X+at.W > width {
					t.Errorf("%s %v: %s at %.0f to %.0f, the one before ends at %.0f", language, width, label, at.X, at.X+at.W, last.X+last.W)
				}
				last = at
			}
		}
	}
}

// The chats open from the foot of a page. Where a page has none, the sparkle is
// in the title bar.
func TestAIChatButtonIsAtTheFootOrElseInTheTitleBar(t *testing.T) {
	w, a, _ := newAIWindow(t)
	a.closeSettings()
	places := func() (top, foot int) {
		w.frame()
		for _, found := range w.tt.AccessAll() {
			if found.Name != "AI chat" || found.Role != ui.RoleButton {
				continue
			}
			if found.Bounds.Y < float32(titleBarHeight) {
				top++
			} else {
				foot++
			}
		}
		return top, foot
	}
	if top, foot := places(); top != 0 || foot != 1 {
		t.Errorf("a repository: %d at the top, %d at the foot", top, foot)
	}
	a.settings.HiddenStatusActions = []string{"ai-chat"}
	if top, foot := places(); top != 0 || foot != 0 {
		t.Errorf("hidden by the user: %d at the top, %d at the foot", top, foot)
	}
	a.settings.HiddenStatusActions = nil
	w.s.showTerminals()
	if top, foot := places(); top != 0 || foot != 1 {
		t.Errorf("the Terminals: %d at the top, %d at the foot", top, foot)
	}
	w.s.showHome()
	if top, foot := places(); top != 0 || foot != 1 {
		t.Errorf("Home: %d at the top, %d at the foot", top, foot)
	}
	w.click("AI chat")
	w.frame()
	if !w.s.ai.view.shown() {
		t.Error("the button on Home does not open it")
	}
}

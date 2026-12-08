//go:build uiport

package app

import "testing"

// The preview's toolbar steps the height of its lines, which the settings keep.
func TestMarkdownPreviewLineHeight(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"a.md": "one\n\ntwo\n"})
	openRealCodeDocument(t, h, "a.md")
	h.tester.Click("Toggle Markdown preview")
	h.tester.Frame()
	h.tester.Frame()
	for _, want := range []float32{1.6, 1.7} {
		if err := h.tester.Click("Increase line height"); err != nil {
			t.Fatal(err)
		}
		h.tester.Frame()
		if got := h.app.settings.MarkdownLineHeight; got != want {
			t.Fatalf("line height %v, want %v", got, want)
		}
	}
	if err := h.tester.Click("Line height"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if got := h.app.settings.MarkdownLineHeight; got != 1.5 {
		t.Fatalf("reset to %v", got)
	}
}

// So is the size of its text, whose number returns it to the theme's.
func TestMarkdownPreviewFontSize(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"a.md": "one\n\ntwo\n"})
	openRealCodeDocument(t, h, "a.md")
	h.tester.Click("Toggle Markdown preview")
	h.tester.Frame()
	h.tester.Frame()
	if err := h.tester.Click("Increase font size"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	first := h.app.settings.MarkdownFontSize
	if err := h.tester.Click("Increase font size"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if got := h.app.settings.MarkdownFontSize; first == 0 || got != first+1 {
		t.Fatalf("font size %v then %v", first, got)
	}
	if err := h.tester.Click("Font size"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if got := h.app.settings.MarkdownFontSize; got != 0 {
		t.Fatalf("reset to %v", got)
	}
}

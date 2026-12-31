package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

const markdownSpellingSample = `<p align="center">
  <img src="icon.png" width="96" alt="icon">
</p>

<h1 align="center">Title</h1>

<p align="center">
  <a href="#one"><b>One</b></a> ·
  <a href="#two">Two</a>
</p>

## Why

First paragraph.

Second paragraph.

* a star item
* another
`

func openMarkdownSpellingSample(t *testing.T) *codeMarkdownEditor {
	t.Helper()
	h := menuTestApp(t)
	state, err := h.app.codeMarkdownState(&codeDocument{path: "README.md"}, editor.NewBuffer(markdownSpellingSample), 0, true)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// Moving a block and moving it back leaves the file as it was, byte for byte,
// and while it is moved the other blocks keep the author's spelling.
func TestMarkdownPreviewMoveKeepsTheAuthorsText(t *testing.T) {
	state := openMarkdownSpellingSample(t)
	rich := state.doc.Rich()
	count := rich.Text().ParagraphCount()
	for from := range count - 1 {
		for _, step := range [][3]int{{from, from + 1, from + 2}, {from + 1, from + 2, from}} {
			rich.Edit(func(e *richtext.Edit) { e.MoveParagraphs(step[0], step[1], step[2]) })
			if err := state.write(); err != nil {
				t.Fatal(err)
			}
		}
		if got := state.buffer.String(); got != markdownSpellingSample {
			t.Fatalf("moving paragraph %d there and back left:\n%s", from, got)
		}
	}
}

func TestMarkdownPreviewEditKeepsUntouchedBlocks(t *testing.T) {
	state := openMarkdownSpellingSample(t)
	rich := state.doc.Rich()
	at := strings.Index(rich.Text().String(), "Second paragraph")
	at = len([]rune(rich.Text().String()[:at]))
	rich.Edit(func(e *richtext.Edit) { e.ReplaceString(at, at, "The ", richtext.Attributes{}) })
	if err := state.write(); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(markdownSpellingSample, "Second paragraph.", "The Second paragraph.", 1)
	if got := state.buffer.String(); got != want {
		t.Fatalf("got:\n%s", got)
	}
}

// Typing inside an HTML block changes the words typed and nothing of how the
// block is laid out.
func TestMarkdownPreviewEditKeepsHTMLLayout(t *testing.T) {
	state := openMarkdownSpellingSample(t)
	rich := state.doc.Rich()
	at := strings.Index(rich.Text().String(), "Two")
	at = len([]rune(rich.Text().String()[:at])) + len("Tw")
	rich.Edit(func(e *richtext.Edit) { e.ReplaceString(at, at, "Z", rich.Text().AttributesAt(at-1)) })
	if err := state.write(); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(markdownSpellingSample, ">Two<", ">TwZo<", 1)
	if got := state.buffer.String(); got != want {
		t.Fatalf("got:\n%s", got)
	}
}

// HTML with nothing in the file to follow is broken into lines.
func TestMarkdownPreviewFormatsNewHTML(t *testing.T) {
	line := `<p align="center"><a href="https://example.com/one"><b>One</b></a> · <a href="https://example.com/two">Two</a></p>`
	want := "<p align=\"center\">\n  <a href=\"https://example.com/one\"><b>One</b></a> ·\n  <a href=\"https://example.com/two\">Two</a>\n</p>"
	if got := formatHTML(line); got != want {
		t.Fatalf("got:\n%s", got)
	}
}

func TestMarkdownBlocksKeepAllTheText(t *testing.T) {
	for _, text := range []string{"", "\n\na\n", "a\nb\n\n\nc", "```\nx\n\ny\n```\n\nz\n", "a\r\n\r\nb\r\n"} {
		var out strings.Builder
		for _, block := range markdownBlocks(text) {
			out.WriteString(block.text)
			out.WriteString(block.gap)
		}
		if out.String() != text {
			t.Errorf("blocks of %q make %q", text, out.String())
		}
	}
	if blocks := markdownBlocks("```\nx\n\ny\n```\n\nz\n"); len(blocks) != 2 {
		t.Errorf("a fence was split: %q", blocks)
	}
}

// Shortcodes show as the emoji GitHub shows, and the file keeps them.
func TestMarkdownPreviewShowsEmojiShortcodes(t *testing.T) {
	const source = "# :rocket: Title\n\n* a :tada: star, `:tada:` and :nosuchemoji:\n\nEnd\n"
	h := menuTestApp(t)
	state, err := h.app.codeMarkdownState(&codeDocument{path: "README.md"}, editor.NewBuffer(source), 0, true)
	if err != nil {
		t.Fatal(err)
	}
	rich := state.doc.Rich()
	var shown []string
	for _, p := range rich.Text().Paragraphs() {
		for _, r := range p.Runs {
			if a := r.Attributes.Attachment; a != nil && a.Kind == richtext.EmojiObject {
				shown = append(shown, a.Name)
			}
		}
	}
	if want := []string{"🚀", "🎉"}; !slices.Equal(shown, want) {
		t.Errorf("emoji %q, want %q", shown, want)
	}
	// An edit beside one, and one in another block.
	for _, step := range [][2]string{{" Title", " The"}, {"End", "The "}} {
		text := rich.Text().String()
		at := len([]rune(text[:strings.Index(text, step[0])]))
		rich.Edit(func(e *richtext.Edit) { e.ReplaceString(at, at, step[1], richtext.Attributes{}) })
		if err := state.write(); err != nil {
			t.Fatal(err)
		}
	}
	want := strings.NewReplacer(": Title", ": The Title", "End", "The End").Replace(source)
	if got := state.buffer.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

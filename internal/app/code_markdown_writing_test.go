package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestMarkdownNotes(t *testing.T) {
	notes := markdownNotes([]string{"README.md", "docs/README.md", "docs/guide.md", "docs/odd[1].md", "main.go", "notes/a guide.markdown", "same.md", "same.mdx"})
	links := func(from, query string) (out []string) {
		for _, c := range findMarkdownNotes(notes, from, query) {
			name, _ := richtext.WikiTarget(c.Link)
			out = append(out, name)
		}
		return out
	}
	if got, want := links("docs/guide.md", "rea"), []string{"docs/README", "README"}; !reflect.DeepEqual(got, want) {
		t.Errorf("README: %q, want %q", got, want)
	}
	if got, want := links("README.md", "GUIDE"), []string{"guide", "a guide"}; !reflect.DeepEqual(got, want) {
		t.Errorf("guide: %q, want %q", got, want)
	}
	// What a list writes leads back to the same file, wherever it is written.
	for _, from := range notes {
		for _, c := range findMarkdownNotes(notes, from, "") {
			name, _ := richtext.WikiTarget(c.Link)
			file, ok := markdownNoteNamed(notes, from, name)
			if dir := strings.TrimPrefix(filepath.ToSlash(filepath.Dir(file)), "."); !ok || markdownNoteName(filepath.Base(file)) != c.Title || dir != c.Subtitle {
				t.Errorf("[[%s]] in %s opens %q", name, from, file)
			}
		}
	}
	for name, want := range map[string]string{"guide#Part": "docs/guide.md", "GUIDE.md": "docs/guide.md", "same.mdx": "same.mdx", "nothing": "", "#Part": ""} {
		if got, _ := markdownNoteNamed(notes, "README.md", name); got != want {
			t.Errorf("[[%s]] = %q, want %q", name, got, want)
		}
	}
}

func TestMarkdownMentions(t *testing.T) {
	people := markdownPeople("Ask @bob, not a@mail.com or @types/node.", []repository.Commit{
		{AuthorName: "Ann Lee", AuthorEmail: "ann@work.example"},
		{AuthorName: "Ann Lee", AuthorEmail: "12+annlee@users.noreply.github.com"},
		{AuthorName: "Cy", AuthorEmail: "cy@work.example"},
		{AuthorName: "dependabot[bot]", AuthorEmail: "1+dependabot[bot]@users.noreply.github.com"},
	})
	if want := []markdownPerson{{login: "bob"}, {"annlee", "Ann Lee"}, {name: "Cy"}}; !reflect.DeepEqual(people, want) {
		t.Fatalf("people = %+v, want %+v", people, want)
	}
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	for query, want := range map[string]string{"lee": "@annlee ", "cy": "Cy ", "tom": "2027-01-01"} {
		if found := markdownMentions(people, query, now); len(found) != 1 || found[0].Text != want {
			t.Errorf("@%s = %+v, want %q", query, found, want)
		}
	}
}

func TestCodeMarkdownCompletesAndOpensLinks(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"one.md": "Text\n", "docs/two.md": "# Second\n"})
	document := openRealCodeDocument(t, h, "one.md")
	h.waitFor(t, "the files", func() bool { return len(h.app.code.files) == 2 })
	state, err := h.app.codeMarkdownState(document, document.state.Buffer, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, completer := range h.app.markdownCompleters(document, state) {
		if completer.Triggers[0] == "[[" {
			if found := completer.Find("tw"); len(found) != 1 || found[0].Title != "two" {
				t.Errorf("[[tw offers %+v", found)
			}
		}
	}
	open := h.app.openMarkdownWikiLink(document)
	open("missing")
	h.refresh()
	if !containsText(h.texts(), "No Markdown file is called missing") {
		t.Error("a link that leads nowhere says nothing")
	}
	open("two#Second")
	h.waitFor(t, "the linked file", func() bool {
		opened := h.app.code.documents["docs/two.md"]
		return opened != nil && !opened.loading
	})
	outside := &codeDocument{path: "x.md", diskPath: filepath.Join(t.TempDir(), "x.md")}
	if h.app.openMarkdownWikiLink(outside) != nil || len(h.app.markdownCompleters(outside, state)) != 1 {
		t.Error("a file outside the repository links into it")
	}
}

type fakeSpelling struct {
	mdeditor.Spelling
	checked chan string
}

func (f fakeSpelling) Check(_ context.Context, text string, _ []string) ([]mdeditor.SpellingRange, error) {
	select {
	case f.checked <- text:
	default:
	}
	return nil, nil
}

func TestCodeMarkdownChecksSpelling(t *testing.T) {
	fake := fakeSpelling{checked: make(chan string, 1)}
	previous := markdownSpellcheck
	markdownSpellcheck = fake
	t.Cleanup(func() { markdownSpellcheck = previous })
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"one.md": "Helo there\n"})
	openRealCodeDocument(t, h, "one.md")
	h.app.settings.MarkdownEditing = true
	if err := h.tester.Click("Toggle Markdown preview"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.tester.Advance(time.Second)
	h.refresh()
	if len(fake.checked) > 0 {
		t.Error("spelling is checked though nobody turned it on")
	}
	toggle := func() {
		t.Helper()
		if err := h.tester.Click("Check spelling"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		h.refresh()
	}
	if err := h.tester.Click("Markdown preview settings"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	toggle()
	if !h.app.settings.MarkdownSpelling {
		t.Error("the switch of the editor's settings is not kept")
	}
	h.waitFor(t, "the check", func() bool {
		h.tester.Advance(time.Second)
		return len(fake.checked) == 1
	})
	if got := <-fake.checked; got != "Helo there" {
		t.Errorf("checked %q", got)
	}
	// The settings stay open under the switch.
	toggle()
	if h.app.settings.MarkdownSpelling {
		t.Error("spelling is still on")
	}
}

func TestMarkdownSpellcheckWithoutASystemChecker(t *testing.T) {
	checker := &markdownSpellChecker{open: func() (mdeditor.Spelling, error) { return nil, errors.ErrUnsupported }}
	if _, err := checker.Check(context.Background(), "x", nil); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Check: %v", err)
	}
	if checker.Learn("x") == nil || checker.Ignore("x") == nil {
		t.Error("Learn and Ignore pass without a checker")
	}
	broken := &markdownSpellChecker{open: func() (mdeditor.Spelling, error) { panic("boom") }}
	if _, err := broken.Check(context.Background(), "x", nil); err == nil {
		t.Error("a fault was not reported as an error")
	}
}

func TestCodeMarkdownExportsHTML(t *testing.T) {
	h := menuTestApp(t)
	const png = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
	const original = "# Guide\n\n![in](../pic.png)\n\n![out](../../secret.png)\n"
	useRealCodeWorkspace(t, h, map[string]string{"docs/guide.md": original, "pic.png": png})
	secret := filepath.Join(filepath.Dir(h.app.snapshot.Root), "secret.png")
	if err := os.WriteFile(secret, []byte(png), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(secret) })
	document := openRealCodeDocument(t, h, "docs/guide.md")
	if err := h.tester.Click("Toggle Markdown preview"); err != nil {
		t.Fatal(err)
	}
	document.state.Buffer.Set(original + "\nUnsaved <script>alert(1)</script> text.\n")
	h.refresh()
	dialog := &saveDialog{path: filepath.Join(t.TempDir(), "out.html"), done: make(chan struct{})}
	stubSaveDialog(t, dialog)
	if err := h.tester.Click("Export"); err != nil {
		t.Fatal(err)
	}
	h.chooseMenuItem(t, "Download as HTML")
	h.waitFor(t, "the notification", func() bool { return containsText(h.texts(), "Exported as HTML") })
	if dialog.opts.DefaultPath != "guide.html" {
		t.Errorf("suggested %q", dialog.opts.DefaultPath)
	}
	data, err := os.ReadFile(dialog.path)
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	if !strings.Contains(page, "<title>Guide</title>") || !strings.Contains(page, "Unsaved") {
		t.Errorf("the page lacks the document: %.300s", page)
	}
	if strings.Contains(page, "<script") {
		t.Error("the page has a script")
	}
	if n := strings.Count(page, "data:image/png;base64,"); n != 1 {
		t.Errorf("%d pictures in the page, want the repository's alone", n)
	}
	if !document.state.Buffer.Modified() {
		t.Error("exporting cleared the unsaved edits")
	}
}

// A PDF is printed of the document with its pictures, those of the web too, and
// a failed one leaves no file.
func TestCodeMarkdownExportsPDF(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"guide.md": "# Guide\n\n![in](pic.png)\n\n![web](https://x.y/z.png)\n\n![lost](https://x.y/lost.png)\n", "pic.png": "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"})
	document := openRealCodeDocument(t, h, "guide.md")
	if err := h.tester.Click("Toggle Markdown preview"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	var page string
	var failure error
	print, fetch := printMarkdownPage, fetchWebImage
	t.Cleanup(func() { printMarkdownPage, fetchWebImage = print, fetch })
	fetchWebImage = func(_ context.Context, address string) ([]byte, error) {
		if address != "https://x.y/z.png" {
			return nil, errors.New("not found")
		}
		return []byte("\x89PNG\r\n\x1a\nweb"), nil
	}
	printMarkdownPage = func(_ context.Context, html string, _ mygo.PDFOptions) ([]byte, error) {
		page = html
		return []byte("%PDF-"), failure
	}
	for _, step := range []struct {
		failure error
		notice  string
	}{{nil, "Exported as PDF"}, {errors.New("no printer"), "Could not export the document"}} {
		failure = step.failure
		dialog := &saveDialog{path: filepath.Join(t.TempDir(), "out.pdf"), done: make(chan struct{})}
		stubSaveDialog(t, dialog)
		if step.failure == nil {
			if err := h.tester.Click("Export"); err != nil {
				t.Fatal(err)
			}
			h.chooseMenuItem(t, "Download as PDF")
		} else { // the first one's notification covers the button
			h.app.exportCodeMarkdown(document, document.markdown, markdownAsPDF)
		}
		h.waitFor(t, "the notification", func() bool { return containsText(h.texts(), step.notice) })
		if dialog.opts.DefaultPath != "guide.pdf" {
			t.Errorf("suggested %q", dialog.opts.DefaultPath)
		}
		if data, err := os.ReadFile(dialog.path); step.failure == nil && string(data) != "%PDF-" || step.failure != nil && err == nil {
			t.Errorf("after %v the file holds %q, %v", step.failure, data, err)
		}
	}
	if strings.Count(page, "data:image/png;base64,") != 2 || !strings.Contains(page, ">lost<") || strings.Contains(page, `src="https:`) {
		t.Errorf("the pictures of the printed page: %.300s", page)
	}
}

// An export says how far it is, and Cancel ends it without a file.
func TestCodeMarkdownExportShowsProgressAndCancels(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"guide.md": "![a](https://x.y/a.png) ![b](https://x.y/b.png)\n"})
	document := openRealCodeDocument(t, h, "guide.md")
	if err := h.tester.Click("Toggle Markdown preview"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	print, fetch := printMarkdownPage, fetchWebImage
	t.Cleanup(func() { printMarkdownPage, fetchWebImage = print, fetch })
	fetchWebImage = func(ctx context.Context, address string) ([]byte, error) {
		if address == "https://x.y/a.png" {
			return []byte("\x89PNG\r\n\x1a\n"), nil
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	printMarkdownPage = func(context.Context, string, mygo.PDFOptions) ([]byte, error) {
		t.Error("printed after it was cancelled")
		return nil, nil
	}
	dialog := &saveDialog{path: filepath.Join(t.TempDir(), "out.pdf"), done: make(chan struct{})}
	stubSaveDialog(t, dialog)
	h.app.exportCodeMarkdown(document, document.markdown, markdownAsPDF)
	h.waitFor(t, "the progress", func() bool {
		return containsText(h.texts(), "Exporting as PDF") && containsText(h.texts(), "Downloading pictures: 1 of 2")
	})
	if err := h.tester.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the end", func() bool { return containsText(h.texts(), "Export cancelled") })
	if containsText(h.texts(), "Exporting as PDF") {
		t.Error("the progress still shows")
	}
	if _, err := os.Stat(dialog.path); err == nil {
		t.Error("a cancelled export left a file")
	}
}

func TestMarkdownPaperFollowsTheRegion(t *testing.T) {
	for locale, want := range map[string]mygo.PageSize{"en-US": mygo.PageLetter, "es_MX": mygo.PageLetter, "zh-Hans-CN": mygo.PageA4, "en-GB": mygo.PageA4, "ca": mygo.PageA4, "": mygo.PageA4} {
		if got := markdownPaper(locale).PageSize; got != want {
			t.Errorf("%q prints on %v, want %v", locale, got, want)
		}
	}
}

// Every text the editor has in English has one in each language, but for
// those that are the same word.
func TestMarkdownEditorWritingMessagesAreLocalized(t *testing.T) {
	english := reflect.ValueOf(mdeditor.DefaultMessages())
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	for _, choice := range i18n.Choices[1:] {
		currentLanguage = choice.Code
		got := reflect.ValueOf(*markdownEditorMessages())
		for _, name := range strings.Fields("LinkPreview CopyLink EditLink RemoveLink NoSuchHeading CheckSpelling IgnoreWord LearnWord NoSuggestions SortAscending SortDescending CopyFiles CopyFilesHint LinkFiles LinkFilesHint AddingFiles ReadOnlyFiles FilesInSource AddFileDialog") {
			if text := got.FieldByName(name).String(); text == "" || text == english.FieldByName(name).String() {
				t.Errorf("%s: %s is not localized: %q", choice.Code, name, text)
			}
		}
	}
}

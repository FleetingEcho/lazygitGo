package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestSignOffTickIsKeptAndSignsCommits(t *testing.T) {
	h, git := amendHarness(t)
	a := h.app
	a.settings.CommitBoxOpen = true
	h.refresh()
	h.waitFor(t, "the author", a.canSignOff)
	h.refresh()
	if err := h.tester.Click("Sign off"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the choice", func() bool { return !a.signOffSaving && a.signsOff() })
	if got := git("config", "--local", "lazygitgo.signoff"); got != "true" {
		t.Errorf("the repository keeps %q", got)
	}
	git("add", ".")
	a.beginRefresh()
	h.waitFor(t, "the staged file", func() bool { return hasStagedFiles(a.snapshot.Files) && !a.actionBusy })
	a.setCommitWords(commitWords{"second", "body"})
	a.beginCommit()
	h.waitFor(t, "the commit", func() bool { return git("rev-list", "--count", "HEAD") == "2" && !a.actionBusy })
	if got := git("log", "-1", "--format=%B"); got != "second\n\nbody\n\nSigned-off-by: Test <test@example.com>" {
		t.Errorf("message %q", got)
	}
	if !a.signsOff() {
		t.Error("the choice went with the commit")
	}
}

func TestCommitTemplateFillsTheBoxAndIsNoMessage(t *testing.T) {
	h, git := amendHarness(t)
	a := h.app
	template := filepath.Join(t.TempDir(), "message.txt")
	if err := os.WriteFile(template, []byte("[KEY-] \n\n# Say why\nTested: \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("config", "commit.template", template)
	git("add", ".")
	a.beginRefresh()
	want := commitWords{"[KEY-] ", "Tested: "}
	h.waitFor(t, "the template", func() bool { return a.commitWords() == want && hasStagedFiles(a.snapshot.Files) && !a.actionBusy })
	if a.canCommit() || a.writesUnsent() || !a.commitBoxOpen() {
		t.Errorf("can commit %v, unsent %v, open %v", a.canCommit(), a.writesUnsent(), a.commitBoxOpen())
	}
	// Amending puts it aside and brings it back.
	h.tickAmend(t)
	a.setCommitAmend(false)
	if got := a.commitWords(); got != want {
		t.Errorf("after an amend the box has %+v", got)
	}
	a.settings.CommitBoxOpen = false
	a.commitSummary = "[KEY-1] second"
	h.refresh()
	if !a.canCommit() || !a.writesUnsent() {
		t.Error("a changed template cannot be committed")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "commit-template", h.tester)
	}
	a.beginCommit()
	h.waitFor(t, "the commit", func() bool { return git("rev-list", "--count", "HEAD") == "2" && !a.actionBusy })
	if got := git("log", "-1", "--format=%B"); got != "[KEY-1] second\n\nTested:" {
		t.Errorf("message %q", got)
	}
	h.waitFor(t, "the template again", func() bool { return a.commitWords() == want })

	// A squash's message takes the template's place; a user's words stay when
	// the template goes.
	a.seedSquashMessage("topic", "commit 1\n\n    one\n")
	if got := a.commitWords(); got != (commitWords{summary: "one"}) {
		t.Errorf("squash message %+v", got)
	}
	git("config", "--unset", "commit.template")
	a.beginRefresh()
	h.waitFor(t, "no template", func() bool { return a.commitTemplate.words.empty() })
	if a.commitSummary != "one" {
		t.Errorf("the message went with the template: %q", a.commitSummary)
	}
}

// dictionary finds the words it is given misspelled.
type dictionary struct {
	mdeditor.Spelling
	wrong   map[string][]string
	learned chan string
}

func (d dictionary) Check(_ context.Context, text string, _ []string) ([]mdeditor.SpellingRange, error) {
	var found []mdeditor.SpellingRange
	runes := []rune(text)
	for word := range d.wrong {
		size := len([]rune(word))
		for i := 0; i+size <= len(runes); i++ {
			if string(runes[i:i+size]) == word {
				found = append(found, mdeditor.SpellingRange{Start: i, End: i + size})
			}
		}
	}
	slices.SortFunc(found, func(a, b mdeditor.SpellingRange) int { return a.Start - b.Start })
	return found, nil
}

func (d dictionary) Suggest(_ context.Context, word string, _ []string) ([]string, error) {
	return d.wrong[word], nil
}

func (d dictionary) Learn(word string) error {
	delete(d.wrong, word)
	d.learned <- word
	return nil
}

func TestCommitMessageSpellingIsMarkedAndMended(t *testing.T) {
	previous, pause := markdownSpellcheck, commitSpellingPause
	words := dictionary{wrong: map[string][]string{"recieve": {"receive", "relieve"}, "zorkel": nil}, learned: make(chan string, 1)}
	markdownSpellcheck, commitSpellingPause = words, time.Millisecond
	t.Cleanup(func() { markdownSpellcheck, commitSpellingPause = previous, pause })
	h, _ := amendHarness(t)
	a := h.app
	a.commitSummary = "fix(recieve): 收到 recieve and recieve by zorkel"
	h.refresh()
	h.refresh()
	menu := func(path ...string) {
		t.Helper()
		if err := h.tester.RightClick("Commit message"); err != nil {
			t.Fatal(err)
		}
		if err := h.tester.ChooseMenuItem(path...); err != nil {
			t.Fatalf("%v in %v", err, h.tester.Menu())
		}
		h.refresh()
	}
	if a.summarySpelling.text != "" {
		t.Error("spelling is checked though nobody turned it on")
	}
	menu("Check spelling")
	h.waitFor(t, "the suggestions", func() bool {
		found := a.summarySpelling.words
		return len(found) == 2 && len(found[0].suggestions) == 2
	})
	if got := len(a.misspelledRanges(&a.summarySpelling, a.commitSummary)); got != 3 {
		t.Errorf("%d words are marked, want 3 without the scope", got)
	}
	h.refresh()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "commit-spelling", h.tester)
	}
	menu("Spelling: recieve", "receive")
	h.waitFor(t, "the mended message", func() bool { return a.commitSummary == "fix(recieve): 收到 receive and receive by zorkel" })
	h.waitFor(t, "the next check", func() bool { return len(a.summarySpelling.words) == 1 && a.summarySpelling.text == a.commitSummary })
	menu("Spelling: zorkel", "Add to the dictionary")
	if got := <-words.learned; got != "zorkel" {
		t.Errorf("learned %q", got)
	}
	h.waitFor(t, "a clean message", func() bool { return len(a.summarySpelling.words) == 0 && len(a.summarySpelling.wrong) == 0 })
	menu("Check spelling")
	if a.settings.CommitSpelling {
		t.Error("the check is still on")
	}
}

func TestCommitProseLeavesNamesOut(t *testing.T) {
	text := "feat(api)!: teach `gti` the readFile call, see docs/x.md\n\nPlain wrods (really) use HTTP and --signoff.\n    code hree\n```\nfenced\n```\nSigned-off-by: Someone <a@b.c>\n"
	got := commitProse(text)
	if len([]rune(got)) != len([]rune(text)) || strings.Count(got, "\n") != strings.Count(text, "\n") {
		t.Fatal("the words moved")
	}
	if words := strings.Join(strings.Fields(got), " "); words != "teach the call, see Plain wrods (really) use and" {
		t.Errorf("prose %q", words)
	}
}

func TestMisspelledRangesFollowTheText(t *testing.T) {
	old := []rune("helo big wrld")
	ranges := []mdeditor.SpellingRange{{Start: 0, End: 4}, {Start: 9, End: 13}}
	for now, want := range map[string][]mdeditor.SpellingRange{
		"helo big wrld":     ranges,
		"helo bigger wrld":  {{Start: 0, End: 4}, {Start: 12, End: 16}},
		"hello big wrld":    {{Start: 10, End: 14}},
		"helo big wrld now": ranges,
		"":                  nil,
	} {
		if got := movedRanges(ranges, old, []rune(now)); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", now, got, want)
		}
	}
}

func TestIgnoreTemplatesAreChosenAndAdded(t *testing.T) {
	h, git := amendHarness(t)
	a := h.app
	h.refresh()
	a.openIgnoreTemplates()
	h.waitFor(t, "the templates", func() bool { return len(a.picker.found) > 20 })
	a.searchPicker("node")
	h.refresh()
	h.refresh()
	if err := h.tester.Click("Node"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	a.searchPicker("")
	h.refresh()
	h.refresh()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "ignore-templates", h.tester)
	}
	if err := h.tester.Click("Add"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(a.snapshot.Root, ".gitignore")
	h.waitFor(t, "the rules", func() bool {
		content, _ := os.ReadFile(file)
		return strings.Contains(string(content), "### Node\n") && !a.actionBusy
	})
	if got := git("status", "--porcelain", "--", ".gitignore"); got != "?? .gitignore" {
		t.Errorf("status %q", got)
	}
	a.openIgnoreTemplates()
	h.waitFor(t, "the note on what is there", func() bool {
		return slices.ContainsFunc(a.picker.found, func(item pickItem) bool { return item.name == "Node" && item.detail == "Already in .gitignore" })
	})
}

func TestCommitTemplateIsWrittenInTheApp(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	h, git := amendHarness(t)
	a := h.app
	h.waitFor(t, "the author", func() bool { return a.userBanner.read })
	a.openCommitForm(false)
	h.refresh()
	h.refresh()
	open := func() {
		t.Helper()
		if err := h.tester.Click("Commit template"); err != nil {
			t.Fatal(err)
		}
		h.waitFor(t, "the template", func() bool { return a.templateForm.open && !a.templateForm.loading })
		h.refresh()
	}
	open()
	// A press beside the form closes it alone.
	h.tester.ClickAt(ui.Point{X: 20, Y: 780})
	h.refresh()
	if a.templateForm.open || !a.showCommitForm {
		t.Fatalf("after a press outside the forms are open: %v, %v", a.templateForm.open, a.showCommitForm)
	}
	open()
	h.tester.Type("KEY: ")
	h.refresh()
	examples := func() {
		t.Helper()
		if err := h.tester.Click("Template examples"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		h.refresh()
	}
	shows := func(part string) bool {
		return slices.ContainsFunc(h.texts(), func(text string) bool { return strings.Contains(text, part) })
	}
	examples()
	if shows("ParseHeader-8") {
		t.Error("an example is unfolded from the start")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "commit-template-list", h.tester)
	}
	if err := h.tester.Click("Go"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if !shows("ParseHeader-8") {
		t.Error("the example does not unfold")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "commit-template-examples", h.tester)
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if a.templateForm.examples || !a.templateForm.open {
		t.Error("Escape closes more or less than the examples")
	}
	examples()
	if err := h.tester.Click("Git"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if shows("ParseHeader-8") {
		t.Error("two examples are unfolded")
	}
	if err := h.tester.Click("Use this example"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if got := a.templateForm.draft().text; !a.templateForm.open || !strings.HasPrefix(got, "\n# area: what changes") {
		t.Errorf("the example was used as %q", got)
	}
	h.tester.Key(ui.Ctrl, ui.KeyZ)
	h.refresh()
	if got := a.templateForm.draft().text; got != "KEY: " {
		t.Errorf("Undo brings back %q", got)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "commit-template-form", h.tester)
	}
	if err := h.tester.Click("Save"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the filled message", func() bool { return !a.templateForm.open && a.commitSummary == "KEY: " })
	if !a.showCommitForm {
		t.Error("the commit form closed with the template's")
	}
	// Escape closes only the template's form.
	open()
	if !a.templateForm.draft().Configured {
		t.Error("the saved template is not shown as in use")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if a.templateForm.open || !a.showCommitForm {
		t.Errorf("after Escape the forms are open: %v, %v", a.templateForm.open, a.showCommitForm)
	}
	open()
	if err := h.tester.Click("Turn off"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "an empty message", func() bool { return !a.templateForm.open && a.commitSummary == "" && a.commitTemplate.configured == "" })
	if got := git("config", "--default", "none", "--get", "commit.template"); got != "none" {
		t.Errorf("the template is still %q", got)
	}
}

func TestCommitSpellingIsOffUntilSettingsTurnItOn(t *testing.T) {
	h, _ := amendHarness(t)
	a := h.app
	if a.settings.CommitSpelling {
		t.Fatal("spelling is checked from the start")
	}
	a.trySetting(settingsPageEditor, "Check spelling in commit messages")
	for range 5 {
		h.refresh()
		h.tester.Advance(time.Second)
	}
	if err := h.tester.Click("Check spelling in commit messages"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.CommitSpelling {
		t.Error("the switch in Settings does nothing")
	}
}

func TestTemplateExamplesLeaveNoHintInTheCommit(t *testing.T) {
	h, git := amendHarness(t)
	a := h.app
	h.waitFor(t, "the author", func() bool { return a.userBanner.read })
	session := a.session.(interface {
		repository.CommitTemplateFileSession
		repository.CommitRequestSession
	})
	for _, example := range templateExamples {
		if err := session.SaveCommitTemplate(t.Context(), false, example.template); err != nil {
			t.Fatal(err)
		}
		got, err := session.CommitTemplate(t.Context())
		if err != nil || got.Summary != "" || got.Guide == "" || strings.Contains(got.Description, "#") {
			t.Errorf("%s: %+v, %v", example.name, got, err)
		}
		for _, text := range []string{example.template, example.message} {
			for line := range strings.Lines(text) {
				if len([]rune(line)) > 80 {
					t.Errorf("%s has a long line: %q", example.name, line)
				}
			}
		}
	}
	// The last template has headings, so its hints stand below the description.
	git("config", "commit.template", ".git/commit-template")
	a.commitTemplate.stale = true
	a.loadUserIdentity()
	h.waitFor(t, "the template", func() bool { return strings.HasPrefix(a.commitBody, "Summary:") })
	a.openCommitForm(false)
	h.refresh()
	h.refresh()
	if !slices.ContainsFunc(h.texts(), func(text string) bool { return strings.Contains(text, "[ANDROID|GENERAL|IOS|INTERNAL]") }) {
		t.Error("the hints do not show")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "commit-template-hints", h.tester)
	}
}

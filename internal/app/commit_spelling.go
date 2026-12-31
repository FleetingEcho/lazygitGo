package app

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

// The commit message is checked with the system's dictionaries, as the Markdown
// editor's text is. A misspelled word is tinted, and its suggestions are in the
// field's context menu.

const (
	// commitSpellingWords is how many misspelled words the menu has.
	commitSpellingWords       = 6
	commitSpellingSuggestions = 5
)

// commitSpellingPause is how long typing has to rest before a check.
var commitSpellingPause = 400 * time.Millisecond

// misspelledWord is a word and what it may mean.
type misspelledWord struct {
	word        string
	suggestions []string
}

// textSpelling is what the check found in one of the fields.
type textSpelling struct {
	// text is what was last checked, or is being checked when busy.
	text   string
	wrong  []mdeditor.SpellingRange
	words  []misspelledWord
	cancel context.CancelFunc
	token  uint64
}

func (t *textSpelling) stop() {
	if t.cancel != nil {
		t.cancel()
	}
	*t = textSpelling{token: t.token + 1}
}

// spellingField is a text field whose spelling is checked.
type spellingField interface {
	ReplaceText(start, end int, text string)
	Focus()
}

type summarySpelling struct{ *ui.TextInputElement }

func (f summarySpelling) ReplaceText(start, end int, text string) {
	f.TextInputElement.ReplaceText(start, end, text)
}
func (f summarySpelling) Focus() { f.TextInputElement.Focus() }

type bodySpelling struct{ *ui.TextAreaElement }

func (f bodySpelling) ReplaceText(start, end int, text string) {
	f.TextAreaElement.ReplaceText(start, end, text)
}
func (f bodySpelling) Focus() { f.TextAreaElement.Focus() }

// checksSummary and checksBody check a field while it shows, as the setting
// says. The commit box and the commit form share what was found.
func (a *app) checksSummary(input *ui.TextInputElement, text func() string) {
	state := &a.summarySpelling
	input.TextRanges(live(func() []ui.TextRange { return a.misspelledRanges(state, text()) }))
	a.checksSpelling(input.Element, summarySpelling{input}, state, text)
}

func (a *app) checksBody(area *ui.TextAreaElement, text func() string) {
	state := &a.bodySpelling
	area.TextRanges(live(func() []ui.TextRange { return a.misspelledRanges(state, text()) }))
	a.checksSpelling(area.Element, bodySpelling{area}, state, text)
}

func (a *app) checksSpelling(element ui.Element, field spellingField, state *textSpelling, text func() string) {
	type wanted struct {
		on   bool
		text string
	}
	ui.Watch(live(func() wanted {
		if !a.settings.CommitSpelling {
			return wanted{}
		}
		return wanted{true, text()}
	}), func(now, _ wanted) {
		if !now.on {
			state.stop()
			return
		}
		a.checkSpelling(state, now.text)
	})
	element.ContextMenu(func(menu *ui.Menu) { a.spellingMenu(menu, field, state, text) })
}

func (a *app) checkSpelling(state *textSpelling, text string) {
	if text == state.text && (state.cancel != nil || text == "") {
		return
	}
	wrong := movedRanges(state.wrong, []rune(state.text), []rune(text))
	words := state.words
	state.stop()
	state.text, state.wrong, state.words = text, wrong, words
	if strings.TrimSpace(text) == "" {
		return
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state.cancel = cancel
	token, checker := state.token, markdownSpellcheck
	go func() {
		defer a.recoverBackground()
		select {
		case <-ctx.Done():
			return
		case <-time.After(commitSpellingPause):
		}
		found, err := checker.Check(ctx, commitProse(text), nil)
		if err != nil {
			// Without a dictionary there is nothing to say.
			found = nil
		}
		publish := func(words []misspelledWord) {
			a.updateChanged(func() bool {
				if token != state.token {
					return false
				}
				state.wrong, state.words = found, words
				return true
			})
		}
		runes := []rune(text)
		var words []misspelledWord
		for _, r := range found {
			if r.Start < 0 || r.End > len(runes) || r.Start >= r.End {
				continue
			}
			word := string(runes[r.Start:r.End])
			if len(words) < commitSpellingWords && !slices.ContainsFunc(words, func(w misspelledWord) bool { return w.word == word }) {
				words = append(words, misspelledWord{word: word})
			}
		}
		publish(words)
		if len(words) == 0 {
			return
		}
		words = slices.Clone(words)
		for i := range words {
			suggestions, err := checker.Suggest(ctx, words[i].word, nil)
			if err == nil {
				words[i].suggestions = suggestions[:min(len(suggestions), commitSpellingSuggestions)]
			}
		}
		publish(words)
	}()
}

// movedRanges are the ranges of old where the words are in now, so that the
// marks stay on them until the next check. Words that changed lose theirs.
func movedRanges(ranges []mdeditor.SpellingRange, old, now []rune) []mdeditor.SpellingRange {
	if slices.Equal(old, now) {
		return ranges
	}
	start := 0
	for start < min(len(old), len(now)) && old[start] == now[start] {
		start++
	}
	end := 0
	for end < min(len(old), len(now))-start && old[len(old)-1-end] == now[len(now)-1-end] {
		end++
	}
	var moved []mdeditor.SpellingRange
	for _, r := range ranges {
		switch {
		case r.End < start || r.End == start && (start == len(now) || !unicode.IsLetter(now[start])):
			moved = append(moved, r)
		case r.Start > len(old)-end:
			by := len(now) - len(old)
			moved = append(moved, mdeditor.SpellingRange{Start: r.Start + by, End: r.End + by})
		}
	}
	return moved
}

func (a *app) misspelledRanges(state *textSpelling, text string) []ui.TextRange {
	if !a.settings.CommitSpelling || len(state.wrong) == 0 {
		return nil
	}
	length := len([]rune(text))
	var ranges []ui.TextRange
	for _, r := range movedRanges(state.wrong, []rune(state.text), []rune(text)) {
		if r.Start >= 0 && r.Start < r.End && r.End <= length {
			ranges = append(ranges, ui.TextRange{Start: r.Start, End: r.End, Background: s.Palette.Danger.Alpha(0.22), Radius: 3})
		}
	}
	return ranges
}

func (a *app) spellingMenu(menu *ui.Menu, field spellingField, state *textSpelling, text func() string) {
	if a.settings.CommitSpelling && state.text == text() {
		for _, wrong := range state.words {
			menu.Submenu(trf("Spelling: %s", wrong.word), func(menu *ui.Menu) {
				for _, suggestion := range wrong.suggestions {
					menu.Item(suggestion).OnClick(handler(func() { respell(field, state, text(), wrong.word, suggestion) }))
				}
				if len(wrong.suggestions) == 0 {
					menu.Item(tr("No suggestions")).Disabled(true)
				}
				menu.Separator()
				menu.Item(tr("Add to the dictionary")).OnClick(handler(func() { a.acceptWord(state, wrong.word, markdownSpellcheck.Learn) }))
				menu.Item(tr("Ignore until the app closes")).OnClick(handler(func() { a.acceptWord(state, wrong.word, markdownSpellcheck.Ignore) }))
			})
		}
		if len(state.words) > 0 {
			menu.Separator()
		}
	}
	menu.EditItems()
	menu.Separator()
	menu.Item(tr("Check spelling")).Checked(a.settings.CommitSpelling).OnClick(handler(func() {
		a.settings.CommitSpelling = !a.settings.CommitSpelling
		a.settingsChanged()
	}))
}

// respell writes a word anew wherever it was found misspelled, the last first:
// the places before it stay where they are.
func respell(field spellingField, state *textSpelling, text, word, with string) {
	runes := []rune(text)
	if text != state.text {
		return
	}
	for _, r := range slices.Backward(slices.Clone(state.wrong)) {
		if r.Start >= 0 && r.Start < r.End && r.End <= len(runes) && string(runes[r.Start:r.End]) == word {
			field.ReplaceText(r.Start, r.End, with)
		}
	}
	field.Focus()
}

// acceptWord has the checker take a word as right, off the window's thread, and
// checks both fields again.
func (a *app) acceptWord(state *textSpelling, word string, accept func(string) error) {
	go func() {
		defer a.recoverBackground()
		err := accept(word)
		a.update(func() {
			if err != nil {
				a.notifyToast(appToast{kind: "error", title: "Could not add the word to the dictionary", description: safeError(err)})
				return
			}
			for _, state := range []*textSpelling{&a.summarySpelling, &a.bodySpelling} {
				text := state.text
				state.stop()
				if a.settings.CommitSpelling {
					a.checkSpelling(state, text)
				}
			}
		})
	}()
}

var (
	commitTypePrefix = regexp.MustCompile(`^[\p{L}\d_-]+(\([^()]*\))?!?:`)
	commitTrailer    = regexp.MustCompile(`^[A-Z][A-Za-z]*(-[A-Za-z]+)+: `)
	commitInlineCode = regexp.MustCompile("`[^`]*`")
)

// commitProse is text with blanks for all that is no prose: code, paths, names
// of a program, addresses, the type before the summary and trailers. Each rune
// stays where it was.
func commitProse(text string) string {
	var out strings.Builder
	fenced := false
	first := true
	for line := range strings.Lines(text) {
		trimmed := strings.TrimSpace(line)
		fence := strings.HasPrefix(trimmed, "```")
		if fence {
			fenced = !fenced
		}
		if fence || fenced || commitTrailer.MatchString(line) || strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			out.WriteString(blankText(line))
			first = false
			continue
		}
		if first {
			line = commitTypePrefix.ReplaceAllStringFunc(line, blankText)
			first = false
		}
		line = commitInlineCode.ReplaceAllStringFunc(line, blankText)
		out.WriteString(blankNames(line))
	}
	return out.String()
}

func blankText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return r
		}
		return ' '
	}, text)
}

// blankNames blanks the words of a line that are names rather than prose.
func blankNames(line string) string {
	runes := []rune(line)
	for start := 0; start < len(runes); {
		if unicode.IsSpace(runes[start]) {
			start++
			continue
		}
		end := start
		for end < len(runes) && !unicode.IsSpace(runes[end]) {
			end++
		}
		if isNameWord(string(runes[start:end])) {
			for i := start; i < end; i++ {
				runes[i] = ' '
			}
		}
		start = end
	}
	return string(runes)
}

func isNameWord(word string) bool {
	if strings.HasPrefix(word, "-") && len(word) > 1 {
		return true
	}
	word = strings.TrimFunc(word, func(r rune) bool { return strings.ContainsRune(`.,;:!?()[]{}"'“”‘’…`, r) })
	if strings.ContainsAny(word, `_/\@#=<>$*&|~.:0123456789`) {
		return true
	}
	// camelCase, and words in capitals.
	previous := rune(0)
	for _, r := range word {
		if unicode.IsUpper(r) && unicode.IsLetter(previous) {
			return true
		}
		previous = r
	}
	return false
}

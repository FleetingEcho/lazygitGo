package app

import (
	"context"
	"errors"
	"sync"

	"github.com/egoist/mygo/plugins/spellcheck"
	"github.com/egoist/mygo/ui/mdeditor"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// markdownSpellChecker is the system's checker, which every Markdown editor
// shares. It is opened by the first text to check, off the window's thread:
// opening waits for the system. Where the system has none, the editor marks
// nothing.
type markdownSpellChecker struct {
	open func() (mdeditor.Spelling, error)
}

var markdownSpellcheck mdeditor.Spelling = &markdownSpellChecker{open: sync.OnceValues(func() (checker mdeditor.Spelling, err error) {
	defer safego.Catch(&err)
	opened, err := spellcheck.New()
	if err != nil {
		// None that works is the same as none: not an error to show.
		return nil, errors.Join(errors.ErrUnsupported, err)
	}
	return opened, nil
})}

// markdownSpellchecker is the checker of an editor, nil when the user turned
// checking off.
func (a *app) markdownSpellchecker() mdeditor.Spelling {
	if a.settings.MarkdownSpellingOff {
		return nil
	}
	return markdownSpellcheck
}

func (c *markdownSpellChecker) Check(ctx context.Context, text string, languages []string) (found []mdeditor.SpellingRange, err error) {
	defer safego.Catch(&err)
	checker, err := c.open()
	if err != nil {
		return nil, err
	}
	return checker.Check(ctx, text, languages)
}

func (c *markdownSpellChecker) Suggest(ctx context.Context, word string, languages []string) (words []string, err error) {
	defer safego.Catch(&err)
	checker, err := c.open()
	if err != nil {
		return nil, err
	}
	return checker.Suggest(ctx, word, languages)
}

func (c *markdownSpellChecker) Learn(word string) (err error) {
	defer safego.Catch(&err)
	checker, err := c.open()
	if err != nil {
		return err
	}
	return checker.Learn(word)
}

func (c *markdownSpellChecker) Ignore(word string) (err error) {
	defer safego.Catch(&err)
	checker, err := c.open()
	if err != nil {
		return err
	}
	return checker.Ignore(word)
}

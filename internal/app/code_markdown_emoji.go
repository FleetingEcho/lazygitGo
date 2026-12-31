package app

import (
	"sync"

	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

// markdownSourceOptions is how the preview reads a file: as mdeditor reads a
// document of its own, or the two would not match.
func markdownSourceOptions(mdx bool) richtext.MarkdownSourceOptions {
	return richtext.MarkdownSourceOptions{PreserveSoftBreaks: true, Extensions: true, MDX: mdx, Emoji: markdownEmoji}
}

var markdownEmojiNames sync.Map // the emoji of each name asked for, or ""

// markdownEmoji returns the emoji GitHub's shortcode of that name shows, or "".
// The names are mdeditor's, which tells them only by reading a document.
func markdownEmoji(name string) string {
	if known, ok := markdownEmojiNames.Load(name); ok {
		return known.(string)
	}
	char := ""
	for _, paragraph := range mdeditor.NewDocument(":" + name + ":").Rich().Text().Paragraphs() {
		for _, run := range paragraph.Runs {
			if a := run.Attributes.Attachment; a != nil && a.Kind == richtext.EmojiObject && a.Source == name {
				char = a.Name
			}
		}
	}
	markdownEmojiNames.Store(name, char)
	return char
}

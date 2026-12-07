package app

import (
	"github.com/egoist/mygo/ui"
	// richTip is the content of a tooltip that needs more than one plain sentence:
	// a title with its shortcut as a key badge, an explanation, and identifiers such
	// as hashes or paths in badges of their own. Short single-sentence tooltips keep
	// using Element.Tooltip, whose look matches the rest of the toolkit.
)

type richTip struct {
	Title    string
	Body     string
	Shortcut string
	// Mono holds the identifiers (hashes, refs, paths, commands), one badge each.
	Mono []string
	// Font is the family of the Mono badges; empty keeps the default.
	Font string
	// Notice is a warning set apart from the body, in the warning color with
	// an icon, for the one thing the reader must not miss.
	Notice string
}

// richTooltip shows tip beside anchor when the pointer rests on it. It must run
// after anchor is built, in the same frame, as TooltipBase requires.
func richTooltip(anchor ui.Element, tip richTip) {
	// uiport: stub. Original: git show a64f6cf:internal/app/tooltip_rich.go
}

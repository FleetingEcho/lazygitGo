package app

import (
	s "github.com/egoist/mygo/style"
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
	c := ui.Current()
	theme := c.Theme()
	if tip.Title != "" {
		anchor.Description(tip.Title)
	}
	// TODO(mygo 1.0): ui.TooltipBase takes the tip's text in 1.0, which also names the anchor for assistive technology: ui.TooltipBase(anchor, text, fn)
	ui.TooltipBase(anchor, func(t ui.Element) {
		// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		t.Padding(8, 10).Radius(theme.Radius+2).Background(s.Palette.Surface).Border(1, s.Palette.Border).
			Shadow(0, 2, 10, 0, s.RGBA(0, 0, 0, 0.25)).Margin(0, 0, 6, 0).MaxWidth(440).
			Children(func() {
				ui.Column().Style(s.Gap(6)).Children(func() {
					if tip.Title != "" || tip.Shortcut != "" {
						ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
							if tip.Title != "" {
								ui.Text(tip.Title).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1))
							}
							if tip.Shortcut != "" {
								pickerKeyHint(tip.Shortcut)
							}
						})
					}
					if tip.Body != "" {
						ui.Text(tip.Body).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					}
					if tip.Notice != "" {
						// TODO(mygo 1.0): .Background(s.Palette.Warning.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(s.Palette.Warning.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Align(s.Start), s.Gap(8), s.Padding(7, 9), s.Background(s.Palette.
							Warning.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(s.Palette.
							Warning.Alpha(0.5)), s.Radius(theme.Radius)).Children(func() {
							ui.Icon(softResetIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Warning), s.NoShrink(true))
							ui.Text(tip.Notice).Style(s.TextColor(s.Palette.Text), s.FontSize(theme.FontSize-1), s.Grow(1), s.MinWidth(0))
						})
					}
					if len(tip.Mono) > 0 {
						ui.Column().Style(s.Gap(4)).Children(func() {
							for _, value := range tip.Mono {
								// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(s.Palette.Accent.Alpha(0.3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(s.Padding(2, 7), s.Radius(theme.Radius), s.Background(s.Palette.
									Accent.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(s.Palette.
									Accent.Alpha(0.3))).Children(func() {
									text := ui.Text(value).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.Text))
									if tip.Font != "" {
										// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
										text.Font(tip.Font)
									}
								})
							}
						})
					}
				})
			})
	})
}

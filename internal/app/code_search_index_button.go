package app

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// indexIcon is a small database drum: the repository's search index.
var indexIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="8" cy="3.8" rx="5" ry="2"/><path d="M3 3.8v8.4c0 1.1 2.2 2 5 2s5-.9 5-2V3.8"/><path d="M3 8c0 1.1 2.2 2 5 2s5-.9 5-2"/></svg>`))

// codeSearchIndexButton shows whether this repository's search index exists, in
// the Code sidebar's header, and builds it when it does not. The icon's color
// is the answer: green for an index that is ready, amber for one that is too
// large, the text color while there is none.
func (a *app) codeSearchIndexButton() {
	c := ui.Current()
	if a.code.filesTruncated || a.currentZoektRepositoryRoot() == "" || !codeSearchIndexingSupported() {
		return
	}
	theme := c.Theme()
	state := a.code.searchIndex
	color := s.Palette.TextMuted
	var label, tooltip string
	var run func()
	building := state.busy || state.status == codeSearchIndexChecking
	var togglePause func()
	switch {
	case !a.zoektCodeSearchEnabled():
		label = tr("Code search index is off")
		tooltip = tr("Code search index is off for this repository. Click to turn it on and build it.")
		run = func() { a.enableZoekt() }
	case a.code.searchIndexPaused:
		color = s.Palette.Warning
		label = tr("Code search indexing paused")
		tooltip = tr("Double-click to restart indexing.")
		togglePause = func() {
			a.code.searchIndexPaused = false
			a.startCodeSearchIndex()
		}
	case building:
		color = s.Palette.Warning
		label = tr("Building the code search index")
		tooltip = tr("Building the code search index. This can take a while, and it is what makes searching the whole codebase fast. Until it is ready, search uses ripgrep.") + "\n" + tr("Double-click to pause indexing.")
		togglePause = func() {
			a.code.searchIndexPaused = true
			a.resetCodeSearchIndex()
		}
	case state.status == codeSearchIndexReady:
		color = s.Palette.Success
		label = tr("Code search index is ready")
		tooltip = trf("Indexed: %d files, %s on disk. Click to check that it is up to date.", state.documents, formatRemoteTransferBytes(state.bytes))
		run = a.startCodeSearchIndex
	case state.status == codeSearchIndexUnavailable:
		color = s.Palette.Warning
		label = tr("Code search index is too large")
		tooltip = trf("This repository is over the %d GiB index limit, so search uses ripgrep. Click to change the limit in Settings.", codeSearchIndexSourceBytesLimit()>>30)
		run = func() { a.openSettingsSection(settingsPageCache) }
	default:
		label = tr("Code search is not indexed")
		tooltip = tr("This repository is not indexed, so search uses ripgrep. Click to build the index.")
		run = a.startCodeSearchIndex
	}
	if len(a.code.smartSkips) > 0 && !a.settings.SmartSearchSkipDisabled {
		tooltip += "\n" + trf("Skipping %d folders: %s", len(a.code.smartSkips), shorten(strings.Join(a.code.smartSkips, ", "), 160))
	}
	button := navButtonBase().Style(s.Padding(4), s.Radius(theme.Radius)).Label(label).Tooltip(tooltip)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.Children(func() {
		const size = 18
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !building {
			ui.Icon(indexIcon).Style(s.FontSize(14), s.TextColor(color))
			return
		}
		// While the index is being built the drum fills from the bottom to the
		// top again and again, slowly, until the index is ready.
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.Keyframes(frames, options…), made once; play again with its Play (see docs/ui/migration.md#animation)
		fill := button.Keyframes("index-building", []ui.Keyframe{{At: 0, Value: 0}, {At: 2600 * time.Millisecond, Value: 1}},
			ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
		ui.Box().Style(s.Width(size), s.Height(size), s.Radius(4), s.Overflow(s.Clip)).Children(func() {
			// TODO(mygo 1.0): .Height(size * fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(color.Alpha(0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(size*fill), s.Background(color.Alpha(0.4)))
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(indexIcon).Style(s.FontSize(14), s.TextColor(color))
			})
		})
	})
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if togglePause != nil && button.DoubleClicked() {
		togglePause()
	} else if button.Clicked() && run != nil {
		run()
	}
}

// startCodeSearchIndex builds the index now, or checks that the one on disk is
// current: it reads the file list first when that is not done yet.
func (a *app) startCodeSearchIndex() {
	if a.code.filesTruncated || a.code.searchIndexPaused {
		return
	}
	a.code.searchIndexWanted = true
	state := &a.code.searchIndex
	if !a.code.filesLoaded {
		a.requestCodeFiles()
		return
	}
	if state.busy {
		return
	}
	state.requested = false
	if state.status == codeSearchIndexUnavailable {
		state.status = codeSearchIndexMissing
	}
	a.ensureCodeSearchIndex()
}

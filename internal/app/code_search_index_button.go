package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
)

// indexIcon is a small database drum: the repository's search index.
var indexIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="8" cy="3.8" rx="5" ry="2"/><path d="M3 3.8v8.4c0 1.1 2.2 2 5 2s5-.9 5-2V3.8"/><path d="M3 8c0 1.1 2.2 2 5 2s5-.9 5-2"/></svg>`))

// codeSearchIndexButton shows whether this repository's search index exists, in
// the Code sidebar's header, and builds it when it does not. The icon's color
// is the answer: green for an index that is ready, amber for one that is too
// large, the text color while there is none.
func (a *app) codeSearchIndexButton() {
	type state struct {
		hidden, enabled, paused, building bool
		status, documents                 int
		bytes                             int64
		skips                             string
	}
	ui.DynamicOn(live(func() state {
		index := a.code.searchIndex
		out := state{
			hidden:  a.code.filesTruncated || a.currentZoektRepositoryRoot() == "" || !codeSearchIndexingSupported(),
			enabled: a.zoektCodeSearchEnabled(), paused: a.code.searchIndexPaused,
			building: index.busy || index.status == codeSearchIndexChecking,
			status:   int(index.status), documents: int(index.documents), bytes: int64(index.bytes),
		}
		if len(a.code.smartSkips) > 0 && !a.settings.SmartSearchSkipDisabled {
			out.skips = trf("Skipping %d folders: %s", len(a.code.smartSkips), shorten(strings.Join(a.code.smartSkips, ", "), 160))
		}
		return out
	}), func(current state) {
		if current.hidden {
			return
		}
		a.codeSearchIndexControl(current.building, current.skips)
	})
}

func (a *app) codeSearchIndexControl(building bool, skips string) {
	theme := ui.Untrack(ui.Current().Theme)
	index := a.code.searchIndex
	color := theme.TextMuted
	var label, tooltip string
	var run, togglePause func()
	switch {
	case !a.zoektCodeSearchEnabled():
		label = tr("Code search index is off")
		tooltip = tr("Code search index is off for this repository. Click to turn it on and build it.")
		run = a.enableZoekt
	case a.code.searchIndexPaused:
		color = theme.Warning
		label = tr("Code search indexing paused")
		tooltip = tr("Double-click to restart indexing.")
		togglePause = func() {
			a.code.searchIndexPaused = false
			a.startCodeSearchIndex()
		}
	case building:
		color = theme.Warning
		label = tr("Building the code search index")
		tooltip = tr("Building the code search index. This can take a while, and it is what makes searching the whole codebase fast. Until it is ready, search uses ripgrep.") + "\n" + tr("Double-click to pause indexing.")
		togglePause = func() {
			a.code.searchIndexPaused = true
			a.resetCodeSearchIndex()
		}
	case index.status == codeSearchIndexReady:
		color = theme.Success
		label = tr("Code search index is ready")
		tooltip = trf("Indexed: %d files, %s on disk. Click to check that it is up to date.", index.documents, formatRemoteTransferBytes(index.bytes))
		run = a.startCodeSearchIndex
	case index.status == codeSearchIndexUnavailable:
		color = theme.Warning
		label = tr("Code search index is too large")
		tooltip = trf("This repository is over the %d GiB index limit, so search uses ripgrep. Click to change the limit in Settings.", codeSearchIndexSourceBytesLimit()>>30)
		run = func() { a.openSettingsSection(settingsPageCache) }
	default:
		label = tr("Code search is not indexed")
		tooltip = tr("This repository is not indexed, so search uses ripgrep. Click to build the index.")
		run = a.startCodeSearchIndex
	}
	if skips != "" {
		tooltip += "\n" + skips
	}
	button := navButtonBase().Style(s.Padding(4), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
		s.Hover(s.Background(s.Palette.SurfaceHover))).Label(label).Tooltip(tooltip)
	button.Children(func() {
		const size = 18
		if !building {
			ui.Icon(indexIcon).Style(s.FontSize(14), s.TextColor(color))
			return
		}
		// While the index is being built the drum fills from the bottom to the
		// top again and again, slowly, until the index is ready.
		fill := ui.Keyframes([]ui.Keyframe{{At: 0, Value: 0}, {At: 2600 * time.Millisecond, Value: 1}},
			ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
		ui.Box().Style(s.Width(size), s.Height(size), s.Radius(4), s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Background(color.Alpha(0.4)),
				s.Dynamic(func() s.Attr { return s.Height(size * fill.Get()) }))
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
				s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(indexIcon).Style(s.FontSize(14), s.TextColor(color))
			})
		})
	})
	if run != nil {
		button.OnClick(handler(run))
	}
	if togglePause != nil {
		pause := handler(togglePause)
		button.ObserveInput(func(event ui.InputEvent) {
			if event.Kind == ui.InputPointerDown && event.Clicks == 2 {
				pause()
			}
		})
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

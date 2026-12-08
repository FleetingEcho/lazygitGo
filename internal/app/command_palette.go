package app

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// focusRestoreTarget stores logical UI identity only. MyGo's Modal restores
// the exact prior control when it still exists; the keyboard pane is the
// fallback when that control disappeared during command execution.
type focusRestoreTarget struct {
	app  *app
	pane string
}

// paletteShellRun follows one command started with the ! mode. It outlives
// the palette: closing the window never cancels the command, and reopening it
// shows the command's progress or result until it is dismissed.
type paletteShellRun struct {
	app       *app
	entryID   uint64
	line      string
	cancelled bool
}

func (r paletteShellRun) active() bool { return r.app != nil && r.entryID != 0 }

// entry finds the run's command-log record; false once the log dropped it.
func (r paletteShellRun) entry() (repository.CommandEntry, bool) {
	if !r.active() {
		return repository.CommandEntry{}, false
	}
	return r.app.commandLog.Entry(r.entryID)
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
type commandPaletteState struct {
	history      paletteHistoryState
	open         bool
	query        string
	selected     int
	scroll       ui.ScrollState
	search       ui.Handle
	restore      focusRestoreTarget
	recent       []commandID
	pinned       []commandID
	shellRun     paletteShellRun
	shellHistory []string
	uses         map[commandID]int
	// target is the commit whose actions the palette lists; commitSearch is the
	// Git search behind the # mode and a pasted hash.
	target       *paletteCommitTarget
	commitSearch paletteCommitSearch
	historyPos   int
	// filesChangedOnly limits the / list to changed files.
	filesChangedOnly bool
	// hintsOpen unfolds the list of mode characters; it starts folded.
	hintsOpen       bool
	historyDraft    string
	actionIndex     int
	notice          string
	revealSelection bool
	// topID is the first candidate of the last frame. When results arrive late
	// or re-rank and the first one changes, the list returns to the top.
	topID commandID
}

func (s *shell) commandContext() commandContext {
	return commandContext{Shell: s, App: s.activeApp()}
}

// openCommandPalette opens only over ordinary application content. Existing
// safety forms and confirmations always keep the top-most interaction scope.
func (s *shell) openCommandPalette() {
	s.openCommandPaletteWithQuery("")
}

func (s *shell) openCommandPaletteWithQuery(query string) {
	c := ui.Current()
	if s == nil || s.palette.open || s.activity.open {
		return
	}
	// The Home picker has no workspace to search, so the palette stays closed.
	if t := s.activeTab(); t != nil && !t.repository() {
		return
	}
	a := s.activeApp()
	if a != nil && a.paletteBlocked() {
		// Say why nothing opened, rather than ignoring the click or the key.
		a.notifyTranslated("info", tr("Command Palette is unavailable"),
			trf("Close %s first, then open the Command Palette again.", a.paletteBlockReason()))
		return
	}
	s.palette.open = true
	if entry, ok := s.palette.shellRun.entry(); !ok || !entry.Running {
		// Output left over from an earlier command is not shown again.
		s.palette.shellRun = paletteShellRun{}
	}
	s.loadPaletteState()
	s.loadPaletteHistory(a)
	if !s.palette.history.loadFailed {
		s.syncPaletteHistoryRecents()
	}
	s.palette.history.open, s.palette.history.clear = false, false
	s.palette.history.lastQuery = ""
	s.palette.target = nil
	s.palette.historyPos = -1
	s.palette.actionIndex = 0
	if _, ok := s.palette.shellRun.entry(); !ok {
		s.palette.shellRun = paletteShellRun{}
	}
	s.palette.query = query
	if query == "/" {
		s.palette.filesChangedOnly = false
	}
	s.palette.selected = 0
	s.palette.notice = ""
	s.palette.revealSelection = true
	s.palette.scroll.Y = 0
	s.palette.restore = focusRestoreTarget{}
	if a != nil {
		pane := a.keyboardLastPane
		if c != nil {
			pane = a.focusedKeyboardPane()
		}
		s.palette.restore = focusRestoreTarget{app: a, pane: pane}
	}
	s.palette.search.CancelFocus()
	s.invalidate()
}

func (s *shell) closeCommandPalette(restore bool) {
	if s == nil || !s.palette.open {
		return
	}
	if s.palette.target == nil && !s.palette.history.open {
		s.rememberPaletteQuery(s.activeApp(), s.palette.query)
	}
	s.palette.open = false
	s.palette.history.open = false
	s.palette.target = nil
	if search := &s.palette.commitSearch; search.cancel != nil {
		search.cancel()
		*search = paletteCommitSearch{token: search.token}
	}
	if run := s.palette.shellRun; run.app != nil {
		run.app.paletteOutputVisible.Store(false)
		// A finished command's output is cleared with the window; one still
		// running stays until it ends (it is in the command log either way).
		if entry, ok := run.entry(); !ok || !entry.Running {
			s.palette.shellRun = paletteShellRun{}
		}
	}
	s.palette.query = ""
	s.palette.selected = 0
	s.palette.notice = ""
	s.palette.search.CancelFocus()
	if restore && s.palette.restore.app != nil && !s.palette.restore.app.modalOpen() {
		a := s.palette.restore.app
		if s.activeApp() == a && s.palette.restore.pane != "" {
			// finishKeyboardFrame falls back to the section's primary pane if
			// this identity was removed while the palette was open.
			a.keyboardFocus = s.palette.restore.pane
		}
	}
	s.palette.restore = focusRestoreTarget{}
	s.invalidate()
}

func (s *shell) rememberCommand(id commandID) {
	s.loadPaletteHistory(s.activeApp())
	if s.palette.history.Paused || s.palette.history.loadFailed {
		return
	}
	recent := make([]commandID, 0, 20)
	recent = append(recent, id)
	for _, existing := range s.palette.recent {
		if existing != id && len(recent) < 20 {
			recent = append(recent, existing)
		}
	}
	s.palette.recent = recent
	if s.palette.uses == nil {
		s.palette.uses = make(map[commandID]int)
	}
	s.palette.uses[id]++
	s.trimCommandUses()
	s.savePaletteState()
}

func commandIDsToStrings(ids []commandID) []string {
	out := make([]string, len(ids))
	for index, id := range ids {
		out[index] = string(id)
	}
	return out
}

// loadPaletteState reads the persisted pins, recents and shell history from
// the active workspace's settings.
func (s *shell) loadPaletteState() {
	a := s.activeApp()
	if a == nil {
		return
	}
	toIDs := func(values []string) []commandID {
		ids := make([]commandID, len(values))
		for index, value := range values {
			ids[index] = commandID(value)
		}
		return ids
	}
	s.palette.pinned = toIDs(a.settings.PinnedCommands)
	s.palette.recent = toIDs(a.settings.RecentCommands)
	s.palette.shellHistory = append([]string(nil), a.settings.ShellHistory...)
	s.palette.uses = make(map[commandID]int, len(a.settings.CommandUses))
	for id, count := range a.settings.CommandUses {
		s.palette.uses[commandID(id)] = count
	}
}

// savePaletteState stores the pins, recents and shell history beside the
// other preferences so they survive a restart.
func (s *shell) savePaletteState() {
	a := s.activeApp()
	if a == nil {
		return
	}
	a.settings.PinnedCommands = normalizeCommandList(commandIDsToStrings(s.palette.pinned), 50)
	a.settings.RecentCommands = normalizeCommandList(commandIDsToStrings(s.palette.recent), 20)
	a.settings.ShellHistory = normalizeCommandList(s.palette.shellHistory, 50)
	a.settings.CommandUses = nil
	if len(s.palette.uses) > 0 {
		a.settings.CommandUses = make(map[string]int, len(s.palette.uses))
		for id, count := range s.palette.uses {
			a.settings.CommandUses[string(id)] = count
		}
	}
	copyPreferences := func(settings *appSettings) {
		settings.PinnedCommands = a.settings.PinnedCommands
		settings.RecentCommands = a.settings.RecentCommands
		settings.ShellHistory = a.settings.ShellHistory
		settings.CommandUses = a.settings.CommandUses
	}
	copyPreferences(&s.settings)
	for _, tab := range s.tabs {
		if tab != nil && tab.app != nil {
			copyPreferences(&tab.app.settings)
		}
	}
	if a.dataDir() != "" {
		a.saveSettings()
	}
}

// rememberShellLine records a ! command line, newest first.
func (s *shell) rememberShellLine(line string) {
	s.rememberShellLineAs(line, "commands/run-line")
}

func (s *shell) rememberShellLineAs(line string, id commandID) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	s.recordPaletteHistory(s.activeApp(), paletteHistoryEntry{Kind: paletteHistoryShell, Text: line, Command: id})
	if s.palette.history.Paused || s.palette.history.loadFailed {
		return
	}
	s.palette.shellHistory = normalizeCommandList(append([]string{line}, s.palette.shellHistory...), 50)
	s.palette.historyPos = -1
	s.savePaletteState()
}

// recallShellLine moves through the ! history: older with delta 1, newer with
// -1. Moving past the newest entry restores what was being typed.
func (s *shell) recallShellLine(delta int) {
	history := s.palette.shellHistory
	if len(history) == 0 {
		return
	}
	if s.palette.historyPos < 0 {
		if delta < 0 {
			return
		}
		_, s.palette.historyDraft = commandQueryMode(s.palette.query)
	}
	next := s.palette.historyPos + delta
	switch {
	case next < 0:
		s.palette.historyPos = -1
		s.palette.query = "!" + s.palette.historyDraft
	case next >= len(history):
		return
	default:
		s.palette.historyPos = next
		s.palette.query = "!" + history[next]
	}
	s.palette.selected = 0
}

// invokeCommand is shared by palette and Command Catalog-backed cards. It
// re-resolves the current tab and command state; no row callback is retained.
func (s *shell) invokeCommand(id commandID) commandInvokeResult {
	return s.invokeCommandAction(id, 0)
}

func (s *shell) invokeCommandAction(id commandID, action int) commandInvokeResult {
	if s == nil {
		return commandInvokeResult{Status: commandInvokeUnknown, Reason: "The window is unavailable"}
	}
	ctx := s.commandContext()
	paletteOpen, query, target := s.palette.open, s.palette.query, s.palette.target
	result := s.catalogFor(ctx).InvokeAction(ctx, id, action)
	if !result.Accepted() {
		if s.palette.open {
			s.palette.notice = tr(result.Reason)
		}
		return result
	}
	if paletteOpen {
		if target == nil {
			s.rememberPaletteQuery(ctx.App, query)
		}
		mode, _ := commandQueryMode(query)
		if mode != '!' && result.Label != "" && !strings.HasPrefix(string(id), "commits/guide/") &&
			id != "history/search-typed-code-changes" {
			entry := paletteHistoryEntry{Kind: paletteHistoryCommand, Text: result.Label, Command: id, Query: query, Action: action}
			if target != nil {
				entry.Commit = &target.commit
			} else if picked := s.palette.target; strings.HasPrefix(string(id), "history/commit/") && picked != nil {
				entry.Commit = &picked.commit
			}
			s.recordPaletteHistory(ctx.App, entry)
		}
		s.rememberCommand(id)
	}
	if s.palette.open && !result.KeepOpen {
		s.closeCommandPalette(true)
	}
	return result
}

func (s *shell) commandPaletteCandidates() []commandCandidate {
	ctx := s.commandContext()
	hints := commandSearchHints{Recent: s.palette.recent, Pinned: s.palette.pinned, Uses: s.palette.uses}
	if s.palette.target != nil {
		hints.Mode = 'a'
	}
	return s.catalogFor(ctx).SearchWith(ctx, s.palette.query, hints)
}

// togglePinnedCommand pins or unpins a command for the rest of the session;
// pinned commands lead the empty-query list.
func (s *shell) togglePinnedCommand(id commandID) {
	for index, existing := range s.palette.pinned {
		if existing == id {
			s.palette.pinned = append(s.palette.pinned[:index:index], s.palette.pinned[index+1:]...)
			s.savePaletteState()
			return
		}
	}
	s.palette.pinned = append(s.palette.pinned, id)
	s.savePaletteState()
}

// commandPaletteSection names the empty-query section a candidate belongs to.
func commandPaletteSection(candidate commandCandidate) string {
	switch candidate.emptyRank {
	case -1:
		return "Pinned"
	case 0:
		return "Suggested"
	case 1:
		return "Recent"
	case 2:
		return "Navigation"
	}
	return ""
}

// commandLabelSpans bolds the matched characters of a label. Offsets that do
// not fall on rune boundaries are ignored rather than splitting a character.
func commandLabelSpans(label string, ranges []textRange, color, matched style.Color) []ui.Span {
	spans := make([]ui.Span, 0, 2*len(ranges)+1)
	position := 0
	for _, r := range ranges {
		if r.Start < position || r.End > len(label) || r.Start >= r.End ||
			!utf8.RuneStart(label[r.Start]) || (r.End < len(label) && !utf8.RuneStart(label[r.End])) {
			continue
		}
		if r.Start > position {
			spans = append(spans, ui.Span{Text: label[position:r.Start], Style: style.Of(style.TextColor(color), style.FontWeight(600))})
		}
		spans = append(spans, ui.Span{Text: label[r.Start:r.End], Style: style.Of(style.TextColor(matched), style.FontWeight(800))})
		position = r.End
	}
	if position < len(label) {
		spans = append(spans, ui.Span{Text: label[position:], Style: style.Of(style.TextColor(color), style.FontWeight(600))})
	}
	return spans
}

func commandIconSVG(icon commandKind) *ui.SVG {
	switch icon {
	case commandIconNavigation:
		return openRepoIcon
	case commandIconFetch:
		return fetchIcon
	case commandIconPull:
		return pullIcon
	case commandIconPush:
		return pushIcon
	case commandIconRefresh:
		return refreshIcon
	case commandIconTerminal:
		return terminalIcon
	case commandIconLog:
		return logIcon
	case commandIconSettings:
		return settingsIcon
	case commandIconHelp:
		return keyboardIcon
	case commandIconCommit:
		return commitIcon
	case commandIconContinue:
		return continueIcon
	case commandIconActivity:
		return historyIcon
	case commandIconAgent:
		return appIcon
	case commandIconCustom:
		return commandIcon
	default:
		return commandIcon
	}
}

func (s *shell) commandPaletteView() {
	c := ui.Current()
	if !s.palette.open {
		return
	}
	if run := s.palette.shellRun; run.app != nil {
		// The output panel marks itself visible again below if it is drawn.
		run.app.paletteOutputVisible.Store(false)
	}
	theme := c.Theme()
	historyOpen := s.palette.history.open
	var candidates []commandCandidate
	if !historyOpen {
		s.ensureCommitSearch(s.activeApp())
		candidates = s.commandPaletteCandidates()
	}
	if len(candidates) == 0 {
		s.palette.selected = 0
	} else if s.palette.selected >= len(candidates) {
		s.palette.selected = len(candidates) - 1
	} else if s.palette.selected < 0 {
		s.palette.selected = 0
	}
	top := commandID("")
	if len(candidates) > 0 {
		top = candidates[0].ID
	}
	if top != s.palette.topID {
		s.palette.topID = top
		if s.palette.selected == 0 {
			// File and commit results come in after typing and can re-rank: the
			// best match stays in view without the list being scrolled by hand.
			s.palette.scroll.Y = 0
			s.palette.revealSelection = true
		}
	}
	mode, _ := commandQueryMode(s.palette.query)
	if s.palette.target != nil {
		mode = 'a'
	}
	// Escape steps back out of a commit's actions before it closes the palette.
	backOut := func() {
		if historyOpen {
			if s.palette.history.clear {
				s.palette.history.clear = false
			} else if s.palette.history.multi {
				s.palette.history.multi = false
				s.palette.history.selected = nil
			} else {
				s.togglePaletteHistory(false)
			}
			return
		}
		if s.palette.target != nil {
			s.closeCommitActions()
			return
		}
		s.closeCommandPalette(true)
	}
	commitSearchStatus := ""
	if search := s.palette.commitSearch; s.paletteCommitText() != "" {
		switch {
		case search.loading:
			commitSearchStatus = tr("Searching Git…")
		case search.err != "":
			commitSearchStatus = search.err
		}
	}
	jump := func(delta int) {
		if len(candidates) == 0 {
			return
		}
		s.palette.selected = min(max(s.palette.selected+delta, 0), len(candidates)-1)
		s.palette.actionIndex = 0
		s.palette.revealSelection = true
		s.palette.notice = ""
	}
	pinSelected := func() {
		if len(candidates) == 0 {
			return
		}
		s.togglePinnedCommand(candidates[s.palette.selected].ID)
	}
	move := func(delta int) {
		if mode == '!' && len(s.palette.shellHistory) > 0 {
			// Up and Down move between the rows. They walk the shell history
			// only while one of its lines is shown, or from the first row of
			// an empty line.
			_, typed := commandQueryMode(s.palette.query)
			if s.palette.historyPos >= 0 || (strings.TrimSpace(typed) == "" && delta < 0 && s.palette.selected == 0) {
				s.recallShellLine(-delta)
				return
			}
		}
		if len(candidates) == 0 {
			return
		}
		s.palette.actionIndex = 0
		s.palette.selected = (s.palette.selected + delta + len(candidates)) % len(candidates)
		s.palette.revealSelection = true
		s.palette.notice = ""
	}
	invokeSelected := func() {
		if len(candidates) == 0 || s.paletteShowsShellOutput() {
			return
		}
		s.invokeCommandAction(candidates[s.palette.selected].ID, s.palette.actionIndex)
	}
	cycleAction := func() {
		if len(candidates) == 0 {
			return
		}
		count := len(candidates[s.palette.selected].ActionLabels)
		if count > 0 {
			s.palette.actionIndex = (s.palette.actionIndex + 1) % (count + 1)
		}
	}
	ui.Overlay(func() {
		back := ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		back.Children(func() {
			panel := ui.Column().Style(style.Width(720), style.MaxWidth(style.Percent(94)), style.Height(570), style.MaxHeight(style.Percent(88)), style.Padding(18), style.Gap(12), style.Background(style.Palette.
				Background), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border), style.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Command Palette"))
			panel.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
					if historyOpen {
						iconButton("Back to Command Palette", "Back to Command Palette", backIcon, false, func() { s.togglePaletteHistory(false) })
					}
					ui.Icon(searchIcon).Style(style.FontSize(20), style.TextColor(style.Palette.Accent))
					ui.Column().Style(style.Gap(2), style.Grow(1), style.MinWidth(0)).Children(func() {
						title := paletteTitle(s.palette.query, s.palette.target != nil)
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if historyOpen {
							ui.Text(tr("Recent")).Style(style.FontSize(19), style.FontWeight(style.Bold))
							return
						}
						ui.Text(title).Style(style.FontSize(19), style.FontWeight(style.Bold))
						subtitle := tr("Search navigation and actions for the current workspace") + " · " + cmdShortcutChord() + "+Shift+P"
						if target := s.palette.target; target != nil {
							subtitle = trf("Actions for %s — %s", target.commit.ShortHash, target.commit.Subject)
						}
						ui.Text(subtitle).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true))
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if historyOpen {
						h := &s.palette.history
						// The badge names what the history is doing now, in the place the
						// workspace badge holds elsewhere, so a click on the switch is
						// answered where the eye already is.
						recording := !h.Paused
						status, tip := tr("Recording"), tr("New searches and commands are saved to Recent")
						if h.Paused {
							status, tip = tr("Not recording"), tr("New searches and commands are not saved to Recent")
						}
						ui.Badge(status).Tooltip(tip)
						// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep recording in a *ui.Signal and pass it
						// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
						recordedInput(ui.Switch(&recording)).Label(tr("Record history")).Tooltip(tip).Disabled(h.loadFailed).
							OnChange(func() {
								h.Paused = !recording
								h.err = safeError(h.save())
							})
						iconButton("Back to Command Palette", "Escape", closeIcon, false, func() { s.togglePaletteHistory(false) })
						return
					}
					compactTextButton(navButtonBase()).Style(style.Gap(5), style.Radius(theme.Radius), style.Background(style.Palette.
						Surface)).Label(tr("Recent")).
						OnClick(func() { s.togglePaletteHistory(true) }).
						Children(func() {
							ui.Icon(historyIcon).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
							ui.Text(tr("Recent")).Style(style.SingleLine(true))
						})
					iconButton("Close Command Palette", "Escape", closeIcon, false, func() { s.closeCommandPalette(true) })
				})
				if historyOpen {
					s.paletteHistoryView()
					return
				}
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep s.palette.query in a *ui.Signal and pass it
				// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
				search := recordedField(ui.TextInput(&s.palette.query)).Bind(&s.palette.search).
					Label(tr("Search commands")).Placeholder(searchPlaceholder(s.palette.target != nil)).Search().AutoFocus()
				// Text fields consume Enter for submission and may use Escape for
				// editing. Scoped command handling makes the palette contract
				// explicit instead of depending on leftover overlay keys.
				s.palette.search.OnShortcut(0, ui.KeyEscape, backOut)
				s.palette.search.OnShortcut(0, ui.KeyUp, func() { move(-1) })
				s.palette.search.OnShortcut(0, ui.KeyDown, func() { move(1) })
				s.palette.search.OnShortcut(0, ui.KeyPageUp, func() { jump(-8) })
				s.palette.search.OnShortcut(0, ui.KeyPageDown, func() { jump(8) })
				s.palette.search.OnShortcut(ui.Ctrl, ui.KeyB, pinSelected)
				s.palette.search.OnShortcut(0, ui.KeyTab, cycleAction)
				search.OnSubmit(invokeSelected)
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if search.Changed() {
					if entry, ok := s.palette.shellRun.entry(); ok && !entry.Running {
						// Typing again brings the result list back.
						s.palette.shellRun = paletteShellRun{}
					}
					s.palette.historyPos = -1
					s.palette.actionIndex = 0
					s.palette.selected = 0
					s.palette.scroll.Y = 0
					s.palette.revealSelection = true
					s.palette.notice = ""
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !s.paletteShowsShellOutput() {
					ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
						headerLabel := "Commands"
						if mode == 'a' {
							headerLabel = "Actions"
						}
						hintsShown := strings.TrimSpace(s.palette.query) == "" && mode != 'a'
						if hintsShown {
							paletteModeToggle(&s.palette.hintsOpen, tr(headerLabel))
						} else {
							ui.Text(tr(headerLabel)).Style(style.FontWeight(style.Bold), style.Grow(1))
						}
						if mode == '/' {
							// On: only the changed files. Off: any file, opened in the Editor.
							toggle := func() {
								s.palette.filesChangedOnly = !s.palette.filesChangedOnly
								s.palette.selected = 0
								s.palette.revealSelection = true
							}
							if s.palette.filesChangedOnly {
								flatToggleIconButton("Changed files only", "On: listing only the changed files. Turn off to search every file in the Editor.", switchIcon, 18, 3, true, toggle)
							} else {
								flatToggleIconButton("Changed files only", "Off: searching every file, which opens in the Editor. Turn on to list only the changed files.", switchIcon, 18, 3, false, toggle)
							}
						}
						if query := strings.TrimSpace(s.palette.query); query != "" {
							if label := commandModeLabel(mode); label != "" {
								ui.Text(tr(label)).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
							}
							ui.Badge(fmt.Sprintf("%d", len(candidates)))
						}
					})
					if strings.TrimSpace(s.palette.query) == "" && mode != 'a' && !s.paletteShowsShellOutput() {
						if s.palette.hintsOpen {
							paletteModeGrid()
						}
					}
					ui.Divider()
					ui.ScrollView().Style(style.Grow(1)).TrackScroll(&s.palette.scroll).Children(func() {
						if len(candidates) == 0 {
							ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(24)).Children(func() {
								ui.Icon(searchIcon).Style(style.FontSize(25), style.TextColor(style.Palette.TextMuted))
								ui.Text(tr("No commands match your search")).Style(style.FontWeight(style.Bold))
								ui.Text(tr("Try an English command name, a translated label, a keyword or a shortcut")).
									Style(style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center), style.MaxWidth(420))
							})
							return
						}
						ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Role(ui.RoleListBox).Label(tr("Available commands")).Children(func() {
							sectioned := mode == 0 && strings.TrimSpace(s.palette.query) == ""
							previousSection := ""
							for index, candidate := range candidates {
								index, candidate := index, candidate
								if section := commandPaletteSection(candidate); sectioned && section != "" && section != previousSection {
									previousSection = section
									// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
									c.Key("command-palette-section:" + section)
									sectionText := section
									if section == "Pinned" && currentLanguage != defaultLanguage {
										sectionText = "Pinned commands section"
									}
									ui.Text(tr(sectionText)).Style(style.FontWeight(style.Bold), style.FontSize(theme.FontSize-2), style.TextColor(style.Palette.TextMuted), style.Padding(6, 10, 0, 10))
								}
								c.Key("command-palette:" + string(candidate.ID))
								s.commandPaletteRow(candidate, index == s.palette.selected, s.palette.revealSelection, mode == 0 || mode == '>', func() {
									s.palette.selected = index
									s.invokeCommand(candidate.ID)
								})
							}
							s.palette.revealSelection = false
						})
					})

				}
				s.paletteShellOutput()
				ui.Divider()
				ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
					footerHint := tr("↑↓ Navigate · PgUp/PgDn Jump · Tab Actions · Enter Run · Ctrl+B Pin · Escape Close")
					if mode == 'a' {
						footerHint = tr("↑↓ Navigate · Enter Run · Escape Back")
					}
					ui.Text(footerHint).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.Grow(1))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if s.palette.notice != "" {
						ui.Text(s.palette.notice).Style(style.TextColor(style.Palette.Warning), style.FontSize(theme.FontSize-1), style.MaxWidth(360), style.SingleLine(true)).Tooltip(s.palette.notice)
					} else if commitSearchStatus != "" {
						ui.Text(commitSearchStatus).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true))
					} else {
						count := trf("%d results", len(candidates))
						if mode == 0 || mode == '>' {
							count = trf("%d commands", len(candidates))
						}
						ui.Text(count).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
					}
				})
			})
			if historyOpen {
				panel.OnPressOutside(func() {
					s.closeCommandPalette(true)
				})
				back.OverlayShortcut(0, ui.KeyEscape, func() {
					backOut()
				})
				return
			}
			back.OverlayShortcut(0, ui.KeyUp, func() {
				move(-1)
			})
			back.OverlayShortcut(0, ui.KeyDown, func() {
				move(1)
			})
			back.OverlayShortcut(0, ui.KeyPageUp, func() {
				jump(-8)
			})
			back.OverlayShortcut(0, ui.KeyPageDown, func() {
				jump(8)
			})
			back.OverlayShortcut(0, ui.KeyTab, func() {
				cycleAction()
			})
			back.OverlayShortcut(ui.Ctrl, ui.KeyB, func() {
				pinSelected()
			})
			back.OverlayShortcut(0, ui.KeyEnter, func() {
				invokeSelected()
			})
			panel.OnPressOutside(func() {
				s.closeCommandPalette(true)
			})
			back.OverlayShortcut(0, ui.KeyEscape, func() {
				backOut()
			})
		})
	})
}

func (s *shell) commandPaletteRow(candidate commandCandidate, selected, reveal, pinnable bool, invoke func()) {
	c := ui.Current()
	theme := c.Theme()
	label := candidate.Label
	if !candidate.Enabled && candidate.DisabledReason != "" {
		label += " — " + candidate.DisabledReason
	}
	row := navButtonBase().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(10), style.Padding(8, 10), style.Height(56), style.Radius(theme.Radius)).Role(ui.RoleOption).
		Label(label).Selected(selected)
	filePath := strings.HasPrefix(string(candidate.ID), "files/open/") ||
		strings.HasPrefix(string(candidate.ID), "files/select/")
	if candidate.Group == commandGroupCustom && candidate.Detail != "" {
		// The whole command, which the row may have cut short.
		richTooltip(row, richTip{Title: candidate.Label, Mono: []string{candidate.Detail}})
	} else if filePath && c.Preferences().ReduceMotion {
		row.Tooltip(candidate.Label)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if selected {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(style.Palette.Accent.Alpha(0.12)).Border(1, style.Palette.Accent.Alpha(0.55))
		if reveal {
			// TODO(mygo 1.0): ui.ScrollNearest is gone: leave ScrollIntoViewOptions' Align unset, which scrolls as little as shows the element
			row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: ui.ScrollNearest})
		}
	} else if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(style.Palette.SurfaceHover)
	}
	row.Children(func() {
		color := style.Palette.TextMuted
		if selected {
			color = style.Palette.Accent
		}
		glyph := candidate.Glyph
		if glyph == nil {
			glyph = commandIconSVG(candidate.Icon)
		}
		ui.Icon(glyph).Style(style.FontSize(16), style.TextColor(color))
		ui.Column().Style(style.Gap(2), style.Grow(1), style.MinWidth(0)).Children(func() {
			labelColor := style.Palette.Text
			if !candidate.Enabled {
				labelColor = style.Palette.TextMuted
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if filePath {
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				paletteFilePathLabel(row.Hovered() && !c.Preferences().ReduceMotion,
					commandLabelSpans(candidate.Label, candidate.MatchRanges, labelColor, style.Palette.Accent))
			} else if spans := commandLabelSpans(candidate.Label, candidate.MatchRanges, labelColor, style.Palette.Accent); len(candidate.MatchRanges) > 0 && len(spans) > 0 {
				ui.Spans(spans).Style(style.SingleLine(true))
			} else {
				ui.Text(candidate.Label).Style(style.FontWeight(style.Bold), style.SingleLine(true), style.TextColor(labelColor))
			}
			detail := candidate.Detail
			if !candidate.Enabled && candidate.DisabledReason != "" {
				detail = candidate.DisabledReason
			}
			if detail != "" || len(candidate.Badges) > 0 {
				ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(8)).Children(func() {
					if detail != "" {
						// The detail takes the room left of the badges, which keep
						// their own width and sit at the end of the line.
						text := ui.Text(detail).Style(style.FontSize(theme.FontSize-1), style.SingleLine(true), style.Width(0), style.Grow(1), style.MinWidth(0))
						if !candidate.Enabled {
							// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
							text.TextColor(style.Palette.Warning)
						} else {
							// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
							text.TextColor(style.Palette.TextMuted)
						}
					}
					for index, badge := range candidate.Badges {
						color := style.Palette.Accent
						if badge.Muted {
							color = style.Palette.TextMuted
						}
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						c.Key(fmt.Sprintf("palette-badge:%d", index))
						// TODO(mygo 1.0): .Background(color.Alpha(0.16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(badge.Text).Style(style.FontSize(theme.FontSize-2), style.TextColor(color), style.SingleLine(true), style.Padding(1, 8), style.Radius(999), style.Background(color.Alpha(0.16)), style.NoShrink(true))
					}
				})
			}
		})
		ui.Column().Style(style.Gap(2), style.NoShrink(true), style.Align(style.End)).Children(func() {
			hinted := selected && len(candidate.ActionLabels) > 0
			if hinted {
				hint := tr("Tab: more actions")
				if s.palette.actionIndex > 0 && s.palette.actionIndex <= len(candidate.ActionLabels) {
					hint = tr("Enter: ") + candidate.ActionLabels[s.palette.actionIndex-1]
				}
				ui.Text(hint).Style(style.FontSize(theme.FontSize-2), style.TextColor(style.Palette.Warning), style.SingleLine(true))
			}
			groupLabel := tr(candidate.Group.label())
			if s.palette.target != nil {
				groupLabel = ""
			}
			if candidate.Pinned {
				groupLabel = "★ " + groupLabel
			}
			// The pin and edit buttons share the line with the group name and show
			// only while the pointer is over the row; their room is kept so the
			// row never changes height.
			ui.Row().Style(style.Gap(2), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				hovered := row.Hovered()
				slot := func(show bool, button func()) {
					if show && hovered {
						button()
						return
					}
					if show {
						ui.Box().Style(style.Width(22), style.Height(22))
					}
				}
				slot(pinnable && s.palette.target == nil, func() {
					toggle := func() { s.togglePinnedCommand(candidate.ID) }
					if candidate.Pinned {
						flatToggleIconButton("Unpin command", "Remove this command from the pinned ones", pinIcon, 14, 4, true, toggle)
					} else {
						flatToggleIconButton("Pin command", "Keep this command at the top of the list", pinIcon, 14, 4, false, toggle)
					}
				})
				slot(candidate.CustomIndex > 0, func() {
					index := candidate.CustomIndex - 1
					a := s.activeApp()
					flatIconButton("Edit command", "Edit this command", editIcon, 14, 4, a == nil, func() {
						s.closeCommandPalette(false)
						a.openSettingsSection(settingsPageCommands)
						a.openCustomCommandForm(index)
					})
				})
				ui.Text(groupLabel).Style(style.FontSize(theme.FontSize-2), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			})
			// Every row has the same height, so the action hint takes the
			// chord's line while it shows.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if chord := s.paletteChord(candidate); chord != "" && !hinted {
				ui.Text(chord).Style(style.FontSize(theme.FontSize-2), style.TextColor(style.Palette.Accent), style.SingleLine(true))
			}
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if row.Clicked() && candidate.Enabled {
		invoke()
	}
}

func paletteFilePathLabel(hovered bool, spans []ui.Span) {
	c := ui.Current()
	viewport := ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Overflow(style.Clip))
	available := viewport.LayoutBounds().W
	viewport.Children(func() {
		label := ui.Spans(spans).Style(style.SingleLine(true), style.MinWidth(0))
		if hovered && available > 0 {
			// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
			width, _ := c.MeasureText(0, spans...)
			if distance := width - available; distance > 1 {
				const pixelsPerSecond = 55
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
				label.Width(width+1).Shrink(0).AnimatePose(style.Transform{X: -distance}, ui.Animation{
					Duration: time.Duration(float64(distance) / pixelsPerSecond * float64(time.Second)),
					Ease:     ui.Linear,
					Delay:    350 * time.Millisecond,
				})
				return
			}
		}
		label.AnimatePose(style.Transform{}, ui.Animation{Duration: time.Nanosecond})
	})
}

func commandModeLabel(mode byte) string {
	switch mode {
	case '>':
		return "Commands"
	case '@':
		return "Branches"
	case '#':
		return "Commits"
	case '/':
		return "Files"
	case '~':
		return "Recent repositories"
	case '^':
		return "File history"
	case '%':
		return "Pull requests"
	case 'a':
		return "Commit actions"
	case '!':
		return "Shell command"
	}
	return ""
}

// paletteShellOutput shows the ! command's progress and output under the
// list. The command keeps running if the palette is closed; Cancel stops it.
// paletteShowsShellOutput is true while a ! command's output is on screen.
func (s *shell) paletteShowsShellOutput() bool {
	run := s.palette.shellRun
	if !run.active() {
		return false
	}
	_, ok := run.entry()
	return ok
}

func (s *shell) paletteShellOutput() {
	c := ui.Current()
	run := s.palette.shellRun
	if !run.active() {
		return
	}
	entry, ok := run.entry()
	if !ok {
		return
	}
	run.app.paletteOutputVisible.Store(true)
	theme := c.Theme()
	ui.Divider()
	// The output takes the room the result list had: that list is out of the way
	// while a command's output is shown.
	ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case entry.Running:
				ui.Spinner().Style(style.TextColor(style.Palette.Warning)).Label(tr("Working"))
				ui.Text(tr("Running")).Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Warning))
			case run.cancelled:
				ui.Text(tr("Cancelled")).Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Warning))
			case entry.Failed:
				ui.Text(tr("Failed")).Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Danger))
			default:
				ui.Text(tr("Succeeded")).Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Success))
			}
			ui.Text(entry.Command).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			if entry.Running {
				flatIconButton("Cancel command", "Stop the running command", closeIcon, 15, 5, false, func() {
					s.palette.shellRun.cancelled = true
					run.app.cancelCustomCommand()
				})
			} else {
				flatIconButton("Copy output", "Copy everything the command printed", copyIcon, 15, 5, false, func() {
					c.WriteClipboard(entry.Output)
					run.app.notify("success", tr("Copied output"), shorten(entry.Command, 80))
				})
				if run.line != "" {
					flatIconButton("Run again", "Run this command line again", refreshIcon, 15, 5,
						run.app.customCommandRunning || run.app.actionBusy, func() {
							if id := run.app.startCustomCommand(run.line, commandTitle(run.line)); id != 0 {
								s.palette.shellRun = paletteShellRun{app: run.app, entryID: id, line: run.line}
							}
						})
					flatIconButton("Run in terminal", "Run this command line in the integrated terminal, where it can ask for input", terminalIcon, 15, 5, false, func() {
						line := run.line
						s.palette.shellRun = paletteShellRun{}
						s.closeCommandPalette(false)
						run.app.runLineInTerminal(line)
					})
					flatIconButton("Save as command", "Keep this command line in your custom commands", plusIcon, 15, 5, false, func() {
						line, app := run.line, run.app
						s.palette.shellRun = paletteShellRun{}
						s.closeCommandPalette(false)
						app.saveShellLineAsCustomCommand(line)
					})
				}
				flatIconButton("Dismiss", "Clear this output", closeIcon, 15, 5, false, func() {
					s.palette.shellRun = paletteShellRun{}
				})
			}
		})
		ui.ScrollView().Style(style.Grow(1)).Children(func() {
			output := strings.TrimRight(entry.Output, "\n")
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case output != "":
				ui.Text(output).Style(style.FontSize(theme.FontSize-1), style.TextColor(style.Palette.Text))
				if len(entry.Output) >= repository.CommandOutputLimit {
					ui.Text(tr("Output is cut off after 16 KB.")).Style(style.FontSize(theme.FontSize-2), style.TextColor(style.Palette.Warning))
				}
			case entry.Running:
				ui.Text(tr("Waiting for output… Output appears when the command finishes. You can close this window; the command keeps running until it ends or you cancel it.")).
					Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
			default:
				ui.Text(tr("The command printed nothing.")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
			}
		})
	})
}

// trimCommandUses keeps the usage table small: past 200 commands the least
// used half is forgotten.
func (s *shell) trimCommandUses() {
	if len(s.palette.uses) <= 200 {
		return
	}
	counts := make([]int, 0, len(s.palette.uses))
	for _, count := range s.palette.uses {
		counts = append(counts, count)
	}
	slices.Sort(counts)
	cutoff := counts[len(counts)/2]
	for id, count := range s.palette.uses {
		if count <= cutoff {
			delete(s.palette.uses, id)
		}
	}
}

// saveShellLineAsCustomCommand opens the custom command form for a ! command line, so
// it appears in the palette and the Commands settings from then on.
func (a *app) saveShellLineAsCustomCommand(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	// The command form opens, filled in, to confirm the name and the command;
	// an already saved line opens for editing instead of being added twice.
	existing := slices.IndexFunc(a.settings.CustomCommands, func(c customCommandSetting) bool { return c.Command == line })
	a.openSettingsSection(settingsPageCommands)
	a.openCustomCommandForm(existing)
	if existing < 0 {
		a.settingsUI.customCommandFormName = commandTitle(line)
		a.settingsUI.customCommandFormCommand = line
	}
}

func searchPlaceholder(actions bool) string {
	if actions {
		return tr("Filter the actions")
	}
	return tr("Search commands — paste a commit hash, or type > @ # / ^ % ~ !")
}

// paletteTitle names what the window does in the current mode, so a query that
// starts with a mode character is not still headed "Command Palette".
func paletteTitle(query string, actions bool) string {
	if actions {
		return tr("Command Palette")
	}
	switch mode, _ := commandQueryMode(query); mode {
	case '>':
		return tr("Run Command")
	case '@':
		return tr("Search Branches")
	case '#':
		return tr("Search Commits")
	case '/':
		return tr("Search files")
	case '~':
		return tr("Switch Repository")
	case '^':
		return tr("Search file history")
	case '%':
		return tr("Search pull requests")
	case '!':
		return tr("Run Shell Command")
	}
	return tr("Command Palette")
}

// paletteFilterTable lays a mode's filter words out for its tooltip: the word
// stands out from what it filters.
func paletteFilterTable(rows [][2]string) {
	ui.Column().Style(style.Gap(3)).Children(func() {
		for _, row := range rows {
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(row[0]).Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent), style.Width(138), style.SingleLine(true))
				ui.Text(tr(row[1])).Style(style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			})
		}
	})
}

// paletteRequestFilters is the filter words of the % mode.
func paletteRequestFilters() {
	ui.Text(tr("To search the host, pick “Search the host for …” and add filters as words:")).Style(style.FontWeight(style.Bold))
	paletteFilterTable([][2]string{
		{"@user  author:", "Author"}, {"assignee:", "Assignee"}, {"reviewer:", "Reviewer"},
		{"source:  target:", "Branches"}, {"label:", "Label"},
		{"after:  before:", "Dates, YYYY-MM-DD"}, {"draft:yes  draft:no", "Drafts"},
	})
	ui.Text(tr("Other words search titles and descriptions.")).Style(style.TextColor(style.Palette.TextMuted))
}

// paletteCommitFilters is the filter words of the # mode.
func paletteCommitFilters() {
	paletteFilterTable([][2]string{
		{"#author:", "Author"}, {"#branch:", "Branch"},
		{"#changed:", "Commits that added or removed this code"}, {"path:  branch:", "Narrow #changed:"},
	})
}

type paletteMode struct {
	prefix, label, description, example string
}

var paletteModes = []paletteMode{
	{">", "Commands", "Run a command by name, with nothing else mixed in.", ">fetch"},
	{"@", "Branches", "Find a local or remote branch. Enter checks it out.", "@main"},
	{"#", "Commits", "Search commits by message or hash, or add filters as words:", "#changed:parseDate"},
	{"/", "Files", "Find a file of the repository and open it in the Editor.", "/main.go"},
	{"^", "File history", "Find a file and open its history.", "^main.go"},
	{"~", "Recent repositories", "Switch to a repository you opened before.", "~lazygit"},
	{"!", "Shell command", "Run a shell command here. {{branch}}, {{commit}} and {{file}} stand for your selection.", "!git status"},
	{"%", "Pull requests", "Lists the requests already loaded on the Pull Request page.", "%@alice"},
}

// paletteModeToggle folds the mode characters (paletteModeGrid) that sit under
// the empty search box. Each
// has its own info badge whose tooltip says what it finds and shows a query to
// try, so the one-line hint is not all a user has to go by.
func paletteModeToggle(open *bool, title string) {
	c := ui.Current()
	theme := c.Theme()
	icon := chevronRightIcon
	if *open {
		icon = chevronDownIcon
	}
	// TODO(mygo 1.0): navButtonBase no longer takes a context: give the key to the element it makes with .Key
	toggle := navButtonBase().Style(style.Grow(1), style.Gap(4), style.Padding(2, 4), style.Radius(theme.Radius)).
		Label(tr("Search prefixes")).Tooltip(tr("Show or hide the characters that narrow the search")).Expanded(*open)
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := toggle.Clicked()
	toggle.Children(func() {
		ui.Icon(icon).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
		ui.Text(title).Style(style.FontWeight(style.Bold), style.Grow(1))
	})
	if clicked {
		*open = !*open
	}
}

func paletteModeGrid() {
	c := ui.Current()
	half := (len(paletteModes) + 1) / 2
	ui.Column().Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for start := 0; start < len(paletteModes); start += half {
			end := min(start+half, len(paletteModes))
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			c.Key("mode-row:" + paletteModes[start].prefix)
			ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				for _, mode := range paletteModes[start:end] {
					c.Key("mode:" + mode.prefix)
					paletteModeHint(mode)
				}
			})
		}
	})
}

func paletteModeHint(mode paletteMode) {
	c := ui.Current()
	theme := c.Theme()
	item := ui.Row().Style(style.Grow(1), style.Basis(0), style.Gap(5), style.Align(style.Center), style.Padding(2, 4), style.Radius(theme.Radius)).
		Description(tr(mode.description))
	item.Children(func() {
		ui.Text(mode.prefix).Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent))
		ui.Text(tr(mode.label)).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true))
	})
	{
		// TODO(mygo 1.0): ui.TooltipBase takes the tip's text in 1.0, which also names the anchor for assistive technology: ui.TooltipBase(anchor, text, fn)
		ui.TooltipBase(item, func(tip ui.Element) {
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			tip.Padding(9, 11).Radius(6).Background(style.Palette.Surface).Border(1, style.Palette.Border).MaxWidth(320).
				Shadow(0, 2, 8, 0, style.RGBA(0, 0, 0, 0.2)).Margin(0, 0, 6, 0).
				Children(func() {
					ui.Column().Style(style.Gap(6)).Children(func() {
						ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
							ui.Text(mode.prefix).Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent))
							ui.Text(tr(mode.label)).Style(style.FontWeight(style.Bold))
						})
						ui.Text(tr(mode.description)).Style(style.TextColor(style.Palette.TextMuted))
						switch mode.prefix {
						case "%":
							paletteRequestFilters()
						case "#":
							paletteCommitFilters()
						}
						ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
							ui.Text(tr("Try")).Style(style.TextColor(style.Palette.TextMuted))
							// TODO(mygo 1.0): .Background(style.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(mode.example).Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent), style.Padding(1, 6), style.Radius(4), style.Background(style.Palette.
								Accent.Alpha(0.1)))
						})
					})
				})
		})
	}
}

// paletteChord is the key shown beside a palette command: the one the user
// chose when the command has a customizable key, the catalog's otherwise.
func (s *shell) paletteChord(candidate commandCandidate) string {
	a := s.activeApp()
	if a == nil {
		return candidate.Chord
	}
	id := string(candidate.ID)
	switch candidate.ID {
	case commandOpenSettings:
		id = "global/settings"
	case commandOpenHelp:
		id = "global/shortcuts-all"
	case commandOpenRefresh:
		id = "global/refresh"
	case commandOpenFetch:
		id = "git/Changes/Fetch from the remotes"
	case commandOpenPull:
		id = "git/Everywhere/Pull from the upstream branch"
	case commandOpenPush:
		id = "git/Everywhere/Push to the remote"
	case commandCommitStaged:
		id = "git/Changes/Write a commit message"
	case commandOpenLog:
		id = "global/command-log"
	case "commands/run":
		id = "global/shell-prompt"
	case "changes/hunk-stage-stage-or-unstage":
		id = "diff/Stage or unstage the current diff hunk"
	case "changes/hunk-discard":
		id = "diff/Discard the current working-tree diff hunk after confirmation"
	case "changes/hunk-next":
		id = "diff/Go to the next diff hunk"
	case "changes/hunk-previous":
		id = "diff/Go to the previous diff hunk"
	}
	ref, ok := keyCommandRefByID(id)
	if !ok {
		return candidate.Chord
	}
	bound := a.keysOf(id)
	if len(bound) == 0 {
		return ""
	}
	if len(bound) == 1 && bound[0] == ref.def {
		return candidate.Chord
	}
	return boundKeyLabel(bound[0])
}

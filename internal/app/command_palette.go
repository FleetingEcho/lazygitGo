package app

import (
	"slices"
	"strings"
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
type commandPaletteState struct {
	history      paletteHistoryState
	open         bool
	query        string
	selected     int
	scroll       *ui.ScrollState
	search       ui.Element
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
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
}

func (s *shell) openCommandPaletteWithQuery(query string) {
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
}

func (s *shell) commandPaletteRow(candidate commandCandidate, selected, reveal, pinnable bool, invoke func()) {
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
}

func paletteFilePathLabel(hovered bool, spans []ui.Span) {
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
}

// paletteRequestFilters is the filter words of the % mode.
func paletteRequestFilters() {
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
}

// paletteCommitFilters is the filter words of the # mode.
func paletteCommitFilters() {
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
}

func paletteModeGrid() {
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
}

func paletteModeHint(mode paletteMode) {
	// uiport: stub. Original: git show 6290ff7:internal/app/command_palette.go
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

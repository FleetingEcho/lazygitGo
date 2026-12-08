package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type paletteHistoryEntry struct {
	ID        uint64                         `json:"id"`
	Kind      string                         `json:"kind"`
	Text      string                         `json:"text"`
	Query     string                         `json:"query,omitempty"`
	Action    int                            `json:"action,omitempty"`
	Commit    *repository.Commit             `json:"commit,omitempty"`
	Command   commandID                      `json:"command,omitempty"`
	CodeQuery *repository.HistoryChangeQuery `json:"codeQuery,omitempty"`
	Workspace string                         `json:"workspace,omitempty"`
	At        time.Time                      `json:"at,omitempty"`
}

const (
	paletteHistorySearch  = "search"
	paletteHistoryCode    = "code"
	paletteHistoryCommand = "command"
	paletteHistoryShell   = "shell"
)

// paletteHistoryLimits are the sizes the Recent list can be kept to. A store
// without a saved limit uses the default.
var paletteHistoryLimits = []int{100, 200, 500, 1000}

const paletteHistoryDefaultLimit = 500

type paletteHistoryStore struct {
	Paused bool `json:"paused"`
	// Limit is how many of the newest entries are kept; zero means the default.
	Limit   int                   `json:"limit,omitempty"`
	Entries []paletteHistoryEntry `json:"entries"`
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
type paletteHistoryState struct {
	paletteHistoryStore
	loaded     bool
	loadFailed bool
	rewrite    bool
	path       string
	nextID     uint64
	open       bool
	clear      bool
	filter     string
	err        string
	lastQuery  string
	multi      bool
	focusList  bool
	cursor     int
	selected   map[uint64]bool
	list       ui.ListState
}

func (s *shell) loadPaletteHistory(a *app) {
	if a == nil {
		return
	}
	h := &s.palette.history
	dir := a.dataDir()
	if h.loaded {
		return
	}
	h.loaded = true
	if dir != "" {
		h.path = filepath.Join(dir, "command-palette-history.json")
		data, err := os.ReadFile(h.path)
		if err == nil {
			err = h.decode(data)
			if err == nil {
				return
			}
		}
		if !errors.Is(err, os.ErrNotExist) {
			h.loadFailed = true
			h.err = safeError(err)
			return
		}
	}
	h.rewrite = true
	// Older profiles saved recent commands and shell lines without timestamps.
	// Import each list in its original order.
	for _, list := range [][]string{a.settings.ShellHistory, a.settings.RecentCommands} {
		h.nextID += uint64(len(list))
	}
	id := h.nextID
	for _, line := range a.settings.ShellHistory {
		h.Entries = append(h.Entries, paletteHistoryEntry{ID: id, Kind: paletteHistoryShell, Text: line})
		id--
	}
	for _, command := range a.settings.RecentCommands {
		text := command
		for _, spec := range staticCommandSpecs() {
			if spec.ID == commandID(command) {
				text = tr(spec.Label)
				break
			}
		}
		h.Entries = append(h.Entries, paletteHistoryEntry{ID: id, Kind: paletteHistoryCommand, Text: text, Command: commandID(command)})
		id--
	}
	slices.Reverse(h.Entries)
}

// The first JSON record is a snapshot. Subsequent records append one entry
// each so a long history does not have to be rewritten on every search.
func (h *paletteHistoryState) decode(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&h.paletteHistoryStore); err != nil {
		return err
	}
	for _, entry := range h.Entries {
		h.nextID = max(h.nextID, entry.ID)
	}
	for {
		var entry paletteHistoryEntry
		err := decoder.Decode(&entry)
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case errors.Is(err, io.ErrUnexpectedEOF):
			// A crash during an append can leave an incomplete last record.
			h.rewrite = true
			return nil
		case err != nil:
			return err
		}
		h.nextID = max(h.nextID, entry.ID)
		h.Entries = append(h.Entries, entry)
	}
}

func (h *paletteHistoryState) limit() int {
	if h.Limit <= 0 {
		return paletteHistoryDefaultLimit
	}
	return h.Limit
}

// trim drops the oldest entries beyond the limit and reports whether it did.
func (h *paletteHistoryState) trim() bool {
	if extra := len(h.Entries) - h.limit(); extra > 0 {
		h.Entries = slices.Clone(h.Entries[extra:])
		h.rewrite = true
		return true
	}
	return false
}

func (h *paletteHistoryState) save() error {
	if h.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(h.paletteHistoryStore)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(h.path), ".palette-history-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(append(data, '\n'))
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), h.path); err != nil {
		return err
	}
	h.rewrite = false
	return nil
}

func (h *paletteHistoryState) appendEntry(entry paletteHistoryEntry) error {
	if h.path == "" {
		return nil
	}
	if h.rewrite {
		return h.save()
	}
	file, err := os.OpenFile(h.path, os.O_WRONLY|os.O_APPEND, 0)
	if errors.Is(err, os.ErrNotExist) {
		return h.save()
	}
	if err != nil {
		h.rewrite = true
		return err
	}
	err = errors.Join(json.NewEncoder(file).Encode(entry), file.Close())
	h.rewrite = err != nil
	return err
}

func (s *shell) recordPaletteHistory(a *app, entry paletteHistoryEntry) {
	s.loadPaletteHistory(a)
	h := &s.palette.history
	if h.Paused || h.loadFailed || entry.Text == "" || a == nil {
		return
	}
	h.nextID++
	entry.ID, entry.At = h.nextID, time.Now()
	entry.Workspace = paletteHistoryWorkspace(a)
	h.Entries = append(h.Entries, entry)
	if h.trim() {
		h.err = safeError(h.save())
		s.syncPaletteHistoryRecents()
		return
	}
	h.err = safeError(h.appendEntry(entry))
}

func (s *shell) rememberPaletteQuery(a *app, query string) {
	query = strings.TrimSpace(query)
	mode, text := commandQueryMode(query)
	if mode == '!' || text == "" || query == s.palette.history.lastQuery {
		return
	}
	if code, ok := parseHistoryChangesPalette(text); mode == '#' && ok {
		// The submitted query is saved from the code-search panel.
		if code.Text != "" {
			s.palette.history.lastQuery = query
		}
		return
	}
	switch strings.ToLower(text) {
	case "by:", "author:", "branch:", "on:":
		return
	}
	s.palette.history.lastQuery = query
	s.recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistorySearch, Text: query})
}

// Rebuild the older suggestion and shell recall lists after edits so deleted
// entries do not survive there. Pins are user preferences and stay separate.
func (s *shell) syncPaletteHistoryRecents() {
	h := &s.palette.history
	var commands, shellLines []string
	uses := make(map[commandID]int)
	for _, entry := range h.Entries {
		if entry.Kind == paletteHistoryCommand && entry.Command != "" {
			uses[entry.Command]++
			commands = append(commands, string(entry.Command))
		} else if entry.Kind == paletteHistoryShell {
			shellLines = append(shellLines, entry.Text)
		}
	}
	s.palette.recent = s.palette.recent[:0]
	// Entries are appended chronologically. The imported legacy entries are
	// reversed once by the loader.
	slices.Reverse(commands)
	slices.Reverse(shellLines)
	for _, id := range normalizeCommandList(commands, 20) {
		s.palette.recent = append(s.palette.recent, commandID(id))
	}
	s.palette.shellHistory = normalizeCommandList(shellLines, 50)
	s.palette.uses = uses
	s.trimCommandUses()
}

func (s *shell) deletePaletteHistory(clearAll bool) {
	h := &s.palette.history
	if h.loadFailed {
		return
	}
	before := h.Entries
	if clearAll {
		h.Entries = nil
	} else {
		h.Entries = slices.DeleteFunc(slices.Clone(before), func(entry paletteHistoryEntry) bool { return h.selected[entry.ID] })
	}
	if err := h.save(); err != nil {
		h.Entries = before
		h.err = safeError(err)
		return
	}
	h.err, h.clear, h.multi, h.selected = "", false, false, nil
	s.syncPaletteHistoryRecents()
	s.savePaletteState()
}

func (s *shell) togglePaletteHistory(open bool) {
	h := &s.palette.history
	h.open, h.clear, h.multi, h.selected = open, false, false, nil
	if open {
		h.filter, h.cursor, h.focusList = "", 0, true
		h.list.ScrollTo(0, style.Start)
		s.rememberPaletteQuery(s.activeApp(), s.palette.query)
	} else {
		s.palette.revealSelection = true
	}
}

func (s *shell) paletteHistoryView() {
	c := ui.Current()
	h := &s.palette.history
	theme := c.Theme()
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep h.filter in a *ui.Signal and pass it
		recordedField(ui.TextInput(&h.filter)).Style(style.Grow(1), style.MinWidth(100)).Placeholder(tr("Find in history")).Label(tr("Find in history")).
			OnShortcut(0, ui.KeyDown, func() {
				h.focusList = true
				h.cursor = 0
			})
	})
	toolbar := ui.Row().Style(style.Align(style.Center), style.Gap(6))
	if h.multi {
		// The rows' checkboxes sit inside their buttons' padding; start this
		// one at the same edge so the column of boxes lines up.
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		toolbar.Padding(0, 0, 0, 10)
	}
	toolbar.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if h.multi {
			// In selection mode the sort and count give way to the one control
			// that matters first: choose every entry the search leaves showing.
			shown := h.visibleEntries()
			all := len(shown) > 0
			for _, entry := range shown {
				if !h.selected[entry.ID] {
					all = false
					break
				}
			}
			// The same checkbox the rows wear, so one box above the list
			// chooses every row the search leaves showing.
			checked := all
			label, tooltip := "Select all", "Select every entry shown"
			if all {
				label, tooltip = "Deselect all", "Clear the selection of the entries shown"
			}
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep checked in a *ui.Signal and pass it
			recordedInput(ui.Checkbox(&checked, "")).Label(tr(label)).Tooltip(tr(tooltip)).
				Disabled(len(shown) == 0 || h.loadFailed).OnClick(func() {
				if all {
					for _, entry := range shown {
						delete(h.selected, entry.ID)
					}
					return
				}
				if h.selected == nil {
					h.selected = make(map[uint64]bool, len(shown))
				}
				for _, entry := range shown {
					h.selected[entry.ID] = true
				}
			})
			ui.Text(trf("%d selected", len(h.selected))).Style(style.TextColor(style.Palette.TextMuted))
		} else {
			selectButton := compactIconButton(navButtonBase()).Label(tr("Select history entries")).Tooltip(tr("Select history entries")).
				Disabled(len(h.Entries) == 0 || h.clear).Style(style.Radius(theme.Radius), style.Background(style.Palette.Surface))
			selectButton.OnClick(func() {
				h.multi = true
				h.selected = nil
				h.focusList = true
			}).Children(func() { ui.Icon(selectCommitsIcon).Style(style.FontSize(14)) })
			ui.Text(tr("Newest first")).Style(style.TextColor(style.Palette.TextMuted))
			ui.Badge(trf("%d items", len(h.Entries))).Tooltip(tr("Entries saved in Recent"))
		}
		ui.Spacer().Style(style.Grow(1))
		if !h.multi {
			s.paletteHistoryLimitSelect()
		}
		if h.multi {
			iconButton("Delete selected", "Delete selected", trashIcon, len(h.selected) == 0 || h.loadFailed, func() {
				s.deletePaletteHistory(false)
			})
			iconButton("Exit selection mode", "Exit selection mode", closeIcon, false, func() {
				h.multi, h.selected, h.focusList = false, nil, true
			})
		}
		if !h.multi {
			iconButton("Clear history", "Clear history", clearHistoryIcon, len(h.Entries) == 0 || h.loadFailed || h.clear, func() {
				h.clear = true
			})
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if h.err != "" {
		ui.Text(h.err).Style(style.TextColor(style.Palette.Danger))
	}
	needle := strings.ToLower(strings.TrimSpace(h.filter))
	entries := h.Entries
	count := len(entries)
	entryAt := func(row int) paletteHistoryEntry { return entries[count-1-row] }
	if needle != "" {
		var indices []int
		for i := len(entries) - 1; i >= 0; i-- {
			entry := entries[i]
			if strings.Contains(strings.ToLower(paletteHistoryText(entry)+" "+entry.Text+" "+entry.Workspace), needle) {
				indices = append(indices, i)
			}
		}
		count = len(indices)
		entryAt = func(row int) paletteHistoryEntry { return entries[indices[row]] }
	}
	ui.Divider()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if count == 0 {
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Text(tr("No history entries")).Style(style.TextColor(style.Palette.TextMuted))
		})
	} else {
		h.list.Selected = &h.cursor
		h.list.RowHighlighted = func(int) bool { return false }
		h.cursor = min(max(h.cursor, 0), count-1)
		// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
		list := ui.List(&h.list, count).Style(style.Grow(1), style.Width(style.Fill)).Label(tr("Recent"))
		// TODO(mygo 1.0): ItemKey is gone: a collection's key is its second argument (ui.List(items, key, row))
		list.ItemKey(func(index int) any { return entryAt(index).ID })
		list.OnSubmit(func() {
			if !h.clear && h.cursor >= 0 && h.cursor < count {
				s.activatePaletteHistoryRow(entryAt(h.cursor))
			}
		})
		// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
		list.Rows(func(row ui.ListRow) { s.paletteHistoryRow(row, entryAt(row.Index)) })
		if h.focusList {
			h.list.Focus()
			h.focusList = false
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if h.clear {
		ui.Divider()
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
			ui.Text(tr("Clear all command palette history?")).Style(style.Grow(1))
			dialogSecondaryButton(tr("Cancel")).OnClick(func() { h.clear = false })
			iconTextButton("Confirm clear history", "Confirm clear history", trashIcon, true, func() { s.deletePaletteHistory(true) })
		})
	}
}

// paletteHistoryLimitSelect chooses how many of the newest entries Recent keeps.
// Choosing a smaller size removes the older entries at once.
func (s *shell) paletteHistoryLimitSelect() {
	h := &s.palette.history
	labels := make([]string, len(paletteHistoryLimits))
	current := ""
	for index, limit := range paletteHistoryLimits {
		labels[index] = strconv.Itoa(limit)
		if limit == h.limit() {
			current = labels[index]
		}
	}
	chosen := current
	// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
	recordedInput(ui.Select(&chosen, labels)).Label(tr("Entries to keep")).Tooltip(trf("Keep latest %d", h.limit())).
		Style(style.Width(76), style.Height(26)).Disabled(h.loadFailed)
	if chosen == current {
		return
	}
	for index, label := range labels {
		if label != chosen {
			continue
		}
		before, beforeLimit := h.Entries, h.Limit
		h.Limit = paletteHistoryLimits[index]
		h.trim()
		if err := h.save(); err != nil {
			h.Entries, h.Limit = before, beforeLimit
			h.err = safeError(err)
			return
		}
		h.err = ""
		s.syncPaletteHistoryRecents()
		s.savePaletteState()
		return
	}
}

func paletteHistoryText(entry paletteHistoryEntry) string {
	if path, ok := strings.CutPrefix(string(entry.Command), "files/open/"); ok {
		return trf("Open %s", filepath.Base(path))
	}
	if entry.Text == "history/search-typed-code-changes" {
		return tr(historyChangesLabel)
	}
	return entry.Text
}

func (s *shell) activatePaletteHistoryRow(entry paletteHistoryEntry) {
	h := &s.palette.history
	if h.multi {
		if h.selected == nil {
			h.selected = make(map[uint64]bool)
		}
		if h.selected[entry.ID] {
			delete(h.selected, entry.ID)
		} else {
			h.selected[entry.ID] = true
		}
		return
	}
	s.recallPaletteHistory(entry)
}

func (s *shell) paletteHistoryRow(row ui.ListRow, entry paletteHistoryEntry) {
	h, c := &s.palette.history, row.Context
	theme := c.Theme()
	text := paletteHistoryText(entry)
	// TODO(mygo 1.0): .Radius(theme.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	button := navButtonBase(c).Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10), style.Padding(7, 9), style.Height(54), style.Margin(0, 0, 4, 0), style.Radius(theme.Radius)).Label(text).Disabled(h.clear)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Index == h.cursor && row.ListFocused() {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(theme.Accent.Alpha(0.16)).Border(1, theme.Accent.Alpha(0.45))
	} else if button.Hovered() || h.selected[entry.ID] {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(theme.SurfaceHover)
	}
	button.OnClick(func() {
		h.list.Choose(row.Index)
		s.activatePaletteHistoryRow(entry)
	}).Children(func() {
		if h.multi {
			checked := h.selected[entry.ID]
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep checked in a *ui.Signal and pass it
			recordedInput(ui.Checkbox(c, &checked, "")).Label(tr("Select history entries") + " " + text).OnClick(func() {
				h.list.Choose(row.Index)
				s.activatePaletteHistoryRow(entry)
			})
		} else {
			glyph := searchIcon
			switch entry.Kind {
			case paletteHistoryShell:
				glyph = terminalIcon
			case paletteHistoryCommand:
				glyph = commandIcon
			}
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(c, glyph).Style(style.FontSize(15), style.TextColor(theme.TextMuted))
		}
		ui.Column(c).Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(c, text).Style(style.SingleLine(true)).Tooltip(text)
			detail := entry.Workspace
			if path, ok := strings.CutPrefix(string(entry.Command), "files/open/"); ok {
				detail = path
			}
			if detail != "" {
				// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(c, detail).Style(style.TextColor(theme.TextMuted), style.SingleLine(true)).Tooltip(detail)
			}
		})
		if !entry.At.IsZero() {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(c, relTime(entry.At.Unix())).Style(style.TextColor(theme.TextMuted), style.SingleLine(true))
		}
		if !h.multi {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(c, chevronRightIcon).Style(style.FontSize(13), style.TextColor(theme.TextMuted))
		}
	})
}

func paletteHistoryWorkspace(a *app) string {
	if a.location.IsRemote() {
		location := a.location
		if a.snapshot.Root != "" {
			location.Root = a.snapshot.Root
		}
		return location.String()
	}
	return a.snapshot.Root
}

func (s *shell) recallPaletteHistory(entry paletteHistoryEntry) {
	h := &s.palette.history
	a := s.activeApp()
	if a == nil {
		return
	}
	if entry.Workspace != "" && entry.Workspace != paletteHistoryWorkspace(a) {
		for index, tab := range s.tabs {
			if tab != nil && tab.app != nil && paletteHistoryWorkspace(tab.app) == entry.Workspace {
				s.activate(index)
				a = tab.app
				break
			}
		}
		if entry.Workspace != paletteHistoryWorkspace(a) {
			h.err = tr("Open the original workspace to run this again")
			return
		}
	}
	h.err = ""
	switch entry.Kind {
	case paletteHistoryCode:
		if entry.CodeQuery != nil && a.historyChangesAvailable() {
			s.closeCommandPalette(true)
			held := a.historyChangesHolds(*entry.CodeQuery)
			a.openHistoryChanges(entry.CodeQuery)
			if !held {
				a.startHistoryChanges()
			}
		} else {
			h.err = tr("Code change search requires the History view")
		}
	case paletteHistorySearch:
		s.palette.query, s.palette.selected, s.palette.target = entry.Text, 0, nil
		s.togglePaletteHistory(false)
	case paletteHistoryShell, paletteHistoryCommand:
		s.runPaletteHistoryCommand(a, entry)
	}
}

func (s *shell) runPaletteHistoryCommand(a *app, entry paletteHistoryEntry) {
	id, query := entry.Command, entry.Query
	if entry.Kind == paletteHistoryShell {
		query = "! " + entry.Text
		if id == "" {
			id = "commands/run-line"
		}
	}
	if id == "history/search-typed-code-changes" {
		id = "history/search-code-changes"
	}
	if path, ok := strings.CutPrefix(string(id), "files/open/"); ok {
		query = "/" + path
		s.palette.filesChangedOnly = false
	} else if strings.HasPrefix(string(id), "branches/checkout/") || strings.HasPrefix(string(id), "branches/remote/") {
		query = "@"
	}
	if hash, ok := strings.CutPrefix(string(id), "history/commit/"); ok {
		switch {
		case entry.Action == 2:
			a.notifyCopied(a.services, "commit hash", hash)
		case entry.Action == 0 && entry.Commit != nil:
			s.openCommitActions(a, *entry.Commit)
			s.togglePaletteHistory(false)
		default:
			s.closeCommandPalette(true)
			a.showCommitInHistory(hash)
		}
		return
	}
	oldQuery, oldTarget := s.palette.query, s.palette.target
	s.palette.query, s.palette.target = query, nil
	if entry.Commit != nil {
		s.palette.target = &paletteCommitTarget{app: a, commit: *entry.Commit}
	}
	s.palette.history.lastQuery = strings.TrimSpace(query)
	result := s.invokeCommandAction(id, entry.Action)
	if !result.Accepted() {
		s.palette.query, s.palette.target = oldQuery, oldTarget
		s.palette.history.err = tr(result.Reason)
		return
	}
	s.togglePaletteHistory(false)
}

// visibleEntries are the history entries the "Find in history" box leaves
// showing, newest first.
func (h *paletteHistoryState) visibleEntries() []paletteHistoryEntry {
	needle := strings.ToLower(strings.TrimSpace(h.filter))
	shown := make([]paletteHistoryEntry, 0, len(h.Entries))
	for i := len(h.Entries) - 1; i >= 0; i-- {
		entry := h.Entries[i]
		if needle == "" || strings.Contains(strings.ToLower(paletteHistoryText(entry)+" "+entry.Text+" "+entry.Workspace), needle) {
			shown = append(shown, entry)
		}
	}
	return shown
}

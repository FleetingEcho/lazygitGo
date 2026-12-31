package app

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The settings a coding agent may read and change. Only what is listed here is
// open to it: never what runs a program, holds something private, or says what
// agents themselves may do.

// agentSetting is one of them.
type agentSetting struct {
	key, field string
	// label is what Settings calls it.
	label string
	// off says that the field holds the opposite of what the key says.
	off bool
	// guards says that it protects the user, who is asked before it goes off.
	guards bool
	// choices are the words it takes, and least and most the numbers.
	choices     func(appSettings) []string
	least, most float64
	help        string
}

func agentWordsOf(words ...string) func(appSettings) []string {
	return func(appSettings) []string { return words }
}

var agentSettings = []agentSetting{
	{key: "theme", field: "Theme", label: "Theme", choices: func(settings appSettings) []string {
		names := slices.Clone(themeNames)
		for _, custom := range settings.CustomThemes {
			names = append(names, custom.Name)
		}
		return names
	}},
	{key: "language", field: "Language", label: "Language", choices: func(appSettings) []string {
		var codes []string
		for _, choice := range languageChoices {
			codes = append(codes, choice.Code)
		}
		return codes
	}},
	{key: "interface_font_size", field: "FontSize", label: "Interface font size", least: 9, most: 26},
	{key: "interface_spacing", field: "Spacing", label: "Interface spacing", least: 2, most: 10},
	{key: "corner_radius", field: "Radius", label: "Corner radius", least: 0, most: 20},
	{key: "list_row_height", field: "ListRowHeight", label: "List row height", least: minListRowHeight, most: maxListRowHeight},
	{key: "code_font_size", field: "BufferFontSize", label: "Buffer font size", least: 9, most: 26},
	{key: "code_line_spacing", field: "BufferLineHeight", label: "Buffer line spacing", least: 1, most: 2.5},
	{key: "diff_font_size", field: "DiffFontSize", label: "Diff font size", least: 9, most: 26},
	{key: "diff_line_spacing", field: "DiffLineHeight", label: "Diff line spacing", least: 1, most: 2.5},
	{key: "terminal_font_size", field: "TerminalFontSize", label: "Terminal font size", least: 6, most: 40},
	{key: "diff_side_by_side", field: "DiffSplit", label: "Show diffs side by side"},
	{key: "diff_wrap", field: "DiffWrap", label: "Wrap long diff lines"},
	{key: "diff_tabs", field: "HideDiffTabs", label: "Show tabs above diffs", off: true},
	{key: "diff_moved_lines", field: "ShowMovedLines", label: "Mark moved lines in diffs"},
	{key: "diff_fold_functions", field: "DiffFoldFunctions", label: "Fold diffs by function"},
	{key: "ignore_untracked_files", field: "IgnoreUntracked", label: "Ignore untracked files", help: "Untracked files are not read and not listed. Faster in a large repository."},
	{key: "fold_single_folders", field: "NoFoldSingleFolders", label: "Fold folders that hold only one folder", off: true},
	{key: "highlight_changed_files", field: "NoHighlightChanges", label: "Highlight changed files and folders", off: true},
	{key: "commit_type_tags", field: "HideCommitTypeTags", label: "Show commit types as tags", off: true},
	{key: "mark_unpushed_commits", field: "HideUnpushedMarks", label: "Mark commits not pushed yet", off: true},
	{key: "full_commit_dates", field: "CommitDatesExact", label: "Show full dates in commit lists"},
	{key: "commit_line_changes", field: "HideCommitLines", label: "Show line changes beside commits", off: true},
	{key: "commit_all_files", field: "HideCommitTree", label: "Show every file of a commit", off: true},
	{key: "graph_all_branches", field: "GraphCurrentBranch", label: "Open the Graph on every branch", off: true, help: "Off reads the current branch only, which is faster in a large repository."},
	{key: "background_fetch_minutes", field: "AutoFetchInterval", label: "Background fetch interval", least: 0, most: 24 * 60, help: "0 never fetches by itself."},
	{key: "fetch_prune", field: "FetchPrune", label: "Prune stale remote-tracking branches on fetch"},
	{key: "review_before_push", field: "SimplePushConfirm", label: "Review commits and files before pushing", off: true, guards: true, help: "The user is asked before it is turned off."},
	{key: "confirm_pull", field: "PullWithoutAsking", label: "Confirm before pulling", off: true, guards: true, help: "The user is asked before it is turned off."},
	{key: "restore_workspace", field: "RestoreWorkspace", label: "Resume my workspace"},
	{key: "words_on_sync_buttons", field: "SyncWords", label: "Show words on Fetch, Pull and Push"},
	{key: "start_page", field: "StartSection", label: "Start page", choices: func(appSettings) []string { return workspaceSectionIDs }},
	{key: "terminal_position", field: "TerminalDock", label: "Default terminal position", choices: agentWordsOf("bottom", "right", "left")},
	{key: "terminal_follows_theme", field: "TerminalFollowTheme", label: "Terminal follows the app theme"},
	{key: "terminal_copy_on_select", field: "TerminalCopyOnSelect", label: "Copy on select"},
	{key: "terminal_right_click_paste", field: "TerminalRightClickPaste", label: "Copy or paste with a right click"},
	{key: "terminal_fade_splits", field: "TerminalFadeSplits", label: "Fade the splits you are not in"},
	{key: "system_notifications", field: "DesktopNotificationsOff", label: "Show system notifications", off: true},
	{key: "notify_long_action", field: "NotifyOperationsOff", label: "When a long action finishes", off: true},
	{key: "notify_agent_waiting", field: "NotifyAgentWaitingOff", label: "When an agent needs you", off: true},
	{key: "notify_agent_done", field: "NotifyAgentDoneOff", label: "When an agent is done", off: true},
	{key: "notify_long_command", field: "NotifyTerminalCommandsOff", label: "When a long command finishes", off: true},
	{key: "agent_sounds", field: "AgentSoundsOff", label: "Play sounds", off: true},
	{key: "keep_awake", field: "KeepAwakeOff", label: "Keep the computer awake during long work", off: true},
	{key: "editor_word_wrap", field: "EditorWordWrap", label: "Wrap long lines"},
	{key: "editor_line_numbers", field: "EditorLineNumbers", label: "Line numbers", choices: agentWordsOf("on", "relative", "off")},
	{key: "editor_whitespace", field: "EditorWhitespace", label: "Whitespace", choices: agentWordsOf("selection", "none", "all", "trailing", "boundary")},
	{key: "editor_line_endings", field: "ShowLineEndings", label: "Show the line ending in the Editor"},
	{key: "editor_auto_close", field: "EditorAutoClose", label: "Auto-close brackets and quotes"},
	{key: "editor_inlay_hints", field: "EditorInlayHints", label: "Inlay hints"},
	{key: "editor_semantic_highlighting", field: "EditorSemanticHighlighting", label: "Semantic highlighting"},
	{key: "editor_minimap", field: "EditorMinimap", label: "Minimap"},
	{key: "editor_sticky_scroll", field: "EditorStickyScroll", label: "Sticky symbol header"},
	{key: "editor_error_lens", field: "EditorErrorLens", label: "Error Lens"},
	{key: "markdown_spelling", field: "MarkdownSpelling", label: "Check spelling in Markdown"},
}

func (one agentSetting) value(settings appSettings) any {
	held := reflect.ValueOf(settings).FieldByName(one.field)
	if held.Kind() == reflect.Bool {
		return held.Bool() != one.off
	}
	return held.Interface()
}

// put reads value into settings, or says what it has to be.
func (one agentSetting) put(settings *appSettings, value json.RawMessage) error {
	held := reflect.ValueOf(settings).Elem().FieldByName(one.field)
	wrong := func(want string) error {
		return agentFail("invalid_params", "%s must be %s", one.key, want)
	}
	switch held.Kind() {
	case reflect.Bool:
		var on bool
		if json.Unmarshal(value, &on) != nil {
			return wrong("true or false")
		}
		held.SetBool(on != one.off)
	case reflect.String:
		var word string
		choices := one.choices(*settings)
		if json.Unmarshal(value, &word) != nil || !slices.Contains(choices, word) {
			return wrong("one of " + strings.Join(choices, ", "))
		}
		held.SetString(word)
	default:
		var number float64
		whole := held.CanInt()
		if json.Unmarshal(value, &number) != nil || number < one.least || number > one.most || whole && number != math.Trunc(number) {
			return wrong(fmt.Sprintf("a number from %g to %g", one.least, one.most))
		}
		if whole {
			held.SetInt(int64(number))
		} else {
			held.SetFloat(number)
		}
	}
	return nil
}

type listedSetting struct {
	Key     string   `json:"key"`
	Value   any      `json:"value"`
	Label   string   `json:"label"`
	Choices []string `json:"choices,omitempty"`
	Range   string   `json:"range,omitempty"`
	Help    string   `json:"help,omitempty"`
}

// settingsApp is the page in front, whose settings are the window's.
func (c *agentCall) settingsApp() (*app, error) {
	if a := c.shell.activeApp(); a != nil {
		return a, nil
	}
	return nil, agentFail("busy", "lazygitGo has no page open")
}

func listSettingsAction(c *agentCall) (any, error) {
	var args struct{ Search string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	words := strings.Fields(strings.ToLower(args.Search))
	result := struct {
		Settings []listedSetting `json:"settings"`
		Journal  string          `json:"safety_journal"`
		Note     string          `json:"note,omitempty"`
	}{Settings: []listedSetting{}}
	return &result, c.onMain(func() error {
		settings := *c.shell.currentSettings()
		result.Journal = safetyLevelName(settings.safetyLevel())
		for _, one := range agentSettings {
			about := strings.ToLower(one.key + " " + one.label + " " + one.help + " " + settingsSearchKeywords[one.label])
			if slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(about, word) }) {
				continue
			}
			told := listedSetting{Key: one.key, Value: one.value(settings), Label: one.label, Help: one.help}
			if one.choices != nil {
				told.Choices = one.choices(settings)
			} else if one.most > 0 {
				told.Range = fmt.Sprintf("%g to %g", one.least, one.most)
			}
			result.Settings = append(result.Settings, told)
		}
		if len(result.Settings) == 0 {
			result.Note = "No setting that you may change matches. Others are for the user: open them with show_page."
		}
		return nil
	})
}

// agentApplies puts changed settings in force as the Settings page does, and
// offers the user the way back.
func (a *app) agentApplies(what string, change, undo func(*appSettings)) {
	apply := func(fn func(*appSettings)) {
		fn(&a.settings)
		a.applySettingsChange()
		a.settingsChanged()
	}
	apply(change)
	id := "agent-setting:" + what
	a.notifyToast(appToast{id: id, kind: "info", title: tr("A coding agent changed a setting"), description: what,
		action: "Undo", onAction: func() { apply(undo) }, timeout: 20 * time.Second, keepTimeout: true})
}

func setSettingAction(c *agentCall) (any, error) {
	var args struct {
		Key   string
		Value json.RawMessage
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	at := slices.IndexFunc(agentSettings, func(one agentSetting) bool { return one.key == args.Key })
	if at < 0 {
		return nil, agentFail("invalid_params", "there is no setting %q that you may change; list_settings gives those there are", shorten(args.Key, 80))
	}
	one := agentSettings[at]
	var result struct {
		Key    string `json:"key"`
		Before any    `json:"before"`
		Value  any    `json:"value"`
	}
	field := func(settings *appSettings) reflect.Value {
		return reflect.ValueOf(settings).Elem().FieldByName(one.field)
	}
	var next appSettings
	confirm := false
	err := c.onMain(func() error {
		a, err := c.settingsApp()
		if err != nil {
			return err
		}
		next = a.settings
		if err := one.put(&next, args.Value); err != nil {
			return err
		}
		result.Key, result.Before, result.Value = one.key, one.value(a.settings), one.value(next)
		if result.Before == result.Value {
			return nil
		}
		if confirm = one.guards && result.Value == false; confirm {
			return nil
		}
		old := a.settings
		a.agentApplies(trf("%s: %s", tr(one.label), agentSettingText(result.Value)),
			func(settings *appSettings) { field(settings).Set(field(&next)) },
			func(settings *appSettings) { field(settings).Set(field(&old)) })
		return nil
	})
	if err != nil || !confirm {
		return &result, err
	}
	err = c.confirm("Settings", confirmRequest{title: "Turn this safeguard off?", message: one.label,
		detail: "A coding agent asks for this. You can turn it on again in Settings.", confirmLabel: "Turn off", cautious: true},
		func(a *app) {
			field(&a.settings).Set(field(&next))
			a.applySettingsChange()
			a.settingsChanged()
		})
	return &result, err
}

func agentSettingText(value any) string {
	if on, ok := value.(bool); ok {
		if on {
			return tr("On")
		}
		return tr("Off")
	}
	return fmt.Sprint(value)
}

func safetyLevelName(level repository.SafetyLevel) string {
	switch level {
	case repository.SafetyOff:
		return "off"
	case repository.SafetyFull:
		return "full"
	}
	return "essential"
}

// ask opens a question over the page in front once the user is free for it, and
// waits until it is gone.
func (c *agentCall) ask(name, note, hint string, open func(*app) error, gone func() bool) error {
	var active *tab
	if err := c.onMain(func() error { active = c.shell.activeTab(); _, err := c.settingsApp(); return err }); err != nil {
		return err
	}
	err := c.whenFree(active, agentPage{name: name, note: note}, func() error {
		a, err := c.settingsApp()
		if err == nil && a.dialogOpen(true, false) {
			err = agentFail("busy", "a dialog is open in lazygitGo; nothing was shown")
		}
		if err == nil {
			err = open(a)
		}
		c.shell.invalidate()
		return err
	})
	if err != nil {
		return err
	}
	c.waiting(hint, nil)
	return c.until(func() (bool, error) { return gone(), nil })
}

// waiting tells the caller what the user has to do now.
func (c *agentCall) waiting(hint string, result any) {
	desk := &c.shell.agents
	desk.mu.Lock()
	c.task.hint = hint
	desk.mu.Unlock()
	desk.set(c.task, agentAsking, result, nil)
}

func setSafetyJournalAction(c *agentCall) (any, error) {
	var args struct{ Level string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	levels := map[string]repository.SafetyLevel{"off": repository.SafetyOff, "essential": repository.SafetyEssential, "full": repository.SafetyFull}
	level, ok := levels[args.Level]
	if !ok {
		return nil, agentFail("invalid_params", "level must be off, essential or full")
	}
	var result struct {
		Before string `json:"before"`
		Level  string `json:"level"`
	}
	var asked *app
	err := c.onMain(func() error {
		result.Before = safetyLevelName(c.shell.currentSettings().safetyLevel())
		return nil
	})
	if result.Level = result.Before; err != nil || result.Before == args.Level {
		return result, err
	}
	defer c.shell.postMain(func() {
		if asked != nil && c.ctx.Err() != nil {
			asked.showSafetyJournalWarning = false
			c.shell.invalidate()
		}
	})
	err = c.ask("Safety journal", "", "The user is asked in lazygitGo to confirm the new level. It is not in force yet.",
		func(a *app) error { asked = a; a.setSafetyJournal(level); return nil },
		func() bool { return !asked.showSafetyJournalWarning })
	if err != nil {
		return nil, err
	}
	err = c.onMain(func() error {
		if result.Level = safetyLevelName(asked.settings.safetyLevel()); result.Level != args.Level {
			return agentFail("denied", "the user kept the level at %s", result.Level)
		}
		return nil
	})
	return result, err
}

// findHook is the hook a caller names by its ID or name.
func findHook(list []hooks.Hook, name string) (hooks.Hook, error) {
	var found []hooks.Hook
	for _, h := range list {
		if h.ID == name {
			return h, nil
		}
		if strings.EqualFold(h.Name, name) {
			found = append(found, h)
		}
	}
	switch len(found) {
	case 0:
		return hooks.Hook{}, agentFail("target_not_found", "there is no hook %q; list_hooks gives those there are", shorten(name, 100))
	case 1:
		return found[0], nil
	}
	return hooks.Hook{}, agentFail("ambiguous", "several hooks are named %q; give the id", shorten(name, 100))
}

func setHookEnabledAction(c *agentCall) (any, error) {
	var args struct {
		Hook    string
		Enabled *bool
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	if args.Enabled == nil || args.Hook == "" {
		return nil, agentFail("invalid_params", "hook and enabled are required")
	}
	var h hooks.Hook
	type outcome struct {
		Hook    string `json:"hook"`
		Name    string `json:"name"`
		Enabled bool   `json:"enabled"`
		Note    string `json:"note,omitempty"`
	}
	var result outcome
	done := false
	err := c.onMain(func() error {
		a, err := c.settingsApp()
		if err == nil {
			h, err = findHook(a.hookList(), args.Hook)
		}
		if err != nil {
			return err
		}
		if result = (outcome{Hook: h.ID, Name: h.Name, Enabled: *args.Enabled}); a.settings.HooksOff {
			result.Note = "Hooks as a whole are turned off, so none runs."
		}
		switch {
		case h.Enabled == *args.Enabled:
			done = true
		case *args.Enabled:
			done = true
			a.setHookEnabled(h.ID, true)
			a.notifyToast(appToast{id: "agent-hook:" + h.ID, kind: "info", title: tr("A coding agent turned a hook on"), description: h.Name,
				action: "Undo", onAction: func() { a.setHookEnabled(h.ID, false) }, timeout: 20 * time.Second, keepTimeout: true})
		}
		return nil
	})
	if err != nil || done {
		return result, err
	}
	err = c.confirm("Turn a hook off", confirmRequest{title: "Turn this hook off?", message: h.Name,
		detail: "A coding agent asks for this. What the hook checks is not checked any more.", confirmLabel: "Turn off", cautious: true},
		func(a *app) { a.setHookEnabled(h.ID, false) })
	return result, err
}

// confirm asks the user, and does it on their yes.
func (c *agentCall) confirm(name string, request confirmRequest, do func(*app)) error {
	var asked *app
	yes := false
	request.run = func() { yes = true; do(asked) }
	defer c.shell.postMain(func() {
		if asked != nil && !yes && c.ctx.Err() != nil && asked.confirm != nil && asked.confirm.title == tr(request.title) {
			asked.confirm = nil
			c.shell.invalidate()
		}
	})
	err := c.ask(name, "", "The user is asked in lazygitGo to confirm this. Nothing has changed yet.",
		func(a *app) error { asked = a; a.askConfirm(request); return nil },
		func() bool { return yes || asked.confirm == nil })
	if err != nil {
		return err
	}
	return c.onMain(func() error {
		if !yes {
			return agentFail("denied", "the user did not agree; nothing changed")
		}
		return nil
	})
}

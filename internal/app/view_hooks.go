package app

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
)

// hookFormState is the Hooks page's add and edit form, and the other panels
// it opens above the list.
type hookFormState struct {
	open, gallery, importing, confirmReset, test bool
	// jsonMode shows the hook as JSON in place of the fields; jsonText is that
	// text, and enabled is whether the hook is on.
	jsonMode, enabled bool
	jsonText          string
	// edit is the index of the hook being edited, -1 for a new one.
	edit     int
	kind     hooks.Kind
	name     string
	severity hooks.Severity
	branches string
	remotes  string

	allow, patterns, words, regex, maxSubject, max string
	foreignOnly, forceOnly                         bool
	command, timeout                               string

	importText string
	err        string
}

func hookKindName(kind hooks.Kind) string {
	switch kind {
	case hooks.KindAuthors:
		return tr("Authors")
	case hooks.KindIdentity:
		return tr("Identity")
	case hooks.KindProtected:
		return tr("Protected branch")
	case hooks.KindWIP:
		return tr("Unfinished work")
	case hooks.KindMessage:
		return tr("Message format")
	case hooks.KindCount:
		return tr("Push size")
	case hooks.KindBehind:
		return tr("Out of date")
	case hooks.KindSecrets:
		return tr("Secrets")
	case hooks.KindCommand:
		return tr("Command")
	}
	return string(kind)
}

func hookKindHint(kind hooks.Kind) string {
	switch kind {
	case hooks.KindAuthors:
		return tr("Lists who wrote and who co-wrote the commits about to be pushed.")
	case hooks.KindIdentity:
		return tr("Flags commits written or committed under another email than yours.")
	case hooks.KindProtected:
		return tr("Stops pushes to branches such as main or release/*.")
	case hooks.KindWIP:
		return tr("Catches WIP, fixup! and squash! commits before they go out.")
	case hooks.KindMessage:
		return tr("Checks commit subjects against a format, such as Conventional Commits.")
	case hooks.KindCount:
		return tr("Warns when a push carries many more commits than usual.")
	case hooks.KindBehind:
		return tr("Warns when the remote branch has commits this branch does not.")
	case hooks.KindSecrets:
		return tr("Looks for keys and tokens in the lines the push adds.")
	case hooks.KindCommand:
		return tr("Runs your own command. A failing exit warns or blocks.")
	}
	return ""
}

func hookSeverityName(severity hooks.Severity) string {
	switch severity {
	case hooks.Info:
		return tr("Notify")
	case hooks.Block:
		return tr("Block")
	}
	return tr("Ask first")
}

func hookSeverityHint(severity hooks.Severity) string {
	switch severity {
	case hooks.Info:
		return tr("Show what was found and push without asking.")
	case hooks.Block:
		return tr("Stop the push until the hook is turned off or the cause is gone.")
	}
	return tr("Hold the push and ask before it goes on.")
}

func hookOutcomeName(outcome string) string {
	switch outcome {
	case "Passed":
		return tr("Passed")
	case "Noted":
		return tr("Noted")
	case "Asked":
		return tr("Asked")
	case "Blocked":
		return tr("Blocked")
	case "Could not run":
		return tr("Could not run")
	case "Pushed after asking":
		return tr("Pushed after asking")
	}
	return outcome
}

// editableHooks is a copy of the hooks to change, the defaults made the user's
// own at the first change.
func (a *app) editableHooks() []hooks.Hook {
	list := slices.Clone(a.hookList())
	if list == nil {
		list = []hooks.Hook{}
	}
	return list
}

// setHooks keeps a changed list.
func (a *app) setHooks(list []hooks.Hook) {
	a.settings.Hooks = hooks.Normalize(list)
	a.settingsChanged()
}

func (a *app) setHookEnabled(id string, on bool) {
	list := a.editableHooks()
	for i := range list {
		if list[i].ID == id && list[i].Enabled != on {
			list[i].Enabled = on
			a.setHooks(list)
			return
		}
	}
}

func (a *app) removeHook(id string) {
	list := slices.DeleteFunc(a.editableHooks(), func(h hooks.Hook) bool { return h.ID == id })
	a.closeHookForm()
	a.setHooks(list)
}

func (a *app) closeHookForm() {
	a.settingsUI.hookForm = hookFormState{edit: -1}
}

// openHookForm starts the form on the hook at index, or on a new hook of kind.
func (a *app) openHookForm(index int, kind hooks.Kind) {
	h := hooks.Template(kind)
	list := a.hookList()
	edit := -1
	if index >= 0 && index < len(list) {
		h, edit = list[index], index
	}
	a.settingsUI.hookForm = hookFormFrom(h, edit)
}

// hookFormFrom is the form holding hook h, which is the one at edit in the list
// or, with -1, a new one.
func hookFormFrom(h hooks.Hook, edit int) hookFormState {
	form := hookFormState{open: true, edit: edit, enabled: h.Enabled}
	form.kind, form.name, form.severity = h.Kind, h.Name, h.Severity
	form.branches, form.remotes = strings.Join(h.Branches, ", "), strings.Join(h.Remotes, ", ")
	form.allow, form.patterns, form.words = h.Params[hooks.ParamAllow], h.Params[hooks.ParamPatterns], h.Params[hooks.ParamWords]
	form.regex, form.maxSubject, form.max = h.Params[hooks.ParamRegex], h.Params[hooks.ParamMaxSubject], h.Params[hooks.ParamMax]
	form.foreignOnly = strings.EqualFold(h.Params[hooks.ParamForeignOnly], "true")
	form.forceOnly = strings.EqualFold(h.Params[hooks.ParamForceOnly], "true")
	form.command = h.Command
	if h.Kind == hooks.KindCommand {
		form.timeout = strconv.Itoa(h.Timeout)
	}
	return form
}

// hookFromForm is the hook the form describes, and the list it joins. A form
// that does not hold a valid hook says why and gives none.
func (a *app) hookFromForm() (hooks.Hook, []hooks.Hook, bool) {
	form := &a.settingsUI.hookForm
	list := a.editableHooks()
	h := hooks.Template(form.kind)
	h.Name = strings.TrimSpace(form.name)
	if h.Name == "" {
		h.Name = hooks.Template(form.kind).Name
	}
	h.Name = hooks.UniqueName(list, h.Name, form.edit)
	h.Severity = form.severity
	h.Branches, h.Remotes = hooks.List(form.branches), hooks.List(form.remotes)
	params := map[string]string{}
	set := func(key, value string) {
		if value = strings.TrimSpace(value); value != "" {
			params[key] = value
		}
	}
	switch form.kind {
	case hooks.KindAuthors:
		params[hooks.ParamForeignOnly] = strconv.FormatBool(form.foreignOnly)
	case hooks.KindIdentity:
		set(hooks.ParamAllow, form.allow)
	case hooks.KindProtected:
		set(hooks.ParamPatterns, form.patterns)
		params[hooks.ParamForceOnly] = strconv.FormatBool(form.forceOnly)
	case hooks.KindWIP:
		set(hooks.ParamWords, form.words)
	case hooks.KindMessage:
		if pattern := strings.TrimSpace(form.regex); pattern != "" {
			if _, err := regexp.Compile(pattern); err != nil {
				form.err = trf("That pattern is not valid: %s", err.Error())
				return h, list, false
			}
		}
		set(hooks.ParamRegex, form.regex)
		if n, err := strconv.Atoi(strings.TrimSpace(form.maxSubject)); strings.TrimSpace(form.maxSubject) != "" && (err != nil || n < 0) {
			form.err = tr("The longest subject must be a number, or 0 for no limit.")
			return h, list, false
		}
		set(hooks.ParamMaxSubject, form.maxSubject)
	case hooks.KindCount:
		if n, err := strconv.Atoi(strings.TrimSpace(form.max)); err != nil || n < 1 {
			form.err = tr("Enter how many commits a push may carry, at least 1.")
			return h, list, false
		}
		set(hooks.ParamMax, form.max)
	case hooks.KindCommand:
		h.Command = strings.TrimSpace(form.command)
		if h.Command == "" {
			form.err = tr("Enter the command to run.")
			return h, list, false
		}
		n, err := strconv.Atoi(strings.TrimSpace(form.timeout))
		if err != nil || n < 1 || n > hooks.MaxCommandTime {
			form.err = trf("Enter the seconds the command may take, from 1 to %d.", hooks.MaxCommandTime)
			return h, list, false
		}
		h.Timeout = n
	}
	if len(params) > 0 {
		h.Params = params
	} else {
		h.Params = nil
	}
	h.Enabled = form.enabled
	form.err = ""
	return h, list, true
}

func (a *app) submitHookForm() {
	form := &a.settingsUI.hookForm
	h, list, ok := a.hookFromForm()
	if !ok {
		return
	}
	if form.edit >= 0 && form.edit < len(list) {
		h.ID = list[form.edit].ID
		list[form.edit] = h
	} else {
		taken := map[string]bool{}
		for _, other := range list {
			taken[other.ID] = true
		}
		h.ID = hooks.NewID(taken)
		list = append(list, h)
	}
	a.closeHookForm()
	a.setHooks(list)
}

// importHooks adds the hooks of pasted JSON: a list, or an object holding one.
func (a *app) importHooks() {
	form := &a.settingsUI.hookForm
	text := strings.TrimSpace(form.importText)
	var incoming []hooks.Hook
	if err := json.Unmarshal([]byte(text), &incoming); err != nil {
		var wrapped struct{ Hooks []hooks.Hook }
		if err2 := json.Unmarshal([]byte(text), &wrapped); err2 != nil || wrapped.Hooks == nil {
			form.err = tr("That is not a list of hooks in JSON.")
			return
		}
		incoming = wrapped.Hooks
	}
	for i := range incoming {
		incoming[i].ID = ""
	}
	incoming = hooks.Normalize(incoming)
	if len(incoming) == 0 {
		form.err = tr("No hook was found in that text.")
		return
	}
	list := a.editableHooks()
	for _, h := range incoming {
		h.Name = hooks.UniqueName(list, h.Name, -1)
		taken := map[string]bool{}
		for _, other := range list {
			taken[other.ID] = true
		}
		h.ID = hooks.NewID(taken)
		list = append(list, h)
	}
	a.closeHookForm()
	a.setHooks(list)
	a.notify("success", "Hooks imported", trf("Added %d hooks.", len(incoming)))
}

func (a *app) copyHooks() {
	data, err := json.MarshalIndent(a.hookList(), "", "  ")
	if err != nil {
		a.notifyError(err)
		return
	}
	currentServices().WriteClipboard(string(data) + "\n")
	a.notify("success", "Hooks copied", tr("The hooks are on the clipboard as JSON."))
}

func (a *app) hooksSettings() {
	muted := s.TextColor(s.Palette.TextMuted)
	settingsSection(func() {
		settingsGroup(hookIcon, "Hooks", "Checks the app runs before it pushes, with or without the push review", func() {
			iconButton("Add hook", "Choose a check to add", plusIcon, nil, func() {
				a.closeHookForm()
				a.settingsUI.hookForm.gallery = true
			})
		}, func() {
			iconButton("Import hooks", "Add hooks from JSON that you paste", downloadIcon, nil, func() {
				a.closeHookForm()
				a.settingsUI.hookForm.importing = true
			})
		}, func() {
			iconButton("Copy hooks", "Copy every hook to the clipboard as JSON", copyIcon, nil, a.copyHooks)
		}, func() {
			iconButton("Test hooks", "Run the enabled hooks on the branch that is checked out", playIcon,
				func() bool { trackUI(); return !a.hooksAvailable() }, func() {
					a.openHookTest(nil)
				})
		}, func() {
			iconButton("Reset hooks", "Go back to the built-in hooks", refreshIcon, nil, func() {
				a.closeHookForm()
				a.settingsUI.hookForm.confirmReset = true
			})
		})
		settingsSwitch("Run hooks", "Turn every hook off without losing them", bindFunc(
			func() bool { return !a.settings.HooksOff },
			func(on bool) { a.settings.HooksOff = !on; a.settingsChanged() }))
		settingsNote(tr("Hooks check the pushes made in this app. Pushes made with git on the command line are not checked."), 1)

		ui.Show(live(func() bool { return len(a.hookList()) == 0 }), func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(28), s.Align(s.Center), settingsCard(0.4, 4)).Children(func() {
				ui.Icon(hookIcon).Style(s.FontSize(24), muted)
				ui.Text(tr("No hooks yet")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Add a check to look over every push before it goes out.")).
					Style(muted, smallText(1), s.TextAlign(s.Center), s.MaxWidth(380))
				iconTextButton("Add hook", "Choose a check to add", plusIcon, false, func() { a.settingsUI.hookForm.gallery = true })
			})
		})
		ui.DynamicOn(live(func() string {
			data, _ := json.Marshal(a.hookList())
			return string(data)
		}), func(string) { a.hookRows() })
	})
}

// hookDialogOpen reports whether a dialog of the Hooks page is up.
func (a *app) hookDialogOpen() bool {
	trackUI()
	f := a.settingsUI.hookForm
	return f.gallery || f.importing || f.open || f.confirmReset || f.test
}

// hookDialog shows the dialog the Hooks page asked for, over Settings.
func (a *app) hookDialog() {
	type kind int
	which := func() kind {
		trackUI()
		f := a.settingsUI.hookForm
		switch {
		case f.test:
			return 4
		case f.open:
			return 3
		case f.importing:
			return 2
		case f.gallery:
			return 1
		}
		return 0
	}
	ui.DynamicOn(live(which), func(k kind) {
		switch k {
		case 1:
			a.hookGallery()
		case 2:
			a.hookImport()
		case 3:
			a.hookForm()
		case 4:
			a.hookTestDialog()
		default:
			a.hookReset()
		}
	})
}

func (a *app) hookReset() {
	a.hookPanel(func() {
		ui.Text(tr("Replace your hooks with the built-in ones? Hooks you added are removed.")).Style(s.FontWeight(s.Bold))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeHookForm))
			navPrimaryButton(tr("Reset")).OnClick(handler(func() {
				a.closeHookForm()
				a.settings.Hooks = nil
				a.settingsChanged()
			}))
		})
	})
}

// hookPanel is the dialog the Hooks page opens for what it adds, edits or
// asks: Escape or a press outside closes it, and only it.
func (a *app) hookPanel(build func()) {
	{
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeHookForm))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Hooks"))
			panel.Style(s.Width(560), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(94)), s.Padding(22), s.Gap(12),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) }))
			panel.OnPressOutside(handler(a.closeHookForm))
			panel.Children(func() {
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(0, 6, 0, 0)).Children(build)
				})
				// Last, so the first focus is the dialog's own, not its corner.
				iconButton("Close", "Escape", closeIcon, nil, a.closeHookForm).
					Style(s.Position(s.Absolute), s.Top(14), s.Right(14))
			})
		})
	}
}

func (a *app) hookGallery() {
	a.hookPanel(func() {
		ui.Text(tr("Add a hook")).Style(s.FontWeight(s.Bold), s.Padding(0, 34, 0, 0))
		for _, kind := range hooks.Kinds {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(12), s.Align(s.Center), s.Padding(8, 10),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) })).Children(func() {
				ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(hookKindName(kind)).Style(s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Text(hookKindHint(kind)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				})
				iconTextButton("Add", "Add this check and set it up", plusIcon, false, func() { a.openHookForm(-1, kind) })
			})
		}
	})
}

func (a *app) hookImport() {
	a.hookPanel(func() {
		form := &a.settingsUI.hookForm
		ui.Text(tr("Import hooks")).Style(s.FontWeight(s.Bold))
		ui.Text(tr("Paste hooks copied from another computer, as JSON. They are added to your list.")).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		ui.TextArea(bind(&form.importText)).Label(tr("Hooks JSON")).Style(s.Width(s.Fill), s.MinHeight(110), s.MaxHeight(260)).AutoFocus()
		ui.Show(live(func() bool { return a.settingsUI.hookForm.err != "" }), func() {
			ui.Text(live(func() string { return a.settingsUI.hookForm.err })).Style(s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeHookForm))
			navPrimaryButton(tr("Import")).OnClick(handler(a.importHooks))
		})
	})
}

func (a *app) hookForm() {
	editing := func() bool { trackUI(); return a.settingsUI.hookForm.edit >= 0 }
	a.hookPanel(func() {
		ui.Text(live(func() string {
			name := hookKindName(a.settingsUI.hookForm.kind)
			if editing() {
				return trf("Edit hook: %s", name)
			}
			return trf("Add hook: %s", name)
		})).Style(s.FontWeight(s.Bold), s.Padding(0, 34, 0, 0))
		ui.Text(live(func() string { return hookKindHint(a.settingsUI.hookForm.kind) })).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		recordedInput(ui.Tabs(bindFunc(func() int {
			trackUI()
			if a.settingsUI.hookForm.jsonMode {
				return 1
			}
			return 0
		}, a.showHookFormTab), tr("Form"), tr("JSON")).Element)
		ui.DynamicOn(live(func() bool { return a.settingsUI.hookForm.jsonMode }), func(asJSON bool) {
			if asJSON {
				a.hookJSONFields()
			} else {
				a.hookFormFields()
			}
		})
		ui.Show(live(func() bool { return a.settingsUI.hookForm.err != "" }), func() {
			ui.Text(live(func() string { return a.settingsUI.hookForm.err })).Style(s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeHookForm))
			ui.DynamicOn(live(editing), func(editing bool) {
				label := "Add hook"
				if editing {
					label = "Save hook"
				}
				navPrimaryButton(tr(label)).OnClick(handler(func() {
					if a.settingsUI.hookForm.jsonMode {
						a.submitHookJSON()
						return
					}
					a.submitHookForm()
				}))
			})
		})
	})
}

// showHookFormTab moves between the fields and the JSON of the hook. The JSON
// is only taken up while it is valid: a text with an error is left behind and
// the fields stay as they were.
func (a *app) showHookFormTab(tab int) {
	form := &a.settingsUI.hookForm
	switch {
	case tab == 1 && !form.jsonMode:
		h, _, ok := a.hookFromForm()
		if !ok {
			return
		}
		if form.edit >= 0 {
			if list := a.hookList(); form.edit < len(list) {
				h.ID = list[form.edit].ID
			}
		}
		data, err := json.MarshalIndent(fullHookJSON(h), "", "  ")
		if err != nil {
			form.err = safeError(err)
			return
		}
		form.jsonText, form.jsonMode, form.err = string(data), true, ""
	case tab == 0 && form.jsonMode:
		if h, ok := parseHookJSON(form.jsonText); ok {
			*form = hookFormFrom(h, form.edit)
			return
		}
		form.jsonMode, form.err = false, ""
	}
}

// parseHookJSON reads one hook from text, and says whether it is one.
func parseHookJSON(text string) (hooks.Hook, bool) {
	var h hooks.Hook
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&h) != nil || decoder.More() || !h.Kind.Valid() {
		return h, false
	}
	switch h.Severity {
	case hooks.Info, hooks.Warn, hooks.Block:
	default:
		return h, false
	}
	return h, true
}

// submitHookJSON saves the hook the JSON holds, when it is a valid one. The
// hook goes through the form's checks, so a value the form would refuse is
// refused here too and nothing is applied.
func (a *app) submitHookJSON() {
	form := &a.settingsUI.hookForm
	h, ok := parseHookJSON(form.jsonText)
	if !ok {
		form.err = tr("That is not one valid hook in JSON: check the kind, the severity and the names of the fields.")
		return
	}
	saved := *form
	a.settingsUI.hookForm = hookFormFrom(h, form.edit)
	if _, _, ok := a.hookFromForm(); !ok {
		saved.err = a.settingsUI.hookForm.err
		a.settingsUI.hookForm = saved
		return
	}
	a.submitHookForm()
}

func (a *app) hookJSONFields() {
	form := &a.settingsUI.hookForm
	ui.Text(tr("Edit the hook as JSON. It is applied when you save, and only if it is valid; back on Form, nothing has changed.")).
		Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	ui.TextArea(bind(&form.jsonText)).Label(tr("Hook JSON")).Style(s.Width(s.Fill), s.MinHeight(260), s.MaxHeight(380)).AutoFocus()
}

func (a *app) hookFormFields() {
	form := &a.settingsUI.hookForm
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		field := func(row, hint, placeholder string, value *string) {
			settingRow(row, hint, func() {
				input := ui.TextInput(bind(value)).Placeholder(placeholder).OnSubmit(handler(a.submitHookForm))
				recordedField(input.Element).Label(tr(row)).Style(s.Grow(1))
			})
		}
		field("Name", "Shown in the list and in what the hook reports", tr("My hook"), &form.name)
		settingRow("When it finds something", "What happens to the push", func() {
			for _, severity := range []hooks.Severity{hooks.Info, hooks.Warn, hooks.Block} {
				severity := severity
				shown := func() bool { trackUI(); return a.settingsUI.hookForm.severity == severity }
				chip := settingsChoiceChip(hookSeverityName(severity), hookSeverityHint(severity), shown)
				chip.OnClick(handler(func() { a.settingsUI.hookForm.severity = severity }))
				chip.Children(func() { ui.Text(hookSeverityName(severity)).Style(s.SingleLine(true)) })
			}
		})
		switch form.kind {
		case hooks.KindAuthors:
			settingsSwitch("Only when it is not just me", "Stay quiet when every commit is yours and none has a co-author", bind(&form.foreignOnly))
		case hooks.KindIdentity:
			field("Allowed emails", "Not flagged. Separate with commas; * stands for any text", "*@example.com, bot@ci.dev", &form.allow)
		case hooks.KindProtected:
			field("Protected branches", "Names or patterns, separated by commas", hooks.DefaultProtected, &form.patterns)
			settingsSwitch("Only force pushes", "Allow ordinary pushes to these branches", bind(&form.forceOnly))
		case hooks.KindWIP:
			field("Words", "A subject starting with one of these is unfinished", hooks.DefaultWords, &form.words)
		case hooks.KindMessage:
			field("Pattern", "A regular expression every subject must match. Empty uses Conventional Commits", hooks.DefaultRegex, &form.regex)
			field("Longest subject", "In characters; 0 for no limit", "72", &form.maxSubject)
		case hooks.KindCount:
			field("Most commits", "A push of more commits is reported", strconv.Itoa(hooks.DefaultMaxCommits), &form.max)
		case hooks.KindCommand:
			field("Command", "Run with your shell in the repository root. The push is in LAZYGITGO_* variables and, as JSON, on standard input. Exit 0 passes, 1 warns, more uses the level above", "./scripts/check-push.sh", &form.command)
			field("Time limit", "Seconds before it is stopped", strconv.Itoa(hooks.DefaultCommandTime), &form.timeout)
		}
		field("Only on branches", "Optional. Patterns such as main or release/*; empty means every branch", "main, release/*", &form.branches)
		field("Only to remotes", "Optional. Remote names; empty means every remote", "origin", &form.remotes)
	})
}

// hookRows is the list of hooks, one row each.
func (a *app) hookRows() {
	muted := s.TextColor(s.Palette.TextMuted)
	list := a.hookList()
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for i, h := range list {
			i, h := i, h
			hovered := ui.NewSignal(false)
			row := ui.Row()
			row.Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(12), s.Align(s.Center), s.Padding(9, 12),
				s.Background(s.Palette.Surface.Alpha(0.5)), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) }))
			row.OnHover(safeEvent(hovered.Set))
			row.Children(func() {
				ui.Row().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
					enabled := bindFunc(func() bool {
						for _, current := range a.hookList() {
							if current.ID == h.ID {
								return current.Enabled
							}
						}
						return false
					}, func(on bool) { a.setHookEnabled(h.ID, on) })
					revealSetting(recordedInput(ui.Switch(enabled, "")).Label(trf("Turn on %s", h.Name)).Tooltip(tr("Turn this hook on or off")), h.Name)
					ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
							ui.Text(h.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
							hookChip(hookSeverityName(h.Severity), hookSeverityColor(h.Severity))
							hookChip(hookKindName(h.Kind), s.Palette.TextMuted)
							// When it runs, in Git's own name for the stage.
							event := h.Event
							if event == "" {
								event = hooks.EventPrePush
							}
							hookChip(string(event), s.Palette.Accent)
						})
						ui.Text(hookScopeText(h)).Style(muted, smallText(1), s.SingleLine(true)).Tooltip(hookScopeText(h))
					})
				})
				// The actions appear under the pointer. Their room is always kept, so
				// the row does not change size as the pointer crosses it.
				ui.Row().Style(s.Width(4*26+3*2), s.NoShrink(true), s.Gap(2), s.Justify(s.End)).Children(func() {
					ui.Show(hovered.Get, func() {
						flatIconButton("Test hook", "Run only this hook on the current branch and see what it says", playIcon, 14, 5,
							func() bool { trackUI(); return !a.hooksAvailable() }, func() { a.openHookTest(&h) })
						flatIconButton("Download hook", "Save this hook as a JSON file", downloadIcon, 14, 5, nil, func() { a.downloadHook(h) })
						flatIconButton("Edit hook", "Change this hook", editIcon, 14, 5, nil, func() { a.openHookForm(i, h.Kind) })
						flatIconButton("Remove hook", "Remove this hook", trashIcon, 14, 5, nil, func() { a.removeHook(h.ID) })
					})
				})
			})
		}
	})
}

func hookSeverityColor(severity hooks.Severity) s.Color {
	switch severity {
	case hooks.Block:
		return s.Palette.Danger
	case hooks.Info:
		return s.Palette.TextMuted
	}
	return s.Palette.Warning
}

func hookChip(text string, color s.Color) {
	ui.Text(text).Style(smallText(2), s.TextColor(color), s.SingleLine(true), s.Padding(0, 7), s.Radius(999),
		s.Background(color.Alpha(0.14)), s.NoShrink(true))
}

// hookScopeText says where a hook runs and what it is set to.
func hookScopeText(h hooks.Hook) string {
	parts := []string{}
	switch h.Kind {
	case hooks.KindCommand:
		parts = append(parts, h.Command)
	case hooks.KindProtected:
		patterns := h.Params[hooks.ParamPatterns]
		if patterns == "" {
			patterns = hooks.DefaultProtected
		}
		parts = append(parts, patterns)
	default:
		parts = append(parts, hookKindHint(h.Kind))
	}
	if len(h.Branches) > 0 {
		parts = append(parts, trf("on %s", strings.Join(h.Branches, ", ")))
	}
	if len(h.Remotes) > 0 {
		parts = append(parts, trf("to %s", strings.Join(h.Remotes, ", ")))
	}
	return strings.Join(parts, " · ")
}

func hookOutcomeColor(outcome string) s.Color {
	switch outcome {
	case "Blocked", "Could not run":
		return s.Palette.Danger
	case "Asked", "Pushed after asking":
		return s.Palette.Warning
	}
	return s.Palette.TextMuted
}

// downloadHook saves the hook as JSON, in a list, which is what Import hooks
// takes back.
func (a *app) downloadHook(h hooks.Hook) {
	data, err := json.MarshalIndent([]hooks.Hook{h}, "", "  ")
	if err != nil {
		a.notifyError(err)
		return
	}
	name := sanitizeOverviewFileName(h.Name)
	if name == "" {
		name = "hook"
	}
	a.saveFile(tr("Save hook"), name+".json", tr("JSON files"), []string{"json"}, "Saved the hook", func(w io.Writer) error {
		_, err := w.Write(append(data, '\n'))
		return err
	})
}

// openHookTest opens the test dialog and runs it: the hook given, on the
// branch that is checked out, or with nil every hook that is on for it. A hook
// tested by name runs whether or not it is on and wherever it is scoped, as
// the point is to see what it says.
func (a *app) openHookTest(only *hooks.Hook) {
	a.closeHookForm()
	a.settingsUI.hookForm.test = true
	if only != nil {
		one := *only
		one.Enabled, one.Branches, one.Remotes = true, nil, nil
		a.runHookTest([]hooks.Hook{one}, only.Name)
		a.hooksRun.test.again = func() { a.openHookTest(only) }
		return
	}
	a.runHookTest(a.activePushHooks(a.snapshot.Branch), tr("Enabled hooks"))
	a.hooksRun.test.again = func() { a.openHookTest(nil) }
}

// hookTestDialog shows the result of testing a hook.
func (a *app) hookTestDialog() {
	a.hookPanel(func() {
		run := func() *hookTestRun { trackUI(); return &a.hooksRun.test }
		ui.Text(live(func() string { return trf("Test: %s", run().title) })).Style(s.FontWeight(s.Bold), s.Padding(0, 34, 0, 0))
		ui.Text(live(func() string {
			return trf("Checks %s the way a push would. Nothing is pushed.", run().branch)
		})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		ui.DynamicOn(live(func() string {
			r := run()
			return fmt.Sprintf("%v|%v|%s|%s|%q", r.running, r.done, r.outcome, r.err, r.lines)
		}), func(string) {
			r := run()
			if r.running {
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(14, 0)).Children(func() {
					ui.Spinner().Label(tr("Running the hooks"))
					ui.Text(tr("Running the hooks")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			if !r.done {
				return
			}
			outcome, color, icon, summary := r.outcome, hookTestColor(r.outcome), hookIcon, ""
			switch outcome {
			case "Passed":
				summary = trf("A push of %s would go through.", r.branch)
			case "Noted":
				summary = tr("A push would go through, and this note would be shown.")
			case "Asked":
				summary, icon = tr("A push would stop and ask first."), conflictIcon
			case "Blocked":
				summary, icon = tr("A push would be stopped."), conflictIcon
			default:
				outcome, summary, icon = "Could not run", r.err, conflictIcon
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12), s.Background(color.Alpha(0.1)),
				s.BorderWidth(1), s.BorderColor(color.Alpha(0.5)),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) })).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(icon).Style(s.FontSize(18), s.TextColor(color))
					ui.Text(hookOutcomeName(outcome)).Style(s.FontWeight(s.Bold), s.TextColor(color))
				})
				ui.Text(summary).Style(s.Width(s.Fill))
				for _, line := range r.lines {
					ui.Text(line).Style(smallText(1), s.Width(s.Fill)).Selectable()
				}
			})
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			iconTextButtonState("Run again", "Run the test once more", playIcon, false,
				func() bool { return run().running }, func() {
					if again := a.hooksRun.test.again; again != nil {
						again()
					}
				})
			navPrimaryButton(tr("Close")).OnClick(handler(a.closeHookForm))
		})
	})
}

func hookTestColor(outcome string) s.Color {
	switch outcome {
	case "Passed":
		return s.Palette.Success
	case "Noted":
		return s.Palette.Accent
	case "Asked":
		return s.Palette.Warning
	}
	return s.Palette.Danger
}

// hookJSONView is a hook with every field written out, the empty ones too, so
// the JSON tab shows what can be filled in.
type hookJSONView struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Kind     hooks.Kind        `json:"kind"`
	Event    hooks.Event       `json:"event"`
	Enabled  bool              `json:"enabled"`
	Severity hooks.Severity    `json:"severity"`
	Branches []string          `json:"branches"`
	Remotes  []string          `json:"remotes"`
	Params   map[string]string `json:"params"`
	Command  string            `json:"command"`
	Timeout  int               `json:"timeout"`
}

func fullHookJSON(h hooks.Hook) hookJSONView {
	v := hookJSONView{ID: h.ID, Name: h.Name, Kind: h.Kind, Event: h.Event, Enabled: h.Enabled, Severity: h.Severity,
		Branches: h.Branches, Remotes: h.Remotes, Command: h.Command, Timeout: h.Timeout, Params: map[string]string{}}
	if v.Event == "" {
		v.Event = hooks.EventPrePush
	}
	if v.Branches == nil {
		v.Branches = []string{}
	}
	if v.Remotes == nil {
		v.Remotes = []string{}
	}
	var keys []string
	switch h.Kind {
	case hooks.KindAuthors:
		keys = []string{hooks.ParamForeignOnly}
	case hooks.KindIdentity:
		keys = []string{hooks.ParamAllow}
	case hooks.KindProtected:
		keys = []string{hooks.ParamPatterns, hooks.ParamForceOnly}
	case hooks.KindWIP:
		keys = []string{hooks.ParamWords}
	case hooks.KindMessage:
		keys = []string{hooks.ParamRegex, hooks.ParamMaxSubject}
	case hooks.KindCount:
		keys = []string{hooks.ParamMax}
	}
	for _, key := range keys {
		v.Params[key] = h.Params[key]
	}
	return v
}

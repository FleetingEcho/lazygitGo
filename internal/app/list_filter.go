package app

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The list filters of Tags, Stash, Worktrees and Submodules share one dialog,
// opened from a button at the top of the list like the commit pages' filters.
// A page says which fields it has and how an item passes them; the dialog, its
// drafts, its summary chip and its reset are common.

type listFilterKind uint8

const (
	listFilterText listFilterKind = iota
	listFilterChoice
	listFilterTime
)

// listFilterField is one control of a filter dialog. A choice offers options,
// which are translated unless raw (data such as a host name), with a count of
// what each would keep.
type listFilterField struct {
	key         string
	label       string
	placeholder string
	icon        *ui.SVG
	kind        listFilterKind
	options     func() []string
	raw         bool
	count       func(option string) int
	// half puts a text field beside the next half field instead of alone.
	half bool
}

// listFilterValue is what the fields hold: text by key, chosen options by key,
// and one time window.
type listFilterValue struct {
	Texts   map[string]string
	Choices map[string]map[string]bool
	Since   time.Time
	Until   time.Time
}

func (v listFilterValue) text(key string) string { return strings.TrimSpace(v.Texts[key]) }

// chosen reports whether option is on, and whether the field chose anything at
// all: a choice with nothing on leaves that side open.
func (v listFilterValue) chosen(key, option string) (on, any bool) {
	for _, picked := range v.Choices[key] {
		any = any || picked
	}
	return v.Choices[key][option], any
}

func (v listFilterValue) clone() listFilterValue {
	out := listFilterValue{Texts: map[string]string{}, Choices: map[string]map[string]bool{},
		Since: v.Since, Until: v.Until}
	for key, text := range v.Texts {
		out.Texts[key] = text
	}
	for key, options := range v.Choices {
		out.Choices[key] = map[string]bool{}
		for option, on := range options {
			out.Choices[key][option] = on
		}
	}
	return out
}

func (v listFilterValue) normalized() listFilterValue {
	out := v.clone()
	for key, text := range out.Texts {
		if text = strings.TrimSpace(text); text == "" {
			delete(out.Texts, key)
		} else {
			out.Texts[key] = text
		}
	}
	for key, options := range out.Choices {
		for option, on := range options {
			if !on {
				delete(options, option)
			}
		}
		if len(options) == 0 {
			delete(out.Choices, key)
		}
	}
	out.Since, out.Until = commitFilterMinute(v.Since), commitFilterMinute(v.Until)
	return out
}

func (v listFilterValue) active() bool {
	for _, text := range v.Texts {
		if strings.TrimSpace(text) != "" {
			return true
		}
	}
	for _, options := range v.Choices {
		for _, on := range options {
			if on {
				return true
			}
		}
	}
	return !v.Since.IsZero() || !v.Until.IsZero()
}

// inWindow reports whether unix lies inside the window, whose end takes the
// whole minute, like the commit filter's. An item with no time passes only an
// open window.
func (v listFilterValue) inWindow(unix int64) bool {
	if v.Since.IsZero() && v.Until.IsZero() {
		return true
	}
	if unix == 0 {
		return false
	}
	at := time.Unix(unix, 0)
	if !v.Since.IsZero() && at.Before(v.Since) {
		return false
	}
	return v.Until.IsZero() || !at.After(v.Until.Add(time.Minute-time.Second))
}

// slicesKeep returns the rows keep accepts, in order.
func slicesKeep(rows []int, keep func(int) bool) []int {
	kept := make([]int, 0, len(rows))
	for _, row := range rows {
		if keep(row) {
			kept = append(kept, row)
		}
	}
	return kept
}

// listFilterState is one page's dialog: whether it is open, the draft it edits
// and the filter in force.
type listFilterState struct {
	open    bool
	draft   listFilterValue
	applied listFilterValue
}

// listFilterSpec describes a page's filter at the moment it is drawn.
type listFilterSpec struct {
	title    string
	subtitle string
	tooltip  string
	fields   []listFilterField
	// changed runs after the filter changes, so the page chooses its first row.
	changed func()
}

func (s *listFilterState) summary(spec listFilterSpec) string {
	var parts []string
	for _, field := range spec.fields {
		switch field.kind {
		case listFilterText:
			if text := s.applied.text(field.key); text != "" {
				parts = append(parts, fmt.Sprintf("%q", text))
			}
		case listFilterChoice:
			var names []string
			for _, option := range field.options() {
				if on, _ := s.applied.chosen(field.key, option); on {
					if field.raw {
						names = append(names, option)
					} else {
						names = append(names, tr(option))
					}
				}
			}
			if len(names) > 0 {
				parts = append(parts, strings.Join(names, ", "))
			}
		}
	}
	if window := commitFilterTimeSummary(repository.CommitFilter{Since: s.applied.Since, Until: s.applied.Until}); window != "" {
		parts = append(parts, window)
	}
	summary := strings.Join(parts, " · ")
	if runes := []rune(summary); len(runes) > 40 {
		return string(runes[:39]) + "…"
	}
	return summary
}

// listFilterButton is the filter button of a list's heading; it is lit while a
// filter is in force.
func (a *app) listFilterButton(state *listFilterState, spec listFilterSpec) {
	commitFilterButton(spec.tooltip, state.applied.active(), func() {
		state.draft = state.applied.clone()
		state.open = true
	})
}

// listFilterChip shows what the filter in force narrows to, under the heading.
func (a *app) listFilterChip(state *listFilterState, spec listFilterSpec) {
	if !state.applied.active() {
		return
	}
	ui.Row().Style(style.Align(style.Center)).Children(func() {
		ui.Badge(state.summary(spec))
	})
}

func (a *app) applyListFilter(state *listFilterState, spec listFilterSpec) {
	state.applied = state.draft.normalized()
	state.draft = state.applied.clone()
	state.open = false
	if spec.changed != nil {
		spec.changed()
	}
}

func (a *app) clearListFilter(state *listFilterState, spec listFilterSpec) {
	state.applied, state.draft = listFilterValue{}, listFilterValue{}
	state.open = false
	if spec.changed != nil {
		spec.changed()
	}
}

// listFilterModal is the dialog of one list filter, over the page it filters.
func (a *app) listFilterModal(state *listFilterState, spec listFilterSpec) {
	c := ui.Current()
	if !state.open {
		return
	}
	theme := c.Theme()
	if state.draft.Texts == nil {
		state.draft.Texts = map[string]string{}
	}
	if state.draft.Choices == nil {
		state.draft.Choices = map[string]map[string]bool{}
	}
	closeDialog := func() { state.open = false }
	ui.Overlay(func() {
		back := ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(style.Width(560), style.MaxWidth(style.Percent(92)), style.MaxHeight(style.Percent(94)), style.Padding(22), style.Gap(16), style.Background(style.Palette.
				Background), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border), style.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr(spec.title)).
				Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(style.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(34), style.Height(34), style.Radius(9), style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.
							Accent.Alpha(0.14))).Children(func() {
							ui.Icon(filterIcon).Style(style.FontSize(18), style.TextColor(style.Palette.Accent))
						})
						ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
							ui.Text(tr(spec.title)).Style(style.FontSize(19), style.FontWeight(style.Bold))
							ui.Text(tr(spec.subtitle)).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
						})
						iconButton("Close filter", "Escape", closeIcon, false, closeDialog)
					})
					ui.Divider()
					ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
						a.listFilterBody(state, spec)
					})
					ui.Divider()
					ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Spacer().Style(style.Grow(1))
						dialogSecondaryButton(tr("Clear")).OnClick(func() {
							a.clearListFilter(state, spec)
						})
						navPrimaryButton(tr("Apply filter")).OnClick(func() {
							a.applyListFilter(state, spec)
						})
					})
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				closeDialog()
			}
		})
	})
}

func (a *app) listFilterBody(state *listFilterState, spec listFilterSpec) {
	c := ui.Current()
	theme := c.Theme()
	draft := &state.draft
	label := func(icon *ui.SVG, text string) {
		ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			}
			ui.Text(tr(text)).Style(style.FontWeight(style.Bold), style.FontSize(theme.FontSize-1))
		})
	}
	textField := func(field listFilterField, half bool) {
		value := draft.Texts[field.key]
		col := ui.Column().Style(style.Gap(8))
		if half {
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			col.Grow(1).Basis(0).MinWidth(0)
		} else {
			// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
			col.FillWidth()
		}
		col.Children(func() {
			label(field.icon, field.label)
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep value in a *ui.Signal and pass it
			input := recordedField(ui.TextInput(&value)).Label(tr(field.label)).Placeholder(tr(field.placeholder)).Style(style.Width(style.Fill))
			// TODO(mygo 1.0): this handler changes draft.Texts[field.key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			input.OnSubmit(func() {
				draft.Texts[field.key] = value
				a.applyListFilter(state, spec)
			})
		})
		draft.Texts[field.key] = value
	}
	const columns = 4
	ui.Column().Style(style.Width(style.Fill), style.Gap(18), style.Padding(0, 6, 0, 0)).Children(func() {
		fields := spec.fields
		for index := 0; index < len(fields); index++ {
			field := fields[index]
			switch field.kind {
			case listFilterText:
				if field.half && index+1 < len(fields) && fields[index+1].kind == listFilterText && fields[index+1].half {
					next := fields[index+1]
					ui.Row().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
						textField(field, true)
						textField(next, true)
					})
					index++
					continue
				}
				textField(field, false)
			case listFilterChoice:
				options := field.options()
				if len(options) == 0 {
					continue
				}
				ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						label(field.icon, field.label)
						ui.Spacer().Style(style.Grow(1))
						navButtonBase().Style(style.Padding(2, 6)).Label(tr("Any")).OnClick(func() {
							draft.Choices[field.key] = map[string]bool{}
						}).Children(func() {
							ui.Text(tr("Any")).Style(style.TextColor(style.Palette.Accent), style.FontSize(theme.FontSize-1))
						})
					})
					if draft.Choices[field.key] == nil {
						draft.Choices[field.key] = map[string]bool{}
					}
					for start := 0; start < len(options); start += columns {
						ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
							for _, option := range options[start:min(start+columns, len(options))] {
								on := draft.Choices[field.key][option]
								name := option
								if !field.raw {
									name = tr(option)
								}
								count := 0
								if field.count != nil {
									count = field.count(option)
								}
								ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
									// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
									recordedInput(ui.Checkbox(&on, fmt.Sprintf("%s (%d)", name, count))).
										Disabled(count == 0 && !on)
								})
								draft.Choices[field.key][option] = on
							}
						})
					}
				})
			case listFilterTime:
				ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
						label(historyIcon, field.label)
						ui.Spacer().Style(style.Grow(1))
						for _, preset := range []struct {
							label string
							days  int
						}{{"Today", 0}, {"7 days", 7}, {"30 days", 30}} {
							// TODO(mygo 1.0): this handler changes draft.Since, draft.Until, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							navButton(tr(preset.label)).Style(style.Padding(3, 9)).OnClick(func() {
								now := time.Now()
								start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
								draft.Since = start.AddDate(0, 0, -preset.days)
								draft.Until = time.Time{}
							})
						}
					})
					commitFilterTimeBound(tr("From"), &draft.Since)
					commitFilterTimeBound(tr("To"), &draft.Until)
				})
			}
		}
	})
}

// listFilterPage names one page's filter for the shell and the repository reset.
type listFilterPage struct {
	state *listFilterState
	spec  func() listFilterSpec
}

func (a *app) listFilterPages() []listFilterPage {
	return []listFilterPage{
		{&a.tagFilterState, a.tagFilterSpec},
		{&a.stashFilterState, a.stashFilterSpec},
		{&a.worktreeFilterState, a.worktreeFilterSpec},
		{&a.submoduleFilterState, a.submoduleFilterSpec},
	}
}

func (a *app) listFilterModals() {
	for _, page := range a.listFilterPages() {
		if page.state.open {
			a.listFilterModal(page.state, page.spec())
		}
	}
}

func (a *app) resetListFilters() {
	for _, page := range a.listFilterPages() {
		*page.state = listFilterState{}
	}
}

func (a *app) listFilterOpen() bool {
	for _, page := range a.listFilterPages() {
		if page.state.open {
			return true
		}
	}
	return false
}

// ---- Tags -----------------------------------------------------------------

var tagKinds = []string{"Annotated", "Lightweight"}

func tagKind(tag repository.Tag) string {
	if tag.Message != "" {
		return "Annotated"
	}
	return "Lightweight"
}

func tagPasses(tag repository.Tag, v listFilterValue) bool {
	if !containsFold(tag.Name, v.text("name")) || !containsFold(tag.Message, v.text("message")) {
		return false
	}
	on, any := v.chosen("kind", tagKind(tag))
	return !any || on
}

func (a *app) tagFilterSpec() listFilterSpec {
	return listFilterSpec{
		title:    "Filter tags",
		subtitle: "Narrow the tags by name, annotation and kind.",
		tooltip:  "Filter tags by name, annotation and kind",
		fields: []listFilterField{
			{key: "name", label: "Tag name", placeholder: "Any part of a name", kind: listFilterText, half: true},
			{key: "message", label: "Annotation", placeholder: "Words in the tag's message", kind: listFilterText, half: true},
			{key: "kind", label: "Kind", kind: listFilterChoice,
				options: func() []string { return tagKinds },
				count: func(option string) int {
					n := 0
					for _, tag := range a.snapshot.Tags {
						if tagKind(tag) == option {
							n++
						}
					}
					return n
				}},
		},
		changed: func() { a.selectTagRow(0) },
	}
}

// ---- Stash ----------------------------------------------------------------

// stashBranch is the branch a stash was made on: "On master: msg" and
// "WIP on master: msg" both name it before the first colon.
func stashBranch(name string) string {
	head, _, found := strings.Cut(name, ":")
	if !found {
		return ""
	}
	head = strings.TrimSpace(head)
	for _, prefix := range []string{"WIP on ", "On ", "index on "} {
		if strings.HasPrefix(head, prefix) {
			return strings.TrimPrefix(head, prefix)
		}
	}
	return ""
}

func stashPasses(stash repository.Stash, v listFilterValue) bool {
	if !containsFold(stash.Name, v.text("message")) || !containsFold(stashBranch(stash.Name), v.text("branch")) {
		return false
	}
	if author := v.text("author"); author != "" &&
		!containsFold(stash.AuthorName, author) && !containsFold(stash.AuthorEmail, author) {
		return false
	}
	return v.inWindow(stash.UnixTimestamp)
}

func (a *app) stashFilterSpec() listFilterSpec {
	return listFilterSpec{
		title:    "Filter saved work",
		subtitle: "Narrow the stashes by message, branch, author and time.",
		tooltip:  "Filter saved work by message, branch, author and time",
		fields: []listFilterField{
			{key: "message", label: "Message", placeholder: "Words in the stash's name", kind: listFilterText},
			{key: "branch", label: "Branch", placeholder: "Branch it was saved on", icon: branchIcon, kind: listFilterText, half: true},
			{key: "author", label: "Author", placeholder: "Name or email", icon: personIcon, kind: listFilterText, half: true},
			{key: "time", label: "Saved", kind: listFilterTime},
		},
		changed: func() { a.selectStashRow(0) },
	}
}

// ---- Worktrees --------------------------------------------------------------

var worktreeStates = []string{"Current", "Main", "Locked", "Missing", "Stale", "Has changes", "Ahead", "Behind"}

func worktreeHasState(w repository.Worktree, state string) bool {
	switch state {
	case "Current":
		return w.Current
	case "Main":
		return w.Main
	case "Locked":
		return w.Locked
	case "Missing":
		return w.Missing
	case "Stale":
		return w.Prunable
	case "Has changes":
		return w.Staged+w.Modified+w.Untracked > 0
	case "Ahead":
		return w.Ahead > 0
	case "Behind":
		return w.Behind > 0
	}
	return false
}

func worktreePasses(w repository.Worktree, v listFilterValue) bool {
	if !containsFold(w.Name+"\x00"+w.Path, v.text("path")) || !containsFold(w.Branch+"\x00"+w.Head, v.text("branch")) {
		return false
	}
	// A state passes an item that has any chosen one.
	hit, any := false, false
	for _, state := range worktreeStates {
		if on, chose := v.chosen("state", state); chose {
			any = true
			hit = hit || (on && worktreeHasState(w, state))
		}
	}
	if any && !hit {
		return false
	}
	return v.inWindow(w.LastCommitAt)
}

func (a *app) worktreeFilterSpec() listFilterSpec {
	return listFilterSpec{
		title:    "Filter worktrees",
		subtitle: "Narrow the worktrees by name, branch, state and last commit.",
		tooltip:  "Filter worktrees by name, branch, state and last commit",
		fields: []listFilterField{
			{key: "path", label: "Name or path", placeholder: "Any part of a name or path", kind: listFilterText, half: true},
			{key: "branch", label: "Branch or commit", placeholder: "Branch name or hash", icon: branchIcon, kind: listFilterText, half: true},
			{key: "state", label: "State", kind: listFilterChoice,
				options: func() []string { return worktreeStates },
				count: func(option string) int {
					n := 0
					for _, w := range a.snapshot.Worktrees {
						if worktreeHasState(w, option) {
							n++
						}
					}
					return n
				}},
			{key: "time", label: "Last commit", kind: listFilterTime},
		},
		changed: func() { a.selectWorktreeRow(0) },
	}
}

// ---- Submodules -------------------------------------------------------------

// submoduleHost is the server a submodule is cloned from: the host of an https
// or ssh URL, or of the scp-like form git@host:path.
func submoduleHost(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	if parsed, err := url.Parse(rawURL); err == nil && parsed.Hostname() != "" {
		return parsed.Hostname()
	}
	if at := strings.Index(rawURL, "@"); at >= 0 {
		rest := rawURL[at+1:]
		if colon := strings.Index(rest, ":"); colon > 0 {
			return rest[:colon]
		}
	}
	return "Local path"
}

func (a *app) submoduleHosts() []string {
	seen := map[string]bool{}
	var hosts []string
	for _, submodule := range a.snapshot.Submodules {
		if host := submoduleHost(submodule.URL); host != "" && !seen[host] {
			seen[host] = true
			hosts = append(hosts, host)
		}
	}
	sort.Strings(hosts)
	return hosts
}

func submodulePasses(s repository.Submodule, v listFilterValue) bool {
	if !containsFold(s.Name+"\x00"+s.Path, v.text("path")) || !containsFold(s.URL, v.text("url")) {
		return false
	}
	on, any := v.chosen("host", submoduleHost(s.URL))
	return !any || on
}

func (a *app) submoduleFilterSpec() listFilterSpec {
	return listFilterSpec{
		title:    "Filter submodules",
		subtitle: "Narrow the submodules by name, path, URL and server.",
		tooltip:  "Filter submodules by name, path, URL and server",
		fields: []listFilterField{
			{key: "path", label: "Name or path", placeholder: "Any part of a name or path", kind: listFilterText, half: true},
			{key: "url", label: "Repository URL", placeholder: "Any part of the URL", kind: listFilterText, half: true},
			{key: "host", label: "Server", kind: listFilterChoice, raw: true,
				options: a.submoduleHosts,
				count: func(option string) int {
					n := 0
					for _, s := range a.snapshot.Submodules {
						if submoduleHost(s.URL) == option {
							n++
						}
					}
					return n
				}},
		},
		changed: func() { a.selectSubmoduleRow(0) },
	}
}

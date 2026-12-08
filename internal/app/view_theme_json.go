package app

import (
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	themeEditorVisual = iota
	themeEditorJSONMode
)

type themeJSONDraft struct {
	text    string
	source  string
	problem string
	preview *namedCustomTheme
}

// seedThemeJSON follows visual edits while the JSON is untouched. Pasted
// changes survive switching modes until the user saves or discards them.
func (a *app) seedThemeJSON() {
	draft := &a.settingsUI.themeEditorJSON
	if draft.text != draft.source {
		return
	}
	data, _ := json.MarshalIndent(a.editedTheme(), "", "  ")
	source := string(data)
	if source != draft.source {
		*draft = themeJSONDraft{text: source, source: source}
	}
}

func (a *app) validateThemeJSON(text string) (namedCustomTheme, string) {
	var theme namedCustomTheme
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&theme); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		return namedCustomTheme{}, tr("Enter valid theme JSON with name, base, and colors.")
	}
	theme.Name = strings.TrimSpace(theme.Name)
	if problem := a.themeNameProblem(theme.Name, a.settingsUI.themeEditorIndex); problem != "" {
		return namedCustomTheme{}, problem
	}
	if theme.Base != "light" && theme.Base != "dark" {
		return namedCustomTheme{}, tr("Base must be “light” or “dark”.")
	}
	if len(theme.Colors) == 0 {
		return namedCustomTheme{}, tr("Provide at least one theme color.")
	}
	for _, key := range slices.Sorted(maps.Keys(theme.Colors)) {
		if themeColorFieldIndex(key) < 0 {
			return namedCustomTheme{}, trf("Unknown theme color %q.", key)
		}
		color, ok := parseCustomAccent(strings.TrimSpace(theme.Colors[key]))
		if !ok {
			return namedCustomTheme{}, trf("Color %q must use #RRGGBB.", key)
		}
		theme.Colors[key] = formatCustomAccent(color)
	}
	return theme, ""
}

func (a *app) applyThemeJSON(save bool) {
	draft := &a.settingsUI.themeEditorJSON
	theme, problem := a.validateThemeJSON(draft.text)
	draft.problem = problem
	if problem != "" {
		return
	}
	if !save {
		draft.preview = &theme
		return
	}
	*a.editedTheme() = theme
	a.settingsUI.themeEditorName = theme.Name
	a.settingsUI.themeEditorNameErr = ""
	a.useCustomTheme()
	*draft = themeJSONDraft{}
	a.seedThemeJSON()
}

func (a *app) themeEditorJSONView() {
	draft := &a.settingsUI.themeEditorJSON
	if draft.source == "" {
		a.seedThemeJSON()
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Height(s.Fill), s.Gap(8)).Children(func() {
		a.themeEditorNamePicker()
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep draft.text in a *ui.Signal and pass it
		field := ui.TextArea(&draft.text).Label(tr("Theme JSON")).Style(s.Font("monospace"), s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if field.Changed() {
			draft.problem = ""
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if draft.problem != "" {
			ui.Text(draft.problem).Style(s.TextColor(s.Palette.Danger))
		}
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			navButton(tr("Apply")).OnClick(func() { a.applyThemeJSON(false) })
			navPrimaryButton(tr("Save theme")).OnClick(func() { a.applyThemeJSON(true) })
			navButton(tr("Discard")).Disabled(draft.text == draft.source && draft.preview == nil).OnClick(func() {
				*draft = themeJSONDraft{}
				a.seedThemeJSON()
			})
		})
	})
}

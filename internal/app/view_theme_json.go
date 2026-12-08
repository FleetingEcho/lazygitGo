package app

import (
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"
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
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_json.go
}

func (a *app) themeEditorJSONView() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_theme_json.go
}

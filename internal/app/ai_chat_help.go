package app

import (
	"cmp"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/docs"
)

// What a chat can say about the app itself: how something is done in it, from
// its guides and the keys in force, and how it is set up. It changes none of it,
// and gets no address, path or key of the user's.

const (
	aiHelpTool     = "app_help"
	aiSettingsTool = "app_settings"
	// aiHelpMost is how much of the guides one answer has, aiHelpSections how
	// many parts of them, and aiHelpKeys how many shortcuts.
	aiHelpMost     = 12_000
	aiHelpSections = 5
	aiHelpKeys     = 20
)

func aiAppTools() []agentAction {
	return []agentAction{
		{
			name: aiHelpTool, reads: true, limit: agentReadLimit, run: aiHelpAction,
			help: "How something is done in lazygitGo: the parts of its guide with these words, and the keyboard shortcuts as the user has them. Use it before you explain a feature, button or key of the app.",
			input: agentInput(nil, map[string]any{
				"words": agentText("A few words, best in English, such as: undo discarded lines. The list of contents if left out."),
			}),
		},
		{
			name: aiSettingsTool, reads: true, limit: agentReadLimit, run: aiSettingsAction,
			help: "How lazygitGo is set up now: version, whether MCP is on and what agents may do, the AI models, and the settings with the page each is on. You cannot change them.",
			input: agentInput(nil, map[string]any{
				"search": agentText("Words of the setting, such as font size. All if left out."),
			}),
		},
	}
}

// aiHelpSection is a part of a guide. other is the same in English, where text
// is in the user's language.
type aiHelpSection struct {
	title, text, other string
}

// guideSections cuts a guide at its headings.
func guideSections(guide string) []aiHelpSection {
	var sections []aiHelpSection
	chapter, fenced := "", false
	for _, line := range strings.Split(strings.ReplaceAll(guide, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		title, isChapter := strings.CutPrefix(line, "## ")
		if section, ok := strings.CutPrefix(line, "### "); ok && !fenced {
			sections = append(sections, aiHelpSection{title: chapter + " > " + strings.TrimSpace(section)})
			continue
		} else if isChapter && !fenced {
			chapter = strings.TrimSpace(title)
			sections = append(sections, aiHelpSection{title: chapter})
			continue
		}
		if len(sections) > 0 {
			sections[len(sections)-1].text += line + "\n"
		}
	}
	return sections
}

var aiLongGuide = sync.OnceValue(func() []aiHelpSection {
	return slices.DeleteFunc(guideSections(docs.Guide), func(section aiHelpSection) bool {
		// These are for who builds the app.
		return strings.HasPrefix(section.title, "Development") || strings.HasPrefix(section.title, "Publishing")
	})
})

// aiGuides are the parts of all guides: the short one in the user's language,
// and the long one, which is in English only.
func aiGuides(language string) []aiHelpSection {
	read := func(language string) []aiHelpSection {
		source, _ := documentationFiles.ReadFile("docs/" + language + ".md")
		return guideSections(string(source))
	}
	short := read("en")
	// Every language has the same parts in the same order.
	if local := read(language); language != "en" && len(local) == len(short) {
		for i := range short {
			short[i] = aiHelpSection{local[i].title, local[i].text, short[i].title + "\n" + short[i].text}
		}
	}
	return append(short, slices.DeleteFunc(slices.Clone(aiLongGuide()), func(section aiHelpSection) bool { return strings.TrimSpace(section.text) == "" })...)
}

// score is how well a section fits the words: each of them counts, most in the
// title, so that one word said often does not outweigh the others.
func (section aiHelpSection) score(words []string) (score int) {
	other, rest, _ := strings.Cut(section.other, "\n")
	title, text := strings.ToLower(section.title+" "+other), strings.ToLower(section.text+rest)
	for _, word := range words {
		if strings.Contains(title, word) {
			score += 8
		}
		if count := strings.Count(text, word); count > 0 {
			score += 4 + min(count, 3)
		}
	}
	return score
}

// aiHelpCommon say nothing about what is looked for.
var aiHelpCommon = []string{"the", "a", "an", "to", "in", "on", "of", "for", "and", "or", "is", "how", "do", "i", "my", "with", "lazygitgo", "app"}

func aiHelpWords(text string) []string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return strings.ContainsRune(" \t\r\n,.;:?!\"'()", r) })
	return slices.DeleteFunc(words, func(word string) bool { return slices.Contains(aiHelpCommon, word) })
}

// findHelp is the best of the guides for the words, as Markdown.
func findHelp(sections []aiHelpSection, words []string) string {
	type hit struct{ at, score int }
	var hits []hit
	for i, section := range sections {
		if score := section.score(words); score > 0 {
			hits = append(hits, hit{i, score})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Compare(b.score, a.score) })
	var text strings.Builder
	for _, hit := range hits[:min(len(hits), aiHelpSections)] {
		part := "### " + sections[hit.at].title + "\n" + strings.TrimSpace(sections[hit.at].text) + "\n\n"
		if text.Len() > 0 && text.Len()+len(part) > aiHelpMost {
			continue
		}
		text.WriteString(aiCut(part, aiHelpMost))
	}
	return text.String()
}

func aiHelpAction(c *agentCall) (any, error) {
	var args struct{ Words string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	words := aiHelpWords(args.Words)
	language := ""
	var groups []keyBindingGroup
	if err := c.onMain(func() error {
		a, err := c.settingsApp()
		if err != nil {
			return err
		}
		language = normalizeLanguage(a.settings.Language)
		groups = append(keyBindingGroupsFor(a.keyResolution(), a.settings.CustomCommands), a.editorShortcutHelpGroup())
		return nil
	}); err != nil {
		return nil, err
	}
	sections := aiGuides(language)
	if len(words) == 0 {
		var text strings.Builder
		text.WriteString("The parts of the guide. Ask with words of one to read it.\n")
		for _, section := range sections {
			text.WriteString("- " + section.title + "\n")
		}
		return text.String(), nil
	}
	text := findHelp(sections, words)
	if keys := findKeys(groups, words); keys != "" {
		text += "### Keyboard shortcuts, as they are set now\n" + keys + "They are changed in Settings > Commands.\n"
	}
	if text == "" {
		return "The guide says nothing about that. Try other words, or ask without words for its contents. Do not make up a feature.", nil
	}
	return text, nil
}

// findKeys are the shortcuts that most of the words fit.
func findKeys(groups []keyBindingGroup, words []string) string {
	type hit struct {
		line  string
		score int
	}
	var hits []hit
	best := 0
	for _, group := range groups {
		for _, binding := range group.bindings {
			about := strings.ToLower(strings.Join([]string{group.title, binding.label, binding.keys, tr(binding.label)}, " "))
			score := 0
			for _, word := range words {
				if strings.Contains(about, word) {
					score++
				}
			}
			if score == 0 {
				continue
			}
			best = max(best, score)
			keys := cmp.Or(binding.keys, "no key")
			hits = append(hits, hit{fmt.Sprintf("- %s: %s (%s)\n", tr(binding.label), keys, tr(group.title)), score})
		}
	}
	var text strings.Builder
	count := 0
	for _, hit := range hits {
		if hit.score == best && count < aiHelpKeys {
			text.WriteString(hit.line)
			count++
		}
	}
	return text.String()
}

// aiSetting is a setting as a chat is told of it. One without a value is only
// named: it may hold something private.
type aiSetting struct {
	Label   string `json:"label"`
	Page    string `json:"page"`
	Value   any    `json:"value,omitempty"`
	Changed bool   `json:"changed_from_default,omitempty"`
	Help    string `json:"help,omitempty"`
}

type aiAppState struct {
	Version  string      `json:"version"`
	System   string      `json:"system"`
	MCP      aiMCPState  `json:"mcp"`
	Models   []string    `json:"ai_models"`
	Chats    int         `json:"ai_chats_kept_at_most"`
	AtOnce   int         `json:"ai_answers_at_once"`
	Journal  string      `json:"safety_journal"`
	Settings []aiSetting `json:"settings"`
	Note     string      `json:"note"`
}

type aiMCPState struct {
	On        bool   `json:"on"`
	Logs      bool   `json:"agents_may_read_the_command_log"`
	Selection bool   `json:"agents_may_see_the_selection"`
	Workbench bool   `json:"agents_and_chats_may_search_the_workbench"`
	Where     string `json:"where"`
}

func aiSettingsAction(c *agentCall) (any, error) {
	var args struct{ Search string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	words := strings.Fields(strings.ToLower(args.Search))
	result := &aiAppState{
		System: runtime.GOOS + "/" + runtime.GOARCH, Models: []string{}, Settings: []aiSetting{},
		Note: "page is the page of Settings that a setting is on; show_page opens it. A setting without a value is not told to you.",
	}
	return result, c.onMain(func() error {
		settings := *c.shell.currentSettings()
		result.Version = cmp.Or(mygo.App.Version(), "a build without one")
		result.MCP = aiMCPState{settings.AgentControl, settings.AgentLogs, settings.AgentSelection, settings.AgentWorkbench, tr("MCP") + ", at the bottom of Home"}
		for _, service := range settings.AIServices {
			for _, model := range service.Models {
				result.Models = append(result.Models, service.Name+": "+cmp.Or(model.Name, model.ID))
			}
		}
		result.Chats, result.AtOnce, result.Journal = aiChatLimit(settings), aiAnswerLimit(settings), safetyLevelName(settings.safetyLevel())
		changed := settingsChangedLabels(settings)
		told := map[string]bool{}
		for _, one := range agentSettings {
			told[one.label] = true
			about := strings.ToLower(strings.Join([]string{one.key, one.label, one.help, settingsSearchKeywords[one.label], tr(one.label)}, " "))
			if slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(about, word) }) {
				continue
			}
			result.Settings = append(result.Settings, aiSetting{tr(one.label), aiSettingPage(one.label), one.value(settings), changed[one.label], one.help})
		}
		for _, option := range settingsSearchMatches(args.Search, false) {
			if told[option.label] || len(result.Settings) >= 80 {
				continue
			}
			told[option.label] = true
			result.Settings = append(result.Settings, aiSetting{Label: tr(option.label), Page: tr(settingsPageTitle(option.page)), Changed: changed[option.label], Help: option.hint})
		}
		if len(result.Settings) == 0 {
			result.Note = "No setting matches. Try fewer or other words; do not make one up."
		}
		return nil
	})
}

// aiSettingPage is the page of Settings with this setting.
func aiSettingPage(label string) string {
	for _, option := range settingsSearchCatalog {
		if option.label == label {
			return tr(settingsPageTitle(option.page))
		}
	}
	return ""
}

package app

import (
	"cmp"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// aiAbility is something a chat can do, with a question that shows it.
type aiAbility struct {
	icon      *ui.SVG
	what, ask string
}

// aiAbilities are the three that a new chat shows: what it does in its repository,
// or across all of them. The rest is in aiTopics.
func (sh *shell) aiAbilities(chat *aiChat) []aiAbility {
	if aiTalksOnly(chat, *sh.currentSettings()) {
		return []aiAbility{{fileBracesIcon, tr("Understand the code"), tr("Explain the lines I selected")}}
	}
	if chat.Repo != "" {
		return []aiAbility{
			{fileBracesIcon, tr("Explain the code and its history"), tr("How does this project start, and where?")},
			{changesIcon, tr("Check your changes"), tr("Are there mistakes in my uncommitted changes?")},
			{pullRequestIcon, tr("Pull requests, issues and CI"), tr("Why did CI fail?")},
		}
	}
	open := tr("Show me the commit graph")
	if name := sh.aiOtherRepository(""); name != "" {
		open = trf("Open the branches of %s", name)
	}
	return []aiAbility{
		{folderIcon, tr("Open any repository or page"), open},
		{terminalIcon, tr("Keep track of your agents"), tr("Who is waiting for me, and what did they change?")},
		{workbenchIcon, tr("Fill the Workbench"), tr("Add all repositories in ~/work to the Workbench")},
	}
}

// aiOtherRepository is the name of a repository to open for example.
func (sh *shell) aiOtherRepository(but string) string {
	a := sh.activeApp()
	if a == nil {
		return ""
	}
	for _, one := range a.recentRepositories {
		if !one.EditorOnly && cleanRecentPath(one.Path) != cleanRecentPath(but) {
			return cmp.Or(one.Name, repoName(one.Path))
		}
	}
	return ""
}

func (sh *shell) aiGuide(chat *aiChat) {
	// As wide as its longest line, and in the middle as a whole.
	ui.Column().Label(tr("What it can do")).Style(s.MaxWidth(s.Percent(100)), s.Gap(1), s.Padding(4, 0, 0)).Children(func() {
		for _, one := range sh.aiAbilities(chat) {
			row := navButtonBase().Label(trf("Put this question in the field: %s", one.ask)).OnClick(handler(func() { sh.tryAIQuestion(chat, one.ask) }))
			row.Style(s.Align(s.Center), s.Justify(s.Start), s.Gap(11), s.Padding(5, 10), cockpitRadius(1), s.Hover(s.Background(s.Palette.SurfaceHover)))
			row.Children(func() {
				ui.Icon(one.icon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent), s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(one.what).Style(s.SingleLine(true), s.FontWeight(s.Medium))
					agentMuted(one.ask).Style(s.SingleLine(true)).TooltipTruncated()
				})
			})
		}
		if aiTalksOnly(chat, *sh.currentSettings()) {
			mutedNote(tr("This model can only chat. To have it look into your files, choose one that can use tools.")).Style(s.Padding(4, 10), s.TextColor(s.Palette.Warning))
		}
		all := navButtonBase().Label(tr("Everything it can do")).OnClick(handler(sh.openAIGuide))
		all.Style(s.Align(s.Center), s.Justify(s.Start), s.Gap(11), s.Padding(7, 10), cockpitRadius(1), s.TextColor(s.Palette.Accent), s.Hover(s.Background(s.Palette.SurfaceHover)))
		all.Children(func() {
			ui.Icon(hintIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Text(tr("Everything it can do")).Style(s.Grow(1), s.FontWeight(s.Medium), s.TextColor(s.Palette.Accent))
			ui.Icon(chevronRightIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.NoShrink(true))
		})
	})
}

// tryAIQuestion puts a question into the field, and never in place of what the
// user wrote there.
func (sh *shell) tryAIQuestion(chat *aiChat, question string) {
	draft := strings.TrimSpace(chat.draft)
	if draft != "" && draft != sh.ai.view.tried {
		question = draft + "\n" + question
	}
	chat.draft, sh.ai.view.tried = question, question
	sh.ai.view.focus++
}

// aiQuestion is a question to try, and the tools that an answer to it takes.
type aiQuestion struct {
	ask   string
	tools []string
}

type aiTopic struct {
	icon      *ui.SVG
	title     string
	questions []aiQuestion
}

// aiTopics are all that a chat can do. A test sees to it that every tool a chat
// has is in here.
func (sh *shell) aiTopics(chat *aiChat) []aiTopic {
	open, beside := tr("Show me the branches"), tr("Show this repository beside my terminals")
	if name := sh.aiOtherRepository(chat.Repo); name != "" {
		open, beside = trf("Open the branches of %s", name), trf("Show %s beside my terminals", name)
	}
	return []aiTopic{
		{fileBracesIcon, tr("Understand the code"), []aiQuestion{
			{tr("How does this project start, and where?"), []string{"list_files", "read_file"}},
			{tr("Explain this file step by step"), []string{"read_file"}},
			{tr("Explain the lines I selected"), nil},
			{tr("Where are errors handled in this project?"), []string{"search_code"}},
			{tr("Where is this function used?"), []string{"search_code"}},
			{tr("Where would I begin to add a feature?"), []string{"search_code", "read_file"}},
			{tr("What do the notes on the code say?"), []string{"list_annotations"}},
		}},
		{changesIcon, tr("Changes and branches"), []aiQuestion{
			{tr("Sum up my uncommitted changes"), []string{"git_status", "read_diff"}},
			{tr("Are there mistakes in my uncommitted changes?"), []string{"git_status", "read_diff"}},
			{tr("Is what I staged ready to commit?"), []string{"read_diff"}},
			{tr("Write a commit message for my changes"), []string{"read_diff"}},
			{tr("What does the last commit do?"), []string{"read_commit"}},
			{tr("How does this branch differ from main?"), []string{"list_commits", "read_diff"}},
			{tr("Write the text of a pull request for this branch"), []string{"list_commits", "read_diff"}},
			{tr("Fetch from the remotes, then tell me what is new"), []string{aiFetchTool, "list_branches", "list_commits"}},
			{tr("Which branches are not merged yet?"), []string{"list_branches"}},
			{tr("Which branches are not pushed yet?"), []string{"list_branches"}},
			{tr("Which branches can I delete?"), []string{"list_branches"}},
		}},
		{historyIcon, tr("Search the history"), []aiQuestion{
			{tr("What changed in the last week?"), []string{"list_commits"}},
			{tr("Who works on this project, and on what?"), []string{"list_commits"}},
			{tr("Who last changed the lines I selected, and why?"), []string{"blame_lines"}},
			{tr("Which commit brought in this code?"), []string{"search_history"}},
			{tr("Which commit removed this function?"), []string{"search_history"}},
			{tr("How did this file change over time?"), []string{"list_commits", "read_commit"}},
			{tr("What was in this file before the last commit?"), []string{"read_file"}},
			{tr("Find the commits that mention a word"), []string{"list_commits"}},
			{tr("Write release notes from this month's commits"), []string{"list_commits"}},
			{tr("What does the Safety Journal have to go back to?"), []string{"list_journal"}},
		}},
		{pullRequestIcon, tr("Pull requests, issues and CI"), []aiQuestion{
			{tr("Why did CI fail?"), []string{"get_commit_checks", "get_check_log"}},
			{tr("Did CI pass on main?"), []string{"get_commit_checks"}},
			{tr("Which pull requests are open?"), []string{"search_change_requests"}},
			{tr("Which pull requests are mine?"), []string{"search_change_requests"}},
			{tr("Sum up the latest pull request"), []string{"get_change_request"}},
			{tr("What is still to do in the latest pull request?"), []string{"get_change_request"}},
			{tr("Which issues are open, and what are they about?"), []string{"search_issues", "get_issue"}},
			{tr("Sum up the latest issue and its comments"), []string{"search_issues", "get_issue"}},
			{tr("Where in the code is the latest issue to be fixed?"), []string{"get_issue", "search_code"}},
		}},
		{eyeIcon, tr("Go to a page"), []aiQuestion{
			{open, []string{aiOpenTool, aiPanelTool, "show_page"}},
			{tr("Show me the commit graph"), []string{"show_graph"}},
			{tr("Open the last commit"), []string{"show_commit"}},
			{tr("Open my uncommitted changes"), []string{"show_changes"}},
			{tr("Show me my conflicts"), []string{"show_conflicts"}},
			{tr("Compare this branch with main"), []string{"show_compare"}},
			{tr("Open the file where the app starts"), []string{"show_file"}},
			{tr("Open the history of this file"), []string{"show_file_history"}},
			{tr("Open the history of the lines I selected"), []string{"show_file_history"}},
			{tr("Open the latest pull request"), []string{"show_change_request"}},
			{tr("Open the latest issue"), []string{"show_issue"}},
			{tr("Open my stashes"), []string{"show_page"}},
			{tr("Open the worktrees"), []string{"show_page"}},
			{tr("Open the pull request inbox"), []string{"show_page"}},
			{tr("Open the settings of the terminal"), []string{"show_page"}},
		}},
		{folderIcon, tr("All your repositories"), []aiQuestion{
			{tr("Which repositories do I have?"), []string{aiFindTool}},
			{beside, []string{aiPanelTool}},
			{tr("Have the panel follow my terminals again"), []string{aiPanelTool}},
		}},
		{workbenchIcon, tr("Workbench"), []aiQuestion{
			{tr("Add all repositories in ~/work to the Workbench"), []string{aiScanTool}},
			{tr("Which repositories have uncommitted changes?"), []string{"search_workbench"}},
			{tr("Which repositories are behind their remote?"), []string{"search_workbench"}},
			{tr("Which repositories were active in the last month?"), []string{"search_workbench"}},
			{tr("Which repository has this branch?"), []string{"search_workbench"}},
			{tr("Which branches are only on this computer?"), []string{"search_workbench"}},
			{tr("Which branches were deleted on the remote?"), []string{"search_workbench"}},
			{tr("What did I do this week, in all repositories?"), []string{"list_recent_commits"}},
			{tr("Which repository did I last commit in?"), []string{"list_recent_commits"}},
			{tr("Show me the repositories with work to push"), []string{"show_workbench"}},
		}},
		{terminalIcon, tr("Coding agents"), []aiQuestion{
			{tr("Who is waiting for me?"), []string{aiAgentsTool}},
			{tr("What is each agent working on?"), []string{aiAgentsTool}},
			{tr("Which agents are done?"), []string{aiAgentsTool}},
			{tr("Take me to the agent that waits for me"), []string{aiGoAgentTool}},
			{tr("What did the agent change, and is it right?"), []string{aiAgentWorkTool}},
			{tr("Which Git commands did the agent run?"), []string{aiAgentWorkTool}},
		}},
		{languageServerOnlineIcon, tr("Language servers"), []aiQuestion{
			{tr("Which language servers does this project need, and which are missing?"), []string{aiServersTool}},
			{tr("Why is there no completion in this file?"), []string{aiServersTool}},
			{tr("Install the language server for TypeScript"), []string{aiServerChangeTool}},
			{tr("Turn off the language servers I do not need"), []string{aiServersTool, aiServerChangeTool}},
			{tr("Remove the language server for Python"), []string{aiServerChangeTool}},
		}},
		{keyboardIcon, tr("How to use lazygitGo"), []aiQuestion{
			{tr("How do I resolve a conflict here?"), []string{aiHelpTool}},
			{tr("How do I undo my last commit?"), []string{aiHelpTool, "list_journal"}},
			{tr("Which key opens the Command Palette?"), []string{aiHelpTool}},
			{tr("Which settings are there for the terminal?"), []string{aiSettingsTool}},
			{tr("Is MCP on?"), []string{aiSettingsTool}},
			{tr("Which version of lazygitGo do I have?"), []string{aiSettingsTool}},
		}},
		{hintIcon, tr("When something goes wrong"), []aiQuestion{
			{tr("Why did my last push fail?"), []string{"get_command_log", "get_app_errors"}},
			{tr("Which errors did the app show?"), []string{"get_app_errors"}},
			{tr("Which Git commands were slow?"), []string{"get_command_log"}},
			{tr("Which hooks does this repository have?"), []string{"list_hooks"}},
			{tr("Did my hooks pass?"), []string{"get_hook_runs"}},
			{tr("Did the app crash?"), []string{"get_diagnostics"}},
			{tr("How much memory does the app use?"), []string{"get_resource_usage"}},
			{tr("Is this repository healthy?"), []string{"get_repository_health"}},
			{tr("Which large files make this repository slow?"), []string{"get_repository_health"}},
		}},
	}
}

// aiTalksOnly says that the model of a chat was found to use no tools.
func aiTalksOnly(chat *aiChat, settings appSettings) bool {
	_, model, _, ok := aiModelFor(chat, settings)
	return ok && model.Tested == aiChatOnly
}

// What keeps a chat from answering a question.
const (
	aiLacksNothing = iota
	aiLacksTools
	aiLacksSetting
	aiLacksGeneral
)

// aiMissing is what keeps a chat from answering a question now, in a few words and
// then in full.
func aiMissing(chat *aiChat, settings appSettings, question aiQuestion) (lacks int, short, full string) {
	if len(question.tools) > 0 && aiTalksOnly(chat, settings) {
		return aiLacksTools, tr("Needs a model with tools"), tr("This model can only chat. To have it look into your files, choose one that can use tools.")
	}
	has := aiTools(chat, settings)
	for _, name := range question.tools {
		if slices.ContainsFunc(has, func(one aiTool) bool { return one.name == name }) {
			continue
		}
		if action, _ := aiActionByName(name); action.group == agentGroupLogs || !settings.AgentWorkbench {
			return aiLacksSetting, tr("Off in Settings"), trf("Turn on “%s” in Settings first.", tr(aiSwitchFor(question)))
		}
		return aiLacksGeneral, tr("Only in a General chat"), tr("Begins a General chat with this question")
	}
	return aiLacksNothing, "", ""
}

// aiSwitchFor is the setting that a question which is off waits for.
func aiSwitchFor(question aiQuestion) string {
	for _, name := range question.tools {
		if action, _ := aiActionByName(name); action.group == agentGroupLogs {
			return "Let them read the command log"
		}
	}
	return "Let agents and AI chats search the Workbench"
}

// askFromAIGuide puts a question of the list into the field, or leads to what it
// still needs: sent without that, it would only be refused.
func (sh *shell) askFromAIGuide(chat *aiChat, question aiQuestion) {
	lacks, _, _ := aiMissing(chat, *sh.currentSettings(), question)
	sh.closeAIGuide()
	switch lacks {
	case aiLacksTools:
		sh.openAISettings()
		return
	case aiLacksSetting:
		if a := sh.activeApp(); a != nil {
			a.openSettings()
			a.openSettingsSection(settingsPageTerminal)
			seekSetting(aiSwitchFor(question))
		}
		return
	case aiLacksGeneral:
		chat = sh.newAIChat("")
		if len(chat.Entries) == 0 {
			chat.Repo, chat.chosen = "", true
		}
	}
	sh.tryAIQuestion(chat, question.ask)
}

func (sh *shell) openAIGuide() { sh.ai.view.guide, sh.ai.view.guideQuery = true, "" }

func (sh *shell) closeAIGuide() {
	sh.ai.view.guide = false
	sh.ai.view.focus++ // the keyboard goes back to the field
}

// guideShown says that the list of all it can do covers the chat.
func (v *aiChatView) guideShown() bool { return v.guide && v.shown() }

// aiGuideOpen says that the window of this page shows that list.
func (a *app) aiGuideOpen() bool { sh := a.shell(); return sh != nil && sh.ai.view.guideShown() }

// aiGuideDialog lists all that a chat can do, over the chat.
func (sh *shell) aiGuideDialog() {
	ui.DynamicOn(live(func() bool { return sh.ai.view.guideShown() && sh.ai.current != nil && sh.activeApp() != nil }), func(shown bool) {
		if !shown {
			return
		}
		a, chat := sh.activeApp(), sh.ai.current
		a.actionDialog(func() bool { return sh.ai.view.guideShown() }, 900, "Everything it can do", sh.closeAIGuide, func(panel, _ ui.Element) {
			a.dialogHeader(hintIcon, tr("Everything it can do"), func() string {
				return tr("Click a question to put it in the field. Ask in your own words, in any language.")
			}, "Close what it can do", sh.closeAIGuide)
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(10), s.Padding(9, 14), cockpitRadius(2), tintedChip(s.Palette.Success, 0.08, 0.3)).Children(func() {
				ui.Icon(lockIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Success), s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(tr("Read-only: nothing changes unless you press a button for it.")).Style(s.FontWeight(s.Bold))
					agentMuted(tr("It reads, explains and opens pages. It fetches, or changes language servers, only when you press the button it gives you. Committing, pulling, pushing, or adding repositories to the Workbench is up to you."))
				})
			})
			v := &sh.ai.view
			cards := sh.aiGuideCards(chat)
			found := func() []aiGuideCard { return findInAIGuide(cards, v.guideQuery) }
			panel.Style(s.Height(820))
			search := searchField(bind(&v.guideQuery)).Placeholder(tr("Search what it can do"))
			search.AutoFocus()
			search.OnSubmit(handler(func() {
				if strings.TrimSpace(v.guideQuery) == "" {
					return
				}
				// The first that can be asked now: Enter leads to no settings.
				for _, card := range found() {
					for _, row := range card.rows {
						if row.short == "" {
							sh.askFromAIGuide(chat, row.aiQuestion)
							return
						}
					}
				}
			}))
			recordedField(search.Element).Label(tr("Search what it can do")).Style(s.Width(s.Fill), s.NoShrink(true))
			ui.DynamicOn(live(func() string { return strings.TrimSpace(v.guideQuery) }), func(query string) {
				found := found()
				if len(found) == 0 {
					listSearchEmpty("Nothing in this list matches. You can still ask it in your own words.")
					return
				}
				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(0)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start), s.NoShrink(true)).Children(func() {
						for _, side := range aiGuideColumns(found) {
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(12)).Children(func() {
								for _, card := range side {
									sh.aiTopicCard(chat, card, query)
								}
							})
						}
					})
				})
			})
		})
	})
}

// aiGuideRow is a question of the list with what it lacks, in a few words and in
// full, "" for nothing.
type aiGuideRow struct {
	aiQuestion
	short, full string
}

type aiGuideCard struct {
	icon  *ui.SVG
	title string
	rows  []aiGuideRow
}

// aiGuideCards are the topics with what each question lacks now. That takes a while
// to find out for all of them, so the list does it once and not for every key.
func (sh *shell) aiGuideCards(chat *aiChat) []aiGuideCard {
	settings := *sh.currentSettings()
	var cards []aiGuideCard
	for _, topic := range sh.aiTopics(chat) {
		card := aiGuideCard{icon: topic.icon, title: topic.title}
		for _, one := range topic.questions {
			_, short, full := aiMissing(chat, settings, one)
			card.rows = append(card.rows, aiGuideRow{one, short, full})
		}
		cards = append(cards, card)
	}
	return cards
}

// findInAIGuide leaves the questions that have all words of the query, with those of
// their topic.
func findInAIGuide(cards []aiGuideCard, query string) []aiGuideCard {
	var found []aiGuideCard
	for _, card := range cards {
		card.rows = slices.DeleteFunc(slices.Clone(card.rows), func(row aiGuideRow) bool { return !containsWords(card.title+"\n"+row.ask, query) })
		if len(card.rows) > 0 {
			found = append(found, card)
		}
	}
	return found
}

// aiGuideColumns puts each card into the column that is shorter so far.
func aiGuideColumns(cards []aiGuideCard) (sides [2][]aiGuideCard) {
	var tall [2]int
	for _, card := range cards {
		side := 0
		if tall[1] < tall[0] {
			side = 1
		}
		sides[side] = append(sides[side], card)
		tall[side] += len(card.rows) + 2 // with its title and edges
	}
	return sides
}

// wordsHighlighted is a text with each word of a search marked in it.
func wordsHighlighted(text, query string, color s.Color) ui.Element {
	var spans []ui.Span
	words := strings.Fields(query)
	for text != "" {
		from, to := len(text), len(text)
		for _, word := range words {
			if start, end, ok := nextCommandHighlightMatch(text, word); ok && (start < from || start == from && end > to) {
				from, to = start, end
			}
		}
		if from > 0 {
			spans = append(spans, ui.Span{Text: text[:from], Style: s.TextColor(color)})
		}
		if to > from {
			spans = append(spans, ui.Span{Text: text[from:to], Style: s.Of(s.Background(s.Palette.Accent.Alpha(0.28)), s.TextColor(s.Palette.Text))})
		}
		text = text[to:]
	}
	return ui.RichText(func() { ui.Spans(spans) })
}

func (sh *shell) aiTopicCard(chat *aiChat, card aiGuideCard, query string) {
	ui.Column().Label(card.title).Style(agentCardStyle(), s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(9), s.Padding(0, 0, 4)).Children(func() {
			ui.Icon(card.icon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			wordsHighlighted(card.title, query, s.Palette.Text).Style(s.FontWeight(s.Bold))
		})
		for _, one := range card.rows {
			label := trf("Put this question in the field: %s", one.ask)
			if one.short != "" {
				label = one.short + ": " + one.ask
			}
			row := navButtonBase().Label(label).OnClick(handler(func() { sh.askFromAIGuide(chat, one.aiQuestion) }))
			row.Style(s.Align(s.Center), s.Justify(s.Start), s.Gap(8), s.Padding(4, 8), s.Margin(0, -8), cockpitRadius(1), s.Hover(s.Background(s.Palette.SurfaceHover)))
			if one.full != "" {
				row.Tooltip(one.full)
			}
			row.Children(func() {
				color := s.Palette.Text
				if one.short != "" {
					color = s.Palette.TextMuted
				}
				wordsHighlighted(one.ask, query, color).Style(s.Grow(1), s.MinWidth(0))
				if one.short != "" {
					agentMuted(one.short).Style(s.NoShrink(true), s.SingleLine(true))
					ui.Icon(chevronRightIcon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				}
			})
		}
	})
}

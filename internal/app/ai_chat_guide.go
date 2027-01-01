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
	open := tr("Show me the branches")
	if name := sh.aiOtherRepository(chat.Repo); name != "" {
		open = trf("Open the branches of %s", name)
	}
	return []aiTopic{
		{fileBracesIcon, tr("Understand the code"), []aiQuestion{
			{tr("How does this project start, and where?"), []string{"list_files", "read_file"}},
			{tr("Where are errors handled in this project?"), []string{"search_code"}},
			{tr("Explain the lines I selected"), []string{"read_file"}},
			{tr("What do the notes on the code say?"), []string{"list_annotations"}},
		}},
		{changesIcon, tr("Changes and branches"), []aiQuestion{
			{tr("Are there mistakes in my uncommitted changes?"), []string{"git_status", "read_diff"}},
			{tr("Write a commit message for my changes"), []string{"read_diff"}},
			{tr("What does the last commit do?"), []string{"read_commit"}},
			{tr("Which branches are not merged yet?"), []string{"list_branches"}},
		}},
		{historyIcon, tr("Search the history"), []aiQuestion{
			{tr("What changed in the last week?"), []string{"list_commits"}},
			{tr("Who last changed the lines I selected, and why?"), []string{"blame_lines"}},
			{tr("Which commit removed this function?"), []string{"search_history"}},
			{tr("What does the Safety Journal have to go back to?"), []string{"list_journal"}},
		}},
		{pullRequestIcon, tr("Pull requests, issues and CI"), []aiQuestion{
			{tr("Why did CI fail?"), []string{"get_commit_checks", "get_check_log"}},
			{tr("Which pull requests are open?"), []string{"search_change_requests"}},
			{tr("What is still to do in the latest pull request?"), []string{"get_change_request"}},
			{tr("Which issues are open, and what are they about?"), []string{"search_issues", "get_issue"}},
		}},
		{eyeIcon, tr("Go to a page"), []aiQuestion{
			{open, []string{aiOpenTool, aiPanelTool, "show_page"}},
			{tr("Show me the commit graph"), []string{"show_graph", "show_commit"}},
			{tr("Compare this branch with main"), []string{"show_compare"}},
			{tr("Open the history of this file"), []string{"show_file_history", "show_file"}},
			{tr("Show me my conflicts"), []string{"show_conflicts", "show_changes"}},
			{tr("Open the latest pull request"), []string{"show_change_request", "show_issue"}},
		}},
		{workbenchIcon, tr("All your repositories"), []aiQuestion{
			{tr("Which repositories do I have?"), []string{aiFindTool}},
			{tr("Add all repositories in ~/work to the Workbench"), []string{aiScanTool}},
			{tr("Which repository did I last commit in?"), []string{"list_recent_commits"}},
			{tr("Which repositories have uncommitted changes?"), []string{"search_workbench", "show_workbench"}},
		}},
		{terminalIcon, tr("Coding agents"), []aiQuestion{
			{tr("Who is waiting for me?"), []string{aiAgentsTool}},
			{tr("Take me to the agent that waits for me"), []string{aiGoAgentTool}},
			{tr("What did the agent change, and is it right?"), []string{aiAgentWorkTool}},
		}},
		{languageServerOnlineIcon, tr("Language servers"), []aiQuestion{
			{tr("Which language servers does this project need, and which are missing?"), []string{aiServersTool}},
			{tr("Install the language server for TypeScript"), []string{aiServerChangeTool}},
			{tr("Turn off the language servers I do not need here"), []string{aiServersTool, aiServerChangeTool}},
		}},
		{settingsIcon, tr("lazygitGo itself"), []aiQuestion{
			{tr("How do I resolve a conflict here?"), []string{aiHelpTool}},
			{tr("Is MCP on?"), []string{aiSettingsTool}},
			{tr("Which hooks does this repository have?"), []string{"list_hooks"}},
			{tr("Did my hooks pass?"), []string{"get_hook_runs"}},
			{tr("Why did my last push fail?"), []string{"get_command_log", "get_app_errors"}},
			{tr("How much memory does the app use?"), []string{"get_resource_usage", "get_diagnostics"}},
			{tr("Is this repository healthy?"), []string{"get_repository_health"}},
		}},
	}
}

// aiMissing says in a few words, and then in full, why a chat cannot answer a
// question now, "" if it can.
func aiMissing(chat *aiChat, settings appSettings, question aiQuestion) (short, full string) {
	has := aiTools(chat, settings)
	for _, name := range question.tools {
		if slices.ContainsFunc(has, func(one aiTool) bool { return one.name == name }) {
			continue
		}
		action, _ := aiActionByName(name)
		switch {
		case action.group == agentGroupLogs:
			return tr("Off in Settings"), trf("Turn on “%s” in Settings first.", tr("Let them read the command log"))
		case chat.Repo != "":
			return tr("Only in a General chat"), tr("Only in a General chat")
		}
		return tr("Off in Settings"), trf("Turn on “%s” in Settings first.", tr("Let agents and AI chats search the Workbench"))
	}
	return "", ""
}

func (sh *shell) openAIGuide() { sh.ai.view.guide = true }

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
					agentMuted(tr("It reads, explains and opens pages. Language servers change when you press the button it gives you. Committing, pushing, or adding repositories to the Workbench is up to you."))
				})
			})
			topics := sh.aiTopics(chat)
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start), s.NoShrink(true)).Children(func() {
					for side := range 2 {
						ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(12)).Children(func() {
							for i := side; i < len(topics); i += 2 {
								sh.aiTopicCard(chat, topics[i])
							}
						})
					}
				})
			})
		})
	})
}

func (sh *shell) aiTopicCard(chat *aiChat, topic aiTopic) {
	ui.Column().Label(topic.title).Style(agentCardStyle(), s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(9), s.Padding(0, 0, 4)).Children(func() {
			ui.Icon(topic.icon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Text(topic.title).Style(s.FontWeight(s.Bold), s.SingleLine(true))
		})
		for _, one := range topic.questions {
			short, full := aiMissing(chat, *sh.currentSettings(), one)
			row := navButtonBase().Label(trf("Put this question in the field: %s", one.ask)).OnClick(handler(func() {
				sh.tryAIQuestion(chat, one.ask)
				sh.closeAIGuide()
			}))
			row.Style(s.Align(s.Center), s.Justify(s.Start), s.Gap(8), s.Padding(4, 8), s.Margin(0, -8), cockpitRadius(1), s.Hover(s.Background(s.Palette.SurfaceHover)))
			if full != "" {
				row.Tooltip(full)
			}
			row.Children(func() {
				text := ui.Text(one.ask).Style(s.Grow(1), s.MinWidth(0))
				if short != "" {
					text.Style(s.TextColor(s.Palette.TextMuted))
					agentMuted(short).Style(s.NoShrink(true), s.SingleLine(true))
				}
			})
		}
	})
}

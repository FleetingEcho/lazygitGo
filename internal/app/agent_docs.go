package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// What the tools do, for the user. The help the model gets is another text.

type agentToolGroup struct {
	group, title, note string
	// say is what the user could tell an agent.
	say  string
	icon *ui.SVG
	// leave says what the agent's model gets to read with it, for a part that
	// needs the user's leave (agentPartLeave).
	leave string
}

var agentToolGroups = []agentToolGroup{
	{agentGroupShow, "Open and show", "Goes straight to a commit, a comparison or a pull request", "Open this project in lazygitGo", eyeIcon, ""},
	{agentGroupFind, "Pull requests, issues and CI", "Reads discussions, finds out why checks fail and waits for them", "Why did CI fail?", pullRequestIcon, ""},
	{agentGroupWorkbench, "All your repositories", "Finds which repository has a branch, and your latest commits", "Which repository did I last commit in?", workbenchIcon, "The agent's model gets names, folders, branches, uncommitted file counts, and commit subjects and authors of all your repositories, but no code."},
	{agentGroupPrepare, "Fill in", "Puts text into the form, and you send it", "Write the commit message for me", editIcon, ""},
	{agentGroupAsk, "Ask and review", "Asks you to choose, or to approve its changes", "Let me see the changes before you go on", discussionIcon, ""},
	{agentGroupGuard, "Safeguards", "Tries your hooks and keeps a point to go back to", "Save a checkpoint before you start", hookIcon, ""},
	{agentGroupLogs, "Troubleshooting", "Errors the app showed and the commands it ran", "Why did my last push fail?", logIcon, "The agent's model gets Git commands and their output, without passwords and keys."},
	{agentGroupApp, "Control the app", "Changes settings and lists your open repositories", "Turn on word wrap in the editor", settingsIcon, ""},
	{agentPartSelection, "What you have selected", "Knows what you mean by “this”", "Explain the lines I selected", fileCodeIcon, "The agent's model gets the page, commit, file and lines you have chosen, with the code."},
	{agentGroupTasks, "Long work", "Follows what takes a while, and stops it", "How far is it?", historyIcon, ""},
}

var agentToolWords = map[string]string{
	"open_repository":        "Open a project here, in WSL, over SSH or in a container",
	"show_compare":           "Open a comparison of two branches or commits",
	"show_graph":             "Open the commit graph",
	"show_commit":            "Open a commit, at a file and line",
	"show_changes":           "Open your uncommitted changes",
	"show_conflicts":         "Open the conflicts to resolve",
	"show_file":              "Open a file in the editor",
	"show_file_history":      "Open the history of a file or of some of its lines",
	"show_search":            "Open the history narrowed to matching commits",
	"show_change_request":    "Open a pull or merge request",
	"show_issue":             "Open an issue",
	"show_hosting_list":      "Open the list of pull requests or issues",
	"show_journal_entry":     "Open the safety journal, where actions are undone",
	"show_page":              "Open any other page or setting",
	"switch_folder_panel":    "Show any repository or page beside your terminals",
	"list_terminals":         "List your terminals, and the agents in them that wait for you",
	"show_terminal":          "Go to a terminal, without typing there",
	"search_change_requests": "Search pull or merge requests",
	"search_issues":          "Search issues",
	"get_change_request":     "Read a pull request with its review comments and checks",
	"get_commit_checks":      "Read how CI went for a commit or branch",
	"get_check_log":          "Read why a CI check failed",
	"wait_for_checks":        "Wait until the CI checks are done",
	"get_issue":              "Read an issue and its comments",
	"search_workbench":       "Search the branches and worktrees of all repositories in the Workbench",
	"list_recent_commits":    "List your latest commits in all repositories in the Workbench",
	"show_workbench":         "Open the Workbench with what was searched for",
	"get_command_log":        "Read the Git commands the app ran",
	"get_app_errors":         "Read the errors the app showed",
	"get_hook_runs":          "Read what your hooks found lately",
	"get_diagnostics":        "Read the app's version, crashes and faults",
	"get_resource_usage":     "Read what the app uses memory for",
	"get_repository_health":  "Check a repository for what makes Git slow",
	"get_selection":          "Read what you are looking at and have selected",
	"list_repositories":      "List the open repositories it may use",
	"list_places":            "List the containers, WSL systems and SSH hosts it can open from",
	"list_settings":          "List the settings it may change",
	"set_setting":            "Change a setting, which you can undo",
	"set_safety_journal":     "Change how much is kept for undoing, after asking you",
	"set_hook_enabled":       "Turn a hook on, or off after asking you",
	"list_hooks":             "List the hooks of the app",
	"check_hooks":            "Try the hooks without committing or pushing",
	"create_checkpoint":      "Save your uncommitted work so that you can go back to it",
	"list_journal":           "List what can be undone, and the checkpoints",
	"prepare_commit":         "Fill in the commit message",
	"prepare_change_request": "Fill in a new pull or merge request",
	"prepare_rebase_plan":    "Fill in the rebase editor",
	"prepare_review":         "Write a review of a pull request, with comments on lines",
	"prepare_hook":           "Fill in a new hook",
	"ask_user":               "Ask you a question",
	"ask_user_review":        "Ask you to approve changes or to request others",
	"request_selection":      "Ask you to choose a commit, a file or lines",
	"wait_for_user_action":   "Wait until you have resolved conflicts, committed or pushed",
	"start_tour":             "Walk you through code or changes, step by step",
	"add_annotation":         "Leave a note on lines of code",
	"list_annotations":       "Read the notes on code, yours included",
	"resolve_annotation":     "Mark a note as dealt with",
	"get_task":               "Ask how something that takes long is going",
	"cancel_task":            "Stop something that is still running",
	"list_tasks":             "List what it has under way",
}

// agentToolsOf are the names of a part's tools, "" for all, whose name or words
// have every word looked for.
func agentToolsOf(group, filter string) []string {
	words := strings.Fields(strings.ToLower(filter))
	var names []string
	for _, action := range agentActions() {
		if group != "" && agentPart(action) != group {
			continue
		}
		text := strings.ToLower(action.name + " " + agentToolWords[action.name] + " " + tr(agentToolWords[action.name]))
		if !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) }) {
			names = append(names, action.name)
		}
	}
	return names
}

// agentFlow is something the skill teaches.
type agentFlow struct {
	when  string
	steps []string
}

var agentFlows = []agentFlow{
	{"After changing code", []string{"Asks for your review", "Changes what you noted", "Fills in the message", "You commit"}},
	{"When CI fails", []string{"Reads the errors", "Fixes them", "You push", "Waits for CI"}},
	{"Before something risky", []string{"Saves a checkpoint", "Asks you", "Goes ahead"}},
}

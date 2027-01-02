package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

// What the app can do for whoever asks: a coding agent over MCP (mcp_cli.go), or
// the app itself. An action does not know which of them called it.

// agentAction is one of them.
type agentAction struct {
	name, group string
	// help is written for the model that chooses among them.
	help string
	// input is the JSON Schema of its arguments.
	input map[string]any
	// reads says that it changes nothing, not even what is on screen.
	reads bool
	// away says that it answers even for a window that hangs.
	away  bool
	limit time.Duration
	// run does it, away from the UI thread. nil is for those about tasks, which
	// agentDesk answers itself.
	run func(*agentCall) (any, error)
}

// needsUser says that it may leave the user something to answer or to open.
func (a agentAction) needsUser() bool {
	return a.group == agentGroupShow || a.group == agentGroupPrepare || a.group == agentGroupWorkbench && !a.reads || a.group != agentGroupFind && a.limit >= agentConfirmLimit
}

// The groups that `mcp serve --tools` chooses among. Tasks belong to them all.
const (
	agentGroupShow    = "show"
	agentGroupFind    = "find"
	agentGroupLogs    = "logs"
	agentGroupApp     = "app"
	agentGroupGuard   = "guard"
	agentGroupPrepare = "prepare"
	agentGroupAsk     = "ask"
	agentGroupTasks   = "tasks"
	// agentGroupWorkbench is about all the repositories of the Workbench, which
	// the user allows apart from the rest.
	agentGroupWorkbench = "workbench"
)

// agentGroupsCommon are those most agents need, with a tool of another group:
// the definitions of all take room in the model's context.
var agentGroupsCommon = []string{agentGroupShow, agentGroupFind, agentGroupAsk, "get_selection"}

var agentGroups = []string{agentGroupShow, agentGroupFind, agentGroupWorkbench, agentGroupApp, agentGroupLogs, agentGroupGuard, agentGroupPrepare, agentGroupAsk}

// agentInput is a schema. What tools share, such as repo, is told once in the
// server's instructions: the definitions stay in the model's context all the
// time, and a small model has little of it. An argument that is not in a schema
// is refused when it is used.
func agentInput(required []string, properties map[string]any) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func agentText(help string) map[string]any {
	if help == "" {
		return map[string]any{"type": "string"}
	}
	return map[string]any{"type": "string", "description": help}
}

func agentLine(help string) map[string]any {
	line := map[string]any{"type": "integer", "minimum": 1}
	if help != "" {
		line["description"] = help
	}
	return line
}

func agentMost(most, usual int) map[string]any {
	return map[string]any{"type": "integer", "minimum": 1, "maximum": most, "default": usual}
}

func agentFoundPage() map[string]any {
	return map[string]any{
		"limit":      map[string]any{"type": "integer", "minimum": 1, "maximum": agentFoundMost, "default": 20},
		"page_token": agentText("next_page_token of the last answer."),
	}
}

const (
	agentFileHelp = "Relative to the repository."
	agentRepoHelp = "Full path, if not yours."
	agentNoteHelp = "Shown to the user."
	// agentRequestHelp is how a request is named, by findRequest.
	agentRequestHelp = "Number, web address or source branch. The current branch's if left out."
)

// agentActions lists every action, in the order an agent sees them.
func agentActions() []agentAction {
	return []agentAction{
		{
			name: "open_repository", group: agentGroupShow, limit: agentShowLimit, run: openRepositoryAction,
			help: "Open a repository in lazygitGo, starting the app if it is closed. Without arguments, the one you were started in. For any other the user names, give address, or kind and its parts; they are asked first.",
			input: agentInput(nil, map[string]any{
				"address": agentText("Full path, wsl://distribution/path, ssh://user@host/path, docker://container/path or podman://container/path."),
				"kind":    map[string]any{"type": "string", "enum": agentPlaceKinds},
				"name":    agentText("Container, WSL distribution or saved SSH connection."),
				"context": agentText("Docker context or Podman connection."),
				"host":    agentText("SSH host, instead of name."), "user": agentText(""),
				"port": map[string]any{"type": "integer", "minimum": 1, "maximum": 65535},
				"path": agentText("Full path there. A container's working directory if left out."), "where": agentWhereInput(), "note": agentText(agentNoteHelp),
			}),
		},
		{
			name: "show_compare", group: agentGroupShow, limit: agentShowLimit, run: showCompareAction,
			help: "Open a comparison of two refs for the user: commits, files and diffs. Returns counts, not the diff.",
			input: agentInput([]string{"base"}, map[string]any{
				"base": agentText("The older side."),
				"head": agentText("The newer side. HEAD if left out; \"working-tree\" for the files as they are."),
				"mode": map[string]any{"type": "string", "enum": []string{"since_diverged", "exact"},
					"description": "since_diverged (default): what head changed since it left base, as a pull request shows. exact: every difference."},
				"file":  agentText("Changed file to select."),
				"where": agentWhereInput(), "note": agentText(agentNoteHelp),
				"repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_graph", group: agentGroupShow, limit: agentShowLimit, run: showGraphAction,
			help: "Open the commit graph for the user, narrowed to one branch or with one commit selected.",
			input: agentInput(nil, map[string]any{
				"branch": agentText("Only this branch."),
				"commit": agentText("Not with branch."),
				"where":  agentWhereInput(), "note": agentText(agentNoteHelp),
				"repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_commit", group: agentGroupShow, limit: agentShowLimit, run: showCommitAction,
			help: "Open a commit for the user, at one of its files and lines if given.",
			input: agentInput([]string{"commit"}, map[string]any{
				"commit": agentText("Hash or ref."), "file": agentText(agentFileHelp), "line": agentLine("As the commit left the file."),
				"where": agentWhereInput(), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_changes", group: agentGroupShow, limit: agentShowLimit, run: showChangesAction,
			help: "Open the uncommitted changes for the user, at a file, side and line if given.",
			input: agentInput(nil, map[string]any{
				"file": agentText(agentFileHelp), "line": agentLine("Counted on that side."),
				"side":  map[string]any{"type": "string", "enum": []string{agentStaged, agentUnstaged}},
				"where": agentWhereInput(), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_conflicts", group: agentGroupShow, limit: agentShowLimit, run: showConflictsAction,
			help: "Open the conflicts of a merge, rebase or the like for the user to resolve.",
			input: agentInput(nil, map[string]any{
				"file": agentText("The first one if left out."), "where": agentWhereInput(), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_file", group: agentGroupShow, limit: agentShowLimit, run: showFileAction,
			help: "Open a file in the app's editor for the user.",
			input: agentInput([]string{"file"}, map[string]any{
				"file": agentText(agentFileHelp), "line": agentLine("Line to go to."), "where": agentWhereInput(), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_file_history", group: agentGroupShow, limit: agentShowLimit, run: showHistoryAction,
			help: "Open the commits that changed a file, with their diffs, or only those that changed some of its lines.",
			input: agentInput([]string{"file"}, map[string]any{
				"file": agentText(agentFileHelp), "first_line": agentLine("Only from this line on, as the file is now."), "last_line": agentLine("first_line if left out."),
				"ref": agentText("Branch to follow the lines on."), "where": agentWhereInput(), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_search", group: agentGroupShow, limit: agentShowLimit, run: showSearchAction,
			help: "Open the history narrowed to matching commits. Give at least one condition.",
			input: agentInput(nil, map[string]any{
				"text": agentText("Words of the message, or a hash."), "author": agentText("Name or email."), "path": agentText("File or folder they changed."),
				"branch": agentText("Ref to start from."), "since": agentText("Date as YYYY-MM-DD."), "until": agentText("Date, that day included."),
				"where": agentWhereInput(), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_change_request", group: agentGroupShow, limit: agentShowLimit, run: showRequestAction,
			help: "Open a pull or merge request for the user.",
			input: agentInput(nil, map[string]any{
				"request": agentText(agentRequestHelp),
				"tab":     map[string]any{"type": "string", "enum": []string{"overview", "commits", "changes", "checks"}},
				"file":    agentText("A changed file to open."), "where": agentWhereInput(), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_issue", group: agentGroupShow, limit: agentShowLimit, run: showIssueAction,
			help: "Open an issue for the user. One of another tracker opens in the browser.",
			input: agentInput([]string{"issue"}, map[string]any{
				"issue": agentText("Its number, web address, or key such as ABC-123."), "where": agentWhereInput(), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_hosting_list", group: agentGroupShow, limit: agentShowLimit, run: showHostingListAction,
			help: "Open the list of pull requests or issues for the user, narrowed by the filters of search_change_requests or search_issues.",
			input: agentInput([]string{"kind"}, map[string]any{
				"kind": map[string]any{"type": "string", "enum": []string{"change_requests", "issues"}},
				"text": agentText(""), "state": map[string]any{"type": "string", "enum": agentRequestStates}, "author": agentText(""), "assignee": agentText(""), "label": agentText(""),
				"updated_after": agentText(""), "updated_before": agentText(""), "sort": agentText(""), "ascending": map[string]any{"type": "boolean"},
				"milestone": agentText(""), "reviewer": agentText(""), "source_branch": agentText(""), "target_branch": agentText(""), "draft": map[string]any{"type": "boolean"},
				"where": agentWhereInput(), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_journal_entry", group: agentGroupShow, limit: agentShowLimit, run: showJournalEntryAction,
			help: "Open the safety journal, where the user can undo what was done in the app.",
			input: agentInput(nil, map[string]any{
				"id": agentText("Entry, from list_journal."), "where": agentWhereInput(), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_page", group: agentGroupShow, limit: agentShowLimit, run: showPageAction,
			help: "Open any other page or settings page for the user.",
			input: agentInput([]string{"page"}, map[string]any{
				"page": map[string]any{"type": "string", "enum": agentPageNames()}, "where": agentWhereInput(), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: aiPanelTool, group: agentGroupShow, limit: agentShowLimit, run: switchPanelAction,
			help: "Turn the panel beside the terminals to a repository or page, or have it follow the terminals again. Opens it.",
			input: agentInput(nil, map[string]any{
				"repo": agentText(agentRepoHelp), "page": map[string]any{"type": "string", "enum": aiPanelPages()},
				"follow_terminals": map[string]any{"type": "boolean", "description": "true follows them again. Leave out open, repo and page then."},
				"open":             map[string]any{"type": "boolean", "description": "false closes it. Leave out follow_terminals, repo and page then."},
				"note":             agentText(agentNoteHelp),
			}),
		},
		{
			name: agentTerminalsTool, group: agentGroupShow, limit: agentReadLimit, reads: true, run: listTerminalsAction,
			help:  "List the app's terminals, which is yours, which agents run there and who waits for the user, and what the panel shows. Not what terminals show.",
			input: agentInput(nil, map[string]any{}),
		},
		{
			name: "show_terminal", group: agentGroupShow, limit: agentShowLimit, run: showTerminalAction,
			help:  "Go to a terminal, when the user asks for it. Types nothing.",
			input: agentInput([]string{"terminal"}, map[string]any{"terminal": agentText("Id, from list_terminals."), "note": agentText(agentNoteHelp)}),
		},
		{
			name: "search_change_requests", group: agentGroupFind, limit: agentHostingLimit, reads: true, run: searchRequestsAction,
			help:  "Find pull or merge requests, with the account the app is signed in to.",
			input: hostingFilterInput(false, agentFoundPage()),
		},
		{
			name: "search_issues", group: agentGroupFind, limit: agentHostingLimit, reads: true, run: searchIssuesAction,
			help:  "Find issues, with the account the app is signed in to.",
			input: hostingFilterInput(true, agentFoundPage()),
		},
		{
			name: "get_change_request", group: agentGroupFind, limit: agentHostingLimit, reads: true, run: getRequestAction,
			help: "Read a pull or merge request: description, reviewers, how its checks stand, changed files, and the open review threads with their lines.",
			input: agentInput(nil, map[string]any{
				"request": agentText(agentRequestHelp), "resolved": map[string]any{"type": "boolean", "description": "Resolved threads too."},
				"skip": map[string]any{"type": "integer", "minimum": 0, "description": "Threads to skip, for those counted in more_threads."}, "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "get_commit_checks", group: agentGroupFind, limit: agentHostingLimit, reads: true, run: getCommitChecksAction,
			help: "Read how CI went for a commit or branch, with or without a pull request.",
			input: agentInput(nil, map[string]any{
				"commit": agentText("Hash, tag or branch, such as origin/main. HEAD if left out."), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "get_check_log", group: agentGroupFind, limit: agentHostingLimit, reads: true, run: getCheckLogAction,
			help: "Read why a CI check of a pull request or commit failed: the lines of its log around the errors.",
			input: agentInput(nil, map[string]any{
				"request": agentText(agentRequestHelp), "commit": agentText("Hash or branch to read a check of instead."), "check": agentText("Name of the check. One that failed if left out."),
				"from_line": agentLine("Read on from this line instead."),
				"lines":     agentMost(agentLogLinesMost, agentLogLines), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "wait_for_checks", group: agentGroupFind, limit: agentChecksLimit, reads: true, run: waitForChecksAction,
			help: "Wait until the CI checks of a pull request are done, instead of asking again and again. Goes on as a task; get_task returns how they ended.",
			input: agentInput(nil, map[string]any{
				"request": agentText(agentRequestHelp), "commit": agentText("Hash you just pushed, so that the checks of the one before do not count."), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "get_issue", group: agentGroupFind, limit: agentHostingLimit, reads: true, run: getIssueAction,
			help: "Read an issue: description and comments.",
			input: agentInput([]string{"issue"}, map[string]any{
				"issue": agentText("Number or web address."), "skip": map[string]any{"type": "integer", "minimum": 0, "description": "Comments to skip, for those counted in more_comments."}, "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "search_workbench", group: agentGroupWorkbench, limit: agentWorkbenchLimit, reads: true, run: searchWorkbenchAction,
			help: "Find which repository in the user's Workbench has a branch, open or not, and how it stands. Those on SSH hosts and in containers are not in it; list_repositories gives the open ones. Ahead and behind are as last fetched. Without arguments, an overview of the repositories.",
			input: agentInput(nil, map[string]any{
				"words": agentText("Parts of a branch, repository or folder."),
				"state": map[string]any{"type": "string", "enum": agentWorkbenchStateNames(), "description": "local_only: has no upstream."},
				"days":  agentLine("Committed to in the last so many days."),
				"limit": agentMost(agentWorkbenchMost, 50), "skip": map[string]any{"type": "integer", "minimum": 0},
				"refresh": map[string]any{"type": "boolean", "description": "Count uncommitted files anew."},
			}),
		},
		{
			name: "list_recent_commits", group: agentGroupWorkbench, limit: agentWorkbenchLimit, reads: true, run: recentCommitsAction,
			help: "List the latest commits across the repositories in the user's Workbench, newest first, such as to find where they last worked. Those on SSH hosts and in containers are not in it.",
			input: agentInput(nil, map[string]any{
				"author": agentText("Part of a name or email, or \"" + agentAnyone + "\". The user if left out."),
				"words":  agentText("Part of the message."),
				"since":  agentText("Date, such as 2026-01-31 or \"2 weeks ago\". " + agentCommitsSince + " if left out."), "until": agentText(""),
				"limit": agentMost(agentWorkbenchMost, 30),
			}),
		},
		{
			name: "show_workbench", group: agentGroupWorkbench, limit: agentShowLimit, run: showWorkbenchAction,
			help: "Open the page of all repositories for the user, narrowed as in search_workbench.",
			input: agentInput(nil, map[string]any{
				"words": agentText(""), "state": map[string]any{"type": "string", "enum": agentWorkbenchStateNames()},
				"repository": agentText("Path of one to select."), "note": agentText(agentNoteHelp),
			}),
		},
		{
			name: "get_command_log", group: agentGroupLogs, limit: 10 * time.Second, reads: true, run: commandLogAction,
			help: "Read the Git commands the app itself ran, newest first, with output and duration, to find out why something failed or was slow in it.",
			input: agentInput(nil, map[string]any{
				"failed_only": map[string]any{"type": "boolean"},
				"min_seconds": map[string]any{"type": "number", "minimum": 0, "description": "Only those that took this long."},
				"contains":    agentText("Text of the command or its output."),
				"limit":       map[string]any{"type": "integer", "minimum": 1, "maximum": agentLogMost, "default": 20},
				"repo":        agentText(agentRepoHelp),
			}),
		},
		{
			name: "get_app_errors", group: agentGroupLogs, limit: agentReadLimit, reads: true, run: appErrorsAction,
			help: "Read the errors the app showed, newest first, with the Git command that failed. Start here when the user says something failed in the app.",
			input: agentInput(nil, map[string]any{
				"warnings": map[string]any{"type": "boolean"}, "limit": agentMost(50, 10), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "get_hook_runs", group: agentGroupLogs, limit: agentReadLimit, reads: true, run: hookRunsAction,
			help:  "Read what the app's hooks found lately, such as why a push was stopped.",
			input: agentInput(nil, map[string]any{"limit": agentMost(50, 10), "repo": agentText(agentRepoHelp)}),
		},
		{
			name: "get_diagnostics", group: agentGroupLogs, limit: 20 * time.Second, reads: true, away: true, run: diagnosticsAction,
			help:  "Read the app's version, crashes and internal faults. Answers even when the window hangs.",
			input: agentInput(nil, map[string]any{}),
		},
		{
			name: "get_resource_usage", group: agentGroupLogs, limit: 30 * time.Second, reads: true, run: resourceUsageAction,
			help:  "Read where the app's memory is used.",
			input: agentInput(nil, map[string]any{"repo": agentText(agentRepoHelp)}),
		},
		{
			name: "get_repository_health", group: agentGroupLogs, limit: agentHealthLimit, reads: true, run: repositoryHealthAction,
			help:  "Check a repository for large files, leftovers and settings that would make Git faster.",
			input: agentInput(nil, map[string]any{"repo": agentText(agentRepoHelp)}),
		},
		{
			name: "get_selection", group: agentGroupApp, limit: 3 * time.Minute, reads: true, run: agentSelectionAction,
			help:  "Read what the user is looking at in the app: page, commit, file and selected code. Use it when they say \"this\".",
			input: agentInput(nil, map[string]any{}),
		},
		{
			name: "list_repositories", group: agentGroupApp, limit: agentReadLimit, reads: true, run: listRepositoriesAction,
			help:  "List the open repositories you may use.",
			input: agentInput(nil, map[string]any{}),
		},
		{
			name: "list_places", group: agentGroupApp, limit: 30 * time.Second, reads: true, run: listPlacesAction,
			help:  "List where a repository can be opened from: running containers, WSL distributions and saved SSH connections.",
			input: agentInput(nil, map[string]any{}),
		},
		{
			name: "list_settings", group: agentGroupApp, limit: agentReadLimit, reads: true, run: listSettingsAction,
			help:  "List the app's settings you may change, with their values.",
			input: agentInput(nil, map[string]any{"search": agentText("Such as font or fetch.")}),
		},
		{
			name: "set_setting", group: agentGroupApp, limit: agentConfirmLimit, run: setSettingAction,
			help: "Change one setting of the app at once. The user can undo it, and is asked first where it turns a safeguard off.",
			input: agentInput([]string{"key", "value"}, map[string]any{
				"key": agentText("A key from list_settings."), "value": map[string]any{},
			}),
		},
		{
			name: "set_safety_journal", group: agentGroupApp, limit: agentConfirmLimit, run: setSafetyJournalAction,
			help: "Change what the app saves to undo actions. The user is asked. off loses undo; full can be very slow in a large repository.",
			input: agentInput([]string{"level"}, map[string]any{
				"level": map[string]any{"type": "string", "enum": []string{"off", "essential", "full"}},
			}),
		},
		{
			name: "set_hook_enabled", group: agentGroupApp, limit: agentConfirmLimit, run: setHookEnabledAction,
			help: "Turn a hook of the app on or off. The user is asked before one goes off.",
			input: agentInput([]string{"hook", "enabled"}, map[string]any{
				"hook": agentText("Its id or name, from list_hooks."), "enabled": map[string]any{"type": "boolean"},
			}),
		},
		{
			name: "list_hooks", group: agentGroupGuard, limit: agentReadLimit, reads: true, run: listHooksAction,
			help: "List the app's hooks: checks before a commit, a push or the deletion of a branch.",
			input: agentInput(nil, map[string]any{
				"stage": map[string]any{"type": "string", "enum": agentStages}, "branch": agentText("The current one if left out."), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "check_hooks", group: agentGroupGuard, limit: agentConfirmLimit, reads: true, run: checkHooksAction,
			help: "Try the hooks without committing, pushing or deleting. The verdict is passed, failed or incomplete; incomplete is not a pass. Use it before you commit or push.",
			input: agentInput([]string{"stage"}, map[string]any{
				"stage":        map[string]any{"type": "string", "enum": agentStages},
				"message":      agentText("The whole commit message, for pre-commit."),
				"branch":       agentText("Branch to push or delete. The current one if left out."),
				"run_commands": map[string]any{"type": "boolean", "description": "Run hooks that are commands too. The user is asked first."},
				"repo":         agentText(agentRepoHelp),
			}),
		},
		{
			name: "create_checkpoint", group: agentGroupGuard, limit: 10 * time.Minute, run: createCheckpointAction,
			help:  "Save the uncommitted work before something risky, so that the user can restore it. Changes no file, branch or index.",
			input: agentInput([]string{"name"}, map[string]any{"name": agentText("What you are about to do."), "repo": agentText(agentRepoHelp)}),
		},
		{
			name: "list_journal", group: agentGroupGuard, limit: agentReadLimit, reads: true, run: listJournalAction,
			help:  "List the safety journal: what was done in the app and can be undone there, and the checkpoints.",
			input: agentInput(nil, map[string]any{"limit": agentMost(100, 20), "repo": agentText(agentRepoHelp)}),
		},
		{
			name: "prepare_commit", group: agentGroupPrepare, limit: agentPrepareLimit, run: prepareCommitAction,
			help: "Fill in the commit message for the user to check and commit. Stages nothing.",
			input: agentInput([]string{"title"}, map[string]any{
				"title": agentText("First line of the message."), "body": agentText("The rest."), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "prepare_change_request", group: agentGroupPrepare, limit: agentPrepareLimit, run: prepareChangeRequestAction,
			help: "Fill in a new pull or merge request for the user to check and send.",
			input: agentInput([]string{"title"}, map[string]any{
				"title": agentText(""), "body": agentText("In Markdown."), "source": agentText("The current branch if left out."),
				"target": agentText("The project's default if left out."), "draft": map[string]any{"type": "boolean"},
				"note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "prepare_rebase_plan", group: agentGroupPrepare, limit: agentPrepareLimit, run: prepareRebasePlanAction,
			help: "Put a rebase into the rebase editor, for the user to check and start.",
			input: agentInput([]string{"onto", "steps"}, map[string]any{
				"onto":   agentText("Branch or commit to rebase onto, such as main or HEAD~5."),
				"branch": agentText("Local branch to rebase, if not the current one. The user is asked to switch to it."),
				"steps": map[string]any{"type": "array", "minItems": 1, "maxItems": 500, "description": "Every commit after onto, in the new order, oldest first. drop leaves one out.",
					"items": agentInput([]string{"commit", "action"}, map[string]any{"commit": agentText("Its hash."), "action": map[string]any{"type": "string", "enum": agentRebaseActions}})},
				"note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "prepare_review", group: agentGroupPrepare, limit: agentPrepareLimit, run: prepareReviewAction,
			help: "Write a review of a pull request, with comments on lines of its diff, for the user to check, judge and send.",
			input: agentInput(nil, map[string]any{
				"request": agentText(agentRequestHelp), "body": agentText("What you say as a whole, in Markdown."),
				"comments": map[string]any{"type": "array", "maxItems": agentReviewMost, "items": agentInput([]string{"file", "line", "text"}, map[string]any{
					"file": agentText(""), "line": agentLine("A line the diff shows."), "end_line": agentLine(""), "text": agentText(""),
					"side": map[string]any{"type": "string", "enum": []string{"new", "old"}, "description": "old for a removed line."}})},
				"note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "prepare_hook", group: agentGroupPrepare, limit: agentPrepareLimit, run: prepareHookAction,
			help: "Fill in a new hook of the app for the user to check and save. Example: {\"name\":\"No WIP\",\"severity\":\"warn\",\"events\":[\"pre-push\"],\"rules\":[{\"name\":\"WIP\",\"targets\":[\"subject\"],\"regex\":\"^WIP\"}]}",
			input: agentInput([]string{"hook"}, map[string]any{
				"hook": map[string]any{"type": "object", "description": "The hook as JSON."}, "note": agentText(agentNoteHelp),
			}),
		},
		{
			name: "ask_user", group: agentGroupAsk, limit: agentCardLimit, reads: true, run: askUserAction,
			help: "Ask the user a question in the app, beside the page on screen. Show what it is about first. get_task returns the answer.",
			input: agentInput([]string{"question"}, map[string]any{
				"question": agentText(""), "detail": agentText("What they need to know to answer."),
				"options": map[string]any{"type": "array", "maxItems": 8,
					"items": agentInput([]string{"label"}, map[string]any{"label": agentText(""), "detail": agentText("")})},
				"allow_text": map[string]any{"type": "boolean", "description": "Let them write their own answer. true if left out."},
			}),
		},
		{
			name: "ask_user_review", group: agentGroupAsk, limit: agentCardLimit, reads: true, run: askUserReviewAction,
			help: "Open changes in the app and ask the user to approve them or to request changes. get_task returns the decision, with the notes they left on lines. outdated is no approval: the changes became others meanwhile, so ask again.",
			input: agentInput([]string{"title"}, map[string]any{
				"title": agentText("What was changed."), "detail": agentText("What to look at."),
				"base": agentText("Compare from this ref. The uncommitted changes are shown if left out."), "head": agentText("To this ref. HEAD if left out."), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "request_selection", group: agentGroupAsk, limit: agentCardLimit, reads: true, run: requestSelectionAction,
			help: "Ask the user to choose a commit, a file or lines of code in the app, and to hand the choice over, when you would have to guess which one they mean. get_task returns it.",
			input: agentInput([]string{"kind", "question"}, map[string]any{
				"kind": map[string]any{"type": "string", "enum": agentPickKinds}, "question": agentText("What to choose, and what for."), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "wait_for_user_action", group: agentGroupAsk, limit: agentCardLimit, reads: true, run: waitForUserAction,
			help: "Ask the user to do something in the repository and wait until it is done: resolve all conflicts, end the merge or rebase, commit, or push the branch. Open the page for it first. get_task returns how it stands then. outcome done: it is done; an amended commit counts. unchanged: a merge or rebase was given up. rewound: commits were undone instead. history_changed: the branch moved in another way, such as a pull or a rebase. branch_changed: they went to another branch. Go on only after done; otherwise look at the repository, and ask again if you still need it. dismissed: they will not do it.",
			input: agentInput([]string{"action"}, map[string]any{
				"action": map[string]any{"type": "string", "enum": agentWaitActions}, "message": agentText("What you ask them to do."), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "start_tour", group: agentGroupAsk, limit: agentCardLimit, reads: true, run: startTourAction,
			help: "Walk the user through code or changes, one place after another, each with your explanation. They go on when they are ready.",
			input: agentInput([]string{"title", "steps"}, map[string]any{
				"title": agentText(""), "repo": agentText(agentRepoHelp),
				"steps": map[string]any{"type": "array", "minItems": 1, "maxItems": agentStopsMost, "description": "Each opens commit, or base compared with head, or just file.",
					"items": agentInput([]string{"text"}, map[string]any{"title": agentText(""), "text": agentText("Your explanation."), "commit": agentText(""),
						"base": agentText("Compare from this ref."), "head": agentText("To this ref. HEAD if left out."), "file": agentText(agentFileHelp), "line": agentLine("Line of the file, not for a comparison.")})},
			}),
		},
		{
			name: "add_annotation", group: agentGroupAsk, limit: agentReadLimit, run: addAnnotationAction,
			help: "Leave a note on lines of code. It shows in the app's diffs, only on this computer, and enters no file.",
			input: agentInput([]string{"file", "line", "text"}, map[string]any{
				"file": agentText(agentFileHelp), "line": agentLine("First line."), "end_line": agentLine("Last line, for several."), "text": agentText("The note."),
				"commit": agentText("Count lines as in this commit. The file as it is now if left out."),
				"side":   map[string]any{"type": "string", "enum": []string{"new", "old"}, "description": "old for a line that was removed: counted in the commit before, or in HEAD."},
				"repo":   agentText(agentRepoHelp),
			}),
		},
		{
			name: "list_annotations", group: agentGroupAsk, limit: agentReadLimit, reads: true, run: listAnnotationsAction,
			help: "Read the notes on lines of code, the user's and yours, with where the lines are now. The user leaves notes for you this way.",
			input: agentInput(nil, map[string]any{
				"state": map[string]any{"type": "string", "enum": []string{noteOpen, noteAddressed, noteClosed, "all"}, "description": "open if left out."},
				"file":  agentText(agentFileHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "resolve_annotation", group: agentGroupAsk, limit: agentReadLimit, run: resolveAnnotationAction,
			help: "Mark a note as dealt with, and say how. The user closes it, or opens it again.",
			input: agentInput([]string{"id", "reply"}, map[string]any{
				"id": agentText("Its id, from list_annotations."), "reply": agentText("What you did."), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "get_task", group: agentGroupTasks, reads: true,
			help: "Ask how a call that returned a task_id is going. It waits for news for up to wait_seconds.",
			input: agentInput([]string{"task_id"}, map[string]any{
				"task_id": agentText(""),
				"wait_seconds": map[string]any{"type": "integer", "minimum": 0, "maximum": agentWaitMost,
					"default": agentTaskWait},
			}),
		},
		{
			name: "cancel_task", group: agentGroupTasks,
			help:  "Stop a call that is still running or still waits for the user.",
			input: agentInput([]string{"task_id"}, map[string]any{"task_id": agentText("")}),
		},
		{
			name: "list_tasks", group: agentGroupTasks, reads: true, help: "List your calls that go on or ended lately, such as when you lost a task_id.",
			input: agentInput(nil, map[string]any{}),
		},
	}
}

func agentActionByName(name string) (agentAction, bool) {
	for _, action := range agentActions() {
		if action.name == name {
			return action, true
		}
	}
	return agentAction{}, false
}

// agentCaller is who asks.
type agentCaller struct {
	// Session is one run of `mcp serve`: what the user allows lasts as long.
	Session string `json:"session"`
	// Folder is where it was started, and Pane the terminal it runs in, if that
	// is one of the app's.
	Folder string `json:"folder"`
	Pane   string `json:"pane,omitempty"`
	// Agent is what the agent's program calls itself. It is only shown.
	Agent string `json:"agent,omitempty"`
	// own is the app itself, which needs no permission.
	own bool
	// bound is the one repository of an agent on another machine. It is never
	// taken from a request.
	bound string
}

// agentError is why something was not done.
type agentError struct {
	Code       string           `json:"code"`
	Message    string           `json:"message"`
	Candidates []agentCandidate `json:"candidates,omitempty"`
}

// agentCandidate is one of several things a name may stand for.
type agentCandidate struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject,omitempty"`
}

func (e *agentError) Error() string { return e.Message }

func agentFail(code, format string, args ...any) error {
	return &agentError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// agentCall is one use of an action.
type agentCall struct {
	shell *shell
	ctx   context.Context
	task  *agentTask
	who   agentCaller
	args  json.RawMessage
	// asked says that the user pressed a button for it, so it interrupts nothing.
	asked bool
	// welcomed is when the user gave it leave to use its repository.
	welcomed time.Time
	// stale says that its repository could not be read again for it.
	stale bool
	// pressed says that it was the button of an offer in a chat.
	pressed bool
	// where is what the caller said of the place of a page, and places that its
	// tool lets it say so. inTab keeps what another tool opens in the tab.
	where         string
	places, inTab bool
	// shownIn is where the page opened, panel or tab, and from where the user was.
	shownIn string
	from    *agentPlace
}

// read takes the arguments apart. One it does not know is refused by name, since
// it would otherwise be ignored without a word.
func (c *agentCall) read(into any) error {
	if len(bytes.TrimSpace(c.args)) > 0 {
		if err := readAgentArguments(c.args, into); err != nil {
			return err
		}
	}
	if page, ok := into.(interface{ place() string }); ok {
		if c.where, c.places = page.place(), true; c.where != "" && c.where != agentInPanel && c.where != agentInTab {
			return agentFail("invalid_params", "where must be panel or tab")
		}
	}
	return nil
}

func readAgentArguments(args json.RawMessage, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(args))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		var kind *json.UnmarshalTypeError
		if errors.As(err, &kind) {
			if kind.Field == "" {
				return agentFail("invalid_params", "the arguments have to be an object, not %s", kind.Value)
			}
			return agentFail("invalid_params", "%s must not be given as %s; see the tool's schema", kind.Field, kind.Value)
		}
		return agentFail("invalid_params", "%s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

// onMain runs fn where the window's state may be used. Once the call has ended
// it is not run any more.
func (c *agentCall) onMain(fn func() error) error {
	err := agentFail("internal_error", "lazygitGo could not finish this")
	if !c.shell.runOnMain(c.ctx.Done(), func() { err = fn() }) {
		return c.ctx.Err()
	}
	return err
}

// until asks done where the window's state may be used, now and then, till it
// says so.
func (c *agentCall) until(done func() (bool, error)) error {
	for pause := 30 * time.Millisecond; ; pause = min(pause*3/2, 300*time.Millisecond) {
		over := false
		if err := c.onMain(func() (err error) { over, err = done(); return err }); err != nil || over {
			return err
		}
		select {
		case <-c.ctx.Done():
			return c.ctx.Err()
		case <-time.After(pause):
		}
	}
}

// runOnMain runs fn on the UI thread and waits for it, or for giveUp. It is false
// when fn was not run, and then fn never will be.
func (s *shell) runOnMain(giveUp <-chan struct{}, fn func()) bool {
	var taken atomic.Bool
	ran := make(chan struct{})
	s.postMain(func() {
		if taken.CompareAndSwap(false, true) {
			defer close(ran)
			fn()
		}
	})
	select {
	case <-ran:
		return true
	case <-giveUp:
		if taken.CompareAndSwap(false, true) {
			return false
		}
		<-ran
		return true
	}
}

// asAgentError is what the caller is told of any error.
func asAgentError(err error) *agentError {
	var told *agentError
	switch {
	case errors.As(err, &told):
		return told
	case errors.Is(err, context.DeadlineExceeded):
		return &agentError{Code: "timed_out", Message: "it took too long and was stopped"}
	case errors.Is(err, context.Canceled):
		return &agentError{Code: "canceled", Message: "it was canceled"}
	}
	return &agentError{Code: "failed", Message: shorten(redactDiagnostics(err.Error()), 600)}
}

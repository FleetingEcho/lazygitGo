package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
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
)

var agentGroups = []string{agentGroupShow, agentGroupFind, agentGroupApp, agentGroupLogs, agentGroupGuard, agentGroupPrepare, agentGroupAsk}

func agentInput(required []string, properties map[string]any) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func agentText(help string) map[string]any {
	return map[string]any{"type": "string", "description": help}
}

func agentLine(help string) map[string]any {
	return map[string]any{"type": "integer", "minimum": 1, "description": help}
}

func agentMost(most, usual int) map[string]any {
	return map[string]any{"type": "integer", "minimum": 1, "maximum": most, "description": "How many to return. " + strconv.Itoa(usual) + " if left out."}
}

func agentFoundPage() map[string]any {
	return map[string]any{
		"limit":      map[string]any{"type": "integer", "minimum": 1, "maximum": agentFoundMost, "description": "How many to return. 20 if left out."},
		"page_token": agentText("next_page_token of the answer before, for those after it."),
	}
}

const (
	agentFileHelp = "Path of a file, relative to the repository."
	agentRepoHelp = "Full path of the repository. Leave it out for the one you were started in."
	agentNoteHelp = "A short note shown to the user beside the page, such as what to look at. Plain text."
)

// agentActions lists every action, in the order an agent sees them.
func agentActions() []agentAction {
	return []agentAction{
		{
			name: "show_compare", group: agentGroupShow, limit: agentShowLimit, run: showCompareAction,
			help: "Open lazygitGo's comparison of two refs for the user: commits, changed files and diffs. " +
				"It returns counts, not the diff itself. A large comparison is opened at once and goes on loading as a task.",
			input: agentInput([]string{"base"}, map[string]any{
				"base": agentText("The older side: a branch, tag or commit."),
				"head": agentText("The newer side. HEAD if left out; \"working-tree\" for the files as they are now."),
				"mode": map[string]any{"type": "string", "enum": []string{"since_diverged", "exact"},
					"description": "since_diverged (default) shows what head changed since it left base, as a pull request does. exact shows every difference between the two."},
				"file": agentText("Path of a changed file to select, relative to the repository."),
				"note": agentText(agentNoteHelp),
				"repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_graph", group: agentGroupShow, limit: agentShowLimit, run: showGraphAction,
			help: "Open lazygitGo's commit graph for the user: as it is, narrowed to one branch, or with one commit selected. Give branch or commit, not both.",
			input: agentInput(nil, map[string]any{
				"branch": agentText("Show only the history of this branch, such as main or origin/main."),
				"commit": agentText("Select this commit."),
				"note":   agentText(agentNoteHelp),
				"repo":   agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_commit", group: agentGroupShow, limit: agentShowLimit, run: showCommitAction,
			help: "Open a commit for the user, at one of its files and lines if given.",
			input: agentInput([]string{"commit"}, map[string]any{
				"commit": agentText("Hash, or any name of a commit."), "file": agentText(agentFileHelp), "line": agentLine("Line of the file as the commit left it."),
				"note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_changes", group: agentGroupShow, limit: agentShowLimit, run: showChangesAction,
			help: "Open the uncommitted changes for the user, at a file and line if given.",
			input: agentInput(nil, map[string]any{
				"file": agentText(agentFileHelp), "line": agentLine("Line of the file as it is now."),
				"note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_file", group: agentGroupShow, limit: agentShowLimit, run: showFileAction,
			help: "Open a file in lazygitGo's editor for the user.",
			input: agentInput([]string{"file"}, map[string]any{
				"file": agentText(agentFileHelp), "line": agentLine("Line to go to."), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_file_history", group: agentGroupShow, limit: agentShowLimit, run: showFileHistoryAction,
			help: "Open the commits that changed a file, with their diffs.",
			input: agentInput([]string{"file"}, map[string]any{
				"file": agentText(agentFileHelp), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_line_history", group: agentGroupShow, limit: agentShowLimit, run: showLineHistoryAction,
			help: "Open the commits that changed certain lines of a file, such as those of one function.",
			input: agentInput([]string{"file", "first_line"}, map[string]any{
				"file": agentText(agentFileHelp), "first_line": agentLine("First line, as the file is now."), "last_line": agentLine("Last line. first_line if left out."),
				"ref": agentText("Branch to follow the lines on. The current one if left out."), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_search", group: agentGroupShow, limit: agentShowLimit, run: showSearchAction,
			help: "Open the history narrowed to the commits that match. Give at least one condition.",
			input: agentInput(nil, map[string]any{
				"text": agentText("Words of the message, or a hash."), "author": agentText("Name or email."), "path": agentText("Only commits that changed this file or folder."),
				"branch": agentText("Branch, tag or commit to start from."), "since": agentText("Date as YYYY-MM-DD."), "until": agentText("Date as YYYY-MM-DD, that day included."),
				"note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_change_request", group: agentGroupShow, limit: agentShowLimit, run: showRequestAction,
			help: "Open a pull or merge request in lazygitGo for the user. Give request or source_branch.",
			input: agentInput(nil, map[string]any{
				"request": agentText("Its number or web address."), "source_branch": agentText("The branch it comes from."),
				"tab":  map[string]any{"type": "string", "enum": []string{"overview", "commits", "changes", "checks"}, "description": "Part of it to open. overview if left out."},
				"file": agentText("A changed file to open."), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_change_request_list", group: agentGroupShow, limit: agentShowLimit, run: showRequestListAction,
			help:  "Open the list of pull or merge requests for the user, narrowed as asked.",
			input: hostingFilterInput(false, map[string]any{"note": agentText(agentNoteHelp)}),
		},
		{
			name: "show_issue", group: agentGroupShow, limit: agentShowLimit, run: showIssueAction,
			help: "Open an issue for the user. One of an external tracker opens in the browser.",
			input: agentInput([]string{"issue"}, map[string]any{
				"issue": agentText("Its number, web address, or key such as ABC-123."), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_issue_list", group: agentGroupShow, limit: agentShowLimit, run: showIssueListAction,
			help:  "Open the list of issues for the user, narrowed as asked.",
			input: hostingFilterInput(true, map[string]any{"note": agentText(agentNoteHelp)}),
		},
		{
			name: "show_journal_entry", group: agentGroupShow, limit: agentShowLimit, run: showJournalEntryAction,
			help: "Open the safety journal, where the user can undo what was done in the app, at one entry if given.",
			input: agentInput(nil, map[string]any{
				"id": agentText("Id of an entry, from list_journal."), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "show_page", group: agentGroupShow, limit: agentShowLimit, run: showPageAction,
			help: "Open any other page or settings page for the user.",
			input: agentInput([]string{"page"}, map[string]any{
				"page": map[string]any{"type": "string", "enum": agentPageNames()}, "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "search_change_requests", group: agentGroupFind, limit: agentHostingLimit, reads: true, run: searchRequestsAction,
			help:  "Find pull or merge requests with the account lazygitGo is signed in to. Returns number, title, author, state, branches and address.",
			input: hostingFilterInput(false, agentFoundPage()),
		},
		{
			name: "search_issues", group: agentGroupFind, limit: agentHostingLimit, reads: true, run: searchIssuesAction,
			help:  "Find issues with the account lazygitGo is signed in to. Returns number, title, author, state, labels and address.",
			input: hostingFilterInput(true, agentFoundPage()),
		},
		{
			name: "get_command_log", group: agentGroupLogs, limit: 10 * time.Second, reads: true, run: commandLogAction,
			help: "Read the Git commands lazygitGo itself ran in an open repository, newest first, with output and duration. " +
				"Use it to find out why something failed or was slow in the app. Secrets are removed.",
			input: agentInput(nil, map[string]any{
				"failed_only": map[string]any{"type": "boolean", "description": "Only commands that failed."},
				"min_seconds": map[string]any{"type": "number", "minimum": 0, "description": "Only commands that took at least this long. Quick reads are not timed and are left out."},
				"contains":    agentText("Only commands whose text or output contains this."),
				"limit":       map[string]any{"type": "integer", "minimum": 1, "maximum": agentLogMost, "description": "How many to return. 20 if left out."},
				"repo":        agentText(agentRepoHelp),
			}),
		},
		{
			name: "get_app_errors", group: agentGroupLogs, limit: agentReadLimit, reads: true, run: appErrorsAction,
			help: "Read the errors lazygitGo showed for a repository, newest first, each with the Git command that failed where one is known. Start here when the user says something failed in the app.",
			input: agentInput(nil, map[string]any{
				"warnings": map[string]any{"type": "boolean", "description": "Warnings too."}, "limit": agentMost(50, 10), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "get_hook_runs", group: agentGroupLogs, limit: agentReadLimit, reads: true, run: hookRunsAction,
			help:  "Read what lazygitGo's hooks found lately, such as why a push or a commit was stopped.",
			input: agentInput(nil, map[string]any{"limit": agentMost(50, 10), "repo": agentText(agentRepoHelp)}),
		},
		{
			name: "get_diagnostics", group: agentGroupLogs, limit: 20 * time.Second, reads: true, away: true, run: diagnosticsAction,
			help:  "Read lazygitGo's version, system, and its crashes and internal faults. Answers even when the window hangs.",
			input: agentInput(nil, map[string]any{}),
		},
		{
			name: "get_resource_usage", group: agentGroupLogs, limit: 30 * time.Second, reads: true, run: resourceUsageAction,
			help:  "Read where lazygitGo's memory is: heap, search index, language servers, terminals.",
			input: agentInput(nil, map[string]any{"repo": agentText(agentRepoHelp)}),
		},
		{
			name: "get_repository_health", group: agentGroupLogs, limit: agentHealthLimit, reads: true, run: repositoryHealthAction,
			help:  "Check a repository for size, large files, leftovers and settings that would make Git faster. Takes a while in a large one.",
			input: agentInput(nil, map[string]any{"repo": agentText(agentRepoHelp)}),
		},
		{
			name: "get_selection", group: agentGroupApp, limit: 3 * time.Minute, reads: true, run: agentSelectionAction,
			help:  "Read what the user is looking at in lazygitGo: page, commit, file and selected code. Use it when they say \"this\".",
			input: agentInput(nil, map[string]any{}),
		},
		{
			name: "list_repositories", group: agentGroupApp, limit: agentReadLimit, reads: true, run: listRepositoriesAction,
			help:  "List the open repositories you may use, wherever they are. repo is what other tools take.",
			input: agentInput(nil, map[string]any{}),
		},
		{
			name: "list_places", group: agentGroupApp, limit: 30 * time.Second, reads: true, run: listPlacesAction,
			help:  "List where a repository can be opened from: running containers, WSL distributions and saved SSH connections.",
			input: agentInput(nil, map[string]any{}),
		},
		{
			name: "open_repository", group: agentGroupApp, limit: agentShowLimit, run: openRepositoryAction,
			help: "Open a repository in lazygitGo: on this computer, in WSL, over SSH, or in a Docker or Podman container. The user is asked first. Give address, or kind and its parts.",
			input: agentInput(nil, map[string]any{
				"address": agentText("A full path, wsl://distribution/path, ssh://user@host/path, docker://container/path or podman://container/path."),
				"kind":    map[string]any{"type": "string", "enum": agentPlaceKinds},
				"name":    agentText("Container, WSL distribution or saved SSH connection."),
				"context": agentText("Docker context or Podman connection, when not the current one."),
				"host":    agentText("SSH host, instead of name."), "user": agentText("SSH user."),
				"port": map[string]any{"type": "integer", "minimum": 1, "maximum": 65535},
				"path": agentText("Full path of the repository there. A container's working directory if left out."), "note": agentText(agentNoteHelp),
			}),
		},
		{
			name: "list_settings", group: agentGroupApp, limit: agentReadLimit, reads: true, run: listSettingsAction,
			help:  "List the lazygitGo settings you may change, with their values.",
			input: agentInput(nil, map[string]any{"search": agentText("Words to look for, such as font or fetch.")}),
		},
		{
			name: "set_setting", group: agentGroupApp, limit: agentReadLimit, run: setSettingAction,
			help: "Change one lazygitGo setting. It takes effect at once, and the user can undo it.",
			input: agentInput([]string{"key", "value"}, map[string]any{
				"key": agentText("A key from list_settings."), "value": map[string]any{"description": "true or false, a number or one of its choices."},
			}),
		},
		{
			name: "set_safety_journal", group: agentGroupApp, limit: 30 * time.Minute, run: setSafetyJournalAction,
			help: "Change what lazygitGo saves so that actions can be undone. The user is asked to confirm. off loses undo; full can be very slow in a large repository.",
			input: agentInput([]string{"level"}, map[string]any{
				"level": map[string]any{"type": "string", "enum": []string{"off", "essential", "full"}},
			}),
		},
		{
			name: "set_hook_enabled", group: agentGroupApp, limit: 30 * time.Minute, run: setHookEnabledAction,
			help: "Turn an existing hook of lazygitGo on or off. The user is asked before one is turned off.",
			input: agentInput([]string{"hook", "enabled"}, map[string]any{
				"hook": agentText("Its id or name, from list_hooks."), "enabled": map[string]any{"type": "boolean"},
			}),
		},
		{
			name: "list_hooks", group: agentGroupGuard, limit: agentReadLimit, reads: true, run: listHooksAction,
			help: "List lazygitGo's hooks: checks that run before a commit, a push or the deletion of a branch.",
			input: agentInput(nil, map[string]any{
				"stage": map[string]any{"type": "string", "enum": agentStages}, "branch": agentText("Branch to judge by. The current one if left out."), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "check_hooks", group: agentGroupGuard, limit: 30 * time.Minute, reads: true, run: checkHooksAction,
			help: "Try the hooks without committing, pushing or deleting. The verdict is passed, failed or incomplete; incomplete is not a pass. Use it before you commit or push.",
			input: agentInput([]string{"stage"}, map[string]any{
				"stage":        map[string]any{"type": "string", "enum": agentStages},
				"message":      agentText("The whole commit message, for pre-commit. What is staged is judged with it."),
				"branch":       agentText("Branch to push or delete. The current one if left out."),
				"run_commands": map[string]any{"type": "boolean", "description": "Run hooks that run a command too. The user is asked first."},
				"repo":         agentText(agentRepoHelp),
			}),
		},
		{
			name: "create_checkpoint", group: agentGroupGuard, limit: 10 * time.Minute, run: createCheckpointAction,
			help:  "Save the uncommitted work, staged and not, so that the user can restore it in lazygitGo. Changes no file, no branch and not the index. Use it before something risky.",
			input: agentInput([]string{"name"}, map[string]any{"name": agentText("What you are about to do."), "repo": agentText(agentRepoHelp)}),
		},
		{
			name: "list_journal", group: agentGroupGuard, limit: agentReadLimit, reads: true, run: listJournalAction,
			help:  "List the safety journal: what was done in lazygitGo and can be undone there, and the checkpoints.",
			input: agentInput(nil, map[string]any{"limit": agentMost(100, 20), "repo": agentText(agentRepoHelp)}),
		},
		{
			name: "prepare_commit", group: agentGroupPrepare, limit: agentPrepareLimit, run: prepareCommitAction,
			help: "Fill in lazygitGo's commit message for the user to check and commit. Stages nothing. get_task tells what became of it.",
			input: agentInput([]string{"title"}, map[string]any{
				"title": agentText("First line of the message."), "body": agentText("The rest."), "note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "prepare_change_request", group: agentGroupPrepare, limit: agentPrepareLimit, run: prepareChangeRequestAction,
			help: "Fill in the form for a new pull or merge request, for the user to check and send. get_task tells what became of it.",
			input: agentInput([]string{"title"}, map[string]any{
				"title": agentText("Its title."), "body": agentText("Its description, in Markdown."), "source": agentText("Branch it comes from. The current one if left out."),
				"target": agentText("Branch it goes into. The project's default if left out."), "draft": map[string]any{"type": "boolean"},
				"note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "prepare_rebase_plan", group: agentGroupPrepare, limit: agentPrepareLimit, run: prepareRebasePlanAction,
			help: "Put a rebase of the current branch into lazygitGo's rebase editor, for the user to check and start.",
			input: agentInput([]string{"onto", "steps"}, map[string]any{
				"onto": agentText("Branch or commit to rebase onto, such as main or HEAD~5."),
				"steps": map[string]any{"type": "array", "minItems": 1, "maxItems": 500, "description": "Every commit after onto, in the new order, oldest first. drop leaves one out.",
					"items": agentInput([]string{"commit", "action"}, map[string]any{"commit": agentText("Its hash."), "action": map[string]any{"type": "string", "enum": agentRebaseActions}})},
				"note": agentText(agentNoteHelp), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "prepare_hook", group: agentGroupPrepare, limit: agentPrepareLimit, run: prepareHookAction,
			help: "Fill in a new hook of lazygitGo, for the user to check and save. Example: {\"name\":\"No WIP\",\"severity\":\"warn\",\"events\":[\"pre-push\"],\"rules\":[{\"name\":\"WIP\",\"targets\":[\"subject\"],\"regex\":\"^WIP\"}]}",
			input: agentInput([]string{"hook"}, map[string]any{
				"hook": map[string]any{"type": "object", "description": "The hook as JSON."}, "note": agentText(agentNoteHelp),
			}),
		},
		{
			name: "ask_user", group: agentGroupAsk, limit: agentCardLimit, reads: true, run: askUserAction,
			help: "Ask the user a question in lazygitGo, beside the page on screen. Show what it is about first, such as with show_compare. get_task returns the answer.",
			input: agentInput([]string{"question"}, map[string]any{
				"question": agentText("The question."), "detail": agentText("What they need to know to answer."),
				"options": map[string]any{"type": "array", "maxItems": 8, "description": "What they can choose from.",
					"items": agentInput([]string{"label"}, map[string]any{"label": agentText("The choice."), "detail": agentText("What it means.")})},
				"allow_text": map[string]any{"type": "boolean", "description": "Let them write an answer of their own. true if left out."},
			}),
		},
		{
			name: "ask_user_review", group: agentGroupAsk, limit: agentCardLimit, reads: true, run: askUserReviewAction,
			help: "Open changes in lazygitGo and ask the user to approve them or to request changes. get_task returns the decision, with the notes they left on lines.",
			input: agentInput([]string{"title"}, map[string]any{
				"title": agentText("What was changed."), "detail": agentText("What to look at."),
				"base": agentText("Compare from this ref. The uncommitted changes are shown if left out."), "head": agentText("To this ref. HEAD if left out."), "repo": agentText(agentRepoHelp),
			}),
		},
		{
			name: "start_tour", group: agentGroupAsk, limit: agentCardLimit, reads: true, run: startTourAction,
			help: "Walk the user through code or changes, one place after another, each with your explanation. They go on when they are ready.",
			input: agentInput([]string{"title", "steps"}, map[string]any{
				"title": agentText("What the tour is about."), "repo": agentText(agentRepoHelp),
				"steps": map[string]any{"type": "array", "minItems": 1, "maxItems": agentStopsMost, "description": "Each opens commit, or base compared with head, or just file.",
					"items": agentInput([]string{"text"}, map[string]any{"title": agentText("Its heading."), "text": agentText("Your explanation."), "commit": agentText("A commit."),
						"base": agentText("Compare from this ref."), "head": agentText("To this ref. HEAD if left out."), "file": agentText(agentFileHelp), "line": agentLine("Line of the file, not for a comparison.")})},
			}),
		},
		{
			name: "add_annotation", group: agentGroupAsk, limit: agentReadLimit, run: addAnnotationAction,
			help: "Leave a note on lines of code. It shows under them in lazygitGo's diffs, only on this computer, and enters no file.",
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
				"task_id": agentText("The task_id you were given."),
				"wait_seconds": map[string]any{"type": "integer", "minimum": 0, "maximum": agentWaitMost,
					"description": "How long to wait for it to end or change. 20 if left out."},
			}),
		},
		{
			name: "cancel_task", group: agentGroupTasks,
			help:  "Stop a call that is still running or still waits for the user.",
			input: agentInput([]string{"task_id"}, map[string]any{"task_id": agentText("The task_id you were given.")}),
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
}

// read takes the arguments apart. One it does not know is refused by name, since
// it would otherwise be ignored without a word.
func (c *agentCall) read(into any) error {
	if len(bytes.TrimSpace(c.args)) == 0 {
		return nil
	}
	return readAgentArguments(c.args, into)
}

func readAgentArguments(args json.RawMessage, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(args))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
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

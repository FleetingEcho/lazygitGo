package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// What a model may do in a chat. It reads by itself and goes to a repository that
// the app knows (ai_chat_repositories.go), and all else, such as installing a
// language server (ai_chat_servers.go), is a button that the user
// presses: no tool here changes a thing, and those that would (settings, hooks,
// checkpoints) are not among them.

type aiTool struct {
	agentAction
	// offer has the user press a button for it.
	offer bool
}

// aiOwnTools are for the chat alone. A coding agent does this better itself.
func aiOwnTools() []agentAction {
	read := func(name, help string, required []string, properties map[string]any, run func(*agentCall) (any, error)) agentAction {
		properties["repo"] = agentText(agentRepoHelp)
		return agentAction{name: name, help: help, input: agentInput(required, properties), reads: true, limit: 2 * time.Minute, run: run}
	}
	yes := func(help string) map[string]any { return map[string]any{"type": "boolean", "description": help} }
	return append(slices.Concat(aiRepositoryTools(), aiAppTools(), aiAgentTools(), aiServerTools(), []agentAction{aiFetchAction()}),
		read("git_status", "The current branch and the uncommitted files, as git status --short writes them.", nil, map[string]any{}, aiStatusTool),
		read("read_diff", "The changes as a patch. Without arguments all that is uncommitted: staged, not staged, and the new files. Else what is only staged or only unstaged, or what a commit or base to head changed. For many files ask with names_only first.", nil, map[string]any{
			"staged": yes("Only what is staged for the next commit."), "unstaged": yes("Only what is not staged, without new files."), "commit": agentText("What this commit changed."),
			"base": agentText("What head changed since it left base."), "head": agentText("HEAD if left out."),
			"file": agentText("This file or folder only."), "names_only": yes("Files with the count of lines."),
		}, aiDiffTool),
		read("list_commits", "Commits, the newest first.", nil, map[string]any{
			"ref": agentText("Branch, tag or commit to begin from. HEAD if left out."), "file": agentText("Those that changed this file, also under its names from before, or this folder."),
			"author": agentText(""), "words": agentText("Part of the message."), "since": agentText("Date, such as 2026-01-31 or \"2 weeks ago\"."), "limit": agentMost(200, 30),
		}, aiLogTool),
		read("read_commit", "The message of a commit, and the files it changed.", []string{"commit"}, map[string]any{"commit": agentText("")}, aiCommitTool),
		read("list_branches", "Local and remote branches, the last used first, with how far each is from its upstream, and whether the main branch has all of its commits, here and on the server: a branch may be merged in one of them only. One merged by squash is not told as merged. It also says which remotes there are, and which branches another worktree has checked out. Before you say that a branch can be deleted, look at all of this: not the current one, the main one, or one that a worktree has. Without a remote, do not call a branch unpushed: say that there is none.", nil, map[string]any{}, aiBranchesTool),
		read("list_files", "The files of a folder. A large folder is told by its folders.", nil, map[string]any{"folder": agentText("The whole repository if left out.")}, aiFilesTool),
		read("read_file", "A file with line numbers.", []string{"file"}, map[string]any{
			"file": agentText(agentFileHelp), "ref": agentText("As it was in this commit or branch."), "first_line": agentLine(""), "last_line": agentLine(""),
		}, aiFileTool),
		read("search_code", "Search the files for a text.", []string{"text"}, map[string]any{
			"text": agentText("Taken word for word, | as well, without regexp."), "folder": agentText("This folder or file only."), "regexp": yes("text is a POSIX extended regular expression, such as foo|bar or [0-9]+. It has no \\d, (?i) or lookaround, and ignores case unless match_case is set."), "match_case": yes(""),
		}, aiSearchTool),
		read("blame_lines", "Which commit last changed each line of a file, with its author and date.", []string{"file"}, map[string]any{
			"file": agentText(agentFileHelp), "first_line": agentLine("Name the lines you need: a whole file is long."), "last_line": agentLine(""), "ref": agentText("As it was in this commit or branch, such as the one before a commit: abc1234^."),
		}, aiBlameTool),
		read("search_history", "The commits that added or removed a piece of code: when it came in, or went. Searches what commits changed, not their messages.", []string{"text"}, map[string]any{
			"text": agentText("The code, word for word and with its case."), "regexp": yes("text is a POSIX extended regular expression, and a commit counts when a line it changed matches."),
			"file": agentText("This file or folder only, which is faster."), "ref": agentText("Branch, tag or commit to begin from. HEAD if left out."),
			"since": agentText("Date, such as 2026-01-31."), "oldest_first": yes("For who brought it in."), "limit": agentMost(100, 20),
		}, aiHistoryTool),
	)
}

// aiShared are the tools of coding agents that a chat has too.
var aiShared = []string{
	"search_change_requests", "get_change_request", "get_commit_checks", "get_check_log", "search_issues", "get_issue",
	"list_hooks", "list_journal", "list_annotations",
	"get_command_log", "get_app_errors", "get_hook_runs", "get_diagnostics", "get_resource_usage", "get_repository_health",
	"search_workbench", "list_recent_commits", "show_workbench",
	"show_compare", "show_graph", "show_commit", "show_changes", "show_conflicts", "show_file", "show_file_history", "show_change_request", "show_issue", "show_page",
}

// aiOffersBefore are tools that chats had once. Their buttons in older chats
// still work.
var aiOffersBefore = []string{"prepare_commit", "prepare_change_request", "prepare_rebase_plan", "prepare_review"}

// aiTools are those of a chat. In one about a repository, no tool reads another.
func aiTools(chat *aiChat, settings appSettings) []aiTool {
	var tools []aiTool
	for _, action := range aiOwnTools() {
		tools = append(tools, aiTool{agentAction: action})
	}
	for _, action := range agentActions() {
		if !slices.Contains(aiShared, action.name) ||
			action.group == agentGroupLogs && !settings.AgentLogs ||
			action.group == agentGroupWorkbench && (chat.Repo != "" || !settings.AgentWorkbench) {
			continue
		}
		tools = append(tools, aiTool{agentAction: action, offer: action.needsUser()})
	}
	for i := range tools {
		tool := &tools[i]
		properties, _ := tool.input["properties"].(map[string]any)
		properties = maps.Clone(properties)
		// The words beside a page are for an agent that is elsewhere.
		delete(properties, "note")
		delete(properties, "where")
		if chat.Repo != "" {
			delete(properties, "repo")
		}
		tool.input = maps.Clone(tool.input)
		if tool.opensNow() {
			properties[aiNow] = map[string]any{"type": "boolean", "description": "Set it when the user asked to open or show this: it opens at once. Left out, the user gets a button."}
		}
		tool.input["properties"] = properties
	}
	return tools
}

// aiNow is the argument that has a page open without a button.
const aiNow = "now"

func (tool aiTool) opensNow() bool { return tool.offer && strings.HasPrefix(tool.name, "show_") }

func aiToolList(tools []aiTool) []aichat.Tool {
	list := make([]aichat.Tool, 0, len(tools))
	for _, tool := range tools {
		schema, _ := json.Marshal(tool.input)
		list = append(list, aichat.Tool{Name: tool.name, Help: tool.help, Schema: schema})
	}
	return list
}

// check says what is wrong with the arguments before a button is offered.
func (tool aiTool) check(args json.RawMessage) error {
	given := map[string]json.RawMessage{}
	if err := json.Unmarshal(args, &given); err != nil {
		return agentFail("invalid_params", "the arguments are no object")
	}
	properties, _ := tool.input["properties"].(map[string]any)
	for name := range given {
		if _, ok := properties[name]; !ok {
			return agentFail("invalid_params", "%s has no argument %q", tool.name, name)
		}
	}
	required, _ := tool.input["required"].([]string)
	for _, name := range required {
		if _, ok := given[name]; !ok {
			return agentFail("invalid_params", "%s needs %q", tool.name, name)
		}
	}
	return nil
}

// aiArguments are those of a call as its action takes them: with the repository
// that the chat is about.
func aiArguments(action agentAction, chat *aiChat, args json.RawMessage) json.RawMessage {
	properties, _ := action.input["properties"].(map[string]any)
	given := map[string]json.RawMessage{}
	if json.Unmarshal(args, &given) != nil {
		return args
	}
	_, now := given[aiNow]
	_, takes := properties["repo"]
	if takes = takes && chat.Repo != ""; !takes && !now {
		return args
	}
	if delete(given, aiNow); takes {
		given["repo"], _ = json.Marshal(chat.Repo)
	}
	whole, err := json.Marshal(given)
	if err != nil {
		return args
	}
	return whole
}

// aiCall runs an action for a chat, without the desk of the coding agents: it
// needs no permission of theirs, and is not listed among what they did.
func (s *shell) aiCall(ctx context.Context, action agentAction, chat *aiChat, args json.RawMessage, pressed bool) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, action.limit)
	defer cancel()
	who := agentCaller{Session: "chat-" + chat.ID, own: true}
	task := &agentTask{id: rand.Text(), action: action.name, caller: who, cancel: cancel, status: agentRunning, since: time.Now(), changed: make(chan struct{})}
	result, err := action.run(&agentCall{shell: s, ctx: ctx, task: task, who: who, args: aiArguments(action, chat, args), asked: true, pressed: pressed})
	return result, err
}

func aiActionByName(name string) (agentAction, bool) {
	for _, action := range aiOwnTools() {
		if action.name == name {
			return action, true
		}
	}
	return agentActionByName(name)
}

// aiOffered is what the model gets for a button. Told only that nothing was
// opened, it took the button for a failure.
const aiOffered = "Done: a button for this is in the chat now, and it works. The user has not pressed it yet. Tell them that it is there and what it does."

// aiOfferedBefore is what chats of older versions have in its place.
const aiOfferedBefore = "A button for this is in the chat now. Nothing was opened or filled in: the user decides."

func aiIsOffer(result aichat.Result) bool {
	return !result.Failed && (result.Text == aiOffered || result.Text == aiOfferedBefore)
}

// use does what the model asks for and gives the result.
func (w *aiWork) use(call aichat.Call, limit int) (result aichat.Result) {
	result.ID = call.ID
	fail := func(err error) aichat.Result {
		result.Text, result.Failed = aiCut(repository.RedactSecrets(asAgentError(err).Message), limit), true
		return result
	}
	result.Text, result.Failed = "lazygitGo could not finish this.", true
	defer safego.Recover()
	var tools []aiTool
	if err := w.onMain(func() { tools = aiTools(w.chat, *w.shell.currentSettings()) }); err != nil {
		return fail(err)
	}
	// Only what the chat was given can be used, whatever the model asks for.
	at := slices.IndexFunc(tools, func(tool aiTool) bool { return tool.name == call.Name })
	if at < 0 {
		return fail(agentFail("unsupported", "there is no tool %s in this chat", shorten(call.Name, 60)))
	}
	if err := tools[at].check(call.Arguments); err != nil {
		return fail(err)
	}
	var asked struct {
		Now bool `json:"now"`
	}
	_ = json.Unmarshal(call.Arguments, &asked)
	now := asked.Now && tools[at].opensNow()
	if tools[at].offer && !now {
		result.Text, result.Failed = aiOffered, false
		return result
	}
	// The one that knows of repo.
	action, _ := aiActionByName(call.Name)
	writing := false
	// The scan is a dialog in front of the chat, and has the keyboard.
	_ = w.onMain(func() { writing = !action.reads && action.name != aiScanTool && w.shell.ai.view.writing() })
	found, err := w.shell.aiCall(w.ctx, action, w.chat, call.Arguments, now)
	if writing {
		// A page that came up behind the chat leaves it the keyboard.
		_ = w.onMain(func() {
			if v := &w.shell.ai.view; v.shown() && v.field.Valid() && !v.writing() {
				v.field.Focus()
			}
		})
	}
	if err != nil {
		return fail(err)
	}
	text, plain := found.(string)
	if !plain {
		content, err := json.Marshal(found)
		if err != nil {
			return fail(err)
		}
		text = redactJSON(string(content))
	}
	result.Text, result.Failed = aiCut(text, limit), false
	return result
}

var jsonText = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

// redactJSON takes the secrets out of each text in a JSON value, which stays one.
func redactJSON(content string) string {
	return jsonText.ReplaceAllStringFunc(content, func(quoted string) string {
		var text string
		if json.Unmarshal([]byte(quoted), &text) != nil {
			return quoted
		}
		clean := repository.RedactSecrets(text)
		if clean == text {
			return quoted
		}
		whole, _ := json.Marshal(clean)
		return string(whole)
	})
}

// openAIOffer does what a button of the chat is for.
func (s *shell) openAIOffer(chat *aiChat, call aichat.Call) {
	action, ok := aiActionByName(call.Name)
	if !ok || call.Name != aiOpenTool && call.Name != aiPanelTool && call.Name != aiServerChangeTool && call.Name != aiFetchTool && (!slices.Contains(aiShared, call.Name) && !slices.Contains(aiOffersBefore, call.Name) || !action.needsUser()) {
		return
	}
	if chat.opened == nil {
		chat.opened = map[string]string{}
	}
	if chat.opened[call.ID] == aiOpening {
		return
	}
	chat.opened[call.ID] = aiOpening
	safego.Go(func() {
		err := errors.New("lazygitGo could not finish this")
		defer func() {
			s.postMain(func() {
				chat.opened[call.ID] = aiOfferEnded(call.Name, err)
				s.invalidate()
			})
		}()
		defer safego.Recover()
		_, err = s.aiCall(context.Background(), action, chat, call.Arguments, true)
	})
}

// aiOpening is that a button is at work.
const aiOpening = "\x00"

// aiCut keeps the start of a text, up to the end of a line, and says so.
func aiCut(text string, most int) string {
	if len(text) <= most {
		return text
	}
	at := most
	for at > 0 && !utf8.RuneStart(text[at]) {
		at--
	}
	if line := strings.LastIndexByte(text[:at], '\n'); line > at/2 {
		at = line
	}
	return fmt.Sprintf("%s\n[Cut here: %d of %d bytes are shown. Ask for less, such as one file or some lines.]", text[:at], at, len(text))
}

// --- the chat's own tools ---

// reader is the repository that a call names.
func (c *agentCall) reader(repo string) (repository.ChatReader, error) {
	target, err := c.openTarget(repo)
	if err != nil {
		return nil, err
	}
	var session repository.Session
	if err := c.onMain(func() error { session = target.tab.app.session; return nil }); err != nil {
		return nil, err
	}
	reader, ok := session.(repository.ChatReader)
	if !ok {
		return nil, agentFail("unsupported", "this repository cannot be read here")
	}
	return reader, nil
}

// aiRead is a tool whose answer is text. empty is what to say of none.
func aiRead[T any](repo func(T) string, empty string, run func(context.Context, repository.ChatReader, T) (string, error)) func(*agentCall) (any, error) {
	return func(c *agentCall) (any, error) {
		var args T
		if err := c.read(&args); err != nil {
			return nil, err
		}
		reader, err := c.reader(repo(args))
		if err != nil {
			return nil, err
		}
		text, err := run(c.ctx, reader, args)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(text) == "" {
			return empty, nil
		}
		return repository.RedactSecrets(strings.ToValidUTF8(text, "�")), nil
	}
}

type aiRepoArgs struct {
	Repo string `json:"repo"`
}

func (args aiRepoArgs) repo() string { return args.Repo }

var aiStatusTool = aiRead(aiRepoArgs.repo, "Nothing is changed.", func(ctx context.Context, r repository.ChatReader, _ aiRepoArgs) (string, error) {
	return r.ChatStatus(ctx)
})

var aiReadBranches = aiRead(aiRepoArgs.repo, "There is no branch yet.", func(ctx context.Context, r repository.ChatReader, _ aiRepoArgs) (string, error) {
	return r.ChatBranches(ctx)
})

type aiDiffArgs struct {
	Repo     string `json:"repo"`
	Staged   bool   `json:"staged"`
	Unstaged bool   `json:"unstaged"`
	Commit   string `json:"commit"`
	Base     string `json:"base"`
	Head     string `json:"head"`
	File     string `json:"file"`
	Names    bool   `json:"names_only"`
}

var aiDiffTool = aiRead(func(args aiDiffArgs) string { return args.Repo }, "There is no difference.",
	func(ctx context.Context, r repository.ChatReader, args aiDiffArgs) (string, error) {
		if args.Head != "" && args.Base == "" {
			return "", agentFail("invalid_params", "head needs base")
		}
		return r.ChatDiff(ctx, repository.ChatDiff{All: args.Staged == args.Unstaged && args.Commit == "" && args.Base == "", Staged: args.Staged, Commit: args.Commit, Base: args.Base, Head: args.Head, File: args.File, Names: args.Names})
	})

type aiLogArgs struct {
	Repo   string `json:"repo"`
	Ref    string `json:"ref"`
	File   string `json:"file"`
	Author string `json:"author"`
	Words  string `json:"words"`
	Since  string `json:"since"`
	Limit  int    `json:"limit"`
}

var aiLogTool = aiRead(func(args aiLogArgs) string { return args.Repo }, "No commit matches.",
	func(ctx context.Context, r repository.ChatReader, args aiLogArgs) (string, error) {
		return r.ChatLog(ctx, repository.ChatLog{Ref: args.Ref, File: args.File, Author: args.Author, Words: args.Words, Since: args.Since, Most: cmp.Or(args.Limit, 30)})
	})

type aiCommitArgs struct {
	Repo   string `json:"repo"`
	Commit string `json:"commit"`
}

var aiCommitTool = aiRead(func(args aiCommitArgs) string { return args.Repo }, "The commit is empty.",
	func(ctx context.Context, r repository.ChatReader, args aiCommitArgs) (string, error) {
		return r.ChatCommit(ctx, args.Commit)
	})

type aiFilesArgs struct {
	Repo   string `json:"repo"`
	Folder string `json:"folder"`
}

var aiFilesTool = aiRead(func(args aiFilesArgs) string { return args.Repo }, "There are no files there.",
	func(ctx context.Context, r repository.ChatReader, args aiFilesArgs) (string, error) {
		files, err := r.ChatFiles(ctx, args.Folder)
		if err != nil {
			return "", err
		}
		return aiFileList(files, args.Folder), nil
	})

// aiFilesMost is how many files are named one by one.
const aiFilesMost = 400

func aiFileList(files []string, folder string) string {
	if len(files) <= aiFilesMost {
		return strings.Join(files, "\n")
	}
	folder = strings.Trim(strings.TrimPrefix(folder, "./"), "/")
	if folder == "." {
		folder = ""
	}
	if folder != "" {
		folder += "/"
	}
	inside := map[string]int{}
	for _, file := range files {
		name, _, deeper := strings.Cut(strings.TrimPrefix(file, folder), "/")
		if deeper {
			name += "/"
		}
		inside[folder+name]++
	}
	lines := []string{fmt.Sprintf("%d files. A folder is given with how many it holds.", len(files))}
	for _, name := range slices.Sorted(maps.Keys(inside)) {
		if strings.HasSuffix(name, "/") {
			name = fmt.Sprintf("%s (%d)", name, inside[name])
		}
		lines = append(lines, name)
	}
	return strings.Join(lines, "\n")
}

type aiFileArgs struct {
	Repo  string `json:"repo"`
	File  string `json:"file"`
	Ref   string `json:"ref"`
	First int    `json:"first_line"`
	Last  int    `json:"last_line"`
}

var aiFileTool = aiRead(func(args aiFileArgs) string { return args.Repo }, "The file is empty.",
	func(ctx context.Context, r repository.ChatReader, args aiFileArgs) (string, error) {
		text, err := r.ChatFile(ctx, args.File, args.Ref)
		if err != nil || text == "" {
			return "", err
		}
		if strings.ContainsRune(text[:min(len(text), 8000)], 0) {
			return "", agentFail("unsupported", "%s is no text", args.File)
		}
		// Before the lines are cut out, so that a key over several of them is seen.
		odd := !utf8.ValidString(text)
		lines := strings.Split(strings.TrimSuffix(repository.RedactSecrets(text), "\n"), "\n")
		first, last := max(args.First, 1), len(lines)
		if args.Last > 0 {
			last = min(args.Last, last)
		}
		if first > last {
			return "", agentFail("invalid_params", "the file has %d lines", len(lines))
		}
		var out strings.Builder
		for i := first; i <= last; i++ {
			fmt.Fprintf(&out, "%d\t%s\n", i, aiLine(strings.TrimSuffix(lines[i-1], "\r")))
		}
		if odd {
			out.WriteString("[This file is not in UTF-8. What could not be read is shown as \uFFFD; no tool here reads it better.]\n")
		}
		return out.String(), nil
	})

// aiLineMost is how much of one line the model gets: a file that is all one line
// would fill an answer, and no smaller part of it can be asked for.
const aiLineMost = 4000

func aiLine(line string) string {
	if len(line) <= aiLineMost {
		return line
	}
	return strings.ToValidUTF8(line[:aiLineMost], "") + fmt.Sprintf("… [This line has %d bytes. Only its start can be read, here and with any other tool.]", len(line))
}

type aiSearchArgs struct {
	Repo   string `json:"repo"`
	Text   string `json:"text"`
	Folder string `json:"folder"`
	Regexp bool   `json:"regexp"`
	Case   bool   `json:"match_case"`
}

var aiSearchTool = aiRead(func(args aiSearchArgs) string { return args.Repo }, "Nothing was found.",
	func(ctx context.Context, r repository.ChatReader, args aiSearchArgs) (string, error) {
		found, err := r.ChatSearch(ctx, repository.ChatSearch{Text: args.Text, Folder: args.Folder, Regexp: args.Regexp, Case: args.Case})
		if found == "" && err == nil && !args.Regexp && strings.Contains(args.Text, "|") {
			return "Nothing was found. The text was taken word for word, with the | in it: set regexp to look for one or the other.", nil
		}
		lines := strings.Split(found, "\n")
		for i, line := range lines {
			if len(line) > 400 {
				lines[i] = strings.ToValidUTF8(line[:400], "") + "…"
			}
		}
		return strings.Join(lines, "\n"), err
	})

type aiBlameArgs struct {
	Repo  string `json:"repo"`
	File  string `json:"file"`
	Ref   string `json:"ref"`
	First int    `json:"first_line"`
	Last  int    `json:"last_line"`
}

var aiBlameTool = aiRead(func(args aiBlameArgs) string { return args.Repo }, "The file is empty.",
	func(ctx context.Context, r repository.ChatReader, args aiBlameArgs) (string, error) {
		if args.Last > 0 && args.Last < args.First {
			return "", agentFail("invalid_params", "last_line is before first_line")
		}
		return r.ChatBlame(ctx, repository.ChatBlame{File: args.File, Ref: args.Ref, First: args.First, Last: args.Last})
	})

type aiHistoryArgs struct {
	Repo   string `json:"repo"`
	Text   string `json:"text"`
	File   string `json:"file"`
	Ref    string `json:"ref"`
	Since  string `json:"since"`
	Regexp bool   `json:"regexp"`
	Oldest bool   `json:"oldest_first"`
	Limit  int    `json:"limit"`
}

var aiHistoryTool = aiRead(func(args aiHistoryArgs) string { return args.Repo }, "No commit added or removed it. The text is taken with its case and spaces.",
	func(ctx context.Context, r repository.ChatReader, args aiHistoryArgs) (string, error) {
		return r.ChatPickaxe(ctx, repository.ChatPickaxe{Text: args.Text, File: args.File, Ref: args.Ref, Since: args.Since,
			Regexp: args.Regexp, Oldest: args.Oldest, Most: cmp.Or(args.Limit, 20)})
	})

// aiToolWords is what the chat shows for a tool of its own.
var aiToolWords = map[string]string{
	"git_status": "Uncommitted files", "read_diff": "Read changes", "list_commits": "Looked through commits", "read_commit": "Read a commit",
	"blame_lines": "Traced lines to their commits", "search_history": "Searched the changes of commits", aiHelpTool: "Looked in the app's guide", aiSettingsTool: "Read the app's settings",
	"list_branches": "Listed branches", "list_files": "Listed files", "read_file": "Read a file", "search_code": "Searched the code",
	"search_change_requests": "Searched pull requests", "get_change_request": "Read a pull request", "get_check_log": "Read a CI log", "get_commit_checks": "Read the CI results",
	"search_issues": "Searched issues", "get_issue": "Read an issue", "list_hooks": "Listed hooks", "list_journal": "Read the safety journal",
	"list_annotations": "Read the notes on code", "get_command_log": "Read the command log", "get_app_errors": "Read the app's errors",
	"get_diagnostics": "Read the app's state", "get_resource_usage": "Measured the app's memory", "get_repository_health": "Checked the repository's health",
	"get_hook_runs": "Read the hook results", aiFindTool: "Looked through your repositories", "list_repositories": "Looked through your repositories", // in older chats
	aiOpenTool:    "Opened a repository",
	aiPanelTool:   "Changed the folder panel",
	aiScanTool:    "Searched a folder for repositories",
	aiServersTool: "Looked at the language servers", aiServerChangeTool: "Language servers", aiFetchTool: "Fetch from the remotes",
	aiAgentsTool: "Looked at your agents", aiGoAgentTool: "Went to an agent's terminal", aiAgentWorkTool: "Read what an agent changed",
	"search_workbench": "Searched the Workbench", "list_recent_commits": "Looked through recent commits", "show_workbench": "Workbench",
	"show_compare": "Comparison", "show_graph": "Commit graph", "show_commit": "Commit", "show_changes": "Uncommitted changes", "show_conflicts": "Conflicts", "show_file": "File",
	"show_file_history": "File history", "show_change_request": "Pull request", "show_issue": "Issue", "show_page": "Page",
	// In older chats.
	"prepare_commit": "Commit message", "prepare_change_request": "New pull request", "prepare_rebase_plan": "Rebase plan", "prepare_review": "Review",
}

// aiPlace is the repository that a call of aiOpenTool names.
func aiPlace(call aichat.Call) string {
	var args struct {
		Repository string `json:"repository"`
	}
	_ = json.Unmarshal(call.Arguments, &args)
	return aiShown(args.Repository)
}

// aiShown is a place as the model wrote it, fit to be shown.
func aiShown(place string) string {
	return shorten(redactDiagnostics(strings.Join(strings.Fields(place), " ")), 200)
}

// aiAbout is what a call was for, in a few words.
func aiAbout(call aichat.Call) string {
	about, repo := agentUseAbout(call.Arguments)
	var args struct {
		Folder string `json:"folder"`
		Staged bool   `json:"staged"`
		Page   string `json:"page"`
		First  int    `json:"first_line"`
		Last   int    `json:"last_line"`
		Line   int    `json:"line"`
		File   string `json:"file"`
		Text   string `json:"text"`
	}
	_ = json.Unmarshal(call.Arguments, &args)
	switch {
	case call.Name == "show_page":
		return agentPageTitle(args.Page)
	case call.Name == aiPanelTool:
		page := ""
		if section := agentSectionNamed(args.Page); section >= 0 {
			page = tr(workspaceSections[section])
		}
		if place := aiPlace(call); place != "" {
			return joinWords(repoName(place), page)
		}
		return page
	case call.Name == aiOpenTool:
		return repoName(aiPlace(call))
	case call.Name == "search_code", call.Name == "search_history":
		about = "“" + shorten(strings.Join(strings.Fields(args.Text), " "), 60) + "”"
	case args.File != "" && args.First > 0 && args.Last > 0:
		about = fmt.Sprintf("%s:%d–%d", args.File, args.First, args.Last)
	case args.File != "" && args.Line > 0:
		about = fmt.Sprintf("%s:%d", args.File, args.Line)
	}
	return cmp.Or(about, args.Folder, args.Page, repo)
}

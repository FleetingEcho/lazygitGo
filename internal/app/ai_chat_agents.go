package app

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// What a chat knows of the coding agents in the terminals: which there are, which
// of them waits for the user, and what each changed (agent_work.go). It reads, and
// goes to a terminal at the user's word; nothing is typed into one, and what a
// terminal shows is not told.

const (
	aiAgentsTool    = "list_agents"
	aiGoAgentTool   = "go_to_agent"
	aiAgentWorkTool = "read_agent_work"
	// aiWorkPatchMost is where the changes of many files are cut.
	aiWorkPatchMost = 60_000
	aiWorkOthers    = 8
)

func aiAgentTools() []agentAction {
	return []agentAction{
		{
			name: aiAgentsTool, reads: true, limit: agentReadLimit, run: listAgentsAction,
			help:  "The coding agents that run in the app's terminals, in every repository, those that need the user first: what each works on, its state and for how long, its repository, and how much it changed last. Use it for who waits, who is done, or what goes on. Not what their terminals show.",
			input: agentInput(nil, map[string]any{}),
		},
		{
			name: aiGoAgentTool, limit: agentShowLimit, run: goToAgentAction,
			help:  "Show the terminal of an agent. It goes there at once, so call it only when the user asks for it. Nothing is typed there: the user answers the agent.",
			input: agentInput([]string{"agent"}, map[string]any{"agent": agentText("Its id from list_agents.")}),
		},
		{
			name: aiAgentWorkTool, reads: true, limit: 2 * time.Minute, run: readAgentWorkAction,
			help: "What an agent changed in its last piece of work, or in an earlier one: files, commits, Git commands that changed something, and what was changed after it. Also of agents that are gone. To review it, first read this, then with patch, file by file where there are many; judge the changes yourself and name problems as path:line.",
			input: agentInput(nil, map[string]any{
				"agent": agentText("Its id from list_agents. The last agent that worked in the repository if left out."),
				"work":  agentText("The id of an earlier piece of work, as this tool lists them."),
				"patch": map[string]any{"type": "boolean", "description": "The changes themselves."},
				"file":  agentText("The changes of this file only."),
				"repo":  agentText(agentRepoHelp),
			}),
		},
	}
}

type aiAgent struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Task  string `json:"task,omitempty"`
	State string `json:"state"`
	// Minutes is for how long it has been so.
	Minutes    int    `json:"minutes_in_state"`
	Workspace  string `json:"workspace,omitempty"`
	Repository string `json:"repository,omitempty"`
	Folder     string `json:"folder,omitempty"`
	Branch     string `json:"branch,omitempty"`
	StartedBy  string `json:"started_by_agent,omitempty"`
	OnScreen   bool   `json:"on_screen,omitempty"`
	Work       string `json:"last_work,omitempty"`

	folder string
	mark   agentMark
}

func (m agentMark) state() string {
	switch m {
	case markWaiting:
		return "needs_user"
	case markDone:
		return "finished_not_seen_yet"
	case markWorking:
		return "working"
	case markIdle:
		return "at_rest"
	}
	return "running"
}

// agentFolder is where an agent works, "" on another system.
func (st *terminalsState) agentFolder(entry agentEntry) string {
	if entry.run.Away || entry.tab != nil && entry.tab.app.location.IsRemote() {
		return ""
	}
	if entry.run.Folder != "" {
		return entry.run.Folder
	}
	if entry.tab != nil {
		if _, session := entry.tab.app.terminalSessionByID(entry.session); session != nil {
			if dir := cmp.Or(terminalReportedDir(session), session.startDir); dir != "" {
				return dir
			}
		}
	}
	if info, ok := st.infoOf(entry.ref); ok && info.Dir != "" {
		return info.Dir
	}
	return entry.path
}

// workOfAgent is the last piece of work of an agent that runs, nil for none.
func (s *shell) workOfAgent(entry agentEntry) (*agentWorkPlace, *agentWork) {
	place := s.workPlaceOfEntry(entry)
	if place == nil {
		return nil, nil
	}
	terminal := terminalTraceID(entry)
	for _, work := range slices.Backward(place.list) {
		if work.told() && work.Terminal == terminal && work.PID == entry.run.PID && work.Birth == entry.run.Birth {
			return place, work
		}
	}
	return place, nil
}

func (c *agentCall) frontWindow() *shell { return cmp.Or(c.shell.front.Load(), c.shell) }

func listAgentsAction(c *agentCall) (any, error) {
	if err := c.read(&struct{}{}); err != nil {
		return nil, err
	}
	result := struct {
		Waiting int       `json:"need_user"`
		Working int       `json:"working"`
		Agents  []aiAgent `json:"agents"`
		Note    string    `json:"note,omitempty"`
	}{Agents: []aiAgent{}}
	err := c.onMain(func() error {
		window := c.frontWindow()
		st := &window.terminals
		for _, entry := range st.agentEntries() {
			status := st.status[entry.pid]
			one := aiAgent{ID: entry.key, Name: entry.run.Name, mark: status.mark(), folder: st.agentFolder(entry),
				Workspace: st.entry(entry.terminals).name, StartedBy: st.parentOf(entry), OnScreen: window.activeTab().isTerminals() && st.onPage(entry)}
			if label := st.agentLabel(entry); label != entry.run.Name && label != entry.where {
				one.Task = shorten(label, 200)
			}
			if one.State = one.mark.state(); status != nil && !status.since.IsZero() {
				one.Minutes = int(time.Since(status.since).Minutes())
			}
			if one.folder == "" && entry.tab != nil && entry.tab.app.location.IsRemote() {
				one.Repository = entry.tab.path()
			}
			if place, work := window.workOfAgent(entry); work != nil {
				if one.Work = fmt.Sprintf("%d files and %d commits, until %s", work.Files, work.Commits, work.Ended.Format("2006-01-02 15:04")); work.goesOn() {
					one.Work = "goes on since " + work.Started.Format("2006-01-02 15:04")
				}
			} else if place == nil {
				one.Work = "not recorded in this terminal; " + aiAgentWorkTool + " has what is uncommitted instead"
			}
			switch one.mark {
			case markWaiting:
				result.Waiting++
			case markWorking:
				result.Working++
			}
			result.Agents = append(result.Agents, one)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range result.Agents {
		one := &result.Agents[i]
		if one.folder == "" {
			continue
		}
		if root := enclosingCheckout(cleanRepoPath(one.folder)); root != "" {
			one.Repository = root
			if identity, ok := localRecentIdentity(root); ok {
				one.Branch = identity.branch
			}
		} else {
			one.Folder = one.folder
		}
	}
	slices.SortStableFunc(result.Agents, func(a, b aiAgent) int { return cmp.Compare(b.mark, a.mark) })
	if len(result.Agents) == 0 {
		result.Note = "No coding agent runs in the app's terminals now. Those started elsewhere are not known here. " + aiAgentWorkTool + " still has what earlier ones did in a repository."
	}
	return &result, nil
}

// agentNamed is the agent of an id. It is for the main thread.
func (s *shell) agentNamed(id string) (agentEntry, error) {
	entry, ok := s.terminals.agentEntry(strings.TrimSpace(id))
	if !ok {
		return entry, agentFail("target_not_found", "no agent runs there any more; %s has those there are", aiAgentsTool)
	}
	return entry, nil
}

func goToAgentAction(c *agentCall) (any, error) {
	var args struct {
		Agent string `json:"agent"`
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	result := struct {
		Shown string `json:"shown"`
		State string `json:"state"`
		Note  string `json:"note"`
	}{Note: "Its terminal is on screen now. Nothing was typed there."}
	return &result, c.onMain(func() error {
		window := c.frontWindow()
		entry, err := window.agentNamed(args.Agent)
		if err != nil {
			return err
		}
		if a := window.activeApp(); a != nil && a.dialogOpen(true, false) {
			return agentFail("busy", "a dialog is open in lazygitGo; nothing was shown")
		}
		result.Shown, result.State = window.terminals.agentLabel(entry), window.terminals.status[entry.pid].mark().state()
		writing := window.ai.view.writing()
		window.goToTerminal(entry.key)
		if writing {
			// The rest of what the user writes is for the chat, not for the agent.
			for _, t := range append(window.allTabs(), window.terminals.target) {
				if t != nil && t.app != nil && strings.HasPrefix(t.app.keyboardFocus, "terminal-") {
					t.app.keyboardFocus = ""
				}
			}
			window.ai.view.field.Focus()
		}
		return nil
	})
}

type aiWorkArgs struct {
	Agent string `json:"agent"`
	Work  string `json:"work"`
	Patch bool   `json:"patch"`
	File  string `json:"file"`
	Repo  string `json:"repo"`
}

func readAgentWorkAction(c *agentCall) (any, error) {
	var args aiWorkArgs
	if err := c.read(&args); err != nil {
		return nil, err
	}
	var window *shell
	var place *agentWorkPlace
	var work *agentWork
	var kept agentWork
	var with func(context.Context, func(agentWorkSession) error) error
	folder, who, others := "", "", []string{}
	target := agentTarget{}
	if args.Agent == "" {
		var err error
		if target, err = c.target(args.Repo); err != nil {
			return nil, err
		}
		folder = target.path
	}
	if err := c.onMain(func() error {
		window = c.frontWindow()
		if args.Agent != "" {
			entry, err := window.agentNamed(args.Agent)
			if err != nil {
				return err
			}
			who, folder = window.terminals.agentLabel(entry), window.terminals.agentFolder(entry)
			place, work = window.workOfAgent(entry)
		} else if target.tab != nil && !target.tab.app.cardOnly {
			place = window.workPlaceOf(target.tab.app)
		} else if entry := (agentEntry{path: target.path}); filepath.IsAbs(target.path) {
			place = window.workPlaceOfEntry(entry)
		}
		if place == nil {
			return nil
		}
		for _, one := range slices.Backward(place.list) {
			if !one.told() {
				continue
			}
			if one.ID == args.Work || args.Work == "" && args.Agent == "" && work == nil {
				work = one
			} else if len(others) < aiWorkOthers {
				others = append(others, fmt.Sprintf("%s  %s  %s  %s  %d files, %d commits", one.ID, one.Started.Format("2006-01-02 15:04"), one.Agent.Name, shorten(one.Title, 100), one.Files, one.Commits))
			}
		}
		if args.Work != "" && (work == nil || work.ID != args.Work) {
			return agentFail("target_not_found", "there is no such piece of work here any more")
		}
		if work != nil {
			kept, with = *work, window.workSession(place)
			kept.Commands = slices.Clone(work.Commands)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	root := folder
	if place != nil {
		root = place.root
	}
	// A chat about one repository reads no other, except its worktrees.
	if args.Agent != "" && args.Repo != "" && !samePath(root, args.Repo) {
		home := gitHome(enclosingCheckout(cleanRepoPath(root)))
		if home == "" || home != gitHome(enclosingCheckout(cleanRepoPath(args.Repo))) {
			return nil, agentFail("unsupported", "this agent works in another repository, %s, which this chat does not read; the user can begin a general chat", cmp.Or(root, "on another system"))
		}
	}
	if work == nil {
		if place != nil && args.Agent == "" {
			return "No agent in a terminal of the app changed anything in " + place.root + " yet, as far as it was recorded.", nil
		}
		return c.unrecordedWork(folder, who, args)
	}
	var out strings.Builder
	err := with(c.ctx, func(session agentWorkSession) error {
		return writeAgentWork(c.ctx, &out, session, place.root, kept, args)
	})
	if err != nil {
		return nil, err
	}
	if len(others) > 0 && !args.Patch && args.File == "" {
		fmt.Fprintf(&out, "\nOther pieces of work here, the newest first (give the id as work):\n%s\n", strings.Join(others, "\n"))
	}
	return repository.RedactSecrets(strings.ToValidUTF8(out.String(), "�")), nil
}

// writeAgentWork tells of a piece of work that was recorded. Of one that goes on it
// takes the files as they are.
func writeAgentWork(ctx context.Context, out *strings.Builder, session agentWorkSession, root string, work agentWork, args aiWorkArgs) error {
	before, after := work.Before.State, cmp.Or(work.Left, work.After.State)
	head := work.After.Head
	now := ""
	if states, ok := session.(interface {
		WorktreeStateCommit(context.Context, string) (string, error)
		Standing(context.Context) (repository.Standing, error)
	}); ok {
		var err error
		// No ref holds this state: it is for this answer only.
		if now, err = states.WorktreeStateCommit(ctx, root); err != nil {
			return err
		}
		if work.goesOn() {
			standing, err := states.Standing(ctx)
			if err != nil {
				return err
			}
			after, head = now, standing.Head
		}
	}
	if after == "" {
		return agentFail("unsupported", "the work that goes on cannot be read here")
	}
	files, err := session.CompareFiles(ctx, before, after, repository.DiffOptions{})
	if err != nil {
		return err
	}
	if args.Patch || args.File != "" {
		return writeAgentPatch(ctx, out, session, before, after, files, args.File, root)
	}
	until := "until " + work.Ended.Format("2006-01-02 15:04")
	if work.goesOn() {
		until = "and it goes on"
	}
	fmt.Fprintf(out, "%s: %s\nRepository: %s\nBranch: %s\nFrom %s %s\n", work.Agent.Name, cmp.Or(work.Title, "no title"), root,
		cmp.Or(work.After.Branch, work.Before.Branch, "none"), work.Started.Format("2006-01-02 15:04"), until)
	out.WriteString("What the user, another agent or a pull changed in the folder meanwhile is in it as well.\n")
	if work.Left != "" && work.Left != work.After.State {
		out.WriteString("Without what the user has rolled back since.\n")
	}
	later := map[string]bool{}
	if !work.goesOn() && now != "" {
		changed, err := session.CompareFiles(ctx, after, now, repository.DiffOptions{})
		if err != nil {
			return err
		}
		for _, file := range changed {
			later[file.Path], later[file.PreviousPath] = true, true
		}
	}
	fmt.Fprintf(out, "\n%d files:\n", len(files))
	for i, file := range files {
		if i == aiFilesMost {
			fmt.Fprintf(out, "and %d more\n", len(files)-i)
			break
		}
		fmt.Fprintf(out, "%s %s", file.Status, file.Path)
		if file.PreviousPath != "" && file.PreviousPath != file.Path {
			out.WriteString(" (was " + file.PreviousPath + ")")
		}
		if !file.LinesSkipped {
			fmt.Fprintf(out, " +%d -%d", file.LinesAdded, file.LinesDeleted)
		}
		if later[file.Path] {
			out.WriteString(" [changed again after this work]")
		}
		out.WriteString("\n")
	}
	commits, lost, err := agentCommits(ctx, session, work.Before.Head, head)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "\n%d commits:\n", len(commits))
	for _, commit := range commits[:min(len(commits), 50)] {
		fmt.Fprintf(out, "%s %s\n", commit.Hash[:min(len(commit.Hash), 10)], commit.Subject)
	}
	if lost > 0 {
		fmt.Fprintf(out, "%d commits that were on the branch before are not on it any more.\n", lost)
	}
	ran := slices.DeleteFunc(work.Commands, agents.GitCommand.Reads)
	if len(ran) > 0 {
		out.WriteString("\nGit commands that changed something:\n")
	}
	for _, command := range ran[max(len(ran)-40, 0):] {
		fmt.Fprintf(out, "git %s", shorten(strings.Join(command.Arguments, " "), 300))
		if command.Code > 0 {
			fmt.Fprintf(out, " (failed with %d)", command.Code)
		}
		out.WriteString("\n")
	}
	return nil
}

func writeAgentPatch(ctx context.Context, out *strings.Builder, session agentWorkSession, before, after string, files []repository.CommitFile, only, root string) error {
	if only != "" {
		name, err := agentPath(root, only)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(files, func(file repository.CommitFile) bool { return file.Path == name || file.PreviousPath == name })
		if at < 0 {
			return agentFail("target_not_found", "this work did not change %s", shorten(name, 200))
		}
		files = files[at : at+1]
	}
	for i, file := range files {
		diff, err := session.CompareFileDiff(ctx, before, after, file, repository.DiffOptions{ContextLines: 3})
		if err != nil {
			return err
		}
		out.WriteString(strings.TrimRight(diff.Patch, "\n") + "\n")
		if left := len(files) - i - 1; left > 0 && out.Len() > aiWorkPatchMost {
			fmt.Fprintf(out, "[%d more files are not here. Ask for each with file.]\n", left)
			break
		}
	}
	if len(files) == 0 {
		out.WriteString("No file is changed.\n")
	}
	return nil
}

// unrecordedWork stands for the work of an agent whose terminal belongs to no
// repository, as those of a workspace: what is uncommitted where it works.
func (c *agentCall) unrecordedWork(folder, who string, args aiWorkArgs) (any, error) {
	root := ""
	if folder != "" {
		root = enclosingCheckout(cleanRepoPath(folder))
	}
	if root == "" {
		return nil, agentFail("unsupported", "what this agent changes is not known: it works in no Git repository of this computer")
	}
	opened, err := repository.Opener{}.Open(c.ctx, root)
	if err != nil {
		return nil, err
	}
	if closer, ok := opened.(io.Closer); ok {
		defer closer.Close()
	}
	reader, ok := opened.(repository.ChatReader)
	if !ok {
		return nil, agentFail("unsupported", "this repository cannot be read here")
	}
	var out strings.Builder
	fmt.Fprintf(&out, "%s works in %s. No record tells its changes from others: this is everything uncommitted there, also by the user.\n", cmp.Or(who, "The agent"), root)
	type part struct {
		title string
		read  func() (string, error)
	}
	diff := func(staged bool) func() (string, error) {
		return func() (string, error) {
			return reader.ChatDiff(c.ctx, repository.ChatDiff{Staged: staged, File: args.File})
		}
	}
	parts := []part{{"Staged", diff(true)}, {"Not staged", diff(false)}}
	if !args.Patch && args.File == "" {
		parts = []part{
			{"Uncommitted", func() (string, error) { return reader.ChatStatus(c.ctx) }},
			{"The latest commits, by anyone", func() (string, error) { return reader.ChatLog(c.ctx, repository.ChatLog{Most: 10}) }},
		}
	} else {
		out.WriteString("New files that were never added are not in a patch: read_file has them.\n")
	}
	for _, one := range parts {
		text, err := one.read()
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&out, "\n%s:\n%s\n", one.title, cmp.Or(strings.TrimRight(text, "\n"), "nothing"))
	}
	return repository.RedactSecrets(strings.ToValidUTF8(out.String(), "�")), nil
}

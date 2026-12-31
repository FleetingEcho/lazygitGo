package app

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The other pages of a repository that an agent can open.

// shownPage is what the caller is told of a page that has no counts of its own.
type shownPage struct {
	Page       string `json:"page"`
	Repository string `json:"repository"`
	Commit     string `json:"commit,omitempty"`
	File       string `json:"file,omitempty"`
	Line       int    `json:"line,omitempty"`
	Entries    *int   `json:"entries,omitempty"`
	More       bool   `json:"more,omitempty"`
}

// agentPath is a file of the repository as Git names it, or an error for one that
// is outside of it.
func agentPath(root, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	if _, remote := canonicalRemoteReference(root); !remote && filepath.IsAbs(name) {
		inside, err := filepath.Rel(root, name)
		if err != nil {
			return "", agentFail("invalid_params", "%q is not in this repository", shorten(name, 200))
		}
		name = inside
	}
	name = path.Clean(filepath.ToSlash(name))
	if !validCodeRelativePath(name) || name == ".git" || strings.HasPrefix(name, ".git/") {
		return "", agentFail("invalid_params", "%q is not a file of this repository; give its path relative to the repository", shorten(name, 200))
	}
	return name, nil
}

// stayed is an error once the user went on to something else.
func (c *agentCall) stayed(a *app, generation uint64, section int) error {
	if a.generation != generation || a.workspaceTab != section || c.shell.activeApp() != a {
		return agentFail(agentReplaced, "the user left the page")
	}
	return nil
}

func showCommitAction(c *agentCall) (any, error) {
	var args struct {
		Commit, File, Note, Repo string
		Line                     int
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	commit := strings.TrimSpace(args.Commit)
	if commit == "" || strings.HasPrefix(commit, "-") {
		return nil, agentFail("invalid_params", "commit is required")
	}
	if args.Line < 0 || args.Line > 0 && args.File == "" {
		return nil, agentFail("invalid_params", "line counts from 1 and needs a file")
	}
	file, found := "", false
	var generation uint64
	a, root, err := c.show(args.Repo, agentPage{
		name: "Commit", note: args.Note, section: sectionHistory,
		check: func(ctx context.Context, session repository.Session, jj bool) error {
			hash, err := resolveRef(ctx, session, commit)
			if err == nil && hash != "" {
				commit = hash
			}
			return err
		},
		open: func(a *app) (err error) {
			if file, err = agentPath(a.snapshot.Root, args.File); err != nil {
				return err
			}
			if file != "" {
				a.historyDiffTarget = &historyDiffTarget{hash: commit, path: file, line: args.Line}
			}
			a.showCommitInSection(sectionHistory, commit)
			generation = a.generation
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	result := shownPage{Page: "commit", Repository: root, Commit: commit, File: file, Line: args.Line}
	c.opened(result)
	err = c.until(func() (bool, error) {
		if err := c.stayed(a, generation, sectionHistory); err != nil {
			return false, err
		}
		if a.historyFilter.loading || a.commitFilesHash != commit {
			return false, nil
		}
		if a.commitFilesLoading {
			return false, nil
		}
		count := len(a.commitFiles)
		result.Entries = &count
		found = file == "" || slices.ContainsFunc(a.commitFiles, func(f repository.CommitFile) bool { return f.Path == file })
		return true, nil
	})
	if err == nil && !found {
		return result, agentFail("target_not_found", "the commit is open, but it did not change %q", file)
	}
	return result, err
}

func showChangesAction(c *agentCall) (any, error) {
	var args struct {
		File, Note, Repo string
		Line             int
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	if args.Line < 0 || args.Line > 0 && args.File == "" {
		return nil, agentFail("invalid_params", "line counts from 1 and needs a file")
	}
	result := shownPage{Page: "changes", Line: args.Line}
	_, root, err := c.show(args.Repo, agentPage{
		name: "Changes", note: args.Note, section: sectionChanges,
		open: func(a *app) (err error) {
			if result.File, err = agentPath(a.snapshot.Root, args.File); err != nil {
				return err
			}
			count := len(a.snapshot.Files)
			result.Entries = &count
			if result.File == "" {
				a.setWorkspaceTab(sectionChanges)
				return nil
			}
			if !slices.ContainsFunc(a.snapshot.Files, func(f repository.File) bool { return f.Path == result.File }) {
				return agentFail("target_not_found", "%q has no uncommitted changes", result.File)
			}
			if args.Line > 0 {
				a.changesDiffTarget = &changesDiffTarget{path: result.File, line: args.Line}
			}
			a.showChangedFile(result.File)
			return nil
		},
	})
	result.Repository = root
	if err != nil {
		return nil, err
	}
	return result, nil
}

func showFileAction(c *agentCall) (any, error) {
	var args struct {
		File, Note, Repo string
		Line             int
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.File) == "" || args.Line < 0 {
		return nil, agentFail("invalid_params", "file is required, and line counts from 1")
	}
	result := shownPage{Page: "editor", Line: args.Line}
	a, root, err := c.show(args.Repo, agentPage{
		name: "Editor", note: args.Note, section: sectionCode,
		open: func(a *app) (err error) {
			if result.File, err = agentPath(a.snapshot.Root, args.File); err != nil {
				return err
			}
			a.setWorkspaceTab(sectionCode)
			a.openCodeFile(result.File, args.Line)
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	result.Repository = root
	c.opened(result)
	return result, c.until(func() (bool, error) {
		document := a.code.documents[result.File]
		switch {
		case document == nil:
			return false, agentFail(agentReplaced, "the file was closed")
		case document.loadError != "":
			return false, agentFail("target_not_found", "%s", shorten(redactDiagnostics(document.loadError), 400))
		}
		return !document.loading, nil
	})
}

// showHistoryAction shows the history of a file, or of some of its lines.
func showHistoryAction(c *agentCall) (any, error) {
	var given struct {
		First int    `json:"first_line"`
		Last  int    `json:"last_line"`
		Ref   string `json:"ref"`
	}
	if json.Unmarshal(c.args, &given) == nil && (given.First != 0 || given.Last != 0 || given.Ref != "") {
		return showLineHistoryAction(c)
	}
	return showFileHistoryAction(c)
}

func showFileHistoryAction(c *agentCall) (any, error) {
	var args struct{ File, Note, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.File) == "" {
		return nil, agentFail("invalid_params", "file is required")
	}
	result := shownPage{Page: "file_history"}
	var token uint64
	a, root, err := c.show(args.Repo, agentPage{
		name: "File history", note: args.Note, section: sectionHistory,
		open: func(a *app) (err error) {
			if result.File, err = agentPath(a.snapshot.Root, args.File); err != nil {
				return err
			}
			a.openFileHistory(result.File)
			token = a.fileHistoryToken
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	result.Repository = root
	c.opened(result)
	return result, c.until(func() (bool, error) {
		switch {
		case !a.fileHistoryOpen || a.fileHistoryToken != token:
			return false, agentFail(agentReplaced, "the user closed the history")
		case a.fileHistoryLoading:
			return false, nil
		case a.fileHistoryError != "":
			return false, agentFail("failed", "%s", shorten(redactDiagnostics(a.fileHistoryError), 400))
		}
		count := len(a.fileHistoryCommits)
		result.Entries, result.More = &count, a.fileHistoryMore
		if count == 0 {
			return false, agentFail("target_not_found", "no commit changed %q", result.File)
		}
		return true, nil
	})
}

func showLineHistoryAction(c *agentCall) (any, error) {
	var args struct {
		File, Ref, Note, Repo string
		First                 int `json:"first_line"`
		Last                  int `json:"last_line"`
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	if args.Last == 0 {
		args.Last = args.First
	}
	if strings.TrimSpace(args.File) == "" || args.First < 1 || args.Last < args.First || strings.HasPrefix(args.Ref, "-") {
		return nil, agentFail("invalid_params", "file and first_line are required; lines count from 1 and last_line is not before first_line")
	}
	ref := strings.TrimSpace(args.Ref)
	result := shownPage{Page: "line_history", Line: args.First}
	var token uint64
	a, root, err := c.show(args.Repo, agentPage{
		name: "Line history", note: args.Note, section: sectionHistory,
		check: func(ctx context.Context, session repository.Session, jj bool) error {
			if _, ok := session.(repository.LineHistorySession); !ok {
				return agentFail("unsupported", "this repository cannot show the history of lines")
			}
			if ref == "" || jj {
				return nil
			}
			_, err := resolveRef(ctx, session, ref)
			return err
		},
		open: func(a *app) (err error) {
			if result.File, err = agentPath(a.snapshot.Root, args.File); err != nil {
				return err
			}
			a.openLineHistoryAt(result.File, args.First, args.Last, ref)
			token = a.lineHistory.token
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	result.Repository = root
	c.opened(result)
	return result, c.until(func() (bool, error) {
		state := &a.lineHistory
		switch {
		case !state.open || state.token != token:
			return false, agentFail(agentReplaced, "the user closed the history")
		case state.err != "":
			return false, agentFail("failed", "%s", shorten(redactDiagnostics(state.err), 400))
		case state.loading:
			return false, nil
		}
		count := len(state.changes)
		result.Entries, result.More = &count, !state.exhausted
		return true, nil
	})
}

func agentDay(name, value string, end bool) (time.Time, error) {
	if value = strings.TrimSpace(value); value == "" {
		return time.Time{}, nil
	}
	day, err := time.ParseInLocation("2006-01-02", value, time.Local)
	if err != nil {
		return time.Time{}, agentFail("invalid_params", "%s must be a date such as 2026-01-31", name)
	}
	if end {
		day = day.AddDate(0, 0, 1).Add(-time.Second)
	}
	return day, nil
}

func showSearchAction(c *agentCall) (any, error) {
	var args struct{ Text, Author, Path, Branch, Since, Until, Note, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	since, err := agentDay("since", args.Since, false)
	if err != nil {
		return nil, err
	}
	until, err := agentDay("until", args.Until, true)
	if err != nil {
		return nil, err
	}
	branch := strings.TrimSpace(args.Branch)
	filter := repository.CommitFilter{Query: strings.TrimSpace(args.Text), Author: strings.TrimSpace(args.Author), Branch: branch, Since: since, Until: until}
	if strings.HasPrefix(branch, "-") {
		return nil, agentFail("invalid_params", "%q is no ref", branch)
	}
	if filter.Query == "" && filter.Author == "" && args.Path == "" && branch == "" && since.IsZero() && until.IsZero() {
		return nil, agentFail("invalid_params", "give at least one of text, author, path, branch, since and until")
	}
	var generation uint64
	var applied repository.CommitFilter
	a, root, err := c.show(args.Repo, agentPage{
		name: "History", note: args.Note, section: sectionHistory,
		check: func(ctx context.Context, session repository.Session, jj bool) error {
			if jj || branch == "" {
				return nil
			}
			_, err := resolveRef(ctx, session, branch)
			return err
		},
		open: func(a *app) (err error) {
			if filter.Path, err = agentPath(a.snapshot.Root, args.Path); err != nil {
				return err
			}
			a.setWorkspaceTab(sectionHistory)
			a.filterTarget = sectionHistory
			a.historyFilter.draft = filter
			a.applyCommitFilter()
			applied, generation = a.historyFilter.applied, a.generation
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	result := shownPage{Page: "history_search", Repository: root}
	c.opened(result)
	return result, c.until(func() (bool, error) {
		query := &a.historyFilter
		if !commitFiltersEqual(query.applied, applied) {
			return false, agentFail(agentReplaced, "the user changed the search")
		}
		if err := c.stayed(a, generation, sectionHistory); err != nil {
			return false, err
		}
		if query.loading {
			return false, nil
		}
		if query.err != "" {
			return false, agentFail("failed", "%s", shorten(redactDiagnostics(query.err), 400))
		}
		count := len(a.visibleCommits())
		result.Entries, result.More = &count, query.more
		return true, nil
	})
}

func showJournalEntryAction(c *agentCall) (any, error) {
	var args struct{ ID, Note, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(args.ID)
	_, root, err := c.show(args.Repo, agentPage{
		name: "Safety Journal", note: args.Note, section: sectionJournal,
		open: func(a *app) error {
			if id != "" && !slices.ContainsFunc(a.journalEntries(), func(row journalRow) bool { return row.id == id }) {
				return agentFail("target_not_found", "the safety journal has no entry %q; list_journal gives the ids", shorten(id, 80))
			}
			a.setWorkspaceTab(sectionJournal)
			if id != "" {
				a.journal.search = ""
				a.journal.id, a.journal.side, a.journal.selected = id, repository.OperationBefore, -1
				a.setJournalFilter(0)
				scrollAfterFrames(func() { a.journal.list.ScrollIntoView(a.journal.row) })
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	return struct {
		Page       string `json:"page"`
		Repository string `json:"repository"`
		Entry      string `json:"entry,omitempty"`
	}{"safety_journal", root, id}, nil
}

// agentPages are the pages show_page opens by name: those of the sidebar, and
// what opens over them.
type agentPageName struct {
	id, name string
	section  int
	open     func(*app)
}

var agentPages []agentPageName

// They are set here, as the pages lead back to the tools.
func init() {
	agentPages = []agentPageName{
		{"overview", "Overview", sectionOverview, nil},
		{"changes", "Changes", sectionChanges, nil},
		{"history", "History", sectionHistory, nil},
		{"branches", "Branches", sectionBranches, nil},
		{"stash", "Stash", sectionStash, nil},
		{"tags", "Tags", sectionTags, nil},
		{"worktrees", "Worktrees", sectionWorktrees, nil},
		{"submodules", "Submodules", sectionSubmodules, nil},
		{"reflog", "Reflog", sectionReflog, nil},
		{"safety_journal", "Safety Journal", sectionJournal, nil},
		{"command_log", "Command log", -1, (*app).openCommandLog},
		{"repository_health", "Repository health", -1, (*app).openHealth},
		{"notes", "Notes on code", -1, (*app).openNotes},
		{"request_inbox", "Pull request inbox", -1, (*app).openRequestInbox},
		{"containers", "Containers", -1, (*app).openContainerPicker},
		{"settings_appearance", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageAppearance) }},
		{"settings_typography", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageTypography) }},
		{"settings_behavior", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageBehavior) }},
		{"settings_editor", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageEditor) }},
		{"settings_workspace", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageWorkspace) }},
		{"settings_commands", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageCommands) }},
		{"settings_ssh", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageSSHProfiles) }},
		{"settings_language_servers", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageLSP) }},
		{"settings_ai", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageAI) }},
		{"settings_cache", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageCache) }},
		{"settings_hooks", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageHooks) }},
		{"settings_layout", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageLayout) }},
		{"settings_identities", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageIdentities) }},
		{"settings_terminal", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageTerminal) }},
		{"settings_about", "Settings", -1, func(a *app) { a.openSettingsSection(settingsPageAbout) }},
	}
}

func agentPageNames() []string {
	var names []string
	for _, page := range agentPages {
		names = append(names, page.id)
	}
	return names
}

func showPageAction(c *agentCall) (any, error) {
	var args struct{ Page, Note, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	at := slices.Index(agentPageNames(), args.Page)
	if at < 0 {
		return nil, agentFail("invalid_params", "page must be one of %s", strings.Join(agentPageNames(), ", "))
	}
	page := agentPages[at]
	_, root, err := c.show(args.Repo, agentPage{
		name: page.name, note: args.Note, section: page.section,
		open: func(a *app) error {
			if page.open != nil {
				page.open(a)
				return nil
			}
			a.setWorkspaceTab(page.section)
			if a.workspaceTab != page.section {
				return errors.New("the page did not open")
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	return shownPage{Page: page.id, Repository: root}, nil
}

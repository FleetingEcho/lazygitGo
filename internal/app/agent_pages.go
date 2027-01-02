package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"

	"github.com/egoist/mygo/ui/editor"
)

// The other pages of a repository that an agent can open.

// shownPage is what the caller is told of a page that has no counts of its own.
type shownPage struct {
	Page       string `json:"page"`
	Repository string `json:"repository"`
	Commit     string `json:"commit,omitempty"`
	File       string `json:"file,omitempty"`
	// Line is the one the page went to, and Requested the one asked for where that
	// is another.
	Line      int  `json:"line,omitempty"`
	Requested int  `json:"requested_line,omitempty"`
	Entries   *int `json:"entries,omitempty"`
	More      bool `json:"more,omitempty"`
	// Side is the list of changes that the file is shown from, and Other the one
	// that has more of its changes.
	Side  string `json:"side,omitempty"`
	Other string `json:"also_changed,omitempty"`
}

// wentTo notes the line a page is at, 0 for none, where asked was asked for.
func (p *shownPage) wentTo(asked, at int) {
	p.Line, p.Requested = at, 0
	if at != asked {
		p.Requested = asked
	}
}

const agentStaged, agentUnstaged = "staged", "unstaged"

// agentSectionName is a page of the repository as all tools call it. The names of
// the settings differ, and are still taken from callers that know them.
func agentSectionName(section int) string {
	switch section {
	case sectionCode:
		return "editor"
	case sectionTerminal:
		return "terminal"
	}
	return strings.ReplaceAll(workspaceSectionIDs[section], "-", "_")
}

// agentSectionNamed is the page of a name, or -1.
func agentSectionNamed(name string) int {
	if section := slices.Index(workspaceSectionIDs, name); section >= 0 {
		return section
	}
	for section := range workspaceSectionIDs {
		if agentSectionName(section) == name {
			return section
		}
	}
	return -1
}

// agentPath is a file of the repository as Git names it, or an error for one that
// is outside of it.
func agentPath(root, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	_, remote := canonicalRemoteReference(root)
	if !remote {
		name = namedPath(name)
	}
	if !remote && filepath.IsAbs(name) {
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
	if a.generation != generation || a.workspaceTab != section || !c.onScreen(a) {
		return agentFail(agentReplaced, "the user left the page")
	}
	return nil
}

func showCommitAction(c *agentCall) (any, error) {
	var args struct {
		agentWhere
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
	file, found, line := "", false, args.Line
	var generation uint64
	a, root, err := c.show(args.Repo, agentPage{
		name: "Commit", note: args.Note, section: sectionHistory,
		about: func(root string) string {
			return agentAbout(agentRefName(commit), agentFileAt(root, args.File, line, 0))
		},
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
			generation, line = a.generation, 0
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	result := shownPage{Page: "commit", Repository: root, Commit: commit, File: file}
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
	if err != nil || args.Line == 0 {
		return result, err
	}
	at, err := c.diffLine(args.Line, func() (*editor.DiffState, bool, error) {
		if err := c.stayed(a, generation, sectionHistory); err != nil {
			return nil, false, err
		}
		return a.commitDiffState, a.commitDiffHash == commit && a.commitDiffPath == file && !a.commitDiffLoading, nil
	}, func() {
		a.historyDiffTarget = &historyDiffTarget{hash: commit, path: file, line: args.Line}
	})
	result.wentTo(args.Line, at)
	line = at
	c.landed()
	return result, err
}

func showChangesAction(c *agentCall) (any, error) {
	var args struct {
		agentWhere
		File, Note, Repo, Side string
		Line                   int
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	switch {
	case args.Line < 0 || args.Line > 0 && args.File == "":
		return nil, agentFail("invalid_params", "line counts from 1 and needs a file")
	case args.Side != "" && args.Side != agentStaged && args.Side != agentUnstaged:
		return nil, agentFail("invalid_params", "side must be %s or %s", agentStaged, agentUnstaged)
	}
	result := shownPage{Page: "changes"}
	conflict, line := false, args.Line
	var generation uint64
	a, root, err := c.show(args.Repo, agentPage{
		name: "Changes", note: args.Note, section: sectionChanges,
		about: func(root string) string {
			side := ""
			switch cmp.Or(result.Side, args.Side) {
			case agentStaged:
				side = tr("Staged")
			case agentUnstaged:
				side = tr("Unstaged")
			}
			return agentAbout(agentFileAt(root, cmp.Or(result.File, args.File), line, 0), side)
		},
		open: func(a *app) (err error) {
			if result.File, err = agentPath(a.snapshot.Root, args.File); err != nil {
				return err
			}
			generation, line = a.generation, 0
			count := len(a.snapshot.Files)
			result.Entries = &count
			if result.File == "" && args.Side == "" {
				a.setWorkspaceTab(sectionChanges)
				return nil
			}
			on := func(f repository.File, side string) bool {
				return side == "" || !f.HasMergeConflicts && (side == agentStaged && f.Staged || side == agentUnstaged && f.Unstaged)
			}
			at := slices.IndexFunc(a.snapshot.Files, func(f repository.File) bool {
				return f.Path == result.File || result.File == "" && on(f, args.Side)
			})
			switch {
			case at < 0 && result.File == "":
				return agentFail("target_not_found", "nothing is %s%s", args.Side, c.asRead())
			case at < 0:
				return agentFail("target_not_found", "%q has no uncommitted changes%s", result.File, c.asRead())
			case !on(a.snapshot.Files[at], args.Side):
				return agentFail("target_not_found", "%q has no %s changes, but others%s", result.File, args.Side, c.asRead())
			}
			file := a.snapshot.Files[at]
			result.File = file.Path
			// A file with conflicts is open to be resolved, and has no diff.
			if conflict = file.HasMergeConflicts; !conflict {
				if result.Side = args.Side; result.Side == "" {
					result.Side = agentUnstaged
					if !file.Unstaged {
						result.Side = agentStaged
					}
				}
				if file.Staged && file.Unstaged {
					result.Other = agentStaged
					if result.Side == agentStaged {
						result.Other = agentUnstaged
					}
				}
			}
			if args.Line > 0 && !conflict {
				a.changesDiffTarget = &changesDiffTarget{path: result.File, line: args.Line}
			}
			a.showChangedFileOn(result.File, result.Side == agentStaged)
			return nil
		},
	})
	result.Repository = root
	if err != nil {
		return nil, err
	}
	if args.Line == 0 {
		return result, nil
	}
	at := 0
	if !conflict {
		c.opened(result)
		at, err = c.diffLine(args.Line, func() (*editor.DiffState, bool, error) {
			if err := c.stayed(a, generation, sectionChanges); err != nil {
				return nil, false, err
			}
			read := a.changesDiffRead(result.File)
			if read && a.diffState == nil {
				a.changesDiffTarget = nil // no text, so no line to wait for
			}
			return a.diffState, read, nil
		}, func() {
			a.changesDiffTarget = &changesDiffTarget{path: result.File, line: args.Line}
		})
	}
	result.wentTo(args.Line, at)
	line = at
	c.landed()
	return result, err
}

func showConflictsAction(c *agentCall) (any, error) {
	var args struct {
		agentWhere
		File, Note, Repo string
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	result := struct {
		shownPage
		Conflicts []string `json:"conflicts"`
	}{shownPage: shownPage{Page: "changes"}}
	_, root, err := c.show(args.Repo, agentPage{
		name: "Conflicts", note: args.Note, section: sectionChanges,
		about: func(root string) string { return agentFileAt(root, args.File, 0, 0) },
		open: func(a *app) error {
			file, err := agentPath(a.snapshot.Root, args.File)
			if err != nil {
				return err
			}
			result.Conflicts = nil
			for _, one := range a.snapshot.Files {
				if one.HasMergeConflicts || one.JJConflict {
					result.Conflicts = append(result.Conflicts, one.Path)
				}
			}
			switch {
			case len(result.Conflicts) == 0:
				return agentFail("target_not_found", "no file has a conflict now%s", c.asRead())
			case file == "":
				file = result.Conflicts[0]
			case !slices.Contains(result.Conflicts, file):
				return agentFail("target_not_found", "%q has no conflict; these have: %s", file, strings.Join(result.Conflicts[:min(len(result.Conflicts), 20)], ", "))
			}
			result.File = file
			a.showChangedFile(file)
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
		agentWhere
		File, Note, Repo string
		Line             int
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.File) == "" || args.Line < 0 {
		return nil, agentFail("invalid_params", "file is required, and line counts from 1")
	}
	result, line := shownPage{Page: "editor"}, args.Line
	a, root, err := c.show(args.Repo, agentPage{
		name: "Editor", note: args.Note, section: sectionCode,
		about: func(root string) string { return agentFileAt(root, args.File, line, 0) },
		open: func(a *app) (err error) {
			if result.File, err = agentPath(a.snapshot.Root, args.File); err != nil {
				return err
			}
			a.setWorkspaceTab(sectionCode)
			a.openCodeFile(result.File, args.Line)
			line = 0
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	result.Repository = root
	c.opened(result)
	err = c.until(func() (bool, error) {
		document := a.code.documents[result.File]
		switch {
		case document == nil:
			return false, agentFail(agentReplaced, "the file was closed")
		case document.loadError != "":
			return false, agentFail("target_not_found", "%s", shorten(redactDiagnostics(document.loadError), 400))
		}
		if document.loading {
			return false, nil
		}
		at := 0
		if document.state != nil && !document.binary {
			// The editor goes to the last line for one beyond it.
			at = min(args.Line, document.state.Buffer.LineCount())
		}
		result.wentTo(args.Line, at)
		line = at
		return true, nil
	})
	c.landed()
	return result, err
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
	var args struct {
		agentWhere
		File, Note, Repo string
	}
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
		about: func(root string) string { return agentFileAt(root, args.File, 0, 0) },
		open: func(a *app) (err error) {
			if result.File, err = agentPath(a.snapshot.Root, args.File); err != nil {
				return err
			}
			a.openAgentHistory(historyPlace{file: result.File})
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
		agentWhere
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
		about: func(root string) string { return agentAbout(agentFileAt(root, args.File, args.First, args.Last), ref) },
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
			a.openAgentHistory(historyPlace{result.File, args.First, args.Last, ref})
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
		case state.notice != "":
			return false, agentFail("target_not_found", "%s", shorten(redactDiagnostics(state.notice), 400))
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
	var args struct {
		agentWhere
		Text, Author, Path, Branch, Since, Until, Note, Repo string
	}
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
		about: func(root string) string {
			return agentAbout(filter.Query, filter.Author, agentFileAt(root, args.Path, 0, 0), branch)
		},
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
	var args struct {
		agentWhere
		ID, Note, Repo string
	}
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
	// part is the page of Settings it is.
	part string
}

var agentPages []agentPageName

// They are set here, as the pages lead back to the tools.
func init() {
	agentPages = []agentPageName{
		{"overview", "Overview", sectionOverview, nil, ""},
		{"changes", "Changes", sectionChanges, nil, ""},
		{"history", "History", sectionHistory, nil, ""},
		{"branches", "Branches", sectionBranches, nil, ""},
		{"stash", "Stash", sectionStash, nil, ""},
		{"tags", "Tags", sectionTags, nil, ""},
		{"worktrees", "Worktrees", sectionWorktrees, nil, ""},
		{"submodules", "Submodules", sectionSubmodules, nil, ""},
		{"reflog", "Reflog", sectionReflog, nil, ""},
		{"safety_journal", "Safety Journal", sectionJournal, nil, ""},
		{"command_log", "Command log", -1, (*app).openCommandLog, ""},
		{"repository_health", "Repository health", -1, (*app).openHealth, ""},
		{"notes", "Notes on code", -1, (*app).openNotes, ""},
		{"request_inbox", "Pull request inbox", -1, (*app).openRequestInbox, ""},
		{"containers", "Containers", -1, (*app).openContainerPicker, ""},
		agentSettingsPage("settings_appearance", settingsPageAppearance),
		agentSettingsPage("settings_typography", settingsPageTypography),
		agentSettingsPage("settings_behavior", settingsPageBehavior),
		agentSettingsPage("settings_editor", settingsPageEditor),
		agentSettingsPage("settings_workspace", settingsPageWorkspace),
		agentSettingsPage("settings_commands", settingsPageCommands),
		agentSettingsPage("settings_ssh", settingsPageSSHProfiles),
		agentSettingsPage("settings_language_servers", settingsPageLSP),
		agentSettingsPage("settings_ai", settingsPageAI),
		agentSettingsPage("settings_cache", settingsPageCache),
		agentSettingsPage("settings_hooks", settingsPageHooks),
		agentSettingsPage("settings_layout", settingsPageLayout),
		agentSettingsPage("settings_identities", settingsPageIdentities),
		agentSettingsPage("settings_terminal", settingsPageTerminal),
		agentSettingsPage("settings_about", settingsPageAbout),
	}
}

func agentSettingsPage(id string, page int) agentPageName {
	return agentPageName{id, "Settings", -1, func(a *app) { a.openSettingsSection(page) }, settingsPageTitle(page)}
}

// agentPageTitle is a page of show_page as the user knows it.
func agentPageTitle(id string) string {
	at := slices.IndexFunc(agentPages, func(page agentPageName) bool { return page.id == id })
	if at < 0 {
		return id
	}
	if page := agentPages[at]; page.part != "" {
		return tr(page.name) + " > " + tr(page.part)
	}
	return tr(agentPages[at].name)
}

func agentPageNames() []string {
	var names []string
	for _, page := range agentPages {
		names = append(names, page.id)
	}
	return names
}

func showPageAction(c *agentCall) (any, error) {
	var args struct {
		agentWhere
		Page, Note, Repo string
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	at := slices.Index(agentPageNames(), args.Page)
	if at < 0 {
		return nil, agentFail("invalid_params", "page must be one of %s", strings.Join(agentPageNames(), ", "))
	}
	page := agentPages[at]
	if c.who.own && page.part != "" {
		// Settings are the app's, and need no repository.
		return shownPage{Page: page.id}, c.onMain(func() error {
			a := c.frontWindow().activeApp()
			if a == nil || c.frontWindow().covered(a, true) {
				return errAgentCovered()
			}
			page.open(a)
			c.frontWindow().invalidate()
			return nil
		})
	}
	_, root, err := c.show(args.Repo, agentPage{
		name: page.name, note: args.Note, section: page.section, settings: page.part != "",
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

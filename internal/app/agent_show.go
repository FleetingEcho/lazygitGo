package app

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The first pages and readings an agent can ask for.

const (
	agentWorkingTree = "working-tree"
	agentLogMost     = 100
	agentLogOutput   = 2000
	agentLogTotal    = 40000
)

// opened tells the caller that the page is there, whatever it still loads.
func (c *agentCall) opened(result any) {
	c.shell.agents.set(c.task, agentOpened, result, nil)
}

// resolveRef is the commit a ref names, or why it names none.
func resolveRef(ctx context.Context, session repository.Session, ref string) (string, error) {
	resolver, ok := session.(interface {
		ResolveCommit(context.Context, string) (string, error)
	})
	if !ok {
		return "", nil
	}
	hash, err := resolver.ResolveCommit(ctx, ref)
	if err == nil || ctx.Err() != nil {
		return hash, ctx.Err()
	}
	return "", refFailure(ref, err)
}

func refFailure(ref string, err error) error {
	told := &agentError{Code: "target_not_found", Message: "no commit is named " + strconv.Quote(shorten(ref, 100)) + " here"}
	if text := err.Error(); strings.Contains(text, "ambiguous") {
		told = &agentError{Code: "ambiguous", Message: shorten(redactDiagnostics(text), 600)}
	}
	return told
}

type compareResult struct {
	Page       string `json:"page"`
	Repository string `json:"repository"`
	Base       string `json:"base"`
	Head       string `json:"head"`
	MergeBase  string `json:"merge_base,omitempty"`
	// The counts are there once it has loaded.
	Commits      *int  `json:"commits,omitempty"`
	CommitsMore  bool  `json:"more_commits,omitempty"`
	BaseOnly     *int  `json:"commits_only_in_base,omitempty"`
	Files        *int  `json:"files,omitempty"`
	Added        *int  `json:"lines_added,omitempty"`
	Deleted      *int  `json:"lines_deleted,omitempty"`
	FileSelected *bool `json:"file_selected,omitempty"`
}

func showCompareAction(c *agentCall) (any, error) {
	var args struct{ Base, Head, Mode, File, Note, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	base, head, file := strings.TrimSpace(args.Base), strings.TrimSpace(args.Head), strings.TrimSpace(args.File)
	if head == "" {
		head = "HEAD"
	}
	mode, known := map[string]compareMode{"": compareModeBranch, "since_diverged": compareModeBranch, "exact": compareModeExact}[args.Mode]
	switch {
	case base == "":
		return nil, agentFail("invalid_params", "base is required")
	case !known:
		return nil, agentFail("invalid_params", "mode must be since_diverged or exact")
	}
	ends := [2]string{base, head}
	for i, end := range ends {
		if strings.HasPrefix(end, "-") {
			return nil, agentFail("invalid_params", "%q is no ref", end)
		}
		if end == agentWorkingTree {
			ends[i] = compareWorkingTree
		}
	}
	var token, generation uint64
	a, path, err := c.show(args.Repo, agentPage{
		name: "Compare refs", note: args.Note, section: sectionCompare,
		check: func(ctx context.Context, session repository.Session, jj bool) error {
			if jj {
				return nil // jj has its own names, which the comparison reads
			}
			for _, end := range ends {
				if end == compareWorkingTree {
					continue
				}
				if _, err := resolveRef(ctx, session, end); err != nil {
					return err
				}
			}
			return nil
		},
		open: func(a *app) error {
			a.startComparison(ends[0], ends[1], mode)
			if a.compare.filesError != "" {
				return agentFail("failed", "%s", a.compare.filesError)
			}
			if file != "" {
				a.compare.place = comparePlace{kept: true, tab: compareTabFiles, path: file}
			}
			token, generation = a.compare.token, a.generation
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	result := compareResult{Page: "compare", Repository: path, Base: base, Head: head}
	c.opened(result)
	err = c.until(func() (bool, error) {
		state := &a.compare
		switch {
		case a.generation != generation || state.token != token:
			return false, agentFail(agentReplaced, "the user started another comparison")
		case !state.filesLoading && state.ambiguous != nil:
			failure := &agentError{Code: "ambiguous", Message: state.ambiguous.Error()}
			for _, commit := range state.ambiguous.Candidates {
				failure.Candidates = append(failure.Candidates, agentCandidate{commit.Hash, shorten(commit.Subject, 120)})
			}
			return false, failure
		case !state.filesLoading && state.filesError != "":
			return false, agentFail("failed", "%s", shorten(redactDiagnostics(state.filesError), 600))
		case !state.filesLoading:
			result.count(a, file)
			return true, nil
		case a.workspaceTab != sectionCompare || c.shell.activeApp() != a:
			return false, agentFail(agentReplaced, "the user left the page before it had loaded")
		}
		return false, nil
	})
	if c.ctx.Err() != nil {
		// Nobody waits for it any more.
		c.shell.postMain(func() {
			if a.generation == generation && a.compare.token == token && a.compare.filesLoading {
				a.closeCompare()
				a.compare.filesError = tr("The comparison was stopped.")
				redraw()
			}
		})
	}
	return result, err
}

func (r *compareResult) count(a *app, file string) {
	state := &a.compare
	files, added, deleted, counted := len(state.files), 0, 0, true
	for _, f := range state.files {
		added, deleted, counted = added+f.LinesAdded, deleted+f.LinesDeleted, counted && !f.LinesSkipped
	}
	r.Files = &files
	if counted {
		r.Added, r.Deleted = &added, &deleted
	}
	if state.commits.loaded {
		found := state.commits.comparison
		commits, behind := len(found.Ahead), len(found.Behind)
		r.Commits, r.BaseOnly, r.CommitsMore, r.MergeBase = &commits, &behind, found.AheadMore, found.MergeBase
	}
	if file != "" {
		selected := state.selected >= 0 && state.selected < files && state.files[state.selected].Path == file
		r.FileSelected = &selected
	}
}

type graphResult struct {
	Page       string `json:"page"`
	Repository string `json:"repository"`
	Branch     string `json:"branch,omitempty"`
	Commit     string `json:"commit,omitempty"`
	Loaded     *int   `json:"commits_loaded,omitempty"`
	More       bool   `json:"more_commits,omitempty"`
}

func showGraphAction(c *agentCall) (any, error) {
	var args struct{ Branch, Commit, Note, Repo string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	branch, commit := strings.TrimSpace(args.Branch), strings.TrimSpace(args.Commit)
	if branch != "" && commit != "" {
		return nil, agentFail("invalid_params", "give branch or commit, not both")
	}
	if strings.HasPrefix(branch+commit, "-") {
		return nil, agentFail("invalid_params", "%q is no ref", branch+commit)
	}
	var shown repository.CommitFilter
	var generation uint64
	a, path, err := c.show(args.Repo, agentPage{
		name: "Graph", note: args.Note, section: sectionGraph,
		check: func(ctx context.Context, session repository.Session, jj bool) error {
			if jj || branch+commit == "" {
				return nil
			}
			hash, err := resolveRef(ctx, session, branch+commit)
			if err == nil && commit != "" && hash != "" {
				commit = hash
			}
			return err
		},
		open: func(a *app) error {
			switch {
			case branch != "":
				a.openBranchInGraph(branch)
			case commit != "":
				a.showCommitInGraph(commit)
			default:
				a.setWorkspaceTab(sectionGraph)
			}
			shown, generation = a.graphFilter.applied, a.generation
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	result := graphResult{Page: "graph", Repository: path, Branch: branch, Commit: commit}
	c.opened(result)
	err = c.until(func() (bool, error) {
		query := &a.graphFilter
		switch {
		case a.generation != generation || !commitFiltersEqual(query.applied, shown):
			return false, agentFail(agentReplaced, "the user changed what the graph shows")
		case !query.loading && query.err != "":
			return false, agentFail("failed", "%s", shorten(redactDiagnostics(query.err), 600))
		case a.workspaceTab != sectionGraph || c.shell.activeApp() != a:
			return false, agentFail(agentReplaced, "the user left the page")
		case query.loading:
			return false, nil
		}
		if at := slices.IndexFunc(a.visibleCommits(), func(c repository.Commit) bool { return c.Hash == commit }); at >= 0 && at != a.selectedCommit {
			a.commitList.Choose(at)
			a.commitList.ScrollTo(at, s.Center)
		}
		loaded := len(a.visibleCommits())
		result.Loaded, result.More = &loaded, query.more
		return true, nil
	})
	return result, err
}

// showCommitInGraph selects a commit of the Graph. One that it does not list, for
// its filter or its age, is shown with the history that led to it.
func (a *app) showCommitInGraph(hash string) {
	a.setWorkspaceTab(sectionGraph)
	if slices.ContainsFunc(a.visibleCommits(), func(commit repository.Commit) bool { return commit.Hash == hash }) {
		a.showCommitInSection(sectionGraph, hash)
		return
	}
	a.graphHeadSeen = a.snapshot.HeadHash
	a.commitList.Choose(-1)
	a.openBranchInGraph(hash)
}

type agentCommand struct {
	At      string `json:"at"`
	Command string `json:"command"`
	Failed  bool   `json:"failed,omitempty"`
	Running bool   `json:"running,omitempty"`
	// Seconds is left out for a read that was not timed.
	Seconds float64 `json:"seconds,omitempty"`
	Output  string  `json:"output,omitempty"`
	// Cut says that only the end of the output is here.
	Cut bool `json:"output_cut,omitempty"`
}

type agentCommands struct {
	Repository string         `json:"repository"`
	Commands   []agentCommand `json:"commands"`
	Omitted    int            `json:"omitted,omitempty"`
	Note       string         `json:"note"`
}

func commandLogAction(c *agentCall) (any, error) {
	var args struct {
		Failed   bool    `json:"failed_only"`
		Seconds  float64 `json:"min_seconds"`
		Contains string  `json:"contains"`
		Limit    *int    `json:"limit"`
		Repo     string  `json:"repo"`
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	limit := 20
	if args.Limit != nil {
		limit = *args.Limit
	}
	if limit < 1 || limit > agentLogMost {
		return nil, agentFail("invalid_params", "limit must be from 1 to %d", agentLogMost)
	}
	target, err := c.target(args.Repo)
	if err != nil {
		return nil, err
	}
	if target.tab == nil {
		return nil, agentFail("repo_not_found", "this repository is not open in lazygitGo, so there is no log of it")
	}
	var log *repository.CommandLog
	if err := c.onMain(func() error { log = target.tab.app.commandLog; return nil }); err != nil {
		return nil, err
	}
	result := agentCommands{Repository: target.path, Commands: []agentCommand{},
		Note: "Commands lazygitGo ran since it opened the repository, at most the last 400."}
	total := 0
	for _, entry := range slices.Backward(log.Entries()) {
		// What the user typed or pressed is theirs.
		if entry.Origin != repository.CommandOriginGit || entry.Shortcut != nil || entry.InvocationSource != "" {
			continue
		}
		took := entry.Duration
		if entry.Running {
			took = time.Since(entry.At)
		}
		if args.Failed && (!entry.Failed || entry.Running) || took.Seconds() < args.Seconds {
			continue
		}
		if want := strings.ToLower(args.Contains); want != "" && !strings.Contains(strings.ToLower(entry.Command+"\n"+entry.Output), want) {
			continue
		}
		told := agentCommand{At: entry.At.Format(time.RFC3339), Command: shorten(redactDiagnostics(entry.Command), agentLogOutput),
			Failed: entry.Failed, Running: entry.Running, Seconds: float64(took.Milliseconds()) / 1000}
		told.Output = strings.TrimSpace(redactDiagnostics(entry.Output))
		if runes := []rune(told.Output); len(runes) > agentLogOutput {
			told.Output, told.Cut = string(runes[len(runes)-agentLogOutput:]), true
		}
		size := len(told.Command) + len(told.Output)
		if len(result.Commands) >= limit || total+size > agentLogTotal {
			result.Omitted++
			continue
		}
		total += size
		result.Commands = append(result.Commands, told)
	}
	return result, nil
}

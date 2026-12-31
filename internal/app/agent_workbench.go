package app

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
)

// What is asked of all the repositories of the Workbench at once: which of them
// has a branch, and where the latest commits are. The user allows this with a
// setting of its own, instead of a question for each repository, and names,
// branches and subjects are all it gives: no code.

const (
	agentWorkbenchLimit = 5 * time.Minute
	agentWorkbenchMost  = 200
	agentWorkbenchAtOne = 6
	// agentCommitsSince bounds a question for the latest commits, which would
	// otherwise read the whole history of each repository the user hardly
	// touched.
	agentCommitsSince = "90 days ago"
)

// agentWorkbenchStates are what search_workbench can narrow branches by.
var agentWorkbenchStates = map[string]wbFilters{
	"uncommitted":   {changes: "changed"},
	"unpushed":      {sync: "unpushed"},
	"behind":        {sync: "unpulled"},
	"local_only":    {upstream: "local"},
	"upstream_gone": {upstream: "gone"},
}

func agentWorkbenchStateNames() []string { return slices.Sorted(maps.Keys(agentWorkbenchStates)) }

// workbenchRepos are the repositories of the Workbench as they were last read,
// whether its page is open or not.
func (c *agentCall) workbenchRepos() ([]workbench.Repo, error) {
	var repos []workbench.Repo
	open, folder := false, ""
	err := c.onMain(func() error {
		folder = c.shell.pathUserData
		for _, t := range c.shell.allTabs() {
			if w := t.app.workbench; t.isWorkbench() && w != nil && w.store != nil {
				repos, open = workbench.CloneRepos(w.repos), true
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !open {
		store := workbench.NewStore(folder)
		repos = workbench.Merge(store.LoadConfig(), store.LoadCache().Repos)
	}
	if len(repos) == 0 {
		return nil, agentFail("target_not_found", "the user has added no repository to the Workbench")
	}
	return repos, nil
}

type workbenchProblem struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

func workbenchFailure(path string, err error) workbenchProblem {
	text := err.Error()
	if errors.Is(err, context.DeadlineExceeded) {
		text = "it took too long to read"
	}
	return workbenchProblem{path, shorten(redactDiagnostics(text), 300)}
}

// eachAtOnce does the work for 0 to n-1, some at a time.
func eachAtOnce(ctx context.Context, n int, limit time.Duration, work func(ctx context.Context, i int)) error {
	var wait sync.WaitGroup
	slots := make(chan struct{}, agentWorkbenchAtOne)
	for i := range n {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		wait.Add(1)
		go func() {
			defer func() { <-slots; wait.Done() }()
			defer recoverBackgroundLog()
			one, stop := context.WithTimeout(ctx, limit)
			defer stop()
			work(one, i)
		}()
	}
	wait.Wait()
	return ctx.Err()
}

// readWorkbench brings the branches up to date where they were not read lately,
// which is quick, and the uncommitted files too if changes says so. again reads
// everything anew. What cannot be read keeps what was known.
func readWorkbench(ctx context.Context, repos []workbench.Repo, changes, again bool) ([]workbench.Repo, []workbenchProblem, error) {
	var git workbench.Git
	now := time.Now().Unix()
	failed := make([]error, len(repos))
	err := eachAtOnce(ctx, len(repos), workbenchRepoTimeout, func(ctx context.Context, i int) {
		repo := &repos[i]
		if !again && repo.Meta.State(now, workbenchTTL) == workbench.StateFresh {
			return
		}
		data, err := git.ReadRepo(ctx, repo.Path)
		if err != nil {
			failed[i] = err
			return
		}
		known := map[string]workbench.Status{}
		for _, tree := range repo.Worktrees {
			known[tree.Path] = tree.Status
		}
		repo.ID, repo.Bare, repo.Worktrees, repo.Branches = data.ID, data.Bare, data.Worktrees, data.Branches
		for j := range repo.Worktrees {
			repo.Worktrees[j].Status = known[repo.Worktrees[j].Path]
		}
		repo.Meta.Succeeded(now)
		repo.Link()
	})
	if err != nil {
		return nil, nil, err
	}
	problems := []workbenchProblem{}
	for i, err := range failed {
		if err != nil {
			problems = append(problems, workbenchFailure(repos[i].Path, err))
		}
	}
	repos = workbench.Unique(repos)
	if !changes && !again {
		return repos, problems, nil
	}
	var trees []*workbench.Worktree
	for i := range repos {
		for j := range repos[i].Worktrees {
			if tree := &repos[i].Worktrees[j]; !tree.Bare && !tree.Missing && (again || tree.Status.State(now, workbenchTTL) != workbench.StateFresh) {
				trees = append(trees, tree)
			}
		}
	}
	failed = make([]error, len(trees))
	if err = eachAtOnce(ctx, len(trees), workbenchStatusTimeout, func(ctx context.Context, i int) {
		status, err := git.ReadStatus(ctx, trees[i].Path)
		if failed[i] = err; err == nil {
			trees[i].Status = status
		}
	}); err != nil {
		return nil, nil, err
	}
	for i, err := range failed {
		if err != nil {
			problems = append(problems, workbenchFailure(trees[i].Path, err))
		}
	}
	return repos, problems, nil
}

type workbenchRepoRow struct {
	Name     string `json:"name"`
	Nickname string `json:"nickname,omitempty"`
	Path     string `json:"path"`
	Pinned   bool   `json:"pinned,omitempty"`
	workbenchCheckout
	Branches  int `json:"branches"`
	Worktrees int `json:"worktrees,omitempty"`
	// LatestBranch is the one committed to last.
	LatestBranch string `json:"latest_branch,omitempty"`
	LastCommit   string `json:"last_commit,omitempty"`
}

type workbenchBranchRow struct {
	Repository string `json:"repository"`
	Path       string `json:"path"`
	workbenchCheckout
	Worktree   string `json:"checked_out_in,omitempty"`
	LastCommit string `json:"last_commit,omitempty"`
}

// workbenchCheckout is a branch and how it stands. Where it is checked out
// there is what was not committed too, if that was ever read.
type workbenchCheckout struct {
	Branch       string `json:"branch,omitempty"`
	Detached     string `json:"detached_at,omitempty"`
	Upstream     string `json:"upstream,omitempty"`
	UpstreamGone bool   `json:"upstream_gone,omitempty"`
	Ahead        int32  `json:"ahead,omitempty"`
	Behind       int32  `json:"behind,omitempty"`
	Uncommitted  *int32 `json:"uncommitted_files,omitempty"`
	Read         string `json:"uncommitted_read_at,omitempty"`
}

func workbenchTime(at int64) string {
	if at == 0 {
		return ""
	}
	return time.Unix(at, 0).Format(time.RFC3339)
}

func checkoutOf(branch *workbench.Branch, tree *workbench.Worktree) (row workbenchCheckout) {
	if branch != nil {
		row.Branch, row.Upstream, row.UpstreamGone, row.Ahead, row.Behind = branch.Name, branch.Upstream, branch.Gone, branch.Ahead, branch.Behind
	}
	if tree == nil {
		return row
	}
	if branch == nil {
		if row.Branch = tree.Branch; tree.Detached {
			row.Detached = tree.Head
		}
	}
	if tree.Status.At != 0 {
		dirty := tree.Status.Dirty()
		row.Uncommitted, row.Read = &dirty, workbenchTime(tree.Status.At)
	}
	return row
}

func repoRowOf(repo *workbench.Repo) workbenchRepoRow {
	row := workbenchRepoRow{Name: repo.DisplayName(), Nickname: repo.Nick, Path: repo.Path, Pinned: repo.Pinned, Branches: len(repo.Branches)}
	var main *workbench.Worktree
	for i := range repo.Worktrees {
		switch tree := &repo.Worktrees[i]; {
		case !tree.Main:
			row.Worktrees++
		case !tree.Bare:
			main, row.Path = tree, tree.Path
		}
	}
	var branch *workbench.Branch
	latest := int64(0)
	for i := range repo.Branches {
		one := &repo.Branches[i]
		if main != nil && one.Name == main.Branch {
			branch = one
		}
		if one.Commit > latest {
			latest, row.LatestBranch = one.Commit, one.Name
		}
	}
	row.workbenchCheckout, row.LastCommit = checkoutOf(branch, main), workbenchTime(latest)
	return row
}

type workbenchFound struct {
	Repositories []workbenchRepoRow   `json:"repositories,omitempty"`
	Branches     []workbenchBranchRow `json:"branches,omitempty"`
	More         int                  `json:"more,omitempty"`
	// Unread is how many worktrees may have changes that nobody could count.
	Unread   int                `json:"worktrees_not_read,omitempty"`
	Problems []workbenchProblem `json:"problems,omitempty"`
}

func searchWorkbenchAction(c *agentCall) (any, error) {
	var args struct {
		Words, State string
		Days         int
		Limit, Skip  int
		Refresh      bool
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	words := strings.TrimSpace(args.Words)
	filters, known := agentWorkbenchStates[args.State]
	switch {
	case args.State != "" && !known:
		return nil, agentFail("invalid_params", "state must be one of %s", strings.Join(agentWorkbenchStateNames(), ", "))
	case args.Limit < 0 || args.Limit > agentWorkbenchMost || args.Skip < 0 || args.Days < 0:
		return nil, agentFail("invalid_params", "limit goes from 1 to %d, and skip and days are not negative", agentWorkbenchMost)
	}
	repos, err := c.workbenchRepos()
	if err != nil {
		return nil, err
	}
	repos, problems, err := readWorkbench(c.ctx, repos, args.State == "uncommitted", args.Refresh)
	if err != nil {
		return nil, err
	}
	return searchWorkbench(repos, words, filters, args.Days, args.Skip, cmp.Or(args.Limit, 50), problems), nil
}

func searchWorkbench(repos []workbench.Repo, words string, filters wbFilters, days, skip, limit int, problems []workbenchProblem) workbenchFound {
	found := workbenchFound{Problems: problems}
	index := workbench.NewIndex(repos, workbenchTTL)
	var results workbench.Results
	now := time.Now().Unix()
	index.Search(words, filters.filter("", now), &results)
	found.Unread = results.Unconfirmed
	narrowed := filters.active() || days > 0

	type repoHit struct {
		row  workbenchRepoRow
		last int64
	}
	var hits []repoHit
	if !narrowed {
		for _, i := range results.Repos {
			repo := index.Repo(i)
			last := int64(0)
			for _, branch := range repo.Branches {
				last = max(last, branch.Commit)
			}
			hits = append(hits, repoHit{repoRowOf(repo), last})
		}
		slices.SortStableFunc(hits, func(a, b repoHit) int { return cmp.Compare(b.last, a.last) })
	}

	type branchHit struct {
		row   workbenchBranchRow
		last  int64
		named bool
	}
	var branches []branchHit
	if narrowed || words != "" {
		wanted := strings.Fields(strings.ToLower(words))
		add := func(repo *workbench.Repo, branch *workbench.Branch, tree *workbench.Worktree) {
			last := int64(0)
			if branch != nil {
				last = branch.Commit
			}
			if days > 0 && last < now-int64(days)*24*3600 {
				return
			}
			row := workbenchBranchRow{Repository: repo.DisplayName(), Path: repoRowOf(repo).Path, workbenchCheckout: checkoutOf(branch, tree), LastCommit: workbenchTime(last)}
			if tree != nil {
				row.Worktree = tree.Path
			}
			name := strings.ToLower(row.Branch)
			branches = append(branches, branchHit{row, last, len(wanted) > 0 && !slices.ContainsFunc(wanted, func(word string) bool { return !strings.Contains(name, word) })})
		}
		for _, i := range results.Branches {
			repo, branch := index.Branch(i)
			add(repo, branch, index.BranchWorktree(i))
		}
		// A branch answers for its worktree. One without a branch has no other row.
		for _, i := range results.Worktrees {
			if repo, tree := index.Worktree(i); tree.Detached {
				add(repo, nil, tree)
			}
		}
		// A branch called so comes before those of a repository called so.
		slices.SortStableFunc(branches, func(a, b branchHit) int {
			if a.named != b.named {
				if a.named {
					return -1
				}
				return 1
			}
			return cmp.Compare(b.last, a.last)
		})
	}

	// One count goes through both lists, so that skip reads on.
	total := len(hits) + len(branches)
	for at := skip; at < min(total, skip+limit); at++ {
		if at < len(hits) {
			found.Repositories = append(found.Repositories, hits[at].row)
		} else {
			found.Branches = append(found.Branches, branches[at-len(hits)].row)
		}
	}
	found.More = max(0, total-skip-limit)
	return found
}

type workbenchCommitRow struct {
	Commit     string `json:"commit"`
	Subject    string `json:"subject"`
	Time       string `json:"time"`
	Author     string `json:"author"`
	Repository string `json:"repository"`
	Path       string `json:"path"`
	Branch     string `json:"branch,omitempty"`
	// Also are the other clones that have it.
	Also []string `json:"also_in,omitempty"`
	at   int64
}

type workbenchCommits struct {
	Commits  []workbenchCommitRow `json:"commits"`
	Since    string               `json:"since"`
	More     bool                 `json:"more,omitempty"`
	Problems []workbenchProblem   `json:"problems,omitempty"`
}

func recentCommitsAction(c *agentCall) (any, error) {
	var args struct {
		Author, Words, Since, Until string
		Limit                       int
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	if args.Limit < 0 || args.Limit > agentWorkbenchMost {
		return nil, agentFail("invalid_params", "limit goes from 1 to %d", agentWorkbenchMost)
	}
	repos, err := c.workbenchRepos()
	if err != nil {
		return nil, err
	}
	want := workbench.Recent{Author: strings.TrimSpace(args.Author), Message: strings.TrimSpace(args.Words),
		Since: cmp.Or(strings.TrimSpace(args.Since), agentCommitsSince), Until: strings.TrimSpace(args.Until), Most: cmp.Or(args.Limit, 30)}
	return recentCommits(c.ctx, repos, want)
}

// agentAnyone asks for the commits of everybody.
const agentAnyone = "anyone"

func recentCommits(ctx context.Context, repos []workbench.Repo, want workbench.Recent) (workbenchCommits, error) {
	found := workbenchCommits{Commits: []workbenchCommitRow{}, Since: want.Since}
	repos = workbench.Unique(repos)
	most := want.Most
	want.Most++ // which tells whether there are more
	var git workbench.Git
	read := make([][]workbench.RecentCommit, len(repos))
	failed := make([]error, len(repos))
	err := eachAtOnce(ctx, len(repos), workbenchRepoTimeout, func(ctx context.Context, i int) {
		want := want
		switch want.Author {
		case "":
			email := git.UserEmail(ctx, repos[i].Path)
			if email == "" {
				if failed[i] = ctx.Err(); failed[i] == nil {
					failed[i] = errors.New("no Git email is set here, so the user's commits are not known")
				}
				return
			}
			want.Author = "<" + email + ">"
		case agentAnyone:
			want.Author = ""
		}
		for _, tree := range repos[i].Worktrees {
			if tree.Detached && tree.Head != "" {
				want.Heads = append(want.Heads, tree.Head)
			}
		}
		read[i], failed[i] = git.ReadRecent(ctx, repos[i].Path, want)
	})
	if err != nil {
		return found, err
	}
	at := map[string]int{}
	for i := range repos {
		if failed[i] != nil {
			found.Problems = append(found.Problems, workbenchFailure(repos[i].Path, failed[i]))
			continue
		}
		path := repoRowOf(&repos[i]).Path
		for _, commit := range read[i] {
			if j, twice := at[commit.Hash]; twice {
				found.Commits[j].Also = append(found.Commits[j].Also, path)
				continue
			}
			at[commit.Hash] = len(found.Commits)
			found.Commits = append(found.Commits, workbenchCommitRow{Commit: commit.Short, Subject: repository.RedactSecrets(shorten(commit.Subject, 200)), Time: workbenchTime(commit.At),
				Author: commit.Author, Repository: repos[i].DisplayName(), Path: path, Branch: commit.Branch, at: commit.At})
		}
	}
	slices.SortStableFunc(found.Commits, func(a, b workbenchCommitRow) int { return cmp.Compare(b.at, a.at) })
	if found.More = len(found.Commits) > most; found.More {
		found.Commits = found.Commits[:most]
	}
	return found, nil
}

// shownWorkbench has no counts: a page that has just opened is still reading.
type shownWorkbench struct {
	Page string `json:"page"`
}

func showWorkbenchAction(c *agentCall) (any, error) {
	var args struct{ Words, State, Repository, Note string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	filters, known := agentWorkbenchStates[args.State]
	if args.State != "" && !known {
		return nil, agentFail("invalid_params", "state must be one of %s", strings.Join(agentWorkbenchStateNames(), ", "))
	}
	path := strings.TrimSpace(args.Repository)
	if path != "" {
		if path = expandHome(path); !filepath.IsAbs(path) {
			return nil, agentFail("invalid_params", "repository must be a full path that search_workbench gave")
		}
		repos, err := c.workbenchRepos()
		if err != nil {
			return nil, err
		}
		if path = workbenchPath(repos, path); path == "" {
			return nil, agentFail("target_not_found", "that repository is not in the Workbench")
		}
	}
	page := agentPage{name: "Workbench", note: args.Note}
	if err := c.whenFree(nil, page, func() error {
		return c.shell.showWorkbenchFor(c, page, strings.TrimSpace(args.Words), filters, path)
	}); err != nil {
		return nil, err
	}
	return shownWorkbench{"workbench"}, nil
}

// workbenchPath is what the Workbench keeps a repository by, whichever of its
// folders is named.
func workbenchPath(repos []workbench.Repo, path string) string {
	path = workbench.CleanPath(path)
	for _, repo := range repos {
		if repo.Path == path || slices.ContainsFunc(repo.Worktrees, func(tree workbench.Worktree) bool { return tree.Path == path }) {
			return repo.Path
		}
	}
	return ""
}

// showWorkbenchFor brings the Workbench forward, narrowed to what the caller
// looked for, and offers the way back.
func (s *shell) showWorkbenchFor(c *agentCall, page agentPage, words string, filters wbFilters, path string) error {
	at := slices.IndexFunc(s.allTabs(), (*tab).isWorkbench)
	if at >= 0 {
		t := s.allTabs()[at]
		if s = s.windowOf(t); t.app.dialogOpen(true, false) {
			return agentFail("busy", "a dialog is open in lazygitGo; nothing was shown")
		}
	}
	from := s.placeNow()
	s.showWorkbench()
	a := s.activeApp()
	w := a.workbench
	if w == nil || w.store == nil {
		return agentFail("internal_error", "the Workbench did not open")
	}
	a.showRepositories("")
	w.mem.query, w.mem.repoScope, w.mem.flt = words, "", filters
	w.mem.view = w.mem.flt.view()
	w.mem.listCollapsed = false
	w.search()
	if !w.groups.all && (len(w.results.Repos) == 0 || path != "" && !w.inGroup(path)) {
		// The group the user has chosen does not have it.
		a.selectWorkbenchGroup("")
	}
	if path != "" {
		a.showRepositories(path)
	}
	if !c.asked {
		s.agents.keepBack(from, c.who.Session)
		s.agents.left = s.placeNow()
		a.notifyToast(appToast{
			id: "agent-shown", kind: "info", title: trf("A coding agent opened: %s", tr(page.name)), description: page.words(),
			action: "Back", onAction: func() { s.request(s.leaveAgentPage) }, timeout: 20 * time.Second, keepTimeout: true,
		})
	}
	s.invalidate()
	return nil
}

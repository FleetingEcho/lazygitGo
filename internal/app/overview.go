package app

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// The Overview page follows recent commits across several repositories. It is
// Git access is read-only. Each refresh captures the current checkout of each
// followed repository and the timeline pages from those revisions.

const (
	overviewPerRepoLimit = 50
	// overviewConcurrency bounds how many repositories are read at once.
	overviewConcurrency = 4
	overviewPageRows    = 100

	overviewSidebarWidth    float32 = 232
	overviewSidebarMinWidth float32 = 180
	overviewSidebarMaxWidth float32 = 480
)

var overviewIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="3.5" cy="4" r="1.1"/><circle cx="3.5" cy="8" r="1.1"/><circle cx="3.5" cy="12" r="1.1"/><path d="M7 4h6.5M7 8h6.5M7 12h4"/></svg>`))

// overviewCommit is one row of the timeline: a commit and the repository it
// was read from.
type overviewCommit struct {
	Repo   string
	Commit repository.Commit
	// Issue is the tracker number found in the subject, read once when the row
	// is loaded so drawing a frame never scans text.
	Issue string
	// MR is the merge request number ("!20450") found in the subject.
	MR string
}

// overviewRepoState is how far reading one repository got.
type overviewRepoState struct {
	loading  bool
	err      string
	count    int
	more     bool
	nextTime int64
	branch   string
	revision string
	order    []string
}

type overviewHistorySession interface {
	CommitHistoryHead(context.Context) (branch, revision string, err error)
	CommitHistoryOrder(context.Context, string, time.Time, time.Time, repository.CommitHistorySearch) ([]string, error)
	CommitHistoryPage(context.Context, []string) ([]repository.Commit, error)
}

// overviewHistoryOrderPager is implemented by the real Git session. Tests and
// other light sessions can still provide a complete small order instead.
type overviewHistoryOrderPager interface {
	CommitHistoryOrderPage(context.Context, string, time.Time, time.Time, repository.CommitHistorySearch, int, int) ([]string, error)
}

type overviewRepoPage struct {
	branch, revision string
	order            []string
	commits          []repository.Commit
}

type overviewCommitDetail struct {
	row     overviewCommit
	cancel  context.CancelFunc
	loading bool
	body    string
	files   []repository.CommitFile
	// folders summarises files by directory, computed once when they arrive.
	folders       []overviewFolderCount
	foldersOthers int
	// large is set when the commit changes more files than are listed here.
	large bool
	err   string
}

// overviewSetup is the "choose repositories" dialog. Its draft is applied only
// by the confirm button, so cancelling leaves the followed set alone.
type overviewSetup struct {
	open bool
	// isNew says the dialog creates an Overview rather than editing the one on
	// show; name is the draft of its name.
	isNew     bool
	name      string
	selected  map[string]bool
	custom    []string
	names     map[string]string
	resolving bool
	checking  bool
	err       string
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// overviewState is the Overview tab's page state.
type overviewState struct {
	config         overviewConfig
	rangeIdx       int
	period         *overviewPeriod
	periodDraft    *overviewPeriod
	token          uint64
	ctx            context.Context
	cancel         context.CancelFunc
	readPeriod     overviewPeriod
	repos          map[string]*overviewRepoState
	commits        []overviewCommit
	query          string
	requestedQuery string
	searchTimer    *time.Timer
	filter         string
	shown          int
	scroll         *ui.ScrollState
	loaded         time.Time
	started        bool
	setup          overviewSetup
	setupVersion   uint64
	rename         overviewRepo
	renameErr      string
	detail         *overviewCommitDetail
	// issueRepos maps an issue number to the repositories whose loaded commits
	// mention it, kept as rows arrive so a row looks its link up in O(1).
	issueRepos map[string]map[string]struct{}
	// mrCounts counts loaded commits per merge request, kept as rows arrive.
	mrCounts map[string]int
	// sync is each repository's ahead/behind/dirty state. It is read after the
	// commits, never blocks them, and survives searches so typing does not
	// re-read every working tree.
	sync map[string]*repository.RepoSyncStatus
	// seenBefore is when this Overview was last opened; newer commits get a dot.
	seenBefore int64
	// colors gives each followed repository its own color in this Overview.
	colors map[string]s.Color
	// sidebarW is the repository list's width, dragged at the divider.
	sidebarW float32
	// colorFor names the repository whose color panel is open, "" while none is;
	// colorOpen follows the popover's own state and colorCustom is the color
	// well's live value.
	colorFor    string
	colorOpen   bool
	colorCustom s.Color
}

// cur is the Overview on show, nil when the user has none yet.
func (o *overviewState) cur() *overviewDef { return o.config.current() }

// followed is the set the Overview on show follows.
func (o *overviewState) followed() []overviewRepo {
	if def := o.cur(); def != nil {
		return def.Repos
	}
	return nil
}

// syncRange points the time-range control at the Overview on show.
func (o *overviewState) syncRange() {
	o.rangeIdx = overviewDefaultRange
	o.period, o.periodDraft = nil, nil
	if def := o.cur(); def != nil {
		if def.Period != nil && def.Period.valid() {
			o.period = def.Period
		}
		for i, days := range overviewRanges {
			if days == def.Days {
				o.rangeIdx = i
			}
		}
	}
}

// saveRange remembers the chosen window on the Overview on show.
func (a *app) saveOverviewRange() {
	o := a.overview
	if def := o.cur(); def != nil {
		def.Days = overviewRanges[o.rangeIdx]
		def.Period = o.period
		if saved, err := saveOverviewDef(a.dataDir(), *def, false); err == nil {
			o.config = saved
		}
	}
}

func newOverviewState() *overviewState {
	return &overviewState{
		repos:    map[string]*overviewRepoState{},
		shown:    overviewPageRows,
		rangeIdx: overviewDefaultRange,
		sidebarW: overviewSidebarWidth,
	}
}

// overviewIntent says what the Overview page does on arrival.
type overviewIntent int

const (
	// overviewShow reads and shows the chosen Overview.
	overviewShow overviewIntent = iota
	// overviewCreate opens the dialog for a new Overview.
	overviewCreate
	// overviewEdit opens the dialog for the chosen Overview.
	overviewEdit
)

// applyOverviewRequest points the page at the Overview the home page chose and
// does what was asked. The saved set is read again each time: the home page's
// list may have renamed, removed or added Overviews since the tab last looked.
func (a *app) applyOverviewRequest(id string, intent overviewIntent) {
	o := a.overview
	if o == nil {
		return
	}
	o.started = true
	o.config = loadOverviewConfig(a.dataDir())
	if o.config.byID(id) != nil {
		o.config.Active = id
	}
	o.filter, o.query = "", ""
	o.rename = overviewRepo{}
	o.sync = nil
	o.syncRange()
	o.markSeen(a.dataDir())
	a.closeOverviewSetup()
	switch {
	case intent == overviewCreate:
		a.stopOverview()
		o.commits, o.repos = nil, map[string]*overviewRepoState{}
		a.newOverview()
	case o.cur() == nil || len(o.followed()) == 0:
		a.stopOverview()
		o.commits, o.repos = nil, map[string]*overviewRepoState{}
		a.openOverviewSetup()
	case intent == overviewEdit:
		a.reloadOverview()
		a.openOverviewSetup()
	default:
		a.reloadOverview()
	}
}

// stopOverview ends reads still in flight, for a tab that is going away.
func (a *app) stopOverview() {
	if o := a.overview; o != nil {
		o.token++
		if o.searchTimer != nil {
			o.searchTimer.Stop()
			o.searchTimer = nil
		}
		if o.cancel != nil {
			o.cancel()
			o.cancel = nil
		}
		o.ctx = nil
		o.detail = nil
	}
}

// reloadOverview reads every followed repository again. Each one reports as it
// finishes, so the timeline fills in rather than waiting for the slowest.
func (a *app) reloadOverview() {
	o := a.overview
	if o == nil {
		return
	}
	a.stopOverview()
	o.requestedQuery = strings.TrimSpace(o.query)
	o.commits, o.issueRepos, o.mrCounts = nil, nil, nil
	o.repos = map[string]*overviewRepoState{}
	o.resetTimeline()
	o.loaded = time.Time{}
	repos := o.followed()
	if len(repos) == 0 || a.opener == nil {
		return
	}
	o.ctx, o.cancel = context.WithCancel(context.Background())
	o.readPeriod = overviewPeriod{}
	if !o.searching() {
		o.readPeriod = o.overviewReadPeriod(time.Now())
	}
	for _, repo := range repos {
		o.repos[repo.Path] = &overviewRepoState{}
	}
	a.readOverviewPages(o, true)
}

func (o *overviewState) resetTimeline() {
	o.shown = overviewPageRows
	scrollToTop(o.scroll)
}

func (o *overviewState) canLoadMore() bool {
	filter := o.activeRepoFilter()
	for path, state := range o.repos {
		if state.more && (filter == "" || path == filter) {
			return true
		}
	}
	return false
}

func (a *app) readOverviewPages(o *overviewState, initial bool) {
	if o.ctx == nil || o.anyLoading() {
		return
	}
	ctx, token, period, opener := o.ctx, o.token, o.readPeriod, a.opener
	slots := make(chan struct{}, overviewConcurrency)
	syncSlots := make(chan struct{}, 2)
	readSync := initial && !o.searching()
	filter := o.activeRepoFilter()
	for _, repo := range o.followed() {
		path := repo.Path
		state := o.repos[path]
		if state == nil || (!initial && (!state.more || (filter != "" && path != filter))) {
			continue
		}
		state.loading = true
		search := overviewSearchForRepo(o.query, repo)
		offset := state.count
		page := overviewRepoPage{branch: state.branch, revision: state.revision, order: state.order}
		go func() {
			defer a.recoverBackground()
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			result, err := readOverviewCommits(ctx, opener, path, period, search, offset, page, initial)
			<-slots
			a.update(func() { a.finishOverviewRepo(token, path, result, err) })
			if !readSync || err != nil {
				return
			}
			// Status never delays the commits above, and a repository too big
			// to check quickly just shows no state.
			select {
			case syncSlots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-syncSlots }()
			status, ok := readOverviewSync(ctx, opener, path)
			if ok {
				a.update(func() {
					if a.overview == o && o.token == token {
						if o.sync == nil {
							o.sync = map[string]*repository.RepoSyncStatus{}
						}
						o.sync[path] = &status
					}
				})
			}
		}()
	}
}

func readOverviewCommits(ctx context.Context, opener repositoryOpener, path string, period overviewPeriod, search repository.CommitHistorySearch,
	offset int, page overviewRepoPage, initial bool) (overviewRepoPage, error) {
	session, err := opener.Open(ctx, path)
	if err != nil {
		return page, err
	}
	defer closeRepositorySession(session)
	searcher, ok := session.(overviewHistorySession)
	if !ok {
		return page, errors.New("this repository cannot list commits")
	}
	if pager, ok := searcher.(overviewHistoryOrderPager); ok {
		if initial {
			page.branch, page.revision, err = searcher.CommitHistoryHead(ctx)
			if err != nil {
				return page, err
			}
		}
		hashes, readErr := pager.CommitHistoryOrderPage(ctx, page.revision, period.From, period.To,
			search, offset, overviewPerRepoLimit+1)
		if readErr != nil {
			return page, readErr
		}
		page.commits, err = searcher.CommitHistoryPage(ctx, hashes)
		return page, err
	}
	if initial {
		page.branch, page.revision, err = searcher.CommitHistoryHead(ctx)
		if err != nil {
			return page, err
		}
		page.order, err = searcher.CommitHistoryOrder(ctx, page.revision, period.From, period.To, search)
		if err != nil {
			return page, err
		}
	}
	h := page.order[offset:min(offset+overviewPerRepoLimit+1, len(page.order))]
	page.commits, err = searcher.CommitHistoryPage(ctx, h)
	return page, err
}

func (a *app) finishOverviewRepo(token uint64, path string, page overviewRepoPage, err error) {
	o := a.overview
	if o == nil || token != o.token {
		return
	}
	state := o.repos[path]
	if state == nil {
		return
	}
	state.loading = false
	state.branch, state.revision, state.order = page.branch, page.revision, page.order
	commits := page.commits
	state.more = false
	if err != nil {
		switch {
		case errors.Is(err, os.ErrNotExist):
			state.err = tr("Folder no longer exists")
		case errors.Is(err, repository.ErrNotRepository):
			state.err = tr("Not a Git repository")
		default:
			state.err = safeError(err)
		}
	}
	if err == nil && len(commits) > overviewPerRepoLimit {
		state.more = true
		state.nextTime = commits[overviewPerRepoLimit].UnixTimestamp
		commits = commits[:overviewPerRepoLimit]
	}
	state.count += len(commits)
	for _, commit := range commits {
		issue := overviewIssueID(commit.Subject)
		mr := overviewMRID(commit.Subject)
		o.commits = append(o.commits, overviewCommit{Repo: path, Commit: commit, Issue: issue, MR: mr})
		if mr != "" {
			if o.mrCounts == nil {
				o.mrCounts = map[string]int{}
			}
			o.mrCounts[mr]++
		}
		if issue != "" {
			if o.issueRepos == nil {
				o.issueRepos = map[string]map[string]struct{}{}
			}
			if o.issueRepos[issue] == nil {
				o.issueRepos[issue] = map[string]struct{}{}
			}
			o.issueRepos[issue][path] = struct{}{}
		}
	}
	sort.SliceStable(o.commits, func(i, j int) bool {
		left, right := o.commits[i], o.commits[j]
		if left.Commit.UnixTimestamp != right.Commit.UnixTimestamp {
			return left.Commit.UnixTimestamp > right.Commit.UnixTimestamp
		}
		return left.Repo < right.Repo
	})
	if !o.anyLoading() {
		o.loaded = time.Now()
	}
}

// timelineCommits keeps the oldest buffered rows off screen until the other
// repositories have paged far enough to merge their commits below the viewport.
func (o *overviewState) timelineCommits() []overviewCommit {
	var nextTime int64
	var nextRepo string
	filter := o.activeRepoFilter()
	for path, state := range o.repos {
		if !state.more || (filter != "" && path != filter) {
			continue
		}
		if nextRepo == "" || state.nextTime > nextTime || (state.nextTime == nextTime && path < nextRepo) {
			nextTime, nextRepo = state.nextTime, path
		}
	}
	if nextRepo == "" {
		return o.commits
	}
	end := sort.Search(len(o.commits), func(i int) bool {
		row := o.commits[i]
		return row.Commit.UnixTimestamp < nextTime || (row.Commit.UnixTimestamp == nextTime && row.Repo > nextRepo)
	})
	return o.commits[:end]
}

func (o *overviewState) anyLoading() bool {
	for _, state := range o.repos {
		if state.loading {
			return true
		}
	}
	return false
}

func (o *overviewState) failures() int {
	count := 0
	for _, state := range o.repos {
		if state.err != "" {
			count++
		}
	}
	return count
}

// visibleCommits applies the sidebar filter to the ordered timeline.
func (o *overviewState) visibleCommits() []overviewCommit {
	commits := o.timelineCommits()
	filter := o.activeRepoFilter()
	if filter == "" {
		return commits
	}
	var out []overviewCommit
	for _, row := range commits {
		if row.Repo == filter {
			out = append(out, row)
		}
	}
	return out
}

// overviewRepoColor gives a repository the same color every time, so its pill
// is recognisable down a long timeline.
func overviewRepoColor(path string) s.Color {
	return overviewHashColor(path)
}

// repoColor is the repository's color in this Overview. Each follows its hashed
// preferred color, and one that would repeat another's takes the next free one,
// so no two repeat until there are more repositories than colors. The result is
// the same every time for the same set, and cached until the set changes.
func (o *overviewState) repoColor(path string) s.Color {
	repos := o.followed()
	if color, ok := o.colors[path]; ok && len(o.colors) == len(repos) {
		return color
	}
	names := accentNames
	used := make(map[int]bool, len(repos))
	colors := make(map[string]s.Color, len(repos))
	for _, repo := range repos {
		// A color the user chose is theirs: it takes no slot from the others.
		if chosen, ok := parseCustomAccent(repo.Color); ok {
			colors[repo.Path] = chosen
			continue
		}
		h := fnv.New32a()
		_, _ = h.Write([]byte(strings.ToLower(repo.Path)))
		slot := int(h.Sum32()) % len(names)
		for step := 0; step < len(names) && used[slot]; step++ {
			slot = (slot + 1) % len(names)
		}
		used[slot] = true
		colors[repo.Path] = accentChoices[names[slot]]
	}
	o.colors = colors
	if color, ok := colors[path]; ok {
		return color
	}
	return overviewRepoColor(path)
}

func overviewHashColor(value string) s.Color {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(value)))
	names := accentNames
	return accentChoices[names[int(h.Sum32())%len(names)]]
}

func overviewInitial(name, email string) string {
	for _, source := range []string{name, email} {
		for _, r := range source {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return strings.ToUpper(string(r))
			}
		}
	}
	return "?"
}

// overviewDayLabel names the day a group of rows belongs to.
func overviewDayLabel(day, now time.Time) string {
	y1, m1, d1 := day.Date()
	y2, m2, d2 := now.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return tr("Today")
	}
	yesterday := now.AddDate(0, 0, -1)
	y3, m3, d3 := yesterday.Date()
	if y1 == y3 && m1 == m3 && d1 == d3 {
		return tr("Yesterday")
	}
	if y1 == y2 {
		return day.Format("Mon, Jan 2")
	}
	return day.Format("Mon, Jan 2, 2006")
}

// ---- Setup dialog state ----------------------------------------------------

// followableRecents lists the recent repositories the Overview can follow:
// Git repositories on this machine. Editor-only folders are not repositories,
// and an SSH workspace would open a connection for every refresh.
func (a *app) followableRecents() (local []recentRepository, remote []recentRepository) {
	for _, repo := range a.recentRepositories {
		if repo.EditorOnly {
			continue
		}
		if location, err := workspace.Parse(repo.Path); err == nil && location.IsRemote() {
			remote = append(remote, repo)
			continue
		}
		local = append(local, repo)
	}
	return local, remote
}

// openOverviewSetup edits the Overview on show, or creates the first one when
// there is none.
func (a *app) openOverviewSetup() {
	a.beginOverviewSetup(a.overview != nil && a.overview.cur() == nil)
}

// newOverview opens the dialog for an additional Overview.
func (a *app) newOverview() { a.beginOverviewSetup(true) }

func (a *app) beginOverviewSetup(isNew bool) {
	o := a.setupHost()
	if o == nil {
		return
	}
	local, _ := a.followableRecents()
	setup := &o.setup
	o.setupVersion++
	*setup = overviewSetup{open: true, isNew: isNew, selected: map[string]bool{}, names: map[string]string{}}
	if isNew {
		name := tr("New overview")
		if len(o.config.Overviews) == 0 {
			name = tr("My repositories")
		}
		setup.name = uniqueOverviewName(o.config.Overviews, name, "")
		if len(o.config.Overviews) == 0 {
			// The first time: start with the most recent few ticked, so the
			// common case is one click on the confirm button.
			for i, repo := range local {
				if i >= 5 {
					break
				}
				setup.selected[repo.Path] = true
			}
		}
		return
	}
	def := o.cur()
	setup.name = def.Name
	known := make(map[string]string, len(local))
	for _, repo := range local {
		known[cleanRepoPath(repo.Path)] = repo.Path
	}
	var unmatched []string
	for _, repo := range def.Repos {
		path := repo.Path
		if recent := known[cleanRepoPath(path)]; recent != "" {
			path = recent
			setup.selected[path] = true
		} else {
			setup.custom = append(setup.custom, path)
			unmatched = append(unmatched, path)
		}
		if repo.Name != "" && setup.names[path] == "" {
			setup.names[path] = repo.Name
		}
	}
	if len(unmatched) > 0 && len(known) > 0 && a.opener != nil {
		a.matchOverviewRecentRoots(o, known, unmatched)
	}
}

func (a *app) matchOverviewRecentRoots(o *overviewState, known map[string]string, unmatched []string) {
	o.setup.resolving = true
	version, opener := o.setupVersion, a.opener
	go func() {
		defer a.recoverBackground()
		matches := make(map[string]string)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, path := range unmatched {
			if root, err := openOverviewWorkspaceRoot(ctx, opener, path); err == nil {
				matches[path] = known[root]
			}
		}
		a.update(func() {
			if a.setupHost() != o || o.setupVersion != version {
				return
			}
			setup := &o.setup
			setup.resolving = false
			kept := setup.custom[:0]
			for _, path := range setup.custom {
				recent := matches[path]
				if recent == "" {
					kept = append(kept, path)
					continue
				}
				setup.selected[recent] = true
				if setup.names[recent] == "" {
					setup.names[recent] = setup.names[path]
				}
			}
			setup.custom = kept
		})
	}()
}

func (a *app) closeOverviewSetup() {
	if o := a.setupHost(); o != nil {
		o.setupVersion++
		o.setup = overviewSetup{}
		if o == a.pickerEdit {
			a.pickerEdit = nil
		}
	}
}

// setupHost owns the setup dialog: the Overview tab's state, or on the home page
// the throwaway state the picker's Edit button opens it with.
func (a *app) setupHost() *overviewState {
	if a.overview != nil {
		return a.overview
	}
	return a.pickerEdit
}

// newOverviewFromPicker opens the setup dialog for an additional Overview
// without opening the Overview page; the new one is added to the picker's list.
func (a *app) newOverviewFromPicker() {
	o := newOverviewState()
	o.config = loadOverviewConfig(a.dataDir())
	a.pickerEdit = o
	a.beginOverviewSetup(true)
}

// editOverviewFromPicker opens the setup dialog for one saved Overview without
// leaving the picker or opening the Overview page.
func (a *app) editOverviewFromPicker(id string) {
	config := loadOverviewConfig(a.dataDir())
	if config.byID(id) == nil {
		return
	}
	o := newOverviewState()
	o.config = config
	o.config.Active = id
	a.pickerEdit = o
	a.beginOverviewSetup(false)
}

// applyOverviewSetup stores the draft: a new Overview, or the changes to the
// one on show, and reads it.
func (a *app) applyOverviewSetup() {
	o := a.setupHost()
	if o == nil || !o.setup.open || o.setup.resolving {
		return
	}
	local, _ := a.followableRecents()
	var repos []overviewRepo
	for _, repo := range local {
		if o.setup.selected[repo.Path] {
			repos = append(repos, overviewRepo{Path: repo.Path, Name: o.setup.names[repo.Path]})
		}
	}
	for _, path := range o.setup.custom {
		repos = append(repos, overviewRepo{Path: path, Name: o.setup.names[path], Custom: true})
	}
	repos = normalizeOverviewRepos(repos)
	// Editing the list of repositories keeps the colors the user gave them.
	if def := o.cur(); def != nil && !o.setup.isNew {
		for i := range repos {
			for _, before := range def.Repos {
				if before.Path == repos[i].Path {
					repos[i].Color = before.Color
				}
			}
		}
	}
	isNew := o.setup.isNew
	name := cleanOverviewName(o.setup.name)
	if name == "" {
		name = tr("Overview")
	}
	exceptID := ""
	if !o.setup.isNew {
		if def := o.cur(); def != nil {
			exceptID = def.ID
		}
	}
	// Other tabs and the picker may have added or renamed Overviews since this
	// one loaded, so the check reads the file.
	if overviewNameTaken(loadOverviewConfig(a.dataDir()).Overviews, name, exceptID) {
		o.setup.err = trf("An Overview named \"%s\" already exists. Choose a different name.", name)
		return
	}
	if o.setup.isNew {
		id := newOverviewID(o.config.Overviews)
		o.config.Overviews = append(o.config.Overviews, overviewDef{
			ID: id, Name: name, Repos: repos, Days: overviewRanges[overviewDefaultRange],
		})
		o.config.Active = id
		o.syncRange()
	} else if def := o.cur(); def != nil {
		def.Name = name
		def.Repos = repos
	}
	o.filter, o.query = "", ""
	if o == a.pickerEdit {
		// Only the saved list changes; the picker's own choice of Overview stays.
		created := ""
		if isNew {
			created = o.config.Active
		}
		o.config.Active = a.overviewPicker.config.Active
		_ = saveOverviewConfig(a.dataDir(), o.config)
		a.overviewPicker.config = o.config
		a.overviewPicker.open = true
		a.closeOverviewSetup()
		if created != "" {
			// A new Overview opens on its own page; edits stay in the list.
			a.chooseOverview(created, overviewShow)
		}
		return
	}
	if def := o.cur(); def != nil {
		if saved, err := saveOverviewDef(a.dataDir(), *def, isNew); err == nil {
			o.config = saved
		}
	}
	a.closeOverviewSetup()
	a.reloadOverview()
}

func (o *overviewState) selectedCount() int {
	count := len(o.setup.custom)
	for _, on := range o.setup.selected {
		if on {
			count++
		}
	}
	return count
}

// addOverviewFolder asks for a folder, checks it is a Git repository, and adds
// it to the draft. Opening it is the check: it is the same test the picker
// applies, so a folder accepted here is one a tab can open later.
func (a *app) addOverviewFolder() {
	o := a.setupHost()
	if o == nil || o.setup.resolving || o.setup.checking || a.opener == nil {
		return
	}
	o.setup.checking = true
	o.setup.err = ""
	opener := a.opener
	options := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Add a repository folder"),
		ButtonLabel: tr("Add"),
		Directory:   true,
	}
	version := o.setupVersion
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		path := ""
		if err == nil && len(paths) > 0 {
			path = cleanRepoPath(paths[0])
			root, openErr := openOverviewWorkspaceRoot(context.Background(), opener, path)
			if openErr == nil {
				path = root
			}
			err = openErr
		}
		a.update(func() {
			if a.setupHost() != o || version != o.setupVersion || !o.setup.open {
				return
			}
			o.setup.checking = false
			switch {
			case path == "" && err == nil:
				// The chooser was cancelled.
			case errors.Is(err, repository.ErrNotRepository):
				o.setup.err = trf("%s is not a Git repository", repoName(path))
			case err != nil:
				o.setup.err = safeError(err)
			default:
				a.addOverviewDraftPath(path)
			}
		})
	}()
}

func openOverviewWorkspaceRoot(ctx context.Context, opener repositoryOpener, path string) (string, error) {
	session, err := opener.Open(ctx, path)
	if err != nil {
		return "", err
	}
	defer closeRepositorySession(session)
	if location := openedLocation(session, repository.Snapshot{Root: path}, path); location.Valid() {
		return cleanRepoPath(location.String()), nil
	}
	return cleanRepoPath(path), nil
}

// addOverviewDraftPath adds a folder to the draft: ticking it when it is one of
// the recent repositories, listing it under added folders otherwise.
func (a *app) addOverviewDraftPath(path string) {
	o := a.setupHost()
	local, _ := a.followableRecents()
	for _, repo := range local {
		if cleanRepoPath(repo.Path) == path {
			o.setup.selected[repo.Path] = true
			return
		}
	}
	for _, existing := range o.setup.custom {
		if existing == path {
			return
		}
	}
	o.setup.custom = append(o.setup.custom, path)
}

// ---- Page ------------------------------------------------------------------

func (a *app) overviewView() {
	// The same floating islands the repository page uses: a header bar, then
	// the content card, on the window's backdrop. Another Overview chosen is
	// another state, and the page is made anew for it.
	ui.DynamicOn(live(func() *overviewState { return a.overview }), func(o *overviewState) {
		if o == nil {
			return
		}
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) })).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(islandGap/2)).Children(func() {
				a.overviewHeader(o)
				// Two island cards with a draggable divider between them, as the
				// repository page's lists and details have.
				o.sidebarW = min(max(o.sidebarW, overviewSidebarMinWidth), overviewSidebarMaxWidth)
				ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					paneSplit(&o.sidebarW, func() {
						islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip))).Children(func() {
							a.overviewSidebar(o)
						})
					}, func() {
						islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip))).Children(func() {
							a.overviewMain(o)
						})
					}).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			})
		})
		a.overviewSetupModal(o)
		a.overviewRenameModal(o)
		a.overviewPeriodModal(o)
	})
}

// overviewHeader is the repository page's bar, adapted: the Overview's own name
// (a dropdown over all of them) where the repository's name and branch sit,
// and only the controls that mean something here on the right — refresh, the
// repository set, the theme and settings. Fetch, pull, push and the editor
// belong to one repository, so they are left out.
func (a *app) overviewHeader(o *overviewState) {
	header := islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(6, 14), s.NoShrink(true))).Label(tr("Overview header"))
	header.Children(func() {
		a.overviewTitle(o)
		ui.Show(live(func() bool { return o.cur() != nil }), func() {
			ui.Text(live(func() string { return a.overviewSubtitle(o) })).
				Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
		})
		ui.Row().Style(s.Grow(1), s.Justify(s.End), s.Align(s.Center), s.Gap(6)).Children(func() {
			type controls struct{ open, themeButton, settings bool }
			ui.DynamicOn(live(func() controls {
				return controls{o.cur() != nil, a.headerActionVisible("theme"), a.headerActionVisible("settings")}
			}), func(now controls) {
				if now.open {
					a.overviewRangeControl(o)
					toolbarSeparator()
					iconButton("Refresh overview", "Read the repositories again (does not fetch)", refreshIcon,
						func() bool { return len(o.followed()) == 0 }, a.reloadOverview)
					iconButton("Edit overview", "Rename this Overview or change its repositories", folderIcon,
						nil, a.openOverviewSetup)
				}
				if a.anyHeaderActionVisible("theme", "settings") && now.open {
					toolbarSeparator()
				}
				if now.themeButton {
					a.themeButton()
				}
				if now.settings {
					iconButton("Settings", "Settings (Ctrl+,)", settingsIcon, nil, a.openSettings)
				}
			})
		})
	})
}

// overviewTitle is the Overview's name in the bar. Switching, creating and
// deleting Overviews happen from the home page's Overview entry.
func (a *app) overviewTitle(o *overviewState) {
	name := live(func() string {
		if def := o.cur(); def != nil {
			return def.Name
		}
		return tr("Overview")
	})
	ui.Icon(overviewIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
	ui.Text(name).Tooltip(name).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true), s.MaxWidth(280))
}

func (a *app) overviewSubtitle(o *overviewState) string {
	n := len(o.followed())
	if n == 0 {
		return ""
	}
	text := trf("%d repositories", n)
	if n == 1 {
		text = tr("1 repository")
	}
	if o.anyLoading() {
		return text + " · " + tr("reading…")
	}
	if !o.loaded.IsZero() {
		text += " · " + trf("updated %s", o.loaded.Format("15:04"))
	}
	return text
}

// overviewSidebar lists the followed repositories with how each read went. A
// click narrows the timeline to one of them.
func (a *app) overviewSidebar(o *overviewState) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(12, 10), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 6, 0, 8), s.Gap(6)).Children(func() {
			ui.Text(tr("Repositories")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1),
				s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			flatIconButton("Choose repositories", "Choose which repositories the Overview follows",
				plusIcon, 14, 5, nil, a.openOverviewSetup)
		})
		ui.ScrollView().Label(tr("Followed repositories")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				a.overviewSidebarRow("", func() overviewSideRow {
					return overviewSideRow{
						name: tr("All repositories"), badge: strconvCount(len(o.commits)),
						selected: o.activeRepoFilter() == "", searching: o.searching(),
					}
				}, nil, func() { o.filter = ""; o.resetTimeline() })
				ui.For(func() []overviewRepo { trackUI(); return o.followed() }, func(r overviewRepo) string { return r.Path }, func(repo overviewRepo) {
					path := repo.Path
					a.overviewSidebarRow(path, func() overviewSideRow { return a.overviewSideRowOf(o, path) },
						func() s.Color { return o.repoColor(path) }, func() {
							if o.filter == path {
								o.filter = ""
							} else {
								o.filter = path
							}
							o.resetTimeline()
						})
				})
			})
		})
	})
}

// overviewSideRow is what a row of the repository list shows.
type overviewSideRow struct {
	name, branch, badge, problem string
	selected, searching          bool
}

func (a *app) overviewSideRowOf(o *overviewState, path string) overviewSideRow {
	row := overviewSideRow{selected: o.activeRepoFilter() == path, searching: o.searching()}
	for _, repo := range o.followed() {
		if repo.Path == path {
			row.name = repo.displayName()
		}
	}
	if state := o.repos[path]; state != nil {
		row.branch = state.branch
		if row.branch == "" && state.revision != "" {
			row.branch = tr("Detached HEAD")
		}
		switch {
		case state.loading || o.searchTimer != nil:
			row.badge = "…"
		case state.err != "":
			row.problem, row.badge = state.err, "!"
		default:
			row.badge = strconvCount(state.count)
			if state.more {
				row.badge += "+"
			}
		}
	}
	if row.branch != "" {
		row.branch += overviewSyncLabel(o.sync[path])
	}
	return row
}

func strconvCount(n int) string {
	return strconv.Itoa(n)
}

func overviewCount(label string, n int) string {
	return label + " ×" + strconv.Itoa(n)
}

func (a *app) overviewSidebarRow(key string, view func() overviewSideRow, color func() s.Color, run func()) {
	selected := func() bool { trackUI(); return view().selected }
	item := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
		s.Dynamic(func() s.Attr {
			if selected() {
				return s.Background(s.Palette.Accent.Alpha(0.12))
			}
			return s.Hover(s.Background(s.Palette.SurfaceHover))
		}))
	if key != "" {
		item.Style(s.Padding(0, 6, 0, 0))
	}
	item.Children(func() {
		name := live(func() string { return view().name })
		row := navButtonBase().Label(name).Disabled(live(func() bool { return view().searching })).
			Tooltip(live(func() string {
				now := view()
				tip := overviewRowTooltip(key, now.name, now.problem)
				if now.branch != "" {
					tip += "\n" + now.branch
				}
				return tip
			})).OnClick(handler(run))
		row.Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Start), s.Gap(8), s.Padding(7, 8),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
		row.Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.NoShrink(true), s.Radius(4), s.Dynamic(func() s.Attr {
				trackUI()
				if color == nil {
					return s.Background(s.Palette.Accent)
				}
				return s.Background(color())
			}))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(name).Style(s.SingleLine(true), s.Dynamic(func() s.Attr {
					if selected() {
						return s.FontWeight(s.Bold)
					}
					return s.Attr{}
				}))
				ui.Show(live(func() bool { return view().branch != "" }), func() {
					ui.Text(live(func() string { return view().branch })).
						Style(s.SingleLine(true), smallText(2), s.TextColor(s.Palette.TextMuted))
				})
			})
			ui.Show(live(func() bool { return view().badge != "" }), func() {
				ui.Text(live(func() string { return view().badge })).Style(smallText(1), s.Dynamic(func() s.Attr {
					trackUI()
					if view().problem != "" {
						return s.TextColor(s.Palette.Danger)
					}
					return s.TextColor(s.Palette.TextMuted)
				}))
			})
		})
	})
	if key == "" {
		return
	}
	// Rename, color and removal live in the row's context menu, so the row stays
	// a clean target for filtering the timeline.
	item.PopoverMenu(func(m *ui.Menu) {
		o := a.overview
		m.Item(tr("Rename")).Disabled(o.searching()).OnClick(handler(func() {
			o.rename = overviewRepo{Path: key, Name: view().name}
			o.renameErr = ""
		}))
		m.Item(tr("Change color")).OnClick(handler(func() {
			o.colorFor = key
			o.colorOpen = true
			o.colorCustom = s.Color{}
		}))
		m.Separator()
		m.Item(tr("Remove from Overview")).Danger().Disabled(a.confirm != nil).OnClick(handler(func() {
			a.confirmRemoveOverviewRepo(key, view().name)
		}))
	})
	open := bindFunc(func() bool {
		return a.overview != nil && a.overview.colorFor == key && a.overview.colorOpen
	}, func(shown bool) {
		a.overview.colorOpen = shown
		if !shown {
			a.overview.colorFor = ""
		}
	})
	ui.Popover(item, open, func(ui.Element) { a.overviewColorPanel(a.overview, key) })
}

// overviewColorPanel is the color picker a repository offers: the accent
// swatches, a well for any color, and the way back to the automatic one. A
// choice is saved with the Overview and shows at once.
func (a *app) overviewColorPanel(o *overviewState, path string) {
	current := func() string {
		if def := o.cur(); def != nil {
			for _, repo := range def.Repos {
				if repo.Path == path {
					return repo.Color
				}
			}
		}
		return ""
	}
	choose := func(color string) {
		a.setOverviewRepoColor(o, path, color)
		o.colorOpen = false
		o.colorFor = ""
	}
	ui.Column().Style(s.Gap(10), s.Padding(12)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Repository color")).Style(s.FontWeight(s.Bold))
			ui.Spacer().Style(s.Grow(1))
			ui.Show(live(func() bool { return current() != "" }), func() {
				navButton(tr("Use automatic color")).OnClick(handler(func() { choose("") }))
			})
		})
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			for _, name := range accentNames {
				color := accentChoices[name]
				chosen := func() bool { trackUI(); return current() != "" && current() == formatCustomAccent(color) }
				// A swatch is a finished choice: apply it and put the panel away.
				swatch := navButtonBase().Label(tr(name)).Tooltip(tr(name)).
					OnClick(handler(func() { choose(formatCustomAccent(color)) }))
				swatch.Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Background(color),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) }),
					s.Hover(s.BorderWidth(2), s.BorderColor(s.Palette.Text.Alpha(0.5))),
					s.Dynamic(func() s.Attr {
						if chosen() {
							return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Text))
						}
						return s.Attr{}
					}))
				swatch.Children(func() {
					ui.Show(chosen, func() { ui.Icon(commitIcon).Style(s.FontSize(14), s.TextColor(accentText(color))) })
				})
			}
			well := bindFunc(func() s.Color {
				if o.colorCustom != (s.Color{}) {
					return o.colorCustom
				}
				if chosen, ok := parseCustomAccent(current()); ok {
					return chosen
				}
				return o.repoColor(path)
			}, func(color s.Color) {
				o.colorCustom = color
				a.setOverviewRepoColor(o, path, formatCustomAccent(s.RGB(color.R, color.G, color.B)))
			})
			recordedInput(ui.ColorWell(well)).Label(tr("Custom color")).Tooltip(tr("Choose a custom color"))
		})
	})
}

// setOverviewRepoColor saves the color of one followed repository with its
// Overview; "" gives it back the automatic one. The change shows at once, in
// the list and on the timeline's pills.
func (a *app) setOverviewRepoColor(o *overviewState, path, color string) {
	current := o.cur()
	if current == nil {
		return
	}
	def := *current
	def.Repos = slices.Clone(def.Repos)
	found := false
	for i := range def.Repos {
		if def.Repos[i].Path == path {
			def.Repos[i].Color = color
			found = true
		}
	}
	if !found {
		return
	}
	saved, err := saveOverviewDef(a.dataDir(), def, false)
	if err != nil {
		a.notifyError(err)
		return
	}
	o.config = saved
	o.colors = nil
}

func (a *app) confirmRemoveOverviewRepo(path, name string) {
	o := a.overview
	if o == nil || o.cur() == nil {
		return
	}
	id := o.cur().ID
	a.askConfirm(confirmRequest{
		title:        "Remove repository",
		message:      trf("Remove %s from this Overview?", name),
		detail:       "The repository and its files will remain on disk.",
		confirmLabel: "Remove",
		destructive:  true,
		run: func() {
			if a.overview == o && o.cur() != nil && o.cur().ID == id {
				a.removeOverviewRepo(o, id, path)
			}
		},
	})
}

func (a *app) removeOverviewRepo(o *overviewState, id, path string) {
	current := o.config.byID(id)
	if current == nil {
		return
	}
	def := *current
	def.Repos = slices.DeleteFunc(slices.Clone(def.Repos), func(repo overviewRepo) bool { return repo.Path == path })
	saved, err := saveOverviewDef(a.dataDir(), def, false)
	if err != nil {
		a.notifyError(err)
		return
	}
	o.config = saved
	delete(o.repos, path)
	o.commits = slices.DeleteFunc(o.commits, func(row overviewCommit) bool { return row.Repo == path })
	if o.detail != nil && o.detail.row.Repo == path {
		if o.detail.cancel != nil {
			o.detail.cancel()
		}
		o.detail = nil
	}
	if o.filter == path {
		o.filter = ""
		o.resetTimeline()
	}
	if len(def.Repos) == 0 {
		a.stopOverview()
	}
}

func overviewRowTooltip(path, name, problem string) string {
	if path == "" {
		return name
	}
	if problem != "" {
		return path + "\n" + problem
	}
	return path
}

func (a *app) overviewMain(o *overviewState) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		ui.Show(live(func() bool { return o.cur() == nil || len(o.followed()) == 0 }), func() {
			a.overviewEmpty(o, "folder")
		}, func() {
			a.overviewToolbar(o)
			type body struct {
				kind                string
				searching, filtered bool
				further             bool
			}
			ui.DynamicOn(live(func() body {
				rows := o.visibleCommits()
				switch {
				case o.searchTimer != nil || (len(rows) == 0 && (o.anyLoading() || o.canLoadMore())):
					return body{kind: "loading", searching: o.searching()}
				case len(rows) == 0:
					return body{kind: "quiet", filtered: strings.TrimSpace(o.query) != "" || o.filter != "",
						further: o.period == nil && o.rangeIdx < len(overviewRanges)-1}
				}
				return body{kind: "timeline"}
			}), func(now body) {
				switch now.kind {
				case "loading":
					label := "Reading repositories…"
					if now.searching {
						label = "Searching commits…"
					}
					ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Spinner().Label(tr(label))
						ui.Text(tr(label)).Style(s.TextColor(s.Palette.TextMuted))
					})
					// A filtered repository may have its commits in a page not read yet.
					read := func() {
						if o.anyLoading() {
							return
						}
						a.readOverviewPages(o, false)
						if o.anyLoading() {
							redraw()
						}
					}
					read()
					ui.Watch(uiRevision().Get, func(_, _ int) { read() })
				case "quiet":
					a.overviewEmpty(o, "quiet")
				default:
					a.overviewTimeline(o)
				}
			})
		})
	})
}

func (a *app) overviewToolbar(o *overviewState) {
	changed := func() { a.overviewSearchChanged(o) }
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12, 20, 4), s.NoShrink(true)).Children(func() {
		bar := ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Gap(8), s.Padding(3, 10),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) }), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(0.5))))
		bar.Children(func() {
			ui.Icon(searchIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
			input := ui.TextInputBase(bind(&o.query)).
				Placeholder(tr("Search message, hash or repository — by:name filters the author")).
				OnChange(handler(changed))
			recordedField(input.Element).Label(tr("Search commits")).Style(s.Height(32), s.Grow(1))
			ui.Show(live(func() bool { return o.newCommitCount() > 0 }), func() {
				flatIconButton("Mark all as read", "Mark all as read", markReviewedIcon, 15, 4, nil,
					func() { a.markOverviewRead(o) }).
					Tooltip(live(func() string { return trf("Mark the %d new commits as read", o.newCommitCount()) }))
			})
			flatToggleIconButton("Only my commits", "Only my commits (by:@me, each repository's own git identity)",
				overviewMineIcon, 15, 4, func() bool { return overviewQueryIsMine(o.query) }, func() {
					o.query = overviewToggleMine(o.query)
					changed()
				})
			flatToggleIconButton("Unpushed commits", "Only commits that are not on the remote yet (is:unpushed)",
				overviewUnpushedIcon, 15, 4, func() bool { return overviewQueryIsUnpushed(o.query) }, func() {
					o.query = overviewToggleUnpushed(o.query)
					changed()
				})
			flatIconButton("Export commits", "Save the loaded commits as a Markdown or CSV file", overviewExportIcon, 15, 4,
				func() bool { return len(o.commits) == 0 }, func() { a.exportOverview(o) })
			ui.Show(live(func() bool { return strings.TrimSpace(o.query) != "" }), func() {
				iconButton("Clear search", "Clear search", closeIcon, nil, func() {
					o.query = ""
					changed()
				})
			})
		})
		ui.Show(live(func() bool { return o.failures() > 0 }), func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(6, 10), s.Background(s.Palette.Danger.Alpha(0.1)),
				s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.35)), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).
				Children(func() {
					ui.Icon(conflictIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Danger))
					ui.Text(live(func() string {
						return trf("%d repositories could not be read — hover them in the list for the reason", o.failures())
					})).Style(smallText(1), s.Grow(1), s.SingleLine(true))
				})
		})
	})
}

func (a *app) overviewEmpty(o *overviewState, kind string) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
		switch kind {
		case "folder":
			ui.Box().Style(s.Width(56), s.Height(56), s.Radius(16), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Accent.Alpha(0.12))).Children(func() {
				ui.Icon(overviewIcon).Style(s.FontSize(28), s.TextColor(s.Palette.Accent))
			})
			ui.Text(tr("Follow your repositories in one place")).Style(s.FontSize(18), s.FontWeight(s.Bold))
			iconTextButton("Choose repositories", "Choose which repositories the Overview follows", folderIcon, true,
				a.openOverviewSetup)
		default:
			ui.Icon(historyIcon).Style(s.FontSize(30), s.TextColor(s.Palette.TextMuted))
			if strings.TrimSpace(o.query) != "" || o.filter != "" {
				ui.Text(tr("No commits match")).Style(s.FontSize(16), s.FontWeight(s.Bold))
				ui.Text(tr("Try a different search, or show all repositories.")).Style(s.TextColor(s.Palette.TextMuted))
				iconTextButton("Clear filters", "Show every repository and clear the search", closeIcon, false, func() {
					o.query, o.filter = "", ""
					o.resetTimeline()
					a.overviewSearchChanged(o)
				})
				return
			}
			ui.Text(tr("No commits in the selected period")).Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text(tr("Nothing was committed in these repositories in that time.")).Style(s.TextColor(s.Palette.TextMuted))
			if o.period == nil && o.rangeIdx < len(overviewRanges)-1 {
				iconTextButton("Look further back", "Show a longer time range", historyIcon, false, func() {
					o.rangeIdx++
					a.saveOverviewRange()
					a.reloadOverview()
				})
			}
		}
	})
}

// overviewTimeline draws the rows newest first, under a heading per day.
func (a *app) overviewTimeline(o *overviewState) {
	// item is a day's heading, or a commit under it.
	type item struct {
		key     string
		heading bool
		made    time.Time
		count   int
		row     overviewCommit
	}
	items := func() []item {
		trackUI()
		rows := o.visibleCommits()
		counts := make(map[string]int)
		for _, row := range rows {
			counts[time.Unix(row.Commit.UnixTimestamp, 0).Local().Format(time.DateOnly)]++
		}
		var out []item
		day := ""
		for _, row := range rows[:min(len(rows), o.shown)] {
			made := time.Unix(row.Commit.UnixTimestamp, 0).Local()
			if key := made.Format(time.DateOnly); key != day {
				day = key
				out = append(out, item{key: fmt.Sprintf("day:%s:%d", key, counts[key]), heading: true, made: made, count: counts[key]})
			}
			out = append(out, item{key: row.Repo + ":" + row.Commit.Hash, row: row, made: made})
		}
		return out
	}
	scroll := lazyScroll(&o.scroll)
	view := ui.ScrollView().TrackScroll(scroll).Label(tr("Recent commits")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	var content ui.Element
	view.Children(func() {
		content = ui.Column().Style(s.Width(s.Fill), s.Padding(4, 20, 24), s.Gap(4), s.NoShrink(true))
		content.Children(func() {
			ui.For(items, func(i item) string { return i.key }, func(i item) {
				if !i.heading {
					a.overviewRow(o, i.row, i.made)
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(14, 4, 6)).Children(func() {
					ui.Text(overviewDayLabel(i.made, time.Now())).Style(s.FontWeight(s.Bold), smallText(1))
					ui.Text(contributorCountLabel(i.count)).Style(smallText(2), s.TextColor(s.Palette.TextMuted))
				})
			})
			ui.Show(live(func() bool { return o.shown >= len(o.visibleCommits()) && o.anyLoading() }), func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(12)).Children(func() {
					ui.Spinner().Label(tr("Reading repositories…"))
				})
			})
		})
	})
	// Near the end, more rows are shown, then more are read. It is asked after
	// each frame, when the list has been laid out.
	ui.AfterFrame(func() {
		port, all := view.Bounds(), content.Bounds()
		if port.H <= 0 || all.Y+all.H > port.Y+port.H+96 {
			return
		}
		switch {
		case o.shown < len(o.visibleCommits()):
			o.shown += overviewPageRows
			redraw()
		case o.canLoadMore() && !o.anyLoading():
			a.readOverviewPages(o, false)
			redraw()
		}
	})
}

func (a *app) overviewRow(o *overviewState, row overviewCommit, made time.Time) {
	type shape struct {
		expanded, loading, fresh bool
		name, body, err          string
		files, shared, linked    int
		color                    s.Color
	}
	detail := func() *overviewCommitDetail {
		d := o.detail
		if d == nil || d.row.Repo != row.Repo || d.row.Commit.Hash != row.Commit.Hash {
			return nil
		}
		return d
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		ui.DynamicOn(live(func() shape {
			now := shape{color: o.repoColor(row.Repo), fresh: o.seenBefore > 0 && row.Commit.UnixTimestamp > o.seenBefore}
			for _, repo := range o.followed() {
				if repo.Path == row.Repo {
					now.name = repo.displayName()
				}
			}
			if row.MR != "" {
				now.shared = o.mrCounts[row.MR]
			}
			if row.Issue != "" {
				now.linked = len(o.issueRepos[row.Issue])
			}
			if d := detail(); d != nil {
				now.expanded, now.loading, now.body, now.err, now.files = true, d.loading, d.body, d.err, len(d.files)
			}
			return now
		}), func(now shape) {
			a.overviewCommitHeading(o, row, now.name, made, now.expanded)
			if now.expanded {
				a.overviewCommitPreview(o, detail(), made)
			}
		})
	})
}

func (a *app) overviewCommitHeading(o *overviewState, row overviewCommit, name string, made time.Time, expanded bool) {
	commit := row.Commit
	color := o.repoColor(row.Repo)
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	line := navButtonBase().Label(name + " " + commit.ShortHash + " " + commit.Subject).
		Expanded(expanded).Tooltip(commit.Subject).OnClick(handler(func() { a.toggleOverviewCommit(row) }))
	// At rest a row wears a faint wash and hairline, so on a white card the
	// rows read as a list of items rather than loose text.
	line.Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(12), s.Padding(8, 10), rounded,
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.25)), themed(func(t *ui.Theme) s.Attr {
			if expanded {
				return s.Background(t.SurfaceHover)
			}
			return s.Of(s.Background(overviewRowResting(t)), s.Hover(s.Background(t.SurfaceHover)))
		}))
	chip := func(text, tip string) {
		ui.Row().Tooltip(tip).Style(s.Padding(1, 6), rounded, s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
			ui.Text(text).Style(smallText(2), s.TextColor(s.Palette.Accent), s.SingleLine(true))
		})
	}
	line.Children(func() {
		muted := s.Of(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true), s.Background(color))
		ui.Text(made.Format("15:04")).Style(muted, s.Width(40))
		ui.Row().Style(s.Width(132), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.MaxWidth(132), s.Padding(2, 8), rounded, s.Background(color.Alpha(0.16))).Children(func() {
				ui.Text(name).Style(smallText(1), s.SingleLine(true))
			})
		})
		ui.Text(commit.ShortHash).Style(muted, s.Width(64))
		if o.seenBefore > 0 && commit.UnixTimestamp > o.seenBefore {
			ui.Row().Tooltip(tr("New since you last opened this Overview")).
				Style(s.Padding(0, 6), s.NoShrink(true), rounded, s.Background(s.Palette.Accent.Alpha(0.18))).Children(func() {
				ui.Text(tr("New")).Style(smallText(3), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent), s.SingleLine(true))
			})
		}
		ui.Text(commit.Subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		if shared := o.mrCounts[row.MR]; row.MR != "" && shared > 1 {
			chip(overviewCount(row.MR, shared), trf("Merge request %s has %d commits here", row.MR, shared))
		}
		if linked := len(o.issueRepos[row.Issue]); row.Issue != "" && linked > 1 {
			chip(trf("%d repos", linked), trf("Issue %s appears in %d repositories", row.Issue, linked))
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Box().Style(s.Width(20), s.Height(20), s.Radius(10), s.Align(s.Center), s.Justify(s.Center),
				s.Background(overviewHashColor(commit.AuthorEmail+commit.AuthorName).Alpha(0.22))).Children(func() {
				ui.Text(overviewInitial(commit.AuthorName, commit.AuthorEmail)).Style(smallText(3), s.FontWeight(s.Bold))
			})
			ui.Text(authorLabel(commit.AuthorName, commit.AuthorEmail)).Style(muted, s.MaxWidth(120))
		})
		glyph, tone := chevronRightIcon, s.Palette.TextMuted.Alpha(0.4)
		if expanded {
			glyph, tone = chevronDownIcon, s.Palette.Text
		}
		ui.Icon(glyph).Style(s.FontSize(13), s.TextColor(tone))
	})
}

func (a *app) saveOverviewRepoName(o *overviewState) {
	def := o.cur()
	if def == nil || o.rename.Path == "" {
		return
	}
	// Two repositories in one Overview must not read the same in the sidebar
	// and the timeline pills.
	want := strings.TrimSpace(o.rename.Name)
	if want == "" {
		want = repoName(o.rename.Path)
	}
	for _, repo := range def.Repos {
		if repo.Path != o.rename.Path && strings.EqualFold(repo.displayName(), want) {
			o.renameErr = trf("Another repository in this Overview is already named \"%s\".", want)
			return
		}
	}
	o.renameErr = ""
	// Copy the draft before persisting so a failed save leaves the visible name intact.
	target := *def
	target.Repos = append([]overviewRepo(nil), target.Repos...)
	for i := range target.Repos {
		if target.Repos[i].Path != o.rename.Path {
			continue
		}
		target.Repos[i].Name = recentNameForStorage(o.rename.Path, o.rename.Name)
		saved, err := saveOverviewDef(a.dataDir(), target, false)
		if err != nil {
			o.renameErr = safeError(err)
			return
		}
		o.config = saved
		o.rename = overviewRepo{}
		if o.searching() {
			a.reloadOverview()
		}
		return
	}
}

func (a *app) overviewRenameModal(o *overviewState) {
	closeModal := func() { o.rename = overviewRepo{} }
	save := func() { a.saveOverviewRepoName(o) }
	modalOverlay(func() bool { return o.rename.Path != "" }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeModal))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Rename repository"))
			panel.Style(s.Width(420), s.MaxWidth(s.Percent(94)), s.Padding(18), s.Gap(12), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) }))
			panel.OnPressOutside(handler(closeModal))
			panel.Children(func() {
				ui.Text(tr("Rename repository")).Style(s.FontSize(16), s.FontWeight(s.Bold))
				input := ui.TextInput(bind(&o.rename.Name)).Placeholder(repoName(o.rename.Path)).OnSubmit(handler(save))
				recordedField(input.Element).Label(tr("Repository name")).AutoFocus()
				ui.Show(live(func() bool { return o.renameErr != "" }), func() {
					ui.Text(live(func() string { return o.renameErr })).Style(s.TextColor(s.Palette.Danger))
				})
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(closeModal))
					navPrimaryButton(tr("Save")).OnClick(handler(save))
				})
			})
		})
	})
}

// ---- Setup dialog ----------------------------------------------------------

func (a *app) overviewSetupModal(o *overviewState) {
	setup := &o.setup
	modalOverlay(func() bool { return setup.open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("overview/setup-close", "Escape", tr("Close")), a.closeOverviewSetup)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Choose repositories"))
			panel.Style(s.Width(640), s.Height(580), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
				s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 10) }))
			panel.OnPressOutside(handler(a.closeOverviewSetup))
			panel.Children(func() { a.overviewSetupForm(o) })
		})
	})
}

func (a *app) overviewSetupForm(o *overviewState) {
	setup := &o.setup
	isNew := setup.isNew
	title, confirmLabel := tr("Edit overview"), tr("Save")
	if isNew {
		title, confirmLabel = tr("New overview"), tr("Create")
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Box().Style(s.Width(38), s.Height(38), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.12)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) })).Children(func() {
			ui.Icon(overviewIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontSize(21), s.FontWeight(s.Bold))
			ui.Text(tr("The Overview reads these for recent commits. Nothing is changed or fetched.")).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		iconButton("Close", "Close (Esc)", closeIcon, nil, a.closeOverviewSetup)
	})
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(tr("Name")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1))
		field := ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Padding(3, 12), s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) }),
			s.Hover(s.BorderColor(s.Palette.Accent.Alpha(0.5))))
		field.Children(func() {
			input := ui.TextInputBase(bind(&setup.name)).Placeholder(tr("For example: Backend services")).
				OnSubmit(handler(func() {
					if o.selectedCount() > 0 {
						a.applyOverviewSetup()
					}
				}))
			name := recordedField(input.Element).Label(tr("Overview name")).Style(s.Height(30), s.Grow(1))
			if isNew {
				name.AutoFocus()
			}
		})
	})
	ui.ScrollView().Label(tr("Repositories to follow")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		// Keep the rows clear of the floating scroll bar.
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t)+8, 0, 0) })).Children(func() {
			ui.Show(live(func() bool { return setup.resolving }), func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner()
					ui.Text(tr("Reading repositories…")).Style(s.TextColor(s.Palette.TextMuted))
				})
			}, func() {
				local, remote := a.followableRecents()
				a.overviewSetupRecents(o, local, remote)
				a.overviewSetupCustom(o)
			})
		})
	})
	ui.Show(live(func() bool { return setup.err != "" }), func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(8, 10), s.Background(s.Palette.Danger.Alpha(0.1)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.4)), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).
			Children(func() {
				ui.Icon(conflictIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Danger))
				ui.Text(live(func() string { return setup.err })).Style(s.Grow(1), smallText(1))
			})
	})
	ui.Divider()
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		iconTextButtonState("Add folder", "Add a repository that is not in the recent list", initRepoIcon,
			false, func() bool { return setup.checking || setup.resolving }, a.addOverviewFolder)
		ui.Show(live(func() bool { return setup.checking }), func() { ui.Spinner().Label(tr("Checking folder…")) })
		ui.Text(live(func() string { return trf("%d selected", o.selectedCount()) })).
			Style(s.TextColor(s.Palette.TextMuted), s.Grow(1), s.Padding(0, 0, 0, 6))
		dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel")).OnClick(handler(a.closeOverviewSetup))
		navPrimaryButton(confirmLabel).Label(confirmLabel).Tooltip(tr("Read the selected repositories")).
			Disabled(live(func() bool { return setup.resolving || o.selectedCount() == 0 })).
			OnClick(handler(a.applyOverviewSetup))
	})
}

func (a *app) overviewSetupRecents(o *overviewState, local, remote []recentRepository) {
	setup := &o.setup
	// One checkbox over the rows' own, in the same column: ticked when every
	// recent repository is followed, and a click ticks or clears them all.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(0, 10)).Children(func() {
		all := bindFunc(func() bool {
			for _, repo := range local {
				if !setup.selected[repo.Path] {
					return false
				}
			}
			return len(local) > 0
		}, func(on bool) {
			if !on {
				setup.selected = map[string]bool{}
				return
			}
			for _, repo := range local {
				setup.selected[repo.Path] = true
			}
		})
		recordedInput(ui.Checkbox(all, "")).Label(tr("Select all recent repositories")).Disabled(len(local) == 0)
		ui.Text(tr("Recent repositories")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
	})
	if len(local) == 0 {
		ui.Text(tr("No recent repositories yet. Use Add folder… to pick one.")).Style(s.TextColor(s.Palette.TextMuted))
	}
	for _, repo := range local {
		path := repo.Path
		checked := func() bool { trackUI(); return setup.selected[path] }
		name := setup.names[path]
		if name == "" {
			name = repo.displayName()
		}
		row := navButtonBase().Label(name).Tooltip(path).OnClick(handler(func() { setup.selected[path] = !setup.selected[path] }))
		row.Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(10), s.Padding(8, 10), s.NoShrink(true),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Dynamic(func() s.Attr {
				if checked() {
					return s.Background(s.Palette.Accent.Alpha(0.08))
				}
				return s.Hover(s.Background(s.Palette.SurfaceHover))
			}))
		row.Children(func() {
			value := bindFunc(func() bool { return setup.selected[path] }, func(on bool) { setup.selected[path] = on })
			recordedInput(ui.Checkbox(value, "")).Label(tr("Follow") + " " + name)
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(overviewRepoColor(path)))
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(path).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			if repo.Branch != "" {
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Icon(branchIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(repo.Branch).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.MaxWidth(120), s.SingleLine(true))
				})
			}
		})
	}
	if len(remote) > 0 {
		ui.Text(trf("%d SSH workspaces are not supported by the Overview yet", len(remote))).
			Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.Padding(4, 2))
	}
}

func (a *app) overviewSetupCustom(o *overviewState) {
	setup := &o.setup
	ui.Show(live(func() bool { return len(setup.custom) > 0 }), func() {
		ui.Text(tr("Added folders")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1), s.Padding(10, 0, 0))
		ui.For(func() []string { trackUI(); return slices.Clone(setup.custom) }, func(path string) string { return path }, func(path string) {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(8, 10), s.NoShrink(true),
				s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(overviewRepoColor(path)))
				ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(repoName(path)).Style(s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Text(path).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
				iconButton("Remove "+repoName(path), "Stop following this folder", closeIcon, nil, func() {
					setup.custom = slices.DeleteFunc(slices.Clone(setup.custom), func(other string) bool { return other == path })
				})
			})
		})
	})
}

// Icons that say what the search-bar buttons do: a person marked as "me", a
// cloud crossed out for "not on the remote", and a document with an arrow out.
var (
	overviewMineIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="6.2" cy="5" r="2.4"/><path d="M1.8 13.4c.4-2.4 2.2-3.8 4.4-3.8s4 1.4 4.4 3.8"/><path d="m10.6 6.6 1.6 1.6 2.8-3"/></svg>`))
	overviewUnpushedIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M4.4 12.4h6.6a2.6 2.6 0 0 0 .5-5.1 3.7 3.7 0 0 0-7.1-.9 2.9 2.9 0 0 0 0 6z"/><path d="M2.2 2.2l11.6 11.6"/></svg>`))
	overviewExportIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M9.2 1.8H4.4a1 1 0 0 0-1 1v10.4a1 1 0 0 0 1 1h7.2a1 1 0 0 0 1-1V5.4z"/><path d="M9.2 1.8v3.6h3.6"/><path d="M8 7.6v4.2"/><path d="m6.2 10.2 1.8 1.8 1.8-1.8"/></svg>`))
)

// overviewRowResting is the fill of a commit row that is neither hovered nor
// open: a step off the card's own color in either theme.
func overviewRowResting(theme *ui.Theme) s.Color {
	if theme.Dark {
		return theme.Background.Mix(s.RGBA(1, 1, 1, 1), 0.02)
	}
	return theme.Background.Mix(black, 0.012)
}

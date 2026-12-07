package app

import (
	"context"
	"errors"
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
	err           string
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
	scroll         ui.ScrollState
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
	o.scroll.Y = 0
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
	c := ui.Current()
	o := a.overview
	theme := c.Theme()
	// The same floating islands the repository page uses: a header bar, then
	// the content card, on the window's backdrop.
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(islandBackdrop(theme))).Children(func() {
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
}

// overviewHeader is the repository page's bar, adapted: the Overview's own name
// (a dropdown over all of them) where the repository's name and branch sit,
// and only the controls that mean something here on the right — refresh, the
// repository set, the theme and settings. Fetch, pull, push and the editor
// belong to one repository, so they are left out.
func (a *app) overviewHeader(o *overviewState) {
	c := ui.Current()
	theme := c.Theme()
	header := islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(6, 14))).Label(tr("Overview header"))
	header.Children(func() {
		a.overviewTitle(o)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if def := o.cur(); def != nil {
			ui.Text(a.overviewSubtitle(o)).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
		}
		ui.Row().Style(s.Grow(1), s.Justify(s.End), s.Align(s.Center), s.Gap(6)).Children(func() {
			if o.cur() != nil {
				a.overviewRangeControl(o)
				toolbarSeparator()
				iconButton("Refresh overview", "Read the repositories again (does not fetch)", refreshIcon,
					len(o.followed()) == 0, a.reloadOverview)
				iconButton("Edit overview", "Rename this Overview or change its repositories", folderIcon,
					false, a.openOverviewSetup)
			}
			themeSettings := a.anyHeaderActionVisible("theme", "settings")
			if themeSettings && o.cur() != nil {
				toolbarSeparator()
			}
			if a.headerActionVisible("theme") {
				a.themeButton()
			}
			if a.headerActionVisible("settings") {
				iconButton("Settings", "Settings (Ctrl+,)", settingsIcon, false, a.openSettings)
			}
		})
	})
}

// overviewTitle is the Overview's name in the bar. Switching, creating and
// deleting Overviews happen from the home page's Overview entry.
func (a *app) overviewTitle(o *overviewState) {
	name := tr("Overview")
	if def := o.cur(); def != nil {
		name = def.Name
	}
	ui.Icon(overviewIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
	ui.Text(name).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true), s.MaxWidth(280)).Tooltip(name)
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
	c := ui.Current()
	theme := c.Theme()
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Padding(12, 10), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 6, 0, 8), s.Gap(6)).Children(func() {
			ui.Text(tr("Repositories")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			flatIconButton("Choose repositories", "Choose which repositories the Overview follows",
				plusIcon, 14, 5, false, a.openOverviewSetup)
		})
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Label(tr("Followed repositories")).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				total := len(o.commits)
				filter := o.activeRepoFilter()
				a.overviewSidebarRow("", tr("All repositories"), "", s.Palette.Accent, filter == "",
					strconvCount(total), "", func() { o.filter = ""; o.resetTimeline() })
				for _, repo := range o.followed() {
					repo := repo
					state := o.repos[repo.Path]
					badge, problem, branch := "", "", ""
					if state != nil {
						branch = state.branch
						if branch == "" && state.revision != "" {
							branch = tr("Detached HEAD")
						}
						switch {
						case state.loading || o.searchTimer != nil:
							badge = "…"
						case state.err != "":
							problem = state.err
							badge = "!"
						default:
							badge = strconvCount(state.count)
							if state.more {
								badge += "+"
							}
						}
					}
					if branch != "" {
						branch += overviewSyncLabel(o.sync[repo.Path])
					}
					a.overviewSidebarRow(repo.Path, repo.displayName(), branch, o.repoColor(repo.Path),
						filter == repo.Path, badge, problem, func() {
							if o.filter == repo.Path {
								o.filter = ""
							} else {
								o.filter = repo.Path
							}
							o.resetTimeline()
						})
				}
			})
		})
	})
}

func strconvCount(n int) string {
	return strconv.Itoa(n)
}

func overviewCount(label string, n int) string {
	return label + " ×" + strconv.Itoa(n)
}

func (a *app) overviewSidebarRow(key, name, branch string, color s.Color, selected bool, badge, problem string, run func()) {
	c := ui.Current()
	theme := c.Theme()
	item := ui.Row().Key("overview-repo:"+key).Style(s.Width(s.Fill), s.Align(s.Center), s.Radius(theme.Radius))
	if key != "" {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		item.Padding(0, 6, 0, 0)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case selected:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		item.Background(s.Palette.Accent.Alpha(0.12))
	case item.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		item.Background(s.Palette.SurfaceHover)
	}
	item.Children(func() {
		tip := overviewRowTooltip(key, name, problem)
		if branch != "" {
			tip += "\n" + branch
		}
		row := navButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Start), s.Gap(8), s.Padding(7, 8), s.Radius(theme.Radius)).Label(name).Tooltip(tip).
			Disabled(a.overview.searching()).OnClick(run)
		row.Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.NoShrink(true), s.Radius(4), s.Background(color))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				text := ui.Text(name).Style(s.SingleLine(true))
				if selected {
					// TODO(mygo 1.0): .Bold is an attribute now: put s.FontWeight(s.Bold) in the element's Style, given a signal or a function of the state
					text.Bold()
				}
				if branch != "" {
					ui.Text(branch).Style(s.SingleLine(true), s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted))
				}
			})
			if badge != "" {
				tone := s.Palette.TextMuted
				if problem != "" {
					tone = s.Palette.Danger
				}
				ui.Text(badge).Style(s.FontSize(theme.FontSize-1), s.TextColor(tone))
			}
		})
	})
	if key == "" {
		return
	}
	// Rename, color and removal live in the row's context menu, so the row stays
	// a clean target for filtering the timeline.
	item.PopoverMenu(func(m *ui.Menu) {
		// TODO(mygo 1.0): this handler changes a.overview.rename, a.overview.renameErr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(tr("Rename")).Disabled(a.overview.searching()).OnClick(func() {
			a.overview.rename = overviewRepo{Path: key, Name: name}
			a.overview.renameErr = ""
		})
		// TODO(mygo 1.0): this handler changes a.overview.colorFor, a.overview.colorOpen, a.overview.colorCustom, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(tr("Change color")).OnClick(func() {
			a.overview.colorFor = key
			a.overview.colorOpen = true
			a.overview.colorCustom = s.Color{}
		})
		m.Separator()
		m.Item(tr("Remove from Overview")).Danger().Disabled(a.confirm != nil).OnClick(func() {
			a.confirmRemoveOverviewRepo(key, name)
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if o := a.overview; o != nil && o.colorFor == key {
		// TODO(mygo 1.0): ui.Popover takes a signal in 1.0, not a pointer: keep o.colorOpen in a *ui.Signal and pass it
		panel := ui.Popover(item, &o.colorOpen, func() { a.overviewColorPanel(o, key) })
		if panel.Dismissed() {
			o.colorFor = ""
		}
	}
}

// overviewColorPanel is the color picker a repository offers: the accent
// swatches, a well for any color, and the way back to the automatic one. A
// choice is saved with the Overview and shows at once.
func (a *app) overviewColorPanel(o *overviewState, path string) {
	c := ui.Current()
	theme := c.Theme()
	current := ""
	if def := o.cur(); def != nil {
		for _, repo := range def.Repos {
			if repo.Path == path {
				current = repo.Color
			}
		}
	}
	ui.Column().Style(s.Gap(10), s.Padding(12)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Repository color")).Style(s.FontWeight(s.Bold))
			ui.Spacer().Style(s.Grow(1))
			if current != "" {
				// TODO(mygo 1.0): this handler changes o.colorOpen, o.colorFor, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				navButton(tr("Use automatic color")).OnClick(func() {
					a.setOverviewRepoColor(o, path, "")
					o.colorOpen = false
					o.colorFor = ""
				})
			}
		})
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, name := range accentNames {
				color := accentChoices[name]
				chosen := current != "" && current == formatCustomAccent(color)
				swatch := navButtonBase().Style(s.Width(26), s.Height(26), s.Radius(theme.Radius+4), s.Align(s.Center), s.Justify(s.Center))
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				swatch.Label(tr(name)).Tooltip(tr(name)).Background(color)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				switch {
				case chosen:
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					swatch.Border(2, s.Palette.Text)
				case swatch.Hovered():
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					swatch.Border(2, s.Palette.Text.Alpha(0.5))
				}
				swatch.Children(func() {
					if chosen {
						// TODO(mygo 1.0): .TextColor(accentText(color)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(commitIcon).Style(s.FontSize(14), s.TextColor(accentText(color)))
					}
				})
				swatch.OnClick(func() {
					// A swatch is a finished choice: apply it and put the panel away.
					a.setOverviewRepoColor(o, path, formatCustomAccent(color))
					o.colorOpen = false
					o.colorFor = ""
				})
			}
			if o.colorCustom == (s.Color{}) {
				if chosen, ok := parseCustomAccent(current); ok {
					o.colorCustom = chosen
				} else {
					o.colorCustom = o.repoColor(path)
				}
			}
			// TODO(mygo 1.0): ui.ColorWell takes a signal in 1.0, not a pointer: keep o.colorCustom in a *ui.Signal and pass it
			well := recordedInput(ui.ColorWell(&o.colorCustom)).Label(tr("Custom color")).
				Tooltip(tr("Choose a custom color"))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if well.Changed() {
				a.setOverviewRepoColor(o, path, formatCustomAccent(
					s.RGB(o.colorCustom.R, o.colorCustom.G, o.colorCustom.B)))
			}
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
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
		if o.cur() == nil || len(o.followed()) == 0 {
			a.overviewEmpty(o, "folder")
			return
		}
		a.overviewToolbar(o)
		rows := o.visibleCommits()
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case o.searchTimer != nil || (len(rows) == 0 && (o.anyLoading() || o.canLoadMore())):
			label := "Reading repositories…"
			if o.searching() {
				label = "Searching commits…"
			}
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Spinner().Label(tr(label))
				ui.Text(tr(label)).Style(s.TextColor(s.Palette.TextMuted))
			})
			a.readOverviewPages(o, false)
		case len(rows) == 0:
			a.overviewEmpty(o, "quiet")
		default:
			a.overviewTimeline(o, rows)
		}
	})
}

func (a *app) overviewToolbar(o *overviewState) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Padding(12, 20, 4).Children(func() {
		bar := ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Gap(8), s.Padding(3, 10), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Radius(theme.Radius+2))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if bar.Hovered() {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			bar.Border(1, s.Palette.Accent.Alpha(0.5))
		}
		bar.Children(func() {
			ui.Icon(searchIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep o.query in a *ui.Signal and pass it
			recordedField(ui.TextInputBase(&o.query)).Label(tr("Search commits")).
				Placeholder(tr("Search message, hash or repository — by:name filters the author")).
				Style(s.Height(32), s.Grow(1)).OnChange(func() { a.overviewSearchChanged(o) })
			if fresh := o.newCommitCount(); fresh > 0 {
				flatIconButton("Mark all as read", trf("Mark the %d new commits as read", fresh), markReviewedIcon, 15, 4, false,
					func() { a.markOverviewRead(o) })
			}
			flatToggleIconButton("Only my commits", "Only my commits (by:@me, each repository's own git identity)",
				overviewMineIcon, 15, 4, overviewQueryIsMine(o.query), func() {
					o.query = overviewToggleMine(o.query)
					a.overviewSearchChanged(o)
				})
			flatToggleIconButton("Unpushed commits", "Only commits that are not on the remote yet (is:unpushed)",
				overviewUnpushedIcon, 15, 4, overviewQueryIsUnpushed(o.query), func() {
					o.query = overviewToggleUnpushed(o.query)
					a.overviewSearchChanged(o)
				})
			flatIconButton("Export commits", "Save the loaded commits as a Markdown or CSV file", overviewExportIcon, 15, 4,
				len(o.commits) == 0, func() { a.exportOverview(o) })
			if strings.TrimSpace(o.query) != "" {
				iconButton("Clear search", "Clear search", closeIcon, false, func() {
					o.query = ""
					a.overviewSearchChanged(o)
				})
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if failed := o.failures(); failed > 0 {
			// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(6, 10), s.Background(s.Palette.
				Danger.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(s.Palette.
				Danger.Alpha(0.35)), s.Radius(theme.Radius)).
				Children(func() {
					ui.Icon(conflictIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Danger))
					ui.Text(trf("%d repositories could not be read — hover them in the list for the reason", failed)).
						Style(s.FontSize(theme.FontSize-1), s.Grow(1), s.SingleLine(true))
				})
		}
	})
}

func (a *app) overviewEmpty(o *overviewState, kind string) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
		switch kind {
		case "folder":
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(56), s.Height(56), s.Radius(16), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.12))).Children(func() {
				ui.Icon(overviewIcon).Style(s.FontSize(28), s.TextColor(s.Palette.Accent))
			})
			ui.Text(tr("Follow your repositories in one place")).Style(s.FontSize(18), s.FontWeight(s.Bold))
			iconTextButton("Choose repositories", "Choose which repositories the Overview follows", folderIcon, true,
				a.openOverviewSetup)
		default:
			ui.Icon(historyIcon).Style(s.FontSize(30), s.TextColor(s.Palette.TextMuted))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
func (a *app) overviewTimeline(o *overviewState, rows []overviewCommit) {
	c := ui.Current()
	theme := c.Theme()
	now := time.Now()
	limit := min(len(rows), o.shown)
	names := make(map[string]string, len(o.followed()))
	for _, repo := range o.followed() {
		names[repo.Path] = repo.displayName()
	}
	counts := make(map[string]int)
	for _, row := range rows {
		counts[time.Unix(row.Commit.UnixTimestamp, 0).Format(time.DateOnly)]++
	}
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).TrackScroll(&o.scroll).Label(tr("Recent commits")).Children(func() {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Padding(4, 20, 24).Children(func() {
			var day string
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := 0; i < limit; i++ {
				row := rows[i]
				made := time.Unix(row.Commit.UnixTimestamp, 0).Local()
				key := made.Format(time.DateOnly)
				if key != day {
					day = key
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					c.Key("overview-day:" + key)
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Padding(14, 4, 6).Children(func() {
						ui.Text(overviewDayLabel(made, now)).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
						ui.Text(contributorCountLabel(counts[key])).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted))
					})
				}
				a.overviewRow(o, row, names[row.Repo], made)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if limit == len(rows) && o.anyLoading() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(12)).Children(func() {
					ui.Spinner().Label(tr("Reading repositories…"))
				})
			}
		})
	})
	if bounds := o.scroll.Bounds(); bounds.H > 0 && o.scroll.Y+96 >= o.scroll.MaxY {
		switch {
		case limit < len(rows):
			o.shown += overviewPageRows
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		case o.canLoadMore() && !o.anyLoading():
			a.readOverviewPages(o, false)
			c.Invalidate()
		}
	}
}

func (a *app) overviewRow(o *overviewState, row overviewCommit, name string, made time.Time) {
	detail := o.detail
	expanded := detail != nil && detail.row.Repo == row.Repo && detail.row.Commit.Hash == row.Commit.Hash
	ui.Column().Key("overview-commit:" + row.Repo + ":" + row.Commit.Hash).Style(s.Width(s.Fill)).Children(func() {
		a.overviewCommitHeading(o, row, name, made, expanded)
		if expanded {
			a.overviewCommitPreview(o, detail, made)
		}
	})
}

func (a *app) overviewCommitHeading(o *overviewState, row overviewCommit, name string, made time.Time, expanded bool) {
	c := ui.Current()
	theme := c.Theme()
	commit := row.Commit
	color := o.repoColor(row.Repo)
	line := navButtonBase().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(12), s.Padding(8, 10), s.Radius(theme.Radius))
	line.Label(name + " " + commit.ShortHash + " " + commit.Subject).
		Expanded(expanded).Tooltip(commit.Subject).OnClick(func() { a.toggleOverviewCommit(row) })
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := line.Hovered()
	// At rest a row wears a faint wash and hairline, so on a white card the
	// rows read as a list of items rather than loose text.
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	line.Background(overviewRowResting(theme)).Border(1, s.Palette.Border.Alpha(0.25))
	if hovered || expanded {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		line.Background(s.Palette.SurfaceHover)
	}
	line.Children(func() {
		// TODO(mygo 1.0): .Background(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(color))
		ui.Text(made.Format("15:04")).Style(s.Width(40), s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		ui.Row().Style(s.Width(132), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .Background(color.Alpha(0.16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.MaxWidth(132), s.Padding(2, 8), s.Radius(theme.Radius), s.Background(color.Alpha(0.16))).Children(func() {
				ui.Text(name).Style(s.FontSize(theme.FontSize-1), s.SingleLine(true), s.TextColor(s.Palette.Text))
			})
		})
		ui.Text(commit.ShortHash).Style(s.Width(64), s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if o.seenBefore > 0 && commit.UnixTimestamp > o.seenBefore {
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Padding(0, 6), s.NoShrink(true), s.Radius(theme.Radius), s.Background(s.Palette.Accent.Alpha(0.18))).
				Tooltip(tr("New since you last opened this Overview")).Children(func() {
				ui.Text(tr("New")).Style(s.FontSize(theme.FontSize-3), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent), s.SingleLine(true))
			})
		}
		ui.Text(commit.Subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if shared := o.mrCounts[row.MR]; row.MR != "" && shared > 1 {
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Padding(1, 6), s.Radius(theme.Radius), s.Background(s.Palette.Accent.Alpha(0.14))).
				Tooltip(trf("Merge request %s has %d commits here", row.MR, shared)).Children(func() {
				ui.Text(overviewCount(row.MR, shared)).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.Accent), s.SingleLine(true))
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if linked := len(o.issueRepos[row.Issue]); row.Issue != "" && linked > 1 {
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Padding(1, 6), s.Radius(theme.Radius), s.Background(s.Palette.Accent.Alpha(0.14))).
				Tooltip(trf("Issue %s appears in %d repositories", row.Issue, linked)).Children(func() {
				ui.Text(trf("%d repos", linked)).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.Accent), s.SingleLine(true))
			})
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): .Background(overviewHashColor(commit.AuthorEmail + commit.AuthorName).Alpha(0.22)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(20), s.Height(20), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.Background(overviewHashColor(commit.AuthorEmail+commit.AuthorName).Alpha(0.22))).Children(func() {
				ui.Text(overviewInitial(commit.AuthorName, commit.AuthorEmail)).Style(s.FontSize(theme.FontSize-3), s.FontWeight(s.Bold))
			})
			ui.Text(authorLabel(commit.AuthorName, commit.AuthorEmail)).Style(s.MaxWidth(120), s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.
				TextMuted), s.SingleLine(true))
		})
		glyph := chevronRightIcon
		if expanded {
			glyph = chevronDownIcon
		}
		icon := ui.Icon(glyph).Style(s.FontSize(13))
		if hovered || expanded {
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			icon.TextColor(s.Palette.Text)
		} else {
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			icon.TextColor(s.Palette.TextMuted.Alpha(0.4))
		}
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
	c := ui.Current()
	if o.rename.Path == "" {
		return
	}
	theme := c.Theme()
	save := func() { a.saveOverviewRepoName(o) }
	closeModal := func() { o.rename = overviewRepo{} }
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center), s.Background(s.RGBA(0, 0, 0, 0.45))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(420), s.MaxWidth(s.Percent(94)), s.Padding(18), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Rename repository"))
			panel.Children(func() {
				ui.Text(tr("Rename repository")).Style(s.FontSize(16), s.FontWeight(s.Bold))
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep o.rename.Name in a *ui.Signal and pass it
				recordedField(ui.TextInput(&o.rename.Name)).Label(tr("Repository name")).AutoFocus().
					Placeholder(repoName(o.rename.Path)).OnSubmit(save)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if o.renameErr != "" {
					ui.Text(o.renameErr).Style(s.TextColor(s.Palette.Danger))
				}
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Cancel")).OnClick(closeModal)
					navPrimaryButton(tr("Save")).OnClick(save)
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				closeModal()
			}
		})
	})
}

// ---- Setup dialog ----------------------------------------------------------

func (a *app) overviewSetupModal(o *overviewState) {
	c := ui.Current()
	if o == nil || !o.setup.open {
		return
	}
	theme := c.Theme()
	setup := &o.setup
	local, remote := a.followableRecents()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(640), s.Height(580), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+10), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 64, Spread: 0, Color: s.RGBA(0, 0, 0, 0.3)}), s.Overflow(s.Clip)).
				Role(ui.RoleDialog).Label(tr("Choose repositories")).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(38), s.Height(38), s.Radius(theme.Radius+4), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.12))).Children(func() {
							ui.Icon(overviewIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
							title := tr("Edit overview")
							if setup.isNew {
								title = tr("New overview")
							}
							ui.Text(title).Style(s.FontSize(21), s.FontWeight(s.Bold))
							ui.Text(tr("The Overview reads these for recent commits. Nothing is changed or fetched.")).
								Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						})
						iconButton("Close", "Close (Esc)", closeIcon, false, a.closeOverviewSetup)
					})
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Text(tr("Name")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						field := ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Padding(3, 12), s.Background(s.Palette.
							Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
							Border), s.Radius(theme.Radius+2))
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if field.Hovered() {
							// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
							field.Border(1, s.Palette.Accent.Alpha(0.5))
						}
						field.Children(func() {
							// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep setup.name in a *ui.Signal and pass it
							name := recordedField(ui.TextInputBase(&setup.name)).Label(tr("Overview name")).
								Placeholder(tr("For example: Backend services")).Style(s.Height(30), s.Grow(1))
							if setup.isNew {
								name.AutoFocus()
							}
							// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
							if name.Submitted() && o.selectedCount() > 0 {
								a.applyOverviewSetup()
							}
						})
					})
					ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Label(tr("Repositories to follow")).Children(func() {
						// Keep the rows clear of the floating scroll bar.
						ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(0, scrollbarGutter(theme)+8, 0, 0)).Children(func() {
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if setup.resolving {
								ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
									ui.Spinner()
									ui.Text(tr("Reading repositories…")).Style(s.TextColor(s.Palette.TextMuted))
								})
								return
							}
							a.overviewSetupRecents(o, local, remote)
							a.overviewSetupCustom(o)
						})
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if setup.err != "" {
						// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(8, 10), s.Background(s.Palette.
							Danger.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(s.Palette.
							Danger.Alpha(0.4)), s.Radius(theme.Radius)).
							Children(func() {
								ui.Icon(conflictIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Danger))
								ui.Text(setup.err).Style(s.Grow(1), s.FontSize(theme.FontSize-1))
							})
					}
					ui.Divider()
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						iconTextButtonState("Add folder", "Add a repository that is not in the recent list", initRepoIcon,
							false, setup.checking || setup.resolving, a.addOverviewFolder)
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if setup.checking {
							ui.Spinner().Label(tr("Checking folder…"))
						}
						ui.Text(trf("%d selected", o.selectedCount())).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1), s.Padding(0, 0, 0, 6))
						dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel")).OnClick(func() {
							a.closeOverviewSetup()
						})
						confirmLabel := tr("Save")
						if setup.isNew {
							confirmLabel = tr("Create")
						}
						confirm := navPrimaryButton(confirmLabel).Label(confirmLabel).
							Tooltip(tr("Read the selected repositories")).Disabled(setup.resolving || o.selectedCount() == 0)
						confirm.OnClick(func() {
							a.applyOverviewSetup()
						})
					})
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || a.onOverlayShortcut(back, 0, ui.KeyEscape,
				shortcut("overview/setup-close", "Escape", tr("Close")), nil) {
				a.closeOverviewSetup()
			}
		})
	})
}

func (a *app) overviewSetupRecents(o *overviewState, local, remote []recentRepository) {
	c := ui.Current()
	theme := c.Theme()
	setup := &o.setup
	// One checkbox over the rows' own, in the same column: ticked when every
	// recent repository is followed, and a click ticks or clears them all.
	selected := 0
	for _, repo := range local {
		if setup.selected[repo.Path] {
			selected++
		}
	}
	all := len(local) > 0 && selected == len(local)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(0, 10)).Children(func() {
		value := all
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep value in a *ui.Signal and pass it
		recordedInput(ui.Checkbox(&value, "")).Label(tr("Select all recent repositories")).Disabled(len(local) == 0)
		ui.Text(tr("Recent repositories")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1))
		if value != all {
			if value {
				for _, repo := range local {
					setup.selected[repo.Path] = true
				}
			} else {
				setup.selected = map[string]bool{}
			}
		}
	})
	if len(local) == 0 {
		ui.Text(tr("No recent repositories yet. Use Add folder… to pick one.")).Style(s.TextColor(s.Palette.TextMuted))
	}
	for _, repo := range local {
		repo := repo
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("overview-setup:" + repo.Path)
		checked := setup.selected[repo.Path]
		name := setup.names[repo.Path]
		if name == "" {
			name = repo.displayName()
		}
		row := navButtonBase().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(10), s.Padding(8, 10), s.Radius(theme.Radius))
		row.Label(name).Tooltip(repo.Path)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case checked:
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Background(s.Palette.Accent.Alpha(0.08))
		case row.Hovered():
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Background(s.Palette.SurfaceHover)
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		clicked := row.Clicked()
		row.Children(func() {
			value := checked
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep value in a *ui.Signal and pass it
			recordedInput(ui.Checkbox(&value, "")).Label(tr("Follow") + " " + name)
			// TODO(mygo 1.0): .Background(overviewRepoColor(repo.Path)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(overviewRepoColor(repo.Path)))
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(repo.Path).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			if repo.Branch != "" {
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Icon(branchIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(repo.Branch).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted), s.MaxWidth(120), s.SingleLine(true))
				})
			}
			if value != checked {
				setup.selected[repo.Path] = value
			}
		})
		if clicked {
			setup.selected[repo.Path] = !checked
		}
	}
	if len(remote) > 0 {
		ui.Text(trf("%d SSH workspaces are not supported by the Overview yet", len(remote))).
			Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted), s.Padding(4, 2))
	}
}

func (a *app) overviewSetupCustom(o *overviewState) {
	c := ui.Current()
	theme := c.Theme()
	setup := &o.setup
	if len(setup.custom) == 0 {
		return
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Text(tr("Added folders")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1)).
		Padding(10, 0, 0)
	remove := ""
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, path := range setup.custom {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("overview-custom:" + path)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(8, 10), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Radius(theme.Radius)).Children(func() {
			// TODO(mygo 1.0): .Background(overviewRepoColor(path)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(overviewRepoColor(path)))
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(repoName(path)).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(path).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			iconButton("Remove "+repoName(path), "Stop following this folder", closeIcon, false,
				func() { remove = path })
		})
	}
	if remove != "" {
		kept := setup.custom[:0:0]
		for _, path := range setup.custom {
			if path != remove {
				kept = append(kept, path)
			}
		}
		setup.custom = kept
	}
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

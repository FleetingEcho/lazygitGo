package app

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

type changeRequestsUIState struct {
	provider      forge.Provider
	newURL        string
	issuesURL     string
	page          int
	more          bool
	loadingMore   bool
	moreErr       string
	items         []forge.ChangeRequest
	selected      int
	list          listState
	loading       bool
	loaded        bool
	err           string
	errorTitle    string
	token         uint64
	workContext   context.Context
	cancelWork    context.CancelFunc
	detail        *forge.Detail
	detailFor     string
	detailLoading bool
	detailErr     string
	detailToken   uint64
	commentDraft  string
	replyDraft    string
	replyFor      string
	expandedFile  string
	mutationBusy  bool
	mutationErr   string
	mutationToken uint64
	lineTarget    *forge.LineTarget
	lineDraft     string
	// readOnly is set when the token is known not to allow changes; every
	// control that would write is then hidden.
	readOnly bool
	// filter picks the list tab: 0 Open, 1 Merged, 2 Closed, 3 All.
	filter int
	// search is the box above the list; filters is what the Filter dialog applied.
	search      string
	filters     changeRequestFilterValues
	filterOpen  bool
	filterDraft changeRequestFilterValues
	filterErr   string
	// searchApplied is the text the shown list was fetched with.
	searchApplied string
	// afterAt and beforeAt back the date pickers; zero means not set.
	afterAt, beforeAt time.Time
	facets            forge.Facets
	facetsLoaded      bool
	facetsLoading     bool
	facetsToken       uint64
	tab               int
	rawMarkdown       bool
	showDisplay       bool
	md                markdown.Options
	// diffState draws the chosen file with the same viewer History uses.
	diffState *editor.DiffState
	diffKey   string
	diffErr   string
	// diffCache keeps the viewers of the files looked at just before, newest
	// first, so going back to one neither parses its patch again nor loses
	// its scroll position.
	diffCache []requestDiffEntry
	// activity is the timeline, sorted once for the detail it was built from.
	activity       requestActivityCache
	filesWidth     float32
	filesCollapsed bool
	diffMax        bool
	fileQuery      string
	fileSearch     ui.Element
	drawerSearch   ui.Element
	// fileList and drawerFileList scroll the changed files of the tab and of
	// the maximized drawer, which can both be built in one frame.
	fileList       listState
	drawerFileList listState
	drawerWidth    float32
	// threadFlip holds threads whose folded state differs from the default.
	threadFlip map[string]bool
	// fileSearchOpen shows the changed files' search field.
	fileSearchOpen bool
	// waitingDetails marks a load postponed until the repository's remotes are known.
	waitingDetails bool
	// cache keeps recent answers; it outlives a reset, as its keys name the
	// repository. shownKey is the cache key of the list on screen.
	cache    changeRequestCache
	shownKey string
	// historyOpen shows the dialog of recent searches.
	historyOpen bool
	// counts are the matches per state tab for the search countsKey names.
	counts    map[forge.StateFilter]int
	countsKey string
}

// requestDiffCacheSize bounds how many earlier files keep their viewer.
const requestDiffCacheSize = 6

type requestDiffEntry struct {
	key   string
	state *editor.DiffState
	err   string
}

// requestActivityCache holds the Activity entries in display order. It is valid
// while the loaded detail, and whether system events show, stay the same.
type requestActivityCache struct {
	valid   bool
	token   uint64
	system  bool
	entries []forge.Discussion
}

type forgeCommandSession interface {
	PullRequestTool(context.Context) (string, error)
	RunHostingCommand(context.Context, string, []string) (string, error)
}

func (a *app) resetChangeRequests() {
	if a.changeRequests.cancelWork != nil {
		a.changeRequests.cancelWork()
		a.changeRequests.workContext, a.changeRequests.cancelWork = nil, nil
	}
	a.changeRequests.waitingDetails = false
	a.changeRequests.shownKey = ""
	a.changeRequests.counts, a.changeRequests.countsKey = nil, ""
	a.changeRequests.provider = ""
	a.changeRequests.newURL, a.changeRequests.issuesURL = "", ""
	a.changeRequests.page, a.changeRequests.more = 0, false
	a.changeRequests.loadingMore, a.changeRequests.moreErr = false, ""
	a.changeRequests.token++
	a.changeRequests.items = nil
	a.changeRequests.selected = -1
	a.changeRequests.loading = false
	a.changeRequests.loaded = false
	a.changeRequests.err, a.changeRequests.errorTitle = "", ""
	a.changeRequests.commentDraft = ""
	a.changeRequests.replyDraft = ""
	a.changeRequests.replyFor = ""
	a.changeRequests.threadFlip = nil
	a.changeRequests.fileSearchOpen = false
	a.changeRequests.fileQuery = ""
	a.changeRequests.expandedFile = ""
	a.changeRequests.mutationBusy = false
	a.changeRequests.mutationErr = ""
	a.changeRequests.mutationToken++
	a.changeRequests.lineTarget = nil
	a.changeRequests.lineDraft = ""
	a.changeRequests.readOnly = false
	a.changeRequests.search, a.changeRequests.searchApplied = "", ""
	a.changeRequests.filters = changeRequestFilterValues{}
	a.changeRequests.filterOpen = false
	a.changeRequests.historyOpen = false
	a.changeRequests.facets = forge.Facets{}
	a.changeRequests.facetsLoaded = false
	a.changeRequests.facetsLoading = false
	a.changeRequests.facetsToken++
	a.changeRequests.diffState, a.changeRequests.diffKey, a.changeRequests.diffErr = nil, "", ""
	a.changeRequests.diffCache = nil
	a.changeRequests.diffMax = false
	a.changeRequests.activity = requestActivityCache{}
	a.resetChangeRequestDetail()
}

func (a *app) changeRequestWorkContext() context.Context {
	state := &a.changeRequests
	if state.workContext == nil {
		state.workContext, state.cancelWork = context.WithCancel(a.repositoryWork.Context())
	}
	return state.workContext
}

func (a *app) resetChangeRequestDetail() {
	a.changeRequests.detailToken++
	a.changeRequests.detail = nil
	a.changeRequests.detailFor = ""
	a.changeRequests.detailLoading = false
	a.changeRequests.detailErr = ""
}

// newChangeRequestURL is the page that starts a request, worked out from the
// address of a listed one: GitLab's .../-/merge_requests/N, GitHub's
// .../pull/N and Gitea's .../pulls/N each sit beside theirs.
func newChangeRequestURL(items []forge.ChangeRequest) string {
	return projectPageURL(items, "/-/merge_requests/new", "/compare")
}

// issuesURL is the project's issue list, worked out the same way.
func issuesURL(items []forge.ChangeRequest) string {
	return projectPageURL(items, "/-/issues", "/issues")
}

// projectPageURL appends a page to the project address found in a listed
// request's link: gitlab for a GitLab project, github for a GitHub one. Gitea
// and Forgejo keep GitHub's page names under .../pulls/N.
func projectPageURL(items []forge.ChangeRequest, gitlab, github string) string {
	for _, item := range items {
		if i := strings.Index(item.URL, "/merge_requests/"); i > 0 {
			return strings.TrimSuffix(item.URL[:i], "/-") + gitlab
		}
		if i := strings.Index(item.URL, "/pull/"); i > 0 {
			return item.URL[:i] + github
		}
		if i := strings.Index(item.URL, "/pulls/"); i > 0 && item.Provider == forge.Gitea {
			return item.URL[:i] + github
		}
	}
	return ""
}

// requestReadOnly: the first phase only reads. Nothing here changes the
// remote, whatever the token allows.
func (a *app) requestReadOnly() bool { return true }

// requestNumberPill is the #number badge of a list row; it opens the request's
// page in the browser.
func (a *app) requestNumberPill(item forge.ChangeRequest, color s.Color) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// changeRequestPage is how many requests one read of the list returns.
const changeRequestPage = 50

// loadMoreChangeRequests reads the page after the listed requests, as the list
// is scrolled to its end.
func (a *app) loadMoreChangeRequests() {
	cr := &a.changeRequests
	if a.session == nil || cr.loading || cr.loadingMore || !cr.more || cr.moreErr != "" {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	query := a.changeRequestQuery()
	query.Page = cr.page + 1
	token, generation := cr.token, a.generation
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	cr.loadingMore = true
	go func() {
		defer a.recoverBackground()
		items, err := client.Search(ctx, query, changeRequestPage)
		a.updateChanged(func() bool {
			if token != a.changeRequests.token || generation != a.generation {
				return false
			}
			cr := &a.changeRequests
			cr.loadingMore = false
			if err != nil {
				cr.moreErr = changeRequestErrorMessage(err)
				return true
			}
			seen := make(map[string]bool, len(cr.items))
			for _, item := range cr.items {
				seen[changeRequestKey(item)] = true
			}
			for _, item := range items {
				if !seen[changeRequestKey(item)] {
					cr.items = append(cr.items, item)
				}
			}
			cr.page = query.Page
			cr.more = len(items) >= changeRequestPage
			if listing, ok := cr.cache.lists[cr.shownKey]; ok {
				a.storeChangeRequestListing(listing.at)
				a.countListedChangeRequests(query)
			}
			return true
		})
	}()
}

func (a *app) failChangeRequests(err error) {
	a.changeRequests.err = changeRequestErrorMessage(err)
	detail := strings.ToLower(err.Error())
	switch {
	case strings.Contains(detail, "not logged in"), strings.Contains(detail, "not authenticated"),
		strings.Contains(detail, "authentication failed"), strings.Contains(detail, "http 401"),
		strings.Contains(detail, "please run: gh auth login"),
		errors.Is(err, repository.ErrPullRequestSetup) && strings.Contains(detail, "add a bitbucket access token"),
		errors.Is(err, repository.ErrPullRequestSetup) && strings.Contains(detail, "add a gitea access token"):
		a.changeRequests.errorTitle = "Sign in to view pull requests"
	case errors.Is(err, repository.ErrPullRequestSetup):
		a.changeRequests.errorTitle = "Git hosting setup required"
	default:
		a.changeRequests.errorTitle = "Unable to load pull requests"
	}
	a.notifyError(err)
}

// refreshChangeRequests reads the list from the provider again, whatever is
// cached.
func (a *app) refreshChangeRequests() {
	if a.session != nil && !a.changeRequests.loading {
		a.forgetChangeRequests()
	}
	a.loadChangeRequests()
}

func (a *app) loadChangeRequests() {
	if a.session == nil {
		return
	}
	if a.hostingNotApplied() {
		// Drop the list and anything read under the old configuration, and
		// load nothing until one is applied again.
		a.resetChangeRequests()
		a.changeRequests.loaded = true
		a.changeRequests.err = tr(hostingNotAppliedMessage)
		a.notifyHostingNotApplied()
		return
	}
	if a.changeRequests.loading {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.changeRequests.loaded = true
		a.failChangeRequests(errors.New("This repository session cannot access hosting requests."))
		return
	}
	if a.repositoryDetailsLoading {
		// The remotes arrive with the details; matching the host before then fails.
		a.changeRequests.waitingDetails = true
		a.changeRequests.loading = true
		a.changeRequests.err = ""
		return
	}
	a.applyHostingHints(a.session)
	a.changeRequests.token++
	token := a.changeRequests.token
	generation := a.generation
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	query := a.changeRequestQuery()
	key := a.changeRequestListKey(query)
	a.changeRequests.loading = true
	a.changeRequests.err = ""
	a.resetChangeRequestDetail()
	go func() {
		defer a.recoverBackground()
		items, err := client.Search(ctx, query, changeRequestPage)
		if ctx.Err() != nil {
			return
		}
		provider := forge.Provider("")
		if len(items) > 0 {
			provider = items[0].Provider
		} else if tool, toolErr := runner.PullRequestTool(ctx); toolErr == nil {
			switch tool {
			case "gh":
				provider = forge.GitHub
			case "glab":
				provider = forge.GitLab
			case repository.BitbucketCloudTool, repository.BitbucketServerTool:
				provider = forge.Bitbucket
			case repository.GiteaTool:
				provider = forge.Gitea
			}
		}
		caps, capsErr := client.Capabilities(ctx)
		a.updateChanged(func() bool {
			if token != a.changeRequests.token || generation != a.generation {
				return false
			}
			a.changeRequests.readOnly = capsErr == nil && !caps.CanWrite
			if provider != "" {
				a.changeRequests.provider = provider
			}
			a.changeRequests.loading = false
			a.changeRequests.loaded = true
			if err != nil {
				a.failChangeRequests(err)
				return true
			}
			a.changeRequests.items = items
			a.changeRequests.page = 1
			a.changeRequests.more = len(items) >= changeRequestPage
			a.changeRequests.loadingMore, a.changeRequests.moreErr = false, ""
			if address := newChangeRequestURL(items); address != "" {
				a.changeRequests.newURL = address
			}
			if address := issuesURL(items); address != "" {
				a.changeRequests.issuesURL = address
			}
			a.changeRequests.shownKey = key
			a.storeChangeRequestListing(time.Now())
			a.loadChangeRequestCounts(query)
			if len(items) == 0 {
				a.changeRequests.selected = -1
			} else if a.changeRequests.selected < 0 || a.changeRequests.selected >= len(items) {
				a.changeRequests.list.Choose(0)
			}
			if a.changeRequests.selected >= 0 && a.changeRequests.selected < len(items) {
				a.loadChangeRequestDetail(items[a.changeRequests.selected], false)
			}
			return true
		})
	}()
}

// changeRequestFilterValues are the advanced filters, as typed.
type changeRequestFilterValues struct {
	Author, Assignee, Reviewer, Source, Target, Label, After, Before string
	Draft                                                            int
	OrderBy                                                          forge.SortField
	Sort                                                             forge.SortDirection
}

func (v changeRequestFilterValues) active() int {
	count := 0
	for _, text := range []string{v.Author, v.Assignee, v.Reviewer, v.Source, v.Target, v.Label, v.After, v.Before} {
		if strings.TrimSpace(text) != "" {
			count++
		}
	}
	if v.Draft != 0 {
		count++
	}
	return count
}

func (a *app) changeRequestQuery() forge.Query {
	v := a.changeRequests.filters
	orderBy := v.OrderBy
	if orderBy == "" {
		orderBy = forge.SortUpdated
	}
	direction := v.Sort
	if direction == "" {
		direction = forge.SortDescending
	}
	a.changeRequests.searchApplied = strings.TrimSpace(a.changeRequests.search)
	searchText, typed := parseChangeRequestSearch(a.changeRequests.search)
	pick := func(dialog, written string) string {
		if dialog = strings.TrimSpace(dialog); dialog != "" {
			return dialog
		}
		return written
	}
	draft := v.Draft
	if draft == 0 {
		draft = typed.Draft
	}
	return forge.Query{
		State: changeRequestFilters[a.changeRequests.filter].filter, Text: searchText,
		Author: pick(v.Author, typed.Author), Assignee: pick(v.Assignee, typed.Assignee), Reviewer: pick(v.Reviewer, typed.Reviewer),
		SourceBranch: pick(v.Source, typed.Source), TargetBranch: pick(v.Target, typed.Target), Label: pick(v.Label, typed.Label),
		UpdatedAfter: pick(v.After, typed.After), UpdatedBefore: pick(v.Before, typed.Before), Draft: forge.DraftFilter(draft),
		OrderBy: orderBy, Sort: direction,
	}
}

var changeRequestFilters = []struct {
	filter forge.StateFilter
	label  string
}{
	{forge.FilterOpen, "Open"}, {forge.FilterMerged, "Merged"}, {forge.FilterClosed, "Closed"}, {forge.FilterAll, "All"},
}

// chooseChangeRequestFilter switches the list tab and asks the provider for it.
func (a *app) chooseChangeRequestFilter() {
	a.rememberChangeRequestSelection()
	a.changeRequests.loading = false // drops the answer still on its way for the old tab
	a.changeRequests.items = nil
	a.changeRequests.selected = -1
	a.changeRequests.page, a.changeRequests.more = 0, false
	a.changeRequests.loadingMore, a.changeRequests.moreErr = false, ""
	a.changeRequests.loaded = false
	a.changeRequests.err = ""
	// The next list starts from its top, not where the last one was scrolled.
	a.changeRequests.list.ScrollTo(0, s.Start)
	a.resetChangeRequestDetail()
	a.showChangeRequests()
}

// changeRequestErrorMessage turns "cannot tell the provider" into what to do
// about it; any other failure keeps its own (redacted) text.
func changeRequestErrorMessage(err error) string {
	if strings.Contains(err.Error(), "pull request actions support") {
		return tr("This repository's git remote uses a host the app cannot match to GitHub or GitLab. Open “Connect host”, enter your server address, and put this remote's host name in “Git remote host”.")
	}
	return safeError(err)
}

func changeRequestKey(item forge.ChangeRequest) string {
	return fmt.Sprintf("%s:%d", item.Provider, item.Number)
}

func (a *app) loadSelectedChangeRequestDetail(force bool) {
	if item, ok := a.selectedChangeRequest(); ok {
		a.loadChangeRequestDetail(item, force)
	}
}

func (a *app) loadChangeRequestDetail(item forge.ChangeRequest, force bool) {
	if a.session == nil {
		return
	}
	key := changeRequestKey(item)
	if !force && a.changeRequests.detailFor == key && (a.changeRequests.detailLoading || a.changeRequests.detail != nil) {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.changeRequests.detailErr = "This repository session cannot access hosting request details."
		return
	}
	a.changeRequests.detailToken++
	token := a.changeRequests.detailToken
	generation := a.generation
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	cacheKey := a.changeRequestCacheScope() + key
	a.changeRequests.detailFor = key
	a.changeRequests.detailErr = ""
	if entry, ok := a.changeRequests.cache.details[cacheKey]; ok && !force && cacheFresh(entry.at) && entry.updated.Equal(item.UpdatedAt) {
		cached := entry.detail
		a.changeRequests.detail = &cached
		a.changeRequests.detailLoading = false
		return
	}
	a.changeRequests.detail = nil
	a.changeRequests.detailLoading = true
	a.changeRequests.detailErr = ""
	go func() {
		defer a.recoverBackground()
		detail, err := client.Get(ctx, item)
		a.updateChanged(func() bool {
			if token != a.changeRequests.detailToken || generation != a.generation || a.changeRequests.detailFor != key {
				return false
			}
			a.changeRequests.detailLoading = false
			if err != nil {
				a.changeRequests.detailErr = safeError(err)
				return true
			}
			a.changeRequests.detail = &detail
			putBounded(&a.changeRequests.cache.details, cacheKey,
				changeRequestDetailEntry{detail: detail, updated: item.UpdatedAt, at: time.Now()},
				func(e changeRequestDetailEntry) time.Time { return e.at })
			return true
		})
	}()
}

func (a *app) beginChangeRequestMutation(mutation forge.Mutation) {
	item, ok := a.selectedChangeRequest()
	if !ok || a.session == nil || a.changeRequests.mutationBusy {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.changeRequests.mutationErr = "This repository session cannot update hosting requests."
		return
	}
	a.changeRequests.mutationToken++
	token := a.changeRequests.mutationToken
	generation := a.generation
	key := changeRequestKey(item)
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	a.changeRequests.mutationBusy = true
	a.changeRequests.mutationErr = ""
	go func() {
		defer a.recoverBackground()
		err := client.Mutate(ctx, item, mutation)
		a.updateChanged(func() bool {
			if token != a.changeRequests.mutationToken || generation != a.generation {
				return false
			}
			a.changeRequests.mutationBusy = false
			selected, selectedOK := a.selectedChangeRequest()
			if !selectedOK || changeRequestKey(selected) != key {
				return true
			}
			if err != nil {
				a.changeRequests.mutationErr = safeError(err)
				return true
			}
			switch mutation.Kind {
			case forge.MutationComment:
				a.changeRequests.commentDraft = ""
			case forge.MutationReply:
				a.changeRequests.replyDraft = ""
				a.changeRequests.replyFor = ""
			case forge.MutationLineComment:
				a.changeRequests.lineTarget = nil
				a.changeRequests.lineDraft = ""
			}
			a.loadChangeRequestDetail(item, true)
			return true
		})
	}()
}

func (a *app) selectedChangeRequest() (forge.ChangeRequest, bool) {
	row := a.changeRequests.selected
	if row < 0 || row >= len(a.changeRequests.items) {
		return forge.ChangeRequest{}, false
	}
	return a.changeRequests.items[row], true
}

func changeRequestProviderName(provider forge.Provider) string {
	switch provider {
	case forge.GitLab:
		return "GitLab"
	case forge.Bitbucket:
		return "Bitbucket"
	case forge.Gitea:
		return "Gitea"
	}
	return "GitHub"
}

func changeRequestKind(provider forge.Provider) string {
	if provider == forge.GitLab {
		return "MR"
	}
	return "PR"
}

const requestPartChecks = "checks"

const (
	requestPartDescription = "description"
	requestPartDiscussions = "discussions"
	requestPartActivity    = "activity"
	requestPartCommits     = "commits"
	requestPartChanges     = "changes"
	requestPartSidebar     = "sidebar"
)

var requestParts = []struct{ id, label string }{
	{requestPartDescription, "Description"},
	{requestPartDiscussions, "Discussions"},
	{requestPartActivity, "System activity"},
	{requestPartCommits, "Commits"},
	{requestPartChanges, "Changed files"},
	{requestPartSidebar, "People and labels"},
}

func (a *app) requestPartVisible(id string) bool {
	return !slices.Contains(a.settings.HiddenRequestParts, id)
}

func (a *app) setRequestPartVisible(id string, visible bool) {
	hidden := slices.DeleteFunc(slices.Clone(a.settings.HiddenRequestParts), func(part string) bool { return part == id })
	if !visible {
		hidden = append(hidden, id)
	}
	a.settings.HiddenRequestParts = hidden
	a.saveSettings()
}

// openRequestLink opens a link written in a request's Markdown. Relative links
// (uploads, "/group/project/-/issues/3") resolve against the request's server.
func (a *app) requestHostingAccount() (hostingAccount, bool) {
	if account, bound := a.boundHostingAccount(); bound {
		return account, true
	}
	item, ok := a.selectedChangeRequest()
	if !ok {
		return hostingAccount{}, false
	}
	host := hostingHostname(item.URL)
	var matched *hostingAccount
	for index := range a.settings.HostingAccounts {
		account := &a.settings.HostingAccounts[index]
		if hostingHostname(account.URL) == host || slices.Contains(account.Aliases, host) {
			if matched != nil {
				return hostingAccount{}, false
			}
			matched = account
		}
	}
	if matched != nil {
		return *matched, true
	}
	return hostingAccount{}, false
}

// requestIssueLink is the description-link template configured separately
// from the toolbar's project issue-list page.
func (a *app) requestIssueLink() string {
	if account, ok := a.requestHostingAccount(); ok {
		return account.IssueLink
	}
	return ""
}

func (a *app) requestIssuesURL() string {
	if account, ok := a.requestHostingAccount(); ok && account.IssuesURL != "" {
		return account.IssuesURL
	}
	return a.changeRequests.issuesURL
}

// changeRequestToolbarURLs falls back to the repository address when the list
// has no request URLs, such as a project with no open requests.
func (a *app) changeRequestToolbarURLs() (create, issues string) {
	if a.hostingNotApplied() {
		return "", ""
	}
	create, issues = a.changeRequests.newURL, a.requestIssuesURL()
	if create != "" && issues != "" {
		return create, issues
	}
	provider, project := a.changeRequestRemoteProject()
	if create == "" {
		create = defaultNewChangeRequestURL(provider, project)
	}
	if issues == "" && project != "" {
		issues = defaultHostingIssuesURL(provider, project)
	}
	return create, issues
}

// defaultNewChangeRequestURL is the page that starts a request in a project
// whose list gave no request address to work from.
func defaultNewChangeRequestURL(provider, project string) string {
	if project == "" {
		return ""
	}
	switch provider {
	case hostingProviderGitHub, hostingProviderGitea:
		return project + "/compare"
	case hostingProviderGitLab:
		return project + "/-/merge_requests/new"
	}
	return ""
}

func (a *app) changeRequestRemoteProject() (provider, project string) {
	account, bound := a.boundHostingAccount()
	if bound && account.Project != "" {
		projectURL, err := url.JoinPath(account.URL, account.Project)
		if err == nil {
			if web, ok := normalizeRemoteWebURL(projectURL); ok {
				return account.Provider, web
			}
		}
	}

	upstream := ""
	for _, branch := range a.snapshot.Branches {
		if branch.Name == a.snapshot.Branch {
			upstream = branch.UpstreamRemote
			break
		}
	}
	for _, remote := range a.snapshot.Remotes {
		web := a.remoteWebAddress(remote)
		parsed, err := url.Parse(web)
		if err != nil || !strings.Contains(strings.Trim(parsed.Path, "/"), "/") {
			continue
		}
		parsed.Path = remoteWebRepositoryPath(parsed.Path)
		parsed.RawPath, parsed.RawQuery, parsed.Fragment = "", "", ""
		parsed.ForceQuery = false
		remoteProject := parsed.String()
		var remoteProvider string
		if bound {
			host := strings.ToLower(parsed.Hostname())
			if host != hostingHostname(account.URL) && !slices.Contains(account.Aliases, host) {
				continue
			}
			remoteProject, err = url.JoinPath(account.URL, parsed.EscapedPath())
			if err != nil {
				continue
			}
			remoteProvider = account.Provider
		} else {
			switch strings.ToLower(parsed.Hostname()) {
			case "github.com":
				remoteProvider = hostingProviderGitHub
			case "gitlab.com":
				remoteProvider = hostingProviderGitLab
			case "bitbucket.org":
				remoteProvider = hostingProviderBitbucket
			case "codeberg.org":
				remoteProvider = hostingProviderGitea
			default:
				continue
			}
		}
		if remote.Name == upstream {
			return remoteProvider, remoteProject
		}
		if project == "" || remote.Name == "origin" {
			provider, project = remoteProvider, remoteProject
		}
	}
	return provider, project
}

func (a *app) changeRequestProjectLabel() string {
	project := ""
	for _, item := range a.changeRequests.items {
		project, _ = bitbucketRequestBase(item.URL)
		if project == "" && item.Provider == forge.Gitea {
			project, _ = giteaRequestBase(item.URL)
		}
		if project == "" {
			project, _ = requestWebBase(item.URL)
		}
		if project != "" {
			break
		}
	}
	if project == "" {
		_, project = a.changeRequestRemoteProject()
	}
	web, ok := normalizeRemoteWebURL(project)
	if !ok {
		return ""
	}
	parsed, err := url.Parse(web)
	if err != nil {
		return ""
	}
	return parsed.Host + strings.TrimRight(parsed.Path, "/")
}

var issueNumberPattern = regexp.MustCompile(`(^|[^\w&/#\[(])#(\d{3,})\b`)

// issueAddress is the address of issue id under template, and whether it is one
// to open.
func issueAddress(template, id string) (string, bool) {
	address := template + id
	if strings.Contains(template, "{id}") {
		address = strings.ReplaceAll(template, "{id}", id)
	}
	address = strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(address)
	return address, ui.SafeToOpen(address)
}

// titleIssuePattern is issueNumberPattern for a title, which is plain text:
// "(#1234)" and "[#1234]" name an issue there, with no Markdown link to spare.
var titleIssuePattern = regexp.MustCompile(`(^|[^\w&/#])(#(\d{3,}))\b`)

// requestTitle shows a request's title with each #1234 in it a link, as in its
// description. Without the account's template, or a number, it is plain text.
func (a *app) requestTitle(title string) ui.Element {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
	return *new(ui.Element)
}

// linkIssueNumbers turns each bare #1234 outside code into a Markdown link
// built from template. Without a template the text is left alone.
func linkIssueNumbers(text, template string) string {
	if template == "" || !strings.Contains(text, "#") {
		return text
	}
	lines := strings.Split(text, "\n")
	fenced := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") || strings.HasPrefix(strings.TrimSpace(line), "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		parts := strings.Split(line, "`")
		for j := 0; j < len(parts); j += 2 { // odd parts are inline code
			parts[j] = issueNumberPattern.ReplaceAllStringFunc(parts[j], func(match string) string {
				sub := issueNumberPattern.FindStringSubmatch(match)
				address, ok := issueAddress(template, sub[2])
				if !ok {
					return match
				}
				return sub[1] + "[#" + sub[2] + "](" + address + ")"
			})
		}
		lines[i] = strings.Join(parts, "`")
	}
	return strings.Join(lines, "\n")
}

func (a *app) openRequestLink(link string) {
	if a.openExternalURL == nil || strings.HasPrefix(link, "#") {
		return
	}
	target, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return
	}
	if item, ok := a.selectedChangeRequest(); ok && !target.IsAbs() {
		if base, err := url.Parse(item.URL); err == nil {
			target = base.ResolveReference(target)
		}
	}
	if resolved := target.String(); ui.SafeToOpen(resolved) {
		a.openExternalURL(resolved)
	}
}

// requestMarkdown shows text rendered, or as the raw source when the user
// switched the code toggle on. Links are clickable in the rendered form.
func (a *app) requestMarkdown(key, text string) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

func requestStateLabel(item forge.ChangeRequest) string {
	switch item.State {
	case forge.StateMerged:
		return tr("Merged")
	case forge.StateClosed:
		return tr("Closed")
	}
	if currentLanguage != defaultLanguage {
		return tr("Open change request status")
	}
	return tr("Open")
}

func (a *app) changeRequestsView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

func changeRequestCountBadge(count int, more bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

func changeRequestCountTooltip(count int, more bool) string {
	tooltip := trf("%d pull or merge requests shown.", count)
	if more {
		tooltip = trf("%d pull or merge requests loaded so far. Scroll down to load more.", count)
	}
	return tooltip
}

// changeRequestHeader follows GitLab's own page: kind and number, a wrapping
// title, a row of status badges, then who, from where, and when.
func (a *app) changeRequestHeader(item forge.ChangeRequest) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// requestNeedsUpdate reports whether the provider says the source branch has
// to catch up with its target: it conflicts, or it has fallen behind.
func requestNeedsUpdate(status string) (conflicts, needs bool) {
	lower := strings.ToLower(status)
	switch {
	case strings.Contains(lower, "conflict"), lower == "dirty":
		return true, true
	case strings.Contains(lower, "need rebase"), lower == "behind":
		return false, true
	}
	return false, false
}

// changeRequestUpdateNotice points a request that conflicts or is behind at
// the one-step branch update. The page itself stays read-only: the update runs
// on the local repository, the same as the Branches menu, and the forge only
// sees the push the user makes afterwards.
func (a *app) changeRequestUpdateNotice(item forge.ChangeRequest) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// requestRemoteName is the remote the request's branches live on: origin when
// there is one, else the first remote.
func (a *app) requestRemoteName() string {
	name := ""
	for _, remote := range a.snapshot.Remotes {
		if remote.Name == "origin" {
			return remote.Name
		}
		if name == "" {
			name = remote.Name
		}
	}
	return name
}

func (a *app) changeRequestDisplayOptions() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

type requestTab struct {
	id    string
	label string
	count int
}

// changeRequestTabs is GitLab's Overview / Commits / Changes strip, each with
// a count. Parts the user turned off leave the strip or the Overview.
func (a *app) changeRequestTabs(detail forge.Detail) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

func (a *app) changeRequestOverview(detail forge.Detail) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// browserLink is a quiet text button that opens a page on the hosting site.
func (a *app) browserLink(label, address string) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// underlinedLink is a short underlined word that opens a page in the browser,
// with the full description as its tooltip.
func (a *app) underlinedLink(label, tooltip, address string) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

func sha1Hex(text string) string {
	sum := sha1.Sum([]byte(text))
	return hex.EncodeToString(sum[:])
}

// requestFileURL jumps to one file's diff on the request's changes page, using
// the anchor each site gives that file.
func requestFileURL(item forge.ChangeRequest, path string) string {
	section := requestSectionURL(item, "changes")
	if section == "" {
		return ""
	}
	if base, ok := bitbucketRequestBase(item.URL); ok {
		if bitbucketServerWebBase(base) {
			return section + "#" + escapePathKeepingSlashes(path)
		}
		return section + "#chg-" + escapePathKeepingSlashes(path)
	}
	if item.Provider == forge.Gitea {
		return section + "#diff-" + sha1Hex(path)
	}
	if _, gitlab := requestWebBase(item.URL); gitlab {
		return section + "#" + sha1Hex(path)
	}
	sum := sha256.Sum256([]byte(path))
	return section + "#diff-" + hex.EncodeToString(sum[:])
}

// changeRequestChecks lists the CI runs of the head commit, worst first.
func (a *app) changeRequestChecks(detail forge.Detail) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

func (a *app) changeRequestCommits(detail forge.Detail) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// requestFullPatch gives a provider's per-file hunks the git header the shared
// diff viewer expects.
func requestFullPatch(file forge.ChangedFile) string {
	if strings.HasPrefix(file.Patch, "diff --git ") || strings.HasPrefix(file.Patch, "--- ") {
		return file.Patch
	}
	oldPath := file.PreviousPath
	if oldPath == "" {
		oldPath = file.Path
	}
	from, to := "a/"+oldPath, "b/"+file.Path
	header := "diff --git " + from + " " + to + "\n"
	switch strings.ToLower(file.Status) {
	case "added":
		header += "new file mode 100644\n"
		from = "/dev/null"
	case "deleted", "removed":
		header += "deleted file mode 100644\n"
		to = "/dev/null"
	}
	patch := file.Patch
	if !strings.HasSuffix(patch, "\n") {
		patch += "\n"
	}
	return header + "--- " + from + "\n+++ " + to + "\n" + patch
}

// requestDiffState builds, once per file, the viewer state for a request's file.
func (a *app) requestDiffState(item forge.ChangeRequest, file forge.ChangedFile) *editor.DiffState {
	state := &a.changeRequests
	key := fmt.Sprintf("%s|%s|%d", changeRequestKey(item), file.Path, len(file.Patch))
	if state.diffKey == key {
		return state.diffState
	}
	if state.diffKey != "" {
		state.diffCache = append([]requestDiffEntry{{state.diffKey, state.diffState, state.diffErr}}, state.diffCache...)
		if len(state.diffCache) > requestDiffCacheSize {
			state.diffCache = state.diffCache[:requestDiffCacheSize]
		}
	}
	for i, entry := range state.diffCache {
		if entry.key == key {
			state.diffCache = append(state.diffCache[:i:i], state.diffCache[i+1:]...)
			state.diffKey, state.diffState, state.diffErr = key, entry.state, entry.err
			return entry.state
		}
	}
	state.diffKey, state.diffState, state.diffErr = key, nil, ""
	built, err := buildDiffState(a.diffLayout(), a.diffWrap, repository.File{Path: file.Path},
		repository.Diff{Patch: requestFullPatch(file), Kind: "Request"}, repository.DiffOptions{ContextLines: 3})
	if err != nil {
		state.diffErr = safeError(err)
		return nil
	}
	if built != nil {
		built.Font = selectedBufferFont(a.settings.BufferFont, a.settings.BufferFontSize)
		built.LineHeight = float32(a.settings.BufferLineHeight)
	}
	state.diffState = built
	return built
}

func fileStatusInitial(status string) string {
	switch strings.ToLower(status) {
	case "added":
		return "A"
	case "deleted", "removed":
		return "D"
	case "renamed":
		return "R"
	}
	return "M"
}

// requestChosenFile is the file the Changes tab shows: the one picked, or the
// first when none is.
func (a *app) requestChosenFile(detail forge.Detail) (forge.ChangedFile, int) {
	for i, file := range detail.Files {
		if file.Path == a.changeRequests.expandedFile {
			return file, i
		}
	}
	return detail.Files[0], 0
}

// changeRequestFiles is the Changes tab as History shows a commit: the files on
// the left, the chosen file's diff beside them in the shared diff viewer, a
// divider between them to drag, and a button to fold the file list away.
// requestFileMenu is the right-click menu of a changed file: its path, its
// address on the hosting site, and the site itself.
func (a *app) requestFileMenu(m *ui.Menu, services uiServices, item forge.ChangeRequest, file forge.ChangedFile) {
	address := requestFileURL(item, file.Path)
	m.Item(tr("Open in browser")).Disabled(address == "" || a.openExternalURL == nil).OnClick(func() {
		a.openExternalURL(address)
	})
	m.Item(tr("Open in editor")).Disabled(a.snapshot.Root == "" || a.location.IsRemote()).OnClick(func() {
		path := a.repositoryPath(file.Path)
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			a.notify("error", tr("Could not open the file"),
				trf("%s is not in the checked out repository. Switch to the request's branch first.", file.Path))
		} else {
			a.launchEditor(path, 0)
		}
	})
	m.Separator()
	m.Item(tr("Copy path")).OnClick(func() {
		a.notifyCopied(services, "path", file.Path)
	})
	m.Item(tr("Copy absolute path")).Disabled(a.snapshot.Root == "").OnClick(func() {
		a.notifyCopied(services, "absolute path", a.repositoryPath(file.Path))
	})
	m.Item(tr("Copy file name")).OnClick(func() {
		a.notifyCopied(services, "file name", filepath.Base(file.Path))
	})
	m.Item(tr("Copy URL")).Disabled(address == "").OnClick(func() {
		a.notifyCopied(services, "URL", address)
	})
}

func (a *app) changeRequestFiles(detail forge.Detail, maximized bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// requestDiffPane is the chosen file's header and diff, shared by the Changes
// tab and its whole-window view.
func (a *app) requestDiffPane(detail forge.Detail, maximized bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// requestDiffFullscreen is the drawer for a request's changes, as the file
// history has one: files and diff side by side, an outward edge to drag, and a
// click on the dimmed page, Escape or the buttons to close it.
func (a *app) requestDiffFullscreen(overlayTopInset float32) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

func userDiscussionCount(discussions []forge.Discussion) int {
	count := 0
	for _, discussion := range discussions {
		if !discussion.System {
			count++
		}
	}
	return count
}

func requestTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

// avatarInitial is a round letter mark standing in for a profile picture.
func (a *app) personAvatar(name, avatarURL string, size float32) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

var (
	activityLabelIDs  = regexp.MustCompile(`~(\d+)`)
	activityLabelNote = regexp.MustCompile(`^(added|removed)\s+(?:~\d+[\s,]*(?:and\s+)?)+\s*labels?`)
)

// requestActivityEntries are the timeline entries, oldest first. The filter and
// sort run once per loaded detail instead of on every frame.
func (a *app) requestActivityEntries(detail forge.Detail) []forge.Discussion {
	cache := &a.changeRequests.activity
	system := a.requestPartVisible(requestPartActivity)
	if cache.valid && cache.token == a.changeRequests.detailToken && cache.system == system {
		return cache.entries
	}
	entries := make([]forge.Discussion, 0, len(detail.Discussions))
	for _, discussion := range detail.Discussions {
		if discussion.System && !system {
			continue
		}
		entries = append(entries, discussion)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		x, y := entries[i].CreatedAt, entries[j].CreatedAt
		return !x.IsZero() && !y.IsZero() && x.Before(y)
	})
	*cache = requestActivityCache{valid: true, token: a.changeRequests.detailToken, system: system, entries: entries}
	return entries
}

// changeRequestDiscussions is GitLab's Activity: system events and discussion
// threads on one timeline, oldest first.
func (a *app) changeRequestDiscussions(detail forge.Detail) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// timelineRow draws one entry beside the timeline's vertical line. node is the
// marker on the line; content fills the rest.
func timelineRow(size float32, first, last bool, node, content func()) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

func (a *app) activityEvent(detail forge.Detail, note forge.Discussion, isFirst, last bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// threadOpen says whether a thread's replies are shown: resolved threads start
// folded, open ones expanded, and a click flips either.
func (a *app) threadOpen(d forge.Discussion) bool {
	open := !d.Resolved
	if a.changeRequests.threadFlip[d.ID] {
		open = !open
	}
	return open
}

func (a *app) activityThread(detail forge.Detail, d forge.Discussion, first, last bool) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// discussionActions are the write controls under a thread: resolve, reply and
// the reply box. A read-only token has none of them.
func (a *app) discussionActions(d forge.Discussion) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// discussionSnippet shows the lines of the diff the thread is about: the file,
// then a few lines of its patch ending at the commented line.
func (a *app) discussionSnippet(detail forge.Detail, d forge.Discussion) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

var rawMarkdownIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5.5 4 2 8l3.5 4M10.5 4 14 8l-3.5 4M9 3 7 13"/></svg>`))

type reviewPatchLine struct {
	text    string
	oldLine int
	newLine int
	kind    byte
}

var reviewHunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

func parseReviewPatch(patch string) []reviewPatchLine {
	lines := strings.Split(strings.TrimSuffix(patch, "\n"), "\n")
	result := make([]reviewPatchLine, 0, len(lines))
	oldLine, newLine := 0, 0
	for _, text := range lines {
		if match := reviewHunkHeader.FindStringSubmatch(text); len(match) == 3 {
			oldLine, _ = strconv.Atoi(match[1])
			newLine, _ = strconv.Atoi(match[2])
			result = append(result, reviewPatchLine{text: text, kind: '@'})
			continue
		}
		line := reviewPatchLine{text: text}
		switch {
		case strings.HasPrefix(text, "+") && !strings.HasPrefix(text, "+++"):
			line.kind, line.newLine = '+', newLine
			newLine++
		case strings.HasPrefix(text, "-") && !strings.HasPrefix(text, "---"):
			line.kind, line.oldLine = '-', oldLine
			oldLine++
		case strings.HasPrefix(text, " "):
			line.kind, line.oldLine, line.newLine = ' ', oldLine, newLine
			oldLine++
			newLine++
		}
		result = append(result, line)
	}
	return result
}

func (a *app) changeRequestPatchView(detail forge.Detail, file forge.ChangedFile) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

func patchLineNumber(line int) string {
	if line <= 0 {
		return ""
	}
	return strconv.Itoa(line)
}

func fileStatusColor(theme *ui.Theme, status string) s.Color {
	switch strings.ToLower(status) {
	case "added":
		return theme.Success
	case "deleted", "removed":
		return theme.Danger
	case "renamed":
		return theme.Accent
	}
	return theme.Warning
}

var (
	htmlListItem = regexp.MustCompile(`(?i)<li>`)
	htmlCode     = regexp.MustCompile(`(?i)</?code>`)
	htmlTags     = regexp.MustCompile(`(?i)</?(ul|ol|li|p|br)\s*/?>`)
)

// htmlNoteToMarkdown turns the small HTML GitLab puts in system notes (lists
// of commits, code spans) into Markdown the viewer can show.
func htmlNoteToMarkdown(body string) string {
	if !strings.Contains(body, "<") {
		return body
	}
	body = htmlListItem.ReplaceAllString(body, "\n- ")
	body = htmlCode.ReplaceAllString(body, "`")
	body = htmlTags.ReplaceAllString(body, "")
	return html.UnescapeString(body)
}

// line0 is where a timeline line starts: at the marker's centre for the first
// entry, at the top otherwise.
func line0(first bool, center float32) float32 {
	if first {
		return center
	}
	return 0
}

// requestColor reads a "#rrggbb" colour from the service, or reports false.
func requestColor(value string) (s.Color, bool) {
	value = strings.TrimSpace(value)
	if len(value) != 7 || value[0] != '#' {
		return s.Color{}, false
	}
	if _, err := strconv.ParseUint(value[1:], 16, 32); err != nil {
		return s.Color{}, false
	}
	return s.Hex(value), true
}

// requestLabel draws a label in the colours the service gives it, falling back
// to the theme's when it gave none.
func (a *app) requestLabel(name string) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// changeRequestSidebar is the column beside the Overview: assignees, reviewers
// with their approvals, labels, milestone, time and participants.
func (a *app) changeRequestSidebar(detail forge.Detail) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_change_requests.go
}

// chooseChangeRequestRow makes the request on index the chosen one and reads
// its details, unless it already is.
func (a *app) chooseChangeRequestRow(index int) {
	if a.changeRequests.selected != index {
		a.changeRequests.selected = index
		a.loadSelectedChangeRequestDetail(false)
	}
}

// changeRequestRowMenu is the context menu of one listed request. Everything in
// it reads or copies; nothing changes the request on the hosting site.
func (a *app) changeRequestRowMenu(m *ui.Menu, index int, services uiServices) {
	if index < 0 || index >= len(a.changeRequests.items) {
		return
	}
	item := a.changeRequests.items[index]
	choose := func() { a.chooseChangeRequestRow(index) }
	open := func(target string) {
		if target != "" && ui.SafeToOpen(target) && a.openExternalURL != nil {
			a.openExternalURL(target)
		}
	}
	canOpen := func(target string) bool { return target != "" && ui.SafeToOpen(target) && a.openExternalURL != nil }

	m.Item(tr("Open in browser")).Disabled(!canOpen(item.URL)).OnClick(func() {
		open(item.URL)
	})
	m.Submenu(tr("Open page in browser"), func(sub *ui.Menu) {
		entries := []struct {
			label, target, branch string
		}{
			{"Commits", requestSectionURL(item, "commits"), ""},
			{"Changes", requestSectionURL(item, "changes"), ""},
			{"Source branch: %s", requestBranchURL(item, item.SourceBranch, true), item.SourceBranch},
			{"Target branch: %s", requestBranchURL(item, item.TargetBranch, false), item.TargetBranch},
		}
		for i, entry := range entries {
			if i == 2 {
				sub.Separator()
			}
			label := tr(entry.label)
			if entry.branch != "" {
				label = trf(entry.label, entry.branch)
			}
			sub.Item(label).Disabled(!canOpen(entry.target)).OnClick(func() {
				open(entry.target)
			})
		}
	})
	m.Submenu(tr("Copy"), func(sub *ui.Menu) {
		command := requestCheckoutCommand(item)
		sub.Item(tr("Link")).Disabled(item.URL == "").OnClick(func() {
			a.notifyCopied(services, "request link", item.URL)
		})
		sub.Item(tr("Number")).OnClick(func() {
			a.notifyCopied(services, "request number", requestNumberText(item))
		})
		sub.Item(tr("Title")).OnClick(func() {
			a.notifyCopied(services, "request title", item.Title)
		})
		sub.Separator()
		sub.Item(tr("Source branch name")).Disabled(item.SourceBranch == "").OnClick(func() {
			a.notifyCopied(services, "branch name", item.SourceBranch)
		})
		sub.Item(tr("Checkout command")).Disabled(command == "").OnClick(func() {
			a.notifyCopied(services, "checkout command", command)
		})
	})
	if item.Author != "" {
		m.Separator()
		// TODO(mygo 1.0): this handler changes a.changeRequests.filters.Author, a.changeRequests.filterDraft, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(trf("Show requests by %s", item.Author)).OnClick(func() {
			choose()
			a.changeRequests.filters.Author = item.Author
			a.changeRequests.filterDraft = a.changeRequests.filters
			a.searchChangeRequests()
		})
	}
}

// requestNumberText is the number the way the provider writes it.
func requestNumberText(item forge.ChangeRequest) string {
	if item.Provider == forge.GitLab {
		return fmt.Sprintf("!%d", item.Number)
	}
	return fmt.Sprintf("#%d", item.Number)
}

// requestCheckoutCommand is the provider CLI command that checks the request out.
func requestCheckoutCommand(item forge.ChangeRequest) string {
	switch item.Provider {
	case forge.GitHub:
		return fmt.Sprintf("gh pr checkout %d", item.Number)
	case forge.GitLab:
		return fmt.Sprintf("glab mr checkout %d", item.Number)
	case forge.Bitbucket, forge.Gitea:
		// Bitbucket and Gitea have no CLI here; a same-repository request is just its branch.
		if item.SourceBranch != "" && !item.CrossRepo {
			return "git fetch origin " + checkoutBranchArgument(item.SourceBranch) + " && git switch " + checkoutBranchArgument(item.SourceBranch)
		}
	}
	return ""
}

// checkoutBranchArgument leaves an ordinary branch name readable and quotes
// anything a shell would treat specially.
func checkoutBranchArgument(branch string) string {
	for _, r := range branch {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._/-", r)) {
			return shellQuote(branch)
		}
	}
	return branch
}

// requestListTitle is the title as the list shows it: a draft's own "Draft:"
// prefix is dropped because the row already marks it as a draft.
func requestListTitle(item forge.ChangeRequest) string {
	title := strings.TrimSpace(item.Title)
	if item.Draft {
		for _, prefix := range []string{"draft:", "[draft]", "(draft)"} {
			if len(title) > len(prefix) && strings.EqualFold(title[:len(prefix)], prefix) {
				return strings.TrimSpace(title[len(prefix):])
			}
		}
	}
	return title
}

func isDefaultBranchName(name string) bool {
	return name == "main" || name == "master"
}

// middleEllipsis shortens a name to at most limit characters by cutting its
// middle, keeping both the start and the end.
func middleEllipsis(name string, limit int) string {
	runes := []rune(name)
	if limit < 5 || len(runes) <= limit {
		return name
	}
	head := (limit - 1) / 2
	tail := limit - 1 - head
	return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
}

// parseChangeRequestSearch lets the search box carry filters as words:
// @user, user:name or author:user, assignee:, reviewer:, source:, target:, label:,
// after:YYYY-MM-DD, before:YYYY-MM-DD and draft:yes|no. Anything else is the
// text the host searches titles and descriptions for. A dialog filter wins
// over the same filter written here.
func parseChangeRequestSearch(search string) (text string, typed changeRequestFilterValues) {
	fields := map[string]*string{
		"author": &typed.Author, "user": &typed.Author, "assignee": &typed.Assignee, "reviewer": &typed.Reviewer,
		"source": &typed.Source, "head": &typed.Source, "target": &typed.Target, "base": &typed.Target,
		"label": &typed.Label, "after": &typed.After, "before": &typed.Before,
	}
	var words []string
	for _, word := range strings.Fields(search) {
		if len(word) > 1 && word[0] == '@' {
			name := word[1:]
			// "@user:name" is a common slip for "@name".
			if key, value, ok := strings.Cut(name, ":"); ok && value != "" &&
				(strings.EqualFold(key, "user") || strings.EqualFold(key, "author")) {
				name = value
			}
			if typed.Author == "" {
				typed.Author = name
				continue
			}
		} else if key, value, ok := strings.Cut(word, ":"); ok && value != "" {
			key = strings.ToLower(key)
			if key == "draft" {
				switch strings.ToLower(value) {
				case "yes", "true", "only":
					typed.Draft = 1
					continue
				case "no", "false", "exclude":
					typed.Draft = 2
					continue
				}
			} else if target := fields[key]; target != nil && *target == "" {
				if (key == "after" || key == "before") && !forge.ValidDate(value) {
					words = append(words, word)
					continue
				}
				*target = value
				continue
			}
		}
		words = append(words, word)
	}
	return strings.Join(words, " "), typed
}

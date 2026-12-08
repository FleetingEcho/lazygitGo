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

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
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
	list          ui.ListState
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
	fileSearch     ui.Handle
	drawerSearch   ui.Handle
	// fileList and drawerFileList scroll the changed files of the tab and of
	// the maximized drawer, which can both be built in one frame.
	fileList       ui.ListState
	drawerFileList ui.ListState
	drawerWidth    float32
	// threadFlip holds threads whose folded state differs from the default.
	threadFlip map[string]bool
	// fileSearchOpen shows the changed files' search field.
	fileSearchOpen bool
	// waitingDetails marks a load postponed until the repository's remotes are known.
	waitingDetails bool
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if item.URL == "" || !ui.SafeToOpen(item.URL) || a.openExternalURL == nil {
		pill(fmt.Sprintf("#%d", item.Number), color, nil)
		return
	}
	button := navButtonBase().Style(s.Padding(0), s.NoShrink(true), s.Radius(9)).
		Label(fmt.Sprintf("#%d", item.Number)).Tooltip(tr("Open this request in your browser"))
	button.Children(func() { pill(fmt.Sprintf("#%d", item.Number), color, nil) })
	button.OnClick(func() {
		a.openExternalURL(item.URL)
	})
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

func (a *app) refreshChangeRequests() {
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
	a.refreshChangeRequests()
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
	a.changeRequests.detailFor = key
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
	c := ui.Current()
	template := a.requestIssueLink()
	var matches [][]int
	if template != "" {
		matches = titleIssuePattern.FindAllStringSubmatchIndex(title, -1)
	}
	if len(matches) == 0 {
		return ui.Text(title)
	}
	text := ui.RichText(func() {})
	text.Children(func() {
		done := 0
		for i, m := range matches {
			from, to := m[4], m[5]
			address, ok := issueAddress(template, title[m[6]:m[7]])
			if !ok {
				continue
			}
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			c.Key(fmt.Sprintf("title-before:%d", i))
			ui.Text(title[done:from])
			c.Key(fmt.Sprintf("title-issue:%d", i))
			ui.Link(title[from:to], "").Tooltip(address).OnClick(func() { a.openRequestLink(address) })
			done = to
		}
		c.Key("title-rest")
		ui.Text(title[done:])
	})
	return text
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
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.changeRequests.rawMarkdown {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("raw:" + key)
		// TODO(mygo 1.0): .Font(a.settings.BufferFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontSize(float32(a.settings.BufferFontSize)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Selectable().Style(s.Font(a.settings.BufferFont), s.FontSize(float32(a.settings.BufferFontSize)))
		return
	}
	a.changeRequests.md.OnLink = a.openRequestLink
	c.Key("md:" + key)
	markdown.View(linkIssueNumbers(text, a.requestIssueLink()), &a.changeRequests.md)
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

func (a *app) requestStateColor(state forge.State) s.Color {
	switch state {
	case forge.StateMerged:
		return s.Palette.Accent
	case forge.StateClosed:
		return s.Palette.Danger
	}
	return s.Palette.Success
}

func (a *app) changeRequestsView() {
	c := ui.Current()
	theme := c.Theme()
	newURL, issuesURL := a.changeRequestToolbarURLs()
	a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionPullRequests],
		"Expand list pane", func() {
			islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
					ui.Icon(pullRequestIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
					ui.Text(tr("Pull Request")).Style(s.FontWeight(s.Bold))
					if len(a.changeRequests.items) > 0 {
						changeRequestCountBadge(len(a.changeRequests.items), a.changeRequests.more)
					}
					ui.Spacer().Style(s.Grow(1))
					listRefreshButton(listRefresh{label: "Refresh pull requests", tooltip: "Reload pull and merge requests from the server",
						busy: a.changeRequests.loading, run: a.refreshChangeRequests})
					flatIconButton("New pull request", "Open the page that creates a pull or merge request",
						plusIcon, 14, 3, newURL == "" || a.openExternalURL == nil, func() {
							a.openExternalURL(newURL)
						})
					flatIconButton("Issues", "Open this project's issues in your browser",
						issueIcon, 14, 3, issuesURL == "" || a.openExternalURL == nil, func() {
							a.openExternalURL(issuesURL)
						})
					flatIconButton("Connect host", "Set the server address and access token", settingsIcon, 14, 3,
						false, a.openHostingAccess)
					commitFilterButton("Filter by author, branch, label or date",
						a.changeRequests.filters.active() > 0, a.openChangeRequestFilters)
					paneCollapseButton(&a.workspacePaneCollapsed[sectionPullRequests], "Collapse list pane")
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if project := a.changeRequestProjectLabel(); project != "" {
					ui.Text(project).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(project)
				}
				labels := make([]string, len(changeRequestFilters))
				for i, entry := range changeRequestFilters {
					labels[i] = tr(entry.label)
				}
				// TODO(mygo 1.0): ui.Tabs takes a signal in 1.0, not a pointer: keep a.changeRequests.filter in a *ui.Signal and pass it
				filterTabs := recordedInput(ui.Tabs(&a.changeRequests.filter, labels...)).Label(tr("Request state"))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if filterTabs.Changed() {
					a.chooseChangeRequestFilter()
				}
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.changeRequests.search in a *ui.Signal and pass it
					recordedField(ui.SearchField(&a.changeRequests.search).Key("request-search")).
						Label(tr("Search pull requests")).
						Placeholder(tr("Search title or description, or @user for an author, then press Enter")).Style(s.Grow(1)).
						OnSubmit(a.chooseChangeRequestFilter)
					// Emptying the box (backspace or the clear button) drops the
					// search at once, without waiting for Enter.
					if strings.TrimSpace(a.changeRequests.search) == "" && a.changeRequests.searchApplied != "" {
						a.chooseChangeRequestFilter()
					}
				})
				if a.changeRequests.loading && len(a.changeRequests.items) == 0 {
					loadingPane("Fetching", "Fetching…")
					return
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.changeRequests.err != "" {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
						title := a.changeRequests.errorTitle
						guidance := "Check your Git hosting settings, then click Refresh to try again."
						buttonLabel := "Git hosting settings"
						if a.hostingNotApplied() {
							title = "Git hosting is turned off"
							guidance = "Select a Git hosting configuration for this repository to see its pull requests."
							buttonLabel = "Set up configuration"
						}
						ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center))
						ui.Text(tr(guidance)).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
						navButton(tr(buttonLabel)).OnClick(func() {
							a.openHostingAccess()
						})
					})
					return
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.changeRequests.loaded && len(a.changeRequests.items) == 0 {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						message := "Connected · No matching pull requests"
						if changeRequestFilters[a.changeRequests.filter].filter == forge.FilterOpen &&
							a.changeRequests.searchApplied == "" && a.changeRequests.filters.active() == 0 {
							message = "Connected · No open pull requests"
						}
						ui.Text(tr(message)).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
					})
					return
				}
				a.changeRequests.list.NearEnd = 2
				a.changeRequests.list.EndReached = func(int) {
					a.loadMoreChangeRequests()
					// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
					c.Invalidate()
				}
				// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
				list := a.keyboardList(&a.changeRequests.list, len(a.changeRequests.items)).Style(s.Grow(1), s.Gap(4)).Rows(func(row ui.ListRow) {
					item := a.changeRequests.items[row.Index]
					rc := row.Context
					primary := s.Palette.Text
					if row.Selected() {
						primary = s.Palette.AccentText
					}
					services := rc.Services()
					muted := secondaryRowColor(theme, row)
					// The chosen row's fill reaches the card's edge: a dark outline there
					// would read as a gap between the fill and the card.
					cardBorder := s.Palette.Border.Alpha(0.6)
					if row.Selected() {
						cardBorder = s.Palette.Accent
					}
					// On the chosen row the accent fill is the background, so the badges
					// take its contrast color instead of their own.
					tone := func(own s.Color) s.Color {
						if row.Selected() {
							return s.Palette.AccentText
						}
						return own
					}
					// The card is the list row itself, so the chosen row's fill stops at
					// the card's border; the gap between cards belongs to the list.
					// TODO(mygo 1.0): .Border(cardBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row(rc).Style(s.Width(s.Fill), s.Align(s.Stretch), s.Padding(0, 10+scrollbarGutter(theme), 0, 0), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(cardBorder), s.Radius(theme.Radius+2)).Children(func() {
						// On the All tab a colored bar fills the card's left edge and is
						// clipped by its rounded corners, so there is no gap around it.
						// The other tabs already say the state, so they have no bar. It
						// keeps its own color on the chosen row, where a contrast color
						// would vanish.
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if changeRequestFilters[a.changeRequests.filter].filter == forge.FilterAll {
							// TODO(mygo 1.0): .Background(a.requestStateColor(rc, item.State)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box(rc).Style(s.Width(4), s.NoShrink(true), s.Background(a.requestStateColor(rc, item.State))).Tooltip(requestStateLabel(item))
						}
						ui.Row(rc).Style(s.Grow(1), s.MinWidth(0), s.Gap(9), s.Align(s.Start), s.Padding(7, 0, 7, 10)).Children(func() {
							if item.Author != "" {
								a.personAvatar(rc, item.Author, item.AuthorAvatar, 26)
							}
							ui.Column(rc).Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
								ui.Text(rc, requestListTitle(item)).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(primary)).Tooltip(item.Title)
								ui.Row(rc).Style(s.Gap(5), s.Wrap(true), s.Align(s.Center)).Children(func() {
									a.requestNumberPill(rc, item, tone(s.Palette.TextMuted))
									if item.Draft {
										pill(rc, tr("Draft"), tone(s.Palette.TextMuted), requestDraftIcon)
									}
									who := item.Author
									if age := relativeTime(item.UpdatedAt); age != "" {
										who = strings.TrimSpace(who + " · " + age)
									}
									// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
									if who != "" {
										ui.Text(rc, who).Style(s.SingleLine(true), s.TextColor(muted), s.FontSize(theme.FontSize-1))
									}
								})
								// Branches are badges; a long name is cut in its middle, where
								// the part that tells branches apart usually is.
								ui.Row(rc).Style(s.Gap(5), s.Align(s.Center)).Children(func() {
									a.monoChip(rc, middleEllipsis(item.SourceBranch, 26), tone(s.Palette.Accent))
									ui.Text(rc, "→").Style(s.TextColor(muted), s.FontSize(theme.FontSize-2))
									// The usual target fades; an unusual one (a release branch) shows.
									if isDefaultBranchName(item.TargetBranch) {
										a.monoChip(rc, item.TargetBranch, tone(s.Palette.TextMuted))
									} else {
										a.monoChip(rc, item.TargetBranch, tone(s.Palette.Accent))
									}
								})
							})
						})
					}).ObserveInput(a.rightClickChooses(func() { a.chooseChangeRequestRow(row.Index) })).
						PopoverMenu(func(m *ui.Menu) { a.changeRequestRowMenu(m, row.Index, services) })
				})
				if a.keyboardListChanged(&a.changeRequests.list, list) {
					a.loadSelectedChangeRequestDetail(false)
				}
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case a.changeRequests.loadingMore:
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Spinner().Label(tr("Fetching"))
						ui.Text(tr("Fetching…")).Style(s.TextColor(s.Palette.TextMuted))
					})
				case a.changeRequests.moreErr != "":
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(a.changeRequests.moreErr).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true), s.Grow(1)).
							Tooltip(a.changeRequests.moreErr)
						// TODO(mygo 1.0): this handler changes a.changeRequests.moreErr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						navButton(tr("Retry")).OnClick(func() {
							a.changeRequests.moreErr = ""
							a.loadMoreChangeRequests()
						})
					})
				}
			})
		}, func() {
			islandCard(ui.Column().Style(s.Grow(1), s.Gap(10), s.Padding(16))).Children(func() {
				item, ok := a.selectedChangeRequest()
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !ok {
					a.emptyRegion("empty-change-request", tr("Select a pull or merge request"), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
						ui.Text(tr("Select a pull or merge request")).Style(s.TextColor(s.Palette.TextMuted))
					})
					return
				}
				a.changeRequestHeader(item)
				if a.changeRequests.detailLoading {
					loadingPane("Loading request details", "Reading files, commits and discussions.")
					return
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.changeRequests.detailErr != "" {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
						ui.Text(a.changeRequests.detailErr).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
						navButton(tr("Retry")).OnClick(func() {
							a.loadSelectedChangeRequestDetail(true)
						})
					})
					return
				}
				if a.changeRequests.detail != nil {
					a.changeRequestTabs(*a.changeRequests.detail)
				}
			})
		})
}

func changeRequestCountBadge(count int, more bool) {
	ui.Badge(strconv.Itoa(count)).Tooltip(changeRequestCountTooltip(count, more))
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
	c := ui.Current()
	approveHead := ""
	if a.changeRequests.detail != nil {
		approveHead = a.changeRequests.detail.HeadSHA
	}
	ui.Row().Style(s.Align(s.Start), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
			a.underlinedLink(fmt.Sprintf("%s #%d", changeRequestKind(item.Provider), item.Number),
				tr("Open this request in your browser"), item.URL)
			a.requestTitle(item.Title).Style(s.FontSize(19), s.FontWeight(s.Bold)).Selectable()
		})
		flatIconButton("Open in browser", "Open this request on "+changeRequestProviderName(item.Provider), externalLinkIcon, 15, 4,
			item.URL == "" || a.openExternalURL == nil, func() { a.openExternalURL(item.URL) })
		flatIconButton("Refresh request details", "Reload files, commits and discussions", refreshIcon, 15, 4,
			a.changeRequests.detailLoading, func() { a.loadSelectedChangeRequestDetail(true) })
		flatIconButton("Display options", "Choose which parts to show", settingsIcon, 15, 4,
			false, func() { a.changeRequests.showDisplay = !a.changeRequests.showDisplay })
		if !a.requestReadOnly() {
			navPrimaryButton(tr("Approve")).Disabled(a.changeRequests.mutationBusy || item.State != forge.StateOpen || approveHead == "").OnClick(func() {
				a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationApprove, HeadSHA: approveHead})
			})
		}
	})
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
		a.requestStatePill(item)
		if item.Draft {
			pill(tr("Draft"), s.Palette.TextMuted, requestDraftIcon)
		}
		for _, label := range item.Labels {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			c.Key("label:" + label)
			a.requestLabel(label)
		}

	})
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
		if item.Author != "" {
			a.personAvatar(item.Author, item.AuthorAvatar, 22)
			ui.Text(item.Author).Style(s.FontWeight(s.Bold))
		}
		ui.Text(tr("requested to merge")).Style(s.TextColor(s.Palette.TextMuted))
		a.branchChip(item, item.SourceBranch, true)
		ui.Text(tr("into")).Style(s.TextColor(s.Palette.TextMuted))
		a.branchChip(item, item.TargetBranch, false)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if age := relativeTime(item.UpdatedAt); age != "" {
			ui.Text(age).Style(s.TextColor(s.Palette.TextMuted)).Tooltip(requestTime(item.UpdatedAt))
		}
	})
	a.changeRequestUpdateNotice(item)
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
	detail := a.changeRequests.detail
	if detail == nil || item.State != forge.StateOpen || item.CrossRepo || item.SourceBranch == "" || item.TargetBranch == "" {
		return
	}
	conflicts, needs := requestNeedsUpdate(detail.MergeStatus)
	if !needs {
		return
	}

	message, color := tr("This request is behind its target branch."), s.Palette.Warning
	if conflicts {
		message, color = tr("This request has conflicts with its target branch."), s.Palette.Danger
	}
	remote := a.requestRemoteName()
	ui.Row().Style(s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
		ui.Text(message).Style(s.TextColor(color), s.FontWeight(s.Bold))
		navButton(tr("Update branch")).
			Disabled(a.actionBusy || a.session == nil || remote == "").
			Tooltip(tr("Check the branch out and rebase it onto the target branch")).OnClick(func() {
			a.confirmUpdateRequestBranch(item, remote)
		})
	})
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
	c := ui.Current()
	if !a.changeRequests.showDisplay {
		return
	}
	theme := c.Theme()
	closeModal := func() { a.changeRequests.showDisplay = false }
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(380), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+8)).
				Role(ui.RoleDialog).Label(tr("Display options"))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(settingsIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr("Display options")).Style(s.FontSize(18), s.FontWeight(s.Bold))
						ui.Text(tr("Choose which parts to show")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					})
					iconButton("Close", "Escape", closeIcon, false, closeModal)
				})
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(4, 0)).Children(func() {
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, part := range requestParts {
						part := part
						visible := a.requestPartVisible(part.id)
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						c.Key("display:" + part.id)
						// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep visible in a *ui.Signal and pass it
						// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
						if recordedInput(ui.Checkbox(&visible, tr(part.label))).Changed() {
							a.setRequestPartVisible(part.id, visible)
						}
					}
				})
				ui.Row().Style(s.Justify(s.End)).Children(func() {
					iconTextButton("Done", "Close", commandSuccessIcon, true, closeModal)
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				closeModal()
			}
		})
	})
}

type requestTab struct {
	id    string
	label string
	count int
}

// changeRequestTabs is GitLab's Overview / Commits / Changes strip, each with
// a count. Parts the user turned off leave the strip or the Overview.
func (a *app) changeRequestTabs(detail forge.Detail) {
	tabs := []requestTab{{id: "overview", label: tr("Overview"), count: userDiscussionCount(detail.Discussions)}}
	if a.requestPartVisible(requestPartCommits) {
		tabs = append(tabs, requestTab{id: requestPartCommits, label: tr("Commits"), count: len(detail.Commits)})
	}
	if a.requestPartVisible(requestPartChanges) {
		tabs = append(tabs, requestTab{id: requestPartChanges, label: tr("Changes"), count: len(detail.Files)})
	}
	if len(detail.Checks) > 0 {
		tabs = append(tabs, requestTab{id: requestPartChecks, label: tr("Checks"), count: len(detail.Checks)})
	}
	if a.changeRequests.tab >= len(tabs) {
		a.changeRequests.tab = 0
	}
	// TODO(mygo 1.0): ui.TabsBase takes a signal in 1.0, not a pointer: keep a.changeRequests.tab in a *ui.Signal and pass it
	strip := ui.TabsBase(&a.changeRequests.tab)
	recordedInput(strip.List)
	// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	strip.List.Gap(2).FillWidth().AlignItems(s.Center).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, tab := range tabs {
			selected := i == a.changeRequests.tab
			// TODO(mygo 1.0): .Tab() takes no index in 1.0: the first call makes tab 0, the next tab 1, so call it in their order (it was i)
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			element := strip.Tab().Padding(0, 12).Radius(0)
			element.Children(func() {
				ui.Column().Style(s.Gap(0)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(8, 0)).Children(func() {
						text := ui.Text(tab.label)
						if selected {
							// TODO(mygo 1.0): .Bold is an attribute now: put s.FontWeight(s.Bold) in the element's Style, given a signal or a function of the state
							text.Bold()
						} else {
							// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
							text.TextColor(s.Palette.TextMuted)
						}
						if tab.count > 0 {
							ui.Badge(fmt.Sprintf("%d", tab.count))
						}
					})
					line := ui.Box().Style(s.Width(s.Fill), s.Height(2))
					if selected {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						line.Background(s.Palette.Accent)
					}
				})
			})
		}
		if detail.MergeStatus != "" {
			ui.Box().Style(s.Grow(1))
			pill(decisionLabel(detail.MergeStatus), decisionColor(detail.MergeStatus), nil)
		}
	})
	ui.Divider()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tabs[a.changeRequests.tab].id == requestPartChanges {
		if a.changeRequests.mutationErr != "" {
			ui.Text(a.changeRequests.mutationErr).Style(s.TextColor(s.Palette.Danger))
		}
		if a.changeRequests.diffMax {
			// One diff state is drawn at a time: the full-window view has it now.
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
				ui.Text(tr("The changes are open in the drawer.")).Style(s.TextColor(s.Palette.TextMuted))
				// TODO(mygo 1.0): this handler changes a.changeRequests.diffMax, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				navButton(tr("Close the changes")).OnClick(func() {
					a.changeRequests.diffMax = false
				})
			})
			return
		}
		a.changeRequestFiles(detail, false)
		return
	}
	ui.ScrollView().Style(s.Grow(1)).Children(func() {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Padding(2, 0, 12).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.changeRequests.mutationErr != "" {
				ui.Text(a.changeRequests.mutationErr).Style(s.TextColor(s.Palette.Danger))
			}
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch tabs[a.changeRequests.tab].id {
			case requestPartCommits:
				a.changeRequestCommits(detail)
			case requestPartChecks:
				a.changeRequestChecks(detail)
			default:
				ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(14)).Children(func() { a.changeRequestOverview(detail) })
					if a.requestPartVisible(requestPartSidebar) {
						a.changeRequestSidebar(detail)
					}
				})
			}
		})
	})
}

func (a *app) changeRequestOverview(detail forge.Detail) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.requestPartVisible(requestPartDescription) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(theme.Radius+2)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(tr("Description")).Style(s.FontWeight(s.Bold), s.Grow(1))
				label, tip := "Show raw Markdown", "Show the Markdown source"
				if a.changeRequests.rawMarkdown {
					label, tip = "Show rendered Markdown", "Show the rendered description"
				}
				flatIconButton(label, tip, rawMarkdownIcon, 15, 4, false,
					func() { a.changeRequests.rawMarkdown = !a.changeRequests.rawMarkdown })
			})
			if strings.TrimSpace(detail.Description) == "" {
				ui.Text(tr("No description provided")).Style(s.TextColor(s.Palette.TextMuted))
			} else {
				a.requestMarkdown("description", detail.Description)
			}
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !a.requestReadOnly() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("request-comment-composer")
		ui.Column().Style(s.Width(s.Fill), s.Gap(7), s.Padding(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(theme.Radius+2)).Children(func() {
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.changeRequests.commentDraft in a *ui.Signal and pass it
			ui.TextArea(&a.changeRequests.commentDraft).
				Placeholder(tr("Write a comment using Markdown")).Label(tr("Add comment")).
				Style(s.Height(72))
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				navPrimaryButton(tr("Post comment")).
					Disabled(a.changeRequests.mutationBusy || strings.TrimSpace(a.changeRequests.commentDraft) == "").OnClick(func() {
					a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationComment, Body: a.changeRequests.commentDraft})
				})
			})
		})
	}
	if a.requestPartVisible(requestPartDiscussions) {
		a.changeRequestDiscussions(detail)
	}
}

// browserLink is a quiet text button that opens a page on the hosting site.
func (a *app) browserLink(label, address string) {
	iconTextButtonState(label, "Open in your browser", externalLinkIcon, false,
		address == "" || a.openExternalURL == nil, func() { a.openExternalURL(address) })
}

// underlinedLink is a short underlined word that opens a page in the browser,
// with the full description as its tooltip.
func (a *app) underlinedLink(label, tooltip, address string) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if address == "" || !ui.SafeToOpen(address) {
		ui.Text(label).Style(s.TextColor(s.Palette.TextMuted))
		return
	}
	recordedInput(ui.Link(label, address)).Tooltip(tooltip)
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
	c := ui.Current()
	theme := c.Theme()
	rank := func(check forge.Check) int {
		switch {
		case check.Status != "completed":
			return 1
		case check.Conclusion == "failure" || check.Conclusion == "timed_out" || check.Conclusion == "cancelled" || check.Conclusion == "action_required":
			return 0
		case check.Conclusion == "success":
			return 3
		}
		return 2
	}
	checks := slices.Clone(detail.Checks)
	sort.SliceStable(checks, func(i, j int) bool { return rank(checks[i]) < rank(checks[j]) })
	failed, running := 0, 0
	for _, check := range checks {
		switch rank(check) {
		case 0:
			failed++
		case 1:
			running++
		}
	}
	summary := trf("%d checks", len(checks))
	switch {
	case failed > 0:
		summary = trf("%d failing, %d total", failed, len(checks))
	case running > 0:
		summary = trf("%d running, %d total", running, len(checks))
	}
	ui.Text(summary).Style(s.TextColor(s.Palette.TextMuted))
	for i, check := range checks {
		check, i := check, i
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key(fmt.Sprintf("check:%d:%s", i, check.Name))
		color, label := s.Palette.TextMuted, check.Conclusion
		switch rank(check) {
		case 0:
			color = s.Palette.Danger
		case 1:
			color, label = s.Palette.Warning, strings.ReplaceAll(check.Status, "_", " ")
		case 3:
			color = s.Palette.Success
		}
		label = strings.ReplaceAll(label, "_", " ")
		card := navButtonBase().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(7, 10), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Radius(theme.Radius)).Tooltip(tr("Open check in browser")).
			Disabled(check.URL == "" || a.openExternalURL == nil)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if card.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			card.Background(s.Palette.SurfaceHover)
		}
		card.Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(check.Name).Style(s.SingleLine(true)).Tooltip(check.Name)
				if sub := strings.TrimSpace(check.Summary); sub != "" {
					ui.Text(sub).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true)).Tooltip(sub)
				} else if check.App != "" {
					ui.Text(check.App).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true))
				}
			})
			pill(label, color, nil)
			ui.Icon(externalLinkIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if card.Clicked() && check.URL != "" && a.openExternalURL != nil {
			a.openExternalURL(check.URL)
		}
	}
}

func (a *app) changeRequestCommits(detail forge.Detail) {
	c := ui.Current()
	theme := c.Theme()
	item, _ := a.selectedChangeRequest()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, scrollbarGutter(theme), 0, 0)).Children(func() {
		ui.Text(fmt.Sprintf("%d", len(detail.Commits))+" "+tr("Commits")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
		a.underlinedLink(tr("All"), tr("All commits in browser"), requestSectionURL(item, "commits"))
	})
	if len(detail.Commits) == 0 {
		ui.Text(tr("No commits reported")).Style(s.TextColor(s.Palette.TextMuted))
	}
	// The cards sit close together in their own column: the page's wide gap is
	// for its sections, and a long history would otherwise be mostly empty space.
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		for _, commit := range detail.Commits {
			commit := commit
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			c.Key("review-commit:" + commit.SHA)
			target := requestCommitURL(item, commit.SHA)
			card := navButtonBase().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(5, 10), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius)).Tooltip(tr("Open commit in browser")).
				Disabled(target == "" || a.openExternalURL == nil)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if card.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				card.Background(s.Palette.SurfaceHover)
			}
			card.Children(func() {
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(commit.Title).Style(s.SingleLine(true)).Tooltip(commit.Title)
					ui.Text(commit.Author).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
				})
				if len(commit.SHA) >= 8 {
					// TODO(mygo 1.0): .Font(a.settings.BufferFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(commit.SHA[:8]).Style(s.TextColor(s.Palette.TextMuted), s.Font(a.settings.BufferFont), s.FontSize(theme.FontSize-1))
				}
				ui.Icon(externalLinkIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if card.Clicked() && target != "" && a.openExternalURL != nil {
				a.openExternalURL(target)
			}
		}
	})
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

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// changeRequestFiles is the Changes tab as History shows a commit: the files on
// the left, the chosen file's diff beside them in the shared diff viewer, a
// divider between them to drag, and a button to fold the file list away.
// requestFileMenu is the right-click menu of a changed file: its path, its
// address on the hosting site, and the site itself.
func (a *app) requestFileMenu(m *ui.Menu, services ui.Services, item forge.ChangeRequest, file forge.ChangedFile) {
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
	c := ui.Current()
	theme := c.Theme()
	item, _ := a.selectedChangeRequest()
	if len(detail.Files) == 0 {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(8, 0)).Children(func() {
			ui.Text(tr("No changed files reported")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
			a.browserLink(tr("All changes in browser"), requestSectionURL(item, "changes"))
		})
		return
	}
	if a.changeRequests.filesWidth <= 0 {
		a.changeRequests.filesWidth = 290
	}
	_, chosen := a.requestChosenFile(detail)
	// A plain split: no drawn divider and no rail, only an invisible edge to
	// drag between the files and the diff.
	host := ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Padding(8, 0, 0, 0), s.Align(s.Stretch))
	// open eases between 0 (folded) and 1 (shown), like the other panes; it
	// starts at its target so a pane built folded or open does not animate.
	open := b2f(!a.changeRequests.filesCollapsed)
	if paneCollapseDuration > 0 {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		open = host.Animate("files-open", open, paneCollapseDuration)
	}
	files := func(width float32) {
		ui.Column().Style(s.Width(width), s.NoShrink(true), s.Gap(6), s.Padding(0, 4, 0, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Icon(folderIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("Changed files")).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
				ui.Badge(fmt.Sprintf("%d", len(detail.Files)))
				finderOpen := a.changeRequests.fileSearchOpen
				label, tip := "Find a file", "Search the changed files by path"
				if finderOpen {
					label, tip = "Close file finder", "Close the file search and show every file"
				}
				finder := compactIconButton(navButton("")).Label(tr(label)).Tooltip(tr(tip)).Checked(finderOpen)
				color := s.Palette.Text
				if finderOpen {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					finder.Background(s.Palette.Accent.Alpha(0.14))
					color = s.Palette.Accent
				}
				finder.Children(func() { ui.Icon(searchIcon).Style(s.FontSize(14), s.TextColor(color)) })
				// TODO(mygo 1.0): this handler changes a.changeRequests.fileSearchOpen, a.changeRequests.fileQuery, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				finder.OnClick(func() {
					a.changeRequests.fileSearchOpen = !finderOpen
					if !a.changeRequests.fileSearchOpen {
						a.changeRequests.fileQuery = ""
					}
				})
				flatIconButton("Collapse changed files", "Collapse changed files", paneExpandedIcon, 15, 3, false,
					func() { a.changeRequests.filesCollapsed = true })
			})
			query := strings.ToLower(strings.TrimSpace(a.changeRequests.fileQuery))
			shown := make([]int, 0, len(detail.Files))
			for i, entry := range detail.Files {
				if query == "" || strings.Contains(strings.ToLower(entry.Path+"\n"+entry.PreviousPath), query) {
					shown = append(shown, i)
				}
			}
			// The tab and the drawer can both be built in the frame the drawer
			// opens, and one handle may only bind one input per build.
			searchHandle := &a.changeRequests.fileSearch
			if maximized {
				searchHandle = &a.changeRequests.drawerSearch
			}
			if a.changeRequests.fileSearchOpen {
				input := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.Padding(4, 8), s.Background(s.Palette.
					Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border), s.Radius(theme.Radius))
				var edit ui.Element
				input.Children(func() {
					ui.Icon(searchIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.changeRequests.fileQuery in a *ui.Signal and pass it
					// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
					edit = recordedField(ui.TextInputBase(&a.changeRequests.fileQuery)).Style(s.Grow(1), s.MinWidth(0)).Bind(searchHandle).
						AutoFocus().Label(tr("Find a file")).Placeholder(tr("Find a file"))
					if strings.TrimSpace(a.changeRequests.fileQuery) != "" {
						ui.Textf("%d / %d", len(shown), len(detail.Files)).
							Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						flatIconButton("Clear file search", "Show every file", closeIcon, 11, 3, false,
							func() { a.changeRequests.fileQuery = "" })
					}
				})
				edit.OnTextKey(func(key ui.TextKey) bool {
					if key.Key == ui.KeyEscape && key.Mods == 0 {
						a.changeRequests.fileSearchOpen = false
						a.changeRequests.fileQuery = ""
						return true
					}
					return false
				})
			}
			if len(shown) == 0 {
				listSearchEmpty("No files match this filter")
				return
			}
			// Only the rows in view are built: a change of hundreds of files
			// would otherwise lay out all of them on every frame.
			fileList := &a.changeRequests.fileList
			if maximized {
				fileList = &a.changeRequests.drawerFileList
			}
			// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
			ui.List(fileList, len(shown)).Style(s.Grow(1)).Label(tr("Changed files")).Rows(func(r ui.ListRow) {
				c := r.Context
				i := shown[r.Index]
				entry := detail.Files[i]
				button := navButtonBase(c).Style(s.Width(s.Fill), s.Gap(7), s.Padding(5, 8), s.Align(s.Center), s.Radius(theme.Radius))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if i == chosen {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					button.Background(s.Palette.Accent.Alpha(0.16))
				} else if button.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					button.Background(s.Palette.SurfaceHover)
				}
				button.Children(func() {
					pill(c, fileStatusInitial(entry.Status), fileStatusColor(theme, entry.Status), nil)
					ui.Text(c, entry.Path).Style(s.Grow(1), s.SingleLine(true)).Tooltip(entry.Path)
					ui.Text(c, fmt.Sprintf("+%d", entry.Additions)).Style(s.TextColor(s.Palette.Success), s.FontSize(theme.FontSize-2))
					ui.Text(c, fmt.Sprintf("−%d", entry.Deletions)).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-2))
				})
				button.PopoverMenu(func(m *ui.Menu) { a.requestFileMenu(m, c.Services(), item, entry) })
				// TODO(mygo 1.0): this handler changes a.changeRequests.expandedFile, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				button.OnClick(func() {
					a.changeRequests.expandedFile = entry.Path
				})
			})
		})
	}
	const railWidth = 34
	host.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.changeRequests.filesCollapsed && open <= 0 || open > 0 && open < paneRailShowsBelow {
			// The folded file list leaves a slim rail with the way back; mid-slide
			// the rail is drawn at the shrinking width so it never pops in.
			width := float32(railWidth) + max(a.changeRequests.filesWidth-railWidth, 0)*open
			// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			rail := ui.Column().Style(s.Width(width), s.NoShrink(true), s.Align(s.Center), s.Padding(8, 0), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4))
			rail.Children(func() {
				flatIconButton("Expand changed files", "Expand changed files", paneCollapsedIcon, 15, 4, false,
					func() { a.changeRequests.filesCollapsed = false })
			})
			ui.Box().Style(s.Width(8), s.NoShrink(true))
		} else if open < 1 {
			width := float32(railWidth) + max(a.changeRequests.filesWidth-railWidth, 0)*open
			// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(width), s.NoShrink(true), s.Overflow(s.Clip)).Children(func() { files(a.changeRequests.filesWidth) })
			ui.Box().Style(s.Width(8), s.NoShrink(true))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if open >= 1 && !a.changeRequests.filesCollapsed {
			files(a.changeRequests.filesWidth)
			// A thin line, drawn in the middle of a wider edge that takes the drag.
			edge := ui.Column().Style(s.Width(10), s.NoShrink(true), s.Align(s.Center), s.Cursor(s.CursorResizeEW)).Label(tr("Drag to resize"))
			line := s.Palette.Border
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if edge.Hovered() {
				line = s.Palette.Accent
			}
			edge.Children(func() {
				ui.Box().Style(s.Width(1), s.Grow(1), s.Background(line))
			})
			// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
			if dx, _, held := edge.Dragged(); held && dx != 0 {
				a.changeRequests.filesWidth = min(max(a.changeRequests.filesWidth+dx, 180), 560)
			}
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Padding(0, 0, 0, 4)).Children(func() {
			a.requestDiffPane(detail, maximized)
		})
	})
}

// requestDiffPane is the chosen file's header and diff, shared by the Changes
// tab and its whole-window view.
func (a *app) requestDiffPane(detail forge.Detail, maximized bool) {
	c := ui.Current()
	theme := c.Theme()
	item, _ := a.selectedChangeRequest()
	file, _ := a.requestChosenFile(detail)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(file.Path).Style(s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true)).Tooltip(file.Path)
		if file.Status != "" {
			pill(file.Status, fileStatusColor(theme, file.Status), nil)
		}
		a.diffLayoutButton()
		a.diffWrapButton()
		if !maximized {
			iconButton("Expand diff", "Open the changes in a drawer", expandIcon, false,
				func() { a.changeRequests.diffMax = true })
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if file.Patch == "" || file.Truncated {
		note := tr("The diff is too large or not provided here.")
		if file.Patch == "" && !file.Truncated {
			note = tr("No text diff here (binary, renamed or empty).")
		}
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
			ui.Text(note).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			a.browserLink(tr("View in browser"), requestFileURL(item, file.Path))
		})
		if file.Patch == "" {
			return
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if state := a.requestDiffState(item, file); state != nil {
		if file.Truncated {
			ui.Text(tr("This diff is shortened.")).Style(s.TextColor(s.Palette.Warning), s.FontSize(theme.FontSize-1))
		}
		editor.DiffView(state).Grow(1)
	} else if a.changeRequests.diffErr != "" {
		ui.Text(a.changeRequests.diffErr).Style(s.TextColor(s.Palette.Danger))
	}
}

// requestDiffFullscreen is the drawer for a request's changes, as the file
// history has one: files and diff side by side, an outward edge to drag, and a
// click on the dimmed page, Escape or the buttons to close it.
func (a *app) requestDiffFullscreen(overlayTopInset float32) {
	c := ui.Current()
	detail := a.changeRequests.detail
	item, hasItem := a.selectedChangeRequest()
	if !a.changeRequests.diffMax || detail == nil || len(detail.Files) == 0 || !hasItem || a.workspaceTab != sectionPullRequests {
		a.changeRequests.diffMax = false
		return
	}
	theme := c.Theme()
	closeDrawer := func() { a.changeRequests.diffMax = false }
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(overlayTopInset), s.Right(0), s.Bottom(0), s.Background(s.RGBA(0, 0, 0, 0.3))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			width := &a.changeRequests.drawerWidth
			if *width < 30 {
				*width = 88
			}
			*width = min(*width, 98)
			// TODO(mygo 1.0): .WidthPercent(100 - *width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(s.Percent(100-*width))).
				Tooltip(tr("Close the changes")).OnClick(closeDrawer)
			// TODO(mygo 1.0): .WidthPercent(*width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Width(s.Percent(*width)), s.Padding(islandGap/2), s.Gap(0), s.Background(islandBackdrop(theme))).
				Role(ui.RoleDialog).Label(tr("Changed files")).Children(func() {
				islandCard(ui.Column().Style(s.Gap(5), s.Padding(10, 12))).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						iconButton("Close the changes", "Escape", chevronLeftIcon, false, closeDrawer)
						ui.Icon(diffSplitIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
						ui.Textf("%s #%d", changeRequestKind(item.Provider), item.Number).Style(s.FontSize(16), s.FontWeight(s.Bold))
						a.requestTitle(item.Title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(item.Title)
						ui.Badge(fmt.Sprintf("%d %s", len(detail.Files), tr("Changed files")))
						iconButton("Close the changes", "Escape", closeIcon, false, closeDrawer)
					})
				})
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
					a.changeRequestFiles(*detail, true)
				})
			})
			// TODO(mygo 1.0): .LeftPercent(100 - *width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			handle := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(s.Percent(100-*width)), s.Width(10), s.Cursor(s.CursorResizeEW)).Translate(-5, 0).Label(tr("Drag to resize"))
			// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
			if dx, _, held := handle.Dragged(); held && dx != 0 {
				if total := back.Bounds().W; total > 0 {
					*width = min(max(*width-dx*100/total, 30), 98)
				}
			}
			back.OverlayShortcut(0, ui.KeyEscape, func() {
				closeDrawer()
			})
		})
	})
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
	a.urlAvatar(name, avatarURL, size)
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
	c := ui.Current()
	theme := c.Theme()
	entries := a.requestActivityEntries(detail)
	ui.Text(tr("Activity")).Style(s.FontSize(theme.FontSize+4), s.FontWeight(s.Bold))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(entries) == 0 {
		ui.Text(tr("No discussions yet")).Style(s.TextColor(s.Palette.TextMuted))
		return
	}
	// No gap between entries, so the timeline line stays unbroken.
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		for i, entry := range entries {
			entry, first, last := entry, i == 0, i == len(entries)-1
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			c.Key("review-activity:" + entry.ID)
			if entry.System {
				a.activityEvent(detail, entry, first, last)
			} else {
				a.activityThread(detail, entry, first, last)
			}
		}
	})
}

// timelineRow draws one entry beside the timeline's vertical line. node is the
// marker on the line; content fills the rest.
func timelineRow(size float32, first, last bool, node, content func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
		// Both are absolute and the marker comes last, so it is painted over
		// the line; an opaque backing hides the line behind it.
		// The line runs from the first marker's centre to the last's.
		center := size / 2
		if size < 12 {
			center = 9.5
		}
		line := ui.Box().Style(s.Position(s.Absolute), s.Left(13.5), s.Width(1), s.Background(s.Palette.Border))
		if first {
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			line.Top(center)
		} else {
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			line.Top(0)
		}
		if last {
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			line.Height(max(center-line0(first, center), 0))
		} else {
			// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
			line.Bottom(0)
		}
		// size is the marker's width, so it can be centered on the line by hand.
		ui.Column().Style(s.Position(s.Absolute), s.Left((28-size)/2), s.Top(0), s.Width(size)).Children(node)
		ui.Box().Style(s.Width(28), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Padding(0, 0, 14, 0)).Children(content)
	})
}

func (a *app) activityEvent(detail forge.Detail, note forge.Discussion, isFirst, last bool) {
	c := ui.Current()
	first, rest, _ := strings.Cut(strings.TrimSpace(htmlNoteToMarkdown(note.Body)), "\n")
	first = strings.ReplaceAll(first, "**", "")
	approved := strings.HasPrefix(first, "approved this merge request")
	markerSize := float32(9)
	if approved {
		markerSize = 22
	}
	timelineRow(markerSize, isFirst, last, func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if approved {
			ui.Box().Style(s.Width(22), s.Height(22), s.Radius(11), s.Background(s.Palette.Background), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .Background(s.Palette.Success.Alpha(0.2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(22), s.Height(22), s.Radius(11), s.Background(s.Palette.Success.Alpha(0.2))).PassThrough(true)
				ui.Icon(checkCircleIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Success))
			})
			return
		}
		ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.Margin(5, 0, 0, 0), s.Background(s.Palette.TextMuted), s.BorderWidth(2), s.BorderColor(s.Palette.Background))
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ui.Text(note.Author).Style(s.FontWeight(s.Bold))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ids := activityLabelIDs.FindAllStringSubmatch(first, -1); len(ids) > 0 && activityLabelNote.MatchString(first) {
				verb, _, _ := strings.Cut(first, " ")
				ui.Text(verb).Style(s.TextColor(s.Palette.TextMuted))
				for _, id := range ids {
					number, _ := strconv.ParseInt(id[1], 10, 64)
					name := detail.LabelNames[number]
					if name == "" {
						name = "~" + id[1]
					}
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					c.Key("event-label:" + name)
					a.requestLabel(name)
				}
				ui.Text(tr("label")).Style(s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Text(first).Style(s.TextColor(s.Palette.TextMuted), s.MinWidth(0)).Selectable()
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if age := relativeTime(note.CreatedAt); age != "" {
				ui.Text(age).Style(s.TextColor(s.Palette.TextMuted)).Tooltip(requestTime(note.CreatedAt))
			}
		})
		if strings.TrimSpace(rest) != "" {
			a.requestMarkdown("event:"+note.ID, rest)
		}
	})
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
	c := ui.Current()
	theme := c.Theme()
	onDiff := d.Path != ""
	timelineRow(28, first, last, func() {
		a.personAvatar(d.Author, d.AuthorAvatar, 28)
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(theme.Radius+2), s.Overflow(s.Clip)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(10, 12)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Text(d.Author).Style(s.FontWeight(s.Bold))
					if onDiff {
						where := tr("the diff")
						if d.Outdated {
							where = tr("an old version of the diff")
						}
						ui.Text(tr("started a thread on")).Style(s.TextColor(s.Palette.TextMuted))
						ui.Text(where).Style(s.FontWeight(s.Bold))
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if age := relativeTime(d.CreatedAt); age != "" {
						ui.Text(age).Style(s.TextColor(s.Palette.TextMuted)).Tooltip(requestTime(d.CreatedAt))
					}
					if d.State != "" {
						pill(d.State, decisionColor(d.State), nil)
					}
				})
				if d.Resolved {
					line := tr("Resolved")
					if age := relativeTime(d.ResolvedAt); age != "" {
						line += " " + age
					}
					if d.ResolvedBy != "" {
						line += " " + tr("by") + " " + d.ResolvedBy
					}
					ui.Text(line).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
				}
			})
			open := onDiff && len(d.Replies) > 0 || onDiff && d.Resolved
			if open {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				c.Key("thread-toggle:" + d.ID)
				shown := a.threadOpen(d)
				toggle := navButtonBase().Style(s.Width(s.Fill), s.Justify(s.Start), s.Gap(8), s.Padding(8, 12), s.Align(s.Center), s.Background(s.Palette.Surface))
				toggle.Children(func() {
					icon := chevronRightIcon
					if shown {
						icon = chevronDownIcon
					}
					ui.Icon(icon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					switch {
					case shown:
						ui.Text(tr("Collapse replies")).Style(s.TextColor(s.Palette.Accent))
					case len(d.Replies) > 0:
						last := d.Replies[len(d.Replies)-1]
						noun := tr("reply")
						if len(d.Replies) != 1 {
							noun = tr("replies")
						}
						ui.Textf("%d %s", len(d.Replies), noun).Style(s.TextColor(s.Palette.Accent))
						ui.Text(tr("Last reply by") + " " + last.Author + " " + relativeTime(last.CreatedAt)).Style(s.TextColor(s.Palette.TextMuted))
					default:
						ui.Text(tr("Show comment")).Style(s.TextColor(s.Palette.Accent))
					}
				})
				// TODO(mygo 1.0): this handler changes a.changeRequests.threadFlip, a.changeRequests.threadFlip[d.ID], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				toggle.OnClick(func() {
					if a.changeRequests.threadFlip == nil {
						a.changeRequests.threadFlip = map[string]bool{}
					}
					a.changeRequests.threadFlip[d.ID] = !a.changeRequests.threadFlip[d.ID]
				})
				if !shown {
					return
				}
			}
			if onDiff {
				a.discussionSnippet(detail, d)
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12)).Children(func() {
				if strings.TrimSpace(d.Body) != "" {
					a.requestMarkdown("discussion:"+d.ID, d.Body)
				}
				for _, reply := range d.Replies {
					reply := reply
					c.Key("review-reply:" + reply.ID)
					// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Padding(8, 10), s.Background(s.Palette.Surface.Alpha(0.5)), s.Radius(theme.Radius)).Children(func() {
						a.personAvatar(reply.Author, reply.AuthorAvatar, 24)
						ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Text(reply.Author).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
								ui.Text(relativeTime(reply.CreatedAt)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1)).Tooltip(requestTime(reply.CreatedAt))
							})
							a.requestMarkdown("reply:"+reply.ID, reply.Body)
						})
					})
				}
				a.discussionActions(d)
			})
		})
	})
}

// discussionActions are the write controls under a thread: resolve, reply and
// the reply box. A read-only token has none of them.
func (a *app) discussionActions(d forge.Discussion) {
	c := ui.Current()
	if a.requestReadOnly() {
		return
	}
	ui.Row().Style(s.Gap(7)).Children(func() {
		if d.Resolvable {
			label := tr("Resolve")
			if d.Resolved {
				label = tr("Reopen")
			}
			navButton(label).Disabled(a.changeRequests.mutationBusy).OnClick(func() {
				a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationResolve, Discussion: d, Resolved: !d.Resolved})
			})
		}
		// TODO(mygo 1.0): this handler changes a.changeRequests.replyFor, a.changeRequests.replyDraft, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		navButton(tr("Reply")).Disabled(a.changeRequests.mutationBusy).OnClick(func() {
			a.changeRequests.replyFor = d.ID
			a.changeRequests.replyDraft = ""
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.changeRequests.replyFor == d.ID {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("discussion-reply-composer:" + d.ID)
		ui.Column().Style(s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.changeRequests.replyDraft in a *ui.Signal and pass it
			ui.TextArea(&a.changeRequests.replyDraft).
				Placeholder(tr("Write a reply using Markdown")).Label(tr("Reply to discussion")).
				Style(s.Height(64)).AutoFocus()
			ui.Row().Style(s.Justify(s.End), s.Gap(7)).Children(func() {
				navButton(tr("Cancel")).Disabled(a.changeRequests.mutationBusy).OnClick(func() {
					a.changeRequests.replyFor = ""
					a.changeRequests.replyDraft = ""
				})
				navPrimaryButton(tr("Reply")).
					Disabled(a.changeRequests.mutationBusy || strings.TrimSpace(a.changeRequests.replyDraft) == "").OnClick(func() {
					a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationReply, Body: a.changeRequests.replyDraft, Discussion: d})
				})
			})
		})
	}
}

// discussionSnippet shows the lines of the diff the thread is about: the file,
// then a few lines of its patch ending at the commented line.
func (a *app) discussionSnippet(detail forge.Detail, d forge.Discussion) {
	c := ui.Current()
	theme := c.Theme()
	var patch string
	for _, file := range detail.Files {
		if file.Path == d.Path || file.PreviousPath == d.Path {
			patch = file.Patch
			break
		}
	}
	lines := parseReviewPatch(patch)
	target := -1
	for i, line := range lines {
		if d.Line > 0 && (d.OldSide && line.oldLine == d.Line && line.kind != '+' || !d.OldSide && line.newLine == d.Line && line.kind != '-') {
			target = i
			break
		}
	}
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Text(d.Path).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1), s.Padding(8, 12), s.Background(s.Palette.Surface)).Selectable()
		if target < 0 {
			return
		}
		from := max(target-4, 0)
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for i := from; i <= target; i++ {
				line := lines[i]
				if line.kind == '@' {
					continue
				}
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				c.Key(fmt.Sprintf("snippet:%s:%d", d.ID, i))
				background := s.Color{}
				switch line.kind {
				case '+':
					background = s.Palette.Success.Alpha(0.12)
				case '-':
					background = s.Palette.Danger.Alpha(0.12)
				}
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Padding(1, 8), s.Background(background)).Children(func() {
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, number := range []int{line.oldLine, line.newLine} {
						// TODO(mygo 1.0): .Font(a.settings.BufferFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .FontSize(float32(a.settings.BufferFontSize)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(patchLineNumber(number)).Style(s.Width(34), s.NoShrink(true), s.SingleLine(true), s.TextAlign(s.End), s.TextColor(s.Palette.
							TextMuted), s.Font(a.settings.BufferFont), s.FontSize(float32(a.settings.BufferFontSize)))
					}
					// TODO(mygo 1.0): .Font(a.settings.BufferFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .FontSize(float32(a.settings.BufferFontSize)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(line.text).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Font(a.settings.BufferFont), s.FontSize(float32(a.settings.BufferFontSize)))
				})
			}
		})
	})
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
	c := ui.Current()
	item, selected := a.selectedChangeRequest()
	canComment := selected && detail.HeadSHA != "" && !a.requestReadOnly()
	if item.Provider == forge.GitLab {
		canComment = canComment && detail.BaseSHA != "" && detail.StartSHA != ""
	}
	ui.Column().Style(s.Padding(6), s.Background(s.Palette.Surface)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for index, line := range parseReviewPatch(file.Patch) {
			line := line
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			c.Key(fmt.Sprintf("patch-line:%s:%d", file.Path, index))
			background := s.Color{}
			switch line.kind {
			case '+':
				background = s.Palette.Success.Alpha(0.10)
			case '-':
				background = s.Palette.Danger.Alpha(0.10)
			}
			button := navButtonBase().Style(s.Width(s.Fill), s.Padding(2, 5), s.Background(background)).Children(func() {
				// TODO(mygo 1.0): .Font(a.settings.BufferFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontSize(float32(a.settings.BufferFontSize)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%4s %4s", patchLineNumber(line.oldLine), patchLineNumber(line.newLine)).
					Style(s.Width(74), s.NoShrink(true), s.TextColor(s.Palette.TextMuted), s.Font(a.settings.BufferFont), s.FontSize(float32(a.settings.BufferFontSize)))
				// TODO(mygo 1.0): .Font(a.settings.BufferFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontSize(float32(a.settings.BufferFontSize)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line.text).Style(s.Grow(1), s.Font(a.settings.BufferFont), s.FontSize(float32(a.settings.BufferFontSize))).Selectable()
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if button.Clicked() && canComment && (line.oldLine > 0 || line.newLine > 0) {
				a.changeRequests.lineTarget = &forge.LineTarget{
					Path: file.Path, PreviousPath: file.PreviousPath, OldLine: line.oldLine, NewLine: line.newLine,
					BaseSHA: detail.BaseSHA, StartSHA: detail.StartSHA, HeadSHA: detail.HeadSHA,
				}
				a.changeRequests.lineDraft = ""
			}
			target := a.changeRequests.lineTarget
			if target != nil && target.Path == file.Path && target.OldLine == line.oldLine && target.NewLine == line.newLine {
				c.Key(fmt.Sprintf("line-comment:%s:%d:%d", file.Path, line.oldLine, line.newLine))
				ui.Column().Style(s.Gap(6), s.Margin(3, 6, 6, 82)).Children(func() {
					// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.changeRequests.lineDraft in a *ui.Signal and pass it
					ui.TextArea(&a.changeRequests.lineDraft).
						Placeholder(tr("Write a line comment using Markdown")).Label(tr("Comment on line")).
						Style(s.Height(64)).AutoFocus()
					ui.Row().Style(s.Justify(s.End), s.Gap(7)).Children(func() {
						// TODO(mygo 1.0): this handler changes a.changeRequests.lineTarget, a.changeRequests.lineDraft, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						navButton(tr("Cancel")).Disabled(a.changeRequests.mutationBusy).OnClick(func() {
							a.changeRequests.lineTarget = nil
							a.changeRequests.lineDraft = ""
						})
						navPrimaryButton(tr("Post line comment")).
							Disabled(a.changeRequests.mutationBusy || strings.TrimSpace(a.changeRequests.lineDraft) == "").OnClick(func() {
							a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationLineComment, Body: a.changeRequests.lineDraft, Line: *target})
						})
					})
				})
			}
		}
	})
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
	c := ui.Current()
	var style forge.LabelStyle
	if detail := a.changeRequests.detail; detail != nil {
		style = detail.Side.Labels[name]
	}
	fill, ok := requestColor(style.Color)
	if !ok {
		labelPill(name)
		return
	}
	text, hasText := requestColor(style.TextColor)
	if !hasText {
		text = s.Palette.AccentText
	}
	size := c.Theme().FontSize - 2
	scope, value, scoped := strings.Cut(name, "::")
	if !scoped || scope == "" || value == "" {
		// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Radius(9), s.Padding(1, 8), s.Background(fill)).Children(func() {
			// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(name).Style(s.FontWeight(s.Bold), s.FontSize(size), s.SingleLine(true), s.TextColor(text))
		})
		return
	}
	// TODO(mygo 1.0): .Border(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Radius(9), s.BorderWidth(1), s.BorderColor(fill), s.Overflow(s.Clip)).Children(func() {
		// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Padding(1, 7), s.Background(fill)).Children(func() {
			// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(scope).Style(s.FontWeight(s.Bold), s.FontSize(size), s.SingleLine(true), s.TextColor(text))
		})
		ui.Box().Style(s.Padding(1, 7), s.Background(s.Palette.Surface)).Children(func() {
			// TODO(mygo 1.0): .FontSize(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(value).Style(s.FontWeight(s.Bold), s.FontSize(size), s.SingleLine(true), s.TextColor(s.Palette.Text))
		})
	})
}

// changeRequestSidebar is the column beside the Overview: assignees, reviewers
// with their approvals, labels, milestone, time and participants.
func (a *app) changeRequestSidebar(detail forge.Detail) {
	c := ui.Current()
	theme := c.Theme()
	side := detail.Side
	section := func(title string, body func()) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(7), s.Padding(0, 0, 12, 0)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Bold))
			body()
		})
	}
	none := func() { ui.Text(tr("None")).Style(s.TextColor(s.Palette.TextMuted)) }
	person := func(p forge.Person, trailing func()) {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("side-person:" + p.Username)
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			a.personAvatar(p.Username, p.Avatar, 24)
			name := p.Name
			if name == "" {
				name = p.Username
			}
			ui.Text(name).Style(s.SingleLine(true), s.Grow(1)).Tooltip("@" + p.Username)
			if trailing != nil {
				trailing()
			}
		})
	}
	ui.Column().Style(s.Width(250), s.NoShrink(true), s.Gap(10), s.Padding(0, 18, 0, 14)).Children(func() {
		section(tr("Assignee"), func() {
			if len(side.Assignees) == 0 {
				none()
			}
			for _, p := range side.Assignees {
				person(p, nil)
			}
		})
		ui.Divider()
		section(fmt.Sprintf("%d %s", len(side.Reviewers), tr("Reviewers")), func() {
			if side.ApprovalsLeft == 0 {
				ui.Text(tr("All required approvals given")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
			}
			if len(side.Reviewers) == 0 {
				none()
			}
			for _, r := range side.Reviewers {
				r := r
				person(r.Person, func() {
					if r.Approved {
						ui.Icon(checkCircleIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Success)).Tooltip(tr("Approved"))
					} else {
						ui.Box().Style(s.Width(14), s.Height(14), s.Radius(7), s.BorderWidth(1), s.BorderColor(s.Palette.TextMuted)).Tooltip(tr("Not approved yet"))
					}
				})
			}
		})
		ui.Divider()
		section(tr("Labels"), func() {
			item, _ := a.selectedChangeRequest()
			if len(item.Labels) == 0 {
				none()
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
				for _, label := range item.Labels {
					c.Key("side-label:" + label)
					a.requestLabel(label)
				}
			})
		})
		ui.Divider()
		section(tr("Milestone"), func() {
			if side.Milestone == "" {
				none()
				return
			}
			ui.Text(side.Milestone)
		})
		if side.TimeSpent != "" || side.TimeEstimate != "" {
			ui.Divider()
			section(tr("Time tracking"), func() {
				if side.TimeSpent != "" {
					ui.Text(tr("Spent") + ": " + side.TimeSpent)
				}
				if side.TimeEstimate != "" {
					ui.Text(tr("Estimate") + ": " + side.TimeEstimate).Style(s.TextColor(s.Palette.TextMuted))
				}
			})
		}
		if len(side.Participants) > 0 {
			ui.Divider()
			section(fmt.Sprintf("%d %s", len(side.Participants), tr("Participants")), func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
					for _, p := range side.Participants {
						c.Key("participant:" + p.Username)
						ui.Row().Tooltip(p.Name + " (@" + p.Username + ")").Children(func() {
							a.personAvatar(p.Username, p.Avatar, 24)
						})
					}
				})
			})
		}
	})
}

// chooseChangeRequestRow makes the request on index the chosen one and reads
// its details, unless it already is.
func (a *app) chooseChangeRequestRow(index int) {
	if a.changeRequests.selected != index {
		a.changeRequests.selected = index
		a.loadSelectedChangeRequestDetail(false)
	}
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// changeRequestRowMenu is the context menu of one listed request. Everything in
// it reads or copies; nothing changes the request on the hosting site.
func (a *app) changeRequestRowMenu(m *ui.Menu, index int, services ui.Services) {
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
			a.chooseChangeRequestFilter()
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

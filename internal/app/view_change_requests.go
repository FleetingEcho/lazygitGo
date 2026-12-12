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

// changeRequestDefaultListWidth leaves room for the state tabs, their large
// totals, and the search field without widening every other workspace list.
const changeRequestDefaultListWidth = float32(480)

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
	listWidth     float32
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
	// wholeFiles holds the whole-file patches read from the host.
	wholeFiles map[string]string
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
	a.changeRequests.wholeFiles = nil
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
func (a *app) requestNumberPill(item forge.ChangeRequest, color func() s.Color) {
	label := fmt.Sprintf("#%d", item.Number)
	if item.URL == "" || !ui.SafeToOpen(item.URL) || a.openExternalURL == nil {
		requestRowPill(label, color, nil)
		return
	}
	button := navButtonBase().Style(s.Padding(0), s.NoShrink(true), s.Radius(9)).
		Label(label).Tooltip(tr("Open this request in your browser"))
	button.OnClick(handler(func() { a.openExternalURL(item.URL) }))
	button.Children(func() { requestRowPill(label, color, nil) })
}

// requestRowPill is pill for a list row, whose colour follows the choice.
func requestRowPill(text string, color func() s.Color, icon *ui.SVG) {
	tint := restyled(func(t *ui.Theme) s.Attr { return s.TextColor(color()) })
	ui.Row().Style(s.Align(s.Center), s.Gap(3), s.Padding(0, 7), s.NoShrink(true), s.Radius(9),
		restyled(func(t *ui.Theme) s.Attr {
			c := t.Resolve(color())
			return s.Of(s.Background(c.Alpha(0.16)), s.BorderWidth(1), s.BorderColor(c.Alpha(0.5)))
		})).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.FontSize(11), tint)
		}
		ui.Text(text).Style(s.FontWeight(s.Bold), s.SingleLine(true), smallText(2), tint)
	})
}

// requestRowChip is monoChip for a list row, whose colour follows the choice.
func (a *app) requestRowChip(name string, color func() s.Color) {
	ui.Row().Style(s.Align(s.Center), s.Padding(0, 6), s.Shrink(1), s.MinWidth(0),
		restyled(func(t *ui.Theme) s.Attr {
			c := t.Resolve(color())
			return s.Of(s.Background(c.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(c.Alpha(0.35)), s.Radius(t.Radius))
		})).Children(func() {
		ui.Text(name).Style(s.SingleLine(true), s.Shrink(1), s.MinWidth(0), smallText(3),
			restyled(func(*ui.Theme) s.Attr {
				return s.Of(s.TextColor(color()), s.Font(a.settings.BufferFont))
			}))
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
	case errors.Is(err, repository.ErrPullRequestSetup), unsupportedHost(err):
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

// unsupportedHost reports a repository whose remotes no hosting service is set
// up for.
func unsupportedHost(err error) bool {
	return strings.Contains(err.Error(), "pull request actions support")
}

// changeRequestErrorMessage turns "cannot tell the provider" into what to do
// about it; any other failure keeps its own (redacted) text.
func changeRequestErrorMessage(err error) string {
	if unsupportedHost(err) {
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
	if !ok || a.session == nil || !a.canMutateGitWorkspace() || a.changeRequests.mutationBusy {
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
		remoteProvider, remoteProject := a.requestRemoteProject(remote, account, bound)
		if remoteProject == "" {
			continue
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

func (a *app) requestRemoteProject(remote repository.Remote, account hostingAccount, bound bool) (string, string) {
	web := a.remoteWebAddress(remote)
	parsed, err := url.Parse(web)
	if err != nil || !strings.Contains(strings.Trim(parsed.Path, "/"), "/") {
		return "", ""
	}
	parsed.Path = remoteWebRepositoryPath(parsed.Path)
	parsed.RawPath, parsed.RawQuery, parsed.Fragment = "", "", ""
	parsed.ForceQuery = false
	remoteProject := parsed.String()
	var remoteProvider string
	if bound {
		host := strings.ToLower(parsed.Hostname())
		if host != hostingHostname(account.URL) && !slices.Contains(account.Aliases, host) {
			return "", ""
		}
		remoteProject, err = url.JoinPath(account.URL, parsed.EscapedPath())
		if err != nil {
			return "", ""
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
			return "", ""
		}
	}
	return remoteProvider, remoteProject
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
	template := a.requestIssueLink()
	var matches [][]int
	if template != "" {
		matches = titleIssuePattern.FindAllStringSubmatchIndex(title, -1)
	}
	if len(matches) == 0 {
		return ui.Text(title)
	}
	return ui.RichText(func() {
		done := 0
		for _, m := range matches {
			from, to := m[4], m[5]
			address, ok := issueAddress(template, title[m[6]:m[7]])
			if !ok {
				continue
			}
			ui.Text(title[done:from])
			ui.Link(title[from:to], "").Tooltip(address).OnClick(handler(func() { a.openRequestLink(address) }))
			done = to
		}
		ui.Text(title[done:])
	})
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
func (a *app) requestMarkdown(text string) {
	ui.DynamicOn(live(func() bool { return a.changeRequests.rawMarkdown }), func(raw bool) {
		if raw {
			ui.Text(text).Selectable().Style(restyled(func(*ui.Theme) s.Attr {
				return s.Of(s.Font(a.settings.BufferFont), s.FontSize(float32(a.settings.BufferFontSize)))
			}))
			return
		}
		a.changeRequests.md.OnLink = a.openRequestLink
		markdown.View(linkIssueNumbers(text, a.requestIssueLink()), &a.changeRequests.md)
	})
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
	a.collapsibleContentPaneSplit(&a.changeRequests.listWidth, &a.workspacePaneCollapsed[sectionPullRequests],
		"Expand list pane", a.changeRequestListPane, a.changeRequestDetailPane)
}

func (a *app) changeRequestListPane() {
	cr := &a.changeRequests
	muted := s.TextColor(s.Palette.TextMuted)
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Icon(pullRequestIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			ui.Text(tr("Pull Request")).Style(s.FontWeight(s.Bold))
			ui.Show(liveBool(func() bool { return len(cr.items) > 0 }), func() {
				changeRequestCountBadge(func() (int, bool) { return len(cr.items), cr.more })
			})
			ui.Box().Style(s.Grow(1))
			listRefreshButton(listRefresh{label: "Refresh pull requests", tooltip: "Reload pull and merge requests from the server",
				busy: func() bool { return cr.loading }, run: a.refreshChangeRequests})
			if a.jjMode() {
				flatIconButton("New pull request", "Open the page that creates a pull or merge request", plusIcon, 14, 3,
					func() bool { return a.actionBusy || a.openExternalURL == nil }, a.openJJRequestForm)
			} else if a.canMutateGitWorkspace() {
				a.requestPageButton("New pull request", "Open the page that creates a pull or merge request", plusIcon,
					func() string { create, _ := a.changeRequestToolbarURLs(); return create })
			}
			a.requestPageButton("Issues", "Open this project's issues in your browser", issueIcon,
				func() string { _, issues := a.changeRequestToolbarURLs(); return issues })
			flatIconButton("Connect host", "Set the server address and access token", settingsIcon, 14, 3,
				nil, a.openHostingAccess)
			commitFilterButton("Filter by author, branch, label or date",
				func() bool { return cr.filters.active() > 0 }, a.openChangeRequestFilters)
			paneCollapseButton(&a.workspacePaneCollapsed[sectionPullRequests], "Collapse list pane")
		})
		project := ui.NewMemo(live(a.changeRequestProjectLabel))
		ui.Show(func() bool { return project.Get() != "" }, func() {
			ui.Text(project).Style(muted, smallText(1), s.SingleLine(true)).Tooltip(project)
		})
		a.changeRequestStateTabs()
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			// Emptying the box (backspace or the clear button) drops the
			// search at once, without waiting for Enter.
			query := bindFunc(func() string { return cr.search }, func(v string) {
				cr.search = v
				if strings.TrimSpace(v) == "" && cr.searchApplied != "" {
					a.chooseChangeRequestFilter()
				}
			})
			input := ui.SearchField(query).
				Placeholder(tr("Search title or description, or @user for an author, then press Enter")).
				OnSubmit(handler(a.searchChangeRequests))
			recordedField(input.Element).Label(tr("Search pull requests")).Style(s.Grow(1))
			iconButton("Recent searches", "Show your recent searches", historyIcon, nil, a.openRequestSearches)
		})
		a.requestSearchBadges()
		ui.DynamicOn(live(a.changeRequestListState), func(state requestListState) {
			a.changeRequestListBody(state)
		})
	})
}

// requestPageButton opens a page of the hosting site, and rests while the
// repository gives no address for it.
func (a *app) requestPageButton(label, tooltip string, icon *ui.SVG, address func() string) {
	flatIconButton(label, tooltip, icon, 14, 3,
		func() bool { return address() == "" || a.openExternalURL == nil },
		func() {
			if target := address(); target != "" && a.openExternalURL != nil {
				a.openExternalURL(target)
			}
		})
}

// changeRequestStateTabs is the row of state tabs, each with its number once
// known. The tabs stay as their numbers change, so one keeps the focus.
func (a *app) changeRequestStateTabs() {
	selected := bindFunc(func() int { return a.changeRequests.filter }, func(v int) {
		a.changeRequests.filter = v
		a.chooseChangeRequestFilter()
	})
	tabs := ui.TabsBase(selected)
	recordedInput(tabs.List).Label(tr("Request state"))
	tabs.List.Style(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Gap(4), s.NoShrink(true))
	tabs.List.Children(func() {
		for i, entry := range changeRequestFilters {
			label := live(func() string { return a.changeRequestTabLabel(entry.filter, tr(entry.label)) })
			tab := tabs.Tab().Label(label)
			tab.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(8, 12), s.Radius(6), s.NoShrink(true),
				s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)),
				s.Checked(s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold)))
			tab.Draw(func(p *ui.Painter, r ui.Rect) {
				if selected.Peek() == i {
					p.Fill(ui.Rect{X: r.X + 6, Y: r.Y + r.H - 2, W: r.W - 12, H: 2}, s.Palette.Accent, 1)
				}
			})
			tab.Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
		}
	})
}

// requestListState says which of its faces the list pane shows.
type requestListState struct {
	kind       int // requestListLoading and below
	title      string
	notApplied bool
}

const (
	requestListLoading = iota
	requestListFailed
	requestListEmpty
	requestListShown
)

func (a *app) changeRequestListState() requestListState {
	cr := &a.changeRequests
	switch {
	case cr.loading && len(cr.items) == 0:
		return requestListState{kind: requestListLoading}
	case cr.err != "":
		return requestListState{kind: requestListFailed, title: cr.errorTitle, notApplied: a.hostingNotApplied()}
	case cr.loaded && len(cr.items) == 0:
		return requestListState{kind: requestListEmpty}
	}
	return requestListState{kind: requestListShown}
}

func (a *app) changeRequestListBody(state requestListState) {
	cr := &a.changeRequests
	muted := s.TextColor(s.Palette.TextMuted)
	switch state.kind {
	case requestListLoading:
		loadingPane("Fetching", "Fetching…")
		return
	case requestListFailed:
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
			title := state.title
			guidance := "Check your Git hosting settings, then click Refresh to try again."
			buttonLabel := "Git hosting settings"
			if state.notApplied {
				title = "Git hosting is turned off"
				guidance = "Select a Git hosting configuration for this repository to see its pull requests."
				buttonLabel = "Set up configuration"
			}
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center))
			ui.Text(tr(guidance)).Style(muted, s.TextAlign(s.Center))
			navButton(tr(buttonLabel)).OnClick(handler(a.openHostingAccess))
		})
		return
	case requestListEmpty:
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(live(func() string {
				if changeRequestFilters[cr.filter].filter == forge.FilterOpen &&
					cr.searchApplied == "" && cr.filters.active() == 0 {
					return tr("Connected · No open pull requests")
				}
				return tr("Connected · No matching pull requests")
			})).Style(muted, s.TextAlign(s.Center))
		})
		return
	}
	cr.list.NearEnd = 2
	cr.list.EndReached = func(int) { a.loadMoreChangeRequests() }
	cr.list.Chosen = func(int) { a.loadSelectedChangeRequestDetail(false) }
	a.keyboardList(&cr.list, func() []forge.ChangeRequest { return cr.items }, changeRequestKey, a.changeRequestRow).
		Style(s.Grow(1), s.MinHeight(0), s.Gap(4))
	ui.Show(liveBool(func() bool { return cr.loadingMore }), func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Spinner().Label(tr("Fetching"))
			ui.Text(tr("Fetching…")).Style(muted)
		})
	}, func() {
		ui.Show(liveBool(func() bool { return cr.moreErr != "" }), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				message := live(func() string { return cr.moreErr })
				ui.Text(message).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true), s.Grow(1)).Tooltip(message)
				navButton(tr("Retry")).OnClick(handler(func() {
					cr.moreErr = ""
					a.loadMoreChangeRequests()
				}))
			})
		})
	})
}

// changeRequestRow is one listed request. The card is the list row itself, so
// the chosen row's fill stops at the card's border; the gap between cards
// belongs to the list.
func (a *app) changeRequestRow(item forge.ChangeRequest, row ui.ListRow) {
	services := currentServices()
	// On the chosen row the accent fill is the background, so the badges
	// take its contrast color instead of their own.
	tone := func(own s.Color) func() s.Color {
		return func() s.Color {
			if row.Selected() {
				return s.Palette.AccentText
			}
			return own
		}
	}
	primary := s.Dynamic(func() s.Attr { return s.TextColor(tone(s.Palette.Text)()) })
	muted := s.Dynamic(func() s.Attr { return s.TextColor(tone(s.Palette.TextMuted)()) })
	// The chosen row's fill reaches the card's edge: a dark outline there
	// would read as a gap between the fill and the card.
	card := ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Overflow(s.Clip), s.BorderWidth(1),
		themed(func(t *ui.Theme) s.Attr {
			return s.Of(s.Padding(0, 10+scrollbarGutter(t), 0, 0), s.Radius(t.Radius+2))
		}),
		s.Dynamic(func() s.Attr {
			if row.Selected() {
				return s.BorderColor(s.Palette.Accent)
			}
			return s.BorderColor(s.Palette.Border.Alpha(0.6))
		}))
	card.Children(func() {
		// On the All tab a colored bar fills the card's left edge and is
		// clipped by its rounded corners, so there is no gap around it.
		// The other tabs already say the state, so they have no bar. It
		// keeps its own color on the chosen row, where a contrast color
		// would vanish.
		ui.Show(liveBool(func() bool { return changeRequestFilters[a.changeRequests.filter].filter == forge.FilterAll }), func() {
			ui.Box().Style(s.Width(4), s.NoShrink(true), s.Background(a.requestStateColor(item.State))).
				Tooltip(requestStateLabel(item))
		})
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(9), s.Align(s.Start), s.Padding(7, 0, 7, 10)).Children(func() {
			if item.Author != "" {
				a.personAvatar(item.Author, item.AuthorAvatar, 26)
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(requestListTitle(item)).Style(s.FontWeight(s.Bold), s.SingleLine(true), primary).Tooltip(item.Title)
				ui.Row().Style(s.Gap(5), s.Wrap(true), s.Align(s.Center)).Children(func() {
					a.requestNumberPill(item, tone(s.Palette.TextMuted))
					if item.Draft {
						requestRowPill(tr("Draft"), tone(s.Palette.TextMuted), requestDraftIcon)
					}
					who := func() string {
						who := item.Author
						if age := relativeTime(item.UpdatedAt); age != "" {
							who = strings.TrimSpace(who + " · " + age)
						}
						return who
					}
					if who() != "" {
						ui.Text(live(who)).Style(s.SingleLine(true), muted, smallText(1))
					}
				})
				// Branches are badges; a long name is cut in its middle, where
				// the part that tells branches apart usually is.
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					a.requestRowChip(middleEllipsis(item.SourceBranch, 26), tone(s.Palette.Accent))
					ui.Text("→").Style(muted, smallText(2))
					// The usual target fades; an unusual one (a release branch) shows.
					target := s.Palette.Accent
					if isDefaultBranchName(item.TargetBranch) {
						target = s.Palette.TextMuted
					}
					a.requestRowChip(item.TargetBranch, tone(target))
				})
			})
		})
	})
	choose := handler(func() { a.chooseChangeRequestRow(row.Index()) })
	card.ObserveInput(a.rightClickChooses(choose))
	row.Element().PopoverMenu(func(m *ui.Menu) { a.changeRequestRowMenu(m, row.Index(), services) })
}

// requestHeaderSignature is what of the chosen request its header shows; the
// header is made again when it changes.
type requestHeaderSignature struct {
	key, title, labels, source, target, author, avatar, url, sourceRepo, issueLink string
	state                                                                          forge.State
	draft, crossRepo                                                               bool
	updated                                                                        int64
	detail                                                                         *forge.Detail
}

type requestBodySignature struct {
	key, err, hidden, issueLink string
	loading                     bool
	detail                      *forge.Detail
}

func (a *app) changeRequestDetailPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(10), s.Padding(16))).Children(func() {
		ui.DynamicOn(live(func() bool { _, ok := a.selectedChangeRequest(); return ok }), func(ok bool) {
			if !ok {
				a.emptyRegion("empty-change-request", tr("Select a pull or merge request"),
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
					ui.Text(tr("Select a pull or merge request")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			ui.DynamicOn(live(func() requestHeaderSignature {
				item, _ := a.selectedChangeRequest()
				return requestHeaderSignature{
					key: changeRequestKey(item), title: item.Title, labels: strings.Join(item.Labels, "\x00"),
					source: item.SourceBranch, target: item.TargetBranch, author: item.Author, avatar: item.AuthorAvatar,
					url: item.URL, sourceRepo: item.SourceRepoURL, issueLink: a.requestIssueLink(), state: item.State,
					draft: item.Draft, crossRepo: item.CrossRepo, updated: item.UpdatedAt.UnixNano(),
					detail: a.changeRequests.detail,
				}
			}), func(requestHeaderSignature) {
				if item, ok := a.selectedChangeRequest(); ok {
					a.changeRequestHeader(item)
				}
			})
			ui.DynamicOn(live(func() requestBodySignature {
				item, _ := a.selectedChangeRequest()
				cr := &a.changeRequests
				return requestBodySignature{
					key: changeRequestKey(item), err: cr.detailErr, loading: cr.detailLoading, detail: cr.detail,
					hidden: strings.Join(a.settings.HiddenRequestParts, ","), issueLink: a.requestIssueLink(),
				}
			}), func(body requestBodySignature) {
				switch {
				case body.loading:
					loadingPane("Loading request details", "Reading files, commits and discussions.")
				case body.err != "":
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
						ui.Text(body.err).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
						navButton(tr("Retry")).OnClick(handler(func() { a.loadSelectedChangeRequestDetail(true) }))
					})
				case body.detail != nil:
					a.changeRequestTabs(*body.detail)
				}
			})
		})
	})
}

func changeRequestCountBadge(state func() (count int, more bool)) {
	ui.Badge(live(func() string {
		count, _ := state()
		return strconv.Itoa(count)
	})).Tooltip(live(func() string { return changeRequestCountTooltip(state()) }))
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
	muted := s.TextColor(s.Palette.TextMuted)
	approveHead := ""
	if a.changeRequests.detail != nil {
		approveHead = a.changeRequests.detail.HeadSHA
	}
	ui.Row().Style(s.Align(s.Start), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			a.underlinedLink(fmt.Sprintf("%s #%d", changeRequestKind(item.Provider), item.Number),
				tr("Open this request in your browser"), item.URL)
			a.requestTitle(item.Title).Selectable().Style(s.FontSize(19), s.FontWeight(s.Bold))
		})
		flatIconButton("Open in browser", "Open this request on "+changeRequestProviderName(item.Provider), externalLinkIcon, 15, 4,
			func() bool { return item.URL == "" || a.openExternalURL == nil }, func() { a.openExternalURL(item.URL) })
		flatIconButton("Refresh request details", "Reload files, commits and discussions", refreshIcon, 15, 4,
			func() bool { return a.changeRequests.detailLoading }, func() { a.loadSelectedChangeRequestDetail(true) })
		flatIconButton("Display options", "Choose which parts to show", settingsIcon, 15, 4,
			nil, func() { a.changeRequests.showDisplay = !a.changeRequests.showDisplay })
		if !a.requestReadOnly() {
			navPrimaryButton(tr("Approve")).
				Disabled(liveBool(func() bool {
					return a.changeRequests.mutationBusy || item.State != forge.StateOpen || approveHead == ""
				})).
				OnClick(handler(func() {
					a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationApprove, HeadSHA: approveHead})
				}))
		}
	})
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
		a.requestStatePill(item)
		if item.Draft {
			pill(tr("Draft"), s.Palette.TextMuted, requestDraftIcon)
		}
		for _, label := range item.Labels {
			a.requestLabel(label)
		}
	})
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
		if item.Author != "" {
			a.personAvatar(item.Author, item.AuthorAvatar, 22)
			ui.Text(item.Author).Style(s.FontWeight(s.Bold))
		}
		ui.Text(tr("requested to merge")).Style(muted)
		a.branchChip(item, item.SourceBranch, true)
		ui.Text(tr("into")).Style(muted)
		a.branchChip(item, item.TargetBranch, false)
		if age := relativeTime(item.UpdatedAt); age != "" {
			ui.Text(live(func() string { return relativeTime(item.UpdatedAt) })).Style(muted).Tooltip(requestTime(item.UpdatedAt))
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
	ui.Row().Style(s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
		ui.Text(message).Style(s.TextColor(color), s.FontWeight(s.Bold))
		if !a.canMutateGitWorkspace() {
			return
		}
		navButton(tr("Update branch")).
			Disabled(liveBool(func() bool { return a.actionBusy || a.session == nil || a.requestRemoteName() == "" })).
			Tooltip(tr("Check the branch out and rebase it onto the target branch")).
			OnClick(handler(func() { a.confirmUpdateRequestBranch(item, a.requestRemoteName()) }))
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
	closeModal := func() { a.changeRequests.showDisplay = false }
	modalOverlay(func() bool { return a.changeRequests.showDisplay }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeModal))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Display options")).
				Style(s.Width(380), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(12),
					s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 8) }))
			panel.OnPressOutside(handler(closeModal))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(settingsIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr("Display options")).Style(s.FontSize(18), s.FontWeight(s.Bold))
						ui.Text(tr("Choose which parts to show")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
					iconButton("Close", "Escape", closeIcon, nil, closeModal)
				})
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(4, 0)).Children(func() {
					for _, part := range requestParts {
						visible := bindFunc(func() bool { return a.requestPartVisible(part.id) },
							func(v bool) { a.setRequestPartVisible(part.id, v) })
						recordedInput(ui.Checkbox(visible, tr(part.label)))
					}
				})
				ui.Row().Style(s.Justify(s.End)).Children(func() {
					iconTextButton("Done", "Close", commandSuccessIcon, true, closeModal)
				})
			})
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
	chosen := func() int { return min(max(a.changeRequests.tab, 0), len(tabs)-1) }
	strip := ui.TabsBase(bind(&a.changeRequests.tab))
	recordedInput(strip.List)
	strip.List.Style(s.Direction(s.Horizontal), s.Gap(2), s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true))
	strip.List.Children(func() {
		for i, tab := range tabs {
			element := strip.Tab().Label(tab.label).Style(s.Padding(0, 12), s.Radius(0))
			element.Children(func() {
				ui.Column().Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(8, 0)).Children(func() {
						ui.Text(tab.label).Style(restyled(func(*ui.Theme) s.Attr {
							if i == chosen() {
								return s.FontWeight(s.Bold)
							}
							return s.TextColor(s.Palette.TextMuted)
						}))
						if tab.count > 0 {
							ui.Badge(strconv.Itoa(tab.count))
						}
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(2), restyled(func(*ui.Theme) s.Attr {
						if i == chosen() {
							return s.Background(s.Palette.Accent)
						}
						return s.Attr{}
					}))
				})
			})
		}
		if detail.MergeStatus != "" {
			ui.Box().Style(s.Grow(1))
			pill(decisionLabel(detail.MergeStatus), decisionColor(detail.MergeStatus), nil)
		}
	})
	ui.Divider()
	mutationError := func() {
		ui.Show(liveBool(func() bool { return a.changeRequests.mutationErr != "" }), func() {
			ui.Text(live(func() string { return a.changeRequests.mutationErr })).Style(s.TextColor(s.Palette.Danger))
		})
	}
	type shown struct {
		id      string
		diffMax bool
	}
	ui.DynamicOn(live(func() shown {
		id := tabs[chosen()].id
		return shown{id, id == requestPartChanges && a.changeRequests.diffMax}
	}), func(page shown) {
		if page.id == requestPartChanges {
			mutationError()
			if page.diffMax {
				// One diff state is drawn at a time: the full-window view has it now.
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Text(tr("The changes are open in the drawer.")).Style(s.TextColor(s.Palette.TextMuted))
					navButton(tr("Close the changes")).OnClick(handler(func() { a.changeRequests.diffMax = false }))
				})
				return
			}
			a.changeRequestFiles(detail, false)
			return
		}
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(2, 0, 12)).Children(func() {
				mutationError()
				switch page.id {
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
	})
}

func (a *app) changeRequestOverview(detail forge.Detail) {
	muted := s.TextColor(s.Palette.TextMuted)
	boxed := s.Of(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) }))
	if a.requestPartVisible(requestPartDescription) {
		ui.Column().Style(boxed, s.Gap(8), s.Padding(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(tr("Description")).Style(s.FontWeight(s.Bold), s.Grow(1))
				rendered := func(on, off string) func() string {
					return live(func() string {
						if a.changeRequests.rawMarkdown {
							return tr(on)
						}
						return tr(off)
					})
				}
				flatIconButton("Show raw Markdown", "Show the Markdown source", rawMarkdownIcon, 15, 4, nil,
					func() { a.changeRequests.rawMarkdown = !a.changeRequests.rawMarkdown }).
					Label(rendered("Show rendered Markdown", "Show raw Markdown")).
					Tooltip(rendered("Show the rendered description", "Show the Markdown source"))
			})
			if strings.TrimSpace(detail.Description) == "" {
				ui.Text(tr("No description provided")).Style(muted)
			} else {
				a.requestMarkdown(detail.Description)
			}
		})
	}
	if !a.requestReadOnly() {
		ui.Column().Style(boxed, s.Gap(7), s.Padding(10)).Children(func() {
			ui.TextArea(bind(&a.changeRequests.commentDraft)).Placeholder(tr("Write a comment using Markdown")).Label(tr("Add comment")).Style(s.Height(72))
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				navPrimaryButton(tr("Post comment")).
					Disabled(liveBool(func() bool {
						return a.changeRequests.mutationBusy || strings.TrimSpace(a.changeRequests.commentDraft) == ""
					})).
					OnClick(handler(func() {
						a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationComment, Body: a.changeRequests.commentDraft})
					}))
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
		func() bool { return address == "" || a.openExternalURL == nil }, func() { a.openExternalURL(address) })
}

// underlinedLink is a short underlined word that opens a page in the browser,
// with the full description as its tooltip.
func (a *app) underlinedLink(label, tooltip, address string) {
	if address == "" || !ui.SafeToOpen(address) {
		ui.Text(label).Style(s.TextColor(s.Palette.TextMuted))
		return
	}
	recordedInput(ui.Link(label, address)).Tooltip(tooltip).Style(s.AlignSelf(s.Start))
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
	muted := s.TextColor(s.Palette.TextMuted)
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
	ui.Text(summary).Style(muted)
	for _, check := range checks {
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
		a.requestLinkCard("Open check in browser", check.URL, 7, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(check.Name).Style(s.SingleLine(true)).Tooltip(check.Name)
				if sub := strings.TrimSpace(check.Summary); sub != "" {
					ui.Text(sub).Style(muted, smallText(1), s.SingleLine(true)).Tooltip(sub)
				} else if check.App != "" {
					ui.Text(check.App).Style(muted, smallText(1), s.SingleLine(true))
				}
			})
			pill(label, color, nil)
			ui.Icon(externalLinkIcon).Style(s.FontSize(12), muted)
		})
	}
}

// requestLinkCard is a bordered row that opens target in the browser.
func (a *app) requestLinkCard(tooltip, target string, padding float32, content func()) {
	off := func() bool { return target == "" || a.openExternalURL == nil }
	card := navButtonBase().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(padding, 10),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).
		Tooltip(tr(tooltip)).Disabled(liveBool(off))
	card.OnClick(handler(func() {
		if !off() {
			a.openExternalURL(target)
		}
	}))
	card.Children(content)
}

func (a *app) changeRequestCommits(detail forge.Detail) {
	muted := s.TextColor(s.Palette.TextMuted)
	item, _ := a.selectedChangeRequest()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center),
		themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t), 0, 0) })).Children(func() {
		ui.Text(fmt.Sprintf("%d", len(detail.Commits))+" "+tr("Commits")).Style(muted, s.Grow(1))
		a.underlinedLink(tr("All"), tr("All commits in browser"), requestSectionURL(item, "commits"))
	})
	if len(detail.Commits) == 0 {
		ui.Text(tr("No commits reported")).Style(muted)
	}
	// The cards sit close together in their own column: the page's wide gap is
	// for its sections, and a long history would otherwise be mostly empty space.
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		for _, commit := range detail.Commits {
			a.requestLinkCard("Open commit in browser", requestCommitURL(item, commit.SHA), 5, func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(commit.Title).Style(s.SingleLine(true)).Tooltip(commit.Title)
					ui.Text(commit.Author).Style(muted, smallText(1))
				})
				if len(commit.SHA) >= 8 {
					ui.Text(commit.SHA[:8]).Style(muted, smallText(1),
						restyled(func(*ui.Theme) s.Attr { return s.Font(a.settings.BufferFont) }))
				}
				ui.Icon(externalLinkIcon).Style(s.FontSize(12), muted)
			})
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
func (a *app) requestDiffState(item forge.ChangeRequest, file forge.ChangedFile, contextLines int) *editor.DiffState {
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
		repository.Diff{Patch: requestFullPatch(file), Kind: "Request"}, repository.DiffOptions{ContextLines: contextLines})
	if err != nil {
		state.diffErr = safeError(err)
		return nil
	}
	if built != nil {
		built.Font = selectedBufferFont(a.settings.DiffFont, a.settings.DiffFontSize, a.settings.DiffFontWeight)
		built.LineHeight = float32(a.settings.DiffLineHeight)
	}
	state.diffState = built
	a.showWholeFileResult(built, repository.DiffOptions{ContextLines: contextLines}, false)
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
	m.Item(tr("Open in browser")).Disabled(address == "" || a.openExternalURL == nil).OnClick(handler(func() {
		a.openExternalURL(address)
	}))
	m.Item(tr("Open in editor")).Disabled(a.snapshot.Root == "" || a.location.IsRemote()).OnClick(handler(func() {
		path := a.repositoryPath(file.Path)
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			a.notify("error", tr("Could not open the file"),
				trf("%s is not in the checked out repository. Switch to the request's branch first.", file.Path))
		} else {
			a.launchEditor(path, 0)
		}
	}))
	m.Separator()
	m.Item(tr("Copy path")).OnClick(handler(func() {
		a.notifyCopied(services, "path", file.Path)
	}))
	m.Item(tr("Copy absolute path")).Disabled(a.snapshot.Root == "").OnClick(handler(func() {
		a.notifyCopied(services, "absolute path", a.repositoryPath(file.Path))
	}))
	m.Item(tr("Copy file name")).OnClick(handler(func() {
		a.notifyCopied(services, "file name", filepath.Base(file.Path))
	}))
	m.Item(tr("Copy URL")).Disabled(address == "").OnClick(handler(func() {
		a.notifyCopied(services, "URL", address)
	}))
}

func (a *app) changeRequestFiles(detail forge.Detail, maximized bool) {
	cr := &a.changeRequests
	muted := s.TextColor(s.Palette.TextMuted)
	item, _ := a.selectedChangeRequest()
	if len(detail.Files) == 0 {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(8, 0)).Children(func() {
			ui.Text(tr("No changed files reported")).Style(muted, s.Grow(1))
			a.browserLink(tr("All changes in browser"), requestSectionURL(item, "changes"))
		})
		return
	}
	if cr.filesWidth <= 0 {
		cr.filesWidth = 290
	}
	// A plain split: no drawn divider and no rail, only an invisible edge to
	// drag between the files and the diff.
	host := ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(8, 0, 0, 0), s.Align(s.Stretch))
	const railWidth = 34
	host.Children(func() {
		ui.DynamicOn(live(func() bool { return cr.filesCollapsed }), func(collapsed bool) {
			if collapsed {
				// The folded file list leaves a slim rail with the way back.
				ui.Column().Style(s.Width(railWidth), s.NoShrink(true), s.Align(s.Center), s.Padding(8, 0), s.Overflow(s.Clip),
					s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) })).Children(func() {
					flatIconButton("Expand changed files", "Expand changed files", paneCollapsedIcon, 15, 4, nil,
						func() { cr.filesCollapsed = false })
				})
				ui.Box().Style(s.Width(8), s.NoShrink(true))
				return
			}
			a.changeRequestFileList(detail, item, maximized)
			a.changeRequestFilesEdge()
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Padding(0, 0, 0, 4)).Children(func() {
			a.requestDiffPane(detail, maximized)
		})
	})
}

// changeRequestFilesEdge is a thin line, drawn in the middle of a wider edge
// that takes the drag.
func (a *app) changeRequestFilesEdge() {
	hovered := ui.NewSignal(false)
	edge := ui.Column().Label(tr("Drag to resize")).
		Style(s.Width(10), s.NoShrink(true), s.Align(s.Center), s.Cursor(s.CursorResizeEW))
	edge.OnHover(hovered.Set)
	var from, start float32
	dragging := false
	edge.OnPointer(func(event ui.PointerEvent) {
		switch event.Kind {
		case ui.PointerPress:
			if event.Button == 0 {
				dragging, from, start = true, a.changeRequests.filesWidth, event.Window.X
			}
		case ui.PointerMove:
			if dragging && event.Window.X != start {
				a.changeRequests.filesWidth = min(max(from+event.Window.X-start, 180), 560)
				redraw()
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
		}
	})
	edge.Children(func() {
		ui.Box().Style(s.Width(1), s.Grow(1), s.Dynamic(func() s.Attr {
			if hovered.Get() {
				return s.Background(s.Palette.Accent)
			}
			return s.Background(s.Palette.Border)
		}))
	})
}

// changeRequestFileList is the changed files with their search.
func (a *app) changeRequestFileList(detail forge.Detail, item forge.ChangeRequest, maximized bool) {
	cr := &a.changeRequests
	muted := s.TextColor(s.Palette.TextMuted)
	// The tab and the drawer each keep their own scroll and search field.
	searchRef, fileList := &cr.fileSearch, &cr.fileList
	if maximized {
		searchRef, fileList = &cr.drawerSearch, &cr.drawerFileList
	}
	shown := func() []int {
		query := strings.ToLower(strings.TrimSpace(cr.fileQuery))
		indices := make([]int, 0, len(detail.Files))
		for i, entry := range detail.Files {
			if query == "" || strings.Contains(strings.ToLower(entry.Path+"\n"+entry.PreviousPath), query) {
				indices = append(indices, i)
			}
		}
		return indices
	}
	width := restyled(func(*ui.Theme) s.Attr { return s.Width(cr.filesWidth) })
	ui.Column().Style(width, s.NoShrink(true), s.Gap(6), s.Padding(0, 4, 0, 0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(folderIcon).Style(s.FontSize(14), muted)
			ui.Text(tr("Changed files")).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
			ui.Badge(strconv.Itoa(len(detail.Files)))
			open := func() bool { return cr.fileSearchOpen }
			words := func(on, off string) func() string {
				return live(func() string {
					if open() {
						return tr(on)
					}
					return tr(off)
				})
			}
			finder := compactIconButton(navButton("")).
				Label(words("Close file finder", "Find a file")).
				Tooltip(words("Close the file search and show every file", "Search the changed files by path")).
				Checked(liveBool(open))
			finder.Style(restyled(func(*ui.Theme) s.Attr {
				if open() {
					return s.Background(s.Palette.Accent.Alpha(0.14))
				}
				return s.Attr{}
			}))
			finder.OnClick(handler(func() {
				cr.fileSearchOpen = !cr.fileSearchOpen
				if !cr.fileSearchOpen {
					cr.fileQuery = ""
				}
			}))
			finder.Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(14), restyled(func(*ui.Theme) s.Attr {
					if open() {
						return s.TextColor(s.Palette.Accent)
					}
					return s.TextColor(s.Palette.Text)
				}))
			})
			flatIconButton("Collapse changed files", "Collapse changed files", paneExpandedIcon, 15, 3, nil,
				func() { cr.filesCollapsed = true })
		})
		ui.Show(liveBool(func() bool { return cr.fileSearchOpen }), func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
				input := ui.SearchField(bind(&cr.fileQuery)).Placeholder(tr("Find a file"))
				edit := recordedField(input.Element).Ref(searchRef).AutoFocus().Label(tr("Find a file")).
					Style(s.Grow(1), s.MinWidth(0))
				edit.OnKey(func(key ui.KeyEvent) bool {
					if key.Key != ui.KeyEscape || key.Mods != 0 {
						return false
					}
					cr.fileSearchOpen, cr.fileQuery = false, ""
					redraw()
					return true
				})
				ui.Show(liveBool(func() bool { return strings.TrimSpace(cr.fileQuery) != "" }), func() {
					ui.Text(live(func() string { return fmt.Sprintf("%d / %d", len(shown()), len(detail.Files)) })).
						Style(muted, smallText(1))
				})
			})
		})
		ui.Show(liveBool(func() bool { return len(shown()) == 0 }), func() {
			listSearchEmpty("No files match this filter")
		}, func() {
			// Only the rows in view are built: a change of hundreds of files
			// would otherwise lay out all of them.
			services := currentServices()
			appList(fileList, shown, func(i int) int { return i }, func(i int, _ ui.ListRow) {
				entry := detail.Files[i]
				// The room around a row keeps the highlights of neighbors apart.
				ui.Column().Style(s.Width(s.Fill), s.Padding(2, 0)).Children(func() {
					button := navButtonBase().Style(s.Width(s.Fill), s.Gap(7), s.Padding(5, 8), s.Align(s.Center),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
						themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
						restyled(func(*ui.Theme) s.Attr {
							if _, chosen := a.requestChosenFile(detail); chosen == i {
								return s.Background(s.Palette.Accent.Alpha(0.16))
							}
							return s.Attr{}
						}))
					button.OnClick(handler(func() { cr.expandedFile = entry.Path }))
					button.PopoverMenu(func(m *ui.Menu) { a.requestFileMenu(m, services, item, entry) })
					button.Children(func() {
						pill(fileStatusInitial(entry.Status), requestFileStatusColor(entry.Status), nil)
						ui.Text(entry.Path).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(entry.Path)
						ui.Text(fmt.Sprintf("+%d", entry.Additions)).Style(s.TextColor(s.Palette.Success), smallText(2))
						ui.Text(fmt.Sprintf("−%d", entry.Deletions)).Style(s.TextColor(s.Palette.Danger), smallText(2))
					})
				})
			}).Label(tr("Changed files")).Style(s.Grow(1), s.MinHeight(0))
		})
	})
}

// requestFileStatusColor is fileStatusColor as a colour of the palette.
func requestFileStatusColor(status string) s.Color {
	switch strings.ToLower(status) {
	case "added":
		return s.Palette.Success
	case "deleted", "removed":
		return s.Palette.Danger
	case "renamed":
		return s.Palette.Accent
	}
	return s.Palette.Warning
}

// requestDiffPane is the chosen file's header and diff, shared by the Changes
// tab and its whole-window view.
func (a *app) requestDiffPane(detail forge.Detail, maximized bool) {
	item, _ := a.selectedChangeRequest()
	ui.DynamicOn(live(func() int { _, chosen := a.requestChosenFile(detail); return chosen }), func(chosen int) {
		file := detail.Files[chosen]
		muted := s.TextColor(s.Palette.TextMuted)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(file.Path).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(file.Path)
			if file.Status != "" {
				pill(file.Status, requestFileStatusColor(file.Status), nil)
			}
			if file.Patch != "" && !file.Truncated {
				toggleIconButton("Show whole file", func() string { return requestWholeFileTooltip },
					func() bool { return a.diffWholeFile }, a.toggleWholeFile).Children(func() {
					ui.Icon(wholeFileIcon).Style(s.FontSize(14))
				})
			}
			a.diffLayoutButton()
			a.diffWrapButton()
			if !maximized {
				iconButton("Expand diff", "Open the changes in a drawer", expandIcon, nil,
					func() { a.changeRequests.diffMax = true })
			}
		})
		if file.Patch == "" || file.Truncated {
			note := tr("The diff is too large or not provided here.")
			if file.Patch == "" && !file.Truncated {
				note = tr("No text diff here (binary, renamed or empty).")
			}
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
				ui.Text(note).Style(muted, s.TextAlign(s.Center))
				a.browserLink(tr("View in browser"), requestFileURL(item, file.Path))
			})
			if file.Patch == "" {
				return
			}
		}
		// The usual diff stays until the whole file has been read.
		type reading struct{ whole, ready bool }
		ui.DynamicOn(live(func() reading {
			whole := a.diffWholeFile && !file.Truncated && !requestPatchIsWhole(file)
			return reading{whole, whole && a.changeRequests.wholeFiles[requestWholeFileKey(item, detail, file)] != ""}
		}), func(read reading) {
			shown, contextLines := file, 3
			if read.whole {
				if patch, ok := a.requestWholePatch(item, detail, file); ok {
					shown.Patch, contextLines = patch, wholeFileContextLines
				}
			}
			if state := a.requestDiffState(item, shown, contextLines); state != nil {
				if file.Truncated {
					ui.Text(tr("This diff is shortened.")).Style(s.TextColor(s.Palette.Warning), smallText(1))
				}
				view := editor.DiffView(state).Style(s.Grow(1), s.MinHeight(0))
				ui.AfterFrame(func() {
					a.restoreReadingPlace(state, view)
					revealChange(state, view)
				})
			} else if a.changeRequests.diffErr != "" {
				ui.Text(a.changeRequests.diffErr).Style(s.TextColor(s.Palette.Danger))
			}
		})
	})
}

// requestDiffFullscreen is the drawer for a request's changes, as the file
// history has one: files and diff side by side, an outward edge to drag, and a
// click on the dimmed page, Escape or the buttons to close it.
func (a *app) requestDiffFullscreen(overlayTopInset float32) {
	cr := &a.changeRequests
	available := func() bool {
		_, hasItem := a.selectedChangeRequest()
		return cr.detail != nil && len(cr.detail.Files) > 0 && hasItem && a.workspaceTab == sectionPullRequests
	}
	// A drawer with nothing left to show is closed, so it does not come back by
	// itself when another request has loaded.
	ui.Watch(func() bool { trackUI(); return cr.diffMax && !available() }, func(stale, _ bool) {
		if stale {
			cr.diffMax = false
			redraw()
		}
	})
	closeDrawer := func() { cr.diffMax = false }
	modalOverlay(func() bool { return cr.diffMax && available() }, func() {
		back := ui.Row().Modal().Style(s.Position(s.Absolute), s.Left(0), s.Top(overlayTopInset), s.Right(0), s.Bottom(0),
			s.Background(s.RGBA(0, 0, 0, 0.3)))
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeDrawer))
		if cr.drawerWidth < 30 {
			cr.drawerWidth = 88
		}
		cr.drawerWidth = min(cr.drawerWidth, 98)
		widthOf := func(attr func(width float32) s.Attr) s.Attr {
			return restyled(func(*ui.Theme) s.Attr { return attr(cr.drawerWidth) })
		}
		back.Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0),
				widthOf(func(w float32) s.Attr { return s.Width(s.Percent(100 - w)) })).
				Tooltip(tr("Close the changes")).OnClick(handler(closeDrawer))
			ui.Column().Role(ui.RoleDialog).Label(tr("Changed files")).
				Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Padding(islandGap/2),
					widthOf(func(w float32) s.Attr { return s.Width(s.Percent(w)) }),
					themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) })).Children(func() {
				type drawn struct {
					key    string
					detail *forge.Detail
				}
				ui.DynamicOn(live(func() drawn {
					item, _ := a.selectedChangeRequest()
					return drawn{changeRequestKey(item), cr.detail}
				}), func(shown drawn) {
					item, ok := a.selectedChangeRequest()
					if !ok || shown.detail == nil || len(shown.detail.Files) == 0 {
						return
					}
					islandCard(ui.Column().Style(s.Gap(5), s.Padding(10, 12))).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							iconButton("Close the changes", "Escape", chevronLeftIcon, nil, closeDrawer)
							ui.Icon(diffSplitIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
							ui.Text(fmt.Sprintf("%s #%d", changeRequestKind(item.Provider), item.Number)).
								Style(s.FontSize(16), s.FontWeight(s.Bold))
							a.requestTitle(item.Title).Tooltip(item.Title).
								Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
							ui.Badge(fmt.Sprintf("%d %s", len(shown.detail.Files), tr("Changed files")))
							iconButton("Close the changes", "Escape", closeIcon, nil, closeDrawer)
						})
					})
					islandCard(ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
						a.changeRequestFiles(*shown.detail, true)
					})
				})
			})
			handle := ui.Box().Label(tr("Drag to resize")).Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Width(10),
				s.Translate(-5, 0), s.Cursor(s.CursorResizeEW),
				widthOf(func(w float32) s.Attr { return s.Left(s.Percent(100 - w)) }))
			var from, start float32
			dragging := false
			handle.OnPointer(func(event ui.PointerEvent) {
				switch event.Kind {
				case ui.PointerPress:
					if event.Button == 0 {
						dragging, from, start = true, cr.drawerWidth, event.Window.X
					}
				case ui.PointerMove:
					if total := back.Bounds().W; dragging && total > 0 && event.Window.X != start {
						cr.drawerWidth = min(max(from-(event.Window.X-start)*100/total, 30), 98)
						redraw()
					}
				case ui.PointerRelease, ui.PointerCancel:
					dragging = false
				}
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
	entries := a.requestActivityEntries(detail)
	ui.Text(tr("Activity")).Style(s.FontWeight(s.Bold), themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize + 4) }))
	if len(entries) == 0 {
		ui.Text(tr("No discussions yet")).Style(s.TextColor(s.Palette.TextMuted))
		return
	}
	// No gap between entries, so the timeline line stays unbroken.
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		for i, entry := range entries {
			first, last := i == 0, i == len(entries)-1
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
		line := ui.Box().Style(s.Position(s.Absolute), s.Left(13.5), s.Width(1), s.Background(s.Palette.Border),
			s.Top(line0(first, center)))
		if last {
			line.Style(s.Height(max(center-line0(first, center), 0)))
		} else {
			line.Style(s.Bottom(0))
		}
		// size is the marker's width, so it can be centered on the line by hand.
		ui.Column().Style(s.Position(s.Absolute), s.Left((28-size)/2), s.Top(0), s.Width(size)).Children(node)
		ui.Box().Style(s.Width(28), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Padding(0, 0, 14, 0)).Children(content)
	})
}

func (a *app) activityEvent(detail forge.Detail, note forge.Discussion, isFirst, last bool) {
	muted := s.TextColor(s.Palette.TextMuted)
	first, rest, _ := strings.Cut(strings.TrimSpace(htmlNoteToMarkdown(note.Body)), "\n")
	first = strings.ReplaceAll(first, "**", "")
	approved := strings.HasPrefix(first, "approved this merge request")
	markerSize := float32(9)
	if approved {
		markerSize = 22
	}
	timelineRow(markerSize, isFirst, last, func() {
		if approved {
			ui.Box().Style(s.Width(22), s.Height(22), s.Radius(11), s.Background(s.Palette.Background),
				s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(22), s.Height(22),
					s.Radius(11), s.Background(s.Palette.Success.Alpha(0.2)))
				ui.Icon(checkCircleIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Success))
			})
			return
		}
		ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.Margin(5, 0, 0, 0), s.Background(s.Palette.TextMuted),
			s.BorderWidth(2), s.BorderColor(s.Palette.Background))
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ui.Text(note.Author).Style(s.FontWeight(s.Bold))
			if ids := activityLabelIDs.FindAllStringSubmatch(first, -1); len(ids) > 0 && activityLabelNote.MatchString(first) {
				verb, _, _ := strings.Cut(first, " ")
				ui.Text(verb).Style(muted)
				for _, id := range ids {
					number, _ := strconv.ParseInt(id[1], 10, 64)
					name := detail.LabelNames[number]
					if name == "" {
						name = "~" + id[1]
					}
					a.requestLabel(name)
				}
				ui.Text(tr("label")).Style(muted)
			} else {
				ui.Text(first).Selectable().Style(muted, s.MinWidth(0))
			}
			if age := relativeTime(note.CreatedAt); age != "" {
				ui.Text(age).Style(muted).Tooltip(requestTime(note.CreatedAt))
			}
		})
		if strings.TrimSpace(rest) != "" {
			a.requestMarkdown(rest)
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
	muted := s.TextColor(s.Palette.TextMuted)
	bold := s.FontWeight(s.Bold)
	onDiff := d.Path != ""
	timelineRow(28, first, last, func() {
		a.personAvatar(d.Author, d.AuthorAvatar, 28)
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) })).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(10, 12)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Text(d.Author).Style(bold)
					if onDiff {
						where := tr("the diff")
						if d.Outdated {
							where = tr("an old version of the diff")
						}
						ui.Text(tr("started a thread on")).Style(muted)
						ui.Text(where).Style(bold)
					}
					if age := relativeTime(d.CreatedAt); age != "" {
						ui.Text(age).Style(muted).Tooltip(requestTime(d.CreatedAt))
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
					ui.Text(line).Style(muted, smallText(1))
				}
			})
			if onDiff && len(d.Replies) > 0 || onDiff && d.Resolved {
				a.activityThreadToggle(d)
				ui.Show(liveBool(func() bool { return a.threadOpen(d) }), func() { a.activityThreadBody(detail, d) })
				return
			}
			a.activityThreadBody(detail, d)
		})
	})
}

// activityThreadToggle folds and unfolds the replies of a thread on the diff.
func (a *app) activityThreadToggle(d forge.Discussion) {
	toggle := navButtonBase().Style(s.Width(s.Fill), s.Justify(s.Start), s.Gap(8), s.Padding(8, 12), s.Align(s.Center),
		s.Background(s.Palette.Surface))
	toggle.OnClick(handler(func() {
		if a.changeRequests.threadFlip == nil {
			a.changeRequests.threadFlip = map[string]bool{}
		}
		a.changeRequests.threadFlip[d.ID] = !a.changeRequests.threadFlip[d.ID]
	}))
	toggle.Children(func() {
		ui.DynamicOn(live(func() bool { return a.threadOpen(d) }), func(shown bool) {
			muted := s.TextColor(s.Palette.TextMuted)
			accent := s.TextColor(s.Palette.Accent)
			icon := chevronRightIcon
			if shown {
				icon = chevronDownIcon
			}
			ui.Icon(icon).Style(s.FontSize(12), muted)
			switch {
			case shown:
				ui.Text(tr("Collapse replies")).Style(accent)
			case len(d.Replies) > 0:
				last := d.Replies[len(d.Replies)-1]
				noun := tr("reply")
				if len(d.Replies) != 1 {
					noun = tr("replies")
				}
				ui.Text(fmt.Sprintf("%d %s", len(d.Replies), noun)).Style(accent)
				ui.Text(tr("Last reply by") + " " + last.Author + " " + relativeTime(last.CreatedAt)).Style(muted)
			default:
				ui.Text(tr("Show comment")).Style(accent)
			}
		})
	})
}

func (a *app) activityThreadBody(detail forge.Detail, d forge.Discussion) {
	if d.Path != "" {
		a.discussionSnippet(detail, d)
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12)).Children(func() {
		if strings.TrimSpace(d.Body) != "" {
			a.requestMarkdown(d.Body)
		}
		for _, reply := range d.Replies {
			ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Padding(8, 10), s.Background(s.Palette.Surface.Alpha(0.5)),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
				a.personAvatar(reply.Author, reply.AuthorAvatar, 24)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(reply.Author).Style(s.FontWeight(s.Bold), smallText(1))
						ui.Text(relativeTime(reply.CreatedAt)).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).
							Tooltip(requestTime(reply.CreatedAt))
					})
					a.requestMarkdown(reply.Body)
				})
			})
		}
		a.discussionActions(d)
	})
}

// discussionActions are the write controls under a thread: resolve, reply and
// the reply box. A read-only token has none of them.
func (a *app) discussionActions(d forge.Discussion) {
	if a.requestReadOnly() {
		return
	}
	busy := liveBool(func() bool { return a.changeRequests.mutationBusy })
	closeReply := func() { a.changeRequests.replyFor, a.changeRequests.replyDraft = "", "" }
	ui.Row().Style(s.Gap(7)).Children(func() {
		if d.Resolvable {
			label := tr("Resolve")
			if d.Resolved {
				label = tr("Reopen")
			}
			navButton(label).Disabled(busy).OnClick(handler(func() {
				a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationResolve, Discussion: d, Resolved: !d.Resolved})
			}))
		}
		navButton(tr("Reply")).Disabled(busy).OnClick(handler(func() {
			a.changeRequests.replyFor, a.changeRequests.replyDraft = d.ID, ""
		}))
	})
	ui.Show(liveBool(func() bool { return a.changeRequests.replyFor == d.ID }), func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.TextArea(bind(&a.changeRequests.replyDraft)).Placeholder(tr("Write a reply using Markdown")).Label(tr("Reply to discussion")).Style(s.Height(64)).AutoFocus()
			ui.Row().Style(s.Justify(s.End), s.Gap(7)).Children(func() {
				navButton(tr("Cancel")).Disabled(busy).OnClick(handler(closeReply))
				navPrimaryButton(tr("Reply")).
					Disabled(liveBool(func() bool {
						return a.changeRequests.mutationBusy || strings.TrimSpace(a.changeRequests.replyDraft) == ""
					})).
					OnClick(handler(func() {
						a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationReply, Body: a.changeRequests.replyDraft, Discussion: d})
					}))
			})
		})
	})
}

// discussionSnippet shows the lines of the diff the thread is about: the file,
// then a few lines of its patch ending at the commented line.
func (a *app) discussionSnippet(detail forge.Detail, d forge.Discussion) {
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
	code := restyled(func(*ui.Theme) s.Attr {
		return s.Of(s.Font(a.settings.DiffFont), s.FontSize(float32(a.settings.DiffFontSize)), s.FontWeight(s.Weight(a.settings.DiffFontWeight)))
	})
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Text(d.Path).Selectable().Style(s.FontWeight(s.Bold), smallText(1), s.Padding(8, 12), s.Background(s.Palette.Surface))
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
				row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Padding(1, 8))
				switch line.kind {
				case '+':
					row.Style(s.Background(s.Palette.Success.Alpha(0.12)))
				case '-':
					row.Style(s.Background(s.Palette.Danger.Alpha(0.12)))
				}
				row.Children(func() {
					for _, number := range []int{line.oldLine, line.newLine} {
						ui.Text(patchLineNumber(number)).Style(s.Width(34), s.NoShrink(true), s.SingleLine(true), s.TextAlign(s.End),
							s.TextColor(s.Palette.TextMuted), code)
					}
					ui.Text(line.text).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), code)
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
	item, selected := a.selectedChangeRequest()
	canComment := selected && detail.HeadSHA != "" && !a.requestReadOnly()
	if item.Provider == forge.GitLab {
		canComment = canComment && detail.BaseSHA != "" && detail.StartSHA != ""
	}
	code := restyled(func(*ui.Theme) s.Attr {
		return s.Of(s.Font(a.settings.DiffFont), s.FontSize(float32(a.settings.DiffFontSize)), s.FontWeight(s.Weight(a.settings.DiffFontWeight)))
	})
	busy := liveBool(func() bool { return a.changeRequests.mutationBusy })
	ui.Column().Style(s.Padding(6), s.Background(s.Palette.Surface)).Children(func() {
		for _, line := range parseReviewPatch(file.Patch) {
			button := navButtonBase().Style(s.Width(s.Fill), s.Padding(2, 5))
			switch line.kind {
			case '+':
				button.Style(s.Background(s.Palette.Success.Alpha(0.10)))
			case '-':
				button.Style(s.Background(s.Palette.Danger.Alpha(0.10)))
			}
			button.Children(func() {
				ui.Text(fmt.Sprintf("%4s %4s", patchLineNumber(line.oldLine), patchLineNumber(line.newLine))).
					Style(s.Width(74), s.NoShrink(true), s.TextColor(s.Palette.TextMuted), code)
				ui.Text(line.text).Selectable().Style(s.Grow(1), code)
			})
			button.OnClick(handler(func() {
				if canComment && (line.oldLine > 0 || line.newLine > 0) {
					a.changeRequests.lineTarget = &forge.LineTarget{
						Path: file.Path, PreviousPath: file.PreviousPath, OldLine: line.oldLine, NewLine: line.newLine,
						BaseSHA: detail.BaseSHA, StartSHA: detail.StartSHA, HeadSHA: detail.HeadSHA,
					}
					a.changeRequests.lineDraft = ""
				}
			}))
			ui.Show(liveBool(func() bool {
				target := a.changeRequests.lineTarget
				return target != nil && target.Path == file.Path && target.OldLine == line.oldLine && target.NewLine == line.newLine
			}), func() {
				ui.Column().Style(s.Gap(6), s.Margin(3, 6, 6, 82)).Children(func() {
					ui.TextArea(bind(&a.changeRequests.lineDraft)).Placeholder(tr("Write a line comment using Markdown")).Label(tr("Comment on line")).Style(s.Height(64)).AutoFocus()
					ui.Row().Style(s.Justify(s.End), s.Gap(7)).Children(func() {
						navButton(tr("Cancel")).Disabled(busy).OnClick(handler(func() {
							a.changeRequests.lineTarget, a.changeRequests.lineDraft = nil, ""
						}))
						navPrimaryButton(tr("Post line comment")).
							Disabled(liveBool(func() bool {
								return a.changeRequests.mutationBusy || strings.TrimSpace(a.changeRequests.lineDraft) == ""
							})).
							OnClick(handler(func() {
								if target := a.changeRequests.lineTarget; target != nil {
									a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationLineComment, Body: a.changeRequests.lineDraft, Line: *target})
								}
							}))
					})
				})
			})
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
	var style forge.LabelStyle
	if detail := a.changeRequests.detail; detail != nil {
		style = detail.Side.Labels[name]
	}
	fill, ok := requestColor(style.Color)
	if !ok {
		labelPill(name)
		return
	}
	textColor, hasText := requestColor(style.TextColor)
	if !hasText {
		textColor = s.Palette.AccentText
	}
	text := s.Of(s.FontWeight(s.Bold), smallText(2), s.SingleLine(true))
	scope, value, scoped := strings.Cut(name, "::")
	if !scoped || scope == "" || value == "" {
		ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Radius(9), s.Padding(1, 8), s.Background(fill)).Children(func() {
			ui.Text(name).Style(text, s.TextColor(textColor))
		})
		return
	}
	ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Radius(9), s.BorderWidth(1), s.BorderColor(fill),
		s.Overflow(s.Clip)).Children(func() {
		ui.Box().Style(s.Padding(1, 7), s.Background(fill)).Children(func() {
			ui.Text(scope).Style(text, s.TextColor(textColor))
		})
		ui.Box().Style(s.Padding(1, 7), s.Background(s.Palette.Surface)).Children(func() {
			ui.Text(value).Style(text, s.TextColor(s.Palette.Text))
		})
	})
}

// changeRequestSidebar is the column beside the Overview: assignees, reviewers
// with their approvals, labels, milestone, time and participants.
func (a *app) changeRequestSidebar(detail forge.Detail) {
	muted := s.TextColor(s.Palette.TextMuted)
	side := detail.Side
	section := func(title string, body func()) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(7), s.Padding(0, 0, 12, 0)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Bold))
			body()
		})
	}
	none := func() { ui.Text(tr("None")).Style(muted) }
	person := func(p forge.Person, trailing func()) {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			a.personAvatar(p.Username, p.Avatar, 24)
			name := p.Name
			if name == "" {
				name = p.Username
			}
			ui.Text(name).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip("@" + p.Username)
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
				ui.Text(tr("All required approvals given")).Style(muted, smallText(1))
			}
			if len(side.Reviewers) == 0 {
				none()
			}
			for _, r := range side.Reviewers {
				person(r.Person, func() {
					if r.Approved {
						ui.Icon(checkCircleIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Success)).Tooltip(tr("Approved"))
					} else {
						ui.Box().Style(s.Width(14), s.Height(14), s.Radius(7), s.BorderWidth(1), s.BorderColor(s.Palette.TextMuted)).
							Tooltip(tr("Not approved yet"))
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
					ui.Text(tr("Estimate") + ": " + side.TimeEstimate).Style(muted)
				}
			})
		}
		if len(side.Participants) > 0 {
			ui.Divider()
			section(fmt.Sprintf("%d %s", len(side.Participants), tr("Participants")), func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
					for _, p := range side.Participants {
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

	m.Item(tr("Open in browser")).Disabled(!canOpen(item.URL)).OnClick(handler(func() {
		open(item.URL)
	}))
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
			sub.Item(label).Disabled(!canOpen(entry.target)).OnClick(handler(func() {
				open(entry.target)
			}))
		}
	})
	m.Submenu(tr("Copy"), func(sub *ui.Menu) {
		command := requestCheckoutCommand(item)
		sub.Item(tr("Link")).Disabled(item.URL == "").OnClick(handler(func() {
			a.notifyCopied(services, "request link", item.URL)
		}))
		sub.Item(tr("Number")).OnClick(handler(func() {
			a.notifyCopied(services, "request number", requestNumberText(item))
		}))
		sub.Item(tr("Title")).OnClick(handler(func() {
			a.notifyCopied(services, "request title", item.Title)
		}))
		sub.Separator()
		sub.Item(tr("Source branch name")).Disabled(item.SourceBranch == "").OnClick(handler(func() {
			a.notifyCopied(services, "branch name", item.SourceBranch)
		}))
		if !a.canMutateGitWorkspace() {
			return
		}
		sub.Item(tr("Checkout command")).Disabled(command == "").OnClick(handler(func() {
			a.notifyCopied(services, "checkout command", command)
		}))
	})
	if item.Author != "" {
		m.Separator()
		m.Item(trf("Show requests by %s", item.Author)).OnClick(handler(func() {
			choose()
			a.changeRequests.filters.Author = item.Author
			a.changeRequests.filterDraft = a.changeRequests.filters
			a.searchChangeRequests()
		}))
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

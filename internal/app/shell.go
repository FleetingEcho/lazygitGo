package app

import (
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The window chrome: one title bar over the tabs' pages. The bar is drawn by
// the app, because the system's is hidden (mygo.WindowOptions.TitleBarStyle),
// so its controls and the tabs share one row.
const (
	// maxRepositoryTabs caps the repositories one window reads at once, so a
	// window stays a place to work rather than a wall of tabs.
	maxRepositoryTabs = 10

	titleBarHeight float32 = 40
	tabPillHeight  float32 = 26
	tabStripGap    float32 = 4
	tabMinWidth    float32 = 36
	tabMaxWidth    float32 = 208
	// tabNarrowWidth is where a pill gives up its title so its close control
	// still fits: ten repositories and a picker at the window's smallest
	// width leave about that much room each.
	tabNarrowWidth float32 = 76
	// tabTinyWidth is where a pill has no room for its title or close control.
	tabTinyWidth      float32 = 34
	pinnedTabWidth    float32 = 46
	windowControlSize float32 = 32
	// windowControlsRoom is the room the drawn controls take: the four
	// buttons, their gaps, and the bar's trailing padding.
	windowControlsRoom float32 = 4*windowControlSize + 3*2 + 10
	// titleBarReserved is the room the bar's fixed parts take: its padding,
	// the app mark, the + and update buttons, the window controls, and their
	// gaps.
	titleBarReserved float32 = 286
)

// windowCornerRadius rounds the app's surface inside its transparent window.
// Windows rounds the window itself, at its own radius and only when it is not
// maximized, so a second, rounder corner inside it leaves a dark sliver there.
var windowCornerRadius = surfaceCornerRadius(runtime.GOOS)

func surfaceCornerRadius(goos string) float32 {
	if goos == "windows" {
		return 0
	}
	return 12
}

// systemWindowControls reports whether the platform draws the window controls
// itself, on the left as macOS's traffic lights: true there, where MyGo keeps
// them, and false on Linux and Windows, where the bar draws its own on the
// right. A test swaps it to check the macOS layout on any platform.
var systemWindowControls = runtime.GOOS == "darwin"

// tab is one page of the window: a repository, or the picker that opens one.
// It wraps an app of its own, so each page keeps its own reads, forms and
// terminal without touching its neighbours.
type tab struct {
	app    *app
	pinned bool
}

// repository reports whether the tab holds a repository, rather than the
// picker. A failed open falls back to the picker, so the tab that showed its
// error can be used to try another folder.
func (t *tab) repository() bool {
	if t.app == nil {
		return false
	}
	return t.app.state == stateReady || t.app.state == stateLoading
}

// isOverview reports whether the tab is the cross-repository Overview page.
// It holds no repository, yet it is not the picker either: the picker's
// bookkeeping (one per window, replaced by the repository it opens) must not
// apply to it.
func (t *tab) isOverview() bool {
	return t != nil && t.app != nil && t.app.overview != nil
}

// isHome reports whether the tab is the picker: neither a repository nor the
// Overview.
func (t *tab) isHome() bool {
	return t != nil && !t.repository() && !t.isOverview()
}

// path is the repository the tab reads, or the folder its picker points at:
// the folder lets a failed open keep its name and its way back.
func (t *tab) path() string {
	if t.app == nil {
		return ""
	}
	if t.app.location.Valid() {
		return t.app.location.String()
	}
	if t.app.state == stateReady {
		if root := strings.TrimSpace(t.app.snapshot.Root); root != "" {
			return root
		}
	}
	return strings.TrimSpace(t.app.path)
}

// linkedWorktree reports the opened checkout's identity, not merely whether
// its repository has other worktrees. Core-only snapshots do not guess: the
// indicator appears when the details identify the current worktree.
func (t *tab) linkedWorktree() bool {
	return t != nil && t.app != nil && t.app.state == stateReady && t.app.openedLinkedWorktree()
}

func (a *app) openedLinkedWorktree() bool {
	for _, worktree := range a.snapshot.Worktrees {
		if worktree.Current {
			return !worktree.Main
		}
	}
	return false
}

// title is the name the tab pill shows: the name the repository was given,
// its folder while it has none, or Home. A linked checkout says so in the
// title itself rather than relying on an ambiguous icon alone.
func (t *tab) title() string {
	if t.isOverview() {
		if def := t.app.overview.cur(); def != nil && strings.TrimSpace(def.Name) != "" {
			return def.Name
		}
		return tr("Overview")
	}
	title := tr("Home")
	if path := t.path(); path != "" {
		title = repoName(path)
		if t.app != nil {
			if name := t.app.recentNameFor(path); name != "" {
				title = name
			}
		}
	}
	if t.linkedWorktree() {
		title += " · " + tr("Worktree")
	}
	return title
}

// tooltip names the page under the pointer, so a pinned tab, which hides its
// title, still says where it goes.
func (t *tab) tooltip() string {
	if t.isOverview() {
		return tr("Overview — recent changes across your repositories")
	}
	if !t.repository() {
		if path := strings.TrimSpace(t.path()); path != "" {
			return path + " · " + tr("not open")
		}
		return tr("Home — open a repository")
	}
	path := t.path()
	if t.linkedWorktree() {
		path += " · " + tr("Linked worktree")
		if owner := t.app.openedMainWorktreePath(); owner != "" {
			path += "\n" + tr("Main worktree") + ": " + owner
		}
	}
	if t.pinned {
		path += " · " + tr("Pinned")
	}
	return path
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// shell is the window around the tabs: it owns the frame, the shared
// preferences, and the strip that switches pages. Closing a tab shuts its app
// down; the settings and the history keep their home in the shell.
type shell struct {
	nativeHelpItem *mygo.MenuItem
	window         *mygo.Window
	opener         repositoryOpener
	update         func(func())
	postMain       func(func())
	invalidate     func()

	settings       appSettings
	settingsLoaded bool
	pathUserData   string
	pathCache      string
	authorAvatars  *authorAvatarStore

	tabs   []*tab
	active int

	// tabFocus holds each tab pill's focus handle, so Up from a page's top
	// row and Left and Right along the strip can move the focus to a pill.
	// tabRing draws the focus ring those moves leave, which MyGo draws only
	// for its own Tab; tabReturn is the page button Down goes back to.
	tabFocus     map[*tab]*ui.Handle
	tabRing      bool
	tabReturn    int
	tabReturnApp *app

	// The shell-level palette overlays the active page without taking ownership
	// of repository records or ordinary application safety forms.
	palette commandPaletteState
	// activity is the Activity Center overlay across every open repository.
	activity activityCenterState
	// pending are the changes a menu, a shortcut or a click asked for while a
	// frame was reading the tabs; they run once the frame is built.
	pending []func()

	// windowVisible and windowFocused follow the window, so the repository
	// is only read again while the user can see it. Showing it, focusing it
	// or switching pages reads again at once; the timer then keeps it fresh.
	windowVisible bool
	windowFocused bool
	// refreshStop ends the auto-refresh timer when the window closes.
	refreshStop chan struct{}
	// resourceStop ends the resource monitor with the window.
	resourceStop chan struct{}
	// traySignature is what the tray menu last showed.
	traySignature string
	// availableUpdate is the version the updater's last automatic check
	// found. checkForUpdates opens its native window; both are seams so the
	// shell's UI tests do not need a running MyGo application.
	availableUpdate string
	lastUpdateCheck time.Time
	updaterEnabled  bool
	checkForUpdates func()
	stopUpdateWatch func()
	packageUpdate   packageUpdateState

	// crash is a fault caught while drawing the chrome. The title bar falls
	// back to a safe screen rather than taking the window with it.
	crash string
	title string

	// tabColorTab names the tab whose color panel is open, nil while the
	// palette picker is closed; tabColorOpen follows the popover's own
	// open state; tabColorCustom carries the ColorWell's live value.
	tabColorTab    *tab
	tabColorOpen   bool
	tabColorCustom style.Color

	// tabsSaved is what the open-tabs file last held, so a frame writes only
	// when the tabs changed.
	tabsSaved string
}

// newShell builds the window's frame without a window yet: a test builds one
// on its own, and the real app hands it a mygo.Window right after.
func newShell(opener repositoryOpener) *shell {
	s := &shell{
		opener:          opener,
		update:          func(fn func()) { fn() },
		invalidate:      func() {},
		checkForUpdates: func() {},
		settings:        defaultSettings(),
		settingsLoaded:  true,
		// The app opens its window: a shell built before one exists is a
		// test's, and a test drives autoRefreshTick itself.
		windowVisible: true,
		windowFocused: true,
	}
	// Tests without a native window retain their update collector. The real
	// window replaces this with mygo.RunOnMain, which does not repaint itself.
	s.postMain = func(fn func()) { s.update(fn) }
	return s
}

// loadPreferences reads the settings and resolves the directory the history
// lives in. It runs once the window exists, because MyGo resolves that
// directory from the application.
func (s *shell) loadPreferences() {
	s.settings = defaultSettings()
	if s.window != nil {
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			s.pathUserData = dir
		}
		if dir, err := mygo.App.Path(mygo.PathCache); err == nil {
			s.pathCache = dir
		}
	}
	if s.pathUserData != "" {
		s.settings = normalizeSettings(loadAppSettings(s.pathUserData))
		setCodeSearchIndexLimitGiB(s.settings.CodeSearchIndexLimitGiB)
		applyHostingToolPaths(s.settings)
	}
	s.settingsLoaded = true
	setResourceReadoutVisible(toolbarActionVisible(s.settings.HiddenStatusActions, "resource-usage"))
	currentLanguage = normalizeLanguage(s.settings.Language)
	quitOnClose = s.settings.QuitOnClose
}

// start fills the window with its first page: the picker, or the repository
// the app was launched with.
func (s *shell) start(path string) {
	path = strings.TrimSpace(path)
	if path == "" && s.restoreTabs() {
		s.startCacheGC()
		return
	}
	t := s.newTab(path)
	s.tabs = []*tab{t}
	s.active = 0
	s.pushSettings(t.app)
	if path != "" {
		t.app.beginOpenWithPolicy(openAllowPlainEditor)
	}
	s.startCacheGC()
}

// startCacheGC bounds repository cache storage once per launch. The history
// read itself is asynchronous, so the GC loads the stored cards on its own
// goroutine instead of treating the not-yet-loaded in-memory list as empty.
func (s *shell) startCacheGC() {
	a := s.activeApp()
	if a == nil || (s.pathCache == "" && s.pathUserData == "") {
		return
	}
	ownership := repositoryCacheOwnership{cacheDir: s.pathCache, dataDir: s.pathUserData}
	if a.cacheOpenRoots != nil {
		ownership.roots = a.cacheOpenRoots()
	}
	cacheCleanupAsync(func() {
		defer a.recoverBackground()
		gcRepositoryCaches(ownership, time.Now())
	})
}

// newTab makes a page of its own around the shared preferences. The hooks let
// the app ask the window for another tab, or give itself up, without knowing
// there is a shell at all: an app built by a test keeps them nil.
func (s *shell) newTab(path string) *tab {
	a := newApp(s.opener)
	a.window = s.window
	a.authorAvatars = s.authorAvatars
	// Run every page's callbacks on the UI thread, but paint only when that
	// page is active or its tab metadata changed. Window.Update cannot make
	// that distinction: it repaints the visible page after every callback,
	// including no-op and stale results belonging to a background page.
	a.update = func(fn func()) {
		s.postMain(func() {
			s.updateAppChanged(a, func() bool {
				fn()
				return true
			})
		})
	}
	a.updateChanged = func(fn func() bool) {
		s.postMain(func() { s.updateAppChanged(a, fn) })
	}
	a.pathUserData = s.pathUserData
	a.pathCache = s.pathCache
	a.path = path
	a.checkForUpdates = func() { s.checkForUpdates() }
	a.focusChromeAbove = func(button int) { s.focusTabPill(a, button) }
	a.installTerminalCommand = func() { s.installCLICommandFromPalette(a) }
	a.updateInfo = s.updateInfo
	a.openTab = func(path string, policy openPolicy) {
		s.request(func() { s.openTabWithPolicy(path, policy) })
	}
	a.openOverviewCommitTab = func(path string, commit repository.Commit) {
		s.request(func() { s.openOverviewCommitTab(path, commit) })
	}
	a.openTerminalTab = func(path string) {
		s.request(func() { s.openTabWithPolicyAndTerminal(path, openGitOnly, true) })
	}
	a.openHomeTab = func() {
		s.request(s.showHome)
	}
	a.openOverviewTab = func(id string, intent overviewIntent) {
		s.request(func() { s.showOverview(id, intent) })
	}
	a.claimOpen = func(path string) bool {
		if s.claimOpen(a, path) {
			return true
		}
		// beginOpen asks this before it closes the previous session, giving its
		// transfer queue a cancellation signal before the SSH client goes away.
		a.shutdownRemoteTransfers()
		return false
	}
	a.closeTab = func() { s.closeTabFor(a) }
	a.onRecentRenamed = func(path, name string) { s.spreadRecentName(a, path, name) }
	a.onHostingAccessChanged = func() { s.spreadHostingAccess(a) }
	a.cacheOpenRoots = func() []string {
		roots := make([]string, 0, len(s.tabs))
		for _, t := range s.tabs {
			if t != nil && t.app != nil && t.app.snapshot.Root != "" {
				roots = append(roots, t.app.snapshot.Root)
			}
		}
		return roots
	}
	a.onCachesCleared = func() {
		for _, t := range s.tabs {
			if t != nil && t.app != nil {
				// Reset without resuming here: an explicit clear must not
				// immediately rebuild the active repository's index. Search
				// and tab activation revalidate on demand.
				t.app.resetCodeSearchIndex()
			}
		}
	}
	a.onZoektPreferenceChanged = func(root string) {
		for _, t := range s.tabs {
			if t == nil || t.app == nil || t.app.currentZoektRepositoryRoot() != root {
				continue
			}
			// propagate the preference here as well as through the next
			// pushSettings: a non-visible tab must also stop its builders now.
			t.app.settings.ZoektDisabledRepositories = append([]string(nil), a.settings.ZoektDisabledRepositories...)
			t.app.resetCodeSearchIndex()
		}
	}
	a.shellOverlayOpen = func() bool { return s.palette.open || s.activity.open }
	a.showActivityCenter = func() { s.openActivityCenter() }
	a.showContributors = func() { s.openActivityCenterView(activityViewContributors) }
	a.showCommandPalette = func() { s.openCommandPalette(nil) }
	a.recordHistorySearch = func(query repository.HistoryChangeQuery) {
		s.recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistoryCode, Text: query.Text, CodeQuery: &query})
	}
	a.invokeCommand = func(id commandID) commandInvokeResult { return s.invokeCommand(id) }
	a.resolveCommand = s.commandStateFor
	a.openActivityTarget = func(target activityTarget) activityOpenResult {
		return (activityFeed{}).Open(s.commandContext(), target)
	}
	a.externalRefresh = func() {
		if s.windowVisible && s.windowFocused && s.activeApp() == a {
			a.requestQuietRefresh()
		}
	}
	a.code.searchIndexActive = func() bool {
		return s.windowVisible && s.windowFocused && s.activeApp() == a
	}
	a.loadHistory()
	s.pushSettings(a)
	return &tab{app: a}
}

// updateAppChanged paints page content only when its tab is active. A hidden
// page still updates its model, and a changed tab title or repository state
// paints the strip; activation paints the rest of the stored page.
func (s *shell) updateAppChanged(a *app, fn func() bool) {
	t := s.tabOf(a)
	repository, path, title := false, "", ""
	if t != nil {
		repository, path, title = t.repository(), t.path(), t.title()
	}
	filesWereLoading := a.code.filesLoading
	changed := fn()
	if s.activeApp() == a {
		// File listing can finish while the palette is showing its results
		// over a page other than the Editor.
		mode, _ := commandQueryMode(s.palette.query)
		paletteFilesReady := filesWereLoading && !a.code.filesLoading &&
			s.palette.open && s.palette.target == nil && (mode == '^' || mode == '/' && !s.palette.filesChangedOnly)
		if changed || paletteFilesReady {
			s.invalidate()
		}
		return
	}
	if changed && t != nil && s.indexOf(t) >= 0 &&
		(t.repository() != repository || t.path() != path || t.title() != title) {
		s.refreshTitle()
		s.invalidate()
	}
}

// view draws the window: the title bar, then the active tab's page.
func (s *shell) view() {
	// A menu or a shortcut asks for its change while a frame reads the tabs:
	// what landed after the last pass is applied before this one builds, and
	// what lands while it builds is applied once it is done. Either way the
	// frame is never reading a slice that changes under it.
	c := ui.Current()
	defer s.recoverView()
	defer s.applyPending()
	s.applyPending()
	if s.authorAvatars != nil {
		s.authorAvatars.beginFrame(s.windowVisible)
	}
	// CornerRadius only rounds native frameless windows on macOS and Windows.
	// Clear the root instead, then clip the app surface on every platform;
	// keeping the native hidden-title-bar frame preserves its resize edges.
	c.Root().Style(style.Background(style.Transparent))
	if s.crash != "" {
		s.crashView()
		return
	}

	// The System theme resolves against the window's own light or dark
	// appearance, which a palette set below would hide; keep it from before.
	systemDark := c.Theme().Dark
	s.pullSettings()
	s.persistTabs()
	currentLanguage = normalizeLanguage(s.settings.Language)
	quitOnClose = s.settings.QuitOnClose
	c.SetTheme(themeForSettingsCached(s.settings, systemDark))
	s.refreshTitle()
	s.registerShortcuts()

	// The page starts below the title bar and its divider, and the
	// notifications start below that, on the page's own top edge.
	chrome := max(float32(titleBarHeight), c.TitleBar().Height) + 1
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(windowCornerRadius), style.Overflow(style.Clip), style.Background(style.Palette.Background)).Children(func() {
		s.titleBarView()
		ui.Divider()
		ui.Column().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
			if a := s.activeApp(); a != nil {
				a.frame(systemDark, chrome)
				s.refreshNativeHelpEnabled()
			}
		})
	})
	// Shell overlays are installed after page content, so they cover the full
	// window while existing app safety modals retain opening priority.
	s.commandPaletteView()
	s.activityCenterView()
	s.packageUpdateView()

	// The page settles its own theme through the shared context. Clear the
	// root last so neither that call nor the shell's replaces the transparent
	// corner cutouts with the palette's window-sized background.
	c.Root().Style(style.Background(style.Transparent))
}

// recoverView contains a fault in the chrome, as the app contains one in a
// page: the safe screen draws on the next pass.
func (s *shell) recoverView() {
	c := ui.Current()
	r := recover()
	if r == nil || s.crash != "" {
		return
	}
	s.crash = describeFault(r)
	if a := s.activeApp(); a != nil && a.commandLog != nil {
		a.commandLog.Note("Unexpected window chrome failure: " + s.crash)
	}
	if c != nil {
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
}

// crashView keeps the window useful when its chrome failed: the message, and
// a way to try the frame again.
func (s *shell) crashView() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(14), style.Padding(28), style.Radius(windowCornerRadius), style.Overflow(style.Clip), style.Background(style.Palette.
		Background)).Children(func() {
		// TODO(mygo 1.0): .Background(style.Palette.Danger.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(52), style.Height(52), style.Radius(14), style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.
			Danger.Alpha(0.14))).Children(func() {
			ui.Icon(conflictIcon).Style(style.FontSize(26), style.TextColor(style.Palette.Danger))
		})
		ui.Text(tr("This window hit an unexpected problem")).Style(style.FontSize(21), style.FontWeight(style.Bold), style.TextAlign(style.Center))
		ui.Text(s.crash).Style(style.TextColor(style.Palette.Danger), style.TextAlign(style.Center), style.MaxWidth(560)).Selectable()
		ui.Row().Style(style.Gap(8)).Children(func() {
			// TODO(mygo 1.0): this handler changes s.crash, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			navPrimaryButton(tr("Try again")).OnClick(func() {
				s.crash = ""
			})
		})
	})
}

// applyPending runs what the last frame asked for, in the order it was asked.
func (s *shell) applyPending() {
	for len(s.pending) > 0 {
		fn := s.pending[0]
		s.pending = s.pending[1:]
		fn()
	}
}

// request queues a change to the window's pages and asks for the frame that
// applies it.
func (s *shell) request(fn func()) {
	s.pending = append(s.pending, fn)
	s.invalidate()
}

func cloneHostingConfiguration(accounts []hostingAccount, bindings map[string]hostingBinding) ([]hostingAccount, map[string]hostingBinding) {
	accounts = append([]hostingAccount(nil), accounts...)
	for index := range accounts {
		accounts[index].Aliases = append([]string(nil), accounts[index].Aliases...)
	}
	clonedBindings := make(map[string]hostingBinding, len(bindings))
	for path, binding := range bindings {
		clonedBindings[path] = binding
	}
	return accounts, clonedBindings
}

// spreadHostingAccess shares profile edits with every open page. Tokens never
// pass through settings; the keychain is addressed by the same profile ID.
func (s *shell) spreadHostingAccess(source *app) {
	if source == nil {
		return
	}
	accounts, bindings := cloneHostingConfiguration(source.settings.HostingAccounts, source.settings.HostingBindings)
	s.settings.HostingAccounts, s.settings.HostingBindings = accounts, bindings
	s.settings.HostingToolPaths = source.settings.HostingToolPaths
	for _, tab := range s.tabs {
		if tab == nil || tab.app == nil || tab.app == source {
			continue
		}
		tab.app.settings.HostingAccounts, tab.app.settings.HostingBindings = cloneHostingConfiguration(accounts, bindings)
		tab.app.settings.HostingToolPaths = source.settings.HostingToolPaths
		if tab.app.session != nil {
			if tab.app.changeRequests.loaded || tab.app.changeRequests.loading || tab.app.workspaceTab == sectionPullRequests {
				tab.app.reloadChangeRequestsAfterAccessChange()
			} else {
				tab.app.applyHostingAccess(tab.app.session)
			}
		}
	}
}

// pullSettings takes the preferences the active page edited, so the chrome and
// the next page it switches to share them.
func (s *shell) pullSettings() {
	a := s.activeApp()
	if a == nil {
		return
	}
	s.settings = a.settings
	s.settingsLoaded = a.settingsLoaded
	setResourceReadoutVisible(toolbarActionVisible(s.settings.HiddenStatusActions, "resource-usage"))
	// The safety journal switch is the window's, read by every tab's session.
	repository.SetSafetyJournalEnabled(a.settings.EnableSafetyJournal)
}

// pushSettings gives a page the window's preferences, with the toggles the
// settings modal mirrors into an app.
func (s *shell) pushSettings(a *app) {
	if a == nil {
		return
	}
	a.settings = s.settings
	a.settingsLoaded = s.settingsLoaded
	a.pathUserData = s.pathUserData
	a.pathCache = s.pathCache
	a.diffSplit = s.settings.DiffSplit
	a.diffWrap = s.settings.DiffWrap
	diffConnectors.Store(!s.settings.DiffConnectorsOff)
	diffMovedLines.Store(s.settings.ShowMovedLines)
	singleFolderFoldingOff.Store(s.settings.NoFoldSingleFolders)
	a.commitDetailsLayout = s.settings.CommitDetailsLayout
	a.ignoreUntracked = s.settings.IgnoreUntracked
	a.ensureVisibleSection()
}

// activeTab is the page on screen, nil while the window has none.
func (s *shell) activeTab() *tab {
	if s.active < 0 || s.active >= len(s.tabs) {
		return nil
	}
	return s.tabs[s.active]
}

// activeApp is the app of the page on screen.
func (s *shell) activeApp() *app {
	if t := s.activeTab(); t != nil {
		return t.app
	}
	return nil
}

// indexOf finds a page after the tabs moved, so a queued action still names
// the page the user chose rather than the place it used to hold.
func (s *shell) indexOf(t *tab) int {
	for i, candidate := range s.tabs {
		if candidate == t {
			return i
		}
	}
	return -1
}

// tabOf finds the page an app belongs to.
func (s *shell) tabOf(a *app) *tab {
	for _, t := range s.tabs {
		if t.app == a {
			return t
		}
	}
	return nil
}

// hasHome reports whether the window already has the picker open, which the
// + button shows instead of adding a second one.
func (s *shell) hasHome() bool {
	for _, t := range s.tabs {
		if t.isHome() {
			return true
		}
	}
	return false
}

// repositoryCount is the number of pages that read a repository, which the cap
// counts; the picker is always allowed on top.
func (s *shell) repositoryCount() int {
	count := 0
	for _, t := range s.tabs {
		if t.repository() {
			count++
		}
	}
	return count
}

// activate switches the window to a page, carrying the preferences across.
func (s *shell) activate(i int) {
	if i < 0 || i >= len(s.tabs) {
		return
	}
	// The page leaving saves the keys typed into its panes: it gets no frame
	// of its own once the switch is made.
	if prev := s.activeApp(); prev != nil {
		prev.flushEdits()
	}
	s.pullSettings()
	s.active = i
	s.pushSettings(s.tabs[i].app)
	s.refreshTitle()
	s.invalidate()
	// Index reads follow the repository and window lifecycle: switching back
	// to a hidden page revalidates its index before it is offered to search.
	s.tabs[i].app.resumeCodeSearchIndex()
	// The page coming in may have been hidden while its repository moved:
	// read it again so it shows what Git holds now.
	s.tabs[i].app.requestAmbientRefresh()
}

// activateTab is activate for a page that may have moved.
func (s *shell) activateTab(t *tab) {
	if i := s.indexOf(t); i >= 0 {
		s.activate(i)
	}
}

// startAutoRefresh starts the timer that keeps the pages current with their
// repositories. It runs only while the window is visible and focused, so a
// window in the tray costs nothing, and it stops when the window closes.
func (s *shell) startAutoRefresh() {
	if s.window == nil || s.refreshStop != nil {
		return
	}
	stop := make(chan struct{})
	s.refreshStop = stop
	go func() {
		ticker := time.NewTicker(autoRefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				// A tick starts an asynchronous read; it changes no pixels by
				// itself, so it must not repaint the whole window either.
				mygo.RunOnMain(s.autoRefreshTick)
			}
		}
	}()
}

// autoRefreshTick reads the active page's repository again if the user can
// see the window. It runs on the main thread, where the state lives.
func (s *shell) autoRefreshTick() {
	s.syncTrayMenu(false)
	if !s.windowVisible || !s.windowFocused {
		return
	}
	s.refreshActiveTab()
}

// handleWindowShown records that the window is visible again and reads every page:
// what another app changed while it was in the tray is there when it opens,
// not after an F5.
func (s *shell) handleWindowShown() {
	s.windowVisible = true
	if a := s.activeApp(); a != nil {
		a.resumeCodeSearchIndex()
	}
	s.refreshAllTabs()
}

// handleWindowFocused records that the window took focus, as switching back to it
// does, and reads the page on screen.
func (s *shell) handleWindowFocused() {
	s.windowVisible = true
	s.windowFocused = true
	if a := s.activeApp(); a != nil {
		a.resumeCodeSearchIndex()
	}
	s.refreshActiveTab()
}

// handleWindowBlurred records that the window lost focus: its pages keep their
// state, and the timer stands aside until it is back.
func (s *shell) handleWindowBlurred() {
	s.windowFocused = false
}

// handleWindowHidden records that the window went to the tray.
func (s *shell) handleWindowHidden() {
	s.windowVisible = false
	s.syncTrayMenu(false)
	s.windowFocused = false
	if s.authorAvatars != nil {
		s.authorAvatars.beginFrame(false)
	}
}

// refreshActiveTab reads the repository of the page on screen again.
func (s *shell) refreshActiveTab() {
	if a := s.activeApp(); a != nil {
		a.requestAmbientRefresh()
	}
}

// refreshAllTabs reads every open repository again, which is what reopening
// the window after it was hidden asks for.
func (s *shell) refreshAllTabs() {
	for _, t := range s.tabs {
		if t.app != nil {
			t.app.requestAmbientRefresh()
		}
	}
}

// cycleTab moves through the pages, wrapping at either end.
func (s *shell) cycleTab(delta int) {
	if len(s.tabs) < 2 {
		return
	}
	i := (s.active + delta) % len(s.tabs)
	if i < 0 {
		i += len(s.tabs)
	}
	s.activate(i)
}

// refreshTitle names the active page in the window's title, so the task bar
// and the window list tell the windows apart.
func (s *shell) refreshTitle() {
	if s.window == nil {
		return
	}
	title := appName
	if t := s.activeTab(); t != nil && t.repository() {
		if name := t.title(); name != "" {
			title = name + " — " + appName
		}
	}
	// The tray shows the same repository state, so it follows the same hook.
	s.syncTrayMenu(false)
	if title == s.title {
		return
	}
	s.title = title
	s.window.SetTitle(title)
}

// cleanRepoPath resolves a folder the same way each time, so "/work/repo",
// "/work/./repo" and a symbolic link to it are recognised as one repository.
func cleanRepoPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if remote, ok := canonicalRemoteReference(path); ok {
		return remote
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Clean(path)
}

// tabForPath finds the page that already reads a repository, leaving out the
// page that is asking (a picker named after the folder it points at).
func (s *shell) tabForPath(path string, except *app) *tab {
	want := cleanRepoPath(path)
	if want == "" {
		return nil
	}
	for _, t := range s.tabs {
		if t.app == except || !t.repository() {
			continue
		}
		if cleanRepoPath(t.path()) == want {
			return t
		}
	}
	return nil
}

// isPicker reports whether a page is the picker: not reading a repository, and
// not on its way to one.
func (s *shell) isPicker(a *app) bool {
	return a != nil && a.overview == nil && a.state != stateReady && a.state != stateLoading
}

// claimOpen is the hook beginOpen calls first. It reports whether the window
// took the open over: the repository already has a tab, which is switched to
// (and the picker that led there is put away), or the window has reached its
// cap. Otherwise the open runs in the page that asked.
func (s *shell) claimOpen(from *app, path string) bool {
	if existing := s.tabForPath(path, from); existing != nil {
		picker := s.isPicker(from)
		s.request(func() {
			if picker {
				if t := s.tabOf(from); t != nil {
					s.closeTab(t)
				}
			}
			s.activateTab(existing)
		})
		return true
	}
	if s.isPicker(from) && s.repositoryCount() >= maxRepositoryTabs {
		s.notifyTabLimit(from)
		return true
	}
	return false
}

// showHome shows the picker: the tab that already holds it, or a new one when
// the window has room. The + button and Ctrl+T lead here.
func (s *shell) showHome() {
	for i, t := range s.tabs {
		if t.isHome() {
			s.activate(i)
			return
		}
	}
	if s.repositoryCount() >= maxRepositoryTabs {
		s.notifyTabLimit(s.activeApp())
		return
	}
	t := s.newTab("")
	s.tabs = append(s.tabs, t)
	s.activate(s.indexOf(t))
}

// showOverview shows the Overview page: the tab that already holds it, or a
// new one. id names the Overview to show ("" keeps the last one) and intent
// what to do on arrival. It reads no repository itself, so the repository cap
// does not apply.
func (s *shell) showOverview(id string, intent overviewIntent) {
	// Each Overview gets its own tab, so two can be open side by side. One
	// that is already open is brought forward, not read again.
	for i, t := range s.tabs {
		if !t.isOverview() || intent == overviewCreate {
			continue
		}
		shown := t.app.overview.cur()
		if id == "" || (shown != nil && shown.ID == id) {
			s.activate(i)
			if intent == overviewEdit {
				t.app.applyOverviewRequest(id, intent)
			}
			return
		}
	}
	t := s.newTab("")
	t.app.overview = newOverviewState()
	s.tabs = append(s.tabs, t)
	s.activate(s.indexOf(t))
	t.app.applyOverviewRequest(id, intent)
}

// openSecondInstance handles a command forwarded to the running app. A plain
// launch only restores the window; a path uses the caller's working directory
// and opens the repository once in the existing tab set.
func (s *shell) openSecondInstance(args []string, workingDir string) {
	if path := launchPathFrom(workingDir, args); path != "" {
		s.openTabWithPolicy(path, openAllowPlainEditor)
	}
	if s.window != nil {
		s.window.Show()
		s.window.Focus()
	}
}

// openTab opens a repository in a page of its own, for the picker's "Open in
// new tab". An already open repository is switched to instead of duplicated.
func (s *shell) openTab(path string) {
	s.openTabWithPolicy(path, openGitOnly)
}

func (s *shell) openTabWithPolicy(path string, policy openPolicy) {
	s.openTabWithPolicyAndTerminal(path, policy, false)
}

func (s *shell) openOverviewCommitTab(path string, commit repository.Commit) {
	existing := s.tabForPath(path, nil)
	if existing != nil && existing.app.editorOnlyWorkspace() {
		existing = s.tabForPath(path, existing.app)
	}
	if existing != nil && !existing.app.editorOnlyWorkspace() {
		a := existing.app
		a.overviewCommitTarget = commit
		s.activateTab(existing)
		if a.state == stateReady {
			a.openOverviewCommitInHistory(commit)
		}
		return
	}
	if s.repositoryCount() >= maxRepositoryTabs {
		s.notifyTabLimit(s.activeApp())
		return
	}
	t := s.newTab(path)
	s.tabs = append(s.tabs, t)
	s.activate(s.indexOf(t))
	t.app.beginOpenWithCommit(openGitOnly, commit)
}

// openTabWithPolicyAndTerminal applies a terminal request to the actual
// destination tab. Starting it before a successful open would use an empty or
// previous repository root, so the app defers it until installation succeeds.
func (s *shell) openTabWithPolicyAndTerminal(path string, policy openPolicy, showTerminal bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	if existing := s.tabForPath(path, nil); existing != nil {
		s.activateTab(existing)
		if showTerminal {
			existing.app.openTerminalWhenReady()
		}
		return
	}
	if s.repositoryCount() >= maxRepositoryTabs {
		s.notifyTabLimit(s.activeApp())
		return
	}
	t := s.newTab(path)
	s.tabs = append(s.tabs, t)
	s.activate(s.indexOf(t))
	t.app.beginOpenWithPolicy(policy)
	if showTerminal {
		t.app.openTerminalWhenReady()
	}
}

// prepareTabsShutdown flushes pending editors without removing any page. Only
// after every page reports success may its final synchronous teardown run. A
// failed save therefore leaves the complete set of tabs and sessions intact.
func (s *shell) prepareTabsShutdown(tabs []*tab, run func()) {
	if len(tabs) == 0 {
		run()
		return
	}
	candidate := tabs[0]
	if candidate == nil || candidate.app == nil {
		s.prepareTabsShutdown(tabs[1:], run)
		return
	}
	candidate.app.prepareShutdown(func(ok bool) {
		if !ok {
			return
		}
		s.prepareTabsShutdown(tabs[1:], run)
	})
}

// shutdownApp performs final teardown after prepareTabsShutdown succeeds. The
// transfer queue closes off the UI thread; Main joins outstanding closes on exit.
func (s *shell) shutdownApp(a *app) {
	if a == nil {
		return
	}
	a.shutdownRemoteTransfers()
	a.shutdown()
}

// closeTabFor gives up the page an app belongs to, as the app's crash screen
// and its "Back to repositories" ask.
func (s *shell) closeTabFor(a *app) {
	if t := s.tabOf(a); t != nil {
		s.request(func() { s.closeTab(t) })
		return
	}
	s.prepareTabsShutdown([]*tab{{app: a}}, func() { s.shutdownApp(a) })
}

// canClose reports whether closing a page would leave the window with a page:
// the last picker stays, and a lone repository leaves a fresh picker behind.
func (s *shell) canClose(t *tab) bool {
	return len(s.tabs) > 1 || t.repository() || t.isOverview()
}

// closeTab closes a page. The last page is never dropped to nothing: a lone
// repository leaves the picker behind, and a lone picker stays.
func (s *shell) closeTab(t *tab) {
	s.confirmCodeTabs([]*tab{t}, func() { s.closeTabConfirmed(t) })
}

// confirmCodeTabs visits each affected repository, showing its unsaved prompt
// before any page is removed. Cancelling leaves every page intact.
func (s *shell) confirmCodeTabs(tabs []*tab, run func()) {
	for index, candidate := range tabs {
		if s.indexOf(candidate) < 0 || len(candidate.app.dirtyCodePaths()) == 0 {
			continue
		}
		s.activate(s.indexOf(candidate))
		candidate.app.confirmCodeChanges(candidate.app.dirtyCodePaths(), func() {
			s.confirmCodeTabs(tabs[index+1:], run)
		})
		s.invalidate()
		return
	}
	run()
}

func (s *shell) closeTabConfirmed(t *tab) {
	if s.indexOf(t) < 0 {
		return
	}
	if len(s.tabs) == 1 && !t.repository() && !t.isOverview() {
		return
	}
	s.prepareTabsShutdown([]*tab{t}, func() {
		i := s.indexOf(t)
		if i < 0 {
			return
		}
		if len(s.tabs) == 1 {
			s.shutdownApp(t.app)
			s.tabs[0] = s.newTab("")
			s.active = 0
			s.pushSettings(s.tabs[0].app)
			s.refreshTitle()
			s.invalidate()
			return
		}
		wasActive := s.activeTab()
		s.shutdownApp(t.app)
		s.tabs = append(s.tabs[:i], s.tabs[i+1:]...)
		s.reindex(wasActive)
		s.invalidate()
	})
}

// closeOthers closes every page that can be closed besides t, keeping pinned
// pages as Chrome does.
func (s *shell) closeOthers(t *tab) {
	var closing []*tab
	for _, candidate := range s.tabs {
		if candidate != t && !candidate.pinned {
			closing = append(closing, candidate)
		}
	}
	s.confirmCodeTabs(closing, func() { s.closeOthersConfirmed(t) })
}

func (s *shell) closeOthersConfirmed(t *tab) {
	if s.indexOf(t) < 0 {
		return
	}
	var closing []*tab
	for _, candidate := range s.tabs {
		if candidate != t && !candidate.pinned {
			closing = append(closing, candidate)
		}
	}
	s.prepareTabsShutdown(closing, func() {
		wasActive := s.activeTab()
		targets := make(map[*tab]bool, len(closing))
		for _, candidate := range closing {
			targets[candidate] = true
		}
		kept := make([]*tab, 0, len(s.tabs))
		for _, candidate := range s.tabs {
			if !targets[candidate] {
				kept = append(kept, candidate)
				continue
			}
			s.shutdownApp(candidate.app)
		}
		s.tabs = kept
		s.reindex(wasActive)
		// The page that led here stays on screen when the one it replaced was
		// the page the user was reading.
		if wasActive != nil && s.indexOf(wasActive) < 0 {
			s.activate(s.indexOf(t))
		}
		s.invalidate()
	})
}

// closeRight closes the pages after t that can be closed, leaving pinned ones.
func (s *shell) closeRight(t *tab) {
	index := s.indexOf(t)
	if index < 0 {
		return
	}
	var closing []*tab
	for _, candidate := range s.tabs[index+1:] {
		if !candidate.pinned {
			closing = append(closing, candidate)
		}
	}
	s.confirmCodeTabs(closing, func() { s.closeRightConfirmed(t) })
}

func (s *shell) closeRightConfirmed(t *tab) {
	i := s.indexOf(t)
	if i < 0 {
		return
	}
	var closing []*tab
	for _, candidate := range s.tabs[i+1:] {
		if !candidate.pinned {
			closing = append(closing, candidate)
		}
	}
	s.prepareTabsShutdown(closing, func() {
		wasActive := s.activeTab()
		targets := make(map[*tab]bool, len(closing))
		for _, candidate := range closing {
			targets[candidate] = true
		}
		kept := make([]*tab, 0, len(s.tabs))
		for _, candidate := range s.tabs {
			if targets[candidate] {
				s.shutdownApp(candidate.app)
				continue
			}
			kept = append(kept, candidate)
		}
		s.tabs = kept
		s.reindex(wasActive)
		s.invalidate()
	})
}

// closeAll closes every page and leaves the picker in the window.
func (s *shell) closeAll() {
	s.confirmCodeTabs(append([]*tab(nil), s.tabs...), s.closeAllConfirmed)
}

func (s *shell) closeAllConfirmed() {
	closing := append([]*tab(nil), s.tabs...)
	s.prepareTabsShutdown(closing, func() {
		for _, t := range closing {
			if s.indexOf(t) >= 0 {
				s.shutdownApp(t.app)
			}
		}
		s.tabs = nil
		s.active = 0
		t := s.newTab("")
		s.tabs = []*tab{t}
		s.pushSettings(t.app)
		s.refreshTitle()
		s.invalidate()
	})
}

// reindex points the window at the page that was active before pages went
// away, or at the nearest one that is left.
func (s *shell) reindex(active *tab) {
	if i := s.indexOf(active); i >= 0 {
		s.active = i
	} else if s.active >= len(s.tabs) {
		s.active = len(s.tabs) - 1
	}
	if s.active < 0 {
		s.active = 0
	}
	s.pushSettings(s.activeApp())
	s.refreshTitle()
}

// togglePin pins a page to the front, or lets it back among the others.
func (s *shell) togglePin(t *tab) {
	i := s.indexOf(t)
	if i < 0 {
		return
	}
	s.pullSettings()
	t.pinned = !t.pinned
	pinned := make([]*tab, 0, len(s.tabs))
	for _, candidate := range s.tabs {
		if candidate.pinned {
			pinned = append(pinned, candidate)
		}
	}
	for _, candidate := range s.tabs {
		if !candidate.pinned {
			pinned = append(pinned, candidate)
		}
	}
	s.tabs = pinned
	s.active = s.indexOf(t)
	s.invalidate()
}

// hasOtherClosable reports whether "Close other tabs" would close anything.
func (s *shell) hasOtherClosable(t *tab) bool {
	for _, candidate := range s.tabs {
		if candidate != t && !candidate.pinned {
			return true
		}
	}
	return false
}

// hasClosableRight reports whether "Close tabs to the right" would close
// anything.
func (s *shell) hasClosableRight(t *tab) bool {
	i := s.indexOf(t)
	if i < 0 {
		return false
	}
	for j := i + 1; j < len(s.tabs); j++ {
		if !s.tabs[j].pinned {
			return true
		}
	}
	return false
}

// notifyTabLimit explains why another repository cannot open.
func (s *shell) notifyTabLimit(a *app) {
	if a == nil {
		return
	}
	a.notify("error", "Tab limit reached",
		trf("lazygitGo keeps up to %d repositories open at once. Close a tab before opening another.",
			maxRepositoryTabs))
	s.invalidate()
}

// registerShortcuts installs the chrome's keys. They stand aside while a
// page's dialog owns the keyboard, and while every shortcut is switched off.
func (s *shell) registerShortcuts() {
	if s.settings.DisableShortcuts || s.palette.open || s.activity.open {
		return
	}
	if a := s.activeApp(); a != nil && a.modalOpen() {
		return
	}
	s.onShortcut(ui.Cmd|ui.Shift, ui.KeyP, shortcut("commands/palette", cmdShortcutChord()+"+Shift+P", tr("Open Command Palette")), func() { s.openCommandPalette() })
	s.onShortcut(ui.Cmd, ui.KeyP, shortcut("commands/find-file", cmdShortcutChord()+"+P", tr("Search files")), func() { s.openCommandPaletteWithQuery("/") })
	s.onShortcut(ui.Cmd|ui.Shift, ui.KeyA, shortcut("activity/open", cmdShortcutChord()+"+Shift+A", tr("Open Activity Center")), func() { s.openActivityCenter() })
	s.onShortcut(ui.Cmd, ui.KeyT, shortcut("tabs/new-home", cmdShortcutChord()+"+T", tr("Open a new tab or the picker")), func() { s.request(s.showHome) })
	s.onShortcut(ui.Cmd, ui.KeyW, shortcut("tabs/close-active", cmdShortcutChord()+"+W", tr("Close the active tab")), func() {
		s.request(func() {
			if t := s.activeTab(); t != nil {
				s.closeTab(t)
			}
		})
	})
	s.onShortcut(ui.Ctrl, ui.KeyTab, shortcut("tabs/cycle-next", "Ctrl+Tab", tr("Switch to the next tab")), func() { s.request(func() { s.cycleTab(1) }) })
	s.onShortcut(ui.Ctrl|ui.Shift, ui.KeyTab, shortcut("tabs/cycle-previous", "Ctrl+Shift+Tab", tr("Switch to the previous tab")), func() { s.request(func() { s.cycleTab(-1) }) })
}

// titleBarView draws the window's own title bar: the brand, the tabs, +, and
// the window controls. The bar drags the window wherever no control does. On
// macOS the system keeps its traffic lights on the left, so the bar starts
// clear of them and draws no controls of its own.
func (s *shell) titleBarView() {
	c := ui.Current()
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	height := max(float32(titleBarHeight), bar.Height)
	// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Height(height), style.Align(style.Center), style.Padding(0, 10), style.Gap(8)).DragWindow().Children(func() {
		reserved := titleBarReserved
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if systemWindowControls {
			// The bar's 10 of padding is already inside the room the
			// traffic lights take, so the spacer adds what is left.
			// TODO(mygo 1.0): .Width(max(bar.Left-10, 0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(max(bar.Left-10, 0)))
			reserved = titleBarReserved - windowControlsRoom + bar.Left
		}
		s.appMarkView()
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		width, _ := c.Size()
		s.tabStripView(width - reserved)
		s.plusView()
		ui.Box().Style(style.Grow(1))
		s.updaterView()
		if !systemWindowControls {
			s.windowControlsView()
		}
	})
}

// updaterView is always a manual check button. After a background check finds
// a release it gains an accent face and a dot over the icon's top-right corner,
// so the update is visible without interrupting the user's work; clicking opens
// the updater's release notes and install flow.
func (s *shell) updaterView() {
	c := ui.Current()
	theme := c.Theme()
	version := strings.TrimSpace(s.availableUpdate)
	label := tr("Check for updates")
	tooltip := label
	if version != "" {
		label = tr("Update available")
		tooltip = trf("Update %s is available — click to install", version)
	}
	// TODO(mygo 1.0): .Radius(pillRadius(theme)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	button := navButtonBase().Style(style.Height(tabPillHeight), style.Padding(5), style.Radius(pillRadius(theme))).Label(label).Tooltip(tooltip)
	button.Children(func() {
		color := style.Palette.TextMuted
		if version != "" {
			color = style.Palette.Accent
		}
		ui.Box().Style(style.Width(18), style.Height(18)).Children(func() {
			ui.Icon(updateIcon).Style(style.FontSize(15), style.TextColor(color))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if version != "" {
				ui.Box().Style(style.Position(style.Absolute), style.Right(0), style.Top(0), style.Width(7), style.Height(7), style.Radius(4), style.Background(style.Palette.Danger))
			}
		})
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if version != "" {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.Accent.Alpha(0.14))
	} else if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.SurfaceHover)
	}
	button.OnClick(func() {
		s.checkForUpdates()
	})
}

// appMarkView is the brand on the left: a quiet way back to the picker.
func (s *shell) appMarkView() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Radius(pillRadius(theme)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	button := navButtonBase().Style(style.Width(28), style.Height(tabPillHeight), style.Radius(pillRadius(theme)), style.Align(style.Center), style.Justify(style.Center))
	button.Label(tr("lazygitGo home")).Tooltip(tr("lazygitGo — open the repository picker"))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := button.Hovered()
	button.Children(func() {
		appLogo(22)
	})
	if hovered {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.SurfaceHover)
	} else {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.Accent.Alpha(0.12))
	}
	button.OnClick(func() {
		s.request(s.showHome)
	})
}

// plusView opens another repository: the picker, or the one the window already
// shows. It dims once the cap leaves no room for another page.
func (s *shell) plusView() {
	if !s.hasHome() && s.repositoryCount() >= maxRepositoryTabs {
		flatIconButton("New tab", "New tab — up to 10 repositories", plusIcon,
			15, 6, true, nil)
		return
	}
	flatIconButton("New tab", "New tab (Ctrl+T) — choose a repository", plusIcon,
		15, 6, false, func() { s.request(s.showHome) })
}

// tabStripView lays the pills out across the room the bar leaves them. Pinned
// pills keep a fixed width; the others share the rest, so ten tabs still fit.
func (s *shell) tabStripView(available float32) {
	widths := s.tabWidths(available)
	ui.Row().Style(style.Align(style.Center), style.Gap(tabStripGap)).Children(func() {
		for i := range widths {
			if i >= len(s.tabs) {
				break
			}
			s.tabView(i, widths[i])
		}
	})
}

// tabWidths spreads the room across the tabs, clamped so a pill is still a
// target at one end and still readable at the other.
func (s *shell) tabWidths(available float32) []float32 {
	widths := make([]float32, len(s.tabs))
	pinned := 0
	for i := range s.tabs {
		if s.tabs[i].pinned {
			widths[i] = pinnedTabWidth
			pinned++
		}
	}
	rest := len(s.tabs) - pinned
	if rest == 0 {
		return widths
	}
	gaps := float32(len(s.tabs)-1) * tabStripGap
	total := available - gaps - float32(pinned)*pinnedTabWidth
	width := total / float32(rest)
	if width < tabMinWidth {
		width = tabMinWidth
	}
	if width > tabMaxWidth {
		width = tabMaxWidth
	}
	for i := range s.tabs {
		if !s.tabs[i].pinned {
			widths[i] = width
		}
	}
	// Pinned pills keep room for their pin, but a strip of them at the
	// smallest window must not push the + and the controls out of the bar:
	// every pill gives up the same share instead.
	used := gaps
	for _, w := range widths {
		used += w
	}
	if available > 0 && used > available {
		scale := available / used
		for i := range widths {
			widths[i] *= scale
		}
	}
	return widths
}

// pillRadius keeps the pills rounded in every theme, sharp only when the
// settings ask for sharp corners.
func pillRadius(theme *ui.Theme) float32 {
	return min(max(theme.Radius+2, 3), 10)
}

// tabView is one pill: its name and the close control on the page the pointer
// is on. A right click opens the tab's menu.
func (s *shell) tabView(i int, width float32) {
	c := ui.Current()
	theme := c.Theme()
	t := s.tabs[i]
	active := i == s.active
	narrow := width < tabNarrowWidth
	tiny := width < tabTinyWidth
	gap, pad := float32(7), float32(8)
	if narrow {
		gap, pad = 3, 4
	}
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key(t)
	// TODO(mygo 1.0): .Radius(pillRadius(theme)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	pill := ui.Row().Style(style.Height(tabPillHeight), style.Width(width), style.Align(style.Center), style.Gap(gap), style.Padding(0, pad), style.Radius(pillRadius(theme))).
		Role(ui.RoleTab).Checked(active).Label(t.title()).Focusable().FocusRing(true)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := pill.Hovered()
	// A remembered tab background belongs to the repository, not the session:
	// the pill keeps it through every start until the user resets it.
	tabColor, hasTabColor := t.tabColor()
	switch {
	case active:
		if hasTabColor {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			pill.Background(tabColor).Border(1, tabColor.Mix(style.Hex("#000000"), 0.25))
		} else {
			// The open tab is tinted with the accent so it stands out from the
			// quiet outlines of the others.
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			pill.Background(style.Palette.Accent.Alpha(0.2)).Border(1, style.Palette.Accent.Alpha(0.55))
		}
	case hovered:
		if hasTabColor {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			pill.Background(tabColor.Mix(style.Hex("#ffffff"), 0.18)).Border(1, tabColor.Mix(style.Hex("#000000"), 0.2))
		} else {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			pill.Background(style.Palette.SurfaceHover.Alpha(0.6)).Border(1, style.Palette.Border.Alpha(0.8))
		}
	default:
		if hasTabColor {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			pill.Background(tabColor.Alpha(0.5)).Border(1, tabColor.Mix(style.Hex("#000000"), 0.2).Alpha(0.4))
		} else {
			// A quiet outline, lighter than the active tab's, so every tab
			// reads as a tab rather than loose text.
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			pill.Background(style.Transparent).Border(1, style.Palette.Border.Alpha(0.5))
		}
	}
	pill.Tooltip(t.tooltip())
	s.tabKeyboard(pill, t)
	s.onElementShortcut(pill, 0, ui.KeyEnter, shortcut("tabs/activate-enter", "Enter", tr("Open the chosen item")), func() { s.request(func() { s.activateTab(t) }) })
	s.onElementShortcut(pill, 0, ui.KeySpace, shortcut("tabs/activate-space", "Space", tr("Open the chosen item")), func() { s.request(func() { s.activateTab(t) }) })
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	closeClicked := false
	foreground := style.Palette.TextMuted
	linked := style.Palette.Accent
	if hasTabColor {
		foreground = accentText(tabColor)
		linked = accentText(tabColor)
	}
	pill.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t.pinned {
			icon := pinIcon
			if t.linkedWorktree() {
				icon = worktreesIcon
			}
			if t.isOverview() {
				icon = overviewIcon
			}
			ui.Icon(icon).Style(style.FontSize(11), style.TextColor(foreground))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t.linkedWorktree() && !narrow {
			ui.Icon(worktreesIcon).Style(style.FontSize(12), style.TextColor(linked))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t.isOverview() && !narrow {
			ui.Icon(overviewIcon).Style(style.FontSize(12), style.TextColor(linked))
		}
		showClose := (active || hovered) && s.canClose(t) && !tiny
		if showClose && narrow {
			// The close control takes the room the title would have, so a
			// crowded strip can still put away the page on screen.
			closeClicked = s.tabCloseButton(t, foreground)
			return
		}
		if tiny {
			// The tooltip and menu still name a page too narrow for either a
			// title or a control.
			return
		}
		color := style.Palette.TextMuted
		if active {
			color = style.Palette.Text
		}
		if hasTabColor {
			color = accentText(tabColor)
		}
		title := ui.Text(t.title()).Style(style.Grow(1), style.SingleLine(true), style.TextColor(color))
		if active {
			// TODO(mygo 1.0): .Bold is an attribute now: put s.FontWeight(s.Bold) in the element's Style, given a signal or a function of the state
			title.Bold()
		}
		if showClose {
			closeClicked = s.tabCloseButton(t, foreground)
		}
	})
	// Dragging a pill onto another moves it there. The payload names the tab
	// itself, not its position, so a drop still lands right if the strip changed.
	pill.Drag(tabDrag{tab: t})
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, over := ui.DragOver[tabDrag](pill); over && dragged.tab != t && dragged.tab.pinned == t.pinned {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		pill.Border(2, style.Palette.Accent)
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, dropped := ui.Drop[tabDrag](pill); dropped {
		source := dragged.tab
		s.request(func() { s.moveTab(source, t) })
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if pill.Clicked() && !closeClicked {
		s.request(func() { s.activateTab(t) })
	}
	pill.PopoverMenu(func(m *ui.Menu) { s.tabMenu(m, t, services) })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.tabColorTab == t {
		// TODO(mygo 1.0): ui.Popover takes a signal in 1.0, not a pointer: keep s.tabColorOpen in a *ui.Signal and pass it
		panel := ui.Popover(pill, &s.tabColorOpen, func() { s.tabColorPanel(t) })
		if panel.Dismissed() {
			s.tabColorTab = nil
		}
	}
}

// tabCloseButton closes one page from its pill, without also switching to it.
func (s *shell) tabCloseButton(t *tab, foreground style.Color) bool {
	button := navButtonBase().Style(style.Width(16), style.Height(16), style.Radius(4), style.Align(style.Center), style.Justify(style.Center))
	button.Label(tr("Close tab") + " " + t.title()).Tooltip(tr("Close tab"))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := button.Hovered()
	button.Children(func() {
		ui.Icon(closeIcon).Style(style.FontSize(10), style.TextColor(foreground))
	})
	if hovered {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(foreground.Alpha(0.22))
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if !button.Clicked() {
		return false
	}
	// The page goes once the frame is built, so the strip is not changed
	// while it is being drawn.
	s.request(func() { s.closeTab(t) })
	return true
}

// renameTab asks for the name of the page's repository. The page is brought
// forward first, so the modal that takes the name sits on it.
func (s *shell) renameTab(t *tab) {
	if t == nil || t.app == nil {
		return
	}
	if t.isOverview() {
		// An Overview is named in its own dialog, which also checks for a duplicate.
		s.activateTab(t)
		t.app.openOverviewSetup()
		return
	}
	if !t.repository() {
		return
	}
	s.activateTab(t)
	t.app.openTabRename(t.path())
}

// spreadRecentName gives a name chosen in one page to every other page, so a
// pill and the picker's card name the repository the same way. The page that
// chose it has already stored the name.
func (s *shell) spreadRecentName(source *app, path, name string) {
	for _, t := range s.tabs {
		if t.app == nil || t.app == source {
			continue
		}
		t.app.setRecentName(path, name)
	}
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// tabMenu is Chrome's tab menu in the app's own look: pin, close, close the
// neighbours, close all, then the repository's path.
func (s *shell) tabMenu(m *ui.Menu, t *tab, services ui.Services) {
	if t.repository() || t.isOverview() {
		m.Item(tr("Rename tab")).OnClick(func() {
			s.request(func() { s.renameTab(t) })
		})
		m.Item(tr("Tab color")).OnClick(func() {
			s.request(func() { s.tabColorTab = t; s.tabColorOpen = true; s.tabColorCustom = style.Color{} })
		})
		m.Separator()
		label := "Pin tab"
		if t.pinned {
			label = "Unpin tab"
		}
		m.Item(tr(label)).OnClick(func() {
			s.request(func() { s.togglePin(t) })
		})
		m.Separator()
	}
	closeEnabled := s.canClose(t)
	m.Item(tr("Close tab")).Disabled(!closeEnabled).OnClick(func() {
		s.request(func() { s.closeTab(t) })
	})
	m.Item(tr("Close other tabs")).Disabled(!s.hasOtherClosable(t)).OnClick(func() {
		s.request(func() { s.closeOthers(t) })
	})
	m.Item(tr("Close tabs to the right")).Disabled(!s.hasClosableRight(t)).OnClick(func() {
		s.request(func() { s.closeRight(t) })
	})
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if len(s.tabs) > 1 && m.Item(tr("Close all tabs")).Chosen() {
		s.request(s.closeAll)
	}
	if t.repository() {
		m.Separator()
		m.Item(tr("Copy repository path")).OnClick(func() {
			// The confirmation belongs on the page in front, which may not be
			// the tab the menu was opened on.
			toast := s.activeApp()
			if toast == nil {
				toast = t.app
			}
			toast.notifyCopied(services, "repository path", t.path())
		})
	}
}

// tabColorPanel is the palette picker a tab offers: a row of the accent
// swatches, a well for a custom color, and the way back to the theme. The
// chosen color is written to the repository's remembered history entry, so it
// follows the repository into every future opening.
func (s *shell) tabColorPanel(t *tab) {
	c := ui.Current()
	theme := c.Theme()
	hex, has := t.tabColorHex()
	ui.Column().Style(style.Gap(10), style.Padding(12)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Text(tr("Tab color")).Style(style.FontWeight(style.Bold))
			ui.Spacer().Style(style.Grow(1))
			if has {
				// TODO(mygo 1.0): this handler changes s.tabColorOpen, s.tabColorTab, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				navButton(tr("Reset tab color")).OnClick(func() {
					t.clearTabColor()
					s.tabColorOpen = false
					s.tabColorTab = nil
				})
			}
		})
		ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, name := range accentNames {
				color := accentChoices[name]
				chosen := has && hex == formatCustomAccent(color)
				swatch := navButtonBase().Style(style.Width(26), style.Height(26), style.Radius(theme.Radius+4), style.Align(style.Center), style.Justify(style.Center))
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				swatch.Label(tr(name)).Tooltip(tr(name)).Background(color)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				switch {
				case chosen:
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					swatch.Border(2, style.Palette.Text)
				case swatch.Hovered():
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					swatch.Border(2, style.Palette.Text.Alpha(0.5))
				}
				swatch.Children(func() {
					if chosen {
						// TODO(mygo 1.0): .TextColor(accentText(color)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(commitIcon).Style(style.FontSize(14), style.TextColor(accentText(color)))
					}
				})
				swatch.OnClick(func() {
					// A swatch is a finished choice: apply it and put the palette away.
					t.setTabColor(formatCustomAccent(color))
					s.tabColorOpen = false
					s.tabColorTab = nil
				})
			}
			if s.tabColorCustom == (style.Color{}) {
				if chosenColor, ok := parseCustomAccent(hex); ok {
					s.tabColorCustom = chosenColor
				} else {
					s.tabColorCustom = style.RGB(64, 105, 225)
				}
			}
			// TODO(mygo 1.0): ui.ColorWell takes a signal in 1.0, not a pointer: keep s.tabColorCustom in a *ui.Signal and pass it
			well := recordedInput(ui.ColorWell(&s.tabColorCustom)).Label(tr("Custom tab color")).
				Tooltip(tr("Choose a custom tab color"))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if well.Changed() {
				t.setTabColor(formatCustomAccent(
					style.RGB(s.tabColorCustom.R, s.tabColorCustom.G, s.tabColorCustom.B)))
			}
		})
	})
}

// windowControlsView draws minimize, maximize or restore, full screen, and
// close, since the system's are hidden.
func (s *shell) windowControlsView() {
	ui.Row().Style(style.Align(style.Center), style.Gap(2)).Children(func() {
		s.windowControlView("Minimize window", "Minimize", minimizeIcon,
			false, func() {
				if s.window != nil {
					s.window.Minimize()
				}
			})
		icon, tip := maximizeIcon, "Maximize"
		if s.isMaximized() {
			icon, tip = restoreIcon, "Restore"
		}
		s.windowControlView("Maximize window", tip, icon, true, func() {
			if s.window != nil {
				s.window.ToggleMaximize()
			}
		})
		icon, tip = fullscreenIcon, "Enter full screen"
		if s.isFullScreen() {
			icon, tip = exitFullscreenIcon, "Exit full screen"
		}
		s.windowControlView("Full screen", tip, icon, false, func() {
			if s.window != nil {
				s.window.ToggleFullScreen()
			}
		})
		s.windowCloseView()
	})
}

// windowControlView is one window control, with the maximize one telling
// Windows where its snap layouts belong.
func (s *shell) windowControlView(label, tip string, icon *ui.SVG, maximize bool, run func()) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Radius(pillRadius(theme)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	button := navButtonBase().Style(style.Width(windowControlSize), style.Height(tabPillHeight), style.Radius(pillRadius(theme)), style.Align(style.Center), style.Justify(style.Center))
	button.Label(tr(label)).Tooltip(tr(tip))
	if maximize && s.window != nil {
		button.MaximizeButton()
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := button.Hovered()
	button.Children(func() {
		ui.Icon(icon).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
	})
	if hovered {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.SurfaceHover)
	}
	button.OnClick(func() {
		run()
	})
}

// windowCloseView is the close control, red on hover as every window's is.
func (s *shell) windowCloseView() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Radius(pillRadius(theme)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	button := navButtonBase().Style(style.Width(windowControlSize), style.Height(tabPillHeight), style.Radius(pillRadius(theme)), style.Align(style.Center), style.Justify(style.Center))
	tip := "Close"
	if trayReady {
		tip = "Minimize to the tray"
	}
	button.Label(tr("Close window")).Tooltip(tr(tip))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := button.Hovered()
	button.Children(func() {
		color := style.Palette.TextMuted
		if hovered {
			color = style.Palette.Danger
		}
		ui.Icon(closeIcon).Style(style.FontSize(13), style.TextColor(color))
	})
	if hovered {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.Danger.Alpha(0.16))
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if button.Clicked() && s.window != nil {
		s.window.Close()
	}
}

// isMaximized reports the window's state, false while a test has no window.
func (s *shell) isMaximized() bool {
	return s.window != nil && s.window.IsMaximized()
}

// isFullScreen reports the window's state, false while a test has no window.
func (s *shell) isFullScreen() bool {
	return s.window != nil && s.window.IsFullScreen()
}

// shutdown stops the auto-refresh timer and shuts every page down, releasing
// what each held, as the window closes.
func (s *shell) shutdown() {
	if s.stopUpdateWatch != nil {
		s.stopUpdateWatch()
		s.stopUpdateWatch = nil
	}
	if s.refreshStop != nil {
		close(s.refreshStop)
		s.refreshStop = nil
	}
	if s.resourceStop != nil {
		close(s.resourceStop)
		s.resourceStop = nil
	}
	for _, t := range s.tabs {
		if t.app != nil {
			s.shutdownApp(t.app)
		}
	}
	s.tabs = nil
}

// tabColorHex is the background the tab keeps: the repository's remembered one,
// or the Overview's own.
func (t *tab) tabColorHex() (string, bool) {
	if t == nil || t.app == nil {
		return "", false
	}
	if t.isOverview() {
		if def := t.app.overview.cur(); def != nil && def.TabColor != "" {
			return def.TabColor, true
		}
		return "", false
	}
	return t.app.recentTabColorHex(t.path())
}

func (t *tab) tabColor() (style.Color, bool) {
	hex, ok := t.tabColorHex()
	if !ok {
		return style.Color{}, false
	}
	return parseCustomAccent(hex)
}

func (t *tab) setTabColor(hex string) {
	if _, ok := parseCustomAccent(hex); !ok || t == nil || t.app == nil {
		return
	}
	if t.isOverview() {
		t.app.overview.saveTabColor(t.app, hex)
		return
	}
	t.app.rememberTabColor(t.path(), hex)
}

func (t *tab) clearTabColor() {
	if t == nil || t.app == nil {
		return
	}
	if t.isOverview() {
		t.app.overview.saveTabColor(t.app, "")
		return
	}
	t.app.forgetTabColor(t.path())
}

// saveTabColor stores the tab background on the Overview on show.
func (o *overviewState) saveTabColor(a *app, hex string) {
	current := o.cur()
	if current == nil {
		return
	}
	def := *current
	def.TabColor = hex
	if saved, err := saveOverviewDef(a.dataDir(), def, false); err == nil {
		o.config = saved
	}
}

// tabDrag is what a dragged tab pill carries.
type tabDrag struct{ tab *tab }

// moveTab puts src where dst is. Pinned tabs stay in front of the others, so a
// tab only moves among tabs of its own kind, and the page on show stays on show.
func (s *shell) moveTab(src, dst *tab) {
	from, to := s.indexOf(src), s.indexOf(dst)
	if src == nil || dst == nil || from < 0 || to < 0 || from == to || src.pinned != dst.pinned {
		return
	}
	s.pullSettings()
	var shown *tab
	if s.active >= 0 && s.active < len(s.tabs) {
		shown = s.tabs[s.active]
	}
	s.tabs = append(s.tabs[:from], s.tabs[from+1:]...)
	s.tabs = append(s.tabs[:to], append([]*tab{src}, s.tabs[to:]...)...)
	if shown != nil {
		s.active = s.indexOf(shown)
	}
	s.invalidate()
}

// startResourceMonitor measures what the app and the git processes below it use,
// publishes the average of each resourcePublishEvery for the status bar, and
// watches for a stuck window or an overloaded machine.
func (s *shell) startResourceMonitor() {
	if s.window == nil || s.resourceStop != nil {
		return
	}
	stop := make(chan struct{})
	s.resourceStop = stop
	guard := &resourceGuard{
		ping:    func(pong func()) { mygo.RunOnMain(pong) },
		prompt:  nativePrompt,
		restart: restartProcess,
	}
	go func() {
		ticker := time.NewTicker(resourceSampleEvery)
		defer ticker.Stop()
		var averager resourceAverager
		total := systemMemoryBytes()
		published := time.Now()
		var shownCPU, shownMB int
		lastFree := time.Now()
		for {
			if resourceReadoutHidden.Load() {
				// The readout is hidden: stop measuring altogether. Nothing
				// below runs and the ticker is off, so the goroutine sleeps
				// until the readout returns or the window closes. Only the
				// cheap check for idle heap to hand back keeps its own slow
				// timer, as it does not depend on the readout.
				ticker.Stop()
				averager = resourceAverager{}
				resourceUsage.Store(nil)
				idle := time.NewTimer(freeIdleHeapEvery)
				resumed := false
				for !resumed {
					select {
					case <-stop:
						idle.Stop()
						return
					case <-resourceReadoutWake:
						resumed = true
					case <-idle.C:
						freeIdleHeap()
						idle.Reset(freeIdleHeapEvery)
					}
				}
				idle.Stop()
				if resourceReadoutHidden.Load() {
					continue
				}
				guard.reset()
				published = time.Now()
				ticker.Reset(resourceSampleEvery)
			}
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				if resourceReadoutHidden.Load() {
					continue
				}
				var fresh *resourceSnapshot
				if cpu, rss, ok := readProcessTree(); ok {
					averager.add(resourceReading{at: now, cpuSeconds: cpu, rss: rss})
					if now.Sub(published) >= resourcePublishEvery {
						published = now
						snapshot := averager.average(runtime.NumCPU(), total)
						resourceUsage.Store(&snapshot)
						fresh = &snapshot
						// Draw the bar again only when the digits on it changed.
						if cpu, mb := int(snapshot.CPUPercent+0.5), int(snapshot.RSSBytes>>20); cpu != shownCPU || mb != shownMB {
							shownCPU, shownMB = cpu, mb
							mygo.RunOnMain(func() {
								// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
								s.window.Invalidate()
							})
						}
						// Go keeps memory it no longer needs for a long time; give
						// it back when a lot is idle, so a spike does not linger.
						if now.Sub(lastFree) >= freeIdleHeapEvery {
							lastFree = now
							freeIdleHeap()
						}
					}
				}
				guard.step(now, fresh)
			}
		}
	}()
}

// freeIdleHeapEvery is how often the app checks for heap it can hand back.
const freeIdleHeapEvery = 10 * time.Second

// idleHeapToFree is how much idle heap is worth handing back to the system.
const idleHeapToFree = 48 << 20

// freeIdleHeap returns the heap the collector has freed but still holds to the
// operating system, when there is a lot of it.
func freeIdleHeap() {
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	fitMemoryLimit(int64(memory.HeapAlloc))
	if memory.HeapIdle-memory.HeapReleased >= idleHeapToFree {
		debug.FreeOSMemory()
	}
}

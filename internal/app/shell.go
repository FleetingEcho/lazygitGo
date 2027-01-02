package app

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The window chrome: one title bar over the tabs' pages. The bar is drawn by
// the app, because the system's is hidden (mygo.WindowOptions.TitleBarStyle),
// so its controls and the tabs share one row.
const (
	// How many repositories one window holds is the user's choice between these.
	leastRepositoryTabs   = 5
	mostRepositoryTabs    = 100
	defaultRepositoryTabs = 50

	titleBarHeight float32 = 40
	tabPillHeight  float32 = 26
	tabStripGap    float32 = 4
	// tabMinWidth still shows most of a name. Tabs that do not fit at it scroll.
	tabMinWidth    float32 = 104
	tabMaxWidth    float32 = 208
	pinnedTabWidth float32 = 46
	// tabListRoom is what the button that lists all tabs takes with its gap.
	tabListRoom       float32 = 36
	windowControlSize float32 = 32
	// windowControlsRoom is the room the drawn controls take: the four
	// buttons, their gaps, and the bar's trailing padding.
	windowControlsRoom float32 = 4*windowControlSize + 3*2 + 10
	// titleBarReserved is the room the bar's fixed parts take: its padding,
	// the +, AI chat and update buttons, the window controls, and their gaps.
	titleBarReserved float32 = 288
)

// windowCornerRadius rounds the app's surface inside its transparent window.
// Windows rounds the window itself, at its own radius and only when it is not
// maximized, so a second, rounder corner inside it leaves a dark sliver there.
var windowCornerRadius = surfaceCornerRadius(runtime.GOOS)

// surfaceRadius is the surface's corner radius, which a window that fills the
// screen does not have: rounded corners there leave blank corners of the
// screen. The window's state changes with its size.
func (s *shell) surfaceRadius() st.Attr {
	size := ui.Current().Size()
	return st.Dynamic(func() st.Attr {
		trackUI()
		size.Get()
		if windowCornerRadius > 0 && (s.isFullScreen() || s.isMaximized()) {
			return st.Radius(0)
		}
		// With square corners on, the window follows: no rounded outline.
		return st.Radius(chromeRadius(windowCornerRadius))
	})
}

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
	id     uint64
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
	return t != nil && t.app != nil && t.app.overview != nil && !t.isWorkbench()
}

// isWorkbench reports whether the tab is the Workbench page. Like the Overview
// it holds no repository and is not the picker.
func (t *tab) isWorkbench() bool {
	return t != nil && t.app != nil && t.app.workbench != nil
}

// isHome reports whether the tab is the picker: neither a repository, the
// Overview nor Workbench.
func (t *tab) isHome() bool {
	return t != nil && !t.repository() && !t.ownPage()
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
	if t.isTerminals() {
		return tr("Terminals")
	}
	if t.isWorkbench() {
		return tr("Workbench")
	}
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
	if t.isTerminals() {
		return tr("Terminals — the terminals of every repository")
	}
	if t.isWorkbench() {
		return tr("Workbench — find worktrees and branches across your repositories")
	}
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

// windowActivity determines when the shell may refresh repositories.
type windowActivity uint8

const (
	windowHidden windowActivity = iota
	windowBackground
	windowForeground
)

func nativeWindowActivity(win *mygo.Window) windowActivity {
	// Some platforms still report a minimized window as visible.
	if !win.IsVisible() || win.IsMinimized() {
		return windowHidden
	}
	if win.IsFocused() {
		return windowForeground
	}
	return windowBackground
}

// shell is one window around its tabs: it owns the frame and the strip that
// switches pages. Closing a tab shuts its app down; what the app has once, such
// as the settings, is in the shared state.
type shell struct {
	uiState
	*sharedState

	newYear newYearShow

	nativeHelpItem *mygo.MenuItem
	window         *mygo.Window
	update         func(func())
	postMain       func(func())
	invalidate     func()

	tabs   []*tab
	active int

	// tabFocus holds each tab pill's focus handle, so Up from a page's top
	// row and Left and Right along the strip can move the focus to a pill.
	// tabReturn is the page button Down goes back to.
	tabFocus map[*tab]*ui.Element
	// tabScroll is where the tabs that do not fit are scrolled to.
	tabScroll    *ui.ScrollState
	tabReturn    int
	tabReturnApp *app

	// The shell-level palette overlays the active page without taking ownership
	// of repository records or ordinary application safety forms.
	palette commandPaletteState
	// activity is the Activity Center overlay across every open repository.
	activity activityCenterState
	// fileDragOver tracks whether files or folders are currently dragged over
	// the window so the drop cue can appear without rebuilding the page.
	fileDragOver bool
	// pending are the changes a menu, a shortcut or a click asked for while a
	// frame was reading the tabs; they run once the frame is built.
	pending []func()
	// deepLinks are the lazygitgo:// links not followed yet.
	deepLinks deepLinkState

	windowActivity windowActivity
	// Refresh the other tabs too when the user returns from the tray.
	refreshAllOnFocus bool
	// refreshStop ends the auto-refresh timer when the window closes.
	refreshStop chan struct{}
	// resourceFollow refreshes the readout along with the window's frames.
	resourceFollow resourceFollow
	given          givenSettings
	// context is the window's view, and gone says that the window closed while
	// others stay: what was under way for it goes on in the one in front.
	context *ui.Context
	gone    atomic.Bool
	// closeWindow closes the window as its close button does, nil without one.
	closeWindow func()
	// windowSlot is the number the window's place is remembered by, 0 for the
	// first. windowAt is where a new one goes that has no such place.
	windowSlot int
	windowAt   *mygo.Point
	// awaited says that the window came back with the app and is not shown yet.
	awaited bool

	// crash is a fault caught while drawing the chrome. The title bar falls
	// back to a safe screen rather than taking the window with it.
	crash string
	title string

	// tabColorTab names the tab whose color panel is open, nil while the
	// palette picker is closed; tabColorOpen follows the popover's own
	// open state.
	tabColorTab  *tab
	tabColorOpen bool
}

// newShell builds the app's first window's frame, without a window yet: a test
// builds one on its own, and the real app hands it a mygo.Window right after.
func newShell(opener repositoryOpener) *shell {
	s := newShellIn(newSharedState(opener))
	s.terminals.shell = s
	s.terminals.card.init(s)
	return s
}

// newShellIn builds another window's frame around what the app's windows share.
func newShellIn(shared *sharedState) *shell {
	s := &shell{
		sharedState: shared,
		update:      func(fn func()) { fn() },
		invalidate:  func() {},
	}
	// Tests without a native window retain their update collector. The real
	// window replaces this with one that does not set the revision itself.
	s.postMain = func(fn func()) { s.update(fn) }
	s.palette.history.paletteHistoryFile = &shared.paletteHistory
	s.windows = append(s.windows, s)
	s.front.CompareAndSwap(nil, s)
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
			// Reading the authors of a huge history takes long: keep the list.
			repository.SetAuthorCacheDirectory(filepath.Join(dir, "authors"))
		}
	}
	if s.pathUserData != "" {
		s.settings = normalizeSettings(loadAppSettings(s.pathUserData))
		s.settings.AgentControl = mcpAtStart(s.settings.AgentControl, s.settings.AgentControlAtStart)
		s.loadLayout()
		setCodeSearchIndexLimitGiB(s.settings.CodeSearchIndexLimitGiB)
		applyHostingToolPaths(s.settings)
		applyContainerPaths(s.settings)
		useCustomEffects(s.pathUserData)
		setBackdrop(s.settings)
		repository.SetJJPath(s.settings.JJPath)
		_ = repository.SetGitPath(s.settings.GitPath)
		_ = repository.SetGitLFSPath(s.settings.GitLFSPath)
	}
	s.settingsLoaded = true
	applyResourceReadout(s.settings)
	setWorkingColor(s.settings)
	currentLanguage = normalizeLanguage(s.settings.Language)
	quitOnClose = s.settings.QuitOnClose
}

// start fills the window with its first page: the picker, or the repository
// the app was launched with.
func (s *shell) start(path string) {
	defer s.readTerminals()
	path = strings.TrimSpace(path)
	if path == "" && s.restoreTabs() {
		s.startCacheGC()
		return
	}
	t := s.newTab(path)
	s.tabs = []*tab{t}
	s.active = 0
	s.pushSettings(t.app)
	if resolved := s.launchAddress(path); resolved != "" {
		t.app.path = resolved
		t.app.beginOpenWithPolicy(openAllowPlainEditor)
	} else if path != "" {
		t.app.openAddress(openAllowPlainEditor)
	}
	s.startCacheGC()
}

// startCacheGC readies what a launch does in the background: the process that
// keeps terminals, and the bound of repository cache storage, once per launch. The history
// read itself is asynchronous, so the GC loads the stored cards on its own
// goroutine instead of treating the not-yet-loaded in-memory list as empty.
func (s *shell) startCacheGC() {
	a := s.activeApp()
	if a == nil || (s.pathCache == "" && s.pathUserData == "") {
		return
	}
	a.prepareKeeper()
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
//
// The hooks outlive the window: a tab can move to another one (takeTab). They
// ask for the window the tab is in when they run, and never keep s.
func (s *shell) newTab(path string) *tab {
	a := newApp(s.opener)
	a.shellNow.Store(s)
	a.notificationHistories = s.notificationHistories
	a.notices = s.notices
	a.work = s.work
	a.window = s.window
	shared := s.sharedState
	a.authorAvatars = shared.authorAvatars
	a.windowShortcut = shared.windowShortcut
	// Run every page's callbacks on the UI thread, but paint only when that
	// page is active or its tab metadata changed. Window.Update cannot make
	// that distinction: it repaints the visible page after every callback,
	// including no-op and stale results belonging to a background page.
	a.update = func(fn func()) {
		a.shell().postMain(func() {
			a.shell().updateAppChanged(a, func() bool {
				fn()
				return true
			})
		})
	}
	a.updateChanged = func(fn func() bool) {
		a.shell().postMain(func() { a.shell().updateAppChanged(a, fn) })
	}
	a.pathUserData = shared.pathUserData
	a.pathCache = shared.pathCache
	a.path = path
	a.checkForUpdates = func() { a.shell().checkForUpdates() }
	a.focusChromeAbove = func(button int) { a.shell().focusTabPill(a, button) }
	a.installTerminalCommand = func() { a.shell().installCLICommandFromPalette(a) }
	a.updateInfo = func() appUpdateInfo { return a.shell().updateInfo() }
	a.openTab = func(path string, policy openPolicy) {
		a.shell().request(func() { a.shell().openTabWithPolicy(path, policy) })
	}
	a.openOverviewCommitTab = func(path string, commit repository.Commit) {
		a.shell().request(func() { a.shell().openOverviewCommitTab(path, commit) })
	}
	a.openRequestTab = func(path string, item forge.ChangeRequest) {
		a.shell().request(func() { a.shell().openRequestTab(path, item) })
	}
	a.openTerminalTab = func(path string) {
		a.shell().request(func() { a.shell().openTabWithPolicyAndTerminal(path, openGitOnly, true) })
	}
	a.openTabRunning = func(path, command string) {
		a.shell().request(func() {
			a.shell().openTabWithPolicy(path, openGitOnly)
			if t := a.shell().tabForPath(path, nil); t != nil {
				t.app.runWhenReady(command)
			}
		})
	}
	a.openEditorTab = func(path string) {
		a.shell().request(func() { a.shell().openEditorTab(path) })
	}
	a.openEditorFile = func(path, file string) {
		a.shell().request(func() { a.shell().openEditorFile(path, file) })
	}
	a.openHomeTab = func() {
		a.shell().request(func() { a.shell().showHome() })
	}
	a.openOverviewTab = func(id string, intent overviewIntent) {
		a.shell().request(func() { a.shell().showOverview(id, intent) })
	}
	a.openWorkbenchTab = func() { a.shell().request(func() { a.shell().showWorkbench() }) }
	a.openTerminalsPage = func() { a.shell().request(func() { a.shell().showTerminals() }) }
	a.showAIChat = func() { a.shell().openAIChat() }
	a.terminalAddress = func(id string, show bool) bool { return a.shell().terminalAddress(id, show) }
	a.terminalsRunning = shared.terminals.count
	a.otherTerminals = func(kept []termhost.Info) (int, func()) { return a.shell().otherTerminals(kept) }
	a.terminalShells = shared.terminals.shellsToMeasure
	a.agentKindOf = func(id uint64) agents.Kind {
		for _, entry := range a.shell().terminals.agentEntries() {
			if entry.session == id && entry.tab != nil && entry.tab.app == a {
				return entry.run.Kind
			}
		}
		return agents.Kind{}
	}
	a.agentMarkOf = func(match func(*terminalSessionState) bool) agentMark {
		return a.shell().terminals.shellMark(func(entry agentEntry) bool {
			if entry.tab == nil || entry.tab.app != a {
				return false
			}
			_, session := a.terminalSessionByID(entry.session)
			return session != nil && match(session)
		})
	}
	a.terminalNotifies = func(session uint64, title, body string) { a.shell().programNotifies(a, session, title, body) }
	a.releaseTerminals = func(root string) { a.shell().dropTerminalsHolder(root) }
	a.terminalsEnded = func(ended []termhost.Info) { a.shell().terminalsEnded(ended) }
	a.bringBackTerminals = func(backup terminalBackup) int { return a.shell().bringBackTerminals(backup) }
	a.terminalPrefixDoes = func(name string) { a.shell().prefixDoes(name) }
	a.terminalsLeft = func(root string) bool { return a.shell().terminalsLeft(root) }
	a.cardOf = func() *terminalsCard { return &shared.terminals.card }
	a.shareSettings = func() { a.shell().shareCardSettings(a) }
	if shared.notes.path == "" {
		shared.notes.path = filepath.Join(a.dataDir(), "agent-notes.json")
	}
	a.notes = &shared.notes
	a.playNewYear = func() { a.shell().playNewYear() }
	a.showOwnTab = func() {
		if t := a.shell().tabOf(a); t != nil {
			a.shell().request(func() { a.shell().activateTab(t) })
		} else if t := a.shell().terminals.card.tabOf(a); t != nil && a.shell().adoptCardFolder(t, false) {
			if a.shell().terminals.card.app == a {
				a.shell().openCardTab()
			} else {
				a.shell().request(func() { a.shell().activateTab(t) })
			}
		}
	}
	a.workbenchRemember = func(m workbenchMemory) { a.shell().workbenchMemory = m }
	a.workbenchIsOpen = func(path string) bool {
		for _, t := range a.shell().allTabs() {
			if t != nil && t.repository() && t.path() == path {
				return true
			}
		}
		return false
	}
	a.claimOpen = claimHook(a)
	a.closeTab = func() { a.shell().closeTabFor(a) }
	a.onRecentRenamed = func(path, name string) { a.shell().spreadRecentName(a, path, name) }
	a.onRecentInMore = func(path string, inMore bool) {
		for _, t := range a.shell().allTabs() {
			if t != nil && t.app != nil && t.app != a {
				t.app.setRecentInMore(path, inMore)
			}
		}
	}
	a.onRecentTabColor = func(path, hex string) {
		for _, t := range a.shell().allTabs() {
			if t != nil && t.app != nil && t.app != a {
				t.app.setRecentTabColor(path, hex)
			}
		}
	}
	a.onHostingAccessChanged = func() { a.shell().spreadHostingAccess(a) }
	a.onIssueTrackersChanged = func() { a.shell().spreadIssueTrackers(a) }
	a.onGitToolsChanged = func() { a.shell().spreadGitTools(a) }
	a.onSettingsReplaced = func(languageServers bool) { a.shell().spreadSettings(a, languageServers) }
	a.latestSettings = func() appSettings { a.shell().pullSettings(); return a.shell().settings }
	a.cacheOpenRoots = func() []string {
		roots := make([]string, 0, len(a.shell().allTabs()))
		for _, t := range a.shell().allTabs() {
			if t != nil && t.app != nil && t.app.snapshot.Root != "" {
				roots = append(roots, t.app.snapshot.Root)
			}
		}
		return roots
	}
	a.forgetRepositoryRecords = func(paths []string) { a.shell().forgetRepositoryRecords(paths) }
	a.onCachesCleared = func() {
		for _, t := range a.shell().allTabs() {
			if t != nil && t.app != nil {
				// Reset without resuming here: an explicit clear must not
				// immediately rebuild the active repository's index. Search
				// and tab activation revalidate on demand.
				t.app.resetCodeSearchIndex()
			}
		}
	}
	a.onFlitPreferenceChanged = func(root string) {
		for _, t := range a.shell().allTabs() {
			if t == nil || t.app == nil || t.app.currentFlitRepositoryRoot() != root {
				continue
			}
			// propagate the preference here as well as through the next
			// pushSettings: a non-visible tab must also stop its builders now.
			t.app.settings.FlitDisabledRepositories = append([]string(nil), a.settings.FlitDisabledRepositories...)
			t.app.settings.FlitStoppedRepositories = append([]string(nil), a.settings.FlitStoppedRepositories...)
			t.app.resetCodeSearchIndex()
		}
	}
	a.chatHasKeyboard = func() bool { return a.shell().ai.view.writing() }
	a.shellOverlayOpen = func() bool { return a.shell().palette.open || a.shell().activity.open }
	a.showActivityCenter = func() { a.shell().openActivityCenter() }
	a.showContributors = func(query string) { a.shell().openContributorsSearching(query) }
	a.showCommandPalette = func() { a.shell().openCommandPalette() }
	a.showFileSearch = func() { a.shell().openCommandPaletteWithQuery("/") }
	a.recordHistorySearch = func(query repository.HistoryChangeQuery) {
		a.shell().recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistoryCode, Text: query.Text, CodeQuery: &query})
	}
	a.recordLineHistory = func(path string, first, last int, ref string) {
		text := lineReference(path, first, last)
		if ref != "" {
			text += " · " + ref
		}
		a.shell().loadPaletteHistory(a)
		entries := a.shell().palette.history.Entries
		if count := len(entries); count > 0 && entries[count-1].Kind == paletteHistoryLines && entries[count-1].Text == text &&
			entries[count-1].Workspace == paletteHistoryWorkspace(a) {
			return
		}
		a.shell().recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistoryLines, Text: text,
			Lines: &paletteLineQuery{Path: path, First: first, Last: last, Ref: ref}})
	}
	a.showLineHistoryRecent = func() {
		a.shell().openCommandPalette()
		if !a.shell().palette.open {
			return
		}
		a.shell().togglePaletteHistory(true)
		a.shell().palette.history.kind = paletteHistoryLines
	}
	a.invokeCommand = func(id commandID) commandInvokeResult { return a.shell().invokeCommand(id) }
	a.resolveCommand = func(id commandID) commandState { return a.shell().commandStateFor(id) }
	a.openActivityTarget = func(target activityTarget) activityOpenResult {
		return (activityFeed{}).Open(a.shell().commandContext(), target)
	}
	foreground := func() bool {
		return a.shell().windowActivity == windowForeground && (a.shell().activeApp() == a || a.onCard != nil)
	}
	a.repositoryWatchActive = foreground
	a.sleeping = func() bool { return a.shell().sleep.held }
	a.reconnectRemote = func() { a.shell().reconnectPage(a) }
	a.renewConnection = func() { a.shell().retryConnection(a) }
	a.readAgain = a.requestQuietRefresh
	a.externalRefresh = func() {
		if foreground() {
			a.requestQuietRefresh()
		}
	}
	a.code.searchIndexActive = foreground
	a.loadHistory()
	s.pushSettings(a)
	s.nextTabID++
	return &tab{app: a, id: s.nextTabID}
}

// claimHook is what beginOpen asks of the window for a page in the strip.
func claimHook(a *app) func(string) bool {
	return func(path string) bool {
		if a.shell().claimOpen(a, path) {
			return true
		}
		// beginOpen asks this before it closes the previous session, giving its
		// transfer queue a cancellation signal before the SSH client goes away.
		a.shutdownRemoteTransfers()
		return false
	}
}

// updateAppChanged paints page content only when its tab is active. A hidden
// page still updates its model, and a changed tab title or repository state
// paints the strip, as does one that the card beside the terminals waits for; activation paints the rest of the stored page.
func (s *shell) updateAppChanged(a *app, fn func() bool) {
	t := s.tabOf(a)
	repository, path, title := false, "", ""
	if t != nil {
		repository, path, title = t.repository(), t.path(), t.title()
	}
	filesWereLoading := a.code.filesLoading
	changed := a.updateSafely(fn)
	if shown := s.terminals.target; s.activeApp() == a || a.onCard != nil || a.cardOnly || shown != nil && shown.app == a {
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
		(t.repository() != repository || t.path() != path || t.title() != title || s.terminals.card.waitsFor(a)) {
		s.refreshTitle()
		s.invalidate()
	}
}

// view draws the window: the title bar, then the active tab's page.
func (s *shell) view() {
	window := ui.Current()
	if !slices.ContainsFunc(s.windows, func(w *shell) bool { return w != s && w.context != nil }) {
		newUI()
	}
	s.context = window
	s.attachUI()
	// CornerRadius only rounds native frameless windows on macOS and Windows.
	// Clear the root instead, then clip the app surface on every platform;
	// keeping the native hidden-title-bar frame preserves its resize edges.
	window.Root().Style(st.Background(st.Transparent))
	installWindowKeys()
	// Every tooltip is a small card: roomy padding, a hairline border, a soft
	// shadow, and a width that wraps long explanations.
	window.SetTooltipStyle(st.Of(st.Padding(8, 12), st.Radius(chromeRadius(10)), st.BorderWidth(1), st.BorderColor(st.Palette.Border),
		st.Background(st.Palette.Surface), st.TextColor(st.Palette.Text), st.MaxWidth(340),
		st.Shadow(st.BoxShadow{Y: 8, Blur: 24, Color: st.RGBA(0, 0, 0, 0.28)})))
	followSettings(s.activeApp)
	ui.AfterFrame(safeEvent0(s.followResourceFrame))
	s.registerShortcuts()
	// The notifications start on the page's own top edge, below the title bar
	// and its divider.
	chrome := max(float32(titleBarHeight), ui.Untrack(window.TitleBar().Get).Height) + 1
	toastViewport(chrome)
	ui.Watch(live(s.activeApp), safeEvent2(func(_, previous *app) {
		if previous != nil {
			previous.dismissToasts(window)
		}
	}))
	ui.Watch(func() int { return uiRevision().Get() }, safeEvent2(func(_, _ int) { s.followState() }))
	drawn := ""
	ui.DynamicOn(func() string {
		trackUI()
		if a := s.activeApp(); a != nil {
			return normalizeLanguage(a.settings.Language)
		}
		return normalizeLanguage(s.settings.Language)
	}, func(language string) {
		modalsRebuilding = drawn != "" && drawn != language
		defer func() { modalsRebuilding = false }()
		drawn, currentLanguage = language, language
		s.chromeView(chrome)
	})
}

package app

import (
	"encoding/json"
	"maps"
	"slices"
	"sync/atomic"
	"time"
)

// sharedState is what the app has once, however many windows show it: the
// preferences, the terminals, the AI chats, the notifications and what watches
// the system. Each window's shell embeds the same one and adds what is its own,
// the tabs and the chrome. It is used on the UI thread only, but for front.
type sharedState struct {
	// windows are the open windows, in the order they were opened. front is the
	// one used last, which what belongs to no window goes to; it stays set as
	// the last window closes.
	windows []*shell
	front   atomic.Pointer[shell]

	opener repositoryOpener
	notes  noteStore

	settings       appSettings
	settingsLoaded bool
	pathUserData   string
	pathCache      string
	authorAvatars  *authorAvatarStore

	nextTabID uint64

	// paletteHistory is what was run from the command palette, in any window.
	paletteHistory paletteHistoryFile
	// openBeside makes another window near one, not shown yet and without tabs;
	// slot is as windowSlot, below 0 for a free one. It is a seam, as outside
	// tells of the UI thread with no window's update running, where windows are
	// made and closed.
	openBeside func(near *shell, slot int) *shell
	outside    func(fn func())
	// tabDrop is where the tab being dragged was let go.
	tabDrop tabDrop

	// workbenchMemory is what the Workbench page reopens with: its search, view,
	// filters and chosen rows survive closing the tab.
	workbenchMemory workbenchMemory
	// terminals has the one Terminals page. Its shell is the window with it.
	terminals terminalsState

	notificationHistories map[string]*notificationHistory
	// notices are the system's notifications.
	notices *desktopNotices
	// noticeCommanded is when a command last had one shown, and
	// stopNoticeCommands ends taking them.
	noticeCommanded    time.Time
	stopNoticeCommands func()
	// agents is what coding agents have asked the app for.
	agents agentDesk
	// agentWork is what those in the terminals did.
	agentWork agentWorkDesk
	// ai has the chats with the user's own models.
	ai aiDesk
	// work is what goes on in all tabs.
	work *workTracker

	sleep          sleepWatch
	windowShortcut *windowShortcut
	// quitReady says that every window has been asked and may close, as the app
	// quits.
	quitReady bool
	// ends are what else to end with the last window.
	ends []func()
	// resourceStop ends the resource monitor with the last window.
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

	// tabsSaved is what the open-tabs file last held, so a frame writes only
	// when the tabs changed.
	tabsSaved string

	// layout is the pane sizes and folds every page shares, by layoutField key;
	// layoutDirty says the file is behind, and layoutTimer waits to write it.
	layout      map[string]json.RawMessage
	layoutDirty bool
	layoutTimer *time.Timer
}

func newSharedState(opener repositoryOpener) *sharedState {
	c := &sharedState{
		opener:                opener,
		checkForUpdates:       func() {},
		settings:              defaultSettings(),
		settingsLoaded:        true,
		openBeside:            openWindowBeside,
		outside:               func(fn func()) { fn() },
		notificationHistories: make(map[string]*notificationHistory),
	}
	update := func(fn func()) { c.front.Load().update(fn) }
	c.notices = newDesktopNotices(update)
	c.notices.told = func() { c.front.Load().noticeShown() }
	c.work = newWorkTracker()
	c.work.awakeOff = func() bool { return c.front.Load().currentSettings().KeepAwakeOff }
	c.work.ended = func(a *app, op finishedOperation) { c.front.Load().operationFinished(a, op) }
	c.windowShortcut = &windowShortcut{system: globalShortcuts, post: update}
	return c
}

// allTabs are the tabs of every window, this one's first. What concerns the
// open repositories, rather than the strip, looks here. Do not change it.
func (s *shell) allTabs() []*tab {
	if len(s.windows) < 2 {
		return s.tabs
	}
	all := slices.Clone(s.tabs)
	for _, w := range s.windows {
		if w != s {
			all = append(all, w.tabs...)
		}
	}
	return all
}

// windowOf is the window a tab is in, nil for one that is in none.
func (s *shell) windowOf(t *tab) *shell {
	if s.indexOf(t) >= 0 {
		return s
	}
	for _, w := range s.windows {
		if w.indexOf(t) >= 0 {
			return w
		}
	}
	return nil
}

// lastWindow says that no other window is open: with this one the app's shared
// parts end too.
func (s *shell) lastWindow() bool {
	return !slices.ContainsFunc(s.windows, func(w *shell) bool { return w != s })
}

// anyWindowShown says that a window is on screen.
func (s *shell) anyWindowShown() bool {
	return s.windowActivity != windowHidden ||
		slices.ContainsFunc(s.windows, func(w *shell) bool { return w.windowActivity != windowHidden })
}

// comeForward shows the window and gives it the focus.
func (s *shell) comeForward() {
	s.used()
	s.awaited = false
	defer s.showAwaited()
	if s.window == nil {
		return
	}
	unhideApplication()
	s.window.Show()
	s.window.Focus()
}

// toFront runs fn on the UI thread for the window in front, for what belongs to
// the app and not to one window. It may be called from any goroutine.
func (c *sharedState) toFront(fn func(*shell)) {
	c.front.Load().postMain(func() { fn(c.front.Load()) })
}

// isFront says that this is the window used last. What the app shows once, as the
// AI chat, is there.
func (s *shell) isFront() bool { return s.front.Load() == s }

// inUse says that the user is in one of the windows, as of now.
func (s *shell) inUse() bool {
	return slices.ContainsFunc(s.windows, func(w *shell) bool { return w.activityNow() == windowForeground })
}

// shows says that a page is the one on show in some window.
func (s *shell) shows(a *app) bool {
	return a != nil && slices.ContainsFunc(s.windows, func(w *shell) bool { return w.activeApp() == a })
}

// shownWorkbench is the app of the one Workbench page.
func (s *shell) shownWorkbench() *app {
	for _, t := range s.allTabs() {
		if t.isWorkbench() {
			return t.app
		}
	}
	return nil
}

// used notes that the user turned to this window.
func (s *shell) used() {
	if s.front.Swap(s) != s && len(s.windows) > 1 {
		s.invalidate()
	}
}

// leave takes a closed window out while others stay open, and hands them the
// shared parts that were in its care.
func (s *shell) leave() {
	s.windows = slices.DeleteFunc(slices.Clone(s.windows), func(w *shell) bool { return w == s })
	next := s.windows[0]
	if s.front.Load() == s {
		s.front.Store(next)
	} else {
		next = s.front.Load()
	}
	s.gone.Store(true)
	delete(windowSinks, s.context)
	s.context = nil
	if s.work.bar != nil && next.window != nil {
		s.work.bar = next.window
	}
	if s.terminals.shell == s {
		next.keepTerminals()
	}
	next.invalidate()
}

// keepTerminals makes this the window that the Terminals page is in, with the
// tabs it keeps outside the strip.
func (s *shell) keepTerminals() {
	st := &s.terminals
	if st.shell == s {
		return
	}
	st.shell, st.card.shell = s, s
	for _, t := range slices.Concat(st.spaceTabs(), st.card.folders, slices.Collect(maps.Values(st.holders))) {
		s.adopt(t.app)
		// The window they were drawn in may be closed.
		t.app.keyWindow = s.context
	}
}

// adopt makes this the window that a page's app is in.
func (s *shell) adopt(a *app) {
	a.shellNow.Store(s)
	a.window = s.window
}

// takeTab moves a tab here from another window, before the tab now at that place,
// and shows it. The app goes on as it is: its repository stays open and its
// terminals run on. A window left without a tab closes.
func (s *shell) takeTab(t *tab, at int) {
	from := s.windowOf(t)
	if t == nil || from == nil || from == s {
		return
	}
	from.pullSettings()
	from.pullLayout(t.app)
	t.app.flushEdits()
	shown := from.activeTab()
	from.tabs = slices.DeleteFunc(slices.Clone(from.tabs), func(other *tab) bool { return other == t })
	delete(from.tabFocus, t)
	if from.tabColorTab == t {
		from.tabColorTab, from.tabColorOpen = nil, false
	}
	if from.tabReturnApp == t.app {
		from.tabReturnApp = nil
	}
	emptied := len(from.tabs) == 0
	if emptied {
		// It has a page until it is gone.
		from.tabs = []*tab{from.newTab("")}
	}
	s.adopt(t.app)

	// Pinned tabs stay in front of the others.
	pinned := 0
	for _, other := range s.tabs {
		if other.pinned {
			pinned++
		}
	}
	low, high := pinned, len(s.tabs)
	if t.pinned {
		low, high = 0, pinned
	}
	s.tabs = slices.Insert(slices.Clone(s.tabs), min(max(at, low), high), t)
	if s.active >= 0 && min(max(at, low), high) <= s.active && len(s.tabs) > 1 {
		s.active++
	}
	if t.isTerminals() {
		s.keepTerminals()
	}
	from.reindex(shown)
	if shown == t {
		from.refreshForegroundTab()
	}
	from.invalidate()
	s.activate(s.indexOf(t))
	if emptied && from.closeWindow != nil {
		s.outside(from.closeWindow)
	}
}

// shutdownShared ends what the app has once, with its last window.
func (s *shell) shutdownShared() {
	for _, end := range s.ends {
		end()
	}
	s.ends = nil
	s.stopSleepWatch()
	s.windowShortcut.stop()
	if s.layoutTimer != nil {
		s.layoutTimer.Stop()
	}
	s.pullLayout(s.activeApp())
	s.saveLayout()
	if s.stopUpdateWatch != nil {
		s.stopUpdateWatch()
		s.stopUpdateWatch = nil
	}
	s.closeAIChats()
	s.notices.close()
	if s.stopNoticeCommands != nil {
		s.stopNoticeCommands()
		s.stopNoticeCommands = nil
	}
	s.work.close()
	if s.resourceStop != nil {
		close(s.resourceStop)
		s.resourceStop = nil
	}
}

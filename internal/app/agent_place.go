package app

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/container"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// How a page is opened for an agent: in a repository the user lets it use, not
// while the user is busy with something else, and with a way back.

const (
	// agentUserWait is how long a question or an offer to show a page stands.
	agentUserWait = 2 * time.Minute
	// agentTyping is how long after the last key the user is still writing.
	agentTyping = time.Minute
	// agentTurn is how long the page one agent opened is left to it.
	agentTurn      = 5 * time.Second
	agentNoteLimit = 300
)

// agentQuestion is whether a caller may use a repository, on the way to the
// user.
type agentQuestion struct {
	done    chan struct{}
	allowed bool
	answer  func(bool)
}

// agentTarget is the repository a call is about.
type agentTarget struct {
	path string
	// tab holds it, nil where it is not open.
	tab *tab
}

// target finds the repository a call names, "" for the one it was started in, and
// asks the user where that is another one.
func (c *agentCall) target(name string) (agentTarget, error) {
	name = strings.TrimSpace(name)
	if c.who.bound != "" {
		return c.boundTarget(name)
	}
	if scheme, _, _ := strings.Cut(name, "://"); container.ValidEngine(strings.ToLower(scheme)) && scheme != name {
		// open_repository takes this short form, so an agent goes on with it.
		address, err := c.repositoryAddress(openArguments{Address: name})
		if err != nil {
			return agentTarget{}, err
		}
		name = address
	}
	path, shown := name, false
	if _, remote := canonicalRemoteReference(path); !remote && path != "" {
		path = namedPath(path)
		if !filepath.IsAbs(path) {
			return agentTarget{}, agentFail("invalid_params", "repo must be the full path of a repository, not %q", name)
		}
	}
	if path == "" {
		if path = enclosingCheckout(cleanRepoPath(c.who.Folder)); path == "" {
			// It was started in no repository, as a desktop client is.
			path, shown = c.who.Folder, true
		}
	}
	var found agentTarget
	owner := ""
	err := c.onMain(func() error {
		if path != "" {
			found.tab = c.shell.tabForPath(path, nil)
		}
		if active := c.shell.activeTab(); found.tab == nil && shown && active != nil && active.repository() && !active.isTerminals() {
			found.tab = active
		}
		if found.tab == nil && (path != "" || shown) {
			found.tab = c.panelTabFor(path)
		}
		if found.tab == nil {
			return nil
		}
		found.path = found.tab.path()
		owner = found.tab.app.openedMainWorktreePath()
		return nil
	})
	if err != nil {
		return found, err
	}
	if found.tab == nil {
		if found.path = path; path != "" {
			if _, remote := canonicalRemoteReference(path); !remote {
				found.path = enclosingCheckout(cleanRepoPath(path))
			}
		}
		if found.path == "" || shown {
			return found, agentFail("repo_not_found", "there is no repository at %q; give the full path of one as repo", shorten(path, 200))
		}
	}
	if owner == "" {
		owner = found.path
	}
	return found, c.allow(found.path, owner)
}

// allow lets a caller use the repository it was started in, with its worktrees,
// and asks the user about any other.
func (c *agentCall) allow(path, owner string) error {
	if c.permitted(path, owner) {
		return nil
	}
	home := cmp.Or(gitHome(path), owner)
	desk, key := &c.shell.agents, c.who.Session+"\x00"+home
	desk.mu.Lock()
	c.task.usesLeave(home)
	if desk.allowed[key] {
		desk.mu.Unlock()
		return nil
	}
	if desk.denied[key] {
		desk.mu.Unlock()
		return errAgentDenied()
	}
	question := desk.asking[key]
	fresh := question == nil
	if fresh {
		question = &agentQuestion{done: make(chan struct{})}
		question.answer = func(yes bool) {
			desk.mu.Lock()
			defer desk.mu.Unlock()
			if desk.asking[key] != question {
				return
			}
			delete(desk.asking, key)
			if question.allowed = yes; yes {
				if desk.allowed == nil {
					desk.allowed = map[string]bool{}
				}
				desk.allowed[key] = true
			}
			close(question.done)
		}
		if desk.asking == nil {
			desk.asking = map[string]*agentQuestion{}
		}
		desk.asking[key] = question
		safeAfterFunc(agentUserWait, func() { question.answer(false) })
	}
	desk.mu.Unlock()
	if fresh {
		err := c.onMain(func() error {
			withdraw := c.shell.tellForAgent(appToast{
				id: "agent-allow:" + key, kind: "warning", title: c.named("Let %s use this repository?", "Let a coding agent use this repository?"),
				description: path + "\n" + tr("It was started somewhere else. This lasts until that agent ends."),
				action:      "Allow", onAction: func() { question.answer(true) },
				moreActions: []appToastAction{{label: "Don't allow", onAction: func() { desk.deny(key); question.answer(false) }}},
				timeout:     agentUserWait, keepTimeout: true,
			}, "")
			go func() { <-question.done; withdraw() }()
			return nil
		})
		if err != nil {
			question.answer(false)
			return err
		}
	}
	desk.set(c.task, agentAsking, nil, nil)
	select {
	case <-question.done:
	case <-c.ctx.Done():
		if fresh {
			question.answer(false) // which takes it off the screen
		}
		return c.ctx.Err()
	}
	if !question.allowed {
		desk.mu.Lock()
		denied := desk.denied[key]
		desk.mu.Unlock()
		if denied {
			return errAgentDenied()
		}
		return agentFail("repo_not_allowed", "the user did not answer whether you may use this repository")
	}
	c.welcomed = time.Now()
	desk.set(c.task, agentRunning, nil, nil)
	return nil
}

// deny keeps a refusal as long as allow keeps a yes, so that the caller does not
// ask until the user gives in. A question left unanswered is no refusal.
func (d *agentDesk) deny(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.denied == nil {
		d.denied = map[string]bool{}
	}
	d.denied[key] = true
}

func errAgentDenied() error {
	return agentFail("repo_not_allowed", "the user did not allow this repository; they are not asked again until you are started anew")
}

func insideFolder(folder, root string) bool {
	if _, remote := canonicalRemoteReference(root); remote || folder == "" || root == "" {
		return false
	}
	inside, err := filepath.Rel(cleanRepoPath(root), cleanRepoPath(folder))
	return err == nil && inside != ".." && !strings.HasPrefix(inside, ".."+string(filepath.Separator)) && enclosingCheckout(cleanRepoPath(folder)) == ""
}

// gitHome is the folder that a repository on this computer shares with its
// worktrees, "" where there is none.
func gitHome(root string) string {
	if root == "" {
		return ""
	}
	if _, remote := canonicalRemoteReference(root); remote {
		return ""
	}
	dir := filepath.Join(root, ".git")
	info, err := os.Stat(dir)
	if err != nil {
		return ""
	}
	if !info.IsDir() {
		content, err := os.ReadFile(dir)
		line, _, _ := strings.Cut(string(content), "\n")
		named, found := strings.CutPrefix(strings.TrimSpace(line), "gitdir:")
		if err != nil || !found {
			return ""
		}
		if dir = filepath.FromSlash(strings.TrimSpace(named)); !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
		if common, err := os.ReadFile(filepath.Join(dir, "commondir")); err == nil && len(strings.TrimSpace(string(common))) > 0 {
			shared := filepath.FromSlash(strings.TrimSpace(string(common)))
			if !filepath.IsAbs(shared) {
				shared = filepath.Join(dir, shared)
			}
			dir = shared
		}
	}
	return cleanRepoPath(dir)
}

func hiddenRune(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Co, r)
}

// agentWords is a caller's own words, made harmless to show: on one line, with
// what cannot be seen written out.
func agentWords(note string) string {
	var out strings.Builder
	for _, r := range strings.Join(strings.Fields(note), " ") {
		if hiddenRune(r) {
			out.WriteString(fmt.Sprintf("‹%U›", r))
			continue
		}
		out.WriteRune(r)
	}
	return shorten(out.String(), agentNoteLimit)
}

// tellForAgent shows a notification on the page in front, and one of the
// system's too when the window is not on screen. task is what a click on that
// accepts. withdraw takes the first back, from anywhere.
func (s *shell) tellForAgent(toast appToast, task string) (withdraw func()) {
	a := s.activeApp()
	if a == nil {
		return func() {}
	}
	toast.stays = true
	a.notifyToast(toast)
	if s.activityNow() != windowForeground && s.notices != nil && !s.currentSettings().DesktopNotificationsOff && s.notices.supported() {
		id := noticeAgent + ":" + task
		s.notices.show(desktopNotice{id: id, group: noticeAgent, title: toast.title, body: toast.description})
	}
	s.invalidate()
	return func() { s.postMain(func() { a.withdrawToast(toast.id); s.invalidate() }) }
}

// accept opens the page a task waits to open.
func (d *agentDesk) accept(task string) {
	d.mu.Lock()
	t := d.tasks[task]
	var open func()
	if t != nil {
		open = t.open
	}
	d.mu.Unlock()
	if open != nil {
		open()
	}
}

// ready waits for the repository to be read.
func (c *agentCall) ready(t *tab) error {
	asked := false
	if err := c.until(func() (bool, error) {
		a := t.app
		// Only the user can say that a host is the right one.
		if asking := a.state == stateLoading && a.ssh.hostKeyPrompt != nil; asking != asked {
			if asked = asking; asking {
				c.waiting("The user is asked in lazygitGo to check the key of this SSH host. It is not connected yet.", nil)
			} else {
				c.shell.agents.set(c.task, agentRunning, nil, nil)
			}
		}
		switch {
		case !c.held(t):
			return false, agentFail("repo_not_found", "the repository was closed")
		case a.state == stateLoading:
			return false, nil
		case a.state != stateReady || a.session == nil:
			reason := a.errMessage
			if reason == "" {
				reason = "it could not be opened"
			}
			return false, agentFail("repo_not_found", "%s", shorten(redactDiagnostics(reason), 400))
		case a.editorOnlyWorkspace():
			return false, agentFail("unsupported", "this folder is open in the editor only; it has no Git pages")
		}
		// What is read over a connection that is gone looks like an empty repository.
		if a.renewConnection != nil {
			a.renewConnection()
		}
		switch {
		case a.connectionLost():
			reason := a.connection.reason
			if reason == "" {
				reason = "something is still running over the old connection"
			}
			return false, agentFail("not_connected", "the connection to this machine was lost: %s. The user can reconnect on the page of the repository", strings.TrimRight(shorten(redactDiagnostics(reason), 300), "."))
		case a.connectionHeld(), a.connectionEnded():
			return false, nil
		}
		return true, nil
	}); err != nil {
		return err
	}
	return c.reread(t, agentRereadWait)
}

// agentRereadWait is how long a call waits for its repository to be read again.
const agentRereadWait = 10 * time.Second

// reread reads a repository again and waits for it. An agent asks about what it has
// just done there, which the app has not seen: it watches no other machine, and no
// repository while its window is in the back. Where the user's work does not let it,
// or it takes longer than limit, the call goes on with what was read last.
func (c *agentCall) reread(t *tab, limit time.Duration) error {
	end, began, token := time.Now().Add(limit), false, uint64(0)
	c.stale = false
	return c.until(func() (bool, error) {
		a := t.app
		switch {
		case began && (!a.refreshBusy || a.refreshToken != token):
			return true, nil
		case !c.held(t), a.state != stateReady, a.editorOnlyWorkspace(), a.connectionHeld(), time.Now().After(end):
			c.stale = true
			return true, nil
		case began, a.refreshBusy, a.actionBusy, a.repositoryDetailsLoading:
			// A read that goes on may have begun before the agent's change.
			return false, nil
		}
		if a.readAgain != nil && a.quietRefreshAllowed() && !a.menuShowing {
			a.readAgain()
		}
		began, token = a.refreshBusy, a.refreshToken
		c.stale = !began
		return !began, nil
	})
}

// asRead is added to what a call did not find, where that may have changed.
func (c *agentCall) asRead() string {
	if c.stale {
		return " as far as lazygitGo knows; it could not read the repository again just now, so try again in a moment"
	}
	return ""
}

// openTarget is the repository a call names, which has to be open and read: what
// is asked of it goes through its session.
func (c *agentCall) openTarget(name string) (agentTarget, error) {
	target, err := c.target(name)
	if err != nil {
		return target, err
	}
	if target.tab == nil {
		return target, agentFail("repo_not_found", "this repository is not open in lazygitGo; use open_repository first")
	}
	return target, c.ready(target.tab)
}

// agentPage is a page to show.
type agentPage struct {
	// name is what the user reads, and note the caller's words about it.
	name, note string
	section    int
	// about tells the user what on the page it is, such as the file, and root is
	// the repository.
	about func(root string) string
	root  string
	// check looks at what it needs before anything on screen changes.
	check func(context.Context, repository.Session, bool) error
	open  func(*app) error
	// tab has it in the repository's own tab, also where a panel shows that.
	tab bool
	// whole is the repository on any page, beside one for the folder panel, and
	// terminal a shell.
	whole, beside, terminal bool
	// settings says that it is a page of the settings.
	settings bool
}

// show opens a page of a repository once the user is free for it, and says where.
func (c *agentCall) show(repo string, page agentPage) (*app, string, error) {
	target, err := c.target(repo)
	if err != nil {
		return nil, "", err
	}
	page.root = target.path
	if target, err = c.besideTerminals(target, page); err != nil {
		return nil, "", err
	}
	beside, err := c.goesBeside(target, page)
	if err != nil {
		return nil, "", err
	}
	if beside {
		return c.showBeside(target, page)
	}
	page.tab = page.tab || !c.who.own
	check := func() error { return c.checkPage(target.tab, page) }
	opened := target.tab == nil
	if opened {
		err = c.whenFree(nil, page, func() error {
			if c.shell.repositoryCount() >= c.shell.repositoryLimit() {
				return agentFail("too_many_repositories", "lazygitGo has as many repositories open as it keeps; the user has to close one")
			}
			from := c.shell.placeNow()
			c.shell.openTabWithPolicy(target.path, openGitOnly)
			if target.tab = c.shell.tabForPath(target.path, nil); target.tab == nil {
				return agentFail("repo_not_found", "the repository did not open")
			}
			c.from = &from
			return nil
		})
		if err == nil {
			err = check()
		}
		if err == nil {
			err = c.onMain(func() error { return c.shell.showForAgent(c, target.tab, page) })
		}
	} else if err = check(); err == nil {
		err = c.whenFree(target.tab, page, func() error { return c.shell.showForAgent(c, target.tab, page) })
	}
	if err != nil {
		return nil, "", err
	}
	return target.tab.app, target.path, nil
}

// checkPage waits for a repository and looks at what a page of it needs.
func (c *agentCall) checkPage(t *tab, page agentPage) error {
	if err := c.ready(t); err != nil || page.check == nil {
		return err
	}
	var session repository.Session
	var jj bool
	if err := c.onMain(func() error { session, jj = t.app.session, t.app.jjMode(); return nil }); err != nil {
		return err
	}
	return page.check(c.ctx, session, jj)
}

// inTheWay says whether a page has to wait for the user.
func (c *agentCall) inTheWay(t *tab, page agentPage) bool {
	switch {
	case page.beside:
		return c.frontWindow().panelBusy(c, t, page)
	case page.terminal:
		return c.frontWindow().terminalBusy(c, page)
	}
	return c.shell.userBusy(c, t, page)
}

// whenFree runs open at once, or when the user accepts it where they are in the
// middle of something. tab is where it leads, nil for a new one.
func (c *agentCall) whenFree(t *tab, page agentPage, open func() error) error {
	var chosen chan error
	var agreed chan struct{}
	var withdraw func()
	desk := &c.shell.agents
	err := c.onMain(func() error {
		if !c.inTheWay(t, page) {
			return open()
		}
		chosen, agreed = make(chan error, 1), make(chan struct{}, 1)
		offer := appToast{id: "agent-show:" + c.task.id, kind: "info", timeout: agentUserWait, keepTimeout: true,
			title: c.named("%s wants to show you: %s", "A coding agent wants to show you: %s", page.title())}
		accept := func() {
			desk.mu.Lock()
			waiting := c.task.open != nil && !c.task.ended
			c.task.open = nil
			desk.mu.Unlock()
			switch {
			case !waiting || c.ctx.Err() != nil:
			case c.coveredFor(t, page):
				// What they have open is theirs to close.
				later := offer
				later.description = tr("It opens once you close what is open now.")
				c.shell.tellForAgent(later, "")
				agreed <- struct{}{}
			default:
				chosen <- open()
				c.shell.invalidate()
			}
		}
		desk.mu.Lock()
		c.task.open = accept
		desk.mu.Unlock()
		first := offer
		first.description, first.action, first.onAction = page.words(), "Show", func() { c.shell.request(accept) }
		withdraw = c.shell.tellForAgent(first, c.task.id)
		return nil
	})
	if chosen == nil {
		return err
	}
	desk.set(c.task, agentQueued, nil, nil)
	defer withdraw()
	defer func() {
		desk.mu.Lock()
		c.task.open = nil
		desk.mu.Unlock()
	}()
	select {
	case err := <-chosen:
		if err == nil {
			desk.set(c.task, agentRunning, nil, nil)
		}
		return err
	case <-agreed:
		if err := c.uncovered(t, page); err != nil {
			return err
		}
		if err := c.onMain(open); err != nil {
			return err
		}
		desk.set(c.task, agentRunning, nil, nil)
		return nil
	case <-time.After(agentUserWait + time.Second):
		return agentFail(agentTimedOut, "the user did not open it; nothing was shown")
	case <-c.ctx.Done():
		return c.ctx.Err()
	}
}

func (p agentPage) words() string {
	if note := agentWords(p.note); note != "" {
		return trf("The agent says: %s", note)
	}
	return ""
}

// userBusy says that a page opening by itself now would be in the user's way.
func (s *shell) userBusy(c *agentCall, t *tab, page agentPage) bool {
	active := s.activeTab()
	a := s.activeApp()
	if a == nil || c.asked {
		return false
	}
	if s.agentWouldCover(c, t, page) {
		return true
	}
	switch {
	case active.isTerminals():
		// The terminal in use has to come along.
		entry, ok := s.agentTerminal(c.who)
		return !ok || t != active && (t == nil || entry.tab != t)
	case a.terminalFocused():
		return t != active
	}
	return a.textFocused() && time.Since(a.typedAt) < agentTyping
}

// agentWouldCover says that the window is out of sight or has something open over the
// page, or that another agent has just shown a page in it.
func (s *shell) agentWouldCover(c *agentCall, t *tab, page agentPage) bool {
	a, d := s.activeApp(), &s.agents
	return s.activityNow() == windowHidden || s.palette.open || s.activity.open ||
		s.covered(a, page.settings) || t != nil && t.app != a && s.covered(t.app, page.settings) ||
		d.jumper != "" && d.jumper != c.who.Session && time.Since(d.jumped) < agentTurn
}

// agentTerminal is the shell of an open repository that a caller runs in.
func (s *shell) agentTerminal(who agentCaller) (agentEntry, bool) {
	if who.Pane == "" {
		return agentEntry{}, false
	}
	for _, entry := range s.terminals.shellEntries() {
		if entry.ref.ID == who.Pane && entry.open && entry.tab != nil {
			return entry, true
		}
	}
	return agentEntry{}, false
}

// showForAgent goes to a page, takes a terminal that filled the window along in
// the dock, and offers the way back.
func (s *shell) showForAgent(c *agentCall, t *tab, page agentPage) error {
	// A page that a chat leads to opens in the panel beside the terminals, where the
	// repository is there. What the panel has no page for goes to the tab.
	panel := s.panelWindow(t.app)
	if panel != nil && (page.tab || page.section >= 0 && !t.app.cardOffers(page.section)) {
		if !panel.adoptCardFolder(t, false) {
			return agentFail("too_many_repositories", "lazygitGo has as many repositories open as it keeps; the user has to close one")
		}
		panel = nil
	}
	if s = cmp.Or(panel, s.windowOf(t)); s == nil || t.app.state != stateReady {
		return agentFail("repo_not_found", "the repository was closed")
	}
	a := t.app
	if s.covered(a, page.settings) {
		return errAgentCovered()
	}
	from := s.placeNow()
	if c.from != nil {
		from = *c.from
	}
	session := uint64(0)
	if panel != nil {
		// The terminals stay where they are.
	} else if s.activeTab().isTerminals() {
		if entry, ok := s.agentTerminal(c.who); ok && entry.tab == t {
			session = entry.session
		}
	} else if shell := a.activeTerminal(); shell != nil && s.activeTab() == t &&
		(a.terminalPageShown() || a.term.panelOpen && a.term.percent >= 100) {
		session = shell.id
	}
	for _, page := range append(s.pagesInFront(), a) {
		page.closeAgentHistory()
	}
	if panel == nil && s.activeTab() != t {
		s.activateTab(t)
	}
	if err := a.visit(page.section, func() error { return page.open(a) }); err != nil {
		return err
	}
	if session != 0 && a.openTerminal() {
		a.showTerminalSession(session)
	}
	if c.asked {
		s.invalidate()
		return nil
	}
	c.shownIn = agentInTab
	if panel != nil {
		// Opening a page asks for the keyboard, which stays in the terminal.
		s.terminals.card.takeFocus = false
		c.shownIn = agentInPanel
		s.keyboardToTerminal()
	}
	s.noteAgentPage(c, from, page)
	s.syncTerminals()
	return nil
}

// noteAgentPage tells the user what an agent opened, and offers the way back.
func (s *shell) noteAgentPage(c *agentCall, from agentPlace, page agentPage) {
	step := agentStep{from: from, title: c.agentOpenedTitle(page), words: page.words(), task: c.task.id}
	a := s.activeApp()
	c.retitle = func() { s.retitleAgentPage(c, a, page) }
	s.agents.keepBack(step, c.who.Session)
	s.agents.left = s.placeNow()
	s.offerBack(step)
	s.invalidate()
}

// landed brings the notification of a page up to date once it is known where on
// the page the user is: a line asked for need not be there.
func (c *agentCall) landed() {
	_ = c.onMain(func() error {
		if c.retitle != nil {
			c.retitle()
		}
		return nil
	})
}

// retitleAgentPage names a page anew that was told of on a. A notification that the
// user closed stays away.
func (s *shell) retitleAgentPage(c *agentCall, a *app, page agentPage) {
	trail := s.agents.trail
	for at := len(trail) - 1; at >= 0; at-- {
		step := &trail[at]
		if step.task != c.task.id {
			continue
		}
		title := c.agentOpenedTitle(page)
		if step.title == title {
			return
		}
		step.title = title
		if at == len(trail)-1 && a != nil && s.activeApp() == a && a.toastShown(agentShownToast) {
			s.offerBack(*step)
			s.invalidate()
		}
		return
	}
}

func (c *agentCall) agentOpenedTitle(page agentPage) string {
	return c.named("%s opened: %s", "A coding agent opened: %s", page.title())
}

// agentShownToast is the notification with the way back.
const agentShownToast = "agent-shown"

// offerBack tells of a page that an agent opened and is on screen.
func (s *shell) offerBack(step agentStep) {
	if a := s.activeApp(); a != nil {
		a.notifyToast(appToast{
			id: agentShownToast, kind: "info", title: step.title, description: step.words,
			action: "Back", onAction: func() { s.request(s.leaveAgentPage) }, timeout: 20 * time.Second, keepTimeout: true,
		})
	}
}

// named says who calls, by the name of the agent and the folder it was started in,
// as several may be at work. An agent without a name has the other words.
func (c *agentCall) named(words, nameless string, more ...any) string {
	name := agentName(c.who.Agent).Name
	if name == "" {
		return trf(nameless, more...)
	}
	if folder := path.Base(strings.ReplaceAll(c.who.Folder, `\`, "/")); folder != "." && folder != "/" {
		name += " · " + shorten(agentWords(folder), 40)
	}
	return trf(words, append([]any{name}, more...)...)
}

// visit changes the page without changing what the user prefers: a page they hid
// is there until they leave it.
func (a *app) visit(section int, open func() error) error {
	if section >= 0 && !a.sectionVisible(section) {
		if a.guestSection = section + 1; !a.sectionVisible(section) {
			a.guestSection = 0
			return agentFail("unsupported", "this repository has no such page")
		}
	}
	a.visiting = true
	defer func() { a.visiting = false }()
	return open()
}

// agentPlace is where the user was.
type agentPlace struct {
	tab     *tab
	section int
	commit  string
	row     int
	graph   commitQuery
	compare struct {
		from, to, file string
		mode           compareMode
	}
	// file and line are where the editor was.
	file string
	line int
	// terminal is the shell that was in use, and panel how the folder panel was,
	// nil away from the Terminals page.
	terminal string
	panel    *panelPlace
	// history is one an agent had opened over the page.
	history historyPlace
}

func (s *shell) placeNow() agentPlace {
	t := s.activeTab()
	if t == nil {
		return agentPlace{}
	}
	place := placeOf(t)
	if place.terminal = s.terminalInUse(); t.isTerminals() {
		place.panel = s.panelNow()
	}
	return place
}

func placeOf(t *tab) agentPlace {
	place := agentPlace{tab: t}
	if t.app.state != stateReady {
		return place
	}
	a := place.tab.app
	place.section, place.history = a.workspaceTab, a.agentHistoryNow()
	place.commit = commitHashAt(a.visibleCommits(), a.selectedCommit)
	place.row, _ = a.commitList.Visible()
	place.graph = commitQuery{applied: a.graphFilter.applied, all: a.graphFilter.all, defaulted: a.graphFilter.defaulted, pending: a.graphFilter.pending}
	place.compare.from, place.compare.to, place.compare.mode = a.compare.appliedFrom, a.compare.appliedTo, a.compare.appliedMode
	if at := a.compare.selected; at >= 0 && at < len(a.compare.files) {
		place.compare.file = a.compare.files[at].Path
	}
	if at := a.currentCodeNavigationLocation(); at.path != "" {
		place.file, place.line = at.path, at.line
	}
	return place
}

// same says that going from one place to the other would change nothing to see.
func (p agentPlace) same(other agentPlace) bool {
	if p.tab != other.tab || p.section != other.section || p.history != other.history || p.terminal != other.terminal || (p.panel == nil) != (other.panel == nil) {
		return false
	}
	if p.panel != nil {
		one, two := p.panel, other.panel
		return one.open == two.open && one.pinned == two.pinned && one.shown == two.shown && one.at.same(two.at)
	}
	switch {
	case isCommitSection(p.section):
		return p.commit == other.commit && p.graph.all == other.graph.all && commitFiltersEqual(p.graph.applied, other.graph.applied)
	case p.section == sectionCompare:
		return p.compare == other.compare
	case p.section == sectionCode:
		return p.file == other.file && p.line == other.line
	}
	return true
}

// agentStep is a page that an agent opened: where the user was before, and what
// they are told of it.
type agentStep struct {
	from         agentPlace
	title, words string
	task         string // whose page it is
}

// agentTrailKept is how many steps lead back at most.
const agentTrailKept = 12

// keepBack notes the way back from a page. Where the user has moved since an
// agent's last page, it starts anew from there.
func (d *agentDesk) keepBack(step agentStep, who string) {
	d.jumped, d.jumper = time.Now(), who
	if !d.left.unmoved(step.from) {
		d.trail = nil
	}
	if d.trail = append(d.trail, step); len(d.trail) > agentTrailKept {
		// Where the user was at first stays.
		d.trail = slices.Delete(d.trail, 1, 2)
	}
}

// stepBack takes the last step off that leads somewhere else, and says where.
func (s *shell) stepBack() (agentPlace, bool) {
	d, now := &s.agents, s.placeNow()
	for len(d.trail) > 0 {
		to := d.trail[len(d.trail)-1].from
		d.trail = slices.Delete(d.trail, len(d.trail)-1, len(d.trail))
		if to.tab != nil && s.windowOf(to.tab) != nil && !to.same(now) {
			return to, true
		}
	}
	return agentPlace{}, false
}

// leaveAgentPage goes back to where the user was before an agent opened the page on
// screen. That may be the page of another agent, which has a way back of its own.
func (s *shell) leaveAgentPage() {
	to, ok := s.stepBack()
	s.agents.left, s.agents.jumper = to, ""
	if !ok {
		return
	}
	defer func() {
		if trail := s.agents.trail; len(trail) > 0 {
			s.offerBack(trail[len(trail)-1])
		}
	}()
	for _, page := range s.pagesInFront() {
		page.closeAgentHistory()
	}
	s.activateTab(to.tab)
	a := to.tab.app
	if to.panel != nil {
		if entry, ok := s.terminals.shellEntry(to.terminal); ok && to.terminal != s.terminalInUse() {
			s.terminals.showAgent(entry.key)
		}
		s.returnPanel(to.panel)
		s.invalidate()
		return
	}
	if a.state != stateReady || to.tab.ownPage() {
		return
	}
	if entry, ok := s.terminals.shellEntry(to.terminal); ok && entry.tab == to.tab && to.terminal != s.terminalInUse() {
		a.showTerminalSession(entry.session)
	}
	_ = a.visit(to.section, func() error {
		a.returnTo(to)
		return nil
	})
	s.invalidate()
}

func (a *app) returnTo(to agentPlace) {
	a.setWorkspaceTab(to.section)
	if to.history.file != "" {
		defer a.openAgentHistory(to.history)
	}
	if graph := &a.graphFilter; !commitFiltersEqual(graph.applied, to.graph.applied) || graph.all != to.graph.all {
		graph.reset()
		graph.applied, graph.draft = to.graph.applied, to.graph.applied
		graph.all, graph.defaulted, graph.pending = to.graph.all, to.graph.defaulted, to.graph.pending
		graph.limit = repository.SnapshotCommitLimit
		if graph.narrows() {
			a.runCommitFilter(sectionGraph, to.commit)
		}
	}
	switch {
	case isCommitSection(to.section):
		if at := slices.IndexFunc(a.visibleCommits(), func(commit repository.Commit) bool { return commit.Hash == to.commit }); at >= 0 {
			a.commitList.Choose(at)
			scrollAfterFrames(func() { a.commitList.ScrollTo(to.row, s.Start) })
		}
	case to.section == sectionCompare && to.compare.from != "" &&
		(a.compare.appliedFrom != to.compare.from || a.compare.appliedTo != to.compare.to || a.compare.appliedMode != to.compare.mode):
		a.startComparison(to.compare.from, to.compare.to, to.compare.mode)
		if to.compare.file != "" {
			a.compare.place = comparePlace{kept: true, tab: a.compare.tab, path: to.compare.file}
		}
	case to.section == sectionCode && to.file != "":
		if now := a.currentCodeNavigationLocation(); now.path != to.file || now.line != to.line {
			a.openCodeFile(to.file, to.line)
		}
	}
}

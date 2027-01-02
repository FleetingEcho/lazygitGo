package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// What coding agents may do with the Terminals page: open pages in the panel beside
// the terminals, turn it, see which terminals there are and go to one. They read and
// lead there; nothing is typed into a terminal, and what one shows is not told.

const (
	agentTerminalsTool = "list_terminals"
	agentInPanel       = "panel"
	agentInTab         = "tab"
	// agentKeyPause is how long the user has to have pressed no key before the
	// terminal with the keyboard changes: the rest of a line would go elsewhere.
	agentKeyPause = 3 * time.Second
)

// agentWhere is the argument of the tools that open a page: beside the terminals or
// in the repository's own tab. Left out, it is the panel while the user is on the
// Terminals page, and the tab otherwise.
type agentWhere struct{ Where string }

func (w agentWhere) place() string { return w.Where }

func agentWhereInput() map[string]any {
	return map[string]any{"enum": []string{agentInPanel, agentInTab}}
}

// agentWhereHinted is it for the pages asked for most, with a word for the clients
// that leave out the server's instructions.
func agentWhereHinted() map[string]any {
	where := agentWhereInput()
	where["description"] = "panel if they say right panel"
	return where
}

// placed is the result of a page that opened, with a word on where.
type placed struct {
	result any
	where  string
}

func (p placed) MarshalJSON() ([]byte, error) {
	text, err := json.Marshal(p.result)
	if err != nil || len(text) < 2 || text[0] != '{' {
		return text, err
	}
	where := `{"shown_in":"` + p.where + `"`
	if text[1] != '}' {
		where += ","
	}
	return append([]byte(where), text[1:]...), nil
}

func (c *agentCall) withPlace(result any) any {
	if c.places && c.shownIn != "" && result != nil {
		return placed{result, c.shownIn}
	}
	return result
}

// goesBeside says that a page is to open in the panel, and refuses one that the
// panel was asked for and does not have.
func (c *agentCall) goesBeside(target agentTarget, page agentPage) (bool, error) {
	if c.who.own || !c.places || c.inTab || c.where == agentInTab {
		return false, nil
	}
	asked := c.where == agentInPanel
	if !page.whole && !cardSection(page.section) {
		if asked {
			return false, agentFail("unsupported", "the panel beside the terminals has no such page; it has %s. Use where tab", strings.Join(aiPanelPages(), ", "))
		}
		return false, nil
	}
	beside := false
	return beside, c.onMain(func() error {
		if !asked && (page.whole || !c.frontWindow().activeTab().isTerminals()) {
			return nil
		}
		t := target.tab
		if _, remote := canonicalRemoteReference(target.path); remote && t == nil {
			if asked {
				return agentFail("unsupported", "the panel reads only repositories of this computer by itself; open this one in a tab first")
			}
			return nil
		}
		if t != nil && t.app.state == stateReady && !page.whole && !t.app.cardOffers(page.section) {
			if asked {
				return agentFail("unsupported", "the panel has no such page for this repository. Use where tab")
			}
			return nil
		}
		beside = true
		return nil
	})
}

// showBeside opens a page in the panel once the user is free for it. The terminals
// stay as they are, and keep the keyboard.
func (c *agentCall) showBeside(target agentTarget, page agentPage) (*app, string, error) {
	page.beside = true
	if target.tab != nil {
		// What is not there is told before anything on screen changes.
		if err := c.checkPage(target.tab, page); err != nil {
			return nil, "", err
		}
	}
	checked := target.tab != nil
	var window *shell
	shown := false
	if err := c.whenFree(target.tab, page, func() error {
		window = c.frontWindow()
		from := window.placeNow()
		c.from = &from
		shown = target.tab != nil && window.panelWindow(target.tab.app) == window && !window.terminals.card.closing
		return nil
	}); err != nil {
		return nil, "", err
	}
	if !shown {
		_, t, err := c.turnPanelTo(target.path, false, true)
		if err != nil {
			return nil, "", err
		}
		target.tab = t
	}
	if !checked {
		if err := c.checkPage(target.tab, page); err != nil {
			return nil, "", err
		}
	}
	if err := c.onMain(func() error {
		if !page.whole && !target.tab.app.cardOffers(page.section) {
			return agentFail("unsupported", "the panel has no such page for this repository. Use where tab")
		}
		if window.panelWindow(target.tab.app) != window {
			return agentFail(agentReplaced, "the user left the panel")
		}
		return window.showForAgent(c, target.tab, page)
	}); err != nil {
		return nil, "", err
	}
	return target.tab.app, target.path, nil
}

// callerTerminal is the terminal a caller runs in, also that of a workspace.
func (s *shell) callerTerminal(who agentCaller) (agentEntry, bool) {
	if who.Pane == "" {
		return agentEntry{}, false
	}
	for _, entry := range s.terminals.shellEntries() {
		if entry.ref.ID == who.Pane {
			return entry, true
		}
	}
	return agentEntry{}, false
}

// callerInUse says that the user is at the terminal a caller runs in: they have
// just told it what to do.
func (s *shell) callerInUse(who agentCaller) bool {
	entry, ok := s.callerTerminal(who)
	return ok && entry.key == s.terminalInUse()
}

// terminalInUse is the key of the terminal that the page on screen shows, the
// chosen one of a split; "" for none.
func (s *shell) terminalInUse() string {
	t := s.activeTab()
	if t == nil {
		return ""
	}
	if t.isTerminals() {
		if t = s.terminals.target; s.terminals.card.hidesTerminals() {
			return ""
		}
	} else if !t.app.terminalVisible() {
		return ""
	}
	if t == nil || t.app == nil {
		return ""
	}
	if session := t.app.activeTerminal(); session != nil && session.id != 0 {
		return fmt.Sprintf("%d:%d", t.id, session.id)
	}
	return ""
}

// panelBusy says that a page opening in the panel now would be in the user's way.
// One that changes beside the terminal they write in is not, as the keyboard stays.
func (s *shell) panelBusy(c *agentCall, t *tab, page agentPage) bool {
	a := s.activeApp()
	if a == nil || c.asked {
		return false
	}
	if s.agentWouldCover(c, t, page) {
		return true
	}
	if !s.activeTab().isTerminals() {
		if a.terminalFocused() {
			return !s.callerInUse(c.who)
		}
		return a.textFocused() && time.Since(a.typedAt) < agentTyping
	}
	st := &s.terminals
	card := &st.card
	if entry, ok := s.callerTerminal(c.who); card.hidesTerminals() || ok && !st.onPage(entry) {
		return true
	}
	if !card.open || card.app == nil {
		return false
	}
	// A repository that the user or a chat of theirs pinned stays.
	pinned := card.pinned != nil && card.pinned != s.agents.pinned && card.pinned != t
	// Once its question is answered, the keyboard may go back to the panel. That is
	// no reason to ask the user again.
	focused := card.app.cardFocused() && time.Since(c.welcomed) > agentTurn
	return pinned || focused || s.covered(card.app, page.settings)
}

// terminalBusy is panelBusy for a change of the terminal in use, which takes the
// keyboard along.
func (s *shell) terminalBusy(c *agentCall, page agentPage) bool {
	a := s.activeApp()
	if a == nil || c.asked {
		return false
	}
	card := s.terminals.card.app
	switch {
	case s.agentWouldCover(c, nil, page), card != nil && (card.cardFocused() || s.covered(card, false)):
		return true
	case s.activeTab().isTerminals(), a.terminalFocused():
		return !s.callerInUse(c.who) || time.Since(a.typedAt) < agentKeyPause
	}
	return a.textFocused() && time.Since(a.typedAt) < agentTyping
}

// --- the way back ---

// panelPlace is how the panel was, and what it showed.
type panelPlace struct {
	open   bool
	pinned *tab
	// byAgent says that it was not the user who pinned it.
	byAgent bool
	// path is the folder of pinned, which is let go of while another shows.
	path  string
	shown *tab
	at    agentPlace
}

func (s *shell) panelNow() *panelPlace {
	card := &s.terminals.card
	place := &panelPlace{open: card.open && !card.closing, pinned: card.pinned}
	if card.pinned != nil {
		place.path, place.byAgent = card.pinned.path(), card.pinned == s.agents.pinned
	}
	if place.open && card.app != nil {
		if place.shown = card.tabOf(card.app); place.shown != nil {
			place.at = placeOf(place.shown)
		}
	}
	return place
}

// unmoved says that the user is still where an agent's last page led.
func (p agentPlace) unmoved(now agentPlace) bool {
	if p.tab != now.tab || p.section != now.section {
		return false
	}
	if p.panel == nil || now.panel == nil {
		return p.panel == now.panel
	}
	return p.terminal == now.terminal && p.panel.open == now.panel.open && p.panel.shown == now.panel.shown && p.panel.at.section == now.panel.at.section
}

// returnPanel has the panel as it was before an agent turned it.
func (s *shell) returnPanel(to *panelPlace) {
	card := &s.terminals.card
	s.agents.pinned = nil
	if card.pinned = to.pinned; card.pinned != nil && card.tabOf(card.pinned.app) == nil {
		card.pinned = card.folderTab(to.path, true)
	}
	if to.byAgent {
		s.agents.pinned = card.pinned
	}
	if to.open != (card.open && !card.closing) {
		card.setOpen(to.open)
	}
	if t := to.shown; t != nil && card.tabOf(t.app) != nil && t.app.state == stateReady {
		_ = t.app.visit(to.at.section, func() error { t.app.returnTo(to.at); return nil })
	}
	card.takeFocus = false
	s.syncTerminalsCard()
	s.keyboardToTerminal()
}

// keyboardToTerminal gives the keyboard back to the terminal in use after the press
// of a button in a notification, unless it is in the panel or where the user writes.
func (s *shell) keyboardToTerminal() {
	card, a := &s.terminals.card, s.activeApp()
	if a == nil || !s.activeTab().isTerminals() || card.hidesTerminals() || a.textFocused() || card.app != nil && card.app.cardFocused() {
		return
	}
	card.toTerminal = true
}

// --- the tools ---

type agentPanel struct {
	Open       bool   `json:"open"`
	Repository string `json:"repository,omitempty"`
	Branch     string `json:"branch,omitempty"`
	Page       string `json:"page,omitempty"`
	Follows    bool   `json:"follows_terminals"`
	// Other says that it shows a repository the caller may not use.
	Other bool `json:"other_repository,omitempty"`

	owner string
}

// agentPanelNow is what the panel shows. It is for the main thread.
func (s *shell) agentPanelNow() agentPanel {
	card := &s.terminals.card
	now := agentPanel{Open: card.open && !card.closing && s.activeTab().isTerminals(), Follows: card.pinned == nil}
	if a := card.app; now.Open && a != nil {
		if t := card.tabOf(a); t != nil {
			now.Repository, now.Branch, now.Page = t.path(), a.snapshot.Branch, agentSectionName(cardTabOf(a.workspaceTab))
			now.owner = a.openedMainWorktreePath()
		}
	}
	return now
}

// tell leaves out what a caller may not know of.
func (c *agentCall) tellPanel(now agentPanel) agentPanel {
	if now.Repository != "" && !c.permitted(now.Repository, cmp.Or(now.owner, now.Repository)) {
		return agentPanel{Open: now.Open, Follows: now.Follows, Other: true}
	}
	return now
}

func switchPanelAction(c *agentCall) (any, error) {
	var args struct {
		Repo, Page, Note string
		Follow           bool  `json:"follow_terminals"`
		Open             *bool `json:"open"`
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	section := agentSectionNamed(args.Page)
	closes := args.Open != nil && !*args.Open
	switch {
	case args.Page != "" && !slices.Contains(cardSections, section):
		return nil, agentFail("invalid_params", "page must be one of %s", strings.Join(aiPanelPages(), ", "))
	case (closes || args.Follow) && (args.Repo != "" || args.Page != ""), closes && args.Follow:
		return nil, agentFail("invalid_params", "open false and follow_terminals each stand alone")
	}
	page := agentPage{name: "Folder panel", note: args.Note, section: -1, whole: true, beside: true}
	var err error
	switch {
	case closes, args.Follow:
		var window *shell
		already := false
		if err = c.onMain(func() error {
			window = c.frontWindow()
			now := window.agentPanelNow()
			already = closes && !now.Open || args.Follow && now.Open && now.Follows
			return nil
		}); err != nil || already {
			break
		}
		if err = c.whenFree(nil, page, func() error {
			if window = c.frontWindow(); closes && window.activeTab().isTerminals() {
				card := &window.terminals.card
				card.setOpen(false)
				// The keyboard was not in the panel, and stays where it is.
				card.toTerminal = false
			}
			window.agents.pinned = nil
			window.invalidate()
			return nil
		}); err == nil && args.Follow {
			_, _, err = c.turnPanelTo("", true, true)
		}
	default:
		c.where, c.places = agentInPanel, true
		if page.beside = false; args.Page != "" {
			page.whole, page.section, page.name = false, section, workspaceSections[section]
		}
		page.open = func(*app) error {
			if args.Page != "" {
				c.frontWindow().terminals.card.show(section)
			}
			return nil
		}
		_, _, err = c.show(args.Repo, page)
	}
	if err != nil {
		return nil, err
	}
	// It is in the result by itself.
	c.shownIn = ""
	var now agentPanel
	if err := c.onMain(func() error { now = c.frontWindow().agentPanelNow(); return nil }); err != nil {
		return nil, err
	}
	return c.tellPanel(now), nil
}

type listedTerminal struct {
	ID string `json:"id"`
	// Pane is how the `lazygitgo pane` commands call it.
	Pane  string `json:"pane_id,omitempty"`
	Title string `json:"title,omitempty"`
	Agent string `json:"agent,omitempty"`
	State string `json:"agent_state,omitempty"`
	// Minutes is for how long the agent has been so.
	Minutes    int    `json:"minutes_in_state,omitempty"`
	Workspace  string `json:"workspace,omitempty"`
	Repository string `json:"repository,omitempty"`
	Folder     string `json:"folder,omitempty"`
	Branch     string `json:"branch,omitempty"`
	Yours      bool   `json:"yours,omitempty"`
	OnScreen   bool   `json:"on_screen,omitempty"`
	InUse      bool   `json:"in_use,omitempty"`

	folder, owner string
}

// listedTerminalOf is what there is to tell of a shell, for the main thread.
func (s *shell) listedTerminalOf(entry agentEntry, who agentCaller) listedTerminal {
	st := &s.terminals
	one := listedTerminal{ID: entry.key, Pane: entry.ref.ID, Title: shorten(agentWords(entry.title), 200), Agent: entry.run.Name,
		Workspace: st.entry(entry.terminals).name, Yours: who.Pane != "" && entry.ref.ID == who.Pane, folder: st.agentFolder(entry)}
	one.InUse = entry.key == s.terminalInUse()
	one.OnScreen = one.InUse || s.activeTab().isTerminals() && st.onPage(entry)
	if entry.run.ID != "" {
		status := st.status[entry.pid]
		if one.State = status.mark().state(); status != nil && !status.since.IsZero() {
			one.Minutes = int(time.Since(status.since).Minutes())
		}
	}
	if one.folder == "" {
		one.Repository = entry.path
		if entry.tab != nil && entry.tab.repository() {
			one.Repository = entry.tab.path()
		}
	}
	return one
}

// settle finds the repository a terminal is in, which reads the disk.
func (one *listedTerminal) settle() {
	if one.folder == "" {
		return
	}
	root := enclosingCheckout(cleanRepoPath(one.folder))
	if root == "" {
		one.Folder = one.folder
		return
	}
	one.Repository = root
	if identity, ok := localRecentIdentity(root); ok {
		one.Branch = identity.branch
	}
}

// place is the repository or folder that a caller needs leave for.
func (one *listedTerminal) place() string { return cmp.Or(one.Repository, one.Folder) }

func listTerminalsAction(c *agentCall) (any, error) {
	if err := c.read(&struct{}{}); err != nil {
		return nil, err
	}
	result := struct {
		OnPage    bool             `json:"terminals_page_on_screen"`
		Panel     agentPanel       `json:"panel"`
		Terminals []listedTerminal `json:"terminals"`
		NotTold   int              `json:"in_repositories_not_allowed,omitempty"`
	}{Terminals: []listedTerminal{}}
	var all []listedTerminal
	workbench := false
	if err := c.onMain(func() error {
		window := c.frontWindow()
		workbench = window.currentSettings().AgentWorkbench
		result.OnPage, result.Panel = window.activeTab().isTerminals(), window.agentPanelNow()
		for _, entry := range window.terminals.shellEntries() {
			all = append(all, window.listedTerminalOf(entry, c.who))
		}
		return nil
	}); err != nil {
		return nil, err
	}
	result.Panel = c.tellPanel(result.Panel)
	for _, one := range all {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		one.settle()
		if place := one.place(); !one.Yours && (place == "" || !c.permitted(place, place)) {
			if !workbench {
				result.NotTold++
				continue
			}
			// Names, folders and branches are what that switch allows; what goes on
			// in a terminal is not among them.
			one.Title = ""
		}
		result.Terminals = append(result.Terminals, one)
	}
	return result, nil
}

func showTerminalAction(c *agentCall) (any, error) {
	var args struct{ Terminal, Note string }
	if err := c.read(&args); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(args.Terminal)
	if id == "" {
		return nil, agentFail("invalid_params", "terminal is required")
	}
	find := func(window *shell) (agentEntry, error) {
		for _, entry := range window.terminals.shellEntries() {
			if entry.key == id || entry.ref.ID == id {
				return entry, nil
			}
		}
		return agentEntry{}, agentFail("target_not_found", "there is no such terminal any more; %s has those there are", agentTerminalsTool)
	}
	var one listedTerminal
	if err := c.onMain(func() error {
		window := c.frontWindow()
		entry, err := find(window)
		if err == nil {
			one = window.listedTerminalOf(entry, c.who)
		}
		return err
	}); err != nil {
		return nil, err
	}
	one.settle()
	if place := cmp.Or(one.place(), one.Workspace); !one.Yours {
		if err := c.allow(place, place); err != nil {
			return nil, err
		}
	}
	err := c.whenFree(nil, agentPage{name: "Terminal", note: args.Note, section: -1, terminal: true}, func() error {
		window := c.frontWindow()
		entry, err := find(window)
		if err != nil {
			return err
		}
		if a := window.activeApp(); a == nil || window.covered(a, false) {
			return errAgentCovered()
		}
		for _, page := range window.pagesInFront() {
			page.closeAgentHistory()
		}
		if entry.key != window.terminalInUse() {
			from := window.placeNow()
			window.goToTerminal(entry.key)
			window.noteAgentPage(c, from, agentPage{name: "Terminal", note: args.Note})
		}
		one.OnScreen, one.InUse = true, true
		return nil
	})
	if err != nil {
		return nil, err
	}
	return one, nil
}

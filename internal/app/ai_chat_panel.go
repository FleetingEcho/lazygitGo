package app

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
)

// The chat beside the terminals. The folder panel there shows one repository after
// another, so a chat is about the one in it, reads it although it has no tab, and
// turns the panel to another when the user asks.

const aiPanelTool = "switch_folder_panel"

func aiPanelPages() []string {
	pages := make([]string, 0, len(cardSections))
	for _, section := range cardSections {
		pages = append(pages, workspaceSectionIDs[section])
	}
	return pages
}

func aiPanelAction() agentAction {
	return agentAction{
		name: aiPanelTool, limit: agentShowLimit, run: switchFolderPanelAction,
		help: "Have the panel beside the terminals show any repository, on any page, or follow the terminals again. It opens the panel, and the terminals go on. Use it whenever the user is on the Terminals page and asks to open, show or switch to a repository or page, unless they want a tab. From elsewhere, where they ask for the panel, it goes to that page. Also for a repository that was never opened, by its path or by its name if it is beside others; it is then among the recent ones.",
		input: agentInput(nil, map[string]any{
			"repository":       agentText("Its name or full path. The one in the panel if left out."),
			"page":             map[string]any{"type": "string", "enum": aiPanelPages(), "description": "code is the editor."},
			"follow_terminals": map[string]any{"type": "boolean", "description": "Show the folder of the terminal in use again, and change with it. Not with repository."},
		}),
	}
}

// panelWindow is the window whose folder panel shows a repository, nil for none.
// For nil it is the one that shows any.
func (s *shell) panelWindow(a *app) *shell {
	windows := s.windows
	if len(windows) == 0 {
		windows = []*shell{s}
	}
	for _, w := range windows {
		if shown := w.terminals.card.app; shown != nil && (a == nil || shown == a) && w.activeTab().isTerminals() {
			return w
		}
	}
	return nil
}

// panelTab is what the folder panel of this window shows, nil for no repository.
func (s *shell) panelTab() *tab {
	c := &s.terminals.card
	if t := s.activeTab(); t == nil || !t.isTerminals() || c.app == nil || c.app.editorOnlyWorkspace() {
		return nil
	}
	return c.tabOf(c.app)
}

// panelTabFor finds a repository that is in a folder panel without a tab. "" is
// the one that the panel shows.
func (c *agentCall) panelTabFor(path string) *tab {
	w := c.shell.panelWindow(nil)
	if w == nil {
		return nil
	}
	t := w.panelTab()
	if t == nil || path != "" && !samePath(t.path(), cmp.Or(enclosingCheckout(cleanRepoPath(path)), path)) {
		return nil
	}
	return t
}

// onScreen says the user has the repository before them, be it in the folder panel.
func (c *agentCall) onScreen(a *app) bool {
	return c.shell.shows(a) || c.shell.panelWindow(a) != nil
}

// held says a tab is still there, in a window or in the folder panel.
func (c *agentCall) held(t *tab) bool {
	return c.shell.windowOf(t) != nil || c.shell.panelWindow(t.app) != nil
}

type panelShown struct {
	Repository string `json:"repository,omitempty"`
	Branch     string `json:"branch,omitempty"`
	Page       string `json:"page,omitempty"`
	Follows    bool   `json:"follows_terminals"`
	Note       string `json:"note"`
}

func switchFolderPanelAction(c *agentCall) (any, error) {
	var args struct {
		Repository string `json:"repository"`
		Page       string `json:"page"`
		Follow     bool   `json:"follow_terminals"`
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(args.Repository)
	section := slices.Index(workspaceSectionIDs, args.Page)
	switch {
	case name == "" && args.Page == "" && !args.Follow, name != "" && args.Follow:
		return nil, agentFail("invalid_params", "give a repository, a page, or follow_terminals without a repository")
	case args.Page != "" && !slices.Contains(cardSections, section):
		return nil, agentFail("invalid_params", "page must be one of %s", strings.Join(aiPanelPages(), ", "))
	}
	place := ""
	if name != "" {
		var offered bool
		var err error
		if place, offered, err = c.anyRepository(name); err != nil {
			return nil, err
		}
		if offered {
			return aiOffered, nil
		}
	}
	window, t, err := c.turnPanelTo(place, args.Follow, true)
	if err != nil {
		return nil, err
	}
	card := &window.terminals.card
	result := panelShown{Note: "The panel beside the terminals shows it now. It stays there until the user unpins it or you turn it to another."}
	return &result, c.onMain(func() error {
		a := card.app
		if a == nil {
			return agentFail(agentReplaced, "the user left the panel")
		}
		if args.Page != "" {
			if !a.cardOffers(section) {
				return agentFail("unsupported", "the panel shows %s, which has no such page", repoName(t.path()))
			}
			card.show(section)
		}
		// The user is writing in the chat.
		card.takeFocus = false
		result.Repository, result.Branch, result.Page = t.path(), a.snapshot.Branch, workspaceSectionIDs[cardTabOf(a.workspaceTab)]
		if result.Follows = card.pinned == nil; result.Follows {
			result.Note = "The panel beside the terminals shows it now, and changes with the terminal in use."
		}
		window.invalidate()
		return nil
	})
}

// turnPanelTo has the panel show a repository, and waits until it is read. One that
// was never opened is among the recent ones from then on. goThere has the window go to
// the Terminals page for it.
func (c *agentCall) turnPanelTo(place string, follow, goThere bool) (window *shell, t *tab, err error) {
	if err = c.onMain(func() (err error) {
		if window = c.frontWindow(); goThere && !window.activeTab().isTerminals() {
			if a := window.activeApp(); a != nil && a.dialogOpen(true, false) {
				return agentFail("busy", "a dialog is open in lazygitGo; nothing was shown")
			}
			entry, called := window.callerTerminal(c.who)
			window.showTerminals()
			if called {
				window.terminals.showAgent(entry.key)
			}
		}
		card := &window.terminals.card
		theirs := card.pinned
		if theirs == window.agents.pinned {
			theirs = nil
		}
		if t, err = window.turnPanel(place, follow); err != nil || c.who.own || theirs != nil && card.pinned == theirs {
			return err
		}
		// What the terminal in use leads to anyway is not pinned: the panel goes on
		// changing with the terminals.
		pinned := card.pinned
		if card.pinned = nil; pinned != nil && card.repository(false) != pinned {
			card.pinned = pinned
		}
		window.agents.pinned = card.pinned
		return nil
	}); err != nil {
		return nil, nil, err
	}
	card := &window.terminals.card
	return window, t, c.until(func() (bool, error) {
		if !window.activeTab().isTerminals() || !card.open {
			return false, agentFail(agentReplaced, "the user left the panel")
		}
		switch t.app.state {
		case stateReady:
			if card.app != t.app {
				return false, nil
			}
			if place != "" {
				window.noteNewRecent(t.app)
			}
			return true, nil
		case stateLoading:
			return false, nil
		}
		return false, agentFail("repo_not_found", "%s", shorten(redactDiagnostics(cmp.Or(t.app.errMessage, "it could not be opened")), 400))
	})
}

// noteNewRecent puts a repository that is read for the panel alone among the recent
// ones, where it was never there. Every page has the list, and stores all of it.
func (s *shell) noteNewRecent(a *app) {
	if !a.cardOnly || a.editorOnlyWorkspace() {
		return
	}
	dir, path := a.dataDir(), a.snapshot.Root
	missing := func(list []recentRepository) bool {
		return !slices.ContainsFunc(list, func(r recentRepository) bool {
			return !r.EditorOnly && cleanRecentPath(r.Path) == cleanRecentPath(path)
		})
	}
	stored := loadRecentRepositories(dir)
	if dir == "" || !missing(stored) {
		return
	}
	add := func(list []recentRepository) []recentRepository {
		list = rememberRecent(list, path, timeNow(), normalizeRecentLimit(s.currentSettings().RecentLimit))
		for i := range list {
			if one := &list[i]; !one.EditorOnly && cleanRecentPath(one.Path) == cleanRecentPath(path) {
				if one.Branch, one.Worktree = a.snapshot.Branch, a.openedLinkedWorktree(); one.Worktree {
					one.RepositoryPath, one.WorktreeName = a.openedMainWorktreePath(), repoName(path)
				}
			}
		}
		return list
	}
	stored = add(stored)
	_ = saveRecentRepositories(dir, stored)
	for _, t := range append(slices.Clone(s.allTabs()), s.terminals.card.folders...) {
		if t.app == nil {
			continue
		}
		if !t.app.historyLoaded {
			// It is still to read its list, and may store it before: it gets all.
			t.app.recentRepositories = mergeRecentHistory(t.app.recentRepositories, stored, nil)
			t.app.historyRevision++
		} else if missing(t.app.recentRepositories) {
			t.app.recentRepositories = add(t.app.recentRepositories)
			t.app.historyRevision++
		}
	}
}

// besideTerminals turns the panel to the repository that a page is of, where the
// user is on the Terminals page and the panel has such a page.
func (c *agentCall) besideTerminals(target agentTarget, page agentPage) (agentTarget, error) {
	if !c.who.own || page.tab || !cardSection(page.section) {
		return target, nil
	}
	turn := false
	if err := c.onMain(func() error {
		window := c.frontWindow()
		_, remote := canonicalRemoteReference(target.path)
		turn = window.activeTab().isTerminals() && (target.tab != nil || !remote) &&
			(target.tab == nil || window.panelWindow(target.tab.app) == nil)
		return nil
	}); err != nil || !turn {
		return target, err
	}
	_, t, err := c.turnPanelTo(target.path, false, false)
	if err != nil {
		return target, err
	}
	target.tab = t
	return target, nil
}

// turnPanel opens the folder panel on a repository, "" for the one it has, or has
// it follow the terminals. It may still have to be read.
func (s *shell) turnPanel(place string, follow bool) (*tab, error) {
	if t := s.activeTab(); t == nil || !t.isTerminals() {
		return nil, agentFail("unsupported", "the user is not on the Terminals page, which has the panel; use %s", aiOpenTool)
	}
	c := &s.terminals.card
	if follow {
		c.pinned = nil
	}
	if place != "" {
		t := s.tabForPath(place, nil)
		if t == nil {
			if _, remote := canonicalRemoteReference(place); remote {
				return nil, agentFail("unsupported", "the panel reads only repositories of this computer by itself; open this one with %s first", aiOpenTool)
			}
			t = c.folderTab(place, true)
		}
		if t == nil {
			return nil, agentFail("repo_not_found", "there is no repository at %q any more", shorten(place, 200))
		}
		c.pinned = t
	}
	c.setOpen(true)
	c.takeFocus = false
	t := c.repository(true)
	if t == nil {
		return nil, agentFail("target_not_found", "the terminal in use is in no folder that the panel can show; name a repository")
	}
	return t, nil
}

// aiTerminalsSeen is what the model is told of the Terminals page: what its panel
// shows, or that it shows nothing. None of it is from the terminals themselves.
func (s *shell) aiTerminalsSeen() string {
	content, _ := json.Marshal(struct {
		Page  string `json:"page"`
		Panel string `json:"folder_panel"`
	}{"terminals", map[bool]string{true: "open", false: "closed"}[s.terminals.card.open]})
	return string(content)
}

package app

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
)

// The repositories a chat knows of: those that are open, those of Home's list
// and those of the Workbench. It opens one of them at once, as that changes
// nothing in it. Any other address is a button.

const (
	aiFindTool = "find_repositories"
	aiOpenTool = "open_repository_tab"
	// aiFoundMost is how many repositories a model gets at a time.
	aiFoundMost = 60
)

// aiRepositoryTools are about the repositories themselves, so a chat about one
// has them as well.
func aiRepositoryTools() []agentAction {
	return []agentAction{
		{
			name: aiFindTool, reads: true, limit: agentReadLimit, run: findRepositoriesAction,
			help: "The repositories lazygitGo knows: open in tabs, recently opened, or in the Workbench, with the count of each. The last opened first.",
			input: agentInput(nil, map[string]any{
				"words":     agentText("Part of the name or path. All if left out."),
				"open_only": map[string]any{"type": "boolean", "description": "Those open in tabs only."},
			}),
		},
		{
			name: aiOpenTool, limit: agentShowLimit, run: openRepositoryTabAction,
			help: "Open a repository in a tab of its own, or go to its tab if it is open. Use it whenever the user asks to open or switch to a repository. It opens at once if lazygitGo knows it or the user named it, also one that was never opened; otherwise the user gets a button.",
			input: agentInput([]string{"repository"}, map[string]any{
				"repository": agentText("Its name, such as my-app, its full path, or an address as ssh://user@host/path."),
			}),
		},
		aiPanelAction(),
		aiScanAction(),
	}
}

type aiKnownRepository struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Where  string `json:"where,omitempty"`
	Branch string `json:"branch,omitempty"`
	Open   bool   `json:"open,omitempty"`
	Shown  bool   `json:"on_screen,omitempty"`
	// Panel says that it is in the panel beside the terminals, where it can be
	// read without a tab.
	Panel  bool   `json:"in_folder_panel,omitempty"`
	Opened string `json:"last_opened,omitempty"`
	// Worktree says that it is a linked worktree of another.
	Worktree  bool `json:"worktree,omitempty"`
	Workbench bool `json:"in_workbench,omitempty"`

	recent bool
	last   int64
}

type aiKnownRepositories struct {
	Open      int `json:"open_count"`
	Recent    int `json:"recent_count"`
	Workbench int `json:"workbench_count,omitempty"`
	// Matching is how many there are of what was asked for.
	Matching     int                 `json:"matching"`
	Repositories []aiKnownRepository `json:"repositories"`
	Note         string              `json:"note,omitempty"`
}

// knownRepositories are all that the app knows of, each once: the open ones
// first, then the last opened.
func (c *agentCall) knownRepositories() ([]aiKnownRepository, error) {
	var all []aiKnownRepository
	at := map[string]int{}
	entry := func(path string) *aiKnownRepository {
		key := cleanRecentPath(path)
		i, ok := at[key]
		if !ok {
			i = len(all)
			at[key] = i
			all = append(all, aiKnownRepository{Path: path, Name: repoName(path)})
			if where := placeKind(path); where != "local" {
				all[i].Where = where
			}
		}
		return &all[i]
	}
	searched := false
	err := c.onMain(func() error {
		searched = c.shell.currentSettings().AgentWorkbench
		var recents []recentRepository
		for _, t := range c.shell.allTabs() {
			if t.app == nil {
				continue
			}
			if len(recents) == 0 {
				recents = t.app.recentRepositories
			}
			if !t.repository() || t.isTerminals() || t.app.editorOnlyWorkspace() {
				continue
			}
			one := entry(t.path())
			one.Open, one.Shown = true, one.Shown || c.shell.shows(t.app)
			one.Branch = t.app.snapshot.Branch
		}
		if w := c.shell.panelWindow(nil); w != nil {
			if t := w.panelTab(); t != nil {
				one := entry(t.path())
				one.Panel, one.Shown, one.Branch = true, true, t.app.snapshot.Branch
			}
		}
		for _, r := range recents {
			if r.EditorOnly {
				continue
			}
			one := entry(r.Path)
			one.Name, one.Worktree, one.Branch = r.displayName(), r.Worktree, cmp.Or(one.Branch, r.Branch)
			if one.recent, one.last = true, r.LastOpened; r.LastOpened > 0 {
				one.Opened = time.Unix(r.LastOpened, 0).Format("2006-01-02 15:04")
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if searched {
		// None in the Workbench is no failure here.
		repos, _ := c.workbenchRepos()
		for _, repo := range workbench.Unique(repos) {
			if repo.Path == "" {
				continue
			}
			one := entry(repo.Path)
			if one.Workbench = true; !one.recent {
				one.Name = cmp.Or(repo.Nick, repo.Name, one.Name)
			}
		}
	}
	slices.SortStableFunc(all, func(a, b aiKnownRepository) int {
		if a.Open != b.Open {
			if a.Open {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.last, a.last)
	})
	return all, nil
}

// squashed is a name without what people write differently: case, spaces and
// marks between words.
func squashed(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '-' || r == '_' || r == '.' {
			return -1
		}
		return unicode.ToLower(r)
	}, name)
}

// named says whether one of its names is this one.
func (r aiKnownRepository) named(name string) bool {
	name = squashed(name)
	return name != "" && (squashed(r.Name) == name || squashed(repoName(r.Path)) == name)
}

// has says whether all the words are in its name or path.
func (r aiKnownRepository) has(words string) bool {
	text := strings.ToLower(r.Name + "\n" + r.Path)
	if short := squashed(words); short != "" && strings.Contains(squashed(r.Name), short) {
		return true
	}
	for _, word := range strings.Fields(strings.ToLower(words)) {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

func findRepositoriesAction(c *agentCall) (any, error) {
	var args struct {
		Words    string `json:"words"`
		OpenOnly bool   `json:"open_only"`
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	all, err := c.knownRepositories()
	if err != nil {
		return nil, err
	}
	result := aiKnownRepositories{Repositories: []aiKnownRepository{}}
	for _, one := range all {
		if one.Open {
			result.Open++
		}
		if one.recent {
			result.Recent++
		}
		if one.Workbench {
			result.Workbench++
		}
		if args.OpenOnly && !one.Open || !one.has(args.Words) {
			continue
		}
		if result.Matching++; len(result.Repositories) < aiFoundMost {
			result.Repositories = append(result.Repositories, one)
		}
	}
	if result.Matching > len(result.Repositories) {
		result.Note = "Only the first are listed; narrow it with words."
	}
	return result, nil
}

// knownRepository is the one that a name or path means, "" where it is none
// that the app knows.
func (c *agentCall) knownRepository(name string) (string, error) {
	all, err := c.knownRepositories()
	if err != nil {
		return "", err
	}
	path := cleanRecentPath(namedPath(name))
	for _, one := range all {
		if cleanRecentPath(one.Path) == path {
			return one.Path, nil
		}
	}
	if aiIsAddress(name) {
		return "", nil
	}
	for _, match := range []func(aiKnownRepository) bool{
		func(one aiKnownRepository) bool { return one.named(name) },
		func(one aiKnownRepository) bool { return one.has(name) },
	} {
		var paths []string
		for _, one := range all {
			if match(one) {
				paths = append(paths, one.Path)
			}
		}
		switch {
		case len(paths) == 1:
			return paths[0], nil
		case len(paths) > 1:
			return "", agentFail("ambiguous", "%d repositories match %q; ask the user which one, and give its path: %s", len(paths), shorten(name, 80), strings.Join(paths[:min(len(paths), 10)], ", "))
		}
	}
	return "", agentFail("repo_not_found", "lazygitGo knows no repository named %q. Look with %s, or ask the user for its full path", shorten(name, 80), aiFindTool)
}

// anyRepository is a repository by its name or path, also one that the app has
// never seen. offered has the user press a button for that one first, unless they
// named it themselves: a text that the model read may have as well.
func (c *agentCall) anyRepository(name string) (place string, offered bool, err error) {
	place, err = c.knownRepository(name)
	if err != nil && asAgentError(err).Code == "repo_not_found" {
		near, failure := c.nearbyRepositories(name)
		switch {
		case failure != nil:
			return "", false, failure
		case len(near) == 0:
			return "", false, err
		case len(near) > 1:
			return "", false, agentFail("ambiguous", "%d folders are named so; ask the user which one, and give its path: %s", len(near), strings.Join(near[:min(len(near), 10)], ", "))
		}
		place = near[0]
	} else if err != nil {
		return "", false, err
	} else if place != "" {
		exact := aiIsAddress(name) || squashed(repoName(place)) == squashed(name)
		if !exact {
			// One of just this name that was never opened is meant before a
			// known one that only has it in its path.
			near, failure := c.nearbyRepositories(name)
			if failure != nil {
				return "", false, failure
			}
			if len(near) == 1 {
				return near[0], !c.pressed && !c.userNamed(name, near[0]), nil
			}
		}
		return place, false, nil
	} else {
		if place, err = c.repositoryAddress(openArguments{Address: name}); err != nil {
			return "", false, err
		}
		if _, remote := canonicalRemoteReference(place); !remote {
			if place = enclosingCheckout(cleanRepoPath(place)); place == "" {
				return "", false, agentFail("repo_not_found", "there is no repository at %q", shorten(name, 200))
			}
		}
	}
	return place, !c.pressed && !c.userNamed(name, place), nil
}

// nearbyRepositories are those of a name in the folders that hold the
// repositories the app knows.
func (c *agentCall) nearbyRepositories(name string) ([]string, error) {
	all, err := c.knownRepositories()
	want := squashed(name)
	if err != nil || want == "" {
		return nil, err
	}
	var found []string
	looked := map[string]bool{}
	for _, one := range all {
		parent := filepath.Dir(one.Path)
		if one.Where != "" || !filepath.IsAbs(one.Path) || looked[parent] || len(looked) == aiFoundMost {
			continue
		}
		looked[parent] = true
		entries, _, _ := readDirUpTo(parent, ignoredFolderEntryLimit)
		for _, entry := range entries {
			if root := filepath.Join(parent, entry.Name()); squashed(entry.Name()) == want && enclosingCheckout(root) == root {
				found = append(found, root)
			}
		}
	}
	return found, c.ctx.Err()
}

// userNamed says the user wrote of this repository in the chat.
func (c *agentCall) userNamed(name, place string) bool {
	named := false
	_ = c.onMain(func() error {
		for _, chat := range c.shell.ai.chats {
			if "chat-"+chat.ID != c.who.Session {
				continue
			}
			short := squashed(repoName(place))
			for _, entry := range chat.Entries {
				if entry.Assistant || entry.Text == "" {
					continue
				}
				named = named || strings.Contains(entry.Text, name) || len([]rune(short)) >= 3 && strings.Contains(squashed(entry.Text), short)
			}
		}
		return nil
	})
	return named
}

// aiIsAddress tells a place from a name.
func aiIsAddress(text string) bool {
	return strings.Contains(text, "://") || filepath.IsAbs(namedPath(text))
}

func openRepositoryTabAction(c *agentCall) (any, error) {
	var args struct {
		Repository string `json:"repository"`
	}
	if err := c.read(&args); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(args.Repository)
	if name == "" {
		return nil, agentFail("invalid_params", "repository is required")
	}
	place, offered, err := c.anyRepository(name)
	if err != nil {
		return nil, err
	}
	if offered {
		return aiOffered, nil
	}
	// The chat may have begun in a window that is closed by now.
	if err := c.onMain(func() error { c.shell = cmp.Or(c.shell.front.Load(), c.shell); return nil }); err != nil {
		return nil, err
	}
	a, root, err := c.show(place, agentPage{name: "Repository", section: -1, tab: true, open: func(*app) error { return nil }})
	if err != nil {
		return nil, err
	}
	result := struct {
		Opened string `json:"opened"`
		Branch string `json:"branch,omitempty"`
		Note   string `json:"note"`
	}{Opened: root, Note: "Its tab is on screen now."}
	err = c.onMain(func() error {
		result.Branch = a.snapshot.Branch
		if t := c.shell.tabForPath(root, nil); t != nil {
			if in := c.shell.windowOf(t); in != nil && in != c.shell {
				in.comeForward()
			}
		}
		return nil
	})
	return result, err
}

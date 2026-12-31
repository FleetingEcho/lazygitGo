package app

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// savedTab is one page the app remembers across a restart: a repository's, or
// the Terminals page, which has no path.
type savedTab struct {
	Path      string `json:"path"`
	Terminals bool   `json:"terminals,omitempty"`
	Pinned    bool   `json:"pinned,omitempty"`
	// Active says that it is on show in its window, and Front that this window
	// is the one used last. Window tells the windows apart, by windowSlot.
	Active bool `json:"active,omitempty"`
	Window int  `json:"window,omitempty"`
	Front  bool `json:"front,omitempty"`
}

// openTabsFileLimit bounds what loading reads: a hundred paths are far smaller.
const openTabsFileLimit = 1 << 20

// openTabsPath is the file the open pages are remembered in. It lives beside the
// settings rather than in them: every page saves its own copy of the settings,
// and a stale copy must not undo the list.
func (s *shell) openTabsPath() string {
	if s.pathUserData == "" {
		return ""
	}
	return filepath.Join(s.pathUserData, "open-tabs.json")
}

// currentSavedTabs lists the repository pages and the Terminals page as they are
// now. The picker and the Overview are not saved: they hold no repository to
// open again.
func (s *shell) currentSavedTabs() []savedTab {
	var saved []savedTab
	for _, w := range s.windows {
		saved = append(saved, w.savedTabs()...)
	}
	return saved
}

func (s *shell) savedTabs() []savedTab {
	var saved []savedTab
	for _, t := range s.tabs {
		entry := savedTab{Pinned: t.pinned, Active: t == s.activeTab(), Window: s.windowSlot}
		entry.Front = entry.Active && s.isFront() && len(s.windows) > 1
		if t.isTerminals() {
			entry.Terminals = true
			saved = append(saved, entry)
			continue
		}
		if t == nil || !t.repository() {
			continue
		}
		path := strings.TrimSpace(t.path())
		if path == "" {
			// A page whose open has not named its root yet is still the folder
			// it was asked to open.
			path = strings.TrimSpace(t.app.path)
		}
		if path == "" {
			continue
		}
		entry.Path = path
		saved = append(saved, entry)
	}
	return saved
}

// persistTabs keeps the open-tabs file current while the setting is on, and
// removes it once the setting is off, so turning it on later never opens
// repositories from an old session. It writes only when the tabs changed.
func (s *shell) persistTabs() {
	path := s.openTabsPath()
	if path == "" || s.quitReady {
		// As the app quits its windows close one by one, and all come back.
		return
	}
	if slices.ContainsFunc(s.windows, func(w *shell) bool { return len(w.tabs) == 0 }) {
		// A window drawn before it has its tabs: the file is still to be read.
		return
	}
	if !s.settings.RestoreWorkspace {
		if s.tabsSaved != "off" {
			s.tabsSaved = "off"
			_ = os.Remove(path)
		}
		return
	}
	saved := s.currentSavedTabs()
	data, err := json.Marshal(saved)
	if err != nil {
		return
	}
	if signature := string(data); signature == s.tabsSaved {
		return
	} else {
		s.tabsSaved = signature
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	temporary := path + ".tmp"
	if os.WriteFile(temporary, data, 0o600) == nil {
		_ = os.Rename(temporary, path)
	}
}

// loadSavedTabs reads the remembered pages. A missing or damaged file gives
// none, and a local folder that is gone is left out, as are repositories past limit.
func loadSavedTabs(path string, limit int) []savedTab {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, openTabsFileLimit+1))
	if err != nil || len(data) > openTabsFileLimit {
		return nil
	}
	var saved []savedTab
	if json.Unmarshal(data, &saved) != nil {
		return nil
	}
	var kept []savedTab
	seen := map[string]bool{}
	repositories := 0
	for _, tab := range saved {
		tab.Window = max(tab.Window, 0)
		if tab.Terminals {
			if !seen[""] {
				seen[""] = true
				tab.Path = ""
				kept = append(kept, tab)
			}
			continue
		}
		tab.Path = strings.TrimSpace(tab.Path)
		if tab.Path == "" || seen[tab.Path] || repositories >= limit {
			continue
		}
		if _, remote := canonicalRemoteReference(tab.Path); !remote {
			if info, err := os.Stat(tab.Path); err != nil || !info.IsDir() {
				continue
			}
		}
		seen[tab.Path] = true
		repositories++
		kept = append(kept, tab)
	}
	// A window's tabs are together, and the first window's come first.
	slices.SortStableFunc(kept, func(a, b savedTab) int { return a.Window - b.Window })
	return kept
}

// restoreTabs opens the remembered pages in place of the picker, and reports
// whether it did. It does nothing while the setting is off.
func (s *shell) restoreTabs() bool {
	path := s.openTabsPath()
	if !s.settings.RestoreWorkspace || path == "" {
		return false
	}
	saved := loadSavedTabs(path, normalizeRepositoryLimit(s.settings.RepositoryLimit))
	if len(saved) == 0 {
		return false
	}
	// The first window is this one, and each of the others opens anew.
	front, restored := s, map[int]*shell{saved[0].Window: s}
	for len(saved) > 0 {
		slot := saved[0].Window
		var group, rest []savedTab
		for _, entry := range saved {
			if entry.Window == slot {
				group = append(group, entry)
			} else {
				rest = append(rest, entry)
			}
		}
		saved = rest
		w := restored[slot]
		if w == nil {
			w = s.openBeside(s, slot)
			w.awaited = true
			restored[slot] = w
		}
		w.fill(group)
		if slices.ContainsFunc(group, func(entry savedTab) bool { return entry.Front }) {
			front = w
		}
	}
	s.front.Store(front)
	return true
}

// fill gives a new window the pages it had.
func (s *shell) fill(saved []savedTab) {
	active := 0
	tabs := make([]*tab, 0, len(saved))
	for index, entry := range saved {
		t := s.newTab(entry.Path)
		t.pinned = entry.Pinned
		if entry.Terminals {
			t.app.terminals = &s.terminals
		}
		t.app.fetchWhenShown = !entry.Active
		tabs = append(tabs, t)
		if entry.Active {
			active = index
		}
	}
	s.tabs, s.active = tabs, active
	for _, t := range tabs {
		s.pushSettings(t.app)
	}
	for _, t := range tabs {
		if t.isTerminals() {
			s.keepTerminals()
		} else {
			t.app.beginOpenWithPolicy(openAllowPlainEditor)
		}
	}
	if s.activeTab().isTerminals() {
		s.terminals.selected = s.terminals.shownKey()
		s.showTerminals()
	}
}

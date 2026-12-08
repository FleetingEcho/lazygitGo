package app

import (
	"path/filepath"
	"sort"
	"strings"
)

// canonicalZoektRepositoryRoot identifies one local workspace when it exists
// and retains the absolute spelling when it has since been removed from disk.
// It is also the identity used to store a disabled Zoekt preference.
func canonicalZoektRepositoryRoot(root string) string {
	cleaned := cleanRepoPath(strings.TrimSpace(root))
	if cleaned == "" {
		return ""
	}
	if canonical, err := resolvedCodeSearchIndexRoot(cleaned); err == nil {
		return canonical
	}
	if absolute, err := filepath.Abs(cleaned); err == nil {
		return absolute
	}
	return filepath.Clean(cleaned)
}

func normalizeZoektDisabledRepositories(repositories []string) []string {
	seen := make(map[string]bool, len(repositories))
	out := make([]string, 0, len(repositories))
	for _, repository := range repositories {
		root := canonicalZoektRepositoryRoot(repository)
		if root == "" || seen[root] {
			continue
		}
		seen[root] = true
		out = append(out, root)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}

func (a *app) currentZoektRepositoryRoot() string {
	if a.location.IsRemote() || a.snapshot.Root == "" {
		return ""
	}
	return canonicalZoektRepositoryRoot(a.snapshot.Root)
}

// zoektCodeSearchEnabled is the per-repository default-on switch. A missing
// entry enables indexing; a disabled root never builds or consults Zoekt and
// therefore falls through to the complete ripgrep/native search backends.
func (a *app) zoektCodeSearchEnabled() bool {
	root := a.currentZoektRepositoryRoot()
	if root == "" {
		return false
	}
	for _, disabled := range a.settings.ZoektDisabledRepositories {
		if canonicalZoektRepositoryRoot(disabled) == root {
			return false
		}
	}
	return true
}

func (a *app) resetZoektBuildersFor(root string) {
	if a.onZoektPreferenceChanged != nil {
		a.onZoektPreferenceChanged(root)
		return
	}
	a.resetCodeSearchIndex()
}

// confirmDisableZoekt asks before changing anything. Cancelling therefore
// leaves both the checkbox and this repository's index exactly as they were.
func (a *app) confirmDisableZoekt() {
	// uiport: stub. Original: git show a64f6cf:internal/app/code_search_preferences.go
}

func (a *app) disableZoekt() {
	// uiport: stub. Original: git show a64f6cf:internal/app/code_search_preferences.go
}

func (a *app) enableZoekt() {
	// uiport: stub. Original: git show a64f6cf:internal/app/code_search_preferences.go
}

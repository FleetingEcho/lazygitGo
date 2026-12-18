package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Besides the search index and the editor recovery of cache_cleanup.go, three
// more kinds of files are kept per repository, and are removed with it:
//   - the Overview's saved whole-history reads, cache/overview/<32 hex>/;
//   - the workspace state (saved filters, resume position),
//     data/workspaces/<64 hex>/;
//   - the palette history entries, and the settings entries keyed by the
//     repository (pinned branches, web addresses of remotes, hosting account
//     choices, saved request searches, Zoekt and jj choices).
const overviewCacheDirName = "overview"

// repositoryPathVariants are the spellings of path a stored key may use: as
// given, cleaned, absolute and with symlinks resolved. A repository deleted from
// disk can no longer be resolved, so the others are kept too.
func repositoryPathVariants(path string) []string {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	var variants []string
	add := func(value string) {
		if value != "" && !slices.Contains(variants, value) {
			variants = append(variants, value)
		}
	}
	add(path)
	add(cleanRecentPath(path))
	if _, remote := canonicalRemoteReference(path); remote {
		return variants
	}
	if absolute, err := filepath.Abs(path); err == nil {
		add(absolute)
		if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
			add(resolved)
		}
	}
	return variants
}

// overviewCacheKeysFor are the folder names the Overview used for path.
func overviewCacheKeysFor(path string) []string {
	var keys []string
	for _, variant := range repositoryPathVariants(path) {
		if key := repository.PersistentCacheKey(variant); !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// workspaceDataKeysFor are the folder names of the workspace state for path,
// for a Git and for a jj workspace.
func workspaceDataKeysFor(path string) []string {
	var keys []string
	for _, variant := range repositoryPathVariants(path) {
		for _, jj := range []bool{false, true} {
			key := sha256.Sum256([]byte(fmt.Sprintf("%t\x00%s", jj, variant)))
			if name := hex.EncodeToString(key[:]); !slices.Contains(keys, name) {
				keys = append(keys, name)
			}
		}
	}
	return keys
}

func (o repositoryCacheOwnership) keepKeys(keys func(string) []string) map[string]bool {
	keep := make(map[string]bool)
	for _, repo := range o.history() {
		for _, key := range keys(repo.Path) {
			keep[key] = true
		}
	}
	for _, root := range o.roots {
		for _, key := range keys(root) {
			keep[key] = true
		}
	}
	return keep
}

// cleanupForgottenRepositoryFolders removes the Overview results and the
// workspace state of the removed repositories that nothing owns any more.
func cleanupForgottenRepositoryFolders(o repositoryCacheOwnership, removed []string) {
	type kind struct {
		root string
		keys func(string) []string
	}
	kinds := []kind{
		{filepath.Join(o.cacheDir, overviewCacheDirName), overviewCacheKeysFor},
		{filepath.Join(o.dataDir, workspaceDataDirName), workspaceDataKeysFor},
	}
	if o.cacheDir == "" {
		kinds[0].root = ""
	}
	if o.dataDir == "" {
		kinds[1].root = ""
	}
	for _, k := range kinds {
		if k.root == "" {
			continue
		}
		keep := o.keepKeys(k.keys)
		for _, path := range removed {
			for _, key := range k.keys(path) {
				if !keep[key] {
					_ = os.RemoveAll(filepath.Join(k.root, key))
				}
			}
		}
	}
}

const workspaceDataDirName = "workspaces"

// gcRepositoryFolders removes the folders of repositories that no card or tab
// owns, once they have sat unused for as long as an orphaned search index.
func gcRepositoryFolders(o repositoryCacheOwnership, now time.Time) {
	type kind struct {
		root   string
		length int
		keys   func(string) []string
	}
	var kinds []kind
	if o.cacheDir != "" {
		kinds = append(kinds, kind{filepath.Join(o.cacheDir, overviewCacheDirName), 16, overviewCacheKeysFor})
	}
	if o.dataDir != "" {
		kinds = append(kinds, kind{filepath.Join(o.dataDir, workspaceDataDirName), 32, workspaceDataKeysFor})
	}
	for _, k := range kinds {
		entries, err := os.ReadDir(k.root)
		if err != nil {
			continue
		}
		keep := o.keepKeys(k.keys)
		for _, entry := range entries {
			if !entry.IsDir() || !cacheHashHex(entry.Name(), k.length) || keep[entry.Name()] {
				continue
			}
			if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) >= codeSearchOrphanAge {
				_ = os.RemoveAll(filepath.Join(k.root, entry.Name()))
			}
		}
	}
}

// pruneRepositorySettings removes the settings entries kept for the
// repositories at paths. Pinned commands and the like are not tied to one.
func pruneRepositorySettings(s *appSettings, paths []string) {
	targets := make(map[string]bool)
	for _, path := range paths {
		for _, variant := range repositoryPathVariants(path) {
			targets[variant] = true
		}
	}
	matches := func(key string) bool {
		return targets[key] || targets[cleanRecentPath(key)] || targets[canonicalZoektRepositoryRoot(key)]
	}
	for key := range s.PinnedBranches {
		if matches(key) {
			delete(s.PinnedBranches, key)
		}
	}
	for key := range s.RemoteWebURLs {
		if matches(key) {
			delete(s.RemoteWebURLs, key)
		}
	}
	for key := range s.HostingBindings {
		if matches(key) {
			delete(s.HostingBindings, key)
		}
	}
	for key := range s.RequestSearches {
		if matches(key) {
			delete(s.RequestSearches, key)
		}
	}
	drop := func(list []string) []string {
		if !slices.ContainsFunc(list, matches) {
			return list
		}
		return slices.DeleteFunc(slices.Clone(list), matches)
	}
	s.ZoektDisabledRepositories = drop(s.ZoektDisabledRepositories)
	s.ZoektStoppedRepositories = drop(s.ZoektStoppedRepositories)
	s.JJGitRepositories = drop(s.JJGitRepositories)
}

// forgetRepositoryRecords is the part of forgetting a repository that changes
// settings and the palette history, which every tab shares.
func (s *shell) forgetRepositoryRecords(paths []string) {
	if len(paths) == 0 {
		return
	}
	pruneRepositorySettings(&s.settings, paths)
	for _, tab := range s.tabs {
		if tab != nil && tab.app != nil {
			pruneRepositorySettings(&tab.app.settings, paths)
		}
	}
	if a := s.activeApp(); a != nil {
		repository.SetJJGitRepositories(a.settings.JJGitRepositories)
		s.forgetPaletteHistory(a, paths)
		if a.dataDir() != "" {
			a.saveSettings()
		}
	}
}

// forgetPaletteHistory drops the history entries made in the removed
// repositories.
func (s *shell) forgetPaletteHistory(a *app, paths []string) {
	s.loadPaletteHistory(a)
	h := &s.palette.history
	if h.loadFailed {
		return
	}
	targets := make(map[string]bool)
	for _, path := range paths {
		for _, variant := range repositoryPathVariants(path) {
			targets[variant] = true
		}
	}
	kept := slices.DeleteFunc(slices.Clone(h.Entries), func(entry paletteHistoryEntry) bool {
		return entry.Workspace != "" && (targets[entry.Workspace] || targets[cleanRecentPath(entry.Workspace)])
	})
	if len(kept) == len(h.Entries) {
		return
	}
	before := h.Entries
	h.Entries = kept
	if err := h.save(); err != nil {
		h.Entries, h.err = before, safeError(err)
		return
	}
	s.syncPaletteHistoryRecents()
	s.savePaletteState()
}

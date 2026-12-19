package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pathLogs is the folder the crash log is written to, "" when unknown.
func (a *app) pathLogs() string {
	if a.window == nil {
		return ""
	}
	dir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		return ""
	}
	return dir
}

// Everything the application keeps on disk is listed on the Settings cache
// page, with where it is, how big it is, and whether it can be cleared. A
// store that is missing here is a store the user cannot see, so a new one
// belongs in cacheEntries.

type cacheEntryLocation int

const (
	// locationCache is the application's cache folder: reproducible data.
	locationCache cacheEntryLocation = iota
	// locationData is the user-data folder: it holds work and choices.
	locationData
	// locationRepositories is inside each repository's own .git folder.
	locationRepositories
	// locationLogs is the log folder.
	locationLogs
)

// cacheEntryClear says how a row is emptied from the page.
type cacheEntryClear int

const (
	// clearNever is data the page never deletes.
	clearNever cacheEntryClear = iota
	// clearIndexes, clearAvatars and clearFolder are what Clear cache removes.
	clearIndexes
	clearAvatars
	clearFolder
)

type cacheEntry struct {
	id          string
	label       string
	description string
	location    cacheEntryLocation
	// folder is the directory (or, for a group of files, "") under the
	// location's root; journals are the repository-relative folder.
	folder string
	clear  cacheEntryClear
}

const (
	authorsCacheDirName = "authors"
	toolsDirName        = "tools"
	journalRelativePath = "lazygitgo/journal"
)

// cacheEntries is every store, in the order the page shows it.
var cacheEntries = []cacheEntry{
	{id: "zoekt", label: "Zoekt search indexes", location: locationCache, folder: codeSearchCacheDirName, clear: clearIndexes,
		description: "Indexes built and queried by Zoekt. They speed up full-text Code Search across local repository files without rescanning every file for every query."},
	{id: "avatars", label: "Cached avatars", location: locationCache, folder: avatarCacheDirName, clear: clearAvatars,
		description: "Commit-author images shown next to commits. Caching avoids repeated downloads from Git hosting services."},
	{id: "authors", label: "Author lists", location: locationCache, folder: authorsCacheDirName, clear: clearFolder,
		description: "Who has committed to each repository, kept so that opening a very large history does not read all of it again."},
	{id: "overview", label: "Overview statistics", location: locationCache, folder: overviewCacheDirName, clear: clearFolder,
		description: "Whole-history figures for the Overview page, such as languages and contributor totals. They are read from Git again when missing."},
	{id: "recovery", label: "Unsaved editor recovery", location: locationData, folder: editorRecoveryDirName, clear: clearNever,
		description: "Copies of editor documents that were not saved, so that a crash or a closed window does not lose them. Never cleared here: it is your work."},
	{id: "tools", label: "Installed tools", location: locationData, folder: toolsDirName, clear: clearNever,
		description: "Language servers and helper programs the application downloaded. Remove one from Settings, where it can be installed again."},
	{id: "workspaces", label: "Repository view state", location: locationData, folder: workspaceDataDirName, clear: clearNever,
		description: "The filters and the position each repository was left at. Removed with the repository when it leaves the recent list."},
	{id: "settings", label: "Settings and history", location: locationData, clear: clearNever,
		description: "Settings, the recent repositories, the Command Palette history, window state and the updater's notes."},
	{id: "journals", label: "Git safety journals", location: locationRepositories, folder: journalRelativePath, clear: clearNever,
		description: "The safety copies taken before an operation that can lose work, kept inside each repository's .git folder so that Undo can restore them. Never cleared here."},
	{id: "logs", label: "Logs", location: locationLogs, clear: clearNever,
		description: "The crash log, written only when the application fails."},
}

// cacheEntryByID finds a row's definition.
func cacheEntryByID(id string) (cacheEntry, bool) {
	for _, entry := range cacheEntries {
		if entry.id == id {
			return entry, true
		}
	}
	return cacheEntry{}, false
}

// cacheRoots are the folders the rows are under.
type cacheRoots struct {
	cache, data, logs string
	// repositories are the local checkouts the journals are kept in.
	repositories []string
}

// path is where a row lives, for showing and opening. A row spread over every
// repository has no single place, so it names the pattern instead.
func (r cacheRoots) path(entry cacheEntry) string {
	switch entry.location {
	case locationCache:
		return joinIfSet(r.cache, entry.folder)
	case locationData:
		return joinIfSet(r.data, entry.folder)
	case locationLogs:
		return r.logs
	}
	return filepath.Join("<repository>", ".git", filepath.FromSlash(entry.folder))
}

func joinIfSet(root, folder string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(root, folder)
}

// measure is the size of every row. It reads the disk, so it runs off the UI
// thread.
func (r cacheRoots) measure() map[string]int64 {
	sizes := make(map[string]int64, len(cacheEntries))
	for _, entry := range cacheEntries {
		switch {
		case entry.id == "settings":
			sizes[entry.id] = topLevelFileBytes(r.data)
		case entry.location == locationRepositories:
			for _, repository := range r.repositories {
				sizes[entry.id] += codeSearchIndexDiskBytes(filepath.Join(repository, ".git", filepath.FromSlash(entry.folder)))
			}
		default:
			if path := r.path(entry); path != "" {
				sizes[entry.id] = codeSearchIndexDiskBytes(path)
			}
		}
	}
	return sizes
}

// topLevelFileBytes adds up the files directly in a folder, not its subfolders.
func topLevelFileBytes(directory string) int64 {
	if directory == "" {
		return 0
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return 0
	}
	var total int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if info, err := entry.Info(); err == nil {
			total += info.Size()
		}
	}
	return total
}

// clearCacheFolder empties one of the plain regenerable folders and returns
// what it freed. Only a row that allows clearing can be emptied.
func clearCacheFolder(cacheDir string, entry cacheEntry) int64 {
	if cacheDir == "" || entry.clear != clearFolder || entry.location != locationCache ||
		entry.folder == "" || strings.ContainsAny(entry.folder, `/\`) {
		return 0
	}
	directory := filepath.Join(cacheDir, entry.folder)
	before := codeSearchIndexDiskBytes(directory)
	_ = os.RemoveAll(directory)
	return max(before-codeSearchIndexDiskBytes(directory), 0)
}

// localRecentRepositories are the checkouts on this computer that were opened.
func localRecentRepositories(dataDir string) []string {
	var paths []string
	for _, recent := range loadRecentRepositories(dataDir) {
		if recent.EditorOnly || recent.Path == "" || strings.Contains(recent.Path, "://") {
			continue
		}
		paths = append(paths, recent.Path)
	}
	return paths
}

// cacheInventoryRows draws the total, then every store with its place, its size
// and what can be done to it.
func (a *app) cacheInventoryRows(totalDescription string) {
	row := func(label, description string, size func() int64, extra func()) {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinHeight(36)).Children(func() {
			revealSetting(ui.Text(tr(label)).Style(s.FontWeight(s.Bold)), label)
			cacheInfoBadge(label, description)
			ui.Spacer()
			if extra != nil {
				extra()
			}
			ui.Text(live(func() string { return formatRemoteTransferBytes(size()) })).
				Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent), s.MinWidth(76)).Tooltip(tr(description))
		})
	}
	row("Total cache", totalDescription, func() int64 { return a.cacheUsage.totalBytes() }, nil)
	section := func(title string) {
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1), s.Margin(8, 0, 0, 0))
	}
	roots := func() cacheRoots { return cacheRoots{cache: a.pathCache, data: a.pathUserData, logs: a.pathLogs()} }
	draw := func(entry cacheEntry) {
		id := entry.id
		ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
			row(entry.label, entry.description, func() int64 { return a.cacheUsage.rowBytes(id) }, func() { a.cacheEntryControls(entry, roots) })
			if path := roots().path(entry); path != "" {
				ui.Text(path).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0)).
					Tooltip(path).Label(trf("%s location", tr(entry.label)))
			}
		})
	}
	section("Removed by Clear cache")
	for _, entry := range cacheEntries {
		if entry.clear != clearNever {
			draw(entry)
		}
	}
	section("Kept")
	row("Total kept", "Work, choices and safety copies. The page never deletes these.", func() int64 { return a.cacheUsage.keptBytes() }, nil)
	for _, entry := range cacheEntries {
		if entry.clear == clearNever {
			draw(entry)
		}
	}
}

// cacheEntryControls are a row's buttons: open its folder, and for a store
// that can be recreated, empty just that one.
func (a *app) cacheEntryControls(entry cacheEntry, roots func() cacheRoots) {
	path := roots().path(entry)
	if path != "" && entry.location != locationRepositories {
		iconButton("Show in folder", "Show this folder in the file manager", folderIcon, func() bool {
			_, err := os.Stat(path)
			return err != nil
		}, func() { revealCodeItemInFolder(path) }).Label(trf("Show %s in folder", tr(entry.label)))
	}
	switch entry.clear {
	case clearIndexes:
		iconButton("Manage repositories", "Choose which recent repository's search index to clear", searchIcon,
			func() bool { return a.cacheCleanupBusy }, a.openRepositoryCaches)
	case clearAvatars:
		iconButton("Clear avatars", "Clear author-image downloads shared by every repository", trashIcon,
			func() bool { return a.cacheCleanupBusy || a.confirm != nil || a.cacheUsage.avatarBytes == 0 }, a.confirmAvatarCaches)
	case clearFolder:
		iconButton("Clear "+entry.label, "Delete only this store. It is recreated when needed.", trashIcon,
			func() bool { return a.cacheCleanupBusy || a.confirm != nil || a.cacheUsage.rowBytes(entry.id) == 0 },
			func() { a.confirmClearCacheFolder(entry) })
	}
}

// confirmClearCacheFolder asks, then empties one regenerable folder.
func (a *app) confirmClearCacheFolder(entry cacheEntry) {
	if a.pathCache == "" || a.cacheCleanupBusy || a.confirm != nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Clear " + entry.label,
		message:      trf("Clear %s?", tr(entry.label)),
		detail:       trf("Approximately %s will be reclaimed. It is read again when needed.", formatRemoteTransferBytes(a.cacheUsage.rowBytes(entry.id))),
		confirmLabel: "Clear",
		run:          func() { a.clearCacheEntry(entry) },
	})
}

func (a *app) clearCacheEntry(entry cacheEntry) {
	if a.pathCache == "" || a.cacheCleanupBusy {
		return
	}
	a.cacheCleanupBusy = true
	a.cacheCleanupSerial++
	cacheDir := a.pathCache
	cacheCleanupAsync(func() {
		defer a.recoverBackground()
		freed := clearCacheFolder(cacheDir, entry)
		a.update(func() {
			a.cacheCleanupBusy = false
			a.invalidateCacheUsage()
			a.notify("success", trf("%s cleared", tr(entry.label)), trf("Freed %s.", formatRemoteTransferBytes(freed)))
		})
	})
}

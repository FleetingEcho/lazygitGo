package app

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	codeSearchIndexVersion                   = 4
	codeSearchIndexManifestFile              = "lazygitgo-index.json"
	codeSearchIndexRefreshInterval           = 10 * time.Minute
	codeSearchIndexBackgroundRefreshInterval = 5 * time.Minute
	codeSearchIndexRebuildDelay              = 1500 * time.Millisecond
	codeSearchIndexStagingMaxAge             = 24 * time.Hour
)

// codeSearchIndexLimit bounds the source content one repository may feed into
// the index. Past this budget the built-in scanner is a better trade than a
// build that reads that much source and takes that long. The user chooses it
// in Settings; it is atomic because builds read it off the UI thread.
var codeSearchIndexLimit atomic.Int64

const defaultCodeSearchIndexLimitGiB = 10

func init() { codeSearchIndexLimit.Store(defaultCodeSearchIndexLimitGiB << 30) }

// codeSearchIndexSourceBytesLimit is the current per-repository budget in bytes.
func codeSearchIndexSourceBytesLimit() int64 { return codeSearchIndexLimit.Load() }

// codeSearchIndexForced holds the repositories (by resolved root) whose owner
// chose to index them past the budget, for this session.
var codeSearchIndexForced sync.Map

// codeSearchIndexLimitFor is the source budget for one repository: unlimited
// once the user chose to index it anyway.
func codeSearchIndexLimitFor(resolvedRoot string) int64 {
	if _, forced := codeSearchIndexForced.Load(resolvedRoot); forced {
		return math.MaxInt64
	}
	return codeSearchIndexSourceBytesLimit()
}

// setCodeSearchIndexLimitGiB applies the chosen budget; 0 takes the default.
func setCodeSearchIndexLimitGiB(gib int) {
	if gib <= 0 {
		gib = defaultCodeSearchIndexLimitGiB
	}
	codeSearchIndexLimit.Store(int64(gib) << 30)
}

// codeSearchIndexSkipsFile says whether a file stays out of the Flit index: a
// binary file or one too big for a search to read.
func codeSearchIndexSkipsFile(path string, size int64) bool {
	return workspaceSearchBinaryExtension(path) || size > workspaceSearchMaxFileSize
}

var errCodeSearchIndexUnavailable = errors.New("indexed search is unavailable on this platform")
var errCodeSearchIndexSourceBudget = errors.New("repository contents exceed the Flit source budget set in Settings")

// scheduleCodeSearchIndexRefresh keeps periodic freshness checks off the UI
// thread. Tests invoke the callback directly.
var scheduleCodeSearchIndexRefresh = func(delay time.Duration, run func()) func() bool {
	timer := time.AfterFunc(delay, run)
	return timer.Stop
}

// scheduleCodeSearchIndexRebuild coalesces file notifications without holding
// up searches. Tests drive this separately from the periodic freshness timer.
var scheduleCodeSearchIndexRebuild = func(delay time.Duration, run func()) {
	time.AfterFunc(delay, run)
}

type codeSearchIndexStatus uint8

const (
	codeSearchIndexMissing codeSearchIndexStatus = iota
	codeSearchIndexChecking
	codeSearchIndexStale
	codeSearchIndexReady
	// codeSearchIndexUnavailable marks a repository too large to index within
	// the storage budget. Search stays on the complete native backends instead
	// of using a partial index; a slower background revalidation can re-enable
	// indexing after the workspace or exclusions shrink enough.
	codeSearchIndexUnavailable
)

type codeSearchIndexState struct {
	live             *liveFlit
	remote           *remoteSearchIndex
	compact          bool
	status           codeSearchIndexStatus
	directory        string
	requested        bool
	refreshQueued    bool
	refreshScheduled bool
	rebuildScheduled bool
	rebuildSeq       uint64
	refreshCancel    func() bool
	busy             bool
	// opening is set while a saved SSH index is being loaded, which is not
	// shown as indexing.
	opening    bool
	documents  int
	bytes      int64
	updated    time.Time
	built      time.Duration
	oversized  string
	largeFiles string
	err        string
	token      uint64
	cancel     context.CancelFunc
	// progress is the build in flight, for the memory panel; nil otherwise.
	progress *codeSearchBuildProgress
}

type codeSearchIndexInfo struct {
	status    codeSearchIndexStatus
	documents int
	bytes     int64
	updated   time.Time
	// built is how long the index took to build; zero for an index made before
	// it was recorded.
	built time.Duration
	// oversized lists the files too big to search, with their sizes.
	oversized  string
	largeFiles string
}

type codeSearchIndexFile struct {
	Present    bool  `json:"present"`
	Size       int64 `json:"size"`
	ModTime    int64 `json:"modTime"`
	ChangeTime int64 `json:"ctime,omitempty"`
	Indexed    bool  `json:"indexed"`
}

type codeSearchIndexManifest struct {
	Version             int                            `json:"version"`
	Root                string                         `json:"root"`
	ExcludedDirectories []string                       `json:"excludedDirectories"`
	Files               map[string]codeSearchIndexFile `json:"files"`
	Documents           int                            `json:"documents"`
	SourceBytes         int64                          `json:"sourceBytes"`
	IndexBytes          int64                          `json:"indexBytes"`
	Updated             time.Time                      `json:"updated"`
	BuildMillis         int64                          `json:"buildMillis,omitempty"`
}

// The platform adapter owns Flit's index API and lets platforms that cannot
// build Flit use the other search engines.
type codeSearchIndexBuilder interface {
	// Train shows the builder a sample of the files it will receive, before any
	// Add, so it can tune itself to the repository.
	Train(content []byte)
	Add(name string, content []byte) error
	Finish() error
}

// Index construction, publication and search share a per-repository lock.
// Searchers hold mapped shard files, so one process must not replace or delete
// a generation under an active query.
var codeSearchIndexLocks sync.Map

func lockCodeSearchIndex(directory string) func() {
	value, _ := codeSearchIndexLocks.LoadOrStore(directory, &sync.Mutex{})
	mutex := value.(*sync.Mutex)
	mutex.Lock()
	return mutex.Unlock
}

func codeSearchIndexDirectory(cacheDir, root string) string {
	if cacheDir == "" || root == "" {
		return ""
	}
	canonical, err := resolvedCodeSearchIndexRoot(root)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256([]byte(canonical))
	return filepath.Join(cacheDir, codeSearchCacheDirName, hex.EncodeToString(digest[:16]))
}

func resolvedCodeSearchIndexRoot(root string) (string, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

// A ready index that is only being revalidated (busy) still answers searches:
// invalidation moves it out of Ready before any rebuild starts.
func (a *app) codeSearchIndexDirectory() string {
	if a.code.filesTruncated || a.codeSearchIndexStopped() || a.location.IsRemote() ||
		a.code.searchIndex.status != codeSearchIndexReady || !a.flitCodeSearchEnabled() {
		return ""
	}
	return a.code.searchIndex.directory
}

// codeSearchIndexWillRebuild says an out-of-date index is about to be rebuilt,
// so a search should wait for it instead of being refused.
func (a *app) codeSearchIndexWillRebuild() bool {
	return !a.location.IsRemote() && a.code.searchIndexWanted && a.code.searchIndex.status == codeSearchIndexStale &&
		!a.codeSearchIndexStopped() && a.flitCodeSearchEnabled() && !a.code.filesTruncated
}

func (a *app) resetCodeSearchIndex() {
	if l := a.code.searchIndex.live; l != nil {
		l.cancel()
	}
	if a.code.searchIndex.cancel != nil {
		a.code.searchIndex.cancel()
	}
	if a.code.searchIndex.refreshCancel != nil {
		a.code.searchIndex.refreshCancel()
	}
	if remote := a.code.searchIndex.remote; remote != nil {
		// A build may hold it; closing waits, so not on this thread.
		go remote.close()
	}
	token := a.code.searchIndex.token + 1
	a.code.searchIndex = codeSearchIndexState{token: token}
}

func (a *app) codeSearchIndexActiveNow() bool {
	if a.code.searchIndexActive != nil {
		return a.code.searchIndexActive()
	}
	return true
}

func (a *app) codeSearchIndexRefreshDelay() time.Duration {
	if !a.codeSearchIndexActiveNow() || a.code.searchIndex.status == codeSearchIndexUnavailable {
		return codeSearchIndexBackgroundRefreshInterval
	}
	return codeSearchIndexRefreshInterval
}

// resumeCodeSearchIndex immediately revalidates a workspace the user can see
// again, then restores its active polling interval. Inactive tabs do no work.
func (a *app) resumeCodeSearchIndex() {
	if !a.codeSearchIndexActiveNow() || a.location.IsRemote() || a.snapshot.Root == "" {
		return
	}
	state := &a.code.searchIndex
	if state.refreshCancel != nil {
		state.refreshCancel()
		state.refreshCancel = nil
	}
	state.refreshScheduled = false
	state.requested = false
	// A pending debounce must not delay validation after activation.
	state.rebuildScheduled = false
	state.rebuildSeq++
	a.ensureCodeSearchIndex()
}

// ensureCodeSearchIndex validates and, when necessary, rebuilds the local
// index without blocking rendering. During compaction the old live generation
// continues to serve queries until its replacement has caught up.
func (a *app) ensureCodeSearchIndex() {
	// Indexing starts only once the user has opened the Editor page or asked
	// for a code search, whatever else asks to check the index.
	if !a.code.searchIndexWanted {
		return
	}
	state := &a.code.searchIndex
	if a.location.IsRemote() {
		a.ensureRemoteSearchIndex()
		return
	}
	if a.code.filesTruncated || a.codeSearchIndexStopped() ||
		a.snapshot.Root == "" || !a.code.filesLoaded || !a.flitCodeSearchEnabled() {
		return
	}
	if state.status == codeSearchIndexUnavailable {
		// Oversized workspaces never enter the immediate build path again.
		// Occasionally move back to Missing for a stat-only budget recheck;
		// file invalidations still make the workspace retry immediately.
		if state.refreshScheduled {
			return
		}
		state.refreshScheduled = true
		token := state.token
		state.refreshCancel = scheduleCodeSearchIndexRefresh(codeSearchIndexBackgroundRefreshInterval, func() {
			a.updateChanged(func() bool {
				current := &a.code.searchIndex
				if token != current.token || current.status != codeSearchIndexUnavailable {
					return false
				}
				current.refreshScheduled = false
				current.refreshCancel = nil
				if a.codeSearchIndexActiveNow() {
					current.status = codeSearchIndexMissing
					current.requested = false
				}
				a.ensureCodeSearchIndex()
				return false
			})
		})
		return
	}
	if state.directory == "" {
		state.directory = codeSearchIndexDirectory(a.pathCache, a.snapshot.Root)
	}
	removeLegacyCodeSearchIndexes(a.pathCache)
	if !state.refreshScheduled {
		state.refreshScheduled = true
		token := state.token
		state.refreshCancel = scheduleCodeSearchIndexRefresh(a.codeSearchIndexRefreshDelay(), func() {
			a.updateChanged(func() bool {
				current := &a.code.searchIndex
				if token != current.token {
					// A newer generation owns the schedule slot now.
					return false
				}
				current.refreshScheduled = false
				current.refreshCancel = nil
				// Free the slot even when the workspace went remote or the
				// root is gone, or periodic checks would never re-arm once the
				// workspace is local again. The next local ensure call re-arms.
				if a.location.IsRemote() || a.snapshot.Root == "" {
					return false
				}
				if a.codeSearchIndexActiveNow() {
					if current.live != nil {
						a.requestCodeFiles()
					}
					current.requested = false
					if current.busy {
						current.refreshQueued = true
					}
				}
				// Active workspaces revalidate now. Inactive ones only re-arm
				// their slower timer; activation or a search validates directly.
				a.ensureCodeSearchIndex()
				return false
			})
		})
	}
	if state.requested || state.busy || state.rebuildScheduled || state.directory == "" || !codeSearchIndexingSupported() {
		return
	}
	state.requested = true
	if state.status != codeSearchIndexReady {
		state.status = codeSearchIndexChecking
	}
	state.busy = true
	state.err = ""
	state.token++
	token, root := state.token, a.snapshot.Root
	// The scheduling closure captured the previous generation: let this one
	// replace it without leaving a stale timer able to retire the new request.
	state.refreshScheduled = false
	directory, paths := state.directory, append([]string(nil), a.code.files...)
	excluded := a.searchExclusions()
	parent := a.repositoryWork.Context()
	compact := state.compact
	state.compact = false
	ctx, cancel := context.WithCancel(parent)
	state.cancel = cancel
	progress := &codeSearchBuildProgress{}
	state.progress = progress
	ctx = withCodeSearchBuildProgress(ctx, progress)
	largeLimit := largeLimitBytes(a.settings.FlitLargeFileGiB)
	go func() {
		defer a.recoverBackground()
		open := func() (*liveFlit, error) {
			unlock := lockCodeSearchIndex(directory)
			defer unlock()
			return openLiveFlitWithLimit(parent, ctx, directory, root, paths, excluded, largeLimit)
		}
		var live *liveFlit
		var err error
		if !compact {
			live, _ = open() // Missing or incompatible cache: build a new generation.
		}
		var info codeSearchIndexInfo
		rebuilt := false
		if live == nil && ctx.Err() == nil {
			info, err = buildCodeSearchIndex(ctx, root, paths, excluded, directory)
			if err == nil && info.status == codeSearchIndexReady {
				rebuilt = true
				live, err = open()
				if err != nil {
					info.status = codeSearchIndexStale
				}
			}
			debug.FreeOSMemory()
		}
		if live != nil {
			info = live.info()
		}
		a.updateChanged(func() bool {
			current := &a.code.searchIndex
			if live != nil && (token != current.token || root != a.snapshot.Root || ctx.Err() != nil) {
				live.close()
			}
			if token != current.token || root != a.snapshot.Root {
				return false
			}
			current.busy = false
			current.cancel = nil
			current.progress = nil
			if ctx.Err() != nil {
				current.requested = false
				current.refreshQueued = false
				// A newer file notification normally owns a debounce timer. If
				// cancellation came from elsewhere, respect that gate as well.
				a.ensureCodeSearchIndex()
				return false
			}
			if live != nil {
				if old := current.live; old != nil {
					old.next.Store(live)
					old.cancel()
				}
				current.live = live
				if !slices.Equal(paths, a.code.files) {
					live.setPaths(slices.Clone(a.code.files))
				}
				go a.runLiveFlit(live)
			} else if compact && current.live != nil && info.status != codeSearchIndexUnavailable {
				info = current.live.info()
			} else if current.live != nil {
				current.live.cancel()
				current.live = nil
			}
			previous := codeSearchIndexInfo{
				status: current.status, documents: current.documents,
				bytes: current.bytes, updated: current.updated,
			}
			previousErr := current.err
			current.status = info.status
			current.documents = info.documents
			current.bytes = info.bytes
			current.updated = info.updated
			current.built = info.built
			current.oversized = info.oversized
			current.largeFiles = info.largeFiles
			current.err = safeError(err)
			visibleChanged := previous != (codeSearchIndexInfo{
				status: current.status, documents: current.documents,
				bytes: current.bytes, updated: current.updated,
			}) || previousErr != current.err
			queued := current.refreshQueued
			current.refreshQueued = false
			if queued {
				current.requested = false
			}
			a.ensureCodeSearchIndex()
			if (rebuilt || (info.status == codeSearchIndexReady && a.code.searchNotice != "" && a.code.searchBuffersOnly)) && a.code.searchSubmitted != "" && !a.code.searchReplaceRunning {
				a.beginCodeSearch()
			}
			return visibleChanged && a.workspaceTab == sectionCode
		})
	}()
}

// invalidateCodeSearchIndex marks the old generation unusable immediately.
// A burst of changes cancels obsolete staging work and shares one delayed
// rebuild; searches are refused until the
// new build finishes rather than answered from the old one.
func (a *app) invalidateCodeSearchIndex() {
	if a.code.filesTruncated || a.codeSearchIndexStopped() || a.location.IsRemote() || a.snapshot.Root == "" {
		return
	}
	state := &a.code.searchIndex
	if state.status != codeSearchIndexMissing {
		state.status = codeSearchIndexStale
	}
	state.requested = false
	state.refreshQueued = false
	if state.cancel != nil {
		state.cancel()
	}
	state.rebuildScheduled = true
	state.rebuildSeq++
	sequence, token := state.rebuildSeq, state.token
	scheduleCodeSearchIndexRebuild(codeSearchIndexRebuildDelay, func() {
		a.updateChanged(func() bool {
			current := &a.code.searchIndex
			if token != current.token || sequence != current.rebuildSeq {
				return false
			}
			current.rebuildScheduled = false
			if a.location.IsRemote() || a.snapshot.Root == "" || !a.codeSearchIndexActiveNow() {
				return false
			}
			current.requested = false
			a.ensureCodeSearchIndex()
			return a.workspaceTab == sectionCode
		})
	})
}

// buildCodeSearchIndex stages a complete generation beside the published one,
// then swaps it into place. An interrupted build never exposes a partial index.
func buildCodeSearchIndex(ctx context.Context, root string, paths, excluded []string, directory string) (codeSearchIndexInfo, error) {
	missing := codeSearchIndexInfo{status: codeSearchIndexMissing}
	if directory == "" {
		return missing, fmt.Errorf("search index directory is empty")
	}
	if !codeSearchIndexingSupported() {
		return missing, errCodeSearchIndexUnavailable
	}
	releaseSlot, ok := acquireCodeSearchIndexSlot(ctx)
	if !ok {
		return missing, context.Canceled
	}
	defer releaseSlot()
	releaseBuild, ok := acquireCodeSearchIndexBuild()
	if !ok {
		return missing, context.Canceled
	}
	defer releaseBuild()
	unlock := lockCodeSearchIndex(directory)
	defer unlock()
	if err := ctx.Err(); err != nil {
		return missing, err
	}
	resolvedRoot, err := resolvedCodeSearchIndexRoot(root)
	if err != nil {
		return missing, err
	}
	overBudget, err := exceedsCodeSearchIndexSourceBudget(ctx, resolvedRoot, paths, excluded)
	if err != nil {
		return missing, err
	}
	if overBudget {
		// Deleting an older generation is safe here: the per-index lock keeps
		// builders serialized and searchers use this same lock before mapping.
		// Never replace a complete index with a deliberately partial one.
		if err = os.RemoveAll(directory); err != nil {
			return missing, err
		}
		return codeSearchIndexInfo{status: codeSearchIndexUnavailable, updated: time.Now().UTC()}, errCodeSearchIndexSourceBudget
	}
	parent := filepath.Dir(directory)
	if err = os.MkdirAll(parent, 0o700); err != nil {
		return missing, err
	}
	// Staging cleanup is serialized globally in cache GC and explicit cache
	// clearing. One repository's per-index lock must not imply it owns another
	// repository's unfinished generation in this shared parent directory.
	buildStarted := time.Now()
	staging, err := os.MkdirTemp(parent, codeSearchIndexStagingPrefix)
	if err != nil {
		return missing, err
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(staging)
		}
	}()

	builder, err := newCodeSearchIndexBuilder(staging)
	if err != nil {
		return missing, err
	}
	finished := false
	defer func() {
		if !finished {
			_ = builder.Finish()
		}
	}()
	manifest := codeSearchIndexManifest{
		Version: codeSearchIndexVersion, Root: resolvedRoot,
		ExcludedDirectories: normalizeCodeSearchIndexExclusions(excluded),
		Files:               make(map[string]codeSearchIndexFile), Updated: time.Now().UTC(),
	}
	filter := workspaceSearchOptions{ExcludedDirectories: excluded}
	trainCodeSearchIndex(ctx, builder, resolvedRoot, paths, filter)
	progress := codeSearchBuildProgressFrom(ctx)
	progress.begin(len(paths))
	defer progress.end()
	// A file read before it was added, or changed while it was, stays
	// unindexed and is matched by reading it.
	add := func(cleaned string, entry codeSearchIndexFile, data []byte) error {
		// Flit's high-level Builder writes NOT-INDEXED for files shorter
		// than three bytes. Keep those (and any rejected file) in the small
		// native complement instead of accepting silent false negatives.
		entry.Indexed = len(data) >= 3
		if entry.Indexed {
			if err := builder.Add(cleaned, data); err != nil {
				return err
			}
			manifest.Documents++
		}
		manifest.SourceBytes += int64(len(data))
		manifest.Files[cleaned] = entry
		return nil
	}
	var wslStats map[string]codeSearchIndexFile
	var wslNames []string // files left to read from the distribution
	if isWSLSearchRoot(resolvedRoot) {
		if wslStats, err = wslSearchStats(ctx, resolvedRoot, wslSearchNames(paths, excluded)); err != nil {
			return missing, err
		}
	}
	for _, candidate := range paths {
		if err = ctx.Err(); err != nil {
			return missing, err
		}
		progress.advance()
		if !filter.pathIncluded(candidate) {
			continue
		}
		cleaned, ok := cleanWorkspaceSearchPath(candidate)
		if !ok {
			continue
		}
		if _, duplicate := manifest.Files[cleaned]; duplicate {
			return missing, fmt.Errorf("duplicate search path %q", cleaned)
		}
		if wslStats != nil {
			entry := wslStats[cleaned]
			manifest.Files[cleaned] = entry
			if entry.Present && !codeSearchIndexSkipsFile(cleaned, entry.Size) {
				wslNames = append(wslNames, cleaned)
			}
			continue
		}
		filename, ok := resolveWorkspaceSearchPath(resolvedRoot, cleaned)
		if !ok {
			manifest.Files[cleaned] = codeSearchIndexFile{}
			continue
		}
		before, statErr := os.Stat(filename)
		if statErr != nil || !before.Mode().IsRegular() {
			manifest.Files[cleaned] = codeSearchIndexFile{}
			continue
		}
		entry := codeSearchIndexFile{Present: true, Size: before.Size(), ModTime: before.ModTime().UnixNano(), ChangeTime: searchChangeTime(before)}
		if codeSearchIndexSkipsFile(cleaned, before.Size()) {
			// Left to the native complement: present, never read, not indexed.
			manifest.Files[cleaned] = entry
			continue
		}
		data, readOK := workspaceSearchReadFile(ctx, filename)
		after, afterErr := os.Stat(filename)
		stable := afterErr == nil && after.Mode().IsRegular() && after.Size() == entry.Size && after.ModTime().UnixNano() == entry.ModTime && searchChangeTime(after) == entry.ChangeTime
		if readOK && stable && ctx.Err() == nil {
			if err = add(cleaned, entry, data); err != nil {
				return missing, err
			}
			continue
		}
		manifest.Files[cleaned] = entry
	}
	if len(wslNames) > 0 {
		progress.begin(len(wslNames))
		err = repository.WSLReadFiles(ctx, resolvedRoot, wslNames, func(name string, file repository.WSLFile, data []byte) error {
			progress.advance()
			entry := manifest.Files[name]
			if seen := wslSearchEntry(file); seen != entry || bytes.IndexByte(data, 0) >= 0 {
				return nil
			}
			return add(name, entry, data)
		})
		if err != nil {
			return missing, err
		}
	}
	if err = ctx.Err(); err != nil {
		return missing, err
	}
	finished = true
	if err = builder.Finish(); err != nil {
		return missing, err
	}
	manifest.IndexBytes = codeSearchIndexDiskBytes(staging)
	manifest.BuildMillis = time.Since(buildStarted).Milliseconds()
	encoded, err := json.Marshal(manifest)
	if err != nil {
		return missing, err
	}
	if err = os.WriteFile(filepath.Join(staging, codeSearchIndexManifestFile), encoded, 0o600); err != nil {
		return missing, err
	}
	if err = ctx.Err(); err != nil {
		return missing, err
	}
	if err = publishCodeSearchIndex(staging, directory); err != nil {
		return missing, err
	}
	published = true
	return codeSearchIndexInfo{
		status: codeSearchIndexReady, documents: manifest.Documents,
		bytes: manifest.IndexBytes, updated: manifest.Updated,
		built: time.Duration(manifest.BuildMillis) * time.Millisecond, oversized: strings.Join(codeSearchOversizedFiles(manifest), "\n"),
	}, nil
}

// cleanupCodeSearchIndexStaging removes only old temporary generations. The
// age floor protects a builder in another process, while the per-index lock
// prevents this from racing a builder in this process.
func cleanupCodeSearchIndexStaging(parent string, now time.Time) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	cutoff := now.Add(-codeSearchIndexStagingMaxAge)
	for _, entry := range entries {
		if !entry.IsDir() || !isCodeSearchIndexStagingName(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(parent, entry.Name()))
	}
}

func normalizeCodeSearchIndexExclusions(excluded []string) []string {
	return normalizeWorkspaceSearchExcludedDirectories(excluded)
}

// exceedsCodeSearchIndexSourceBudget estimates storage before any source file
// is read or shard is written. Stat-only preflight is cheap compared with a
// multi-GiB build. Counting the sizes of the files that will be indexed is
// deliberately conservative: binary files rejected later do not weaken the
// build-time storage bound.
func exceedsCodeSearchIndexSourceBudget(ctx context.Context, resolvedRoot string, paths, excluded []string) (bool, error) {
	return exceedsSourceBytes(ctx, resolvedRoot, paths, excluded, codeSearchIndexLimitFor(resolvedRoot))
}

// holdFirstCodeSearchIndex leaves a folder that has no index yet without one
// until the user starts it, as when they stopped it: the index icon turns red
// and stays so across restarts. An existing index keeps itself current.
func (a *app) holdFirstCodeSearchIndex() {
	if a.location.IsRemote() || a.snapshot.Root == "" {
		return
	}
	if directory := codeSearchIndexDirectory(a.pathCache, a.snapshot.Root); directory != "" {
		if _, err := loadCodeSearchIndexManifest(directory); err == nil {
			return
		}
	}
	a.stopCodeSearchIndex()
}

func exceedsSourceBytes(ctx context.Context, resolvedRoot string, paths, excluded []string, limit int64) (bool, error) {
	filter := workspaceSearchOptions{ExcludedDirectories: excluded}
	var sourceBytes int64
	if isWSLSearchRoot(resolvedRoot) {
		stats, err := wslSearchStats(ctx, resolvedRoot, wslSearchNames(paths, excluded))
		if err != nil {
			return false, err
		}
		for name, entry := range stats {
			if codeSearchIndexSkipsFile(name, entry.Size) {
				continue
			}
			if entry.Size > limit-sourceBytes {
				return true, nil
			}
			sourceBytes += entry.Size
		}
		return false, nil
	}
	for _, candidate := range paths {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if !filter.pathIncluded(candidate) {
			continue
		}
		cleaned, ok := cleanWorkspaceSearchPath(candidate)
		if !ok {
			continue
		}
		filename, ok := resolveWorkspaceSearchPath(resolvedRoot, cleaned)
		if !ok {
			continue
		}
		info, err := os.Stat(filename)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if codeSearchIndexSkipsFile(cleaned, info.Size()) {
			// Not indexed, so it costs the index nothing.
			continue
		}
		if info.Size() > limit-sourceBytes {
			return true, nil
		}
		sourceBytes += info.Size()
	}
	return false, nil
}

func codeSearchIndexDiskBytes(directory string) int64 {
	var total int64
	_ = filepath.WalkDir(directory, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

const codeSearchIndexStagingPrefix = ".lazygitgo-index-"

func isCodeSearchIndexStagingName(name string) bool {
	return strings.HasPrefix(name, codeSearchIndexStagingPrefix)
}

func loadCodeSearchIndexManifest(directory string) (codeSearchIndexManifest, error) {
	data, err := os.ReadFile(filepath.Join(directory, codeSearchIndexManifestFile))
	if err != nil {
		return codeSearchIndexManifest{}, err
	}
	var manifest codeSearchIndexManifest
	if err = json.Unmarshal(data, &manifest); err != nil {
		return codeSearchIndexManifest{}, err
	}
	return manifest, nil
}

func inspectCodeSearchIndex(ctx context.Context, root string, paths, excluded []string, directory string) (codeSearchIndexInfo, error) {
	manifest, err := loadCodeSearchIndexManifest(directory)
	if errors.Is(err, os.ErrNotExist) {
		return codeSearchIndexInfo{status: codeSearchIndexMissing}, nil
	}
	if err != nil {
		return codeSearchIndexInfo{status: codeSearchIndexStale}, err
	}
	stale := codeSearchIndexInfo{
		status: codeSearchIndexStale, documents: manifest.Documents,
		bytes: manifest.IndexBytes, updated: manifest.Updated,
	}
	if manifest.Version != codeSearchIndexVersion {
		return stale, nil
	}
	resolvedRoot, err := resolvedCodeSearchIndexRoot(root)
	if err != nil || resolvedRoot != manifest.Root ||
		!slices.Equal(normalizeCodeSearchIndexExclusions(excluded), manifest.ExcludedDirectories) {
		return stale, nil
	}
	if manifest.SourceBytes > codeSearchIndexLimitFor(resolvedRoot) {
		overBudget, checkErr := exceedsCodeSearchIndexSourceBudget(ctx, resolvedRoot, paths, excluded)
		if checkErr != nil {
			return stale, checkErr
		}
		if overBudget {
			return codeSearchIndexInfo{
				status: codeSearchIndexUnavailable, documents: manifest.Documents, updated: manifest.Updated,
			}, errCodeSearchIndexSourceBudget
		}
		// Files or exclusions have since brought the repository back under
		// budget. Replace the old oversized generation with a bounded one.
		return stale, nil
	}
	if fresh, checkErr := codeSearchIndexFresh(ctx, resolvedRoot, paths, excluded, manifest); checkErr != nil {
		return stale, checkErr
	} else if !fresh {
		return stale, nil
	}
	return codeSearchIndexInfo{
		status: codeSearchIndexReady, documents: manifest.Documents,
		bytes: manifest.IndexBytes, updated: manifest.Updated,
		built: time.Duration(manifest.BuildMillis) * time.Millisecond, oversized: strings.Join(codeSearchOversizedFiles(manifest), "\n"),
	}, nil
}

func codeSearchIndexFresh(ctx context.Context, resolvedRoot string, paths, excluded []string, manifest codeSearchIndexManifest) (bool, error) {
	filter := workspaceSearchOptions{ExcludedDirectories: excluded}
	type checked struct {
		cleaned string
		entry   codeSearchIndexFile
	}
	seen := make(map[string]bool, len(manifest.Files))
	files := make([]checked, 0, len(manifest.Files))
	for _, candidate := range paths {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if !filter.pathIncluded(candidate) {
			continue
		}
		cleaned, ok := cleanWorkspaceSearchPath(candidate)
		if !ok {
			continue
		}
		entry, indexed := manifest.Files[cleaned]
		if !indexed || seen[cleaned] {
			return false, nil
		}
		seen[cleaned] = true
		files = append(files, checked{cleaned, entry})
	}
	if len(seen) != len(manifest.Files) {
		return false, nil
	}
	if isWSLSearchRoot(resolvedRoot) {
		names := make([]string, len(files))
		for i, file := range files {
			names[i] = file.cleaned
		}
		stats, err := wslSearchStats(ctx, resolvedRoot, names)
		if err != nil {
			return false, err
		}
		for _, file := range files {
			current := stats[file.cleaned]
			if current.Present != file.entry.Present || current.Size != file.entry.Size || current.ModTime != file.entry.ModTime {
				return false, nil
			}
		}
		return true, nil
	}
	// Resolving and statting every file dominates a query on a large
	// repository, and the files are independent, so check them concurrently.
	var stale atomic.Bool
	// Most files are plain regular files, so resolve each directory once and
	// Lstat the file inside it. Anything else takes the full symlink resolution.
	var directories sync.Map
	resolveDirectory := func(directory string) (string, bool) {
		if directory == "." {
			return resolvedRoot, true
		}
		if cached, ok := directories.Load(directory); ok {
			resolved, _ := cached.(string)
			return resolved, resolved != ""
		}
		resolved, ok := resolveWorkspaceSearchPath(resolvedRoot, directory)
		directories.Store(directory, resolved)
		return resolved, ok
	}
	check := func(file checked) {
		var info fs.FileInfo
		var err error
		if directory, ok := resolveDirectory(path.Dir(file.cleaned)); ok {
			info, err = os.Lstat(filepath.Join(directory, path.Base(file.cleaned)))
		}
		if info == nil || err != nil || !info.Mode().IsRegular() {
			filename, ok := resolveWorkspaceSearchPath(resolvedRoot, file.cleaned)
			if !ok {
				if file.entry.Present {
					stale.Store(true)
				}
				return
			}
			info, err = os.Stat(filename)
			if err != nil || !info.Mode().IsRegular() {
				if file.entry.Present {
					stale.Store(true)
				}
				return
			}
		}
		if !file.entry.Present || file.entry.Size != info.Size() || file.entry.ModTime != info.ModTime().UnixNano() || file.entry.ChangeTime != searchChangeTime(info) {
			stale.Store(true)
		}
	}
	workers := min(runtime.GOMAXPROCS(0), 8)
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Go(func() {
			for i := worker; i < len(files) && !stale.Load() && ctx.Err() == nil; i += workers {
				check(files[i])
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return !stale.Load(), nil
}

// errCodeSearchIndexRequired means a workspace search has no usable index: it
// is missing, still building, stale, or changed while the query ran. Search
// does not read the repository without one.
var errCodeSearchIndexRequired = errors.New("build the code search index to search this repository")

// searchWorkspaceFilesIndexed uses the index to discover candidate files. The
// shared matcher then reads those files afresh, preserving all search
// semantics and removing any match that changed after the index was built. A
// query too short or too general to narrow the candidates is checked against
// every indexed file, which is slower but still needs the ready index.
func searchWorkspaceFilesIndexed(ctx context.Context, root string, paths []string, options workspaceSearchOptions, limit int) ([]workspaceSearchMatch, error) {
	if options.IndexDirectory == "" || !codeSearchIndexingSupported() {
		return nil, errCodeSearchIndexRequired
	}
	if l := options.live; l != nil && l.dir == options.IndexDirectory {
		return l.search(ctx, paths, options, limit)
	}
	unlock := lockCodeSearchIndex(options.IndexDirectory)
	defer unlock()
	info, err := inspectCodeSearchIndex(ctx, root, paths, options.ExcludedDirectories, options.IndexDirectory)
	if err != nil || info.status != codeSearchIndexReady {
		return nil, errCodeSearchIndexRequired
	}
	candidates, err := codeSearchIndexCandidates(ctx, options.IndexDirectory, options)
	everything := errors.Is(err, errCodeSearchUnselective)
	if err != nil && !everything {
		return nil, errCodeSearchIndexRequired
	}
	if ctx.Err() != nil {
		return nil, nil
	}
	manifest, err := loadCodeSearchIndexManifest(options.IndexDirectory)
	if err != nil {
		return nil, errCodeSearchIndexRequired
	}
	ordered := make([]string, 0, len(paths))
	for _, candidate := range paths {
		cleaned, ok := cleanWorkspaceSearchPath(candidate)
		if !ok {
			continue
		}
		entry := manifest.Files[cleaned]
		// The matcher also covers short files and any file the index could
		// not hold. Ordinary filtering still runs in the shared matcher.
		if everything || candidates[cleaned] || (entry.Present && !entry.Indexed && !workspaceSearchBinaryExtension(cleaned)) {
			ordered = append(ordered, candidate)
		}
	}
	matches, matchErr := searchWorkspaceFilesGoWithOptions(ctx, root, ordered, options, limit)
	if matchErr != nil {
		return nil, matchErr
	}
	if ctx.Err() != nil {
		return nil, nil
	}
	if info.oversized != "" && len(matches) < limit {
		extra, err := searchLargeSnapshot(ctx, manifest, paths, options, limit-len(matches))
		matches = append(matches, extra...)
		if err != nil {
			return matches, err
		}
	}
	// A source change during the query invalidates the candidate snapshot;
	// refuse rather than miss a newly introduced match in an old file. The
	// rebuild that follows reruns the search.
	resolvedRoot, err := resolvedCodeSearchIndexRoot(root)
	if err != nil {
		return nil, errCodeSearchIndexRequired
	}
	fresh, err := codeSearchIndexFresh(ctx, resolvedRoot, paths, options.ExcludedDirectories, manifest)
	if err != nil || !fresh {
		return nil, errCodeSearchIndexRequired
	}
	return matches, nil
}

// trainCodeSearchIndex shows a builder a sample of at most about a thousand of
// the files it is about to receive.
func trainCodeSearchIndex(ctx context.Context, trainer codeSearchIndexBuilder, resolvedRoot string, paths []string, filter workspaceSearchOptions) {
	stride := max(1, min(len(paths)/1000, 100))
	if isWSLSearchRoot(resolvedRoot) {
		var sample []string
		for i := 0; i < len(paths); i += stride {
			if cleaned, ok := cleanWorkspaceSearchPath(paths[i]); ok && filter.pathIncluded(paths[i]) {
				sample = append(sample, cleaned)
			}
		}
		// Training only improves compression; a failed read shows in the build.
		contents, _ := wslSearchRead(ctx, resolvedRoot, sample)
		for _, name := range sample {
			if data, ok := contents[name]; ok {
				trainer.Train(data)
			}
		}
		return
	}
	for i := 0; i < len(paths) && ctx.Err() == nil; i += stride {
		if !filter.pathIncluded(paths[i]) {
			continue
		}
		cleaned, ok := cleanWorkspaceSearchPath(paths[i])
		if !ok {
			continue
		}
		filename, ok := resolveWorkspaceSearchPath(resolvedRoot, cleaned)
		if !ok {
			continue
		}
		info, err := os.Stat(filename)
		if err != nil || !info.Mode().IsRegular() || codeSearchIndexSkipsFile(cleaned, info.Size()) {
			continue
		}
		// A separate reader keeps the sample out of the build's per-file reads.
		if data, readOK := readWorkspaceSearchFile(ctx, filename); readOK {
			trainer.Train(data)
		}
	}
}

var legacyIndexCleanups sync.Map

// removeLegacyCodeSearchIndexes deletes, once per session, the indexes an
// earlier version left in its own folder. Nothing reads them: the new engine
// builds its own beside them as the Code page is used.
func removeLegacyCodeSearchIndexes(cacheDir string) {
	if cacheDir == "" {
		return
	}
	if _, done := legacyIndexCleanups.LoadOrStore(cacheDir, true); done {
		return
	}
	cacheCleanupAsync(func() {
		_ = os.RemoveAll(filepath.Join(cacheDir, legacyCodeSearchCacheDirName))
	})
}

// codeSearchOversizedFiles lists, largest first, the files too big for a
// search to read. Binary files are left out: nobody expects to search them.
func codeSearchOversizedFiles(m codeSearchIndexManifest) []string {
	type big struct {
		name string
		size int64
	}
	var found []big
	for name, entry := range m.Files {
		if entry.Present && entry.Size > workspaceSearchMaxFileSize && !workspaceSearchBinaryExtension(name) {
			found = append(found, big{name, entry.Size})
		}
	}
	slices.SortFunc(found, func(a, b big) int {
		if a.size != b.size {
			return cmp.Compare(b.size, a.size)
		}
		return strings.Compare(a.name, b.name)
	})
	out := make([]string, len(found))
	for n, f := range found {
		out[n] = f.name + " (" + formatRemoteTransferBytes(f.size) + ")"
	}
	return out
}

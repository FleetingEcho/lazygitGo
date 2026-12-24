package flit

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

const (
	// ManifestVersion changes when older indexes can no longer be used.
	ManifestVersion = 6
	// ManifestFile is the name of the Manifest in an index's directory.
	ManifestFile  = "lazygitgo-index.json"
	stagingMaxAge = 24 * time.Hour
)

// sourceLimit bounds the source content one repository may feed into
// the index. Past this budget the built-in scanner is a better trade than a
// build that reads that much source and takes that long. The user chooses it
// in Settings; it is atomic because builds read it off the UI thread.
var sourceLimit atomic.Int64

// DefaultSourceLimit is the budget until SetSourceLimit changes it.
const DefaultSourceLimit = 10 << 30

func init() { sourceLimit.Store(DefaultSourceLimit) }

// SourceLimit is the current per-repository budget in bytes.
func SourceLimit() int64 { return sourceLimit.Load() }

// SetSourceLimit changes the budget for every repository.
func SetSourceLimit(bytes int64) { sourceLimit.Store(bytes) }

// unlimitedRoots holds the repositories (by resolved root) whose owner
// chose to index them past the budget, for this session.
var unlimitedRoots sync.Map

// LiftSourceLimit indexes the repository at resolvedRoot however large it is.
func LiftSourceLimit(resolvedRoot string) { unlimitedRoots.Store(resolvedRoot, struct{}{}) }

// SourceLimitFor is the source budget for one repository: unlimited
// once the user chose to index it anyway.
func SourceLimitFor(resolvedRoot string) int64 {
	if _, forced := unlimitedRoots.Load(resolvedRoot); forced {
		return math.MaxInt64
	}
	return SourceLimit()
}

// skipsFile says whether a file stays out of the Flit index: a
// binary file or one too big for a search to read.
func skipsFile(path string, size int64) bool {
	return BinaryExtension(path) || size > MaxFileSize
}

var errUnsupported = errors.New("indexed search is unavailable on this platform")

// ErrSourceBudget means the files hold more than SourceLimit.
var ErrSourceBudget = errors.New("repository contents exceed the Flit source budget set in Settings")

// Status is how usable an index is.
type Status uint8

const (
	StatusMissing Status = iota
	StatusChecking
	StatusStale
	StatusReady
	// StatusUnavailable marks a repository too large to index within
	// the storage budget. Search stays on the complete native backends instead
	// of using a partial index; a slower background revalidation can re-enable
	// indexing after the workspace or exclusions shrink enough.
	StatusUnavailable
)

// Info sums up an index.
type Info struct {
	Status    Status
	Documents int
	Bytes     int64
	Updated   time.Time
	// Built is how long the index took to build; zero for an index made before
	// it was recorded.
	Built time.Duration
	// Skipped are the files too big to search, and large those searched in
	// blocks.
	Skipped, Large []LargeFile
}

// LargeFile is a file too big for the main index.
type LargeFile struct {
	Name string
	Size int64
	// Indexing says its blocks are not ready yet.
	Indexing bool
}

// File is a file as it was when it was indexed.
type File struct {
	Present    bool  `json:"present"`
	Size       int64 `json:"size"`
	ModTime    int64 `json:"modTime"`
	ChangeTime int64 `json:"ctime,omitempty"`
	Indexed    bool  `json:"indexed"`
}

// Manifest describes an index on disk and every file it knows.
type Manifest struct {
	Version             int             `json:"version"`
	Root                string          `json:"root"`
	ExcludedDirectories []string        `json:"excludedDirectories"`
	Files               map[string]File `json:"files"`
	Documents           int             `json:"documents"`
	SourceBytes         int64           `json:"sourceBytes"`
	IndexBytes          int64           `json:"indexBytes"`
	Updated             time.Time       `json:"updated"`
	BuildMillis         int64           `json:"buildMillis,omitempty"`
}

// The platform adapter owns Flit's index API and lets platforms that cannot
// build Flit use the other search engines.
type indexBuilder interface {
	// Train shows the builder a sample of the files it will receive, before any
	// Add, so it can tune itself to the repository.
	Train(content []byte)
	Add(name string, content []byte) error
	Finish() error
	// Abort drops an unfinished build without writing it.
	Abort()
}

// Index construction, publication and search share a per-repository lock.
// Searchers hold mapped shard files, so one process must not replace or delete
// a generation under an active query.
var indexLocks sync.Map

// Lock waits until nothing in this process reads or writes the index in
// directory, and returns what unlocks it.
func Lock(directory string) func() {
	value, _ := indexLocks.LoadOrStore(directory, &sync.Mutex{})
	mutex := value.(*sync.Mutex)
	mutex.Lock()
	return mutex.Unlock
}

// Directory is where the index of root is kept under parent, or
// empty when root cannot be resolved.
func Directory(parent, root string) string {
	if parent == "" || root == "" {
		return ""
	}
	canonical, err := ResolveRoot(root)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256([]byte(canonical))
	return filepath.Join(parent, hex.EncodeToString(digest[:16]))
}

// ResolveRoot is the one name an index knows a repository by.
func ResolveRoot(root string) (string, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

// OpenOptions say what an index holds and how to open it.
type OpenOptions struct {
	// Excluded are the folders left out, as in Options.ExcludedDirectories.
	Excluded []string
	// LargeLimit is the size of the largest file searched in blocks; 0 is none.
	LargeLimit int64
	// Rebuild makes a new index even if the present one could be opened.
	Rebuild bool
	// Progress, if set, follows a build.
	Progress *Progress
}

// Open opens the index in directory and brings it up to date, or
// builds it when there is none to open. The index lives until parent ends; ctx
// only bounds the opening. live is nil when there is no index to search, and
// info.Status then says why.
func Open(parent, ctx context.Context, directory, root string, paths []string, o OpenOptions) (live *Live, info Info, rebuilt bool, err error) {
	open := func() (*Live, error) {
		unlock := Lock(directory)
		defer unlock()
		return openLiveWithLimit(parent, ctx, directory, root, paths, o.Excluded, o.LargeLimit)
	}
	if !o.Rebuild {
		live, _ = open() // Missing or incompatible cache: build a new generation.
	}
	if live == nil && ctx.Err() == nil {
		info, err = Build(withProgress(ctx, o.Progress), root, paths, o.Excluded, directory)
		if err == nil && info.Status == StatusReady {
			rebuilt = true
			live, err = open()
			if err != nil {
				info.Status = StatusStale
			}
		}
		debug.FreeOSMemory()
	}
	if live != nil {
		info = live.Info()
	}
	return live, info, rebuilt, err
}

// Build stages a complete generation beside the published one, then swaps it
// into place. An interrupted build never exposes a partial index.
func Build(ctx context.Context, root string, paths, excluded []string, directory string) (Info, error) {
	missing := Info{Status: StatusMissing}
	if directory == "" {
		return missing, fmt.Errorf("search index directory is empty")
	}
	if !Supported() {
		return missing, errUnsupported
	}
	releaseSlot, ok := AcquireBuildSlot(ctx)
	if !ok {
		return missing, context.Canceled
	}
	defer releaseSlot()
	releaseBuild, ok := LeaseBuild()
	if !ok {
		return missing, context.Canceled
	}
	defer releaseBuild()
	unlock := Lock(directory)
	defer unlock()
	if err := ctx.Err(); err != nil {
		return missing, err
	}
	resolvedRoot, err := ResolveRoot(root)
	if err != nil {
		return missing, err
	}
	overBudget, err := exceedsSourceBudget(ctx, resolvedRoot, paths, excluded)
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
		return Info{Status: StatusUnavailable, Updated: time.Now().UTC()}, ErrSourceBudget
	}
	parent := filepath.Dir(directory)
	if err = os.MkdirAll(parent, 0o700); err != nil {
		return missing, err
	}
	// Staging cleanup is serialized globally in cache GC and explicit cache
	// clearing. One repository's per-index lock must not imply it owns another
	// repository's unfinished generation in this shared parent directory.
	buildStarted := time.Now()
	staging, err := os.MkdirTemp(parent, stagingPrefix)
	if err != nil {
		return missing, err
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(staging)
		}
	}()

	builder, err := newIndexBuilder(staging)
	if err != nil {
		return missing, err
	}
	finished := false
	defer func() {
		if !finished {
			builder.Abort()
		}
	}()
	manifest := Manifest{
		Version: ManifestVersion, Root: resolvedRoot,
		ExcludedDirectories: normalizeExclusions(excluded),
		Files:               make(map[string]File), Updated: time.Now().UTC(),
	}
	filter := Options{ExcludedDirectories: excluded}
	train(ctx, builder, resolvedRoot, paths, filter)
	progress := progressFrom(ctx)
	progress.Begin(len(paths))
	defer progress.End()
	// A file read before it was added, or changed while it was, stays
	// unindexed and is matched by reading it.
	add := func(cleaned string, entry File, data []byte) error {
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
	var wslStats map[string]File
	var wslNames []string // files left to read from the distribution
	if IsWSL(resolvedRoot) {
		if wslStats, err = wslSearchStats(ctx, resolvedRoot, wslSearchNames(paths, excluded)); err != nil {
			return missing, err
		}
	}
	resolver := newPathResolver(resolvedRoot)
	for _, candidate := range paths {
		if err = ctx.Err(); err != nil {
			return missing, err
		}
		progress.Advance()
		if !filter.PathIncluded(candidate) {
			continue
		}
		cleaned, ok := CleanPath(candidate)
		if !ok {
			continue
		}
		if _, duplicate := manifest.Files[cleaned]; duplicate {
			return missing, fmt.Errorf("duplicate search path %q", cleaned)
		}
		if wslStats != nil {
			entry := wslStats[cleaned]
			manifest.Files[cleaned] = entry
			if entry.Present && !skipsFile(cleaned, entry.Size) {
				wslNames = append(wslNames, cleaned)
			}
			continue
		}
		filename, before, ok := resolver.resolve(cleaned)
		if !ok || before == nil || !before.Mode().IsRegular() {
			manifest.Files[cleaned] = File{}
			continue
		}
		entry := File{Present: true, Size: before.Size(), ModTime: before.ModTime().UnixNano(), ChangeTime: ChangeTime(before)}
		if skipsFile(cleaned, before.Size()) {
			// Left to the native complement: present, never read, not indexed.
			manifest.Files[cleaned] = entry
			continue
		}
		data, readOK := ReadFile(ctx, filename)
		after, afterErr := os.Stat(filename)
		stable := afterErr == nil && after.Mode().IsRegular() && after.Size() == entry.Size && after.ModTime().UnixNano() == entry.ModTime && ChangeTime(after) == entry.ChangeTime
		if readOK && stable && ctx.Err() == nil {
			if err = add(cleaned, entry, data); err != nil {
				return missing, err
			}
			continue
		}
		manifest.Files[cleaned] = entry
	}
	if len(wslNames) > 0 {
		progress.Begin(len(wslNames))
		err = repository.WSLReadFiles(ctx, resolvedRoot, wslNames, func(name string, file repository.WSLFile, data []byte) error {
			progress.Advance()
			entry := manifest.Files[name]
			text, ok := SearchableText(data)
			if seen := wslSearchEntry(file); seen != entry || !ok {
				return nil
			}
			return add(name, entry, text)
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
	manifest.IndexBytes = DiskBytes(staging)
	manifest.BuildMillis = time.Since(buildStarted).Milliseconds()
	encoded, err := json.Marshal(manifest)
	if err != nil {
		return missing, err
	}
	if err = os.WriteFile(filepath.Join(staging, ManifestFile), encoded, 0o600); err != nil {
		return missing, err
	}
	if err = ctx.Err(); err != nil {
		return missing, err
	}
	if err = publish(staging, directory); err != nil {
		return missing, err
	}
	published = true
	return Info{
		Status: StatusReady, Documents: manifest.Documents,
		Bytes: manifest.IndexBytes, Updated: manifest.Updated,
		Built: time.Duration(manifest.BuildMillis) * time.Millisecond, Skipped: OversizedFiles(manifest.Files),
	}, nil
}

// CleanStaging removes only old temporary generations. The
// age floor protects a builder in another process, while the per-index lock
// prevents this from racing a builder in this process.
func CleanStaging(parent string, now time.Time) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	cutoff := now.Add(-stagingMaxAge)
	for _, entry := range entries {
		if !entry.IsDir() || !IsStagingName(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(parent, entry.Name()))
	}
}

func normalizeExclusions(excluded []string) []string {
	return NormalizeExcludedDirectories(excluded)
}

// exceedsSourceBudget estimates storage before any source file
// is read or shard is written. Stat-only preflight is cheap compared with a
// multi-GiB build. Counting the sizes of the files that will be indexed is
// deliberately conservative: binary files rejected later do not weaken the
// build-time storage bound.
func exceedsSourceBudget(ctx context.Context, resolvedRoot string, paths, excluded []string) (bool, error) {
	return exceedsSourceBytes(ctx, resolvedRoot, paths, excluded, SourceLimitFor(resolvedRoot))
}

func exceedsSourceBytes(ctx context.Context, resolvedRoot string, paths, excluded []string, limit int64) (bool, error) {
	filter := Options{ExcludedDirectories: excluded}
	var sourceBytes int64
	if IsWSL(resolvedRoot) {
		stats, err := wslSearchStats(ctx, resolvedRoot, wslSearchNames(paths, excluded))
		if err != nil {
			return false, err
		}
		for name, entry := range stats {
			if skipsFile(name, entry.Size) {
				continue
			}
			if entry.Size > limit-sourceBytes {
				return true, nil
			}
			sourceBytes += entry.Size
		}
		return false, nil
	}
	resolver := newPathResolver(resolvedRoot)
	for _, candidate := range paths {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if !filter.PathIncluded(candidate) {
			continue
		}
		cleaned, ok := CleanPath(candidate)
		if !ok {
			continue
		}
		_, info, ok := resolver.resolve(cleaned)
		if !ok || info == nil || !info.Mode().IsRegular() {
			continue
		}
		if skipsFile(cleaned, info.Size()) {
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

// DiskBytes is the size of the files below directory.
func DiskBytes(directory string) int64 {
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

const stagingPrefix = ".lazygitgo-index-"

// IsStagingName says a folder beside the indexes is an unfinished build.
func IsStagingName(name string) bool {
	return strings.HasPrefix(name, stagingPrefix)
}

// LoadManifest reads the manifest of the index in directory.
func LoadManifest(directory string) (Manifest, error) {
	data, err := os.ReadFile(filepath.Join(directory, ManifestFile))
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err = json.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// Inspect compares the index on disk with the files, without opening it.
func Inspect(ctx context.Context, root string, paths, excluded []string, directory string) (Info, error) {
	manifest, err := LoadManifest(directory)
	if errors.Is(err, os.ErrNotExist) {
		return Info{Status: StatusMissing}, nil
	}
	if err != nil {
		return Info{Status: StatusStale}, err
	}
	stale := Info{
		Status: StatusStale, Documents: manifest.Documents,
		Bytes: manifest.IndexBytes, Updated: manifest.Updated,
	}
	if manifest.Version != ManifestVersion {
		return stale, nil
	}
	resolvedRoot, err := ResolveRoot(root)
	if err != nil || resolvedRoot != manifest.Root ||
		!slices.Equal(normalizeExclusions(excluded), manifest.ExcludedDirectories) {
		return stale, nil
	}
	if manifest.SourceBytes > SourceLimitFor(resolvedRoot) {
		overBudget, checkErr := exceedsSourceBudget(ctx, resolvedRoot, paths, excluded)
		if checkErr != nil {
			return stale, checkErr
		}
		if overBudget {
			return Info{
				Status: StatusUnavailable, Documents: manifest.Documents, Updated: manifest.Updated,
			}, ErrSourceBudget
		}
		// Files or exclusions have since brought the repository back under
		// budget. Replace the old oversized generation with a bounded one.
		return stale, nil
	}
	if fresh, checkErr := isFresh(ctx, resolvedRoot, paths, excluded, manifest); checkErr != nil {
		return stale, checkErr
	} else if !fresh {
		return stale, nil
	}
	return Info{
		Status: StatusReady, Documents: manifest.Documents,
		Bytes: manifest.IndexBytes, Updated: manifest.Updated,
		Built: time.Duration(manifest.BuildMillis) * time.Millisecond, Skipped: OversizedFiles(manifest.Files),
	}, nil
}

func isFresh(ctx context.Context, resolvedRoot string, paths, excluded []string, manifest Manifest) (bool, error) {
	filter := Options{ExcludedDirectories: excluded}
	type checked struct {
		cleaned string
		entry   File
	}
	seen := make(map[string]bool, len(manifest.Files))
	files := make([]checked, 0, len(manifest.Files))
	for _, candidate := range paths {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if !filter.PathIncluded(candidate) {
			continue
		}
		cleaned, ok := CleanPath(candidate)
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
	if IsWSL(resolvedRoot) {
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
	resolver := newPathResolver(resolvedRoot)
	check := func(file checked) {
		_, info, ok := resolver.resolve(file.cleaned)
		if !ok || info == nil || !info.Mode().IsRegular() {
			if file.entry.Present {
				stale.Store(true)
			}
			return
		}
		if !file.entry.Present || file.entry.Size != info.Size() || file.entry.ModTime != info.ModTime().UnixNano() || file.entry.ChangeTime != ChangeTime(info) {
			stale.Store(true)
		}
	}
	workers := min(runtime.GOMAXPROCS(0), 8)
	var wg safego.Group
	for worker := range workers {
		wg.Go(func() {
			for i := worker; i < len(files) && !stale.Load() && ctx.Err() == nil; i += workers {
				check(files[i])
			}
		})
	}
	if err := wg.Wait(); err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return !stale.Load(), nil
}

// ErrIndexRequired means a workspace search has no usable index: it
// is missing, still building, stale, or changed while the query ran. Search
// does not read the repository without one.
var ErrIndexRequired = errors.New("build the code search index to search this repository")

// searchIndexed uses the index to discover candidate files. The
// shared matcher then reads those files afresh, preserving all search
// semantics and removing any match that changed after the index was built. A
// query too short or too general to narrow the candidates is checked against
// every indexed file, which is slower but still needs the ready index.
func searchIndexed(ctx context.Context, root string, paths []string, options Options, limit int) ([]Match, error) {
	if options.IndexDirectory == "" || !Supported() {
		return nil, ErrIndexRequired
	}
	if l := options.Live; l != nil && l.dir == options.IndexDirectory {
		return l.search(ctx, paths, options, limit)
	}
	unlock := Lock(options.IndexDirectory)
	defer unlock()
	info, err := Inspect(ctx, root, paths, options.ExcludedDirectories, options.IndexDirectory)
	if err != nil || info.Status != StatusReady {
		return nil, ErrIndexRequired
	}
	candidates, err := diskCandidates(ctx, options.IndexDirectory, options)
	everything := errors.Is(err, ErrUnselective)
	if err != nil && !everything {
		return nil, ErrIndexRequired
	}
	if ctx.Err() != nil {
		return nil, nil
	}
	manifest, err := LoadManifest(options.IndexDirectory)
	if err != nil {
		return nil, ErrIndexRequired
	}
	ordered := make([]string, 0, len(paths))
	for _, candidate := range paths {
		cleaned, ok := CleanPath(candidate)
		if !ok {
			continue
		}
		entry := manifest.Files[cleaned]
		// The matcher also covers short files and any file the index could
		// not hold. Ordinary filtering still runs in the shared matcher.
		if everything || candidates[cleaned] || (entry.Present && !entry.Indexed && !BinaryExtension(cleaned)) {
			ordered = append(ordered, candidate)
		}
	}
	matches, matchErr := scanFiles(ctx, root, ordered, options, limit)
	if matchErr != nil {
		return nil, matchErr
	}
	if ctx.Err() != nil {
		return nil, nil
	}
	if len(info.Skipped) > 0 && len(matches) < limit {
		extra, err := searchLargeSnapshot(ctx, manifest, paths, options, limit-len(matches))
		matches = append(matches, extra...)
		if err != nil {
			return matches, err
		}
	}
	// A source change during the query invalidates the candidate snapshot;
	// refuse rather than miss a newly introduced match in an old file. The
	// rebuild that follows reruns the search.
	resolvedRoot, err := ResolveRoot(root)
	if err != nil {
		return nil, ErrIndexRequired
	}
	fresh, err := isFresh(ctx, resolvedRoot, paths, options.ExcludedDirectories, manifest)
	if err != nil || !fresh {
		return nil, ErrIndexRequired
	}
	return matches, nil
}

// train shows a builder a sample of at most about a thousand of
// the files it is about to receive.
func train(ctx context.Context, trainer indexBuilder, resolvedRoot string, paths []string, filter Options) {
	stride := max(1, min(len(paths)/1000, 100))
	if IsWSL(resolvedRoot) {
		var sample []string
		for i := 0; i < len(paths); i += stride {
			if cleaned, ok := CleanPath(paths[i]); ok && filter.PathIncluded(paths[i]) {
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
	resolver := newPathResolver(resolvedRoot)
	for i := 0; i < len(paths) && ctx.Err() == nil; i += stride {
		if !filter.PathIncluded(paths[i]) {
			continue
		}
		cleaned, ok := CleanPath(paths[i])
		if !ok {
			continue
		}
		filename, info, ok := resolver.resolve(cleaned)
		if !ok || info == nil || !info.Mode().IsRegular() || skipsFile(cleaned, info.Size()) {
			continue
		}
		// A separate reader keeps the sample out of the build's per-file reads.
		if data, readOK := readFile(ctx, filename); readOK {
			trainer.Train(data)
		}
	}
}

// OversizedFiles lists, largest first, the files too big for a
// search to read. Binary files are left out: nobody expects to search them.
func OversizedFiles(files map[string]File) []LargeFile {
	var found []LargeFile
	for name, entry := range files {
		if entry.Present && entry.Size > MaxFileSize && !BinaryExtension(name) {
			found = append(found, LargeFile{Name: name, Size: entry.Size})
		}
	}
	slices.SortFunc(found, func(a, b LargeFile) int {
		if a.Size != b.Size {
			return cmp.Compare(b.Size, a.Size)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return found
}

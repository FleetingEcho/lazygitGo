package flit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/flitindex"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Code search indexes are file-level trigram indexes (internal/flitindex). An
// index stores no positions, so it is a few percent of the size of the source,
// and it answers only which files may match. The shared matcher still finds
// every line and column, so jumping to a result behaves as it does without one.
const indexFile = "flit.idx"
const overlayLimit = 64 << 20

// ErrUnselective means the query names too little text to narrow the
// files down. The caller checks every indexed file instead.
var ErrUnselective = errors.New("query is not selective enough for the index")

// Live is an open index that follows its repository. Run applies the changes it
// is told of or notices itself.
//
// One writer owns a generation. Queries only hold mu while choosing candidates,
// never while reading source files. A pending write is itself a candidate.
type Live struct {
	// ListFiles lists the workspace's files, to notice new ones. It may be nil,
	// and is set before Run.
	ListFiles func() ([]string, error)
	// limit is this repository's source budget.
	limit          int64
	ctx            context.Context
	cancel         context.CancelFunc
	dir            string
	identity       os.FileInfo
	base           Manifest
	index          *flitindex.Index
	next           atomic.Pointer[Live]
	mu             sync.RWMutex
	queue          sync.Mutex
	pending        map[string]uint64
	revision       uint64
	delta          map[string]fileChange
	oversized      map[string]File
	large          map[string]*largeSearchFile
	largeSlot      chan struct{}
	largeChanged   chan struct{}
	largeWorkers   sync.WaitGroup
	largeLimit     int64
	memory, source int64
	saturated      bool
	damaged        atomic.Bool // the index file failed a checksum
	documents      int
	updated        time.Time
	wake           chan struct{}
	relist         bool
	degraded       bool
	rescan         bool
	files          map[string]bool
	nextPaths      []string
	pathsChanged   bool
	watchPaths     chan []string

	// After a search the files are compared with the index once more. See
	// verify.go. seen and unseen are guarded by queue.
	verify       chan struct{}
	seen         map[string]uint64 // files the last search read whatever the index said
	unseen       bool              // some other file changed since
	rerun        atomic.Bool       // the last search may lack results
	directories  map[string]int64
	awaitingList bool
}

type fileChange struct {
	Entry File
	Keys  []uint32
}

func (l *Live) Changed(name string, relist bool) {
	l.queue.Lock()
	if clean, ok := CleanPath(name); ok {
		l.revision++
		l.pending[clean] = l.revision
	}
	l.relist = l.relist || relist
	l.queue.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *Live) search(ctx context.Context, paths []string, o Options, limit int) ([]Match, error) {
	l.mu.RLock()
	if next := l.next.Load(); next != nil {
		l.mu.RUnlock()
		return next.search(ctx, paths, o, limit)
	}
	if l.ctx.Err() != nil || l.source > l.limit {
		l.mu.RUnlock()
		return nil, ErrIndexRequired
	}
	candidates, err := Candidates(ctx, l.index, o)
	all := errors.Is(err, ErrUnselective)
	if errors.Is(err, flitindex.ErrCorrupt) {
		// Read every file this time, and have the index built again.
		all = true
		l.damaged.Store(true)
		l.Changed("", false)
	}
	if err != nil && !all {
		l.mu.RUnlock()
		return nil, ErrIndexRequired
	}
	l.queue.Lock()
	pending := maps.Clone(l.pending)
	l.seen, l.unseen = pending, false
	l.queue.Unlock()
	var ordered []string
	var jobs []*largeSearchFile
	var scoped []string
	remaining := l.limit - l.source
	for _, job := range l.large {
		remaining -= job.stamp.Size
	}
	for _, path := range paths {
		name, ok := CleanPath(path)
		if !ok {
			continue
		}
		e, known := l.base.Files[name]
		if d, ok := l.delta[name]; ok {
			e, known = d.Entry, true
		}
		if !known && l.largeLimit > 0 && (o.Include != "" || o.File != "" || o.Folder != "") && o.PathIncluded(name) && !BinaryExtension(name) {
			scoped = append(scoped, name)
		}
		if known && e.Present && e.Size > MaxFileSize {
			if o.PathIncluded(name) {
				if job := l.large[name]; job != nil {
					jobs = append(jobs, job)
				} else if o.Rank != nil && !BinaryExtension(name) {
					o.Rank.LargeExcluded = true
				}
			}
			continue
		}
		if all || candidates[name] || pending[name] != 0 || !known || (e.Present && !e.Indexed) {
			ordered = append(ordered, path)
		}
	}
	l.mu.RUnlock()
	if o.Rank != nil && o.Rank.Preview != nil && limit == PageSize {
		o.Rank.Streaming = true
		o.Rank.prioritize(ordered, o)
		limit = AllResults
	}
	matches, err := scanFiles(ctx, l.base.Root, ordered, o, limit)
	// Explicit scopes may add Git-ignored logs. Never persist these private
	// files in the repository cache or add them to a later unscoped search.
	for _, name := range scoped {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		f, openErr := openLargeSource(l.base.Root, name)
		if openErr != nil {
			continue
		}
		st, statErr := f.Stat()
		f.Close()
		if statErr != nil || st.Size() <= MaxFileSize {
			continue
		}
		if st.Size() > l.largeLimit || st.Size() > remaining {
			if o.Rank != nil {
				o.Rank.LargeExcluded = true
			}
			continue
		}
		remaining -= st.Size()
		jobs = append(jobs, &largeSearchFile{name: name, stamp: largeStamp(st)})
	}
	if err != nil || len(jobs) == 0 || len(matches) >= limit {
		return matches, err
	}
	if o.Rank != nil && o.Rank.Streaming && o.Rank.Preview != nil && len(matches) > 0 && len(matches) <= PageSize {
		o.Rank.Preview(slices.Clone(matches))
	}
	extra, err := l.searchLarge(ctx, jobs, o, min(limit-len(matches), largeResultLimit+1))
	if len(extra) > largeResultLimit {
		extra = extra[:largeResultLimit]
		if o.Rank != nil {
			o.Rank.LargeTruncated = true
		}
	}
	return append(matches, extra...), err
}

func openLive(parent, ctx context.Context, dir, root string, paths, excluded []string) (*Live, error) {
	return openLiveWithLimit(parent, ctx, dir, root, paths, excluded, DefaultLargeLimit)
}

func openLiveWithLimit(parent, ctx context.Context, dir, root string, paths, excluded []string, largeLimit int64) (*Live, error) {
	m, err := LoadManifest(dir)
	if err != nil {
		return nil, err
	}
	resolved, err := ResolveRoot(root)
	if err != nil || m.Root != resolved || m.Version != ManifestVersion || m.Files == nil ||
		!slices.Equal(m.ExcludedDirectories, normalizeExclusions(excluded)) {
		return nil, ErrIndexRequired
	}
	identity, err := os.Stat(filepath.Join(dir, indexFile))
	if err != nil {
		return nil, err
	}
	index, err := flitindex.Open(filepath.Join(dir, indexFile))
	if err != nil {
		return nil, err
	}
	life, cancel := context.WithCancel(parent)
	l := &Live{
		ctx: life, cancel: cancel, dir: dir, largeLimit: largeLimit, identity: identity, base: m, index: index, limit: SourceLimitFor(resolved),
		documents: m.Documents, updated: m.Updated,
		pending: make(map[string]uint64), delta: make(map[string]fileChange),
		largeChanged: make(chan struct{}, 1), wake: make(chan struct{}, 1), watchPaths: make(chan []string, 1), verify: make(chan struct{}, 1),
	}
	l.files = l.members(paths)
	l.oversized = make(map[string]File)
	for name, entry := range m.Files {
		l.trackOversized(name, entry)
		if entry.Present && !skipsFile(name, entry.Size) {
			l.source += entry.Size
		}
	}
	l.restore()
	ready := make(chan struct{})
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				safego.Report(recovered)
				// The opening waits for ready, and the files are compared by
				// time from now on.
				select {
				case <-ready:
				default:
					close(ready)
				}
				l.watchFailed()
			}
		}()
		l.watch(paths, ready)
	}()
	<-ready
	// Inside WSL only the files that differ are worth visiting one by one.
	var current map[string]File
	if IsWSL(m.Root) {
		names := make([]string, 0, len(l.files))
		for name := range l.files {
			names = append(names, name)
		}
		if current, err = wslSearchStats(ctx, m.Root, names); err != nil {
			l.Close()
			return nil, err
		}
	}
	resolver := newPathResolver(l.base.Root)
	for name := range l.files {
		if ctx.Err() != nil || life.Err() != nil {
			l.Close()
			return nil, context.Canceled
		}
		if current != nil {
			now, old := current[name], l.entry(name)
			if now.Present == old.Present && now.Size == old.Size && now.ModTime == old.ModTime {
				continue
			}
		}
		l.refresh(resolver, name, false)
	}
	for name := range m.Files {
		if !l.files[name] && l.entry(name).Present {
			l.apply(name, fileChange{})
			l.updated = time.Now().UTC()
		}
	}
	for name, d := range l.delta {
		if !l.files[name] && d.Entry.Present {
			l.apply(name, fileChange{})
			l.updated = time.Now().UTC()
		}
	}
	if l.source > l.limit {
		l.Close()
		return nil, ErrSourceBudget
	}
	l.scheduleLarge()
	return l, nil
}

// Stop ends the index's work without waiting for it; Run then closes it.
func (l *Live) Stop() { l.cancel() }

func (l *Live) Stopped() bool { return l.ctx.Err() != nil }

// ReplaceWith stops l, whose searches next answers from now on.
func (l *Live) ReplaceWith(next *Live) {
	l.next.Store(next)
	l.cancel()
}

// OverBudget says the files have outgrown the source budget. It is for Run's
// notify.
func (l *Live) OverBudget() bool { return l.source > l.limit }

// TakeRerun reports, once, that the last search may lack results.
func (l *Live) TakeRerun() bool { return l.rerun.Swap(false) }

func (l *Live) Close() {
	l.cancel()
	l.mu.Lock()
	_ = l.index.Close()
	l.mu.Unlock()
	l.largeWorkers.Wait()
}

func (l *Live) entry(name string) File {
	if d, ok := l.delta[name]; ok {
		return d.Entry
	}
	return l.base.Files[name]
}

// refresh reads name again if it changed, or in any case when forced. resolver
// is shared by the files of one pass.
func (l *Live) refresh(resolver *pathResolver, name string, force bool) {
	filename, info, ok := resolver.resolve(name)
	var entry File
	if ok {
		if info != nil && info.Mode().IsRegular() {
			entry = File{Present: true, Size: info.Size(), ModTime: info.ModTime().UnixNano(), ChangeTime: ChangeTime(info)}
		}
	}
	old := l.entry(name)
	if !force && entry.Present == old.Present && entry.Size == old.Size && entry.ModTime == old.ModTime && entry.ChangeTime == old.ChangeTime {
		return
	}
	change := fileChange{Entry: entry}
	if !l.saturated && entry.Present && !skipsFile(name, entry.Size) {
		if data, ok := readFile(l.ctx, filename); ok && len(data) >= 3 {
			after, err := os.Stat(filename)
			if err == nil && after.Size() == entry.Size && after.ModTime().UnixNano() == entry.ModTime && ChangeTime(after) == entry.ChangeTime {
				change.Entry.Indexed = true
				change.Keys = flitindex.Prepare(data)
			}
		}
	}
	l.mu.Lock()
	l.apply(name, change)
	l.updated = time.Now().UTC()
	l.mu.Unlock()
	l.noteChange(name)
}

// Keep only oversized files here so a save never rescans the full manifest.
func (l *Live) trackOversized(name string, entry File) {
	if entry.Present && entry.Size > MaxFileSize && !BinaryExtension(name) {
		l.oversized[name] = entry
	} else {
		delete(l.oversized, name)
	}
}

// apply is called by the single writer, under mu once the index is published.
func (l *Live) apply(name string, d fileChange) {
	old := l.entry(name)
	l.trackOversized(name, d.Entry)
	if old.Indexed {
		l.documents--
	}
	if old.Present && !skipsFile(name, old.Size) {
		l.source -= old.Size
	}
	if d.Entry.Present && !skipsFile(name, d.Entry.Size) {
		l.source += d.Entry.Size
	}
	// Large checkouts can change thousands of files in a single batch.
	// Once the trigram budget is full, the normal unindexed-file complement
	// verifies further changes directly until the replacement base is ready.
	if l.memory+int64(len(d.Keys)-len(l.delta[name].Keys))*4 > overlayLimit {
		l.saturated = true
		d.Keys = nil
		d.Entry.Indexed = false
	}
	if d.Entry.Indexed {
		l.index.Apply(name, d.Keys)
		l.documents++
	} else {
		l.index.Remove(name)
	}
	l.memory += int64(len(d.Keys)-len(l.delta[name].Keys)) * 4
	l.delta[name] = d
}

func (l *Live) Info() Info {
	l.mu.RLock()
	defer l.mu.RUnlock()
	skipped := make(map[string]File)
	var large []LargeFile
	docs, size := l.documents, l.base.IndexBytes
	for name, entry := range l.oversized {
		indexing := false
		if job := l.large[name]; job != nil {
			select {
			case <-job.ready:
				if errors.Is(job.err, flitindex.ErrBinary) {
					continue
				}
				if job.err != nil {
					skipped[name] = entry
					continue
				}
				docs++
				size += job.blocks.DiskBytes()
			default:
				indexing = true
			}
			large = append(large, LargeFile{Name: name, Size: entry.Size, Indexing: indexing})
		} else {
			skipped[name] = entry
		}
	}
	slices.SortFunc(large, func(a, b LargeFile) int { return strings.Compare(a.Name, b.Name) })
	return Info{Status: StatusReady, Documents: docs, Large: large, Bytes: size, Updated: l.updated,
		Built: time.Duration(l.base.BuildMillis) * time.Millisecond, Skipped: OversizedFiles(skipped)}
}

// A cache snapshot contains only file stamps and trigram sets. Its generation
// and checksum must match before any records are applied.
type savedChanges struct {
	Generation time.Time
	Changes    map[string]fileChange
}

func (l *Live) restore() {
	data, err := os.ReadFile(filepath.Join(l.dir, "delta.idx"))
	if err != nil || len(data) < sha256.Size {
		return
	}
	sum := sha256.Sum256(data[sha256.Size:])
	if !bytes.Equal(sum[:], data[:sha256.Size]) {
		return
	}
	var snapshot savedChanges
	if gob.NewDecoder(bytes.NewReader(data[sha256.Size:])).Decode(&snapshot) != nil || !snapshot.Generation.Equal(l.base.Updated) {
		return
	}
	for name, d := range snapshot.Changes {
		l.apply(name, d)
	}
}

func (l *Live) persist() error {
	var data bytes.Buffer
	if err := gob.NewEncoder(&data).Encode(savedChanges{l.base.Updated, l.delta}); err != nil {
		return err
	}
	sum := sha256.Sum256(data.Bytes())
	unlock := Lock(l.dir)
	defer unlock()
	if err := l.ctx.Err(); err != nil {
		return err
	}
	// A compaction in another window may have replaced the base.
	info, err := os.Stat(filepath.Join(l.dir, indexFile))
	if err != nil {
		return err
	}
	if !os.SameFile(l.identity, info) {
		return nil
	}
	f, err := os.CreateTemp(l.dir, ".delta-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(sum[:]); err == nil {
		_, err = data.WriteTo(f)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(l.dir, "delta.idx"))
}

func Candidates(ctx context.Context, index *flitindex.Index, options Options) (map[string]bool, error) {
	var (
		query flitindex.Query
		err   error
	)
	if options.RegularExpr {
		query, err = flitindex.Regexp(options.regularPattern())
	} else {
		query = flitindex.Literal(options.Query)
	}
	if err != nil {
		return nil, err
	}
	if !query.Selective() {
		return nil, ErrUnselective
	}
	ids, all, err := index.Candidates(ctx, query)
	if err != nil {
		return nil, err
	}
	if all {
		return nil, ErrUnselective
	}
	candidates := make(map[string]bool, len(ids))
	for _, id := range ids {
		candidates[index.Name(id)] = true
	}
	return candidates, nil
}

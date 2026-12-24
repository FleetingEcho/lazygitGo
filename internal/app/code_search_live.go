package app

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
const codeSearchFlitFile = "flit.idx"
const flitOverlayLimit = 64 << 20

// errCodeSearchUnselective means the query names too little text to narrow the
// files down. The caller checks every indexed file instead.
var errCodeSearchUnselective = errors.New("query is not selective enough for the index")

// One writer owns a generation. Queries only hold mu while choosing candidates,
// never while reading source files. A pending write is itself a candidate.
type liveFlit struct {
	// limit is this repository's source budget.
	limit          int64
	ctx            context.Context
	cancel         context.CancelFunc
	dir            string
	identity       os.FileInfo
	base           codeSearchIndexManifest
	index          *flitindex.Index
	next           atomic.Pointer[liveFlit]
	mu             sync.RWMutex
	queue          sync.Mutex
	pending        map[string]uint64
	revision       uint64
	delta          map[string]flitChange
	oversized      map[string]codeSearchIndexFile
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
	// code_search_verify.go. seen and unseen are guarded by queue.
	verify       chan struct{}
	seen         map[string]uint64 // files the last search read whatever the index said
	unseen       bool              // some other file changed since
	rerun        atomic.Bool       // the last search may lack results
	directories  map[string]int64
	list         func() ([]string, error) // the workspace's files, or nil
	awaitingList bool
}

type flitChange struct {
	Entry codeSearchIndexFile
	Keys  []uint32
}

func (a *app) flitChanged(names ...string) {
	if len(names) == 0 {
		return
	}
	a.checkLanguageServerFiles(names...)
	if l := a.code.searchIndex.live; l != nil {
		for _, name := range names {
			l.mark(name, false)
		}
	} else if !a.code.searchIndex.busy {
		a.invalidateCodeSearchIndex()
	}
}

func (l *liveFlit) mark(name string, relist bool) {
	l.queue.Lock()
	if clean, ok := cleanWorkspaceSearchPath(name); ok {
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

func (l *liveFlit) search(ctx context.Context, paths []string, o workspaceSearchOptions, limit int) ([]workspaceSearchMatch, error) {
	l.mu.RLock()
	if next := l.next.Load(); next != nil {
		l.mu.RUnlock()
		return next.search(ctx, paths, o, limit)
	}
	if l.ctx.Err() != nil || l.source > l.limit {
		l.mu.RUnlock()
		return nil, errCodeSearchIndexRequired
	}
	candidates, err := flitCandidates(ctx, l.index, o)
	all := errors.Is(err, errCodeSearchUnselective)
	if errors.Is(err, flitindex.ErrCorrupt) {
		// Read every file this time, and have the index built again.
		all = true
		l.damaged.Store(true)
		l.mark("", false)
	}
	if err != nil && !all {
		l.mu.RUnlock()
		return nil, errCodeSearchIndexRequired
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
		name, ok := cleanWorkspaceSearchPath(path)
		if !ok {
			continue
		}
		e, known := l.base.Files[name]
		if d, ok := l.delta[name]; ok {
			e, known = d.Entry, true
		}
		if !known && l.largeLimit > 0 && (o.Include != "" || o.File != "" || o.Folder != "") && o.pathIncluded(name) && !workspaceSearchBinaryExtension(name) {
			scoped = append(scoped, name)
		}
		if known && e.Present && e.Size > workspaceSearchMaxFileSize {
			if o.pathIncluded(name) {
				if job := l.large[name]; job != nil {
					jobs = append(jobs, job)
				} else if o.rank != nil && !workspaceSearchBinaryExtension(name) {
					o.rank.largeExcluded = true
				}
			}
			continue
		}
		if all || candidates[name] || pending[name] != 0 || !known || (e.Present && !e.Indexed) {
			ordered = append(ordered, path)
		}
	}
	l.mu.RUnlock()
	if o.rank != nil && o.rank.preview != nil && limit == codeSearchPageSize {
		o.rank.streaming = true
		o.rank.prioritize(ordered, o)
		limit = codeSearchAllResults
	}
	matches, err := searchWorkspaceFilesGoWithOptions(ctx, l.base.Root, ordered, o, limit)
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
		if statErr != nil || st.Size() <= workspaceSearchMaxFileSize {
			continue
		}
		if st.Size() > l.largeLimit || st.Size() > remaining {
			if o.rank != nil {
				o.rank.largeExcluded = true
			}
			continue
		}
		remaining -= st.Size()
		jobs = append(jobs, &largeSearchFile{name: name, stamp: largeStamp(st)})
	}
	if err != nil || len(jobs) == 0 || len(matches) >= limit {
		return matches, err
	}
	if o.rank != nil && o.rank.streaming && o.rank.preview != nil && len(matches) > 0 && len(matches) <= codeSearchPageSize {
		o.rank.preview(slices.Clone(matches))
	}
	extra, err := l.searchLarge(ctx, jobs, o, min(limit-len(matches), largeResultLimit+1))
	if len(extra) > largeResultLimit {
		extra = extra[:largeResultLimit]
		if o.rank != nil {
			o.rank.largeTruncated = true
		}
	}
	return append(matches, extra...), err
}

func openLiveFlit(parent, ctx context.Context, dir, root string, paths, excluded []string) (*liveFlit, error) {
	return openLiveFlitWithLimit(parent, ctx, dir, root, paths, excluded, largeLimitBytes(0))
}

func openLiveFlitWithLimit(parent, ctx context.Context, dir, root string, paths, excluded []string, largeLimit int64) (*liveFlit, error) {
	m, err := loadCodeSearchIndexManifest(dir)
	if err != nil {
		return nil, err
	}
	resolved, err := resolvedCodeSearchIndexRoot(root)
	if err != nil || m.Root != resolved || m.Version != codeSearchIndexVersion || m.Files == nil ||
		!slices.Equal(m.ExcludedDirectories, normalizeCodeSearchIndexExclusions(excluded)) {
		return nil, errCodeSearchIndexRequired
	}
	identity, err := os.Stat(filepath.Join(dir, codeSearchFlitFile))
	if err != nil {
		return nil, err
	}
	index, err := flitindex.Open(filepath.Join(dir, codeSearchFlitFile))
	if err != nil {
		return nil, err
	}
	life, cancel := context.WithCancel(parent)
	l := &liveFlit{
		ctx: life, cancel: cancel, dir: dir, largeLimit: largeLimit, identity: identity, base: m, index: index, limit: codeSearchIndexLimitFor(resolved),
		documents: m.Documents, updated: m.Updated,
		pending: make(map[string]uint64), delta: make(map[string]flitChange),
		largeChanged: make(chan struct{}, 1), wake: make(chan struct{}, 1), watchPaths: make(chan []string, 1), verify: make(chan struct{}, 1),
	}
	l.files = l.members(paths)
	l.oversized = make(map[string]codeSearchIndexFile)
	for name, entry := range m.Files {
		l.trackOversized(name, entry)
		if entry.Present && !codeSearchIndexSkipsFile(name, entry.Size) {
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
	var current map[string]codeSearchIndexFile
	if isWSLSearchRoot(m.Root) {
		names := make([]string, 0, len(l.files))
		for name := range l.files {
			names = append(names, name)
		}
		if current, err = wslSearchStats(ctx, m.Root, names); err != nil {
			l.close()
			return nil, err
		}
	}
	resolver := newSearchPathResolver(l.base.Root)
	for name := range l.files {
		if ctx.Err() != nil || life.Err() != nil {
			l.close()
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
			l.apply(name, flitChange{})
			l.updated = time.Now().UTC()
		}
	}
	for name, d := range l.delta {
		if !l.files[name] && d.Entry.Present {
			l.apply(name, flitChange{})
			l.updated = time.Now().UTC()
		}
	}
	if l.source > l.limit {
		l.close()
		return nil, errCodeSearchIndexSourceBudget
	}
	l.scheduleLarge()
	return l, nil
}

func (l *liveFlit) close() {
	l.cancel()
	l.mu.Lock()
	_ = l.index.Close()
	l.mu.Unlock()
	l.largeWorkers.Wait()
}

func (l *liveFlit) entry(name string) codeSearchIndexFile {
	if d, ok := l.delta[name]; ok {
		return d.Entry
	}
	return l.base.Files[name]
}

// refresh reads name again if it changed, or in any case when forced. resolver
// is shared by the files of one pass.
func (l *liveFlit) refresh(resolver *searchPathResolver, name string, force bool) {
	filename, info, ok := resolver.resolve(name)
	var entry codeSearchIndexFile
	if ok {
		if info != nil && info.Mode().IsRegular() {
			entry = codeSearchIndexFile{Present: true, Size: info.Size(), ModTime: info.ModTime().UnixNano(), ChangeTime: searchChangeTime(info)}
		}
	}
	old := l.entry(name)
	if !force && entry.Present == old.Present && entry.Size == old.Size && entry.ModTime == old.ModTime && entry.ChangeTime == old.ChangeTime {
		return
	}
	change := flitChange{Entry: entry}
	if !l.saturated && entry.Present && !codeSearchIndexSkipsFile(name, entry.Size) {
		if data, ok := readWorkspaceSearchFile(l.ctx, filename); ok && len(data) >= 3 {
			after, err := os.Stat(filename)
			if err == nil && after.Size() == entry.Size && after.ModTime().UnixNano() == entry.ModTime && searchChangeTime(after) == entry.ChangeTime {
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
func (l *liveFlit) trackOversized(name string, entry codeSearchIndexFile) {
	if entry.Present && entry.Size > workspaceSearchMaxFileSize && !workspaceSearchBinaryExtension(name) {
		l.oversized[name] = entry
	} else {
		delete(l.oversized, name)
	}
}

// apply is called by the single writer, under mu once the index is published.
func (l *liveFlit) apply(name string, d flitChange) {
	old := l.entry(name)
	l.trackOversized(name, d.Entry)
	if old.Indexed {
		l.documents--
	}
	if old.Present && !codeSearchIndexSkipsFile(name, old.Size) {
		l.source -= old.Size
	}
	if d.Entry.Present && !codeSearchIndexSkipsFile(name, d.Entry.Size) {
		l.source += d.Entry.Size
	}
	// Large checkouts can change thousands of files in a single batch.
	// Once the trigram budget is full, the normal unindexed-file complement
	// verifies further changes directly until the replacement base is ready.
	if l.memory+int64(len(d.Keys)-len(l.delta[name].Keys))*4 > flitOverlayLimit {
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

func (l *liveFlit) info() codeSearchIndexInfo {
	l.mu.RLock()
	defer l.mu.RUnlock()
	skipped := make(map[string]codeSearchIndexFile)
	var large []string
	docs, size := l.documents, l.base.IndexBytes
	for name, entry := range l.oversized {
		suffix := ""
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
				suffix = " …"
			}
			large = append(large, name+" ("+formatRemoteTransferBytes(entry.Size)+")"+suffix)
		} else {
			skipped[name] = entry
		}
	}
	slices.Sort(large)
	return codeSearchIndexInfo{status: codeSearchIndexReady, documents: docs, largeFiles: strings.Join(large, "\n"), bytes: size, updated: l.updated,
		built: time.Duration(l.base.BuildMillis) * time.Millisecond, oversized: strings.Join(codeSearchOversizedFiles(codeSearchIndexManifest{Files: skipped}), "\n")}
}

// A cache snapshot contains only file stamps and trigram sets. Its generation
// and checksum must match before any records are applied.
type flitSnapshot struct {
	Generation time.Time
	Changes    map[string]flitChange
}

func (l *liveFlit) restore() {
	data, err := os.ReadFile(filepath.Join(l.dir, "delta.idx"))
	if err != nil || len(data) < sha256.Size {
		return
	}
	sum := sha256.Sum256(data[sha256.Size:])
	if !bytes.Equal(sum[:], data[:sha256.Size]) {
		return
	}
	var snapshot flitSnapshot
	if gob.NewDecoder(bytes.NewReader(data[sha256.Size:])).Decode(&snapshot) != nil || !snapshot.Generation.Equal(l.base.Updated) {
		return
	}
	for name, d := range snapshot.Changes {
		l.apply(name, d)
	}
}

func (l *liveFlit) persist() error {
	var data bytes.Buffer
	if err := gob.NewEncoder(&data).Encode(flitSnapshot{l.base.Updated, l.delta}); err != nil {
		return err
	}
	sum := sha256.Sum256(data.Bytes())
	unlock := lockCodeSearchIndex(l.dir)
	defer unlock()
	if err := l.ctx.Err(); err != nil {
		return err
	}
	// A compaction in another window may have replaced the base.
	info, err := os.Stat(filepath.Join(l.dir, codeSearchFlitFile))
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

func (a *app) runLiveFlit(l *liveFlit) {
	defer a.recoverBackground()
	l.run(func(relist, compact bool) {
		info := l.info()
		over := l.source > l.limit
		a.updateChanged(func() bool {
			state := &a.code.searchIndex
			if state.live != l || l.ctx.Err() != nil {
				return false
			}
			state.updated = info.updated
			state.documents = info.documents
			state.bytes = info.bytes
			state.oversized = info.oversized
			state.largeFiles = info.largeFiles
			if l.rerun.Swap(false) {
				a.recheckCodeSearch()
			}
			if relist {
				a.requestCodeFiles()
			}
			if (compact || over) && !state.busy && !state.rebuildScheduled {
				state.compact = compact
				state.requested = false
				a.ensureCodeSearchIndex()
			}
			return a.workspaceTab == sectionCode
		})
	})
}

func flitCandidates(ctx context.Context, index *flitindex.Index, options workspaceSearchOptions) (map[string]bool, error) {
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
		return nil, errCodeSearchUnselective
	}
	ids, all, err := index.Candidates(ctx, query)
	if err != nil {
		return nil, err
	}
	if all {
		return nil, errCodeSearchUnselective
	}
	candidates := make(map[string]bool, len(ids))
	for _, id := range ids {
		candidates[index.Name(id)] = true
	}
	return candidates, nil
}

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

	"github.com/FleetingEcho/lazygitGo/internal/trigindex"
)

// Code search indexes are file-level trigram indexes (internal/trigindex). An
// index stores no positions, so it is a few percent of the size of the source,
// and it answers only which files may match. The shared matcher still finds
// every line and column, so jumping to a result behaves as it does without one.
const codeSearchTrigramFile = "trigram.idx"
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
	index          *trigindex.Index
	next           atomic.Pointer[liveFlit]
	mu             sync.RWMutex
	queue          sync.Mutex
	pending        map[string]uint64
	revision       uint64
	delta          map[string]flitChange
	memory, source int64
	saturated      bool
	documents      int
	updated        time.Time
	wake           chan struct{}
	relist         bool
	degraded       bool
	files          map[string]bool
	nextPaths      []string
	pathsChanged   bool
	watchPaths     chan []string
}

type flitChange struct {
	Entry codeSearchIndexFile
	Keys  []uint32
}

func (a *app) flitChanged(names ...string) {
	if len(names) == 0 {
		return
	}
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
	if err != nil && !all {
		l.mu.RUnlock()
		return nil, errCodeSearchIndexRequired
	}
	l.queue.Lock()
	pending := maps.Clone(l.pending)
	l.queue.Unlock()
	var ordered []string
	for _, path := range paths {
		name, ok := cleanWorkspaceSearchPath(path)
		if !ok {
			continue
		}
		e, known := l.base.Files[name]
		if d, ok := l.delta[name]; ok {
			e, known = d.Entry, true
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
	return searchWorkspaceFilesGoWithOptions(ctx, l.base.Root, ordered, o, limit)
}

func openLiveFlit(parent, ctx context.Context, dir, root string, paths, excluded []string) (*liveFlit, error) {
	m, err := loadCodeSearchIndexManifest(dir)
	if err != nil {
		return nil, err
	}
	resolved, err := resolvedCodeSearchIndexRoot(root)
	if err != nil || m.Root != resolved || m.Version != codeSearchIndexVersion || m.Files == nil ||
		!slices.Equal(m.ExcludedDirectories, normalizeCodeSearchIndexExclusions(excluded)) {
		return nil, errCodeSearchIndexRequired
	}
	identity, err := os.Stat(filepath.Join(dir, codeSearchTrigramFile))
	if err != nil {
		return nil, err
	}
	index, err := trigindex.Open(filepath.Join(dir, codeSearchTrigramFile))
	if err != nil {
		return nil, err
	}
	life, cancel := context.WithCancel(parent)
	l := &liveFlit{
		ctx: life, cancel: cancel, dir: dir, identity: identity, base: m, index: index, limit: codeSearchIndexLimitFor(resolved),
		documents: m.Documents, updated: m.Updated,
		pending: make(map[string]uint64), delta: make(map[string]flitChange),
		wake: make(chan struct{}, 1), watchPaths: make(chan []string, 1),
	}
	l.files = l.members(paths)
	// Include skipped binary files in the source budget just like the build preflight.
	for name, entry := range m.Files {
		if entry.Present && !codeSearchIndexSkipsFile(name, entry.Size) {
			l.source += entry.Size
		}
	}
	l.restore()
	ready := make(chan struct{})
	go l.watch(paths, ready)
	<-ready
	for name := range l.files {
		if ctx.Err() != nil || life.Err() != nil {
			l.close()
			return nil, context.Canceled
		}
		l.refresh(name, false)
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
	return l, nil
}

func (l *liveFlit) close() {
	l.cancel()
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.index.Close()
}

func (l *liveFlit) entry(name string) codeSearchIndexFile {
	if d, ok := l.delta[name]; ok {
		return d.Entry
	}
	return l.base.Files[name]
}

func (l *liveFlit) refresh(name string, force bool) {
	filename, ok := resolveWorkspaceSearchPath(l.base.Root, name)
	var entry codeSearchIndexFile
	if ok {
		if info, err := os.Stat(filename); err == nil && info.Mode().IsRegular() {
			entry = codeSearchIndexFile{Present: true, Size: info.Size(), ModTime: info.ModTime().UnixNano()}
		}
	}
	old := l.entry(name)
	if !force && entry.Present == old.Present && entry.Size == old.Size && entry.ModTime == old.ModTime {
		return
	}
	change := flitChange{Entry: entry}
	if !l.saturated && entry.Present && !codeSearchIndexSkipsFile(name, entry.Size) {
		if data, ok := readWorkspaceSearchFile(l.ctx, filename); ok && len(data) >= 3 {
			after, err := os.Stat(filename)
			if err == nil && after.Size() == entry.Size && after.ModTime().UnixNano() == entry.ModTime {
				change.Entry.Indexed = true
				change.Keys = trigindex.Prepare(data)
			}
		}
	}
	l.mu.Lock()
	l.apply(name, change)
	l.updated = time.Now().UTC()
	l.mu.Unlock()
}

// apply is called by the single writer, under mu once the index is published.
func (l *liveFlit) apply(name string, d flitChange) {
	old := l.entry(name)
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
	return codeSearchIndexInfo{status: codeSearchIndexReady, documents: l.documents, bytes: l.base.IndexBytes, updated: l.updated,
		built: time.Duration(l.base.BuildMillis) * time.Millisecond, oversized: strings.Join(codeSearchOversizedFiles(l.base), "\n")}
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
	info, err := os.Stat(filepath.Join(l.dir, codeSearchTrigramFile))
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

func flitCandidates(ctx context.Context, index *trigindex.Index, options workspaceSearchOptions) (map[string]bool, error) {
	if !options.CaseSensitive && !options.RegularExpr && !workspaceSearchASCII(options.Query) {
		return nil, errCodeSearchUnselective
	}
	var (
		query trigindex.Query
		err   error
	)
	if options.RegularExpr {
		pattern := options.Query
		if !options.CaseSensitive {
			pattern = "(?i)" + pattern
		}
		query, err = trigindex.Regexp("(?m)" + pattern)
	} else {
		query = trigindex.Literal(options.Query)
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

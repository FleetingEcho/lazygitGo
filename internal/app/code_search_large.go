package app

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/flitindex"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

const largeResultLimit = 10000
const largeCacheDir = "flit-large.idx"

// The regular index is published independently. A search only waits for
// large files inside its scope, after publishing any ordinary matches.
type largeSearchFile struct {
	name     string
	snapshot bool // synchronous disk query already owns the generation lock
	stamp    flitindex.BlockStamp
	ready    chan struct{}
	cancel   context.CancelFunc
	blocks   *flitindex.Blocks
	err      error
}

func largeStamp(info os.FileInfo) flitindex.BlockStamp {
	return flitindex.BlockStamp{Size: info.Size(), Modified: info.ModTime().UnixNano(), Changed: searchChangeTime(info)}
}

func largeLimitBytes(gib int) int64 {
	switch gib {
	case -1:
		return 0
	case 1:
		return 1 << 30
	}
	return 2 << 30
}

func (e codeSearchIndexFile) blockStamp() flitindex.BlockStamp {
	return flitindex.BlockStamp{Size: e.Size, Modified: e.ModTime, Changed: e.ChangeTime}
}

// A file's eligibility must be independent of the query and map iteration order.
func largeFileNames(entries map[string]codeSearchIndexFile, limit, remaining int64) []string {
	var names []string
	for name, e := range entries {
		if e.Present && e.Size > workspaceSearchMaxFileSize && e.Size <= limit && !workspaceSearchBinaryExtension(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	eligible := names[:0]
	for _, name := range names {
		size := entries[name].Size
		if size <= remaining {
			eligible = append(eligible, name)
			remaining -= size
		}
	}
	return eligible
}

// Non-live callers hold the repository lock throughout the query. Reuse
// on-disk block filters without starting a watcher or retaining the blocks.
func searchLargeSnapshot(ctx context.Context, m codeSearchIndexManifest, paths []string, o workspaceSearchOptions, limit int) ([]workspaceSearchMatch, error) {
	identity, err := os.Stat(filepath.Join(o.IndexDirectory, codeSearchFlitFile))
	if err != nil {
		return nil, err
	}
	l := liveFlit{ctx: ctx, dir: o.IndexDirectory, identity: identity, base: m}
	eligible := largeFileNames(m.Files, largeLimitBytes(0), codeSearchIndexLimitFor(m.Root)-m.SourceBytes)
	if len(eligible) == 0 {
		return nil, nil
	}
	var jobs []*largeSearchFile
	for _, path := range paths {
		name, ok := cleanWorkspaceSearchPath(path)
		if !ok || m.Files[name].Size <= workspaceSearchMaxFileSize {
			continue
		}
		if _, found := slices.BinarySearch(eligible, name); found && o.pathIncluded(name) {
			jobs = append(jobs, &largeSearchFile{name: name, snapshot: true, stamp: m.Files[name].blockStamp()})
		}
	}
	return l.searchLarge(ctx, jobs, o, min(limit, largeResultLimit))
}

// Called by the single index writer after a batch, never on the UI thread.
func (l *liveFlit) scheduleLarge() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ctx.Err() != nil || len(l.oversized) == 0 && len(l.large) == 0 {
		return
	}
	if l.largeSlot == nil {
		l.largeSlot = make(chan struct{}, 1)
	}
	next := make(map[string]*largeSearchFile)
	for _, name := range largeFileNames(l.oversized, l.largeLimit, l.limit-l.source) {
		stamp := l.oversized[name].blockStamp()
		if prev := l.large[name]; prev != nil && prev.stamp == stamp {
			next[name] = prev
			continue
		}
		ctx, cancel := context.WithCancel(l.ctx)
		job := &largeSearchFile{name: name, stamp: stamp, ready: make(chan struct{}), cancel: cancel}
		next[name] = job
		l.largeWorkers.Go(func() {
			defer func() {
				close(job.ready)
				select {
				case l.largeChanged <- struct{}{}:
				default:
				}
			}()
			// Runs before ready closes, so whoever waits for it sees the error.
			defer safego.Catch(&job.err)
			select {
			case <-ctx.Done():
				job.err = ctx.Err()
				return
			case l.largeSlot <- struct{}{}:
			}
			defer func() { <-l.largeSlot }()
			job.blocks, job.err = l.buildLarge(ctx, job)
		})
	}
	for name, job := range l.large {
		if next[name] != job {
			job.cancel()
		}
	}
	// A rotated or truncated file no longer owns its old cache entry.
	var retired []string
	for name := range l.large {
		if next[name] == nil {
			retired = append(retired, name)
		}
	}
	l.large = next
	if len(retired) > 0 {
		l.largeWorkers.Go(func() {
			defer safego.Recover()
			unlock := lockCodeSearchIndex(l.dir)
			defer unlock()
			current, err := os.Stat(filepath.Join(l.dir, codeSearchFlitFile))
			if l.ctx.Err() != nil || err != nil || !os.SameFile(l.identity, current) {
				return
			}
			for _, name := range retired {
				l.mu.RLock()
				active := l.large[name] != nil
				l.mu.RUnlock()
				if !active {
					_ = os.Remove(filepath.Join(l.dir, largeCacheDir, largeCacheName(name)))
				}
			}
		})
	}
}

func largeCacheName(name string) string { return fmt.Sprintf("%x.idx", sha256.Sum256([]byte(name))) }

func openLargeSource(root, name string) (*os.File, error) {
	path, ok := resolveWorkspaceSearchPath(root, name)
	if !ok || path != filepath.Join(root, filepath.FromSlash(name)) {
		return nil, os.ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, os.ErrInvalid
	}
	return f, nil
}

func (l *liveFlit) buildLarge(ctx context.Context, job *largeSearchFile) (*flitindex.Blocks, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := openLargeSource(l.base.Root, job.name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil || largeStamp(before) != job.stamp {
		return nil, errLargeChanged
	}
	if job.ready == nil && !job.snapshot {
		return flitindex.BuildBlocks(ctx, f, job.stamp, nil)
	}
	dir := filepath.Join(l.dir, largeCacheDir)
	path := filepath.Join(dir, largeCacheName(job.name))
	var old *flitindex.Blocks
	if cached, err := os.Open(path); err == nil {
		if st, err := cached.Stat(); err == nil {
			old, _ = flitindex.LoadBlocks(cached, st.Size())
		}
		cached.Close()
		if old != nil && old.Stamp == job.stamp {
			return old, nil
		}
	}
	blocks, err := flitindex.BuildBlocks(ctx, f, job.stamp, old)
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || largeStamp(after) != job.stamp {
		return nil, errLargeChanged
	}
	// Cache failure does not invalidate a verified in-memory index. Never
	// recreate a removed cache or publish into a newer generation.
	if !job.snapshot {
		unlock := lockCodeSearchIndex(l.dir)
		defer unlock()
	}
	current, err := os.Stat(filepath.Join(l.dir, codeSearchFlitFile))
	if ctx.Err() != nil || err != nil || !os.SameFile(l.identity, current) {
		return blocks, nil
	}
	if err = os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return blocks, nil
	}
	tmp, err := os.CreateTemp(dir, ".block-*")
	if err != nil {
		return blocks, nil
	}
	defer os.Remove(tmp.Name())
	err = blocks.Save(tmp)
	if tmp.Close() == nil && err == nil && ctx.Err() == nil {
		_ = os.Rename(tmp.Name(), path)
	}
	return blocks, nil
}

var errLargeChanged = errors.New("Large file changed. Search again.")

// Keep a byte offset for bounded read-only previews. The original line and
// column remain absolute, including on a multi-gigabyte single line.
type largeLocation struct {
	offset int64
	length int
	stamp  flitindex.BlockStamp
}

func (l *liveFlit) searchLarge(ctx context.Context, jobs []*largeSearchFile, o workspaceSearchOptions, limit int) ([]workspaceSearchMatch, error) {
	var out []workspaceSearchMatch
	var firstErr error
	for _, job := range jobs {
		if len(out) >= limit {
			break
		}
		if job.ready == nil {
			job.blocks, job.err = l.buildLarge(ctx, job)
		} else {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-l.ctx.Done():
				return nil, errCodeSearchIndexRequired
			case <-job.ready:
			}
		}
		if errors.Is(job.err, flitindex.ErrBinary) {
			continue
		}
		if job.err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", job.name, job.err)
			}
			continue
		}
		hits, err := job.search(ctx, l.base.Root, o, limit-len(out))
		out = append(out, hits...)
		if job.ready == nil {
			job.blocks = nil
		}
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", job.name, err)
		}
	}
	return out, firstErr
}

func (job *largeSearchFile) search(ctx context.Context, root string, o workspaceSearchOptions, limit int) ([]workspaceSearchMatch, error) {
	f, err := openLargeSource(root, job.name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	stable := func() bool { info, err := f.Stat(); return err == nil && largeStamp(info) == job.stamp }
	if !stable() {
		return nil, errLargeChanged
	}
	var hits []workspaceSearchMatch
	var incomplete error
	add := func(number, column int, offset int64, line string, start, end int) {
		hits = append(hits, workspaceSearchMatch{Path: job.name, Line: number, Column: column + start, Text: workspaceSearchSnippet(line, start),
			large: &largeLocation{offset: offset + int64(start), length: end - start, stamp: job.stamp}})
	}
	if o.RegularExpr {
		// Arbitrary Go regexps can depend on both ends of the line. Never run
		// them on artificial block boundaries or report a partial line as complete.
		re, err := o.regularExpression()
		if err != nil {
			return nil, err
		}
		needles, _ := searchLineNeedles(o)
		var folded []byte
		reader := bufio.NewReaderSize(nil, flitindex.BlockSize+2)
		// read visits the lines that start from offset on and before stop.
		read := func(number int, offset, stop int64) (int, int64, error) {
			reader.Reset(io.NewSectionReader(f, offset, job.stamp.Size-offset))
			for ; offset < stop && len(hits) < limit; number++ {
				if ctx.Err() != nil {
					return number, offset, ctx.Err()
				}
				raw, readErr := reader.ReadSlice('\n')
				if errors.Is(readErr, bufio.ErrBufferFull) || len(bytes.TrimSuffix(bytes.TrimSuffix(raw, []byte{'\n'}), []byte{'\r'})) > flitindex.BlockSize {
					incomplete = errors.New("Regular expressions require lines up to 1 MiB in large files. Try literal search.")
					for {
						offset += int64(len(raw))
						if readErr != bufio.ErrBufferFull {
							break
						}
						if ctx.Err() != nil {
							return number, offset, ctx.Err()
						}
						raw, readErr = reader.ReadSlice('\n')
					}
					if readErr != nil && readErr != io.EOF {
						return number, offset, readErr
					}
					continue
				}
				if readErr != nil && readErr != io.EOF {
					return number, offset, readErr
				}
				if len(raw) == 0 {
					break
				}
				wanted := len(needles) == 0
				if !wanted {
					folded, _ = foldSearchText(raw, needles, folded)
					for _, needle := range needles {
						if wanted = bytes.Contains(folded, []byte(needle)); wanted {
							break
						}
					}
				}
				if wanted {
					line := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
					visitWorkspaceMatches(ctx, line, o, re, limit-len(hits), func(start, end int, _ []int) { add(number, 1, offset, line, start, end) })
				}
				offset += int64(len(raw))
			}
			return number, offset, nil
		}
		number, offset := 1, int64(0)
		if len(needles) == 0 {
			if _, _, err = read(number, offset, job.stamp.Size); err != nil {
				return nil, err
			}
		}
		// Read only the lines that reach into a block where a needle can start.
		for i := 0; len(needles) > 0 && i < job.blocks.Len() && len(hits) < limit; i++ {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if !slices.ContainsFunc(needles, func(needle string) bool { return job.blocks.MayContain(i, needle) }) {
				continue
			}
			line, column := job.blocks.Location(i)
			if start := int64(i)*flitindex.BlockSize - int64(column-1); start > offset {
				number, offset = line, start
			}
			if number, offset, err = read(number, offset, min(job.stamp.Size, int64(i+1)*flitindex.BlockSize)); err != nil {
				return nil, err
			}
		}
	} else {
		if len(o.Query) > workspaceSearchMaxArgumentSize {
			return nil, errors.New("Large file search terms are limited to 16 KiB.")
		}
		// Each match belongs to the block containing its first byte. A Unicode
		// fold can expand one query rune to four bytes. Read context on both ends.
		const padding = workspaceSearchMaxText * utf8.UTFMax
		var buf []byte
		var consumed int64
		for i := 0; i < job.blocks.Len() && len(hits) < limit; i++ {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if !job.blocks.MayContain(i, o.Query) {
				continue
			}
			if buf == nil {
				buf = make([]byte, flitindex.BlockSize+2*padding+4*len(o.Query))
			}
			off := int64(i) * flitindex.BlockSize
			left := min(int64(padding), off)
			data := buf[:min(int64(len(buf))-padding+left, job.stamp.Size-off+left)]
			if _, err := f.ReadAt(data, off-left); err != nil {
				return nil, err
			}
			number, col := job.blocks.Location(i)
			boundary := min(job.stamp.Size, off+flitindex.BlockSize)
			for pos := int(left); off+int64(pos)-left < boundary && len(hits) < limit; {
				base := off + int64(pos) - left
				raw, _, _ := bytes.Cut(data[pos:], []byte{'\n'})
				skip := int(max(int64(0), consumed-base))
				if pos == int(left) && left > 0 && skip == 0 {
					for skip < len(raw) && skip < 3 && !utf8.RuneStart(raw[skip]) {
						skip++
					}
				}
				end := len(raw)
				if end > 0 && raw[end-1] == '\r' {
					end--
				}
				if pos+len(raw) == len(data) && off-left+int64(len(data)) < job.stamp.Size {
					for n := 0; n < 3 && end > 0; n++ {
						_, width := utf8.DecodeLastRune(raw[:end])
						if width != 1 || raw[end-1] < 128 {
							break
						}
						end--
					}
				}
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if skip < end {
					line := string(raw[skip:end])
					remaining := limit - len(hits)
					if o.WholeWord && pos+skip > 0 {
						remaining++
					}
					visitWorkspaceMatches(ctx, line, o, nil, remaining, func(start, finish int, _ []int) {
						if len(hits) >= limit {
							return
						}
						at := base + int64(skip+start)
						if at >= boundary {
							return
						}
						if start == 0 && o.WholeWord && pos+skip > 0 {
							r, _ := utf8.DecodeLastRune(data[:pos+skip])
							if workspaceSearchWordRune(r) {
								return
							}
						}
						add(number, col+skip, base+int64(skip), line, start, finish)
						consumed = base + int64(skip+finish)
					})
				}
				pos += len(raw) + 1
				number++
				col = 1
			}
		}
	}
	if !stable() {
		return nil, errLargeChanged
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return hits, incomplete
}

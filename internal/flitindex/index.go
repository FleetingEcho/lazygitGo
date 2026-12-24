package flitindex

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math/bits"
	"slices"
	"sort"
	"sync"
)

// ErrCorrupt reports an index file that fails its structural checks.
var ErrCorrupt = errors.New("flitindex: corrupt index")

// list is where one posting list lies. The offset is in halves to keep the
// struct at 20 bytes: a large repository has about a million of them.
type list struct {
	key, meta, sum uint32
	low, high      uint32
}

func (l list) offset() int64 { return int64(l.high)<<32 | int64(l.low) }
func (l list) enc() uint32   { return l.meta >> metaShift }
func (l list) size() int     { return int(l.meta & maxList) }

// Index is a read-only index plus an in-memory overlay for changed files.
// It is safe for concurrent use.
type Index struct {
	file    io.ReaderAt
	closer  io.Closer
	ranks   ranks
	count   int
	offsets []uint32
	blob    []byte
	sampled []list
	short   []list

	mu      sync.RWMutex
	names   []string       // names appended by Update
	byName  map[string]int // name to id, built on first Update
	overlay map[uint32][]uint32
}

// Open opens the index file at path. The file is not read beyond its header.
func Open(path string) (*Index, error) {
	f, err := openIndexFile(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	x, err := OpenReader(f, info.Size())
	if err != nil {
		f.Close()
		return nil, err
	}
	x.closer = f
	return x, nil
}

// OpenReader opens an index held in src, which is size bytes long.
func OpenReader(src io.ReaderAt, size int64) (*Index, error) {
	const fixed = 4 + 4*4
	head := make([]byte, fixed)
	if _, err := src.ReadAt(head, 0); err != nil || string(head[:4]) != magic {
		return nil, ErrCorrupt
	}
	u := func(i int) int { return int(binary.LittleEndian.Uint32(head[4+4*i:])) }
	docs, nSampled, nShort, blobLen := u(0), u(1), u(2), u(3)
	body := int64(len(ranks{})) + 4*int64(docs+1) + int64(blobLen) + entryBytes*(int64(nSampled)+int64(nShort)) + 4
	if docs < 0 || blobLen < 0 || body < 0 || fixed+body > size {
		return nil, ErrCorrupt
	}
	rest := make([]byte, body)
	if _, err := src.ReadAt(rest, fixed); err != nil {
		return nil, ErrCorrupt
	}
	sum := crc32.ChecksumIEEE(head)
	sum = crc32.Update(sum, crc32.IEEETable, rest[:len(rest)-4])
	if sum != binary.LittleEndian.Uint32(rest[len(rest)-4:]) {
		return nil, ErrCorrupt
	}
	x := &Index{file: src, count: docs, overlay: map[uint32][]uint32{}}
	p := copy(x.ranks[:], rest)
	x.offsets = make([]uint32, docs+1)
	for i := range x.offsets {
		x.offsets[i] = binary.LittleEndian.Uint32(rest[p:])
		p += 4
	}
	x.blob = rest[p : p+blobLen]
	p += blobLen
	if x.offsets[docs] != uint32(blobLen) {
		return nil, ErrCorrupt
	}
	offset := fixed + body
	read := func(n int) []list {
		out := make([]list, n)
		for i := range out {
			out[i] = list{key: binary.LittleEndian.Uint32(rest[p:]), meta: binary.LittleEndian.Uint32(rest[p+4:]),
				sum: binary.LittleEndian.Uint32(rest[p+8:]), low: uint32(offset), high: uint32(offset >> 32)}
			p += entryBytes
			if i > 0 && out[i].key <= out[i-1].key {
				offset = -1
			}
			if offset >= 0 {
				offset += int64(out[i].size())
			}
		}
		return out
	}
	x.sampled = read(nSampled)
	x.short = read(nShort)
	if offset != size {
		return nil, ErrCorrupt
	}
	return x, nil
}

// Close releases the file opened by Open.
func (x *Index) Close() error {
	if x.closer == nil {
		return nil
	}
	return x.closer.Close()
}

// Len returns the number of documents, including ones added by Update.
func (x *Index) Len() int {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.count + len(x.names)
}

// Name returns the path of document id.
func (x *Index) Name(id uint32) string {
	if int(id) < x.count {
		return string(x.blob[x.offsets[id]:x.offsets[id+1]])
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.names[int(id)-x.count]
}

func find(lists []list, key uint32) (list, bool) {
	i := sort.Search(len(lists), func(i int) bool { return lists[i].key >= key })
	if i < len(lists) && lists[i].key == key {
		return lists[i], true
	}
	return list{}, false
}

// postings is a sorted id list or, for dense lists, a bitmap.
type postings struct {
	ids []uint32
	bm  []byte
}

func (x *Index) load(l list) (postings, error) {
	buf := make([]byte, l.size())
	if len(buf) > 0 {
		if _, err := x.file.ReadAt(buf, l.offset()); err != nil {
			return postings{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
		}
	}
	// A damaged list could still decode and silently lose files.
	if crc32.ChecksumIEEE(buf) != l.sum {
		return postings{}, ErrCorrupt
	}
	switch l.enc() {
	case encBitmap:
		return postings{bm: buf}, nil
	case encPacked:
		ids, ok := unpackIDs(buf)
		if !ok {
			return postings{}, ErrCorrupt
		}
		return postings{ids: ids}, nil
	}
	ids := make([]uint32, 0, len(buf)/2)
	var id uint64
	for len(buf) > 0 {
		d, n := binary.Uvarint(buf)
		if n <= 0 {
			return postings{}, ErrCorrupt
		}
		buf = buf[n:]
		id += d
		ids = append(ids, uint32(id))
	}
	return postings{ids: ids}, nil
}

func (p postings) expand() []uint32 {
	if p.bm == nil {
		return p.ids
	}
	var ids []uint32
	for i, c := range p.bm {
		for ; c != 0; c &= c - 1 {
			ids = append(ids, uint32(i*8+bits.TrailingZeros8(c)))
		}
	}
	return ids
}

func intersect(a []uint32, b postings) []uint32 {
	if b.bm != nil {
		return slices.DeleteFunc(slices.Clone(a), func(id uint32) bool {
			return int(id/8) >= len(b.bm) || b.bm[id/8]&(1<<(id%8)) == 0
		})
	}
	out := make([]uint32, 0, min(len(a), len(b.ids)))
	small, large := a, b.ids
	if len(small) > len(large) {
		small, large = large, small
	}
	for _, id := range small {
		// Gallop through the longer list so skewed sizes stay cheap.
		i, found := sort.Find(len(large), func(i int) int { return cmpUint(id, large[i]) })
		large = large[i:]
		if found {
			out = append(out, id)
		}
		if len(large) == 0 {
			break
		}
	}
	return out
}

func cmpUint(a, b uint32) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// set is the files that may match: every file, or a sorted id list.
type set struct {
	all bool
	ids []uint32
}

func (x *Index) lists(n *node) (lists []list, empty bool) {
	var keys []uint32
	collect := func(k uint32) { keys = append(keys, k) }
	if len(n.lit) >= window {
		forEachSelected([]byte(n.lit), &x.ranks, collect)
		slices.Sort(keys)
		for _, k := range slices.Compact(keys) {
			l, ok := find(x.sampled, k)
			if !ok {
				// No file selected this key, so no file contains the literal.
				return nil, true
			}
			if l.enc() != encUnselective {
				lists = append(lists, l)
			}
		}
		if len(lists) > 0 {
			return lists, false
		}
		// Every selected trigram is common, as in "unsigned". Together the
		// complete lists still rule out most files.
		keys = keys[:0]
	}
	forEachTrigram([]byte(n.lit), collect)
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		// A miss only means this trigram has no complete list.
		if l, ok := find(x.short, k); ok {
			lists = append(lists, l)
		}
	}
	return lists, false
}

func (x *Index) eval(ctx context.Context, n *node) (set, error) {
	if err := ctx.Err(); err != nil {
		return set{}, err
	}
	switch n.op {
	case opLit:
		ls, empty := x.lists(n)
		if empty {
			return set{}, nil
		}
		if len(ls) == 0 {
			return set{all: true}, nil
		}
		slices.SortFunc(ls, func(a, b list) int { return cmpUint(uint32(a.size()), uint32(b.size())) })
		var ids []uint32
		for i, l := range ls {
			if err := ctx.Err(); err != nil {
				return set{}, err
			}
			p, err := x.load(l)
			if err != nil {
				return set{}, err
			}
			if i == 0 {
				ids = p.expand()
			} else {
				ids = intersect(ids, p)
			}
			if len(ids) == 0 {
				break
			}
		}
		return set{ids: ids}, nil
	case opAnd:
		out := set{all: true}
		for _, k := range n.kids {
			s, err := x.eval(ctx, k)
			if err != nil {
				return set{}, err
			}
			switch {
			case s.all:
			case out.all:
				out = s
			default:
				out.ids = intersect(out.ids, postings{ids: s.ids})
			}
			if !out.all && len(out.ids) == 0 {
				break
			}
		}
		return out, nil
	case opOr:
		var ids []uint32
		for _, k := range n.kids {
			s, err := x.eval(ctx, k)
			if err != nil || s.all {
				return s, err
			}
			ids = append(ids, s.ids...)
		}
		slices.Sort(ids)
		return set{ids: slices.Compact(ids)}, nil
	}
	return set{all: true}, nil
}

// Candidates returns the ids of files that may contain a match, ascending.
// all is true when the query cannot narrow the files down, in which case ids
// is nil. Files changed through Update are judged by their own trigrams.
func (x *Index) Candidates(ctx context.Context, q Query) (ids []uint32, all bool, err error) {
	if q.root == nil {
		return nil, true, nil
	}
	s, err := x.eval(ctx, q.root)
	if err != nil || s.all {
		return nil, s.all, err
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	if len(x.overlay) == 0 {
		return s.ids, false, nil
	}
	ids = slices.DeleteFunc(s.ids, func(id uint32) bool { _, changed := x.overlay[id]; return changed })
	for id, trigrams := range x.overlay {
		if trigrams != nil && q.root.matches(trigrams) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, false, nil
}

// matches reports whether a file with this sorted trigram set satisfies n.
func (n *node) matches(trigrams []uint32) bool {
	switch n.op {
	case opLit:
		ok := true
		forEachTrigram([]byte(n.lit), func(k uint32) {
			if _, found := slices.BinarySearch(trigrams, k); !found {
				ok = false
			}
		})
		return ok
	case opAnd:
		for _, k := range n.kids {
			if !k.matches(trigrams) {
				return false
			}
		}
		return true
	case opOr:
		for _, k := range n.kids {
			if k.matches(trigrams) {
				return true
			}
		}
		return false
	}
	return true
}

// Update records new content for name, adding the file if it is unknown.
// The base index is untouched, so the overlay lives only as long as x does.
func (x *Index) Update(name string, content []byte) {
	x.Apply(name, Prepare(content))
}

// Prepare computes a sorted trigram set for a persistent overlay.
func Prepare(content []byte) []uint32 {
	set := map[uint32]struct{}{}
	add := func(k uint32) { set[k] = struct{}{} }
	forEachTrigram(content, add)
	if alt := asciiVariant(content); alt != nil {
		forEachTrigram(alt, add)
	}
	trigrams := make([]uint32, 0, len(set))
	for k := range set {
		trigrams = append(trigrams, k)
	}
	slices.Sort(trigrams)
	if trigrams == nil {
		trigrams = []uint32{}
	}
	return trigrams
}

// Apply takes ownership of the immutable slice returned by Prepare.
func (x *Index) Apply(name string, trigrams []uint32) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.overlay[x.idLocked(name, true)] = trigrams
}

// Remove drops name from every later answer.
func (x *Index) Remove(name string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if id := x.idLocked(name, false); id != ^uint32(0) {
		x.overlay[id] = nil
	}
}

func (x *Index) idLocked(name string, create bool) uint32 {
	if x.byName == nil {
		x.byName = make(map[string]int, x.count)
		for i := range x.count {
			x.byName[string(x.blob[x.offsets[i]:x.offsets[i+1]])] = i
		}
		for i, n := range x.names {
			x.byName[n] = x.count + i
		}
	}
	if id, ok := x.byName[name]; ok {
		return uint32(id)
	}
	if !create {
		return ^uint32(0)
	}
	x.names = append(x.names, name)
	x.byName[name] = x.count + len(x.names) - 1
	return uint32(x.count + len(x.names) - 1)
}

// Overlay returns how many files have been changed through Update or Remove.
func (x *Index) Overlay() int {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return len(x.overlay)
}

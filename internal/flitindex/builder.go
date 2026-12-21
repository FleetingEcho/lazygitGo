package flitindex

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"maps"
	"runtime"
	"slices"
	"sync"
)

const (
	magic = "FLT1"

	encVarint      = 0
	encBitmap      = 1
	encUnselective = 2
	encPacked      = 3
	metaShift      = 30
	maxList        = 1<<metaShift - 1

	// DefaultShortKeys is how many complete trigram lists serve short queries.
	DefaultShortKeys = 1024
)

// Options tunes a Builder. The zero value is usable.
type Options struct {
	// ShortKeys is the number of trigrams with complete lists. Zero selects
	// DefaultShortKeys and a negative value disables the short tier.
	ShortKeys int
	// Workers is the number of goroutines extracting trigrams.
	Workers int
}

type posting struct {
	count uint32
	last  uint32
	data  []byte
}

type job struct {
	id   uint32
	data []byte
}

// Builder builds an index from documents added in order. Train, when used,
// must run before the first Add so the rarity table and the short tier match
// the corpus. Without training the index is still correct, only less selective.
type Builder struct {
	opts   Options
	ranks  ranks
	scores map[uint32]int32

	seenBuckets []uint64
	touched     []uint32

	frozen   bool
	shortSet []uint64

	names []string
	jobs  chan job
	wg    sync.WaitGroup

	mu      sync.Mutex
	turn    *sync.Cond
	next    uint32
	sampled map[uint32]*posting
	short   map[uint32]*posting
	err     error
	done    bool
}

// NewBuilder returns an empty Builder.
func NewBuilder(opts Options) *Builder {
	if opts.ShortKeys == 0 {
		opts.ShortKeys = DefaultShortKeys
	}
	if opts.Workers <= 0 {
		opts.Workers = min(runtime.GOMAXPROCS(0), 8)
	}
	b := &Builder{opts: opts, scores: map[uint32]int32{}, sampled: map[uint32]*posting{}, short: map[uint32]*posting{}}
	b.turn = sync.NewCond(&b.mu)
	return b
}

func isWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// Train adds one sample document to the frequency statistics. It is ignored
// once documents have been added.
func (b *Builder) Train(content []byte) {
	if b.frozen {
		return
	}
	// Count the sample files that contain each bucket, not occurrences, so one
	// repetitive file cannot make a rare trigram look common.
	if b.seenBuckets == nil {
		b.seenBuckets = make([]uint64, rankBuckets/64)
	}
	touched := b.touched[:0]
	forEachTrigram(content, func(k uint32) {
		j := bucket(k)
		if m := uint64(1) << (j & 63); b.seenBuckets[j>>6]&m == 0 {
			b.seenBuckets[j>>6] |= m
			touched = append(touched, j)
			if b.ranks[j] < 255 {
				b.ranks[j]++
			}
		}
	})
	for _, j := range touched {
		b.seenBuckets[j>>6] = 0
	}
	b.touched = touched
	if b.opts.ShortKeys < 0 {
		return
	}
	seen := map[uint32]bool{}
	for start, i := 0, 0; i <= len(content); i++ {
		if i < len(content) && isWord(content[i]) {
			continue
		}
		if n := i - start; n >= 3 && n <= 6 {
			forEachTrigram(content[start:i], func(k uint32) {
				if !seen[k] {
					seen[k] = true
					b.scores[k]++
				}
			})
		}
		start = i + 1
	}
}

func (b *Builder) freeze() {
	b.frozen = true
	b.shortSet = make([]uint64, 1<<18)
	if b.opts.ShortKeys > 0 {
		keys := slices.SortedFunc(maps.Keys(b.scores), func(x, y uint32) int {
			return cmp.Or(cmp.Compare(b.scores[y], b.scores[x]), cmp.Compare(x, y))
		})
		for _, k := range keys[:min(len(keys), b.opts.ShortKeys)] {
			b.shortSet[k>>6] |= 1 << (k & 63)
		}
	}
	b.scores = nil
	b.jobs = make(chan job, b.opts.Workers*2)
	for range b.opts.Workers {
		b.wg.Go(b.work)
	}
}

// Add appends a document. The slice must not be modified afterwards.
func (b *Builder) Add(name string, content []byte) error {
	if b.done {
		return errors.New("flitindex: Add after Finish")
	}
	if !b.frozen {
		b.freeze()
	}
	b.mu.Lock()
	err := b.err
	b.mu.Unlock()
	if err != nil {
		return err
	}
	b.jobs <- job{uint32(len(b.names)), content}
	b.names = append(b.names, name)
	return nil
}

func (b *Builder) work() {
	seen := make([]uint64, 1<<18)
	seenShort := make([]uint64, 1<<18)
	var keys, shorts []uint32
	for j := range b.jobs {
		keys, shorts = keys[:0], shorts[:0]
		collect := func(data []byte) {
			forEachSelected(data, &b.ranks, func(k uint32) {
				if m := uint64(1) << (k & 63); seen[k>>6]&m == 0 {
					seen[k>>6] |= m
					keys = append(keys, k)
				}
			})
			forEachTrigram(data, func(k uint32) {
				m := uint64(1) << (k & 63)
				if b.shortSet[k>>6]&m != 0 && seenShort[k>>6]&m == 0 {
					seenShort[k>>6] |= m
					shorts = append(shorts, k)
				}
			})
		}
		collect(j.data)
		if alt := asciiVariant(j.data); alt != nil {
			collect(alt)
		}
		for _, k := range keys {
			seen[k>>6] = 0
		}
		for _, k := range shorts {
			seenShort[k>>6] = 0
		}
		b.mu.Lock()
		for b.next != j.id {
			b.turn.Wait()
		}
		add(b.sampled, keys, j.id)
		add(b.short, shorts, j.id)
		b.next++
		b.turn.Broadcast()
		b.mu.Unlock()
	}
}

func add(lists map[uint32]*posting, keys []uint32, id uint32) {
	for _, k := range keys {
		p := lists[k]
		if p == nil {
			p = &posting{}
			lists[k] = p
		}
		p.data = binary.AppendUvarint(p.data, uint64(id-p.last))
		p.count++
		p.last = id
	}
}

// Len returns the number of documents added so far.
func (b *Builder) Len() int { return len(b.names) }

type entry struct {
	key  uint32
	meta uint32
	data []byte
}

func (b *Builder) entries(lists map[uint32]*posting, dropCommon bool) []entry {
	n := len(b.names)
	bitmap := (n + 7) / 8
	limit := max(256, n/6)
	out := make([]entry, 0, len(lists))
	for _, k := range slices.Sorted(maps.Keys(lists)) {
		p := lists[k]
		switch {
		case dropCommon && int(p.count) > limit:
			out = append(out, entry{k, encUnselective << metaShift, nil})
		default:
			ids := decodeVarints(p.data, int(p.count))
			best, enc := p.data, uint32(encVarint)
			if packed := packIDs(ids); len(packed) < len(best) {
				best, enc = packed, encPacked
			}
			if bitmap < len(best) {
				bm := make([]byte, bitmap)
				for _, id := range ids {
					bm[id/8] |= 1 << (id % 8)
				}
				best, enc = bm, encBitmap
			}
			out = append(out, entry{k, uint32(len(best)) | enc<<metaShift, best})
		}
	}
	return out
}

// WriteTo finishes the build and writes the index. The Builder is unusable
// afterwards.
func (b *Builder) WriteTo(w io.Writer) (int64, error) {
	if b.done {
		return 0, errors.New("flitindex: Finish called twice")
	}
	b.done = true
	if !b.frozen {
		b.freeze()
	}
	close(b.jobs)
	b.wg.Wait()
	sampled, short := b.entries(b.sampled, true), b.entries(b.short, false)
	b.sampled, b.short = nil, nil

	var blob []byte
	offsets := make([]uint32, 0, len(b.names)+1)
	for _, name := range b.names {
		offsets = append(offsets, uint32(len(blob)))
		blob = append(blob, name...)
	}
	offsets = append(offsets, uint32(len(blob)))

	var head []byte
	head = append(head, magic...)
	for _, v := range []int{len(b.names), len(sampled), len(short), len(blob)} {
		head = binary.LittleEndian.AppendUint32(head, uint32(v))
	}
	head = append(head, b.ranks[:]...)
	for _, o := range offsets {
		head = binary.LittleEndian.AppendUint32(head, o)
	}
	head = append(head, blob...)
	for _, e := range slices.Concat(sampled, short) {
		head = binary.LittleEndian.AppendUint32(head, e.key)
		head = binary.LittleEndian.AppendUint32(head, e.meta)
	}
	head = binary.LittleEndian.AppendUint32(head, crc32.ChecksumIEEE(head))

	out := bufio.NewWriterSize(w, 1<<20)
	total := int64(len(head))
	if _, err := out.Write(head); err != nil {
		return 0, err
	}
	for _, e := range slices.Concat(sampled, short) {
		n, err := out.Write(e.data)
		total += int64(n)
		if err != nil {
			return total, err
		}
	}
	return total, out.Flush()
}

func decodeVarints(data []byte, count int) []uint32 {
	ids := make([]uint32, 0, count)
	var id uint64
	for len(data) > 0 {
		d, w := binary.Uvarint(data)
		data = data[w:]
		id += d
		ids = append(ids, uint32(id))
	}
	return ids
}

package flitindex

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"maps"
	"runtime"
	"slices"
	"sync"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

const (
	magic = "FLT2"

	encVarint      = 0
	encBitmap      = 1
	encUnselective = 2
	encPacked      = 3
	metaShift      = 30
	maxList        = 1<<metaShift - 1

	// entryBytes is a list's key, its size and encoding, and its checksum.
	entryBytes = 12

	// DefaultShortKeys is how many complete trigram lists serve short queries.
	DefaultShortKeys = 8192
)

// Options tunes a Builder. The zero value is usable.
type Options struct {
	// ShortKeys is the number of trigrams with complete lists, plus up to half
	// as many for text that is not ASCII. Zero selects DefaultShortKeys and a
	// negative value disables the short tier.
	ShortKeys int
	// Workers is the number of goroutines extracting trigrams.
	Workers int
	// SpillBytes is roughly how much stays in memory before it moves to a
	// temporary file. Zero selects DefaultSpillBytes.
	SpillBytes int
	// TempDir is where that file goes; empty is the system's.
	TempDir string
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
	// wide counts trigrams of text that is not ASCII. They have their own share
	// of the short tier, or a few translated files would never earn a place.
	wide map[uint32]int32
	// long counts trigrams of longer words, for the places a small repository's
	// short words leave free.
	long map[uint32]int32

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
	// held estimates what the maps take; spill is where earlier runs went.
	held  int
	spill *scratch
	runs  []run
}

// NewBuilder returns an empty Builder.
func NewBuilder(opts Options) *Builder {
	if opts.ShortKeys == 0 {
		opts.ShortKeys = DefaultShortKeys
	}
	if opts.Workers <= 0 {
		opts.Workers = min(runtime.GOMAXPROCS(0), 8)
	}
	if opts.SpillBytes <= 0 {
		opts.SpillBytes = DefaultSpillBytes
	}
	b := &Builder{opts: opts, scores: map[uint32]int32{}, wide: map[uint32]int32{}, long: map[uint32]int32{}, sampled: map[uint32]*posting{}, short: map[uint32]*posting{}}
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
	seen, seenLong := map[uint32]bool{}, map[uint32]bool{}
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
		} else if n > 6 && n <= 32 {
			forEachTrigram(content[start:i], func(k uint32) {
				if !seenLong[k] {
					seenLong[k] = true
					b.long[k]++
				}
			})
		}
		start = i + 1
	}
	// Starting at each character makes one Chinese character one key.
	for i := 0; i+3 <= len(content); i++ {
		if !utf8.RuneStart(content[i]) || content[i] < utf8.RuneSelf || content[i+1] < utf8.RuneSelf || content[i+2] < utf8.RuneSelf {
			continue
		}
		if k := uint32(content[i])<<16 | uint32(content[i+1])<<8 | uint32(content[i+2]); !seen[k] {
			seen[k] = true
			b.wide[k]++
		}
	}
}

func (b *Builder) freeze() {
	b.frozen = true
	b.shortSet = make([]uint64, 1<<18)
	choose := func(scores map[uint32]int32, limit int) {
		keys := slices.SortedFunc(maps.Keys(scores), func(x, y uint32) int {
			return cmp.Or(cmp.Compare(scores[y], scores[x]), cmp.Compare(x, y))
		})
		for _, k := range keys[:min(len(keys), limit)] {
			b.shortSet[k>>6] |= 1 << (k & 63)
		}
	}
	if b.opts.ShortKeys > 0 {
		choose(b.scores, b.opts.ShortKeys)
		if free := b.opts.ShortKeys - len(b.scores); free > 0 {
			maps.DeleteFunc(b.long, func(k uint32, _ int32) bool { return b.scores[k] > 0 })
			choose(b.long, free)
		}
		choose(b.wide, b.opts.ShortKeys/2)
	}
	b.scores, b.wide, b.long = nil, nil, nil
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
	extract := func(j job) (err error) {
		defer safego.Catch(&err)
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
		return nil
	}
	for j := range b.jobs {
		err := extract(j)
		b.take(j.id, keys, shorts, err)
	}
}

// take adds a document's trigrams in its turn. A failed document takes its turn
// too, since the other workers wait for it, and fails the build.
func (b *Builder) take(id uint32, keys, shorts []uint32, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for b.next != id {
		b.turn.Wait()
	}
	defer func() {
		b.next++
		b.turn.Broadcast()
	}()
	if b.err == nil {
		b.err = err
	}
	if b.err != nil {
		return
	}
	defer safego.Catch(&b.err)
	b.held += add(b.sampled, keys, id) + add(b.short, shorts, id)
	if b.held >= b.opts.SpillBytes {
		b.err = b.spillLocked()
	}
}

// add returns about how much more memory the lists take.
func add(lists map[uint32]*posting, keys []uint32, id uint32) (grown int) {
	for _, k := range keys {
		p := lists[k]
		if p == nil {
			p = &posting{}
			lists[k] = p
			grown += postingCost
		}
		before := len(p.data)
		p.data = binary.AppendUvarint(p.data, uint64(id-p.last))
		grown += len(p.data) - before
		p.count++
		p.last = id
	}
	return grown
}

// Len returns the number of documents added so far.
func (b *Builder) Len() int { return len(b.names) }

// Abort drops an unfinished build: it ends the workers and removes the
// temporary file without encoding or writing an index. It does nothing after
// WriteTo.
func (b *Builder) Abort() {
	if b.done {
		return
	}
	b.done = true
	if b.frozen {
		b.mu.Lock()
		if b.err == nil {
			b.err = errAborted
		}
		b.mu.Unlock()
		close(b.jobs)
		b.wg.Wait()
	}
	b.spill.close()
	b.sampled, b.short, b.scores, b.wide, b.long = nil, nil, nil, nil, nil
}

var errAborted = errors.New("flitindex: build aborted")

type entry struct {
	key  uint32
	meta uint32
	sum  uint32
}

// entries encodes each list of a tier into data, in key order.
func (b *Builder) entries(lists map[uint32]*posting, short bool, data io.Writer) ([]entry, error) {
	n := len(b.names)
	bitmap := (n + 7) / 8
	limit := max(256, n/6)
	var out []entry
	err := b.merge(lists, short, func(k uint32, p posting) error {
		if !short && int(p.count) > limit {
			out = append(out, entry{key: k, meta: encUnselective << metaShift})
			return nil
		}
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
		out = append(out, entry{k, uint32(len(best)) | enc<<metaShift, crc32.ChecksumIEEE(best)})
		_, err := data.Write(best)
		return err
	})
	return out, err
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
	defer b.spill.close()
	if b.err != nil {
		return 0, b.err
	}
	// The lists follow their table in the file, so they wait here until the
	// table is written: on disk too, if the postings went there.
	var (
		memory bytes.Buffer
		data   io.Writer = &memory
		stored *scratch
	)
	if b.spill != nil {
		var err error
		if stored, err = newScratch(b.opts.TempDir); err != nil {
			return 0, err
		}
		defer stored.close()
		data = stored
	}
	sampled, err := b.entries(b.sampled, false, data)
	if err != nil {
		return 0, err
	}
	short, err := b.entries(b.short, true, data)
	if err != nil {
		return 0, err
	}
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
		head = binary.LittleEndian.AppendUint32(head, e.sum)
	}
	head = binary.LittleEndian.AppendUint32(head, crc32.ChecksumIEEE(head))

	out := bufio.NewWriterSize(w, 1<<20)
	total := int64(len(head))
	if _, err := out.Write(head); err != nil {
		return 0, err
	}
	var lists io.Reader = &memory
	if stored != nil {
		if err := stored.out.Flush(); err != nil {
			return total, err
		}
		lists = io.NewSectionReader(stored.file, 0, stored.size)
	}
	n, err := io.Copy(out, lists)
	total += n
	if err != nil {
		return total, err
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

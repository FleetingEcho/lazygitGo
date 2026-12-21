package flitindex

import (
	"bufio"
	"encoding/binary"
	"io"
	"maps"
	"os"
	"slices"
)

// A large repository has millions of keys, whose posting lists and the maps
// holding them take far more memory than the index they become. Past
// Options.SpillBytes the Builder writes what it has to a temporary file as a
// run sorted by key, and WriteTo merges the runs.

const (
	// DefaultSpillBytes is roughly how much a Builder holds before a run.
	DefaultSpillBytes = 64 << 20
	// postingCost is about what a key takes beyond its data.
	postingCost = 80
	// A record is a key, its count, its last id and its data's length,
	// followed by the data.
	recordHeader = 16
)

// scratch is a temporary file that is written through once, then read.
type scratch struct {
	file *os.File
	out  *bufio.Writer
	size int64
}

func newScratch(dir string) (*scratch, error) {
	file, err := os.CreateTemp(dir, "flit-build-*")
	if err != nil {
		return nil, err
	}
	return &scratch{file: file, out: bufio.NewWriterSize(file, 1<<20)}, nil
}

func (s *scratch) Write(p []byte) (int, error) {
	n, err := s.out.Write(p)
	s.size += int64(n)
	return n, err
}

func (s *scratch) close() {
	if s != nil {
		_ = s.file.Close()
		_ = os.Remove(s.file.Name())
	}
}

// run is where one spill's two tiers lie in the file.
type run struct{ sampled, short, end int64 }

// spillLocked writes both maps out as a run and empties them. b.mu is held.
func (b *Builder) spillLocked() error {
	if b.spill == nil {
		spill, err := newScratch(b.opts.TempDir)
		if err != nil {
			return err
		}
		b.spill = spill
	}
	write := func(lists map[uint32]*posting) error {
		var head [recordHeader]byte
		for _, k := range slices.Sorted(maps.Keys(lists)) {
			p := lists[k]
			binary.LittleEndian.PutUint32(head[:], k)
			binary.LittleEndian.PutUint32(head[4:], p.count)
			binary.LittleEndian.PutUint32(head[8:], p.last)
			binary.LittleEndian.PutUint32(head[12:], uint32(len(p.data)))
			if _, err := b.spill.Write(head[:]); err != nil {
				return err
			}
			if _, err := b.spill.Write(p.data); err != nil {
				return err
			}
		}
		return nil
	}
	at := run{sampled: b.spill.size}
	if err := write(b.sampled); err != nil {
		return err
	}
	at.short = b.spill.size
	if err := write(b.short); err != nil {
		return err
	}
	at.end = b.spill.size
	b.runs = append(b.runs, at)
	b.sampled, b.short, b.held = map[uint32]*posting{}, map[uint32]*posting{}, 0
	return b.spill.out.Flush()
}

// cursor reads one run's records of one tier, in key order.
type cursor struct {
	in   *bufio.Reader
	key  uint32
	list posting
	done bool
}

func (c *cursor) next() error {
	var head [recordHeader]byte
	if _, err := io.ReadFull(c.in, head[:]); err != nil {
		if err == io.EOF {
			c.done = true
			return nil
		}
		return err
	}
	c.key = binary.LittleEndian.Uint32(head[:])
	c.list.count = binary.LittleEndian.Uint32(head[4:])
	c.list.last = binary.LittleEndian.Uint32(head[8:])
	c.list.data = make([]byte, binary.LittleEndian.Uint32(head[12:]))
	_, err := io.ReadFull(c.in, c.list.data)
	return err
}

// merge calls visit with each key of one tier in order, its list joined from
// the runs, oldest first, and from what is still in memory.
func (b *Builder) merge(memory map[uint32]*posting, short bool, visit func(uint32, posting) error) error {
	cursors := make([]*cursor, 0, len(b.runs))
	for _, r := range b.runs {
		from, to := r.sampled, r.short
		if short {
			from, to = r.short, r.end
		}
		c := &cursor{in: bufio.NewReaderSize(io.NewSectionReader(b.spill.file, from, to-from), 32<<10)}
		if err := c.next(); err != nil {
			return err
		}
		cursors = append(cursors, c)
	}
	held := slices.Sorted(maps.Keys(memory))
	for {
		var key uint32
		found := false
		if len(held) > 0 {
			key, found = held[0], true
		}
		for _, c := range cursors {
			if !c.done && (!found || c.key < key) {
				key, found = c.key, true
			}
		}
		if !found {
			return nil
		}
		var joined posting
		// A part starts with its first id in full, as a list of its own does;
		// after another part it is the distance from that one's last.
		add := func(part posting) {
			if joined.count == 0 {
				joined = part
				return
			}
			first, n := binary.Uvarint(part.data)
			joined.data = binary.AppendUvarint(joined.data, first-uint64(joined.last))
			joined.data = append(joined.data, part.data[n:]...)
			joined.count += part.count
			joined.last = part.last
		}
		for _, c := range cursors {
			if !c.done && c.key == key {
				add(c.list)
				if err := c.next(); err != nil {
					return err
				}
			}
		}
		if len(held) > 0 && held[0] == key {
			add(*memory[key])
			delete(memory, key)
			held = held[1:]
		}
		if err := visit(key, joined); err != nil {
			return err
		}
	}
}

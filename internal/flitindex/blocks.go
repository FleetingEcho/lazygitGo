package flitindex

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
)

// A large file uses independent, fixed-size filters. A collision costs one
// extra read. A missing bit rules out the block. No source text is stored.
const BlockSize = 1 << 20
const blockOverlap = 128
const filterBytes = 16 << 10
const blockRecord = 16 + sha256.Size + filterBytes
const blockHeader = 32

var ErrBinary = errors.New("flitindex: binary file")

type BlockStamp struct{ Size, Modified, Changed int64 }
type Blocks struct {
	Stamp BlockStamp
	data  []byte
}

func (b *Blocks) DiskBytes() int64    { return int64(blockHeader + len(b.data) + sha256.Size) }
func (b *Blocks) Len() int            { return len(b.data) / blockRecord }
func (b *Blocks) record(i int) []byte { return b.data[i*blockRecord : (i+1)*blockRecord] }

// Location returns the one-based line and byte column at a block boundary.
func (b *Blocks) Location(i int) (int, int) {
	r := b.record(i)
	return int(binary.LittleEndian.Uint64(r)), int(binary.LittleEndian.Uint64(r[8:]))
}

// Four-byte grams separate common log prefixes better than single trigrams.
// Both sides fold ASCII. Include the same special variants as the main index.
func blockGrams(data []byte, visit func(uint32) bool) bool {
	var key uint32
	for i, c := range data {
		key = key<<8 | uint32(fold(c))
		if i >= 3 && !visit((key*2654435761)>>15) {
			return false
		}
	}
	return true
}

func (b *Blocks) MayContain(i int, query string, caseSensitive bool) bool {
	// The indexed lookahead covers even a prefix made entirely of Kelvin signs.
	pieces := []string{query[:min(32, len(query))]}
	if !caseSensitive {
		pieces = CaselessPieces(pieces[0])
	}
	filter := b.record(i)[16+sha256.Size:]
	for _, piece := range pieces {
		if !blockGrams([]byte(piece), func(k uint32) bool { return filter[k>>3]&(1<<(k&7)) != 0 }) {
			return false
		}
	}
	return true
}

// BuildBlocks verifies the old prefix rather than assuming growth implies
// append-only writes. A changed overlap also invalidates the preceding block.
func BuildBlocks(ctx context.Context, r io.ReaderAt, stamp BlockStamp, old *Blocks) (*Blocks, error) {
	n := (stamp.Size + BlockSize - 1) / BlockSize
	if n <= 0 || n > 2048 {
		return nil, ErrCorrupt
	}
	b := &Blocks{stamp, make([]byte, int(n)*blockRecord)}
	buf := make([]byte, BlockSize+blockOverlap)
	line, col := uint64(1), uint64(1)
	for i := range b.Len() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		off := int64(i) * BlockSize
		data := buf[:min(int64(len(buf)), stamp.Size-off)]
		if _, err := r.ReadAt(data, off); err != nil {
			return nil, err
		}
		if bytes.IndexByte(data, 0) >= 0 {
			return nil, ErrBinary
		}
		rec := b.record(i)
		binary.LittleEndian.PutUint64(rec, line)
		binary.LittleEndian.PutUint64(rec[8:], col)
		sum := sha256.Sum256(data)
		copy(rec[16:], sum[:])
		if old != nil && i < old.Len() && bytes.Equal(old.record(i)[16:16+sha256.Size], sum[:]) {
			copy(rec[16:], old.record(i)[16:])
		} else {
			bits := rec[16+sha256.Size:]
			add := func(k uint32) bool { bits[k>>3] |= 1 << (k & 7); return true }
			blockGrams(data, add)
			if alt := asciiVariant(data); alt != nil {
				blockGrams(alt, add)
			}
		}
		body := data[:min(len(data), BlockSize)]
		if last := bytes.LastIndexByte(body, '\n'); last >= 0 {
			line += uint64(bytes.Count(body, []byte{'\n'}))
			col = uint64(len(body) - last)
		} else {
			col += uint64(len(body))
		}
	}
	return b, nil
}

func (b *Blocks) Save(w io.Writer) error {
	var hdr [blockHeader]byte
	copy(hdr[:], "FLB1")
	binary.LittleEndian.PutUint64(hdr[8:], uint64(b.Stamp.Size))
	binary.LittleEndian.PutUint64(hdr[16:], uint64(b.Stamp.Modified))
	binary.LittleEndian.PutUint64(hdr[24:], uint64(b.Stamp.Changed))
	h := sha256.New()
	out := io.MultiWriter(w, h)
	if _, err := out.Write(hdr[:]); err != nil {
		return err
	}
	if _, err := out.Write(b.data); err != nil {
		return err
	}
	_, err := w.Write(h.Sum(nil))
	return err
}

func LoadBlocks(r io.Reader, size int64) (*Blocks, error) {
	var hdr [blockHeader]byte
	h := sha256.New()
	in := io.TeeReader(r, h)
	if _, err := io.ReadFull(in, hdr[:]); err != nil || string(hdr[:4]) != "FLB1" {
		return nil, ErrCorrupt
	}
	stamp := BlockStamp{int64(binary.LittleEndian.Uint64(hdr[8:])), int64(binary.LittleEndian.Uint64(hdr[16:])), int64(binary.LittleEndian.Uint64(hdr[24:]))}
	n := (stamp.Size + BlockSize - 1) / BlockSize
	if n <= 0 || n > 2048 || size != blockHeader+n*blockRecord+sha256.Size {
		return nil, ErrCorrupt
	}
	b := &Blocks{stamp, make([]byte, int(n)*blockRecord)}
	var sum [sha256.Size]byte
	if _, err := io.ReadFull(in, b.data); err != nil {
		return nil, ErrCorrupt
	}
	if _, err := io.ReadFull(r, sum[:]); err != nil || !bytes.Equal(sum[:], h.Sum(nil)) {
		return nil, ErrCorrupt
	}
	return b, nil
}

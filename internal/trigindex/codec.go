package trigindex

import (
	"encoding/binary"
	"math/bits"
)

const blockSize = 128

// packIDs encodes ascending ids as a count, the first id, and the gaps between
// the rest in blocks of 128, each bit-packed to the width of its largest gap.
func packIDs(ids []uint32) []byte {
	out := binary.AppendUvarint(nil, uint64(len(ids)))
	if len(ids) == 0 {
		return out
	}
	out = binary.AppendUvarint(out, uint64(ids[0]))
	prev := ids[0]
	var gaps [blockSize]uint32
	for rest := ids[1:]; len(rest) > 0; {
		n := min(len(rest), blockSize)
		var widest uint32
		for i := range n {
			gaps[i] = rest[i] - prev - 1
			prev = rest[i]
			widest |= gaps[i]
		}
		width := bits.Len32(widest)
		out = append(out, byte(width))
		var acc uint64
		var have int
		for _, g := range gaps[:n] {
			acc |= uint64(g) << have
			have += width
			for have >= 8 {
				out = append(out, byte(acc))
				acc >>= 8
				have -= 8
			}
		}
		if have > 0 {
			out = append(out, byte(acc))
		}
		rest = rest[n:]
	}
	return out
}

// unpackIDs reverses packIDs. It reports false for malformed input.
func unpackIDs(data []byte) ([]uint32, bool) {
	count, n := binary.Uvarint(data)
	if n <= 0 || count > 1<<31 {
		return nil, false
	}
	data = data[n:]
	if count == 0 {
		return nil, len(data) == 0
	}
	first, n := binary.Uvarint(data)
	if n <= 0 || first > 1<<32-1 {
		return nil, false
	}
	data = data[n:]
	ids := make([]uint32, 0, count)
	ids = append(ids, uint32(first))
	prev := uint32(first)
	for remaining := int(count) - 1; remaining > 0; {
		if len(data) == 0 || data[0] > 32 {
			return nil, false
		}
		width := int(data[0])
		take := min(remaining, blockSize)
		size := (take*width + 7) / 8
		if len(data) < 1+size {
			return nil, false
		}
		block := data[1 : 1+size]
		var acc uint64
		var have, pos int
		for range take {
			for have < width {
				acc |= uint64(block[pos]) << have
				pos++
				have += 8
			}
			gap := uint32(acc & (1<<width - 1))
			acc >>= width
			have -= width
			prev += gap + 1
			ids = append(ids, prev)
		}
		data = data[1+size:]
		remaining -= take
	}
	return ids, len(data) == 0
}

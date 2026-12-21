// Package flitindex is a small file-level trigram index for code search.
//
// The index answers one question: which files could contain a literal or a
// regular expression? Answers are always a superset of the true matches, so the
// caller verifies each candidate with its own matcher and still computes line
// and column positions there. Because no positions are stored, the index is a
// few percent of the size of the source it covers.
//
// Two tiers keep it small. The main tier stores, for every seven-byte window
// of a file, only the rarest of the five trigrams inside it, so a long literal
// is found through a few selective lists. The short tier stores complete
// lists for the most common identifier trigrams, which serve literals of three
// to six bytes. All matching is ASCII case-insensitive, so one index serves
// both case modes.
package flitindex

import "bytes"

const (
	rankBuckets = 1 << 17
	window      = 7
)

// ranks approximates trigram frequency in a training sample. The table is
// stored in the index, so a query selects the same trigram a file did.
type ranks [rankBuckets]byte

func bucket(k uint32) uint32 { return (k * 2654435761) >> 15 }

func fold(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 32
	}
	return c
}

// forEachTrigram calls emit for every case-folded trigram of b.
func forEachTrigram(b []byte, emit func(uint32)) {
	var g uint32
	for i, c := range b {
		g = (g<<8 | uint32(fold(c))) & 0xffffff
		if i >= 2 {
			emit(g)
		}
	}
}

// forEachSelected calls emit once per seven-byte window of b with the least
// frequent of the window's five trigrams, ties broken by the smaller key.
// Files and queries use this one function, which is what guarantees that any
// window of a query selects the key the matching file stored.
func forEachSelected(b []byte, r *ranks, emit func(uint32)) {
	var ring [window - 2]uint32
	var g uint32
	for i, c := range b {
		g = (g<<8 | uint32(fold(c))) & 0xffffff
		if i < 2 {
			continue
		}
		ring[i%len(ring)] = g
		if i < window-1 {
			continue
		}
		best := ring[0]
		score := r[bucket(best)]
		for _, k := range ring[1:] {
			if s := r[bucket(k)]; s < score || (s == score && k < best) {
				best, score = k, s
			}
		}
		emit(best)
	}
}

func foldBytes(s string) []byte {
	b := []byte(s)
	for i, c := range b {
		b[i] = fold(c)
	}
	return b
}

// ASCII searches can also match Kelvin signs and long s under Unicode
// simple folding. Keep the original keys too, for exact byte searches.
func asciiVariant(data []byte) []byte {
	if !bytes.Contains(data, []byte("K")) && !bytes.Contains(data, []byte("ſ")) {
		return nil
	}
	data = bytes.ReplaceAll(data, []byte("K"), []byte("k"))
	return bytes.ReplaceAll(data, []byte("ſ"), []byte("s"))
}

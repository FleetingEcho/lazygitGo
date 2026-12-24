package flitindex

import (
	"encoding/binary"
	"unicode"
	"unicode/utf8"
)

// The index holds text under Unicode simple case folding, and so does every
// query, whether it matches case or not: text that matches a query exactly also
// matches it folded.

// foldTable serves the alphabets with upper and lower case: Latin, Greek,
// Cyrillic, Armenian.
var foldTable = func() (table [0x800]rune) {
	for r := range table {
		table[r] = foldOrbit(rune(r))
	}
	return table
}()

func foldOrbit(r rune) rune {
	first := r
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		first = min(first, next)
	}
	if first >= 'A' && first <= 'Z' {
		first += 'a' - 'A'
	}
	return first
}

// FoldRune returns the one character that stands for r in every case. ASCII
// letters become lower case, and so do the Kelvin sign and the long s, which
// fold onto k and s.
func FoldRune(r rune) rune {
	switch {
	case r >= 0 && int(r) < len(foldTable):
		return foldTable[r]
	case r >= 0x2e80 && r < 0xa640 || r >= 0xac00 && r < 0xfb00:
		return r // Chinese, Japanese, Korean
	}
	return foldOrbit(r)
}

// FoldText folds every character that is not ASCII, and leaves ASCII and bytes
// that are not UTF-8 alone. It returns data itself when nothing changes, and
// otherwise a copy, whose length may differ but whose lines are the same.
func FoldText(data []byte) []byte {
	var out []byte
	kept := 0
	for i := 0; i < len(data); {
		if data[i] < utf8.RuneSelf {
			i++
			for i+8 <= len(data) && binary.LittleEndian.Uint64(data[i:])&0x8080808080808080 == 0 {
				i += 8
			}
			continue
		}
		r, n := utf8.DecodeRune(data[i:])
		if n > 1 {
			if f := FoldRune(r); f != r {
				if out == nil {
					out = make([]byte, 0, len(data)+len(data)/8+utf8.UTFMax)
				}
				out = utf8.AppendRune(append(out, data[kept:i]...), f)
				kept = i + n
			}
		}
		i += n
	}
	if out == nil {
		return data
	}
	return append(out, data[kept:]...)
}

// FoldedPieces folds s, ASCII included, and splits it at bytes that are not
// UTF-8 and at U+FFFD, which matches them when case is ignored. Folded text
// that holds s has every piece.
func FoldedPieces(s string) (pieces []string) {
	var b []byte
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError {
			pieces, b = append(pieces, string(b)), nil
		} else {
			b = utf8.AppendRune(b, FoldRune(r))
		}
		i += n
	}
	return append(pieces, string(b))
}

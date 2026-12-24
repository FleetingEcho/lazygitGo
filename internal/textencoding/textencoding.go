// Package textencoding reads UTF-16 and GB18030 (which covers GBK and GB2312)
// files as UTF-8 text, and writes them back as they were.
//
// Nothing in such a file names its encoding, so Decode is strict: it changes
// only data that encodes back to the very same bytes. Everything else is
// returned as it is.
package textencoding

import (
	"bytes"
	"encoding/binary"
	"errors"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Encoding is how a file holds its text.
type Encoding uint8

const (
	// Raw is UTF-8, or bytes in an encoding that was not recognized.
	Raw Encoding = iota
	GB18030
	UTF16LE
	UTF16BE
	// The BOM forms start with a byte order mark, which is not in the text.
	UTF16LEBOM
	UTF16BEBOM
)

var errInvalid = errors.New("the text cannot be written in the file's encoding")

// Decode returns the text of data as UTF-8 and what it was held in. It returns
// data itself for Raw. Binary data is Raw, and still has its NUL bytes.
func Decode(data []byte) ([]byte, Encoding) {
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		return try(data, UTF16LEBOM)
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		return try(data, UTF16BEBOM)
	case bytes.IndexByte(data, 0) >= 0:
		for _, e := range []Encoding{UTF16LE, UTF16BE} {
			if looksUTF16(data, e) {
				return try(data, e)
			}
		}
	case !utf8.Valid(data) && looksGB18030(data):
		return try(data, GB18030)
	}
	return data, Raw
}

func try(data []byte, e Encoding) ([]byte, Encoding) {
	text, err := DecodeAs(data, e)
	if err != nil || bytes.IndexByte(text, 0) >= 0 {
		return data, Raw
	}
	return text, e
}

func order(e Encoding) binary.ByteOrder {
	if e == UTF16BE || e == UTF16BEBOM {
		return binary.BigEndian
	}
	return binary.LittleEndian
}

// DecodeAs reads data that is known to be held in e. It fails if the text would
// not encode back to data.
func DecodeAs(data []byte, e Encoding) ([]byte, error) {
	var text []byte
	switch e {
	case Raw:
		return data, nil
	case GB18030:
		var err error
		if text, err = simplifiedchinese.GB18030.NewDecoder().Bytes(data); err != nil {
			return nil, err
		}
	default:
		body := data
		if e == UTF16LEBOM || e == UTF16BEBOM {
			body = data[min(2, len(data)):]
		}
		o := order(e)
		text = make([]byte, 0, len(body))
		for ; len(body) >= 2; body = body[2:] {
			r := rune(o.Uint16(body))
			if utf16.IsSurrogate(r) && len(body) >= 4 {
				r = utf16.DecodeRune(r, rune(o.Uint16(body[2:])))
				body = body[2:]
			}
			text = utf8.AppendRune(text, r)
		}
	}
	if back, err := Encode(text, e); err != nil || !bytes.Equal(back, data) {
		return nil, errInvalid
	}
	return text, nil
}

// Encode returns UTF-8 text as a file in e holds it.
func Encode(text []byte, e Encoding) ([]byte, error) {
	if e == Raw {
		return text, nil
	}
	if !utf8.Valid(text) {
		return nil, errInvalid
	}
	if e == GB18030 {
		return simplifiedchinese.GB18030.NewEncoder().Bytes(text)
	}
	o := order(e)
	out := make([]byte, 0, 2*len(text)+2)
	add := func(unit uint16) { out = append(out, 0, 0); o.PutUint16(out[len(out)-2:], unit) }
	if e == UTF16LEBOM || e == UTF16BEBOM {
		add(0xfeff)
	}
	for _, r := range string(text) {
		if hi, lo := utf16.EncodeRune(r); hi != utf8.RuneError {
			add(uint16(hi))
			add(uint16(lo))
		} else {
			add(uint16(r))
		}
	}
	return out, nil
}

// looksUTF16 tells UTF-16 without a byte order mark from binary data: it has no
// control characters, and a fair part of it is ASCII. It stops at the first
// thing that text does not hold, so binary files cost next to nothing.
func looksUTF16(data []byte, e Encoding) bool {
	if len(data) < 4 || len(data)%2 != 0 {
		return false
	}
	o, plain := order(e), 0
	for i := 0; i < len(data); i += 2 {
		switch unit := o.Uint16(data[i:]); {
		case unit == '\t' || unit == '\n' || unit == '\r' || unit == '\f' || unit >= 0x20 && unit < 0x7f:
			plain++
		case unit < 0xa0 || unit >= 0xfffe:
			return false
		}
	}
	return plain*8 >= len(data)
}

// LooksUTF16 reports whether head, the start of a file, may be UTF-16 text
// although it holds NUL bytes.
func LooksUTF16(head []byte) bool {
	head = head[:len(head)&^1]
	return bytes.HasPrefix(head, []byte{0xff, 0xfe}) || bytes.HasPrefix(head, []byte{0xfe, 0xff}) ||
		looksUTF16(head, UTF16LE) || looksUTF16(head, UTF16BE)
}

// looksGB18030 tells Chinese text from the other encodings that are not UTF-8.
// Nearly every character has to be in the GB2312 part, whose two bytes are both
// high: in Big5, Shift JIS or Windows-1252 many second bytes are ASCII, and
// taking those for halves of characters would hide text that can be found.
func looksGB18030(data []byte) bool {
	common, total, high, wide := 0, 0, 0, 0
	for i := 0; i < len(data); {
		c := data[i]
		if c < utf8.RuneSelf {
			i++
			continue
		}
		if c == 0x80 || c == 0xff || i+1 >= len(data) {
			return false
		}
		switch next := data[i+1]; {
		case next >= '0' && next <= '9':
			if i+3 >= len(data) || data[i+2] < 0x81 || data[i+2] == 0xff || data[i+3] < '0' || data[i+3] > '9' {
				return false
			}
			i += 4
		case next < 0x40 || next == 0x7f || next == 0xff:
			return false
		default:
			if next >= 0xa1 && (c >= 0xa1 && c <= 0xa9 || c >= 0xb0 && c <= 0xf7) {
				common++
			}
			i += 2
		}
		total++
	}
	if total == 0 || common*10 < total*9 {
		return false
	}
	// UTF-8 with a few broken bytes is still UTF-8.
	for i := 0; i < len(data); {
		if data[i] < utf8.RuneSelf {
			i++
			continue
		}
		_, n := utf8.DecodeRune(data[i:])
		if n >= 3 {
			wide += n
		}
		high += n
		i += n
	}
	return wide*2 < high
}

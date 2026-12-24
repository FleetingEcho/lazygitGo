package textencoding

import (
	"bytes"
	"math/rand"
	"testing"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/traditionalchinese"
)

const sample = "// 修复错误处理：返回 handleError\r\nint main() { return 0; } // 你好，世界 😀\n"

func TestRoundTrip(t *testing.T) {
	for _, e := range []Encoding{GB18030, UTF16LE, UTF16BE, UTF16LEBOM, UTF16BEBOM} {
		data, err := Encode([]byte(sample), e)
		if err != nil {
			t.Fatal(e, err)
		}
		text, got := Decode(data)
		if got != e || string(text) != sample {
			t.Errorf("encoding %d read as %d: %q", e, got, text)
		}
		if _, err := Encode([]byte("broken \xff"), e); err == nil {
			t.Errorf("encoding %d took text that is not UTF-8", e)
		}
	}
}

// What is not surely Chinese or UTF-16 text stays as it is, byte for byte.
func TestOtherDataIsLeftAlone(t *testing.T) {
	encode := func(e encoding.Encoding, text string) []byte {
		data, err := e.NewEncoder().Bytes([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for name, data := range map[string][]byte{
		"empty":        nil,
		"ascii":        []byte("plain text\n"),
		"utf-8":        []byte(sample),
		"broken utf-8": []byte(sample + "\xe4\xbd"),
		"latin-1":      encode(charmap.Windows1252, "caf\u00e9 na\u00efve \u00e9t\u00e9 d\u00e9j\u00e0 vu"),
		"shift jis":    encode(japanese.ShiftJIS, "こんにちは、世界。エラー処理を修正する"),
		"big5":         encode(traditionalchinese.Big5, "修復錯誤處理並返回結果，這是一個測試檔案的內容"),
		"binary":       {0x7f, 'E', 'L', 'F', 0, 0, 1, 0, 2, 0, 3, 0},
		"small ints":   {1, 0, 2, 0, 3, 0, 65, 0},
		"odd utf-16":   {0xff, 0xfe, 'a', 0, 'b'},
		"bad pair":     {0xff, 0xfe, 0x00, 0xd8, 'b', 0},
	} {
		if text, e := Decode(data); e != Raw || !bytes.Equal(text, data) {
			t.Errorf("%s was read as encoding %d: %q", name, e, text)
		}
	}
}

func TestDecodeNeverLosesBytes(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for range 50000 {
		data := make([]byte, rng.Intn(24))
		for i := range data {
			switch rng.Intn(4) {
			case 0:
				data[i] = byte(rng.Intn(128))
			case 1:
				data[i] = 0
			default:
				data[i] = byte(0xa1 + rng.Intn(0x5e))
			}
		}
		text, e := Decode(data)
		if back, err := Encode(text, e); err != nil || !bytes.Equal(back, data) {
			t.Fatalf("%x read as %d came back as %x, %v", data, e, back, err)
		}
	}
}

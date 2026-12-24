package flitindex

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A damaged list must be reported. Decoding it could silently lose files.
func TestDamagedListsAreReported(t *testing.T) {
	names, docs := corpus(5, 120)
	b := NewBuilder(Options{})
	for _, d := range docs {
		b.Train(d)
	}
	for i, d := range docs {
		if err := b.Add(names[i], d); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if _, err := b.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	good, err := OpenReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	reported := 0
	for _, tier := range [][]list{good.sampled, good.short} {
		for _, l := range tier {
			for i := range l.size() {
				at := l.offset() + int64(i)
				data[at] ^= 1 << (at % 8)
				if _, err := good.load(l); !errors.Is(err, ErrCorrupt) {
					t.Fatalf("list %06x: damage at byte %d was not reported: %v", l.key, i, err)
				}
				data[at] ^= 1 << (at % 8)
				reported++
			}
			if _, err := good.load(l); err != nil {
				t.Fatal(err)
			}
		}
	}
	if reported == 0 {
		t.Fatal("no list data was checked")
	}
}

func mixedCorpus(seed int64, files int) (names []string, docs [][]byte) {
	words := []string{"错误", "处理", "搜索引擎", "仓库", "索引", "内存管理", "handleError", "TODO", "修复", "Kelvin", "\u212aelvin",
		"sort", "\u017fort", "Café", "CAFÉ", "Ошибка", "ОШИБКА", "κόσμε", "ΚΌΣΜΕ", "検索", "검색", "İstanbul", "\xff\xfe", "，", " ", "\n", "_", "x9"}
	rng := rand.New(rand.NewSource(seed))
	for i := range files {
		var b strings.Builder
		for range 4 + rng.Intn(30) {
			b.WriteString(words[rng.Intn(len(words))])
		}
		names, docs = append(names, fmt.Sprint(i)), append(docs, []byte(b.String()))
	}
	return
}

func TestMixedScriptQueriesMissNothing(t *testing.T) {
	names, docs := mixedCorpus(8, 400)
	for _, opts := range []Options{{}, {ShortKeys: -1}, {ShortKeys: 8}} {
		x := build(t, names, docs, len(docs), opts)
		rng := rand.New(rand.NewSource(9))
		for range 500 {
			// Pieces of characters are wanted too, so cut at any byte.
			doc := docs[rng.Intn(len(docs))]
			start := rng.Intn(len(doc))
			piece := string(doc[start:min(len(doc), start+1+rng.Intn(24))])
			requireSuperset(t, x, names, docs, Literal(piece), func(d []byte) bool { return bytes.Contains(d, []byte(piece)) }, fmt.Sprintf("exact %q", piece))
			valid := strings.ToValidUTF8(piece, "")
			if valid == "" {
				continue
			}
			re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(valid))
			requireSuperset(t, x, names, docs, Literal(valid), re.Match, fmt.Sprintf("folded %q", valid))
			q, err := Regexp(re.String())
			if err != nil {
				t.Fatal(err)
			}
			requireSuperset(t, x, names, docs, q, re.Match, re.String())
		}
	}
}

func TestChineseAndCommonWordsAreSelective(t *testing.T) {
	var names []string
	var docs [][]byte
	for i := range 1200 {
		text := "static void run(struct device *dev) { return; }\n"
		if i%2 == 0 {
			text += "unsigned value;\n"
		}
		switch {
		case i%300 == 0:
			text += "// 修复 handleError 的错误处理 ОШИБКА κόσμος ÉCLAIR\n"
		case i%3 == 0:
			text += "// 普通说明\n"
		}
		names, docs = append(names, fmt.Sprint(i)), append(docs, []byte(text))
	}
	x := build(t, names, docs, len(docs), Options{})
	for query, most := range map[string]int{"错误": 4, "修复 HandleError": 4, "HANDLEERROR 的错误": 4, "误": 4, "ошибка": 4, "ΚΌΣΜΟΣ": 4, "éclair": 4, "unsigned": 600} {
		if got, all := candidateSet(t, x, Literal(query)); all || len(got) == 0 || len(got) > most {
			t.Errorf("%q: %d candidates, all=%v; want at most %d", query, len(got), all, most)
		}
	}
}

func TestBlocksNarrowMixedScriptQueries(t *testing.T) {
	data := bytes.Repeat([]byte("plain 日志 line\n"), 200000)
	at := BlockSize + 500
	at += bytes.IndexByte(data[at:], '\n') + 1
	copy(data[at:], "连接Timeout错误 CAFÉ")
	b, err := BuildBlocks(t.Context(), bytes.NewReader(data), BlockStamp{Size: int64(len(data))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"连接timeout错误", "错误 café", "timeout错误 CafÉ"} {
		var hits []int
		for i := range b.Len() {
			if b.MayContain(i, query) {
				hits = append(hits, i)
			}
		}
		if !slices.Equal(hits, []int{1}) {
			t.Errorf("%q: blocks %v, want only 1", query, hits)
		}
	}
}

func TestAbortLeavesNothingBehind(t *testing.T) {
	temp := t.TempDir()
	b := NewBuilder(Options{SpillBytes: 1 << 10, TempDir: temp})
	names, docs := corpus(6, 200)
	for i, d := range docs {
		if err := b.Add(names[i], d); err != nil {
			t.Fatal(err)
		}
	}
	b.Abort()
	b.Abort()
	if left, err := os.ReadDir(temp); err != nil || len(left) != 0 {
		t.Fatalf("left behind: %v %v", left, err)
	}
	if err := b.Add("late", []byte("text")); err == nil {
		t.Fatal("Add after Abort succeeded")
	}
	if _, err := b.WriteTo(&bytes.Buffer{}); err == nil {
		t.Fatal("WriteTo after Abort succeeded")
	}
	NewBuilder(Options{}).Abort()
}

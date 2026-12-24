//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package flit

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/flitindex"
	"github.com/FleetingEcho/lazygitGo/internal/textencoding"
)

// naiveSearch looks at every line, with none of the scanner's shortcuts.
func naiveSearch(t *testing.T, root string, paths []string, o Options) (out []Match) {
	t.Helper()
	re, err := o.RegularExpression()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range paths {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		data, _ = textencoding.Decode(data)
		for i, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSuffix(line, "\r")
			VisitMatches(t.Context(), line, o, re, AllResults, func(start, _ int, _ []int) {
				out = append(out, Match{Path: name, Line: i + 1, Column: start + 1, Text: Snippet(line, start)})
			})
		}
	}
	return out
}

func TestFlitMixedScriptSearchMissesNothing(t *testing.T) {
	root := t.TempDir()
	words := []string{"错误", "处理", "搜索引擎", "内存", "handleError", "TODO", "Kelvin", "\u212aelvin", "sort", "\u017fort",
		"Café", "CAFÉ", "Ошибка", "ОШИБКА", "κόσμος", "ΚΌΣΜΟΣ", "\u2126mega", "\ufffd", "\xff", "，", " ", " ", "\n", "\r\n", "\n\n"}
	rng := rand.New(rand.NewSource(41))
	text := func() string {
		var b strings.Builder
		for range 5 + rng.Intn(60) {
			b.WriteString(words[rng.Intn(len(words))])
		}
		return b.String()
	}
	var paths, contents []string
	for i := range 150 {
		name := fmt.Sprintf("f%03d.txt", i)
		paths, contents = append(paths, name), append(contents, text())
		writeTestFile(t, root, name, contents[i])
	}
	dir := buildTestIndex(t, root, paths, nil)
	l, err := openLive(t.Context(), t.Context(), dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for round := range 400 {
		if round%40 == 39 {
			// Search once with the edit only announced, and later once indexed.
			i := rng.Intn(len(paths))
			contents[i] = text()
			writeTestFile(t, root, paths[i], contents[i])
			l.Changed(paths[i], false)
		} else if round%40 == 5 {
			l.flush()
		}
		doc := contents[rng.Intn(len(contents))]
		start := rng.Intn(len(doc))
		query := doc[start:min(len(doc), start+1+rng.Intn(18))]
		if rng.Intn(4) > 0 {
			query = strings.ToValidUTF8(query, "")
		}
		if query, _, _ = strings.Cut(query, "\n"); query == "" {
			continue
		}
		o := Options{Query: query, CaseSensitive: rng.Intn(3) == 0, WholeWord: rng.Intn(5) == 0}
		if utf8.ValidString(query) && rng.Intn(4) == 0 {
			quoted := regexp.QuoteMeta(query)
			o.Query = []string{quoted + "(理|r)?", quoted + "|TODO", "[KkОо]" + quoted, "(sort|ошибка).*" + quoted, "^" + quoted + "$"}[rng.Intn(5)]
			o.RegularExpr = true
		}
		want := naiveSearch(t, root, paths, o)
		o.IndexDirectory, o.Live = dir, l
		got, err := searchIndexed(t.Context(), root, paths, o, AllResults)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("%+q (case %v, word %v, regex %v): %d matches, want %d, %v", o.Query, o.CaseSensitive, o.WholeWord, o.RegularExpr, len(got), len(want), err)
		}
	}
}

// Damage in the lists costs one full read and a new index, never a result.
func TestFlitDamagedListsStillFindEverything(t *testing.T) {
	root := t.TempDir()
	var paths []string
	for i := range 60 {
		name := fmt.Sprintf("f%02d.txt", i)
		writeTestFile(t, root, name, fmt.Sprintf("common text %d\nneedle_in_file 错误处理\n", i))
		paths = append(paths, name)
	}
	dir := buildTestIndex(t, root, paths, nil)
	file := filepath.Join(dir, indexFile)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	// Past the header and its tables only list data is left.
	for i := len(data) - 200; i < len(data); i++ {
		data[i] ^= 0xff
	}
	if err = os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := openLive(t.Context(), t.Context(), dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, query := range []string{"common", "needle", "错误", "text"} {
		got, err := searchIndexed(t.Context(), root, paths, Options{Query: query, IndexDirectory: dir, Live: l}, 1000)
		if err != nil || len(got) != len(paths) {
			t.Fatalf("%s: %d matches, want %d, %v", query, len(got), len(paths), err)
		}
	}
	if !l.damaged.Load() || !l.needsCompaction() {
		t.Fatal("the damaged index was not due to be built again")
	}
}

func encodeTestText(t *testing.T, text string, e textencoding.Encoding) string {
	t.Helper()
	data, err := textencoding.Encode([]byte(text), e)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestFlitFindsTextInOtherEncodings(t *testing.T) {
	root := t.TempDir()
	const text = "// first line\r\nint x; // 修复错误处理 HandleError\n"
	var paths []string
	for _, e := range []textencoding.Encoding{textencoding.Raw, textencoding.GB18030, textencoding.UTF16LE, textencoding.UTF16BE, textencoding.UTF16LEBOM, textencoding.UTF16BEBOM} {
		name := fmt.Sprintf("f%d.c", e)
		paths = append(paths, name)
		writeTestFile(t, root, name, encodeTestText(t, text, e))
	}
	dir := buildTestIndex(t, root, paths, nil)
	l, err := openLive(t.Context(), t.Context(), dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	check := func(query string, regex bool, want int) {
		t.Helper()
		got, err := l.search(t.Context(), paths, Options{Query: query, RegularExpr: regex}, 100)
		if err != nil || len(got) != want {
			t.Fatalf("%s: %v, %v; want %d", query, got, err, want)
		}
		for _, m := range got {
			if m.Line != 2 || m.Text != "int x; // 修复错误处理 HandleError" {
				t.Fatalf("%s: %+v", query, m)
			}
		}
	}
	check("错误处理", false, len(paths))
	check("handleerror", false, len(paths))
	check("错误.*error", true, len(paths))
	writeTestFile(t, root, paths[1], encodeTestText(t, "\n// 新的中文内容\n", textencoding.GB18030))
	l.Changed(paths[1], false)
	l.flush()
	check("错误处理", false, len(paths)-1)
	if got, err := l.search(t.Context(), paths, Options{Query: "新的中文"}, 10); err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
}

// Changes the system never announced are found by the check after a search.
func TestFlitVerifyFindsUnannouncedChanges(t *testing.T) {
	root := t.TempDir()
	paths := []string{"a.txt", "dir/b.txt", "gone.txt"}
	for _, name := range paths {
		writeTestFile(t, root, name, "needle")
	}
	dir := buildTestIndex(t, root, paths, nil)
	l, err := openLive(t.Context(), t.Context(), dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	search := func(query string, want int) {
		t.Helper()
		got, err := l.search(t.Context(), paths, Options{Query: query}, 10)
		if err != nil || len(got) != want {
			t.Fatalf("%s: %v, %v", query, got, err)
		}
	}
	search("fresh", 0)
	l.verifyFiles()
	if l.rerun.Load() || l.verifyFiles() {
		t.Fatal("nothing had changed")
	}
	writeTestFile(t, root, "dir/b.txt", "fresh text")
	if err := os.Remove(filepath.Join(root, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	search("dir", 0)
	if !l.verifyFiles() || !l.rerun.Swap(false) {
		t.Fatal("the changes went unnoticed")
	}
	search("fresh", 1)
	search("needle", 1)
	l.verifyFiles()
	if l.rerun.Load() {
		t.Fatal("the last search had seen everything")
	}
	// The search reads an announced file itself, so indexing it changes nothing.
	writeTestFile(t, root, "a.txt", "fresh too")
	l.Changed("a.txt", false)
	search("fresh", 2)
	l.flush()
	if l.unseenChange() {
		t.Fatal("a file the search read counts as unseen")
	}
	writeTestFile(t, root, "new/c.txt", "fresh")
	if !l.verifyFiles() {
		t.Fatal("the new folder went unnoticed")
	}
}

func TestFlitLargeRegexMissesNothing(t *testing.T) {
	root := t.TempDir()
	rng := rand.New(rand.NewSource(8))
	words := []string{"needle", "Ошибка", "ОШИБКА", "错误处理", "\u212aelvin", "kelvin", "alpha", "beta", " "}
	var b strings.Builder
	for b.Len() < MaxFileSize+2*flitindex.BlockSize {
		// Rare words, some lines long enough to cross into the next block.
		if rng.Intn(60) == 0 {
			b.WriteString(strings.Repeat("filler ", rng.Intn(60000)))
			b.WriteString(words[rng.Intn(len(words))] + " " + words[rng.Intn(len(words))])
		} else {
			b.WriteString(strings.Repeat("plain text ", 1+rng.Intn(200)))
		}
		b.WriteString("\r\n"[rng.Intn(2):])
	}
	paths := []string{"big.log"}
	writeTestFile(t, root, paths[0], b.String())
	l := testLargeLive(t, root, paths)
	for _, query := range []string{"nee.le", "ошибк[аи]", "(kelvin|错误).*", "^filler .*needle$", "alpha beta|beta alpha", "错误处理$", "nothing_like_it"} {
		for _, exact := range []bool{false, true} {
			o := Options{Query: query, RegularExpr: true, CaseSensitive: exact}
			want := naiveSearch(t, root, paths, o)
			got, err := l.search(t.Context(), paths, o, AllResults)
			if err != nil || len(got) != len(want) {
				t.Fatalf("%s: %d matches, want %d, %v", query, len(got), len(want), err)
			}
			for i := range got {
				if got[i].Line != want[i].Line || got[i].Column != want[i].Column {
					t.Fatalf("%s: match %d at %d:%d, want %d:%d", query, i, got[i].Line, got[i].Column, want[i].Line, want[i].Column)
				}
			}
		}
	}
}

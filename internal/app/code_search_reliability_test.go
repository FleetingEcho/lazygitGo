//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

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

// naiveWorkspaceSearch looks at every line, with none of the scanner's shortcuts.
func naiveWorkspaceSearch(t *testing.T, root string, paths []string, o workspaceSearchOptions) (out []workspaceSearchMatch) {
	t.Helper()
	re, err := o.regularExpression()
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
			visitWorkspaceMatches(t.Context(), line, o, re, codeSearchAllResults, func(start, _ int, _ []int) {
				out = append(out, workspaceSearchMatch{Path: name, Line: i + 1, Column: start + 1, Text: workspaceSearchSnippet(line, start)})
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
		writeWorkspaceSearchTestFile(t, root, name, contents[i])
	}
	dir := buildFlitSearchTestIndex(t, root, paths, nil)
	l, err := openLiveFlit(t.Context(), t.Context(), dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	for round := range 400 {
		if round%40 == 39 {
			// Search once with the edit only announced, and later once indexed.
			i := rng.Intn(len(paths))
			contents[i] = text()
			writeWorkspaceSearchTestFile(t, root, paths[i], contents[i])
			l.mark(paths[i], false)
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
		o := workspaceSearchOptions{Query: query, CaseSensitive: rng.Intn(3) == 0, WholeWord: rng.Intn(5) == 0}
		if utf8.ValidString(query) && rng.Intn(4) == 0 {
			quoted := regexp.QuoteMeta(query)
			o.Query = []string{quoted + "(理|r)?", quoted + "|TODO", "[KkОо]" + quoted, "(sort|ошибка).*" + quoted, "^" + quoted + "$"}[rng.Intn(5)]
			o.RegularExpr = true
		}
		want := naiveWorkspaceSearch(t, root, paths, o)
		o.IndexDirectory, o.live = dir, l
		got, err := searchWorkspaceFilesIndexed(t.Context(), root, paths, o, codeSearchAllResults)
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
		writeWorkspaceSearchTestFile(t, root, name, fmt.Sprintf("common text %d\nneedle_in_file 错误处理\n", i))
		paths = append(paths, name)
	}
	dir := buildFlitSearchTestIndex(t, root, paths, nil)
	file := filepath.Join(dir, codeSearchFlitFile)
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
	l, err := openLiveFlit(t.Context(), t.Context(), dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	for _, query := range []string{"common", "needle", "错误", "text"} {
		got, err := searchWorkspaceFilesIndexed(t.Context(), root, paths, workspaceSearchOptions{Query: query, IndexDirectory: dir, live: l}, 1000)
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
		writeWorkspaceSearchTestFile(t, root, name, encodeTestText(t, text, e))
	}
	dir := buildFlitSearchTestIndex(t, root, paths, nil)
	l, err := openLiveFlit(t.Context(), t.Context(), dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	check := func(query string, regex bool, want int) {
		t.Helper()
		got, err := l.search(t.Context(), paths, workspaceSearchOptions{Query: query, RegularExpr: regex}, 100)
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
	writeWorkspaceSearchTestFile(t, root, paths[1], encodeTestText(t, "\n// 新的中文内容\n", textencoding.GB18030))
	l.mark(paths[1], false)
	l.flush()
	check("错误处理", false, len(paths)-1)
	if got, err := l.search(t.Context(), paths, workspaceSearchOptions{Query: "新的中文"}, 10); err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
}

// The editor, its saves, Replace All and its undo all keep a file's encoding.
func TestOtherEncodingsSurviveEditing(t *testing.T) {
	const text = "// 注释\nint x; // 修复错误处理\n"
	const changed = "// 注释\nint x; // 修复问题处理\n"
	files := map[string]string{}
	encodings := map[string]textencoding.Encoding{"a.txt": textencoding.GB18030, "b.txt": textencoding.UTF16LEBOM, "c.txt": textencoding.UTF16BE}
	for name, e := range encodings {
		files[name], files["open-"+name] = encodeTestText(t, text, e), encodeTestText(t, text, e)
	}
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, files)
	for name := range encodings {
		if got := openRealCodeDocument(t, h, "open-"+name).state.Buffer.String(); got != text {
			t.Fatalf("%s opened as %q", name, got)
		}
	}
	prepareCodeSearchReplacement(t, h, "错误", "问题")
	if len(h.app.code.searchResults) != len(files) {
		t.Fatalf("results: %+v", h.app.code.searchResults)
	}
	h.app.startCodeSearchReplaceAll()
	h.waitFor(t, "replace", func() bool { return !h.app.code.searchReplaceRunning && !h.app.code.searchRunning })
	for name, e := range encodings {
		for _, name := range []string{name, "open-" + name} {
			if got := readCodeReplacementTestFile(t, root, name); got != encodeTestText(t, changed, e) {
				t.Fatalf("%s = %q; %s", name, got, h.app.code.searchReplaceError)
			}
		}
		document := h.app.code.documents["open-"+name]
		document.state.Buffer.Undo()
		h.app.saveCodeDocument(document)
		if got := readCodeReplacementTestFile(t, root, "open-"+name); got != files["open-"+name] {
			t.Fatalf("open-%s saved as %q; %s", name, got, document.saveError)
		}
	}
	h.app.undoCodeSearchReplace()
	h.waitFor(t, "undo", func() bool {
		for name := range encodings {
			if readCodeReplacementTestFile(t, root, name) != files[name] {
				return false
			}
		}
		return true
	})
}

// Changes the system never announced are found by the check after a search.
func TestFlitVerifyFindsUnannouncedChanges(t *testing.T) {
	root := t.TempDir()
	paths := []string{"a.txt", "dir/b.txt", "gone.txt"}
	for _, name := range paths {
		writeWorkspaceSearchTestFile(t, root, name, "needle")
	}
	dir := buildFlitSearchTestIndex(t, root, paths, nil)
	l, err := openLiveFlit(t.Context(), t.Context(), dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	search := func(query string, want int) {
		t.Helper()
		got, err := l.search(t.Context(), paths, workspaceSearchOptions{Query: query}, 10)
		if err != nil || len(got) != want {
			t.Fatalf("%s: %v, %v", query, got, err)
		}
	}
	search("fresh", 0)
	l.verifyFiles()
	if l.rerun.Load() || l.verifyFiles() {
		t.Fatal("nothing had changed")
	}
	writeWorkspaceSearchTestFile(t, root, "dir/b.txt", "fresh text")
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
	writeWorkspaceSearchTestFile(t, root, "a.txt", "fresh too")
	l.mark("a.txt", false)
	search("fresh", 2)
	l.flush()
	if l.unseenChange() {
		t.Fatal("a file the search read counts as unseen")
	}
	writeWorkspaceSearchTestFile(t, root, "new/c.txt", "fresh")
	if !l.verifyFiles() {
		t.Fatal("the new folder went unnoticed")
	}
}

func TestSearchAddsUnannouncedChangesByItself(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathCache, h.app.pathUserData = t.TempDir(), t.TempDir()
	root := useRealCodeWorkspace(t, h, map[string]string{"a.txt": "needle", "dir/b.txt": "other"})
	h.waitFor(t, "live index", func() bool { return h.app.code.searchIndex.live != nil && !h.app.code.searchIndex.busy })
	defer h.app.resetCodeSearchIndex()
	h.app.code.searchQuery = "needle"
	h.app.beginCodeSearch()
	h.waitFor(t, "first result", func() bool { return !h.app.code.searchRunning && len(h.app.code.searchResults) == 1 })
	live := h.app.code.searchIndex.live
	writeWorkspaceSearchTestFile(t, root, "dir/b.txt", "needle too")
	live.requestVerify()
	h.waitFor(t, "the changed file", func() bool { return len(h.app.code.searchResults) == 2 })
	writeWorkspaceSearchTestFile(t, root, "dir/c.txt", "needle three")
	h.app.beginCodeSearch()
	h.waitFor(t, "the new file", func() bool { return len(h.app.code.searchResults) == 3 })
}

func TestFlitLargeRegexMissesNothing(t *testing.T) {
	root := t.TempDir()
	rng := rand.New(rand.NewSource(8))
	words := []string{"needle", "Ошибка", "ОШИБКА", "错误处理", "\u212aelvin", "kelvin", "alpha", "beta", " "}
	var b strings.Builder
	for b.Len() < workspaceSearchMaxFileSize+2*flitindex.BlockSize {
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
	writeWorkspaceSearchTestFile(t, root, paths[0], b.String())
	l := testLargeLive(t, root, paths)
	for _, query := range []string{"nee.le", "ошибк[аи]", "(kelvin|错误).*", "^filler .*needle$", "alpha beta|beta alpha", "错误处理$", "nothing_like_it"} {
		for _, exact := range []bool{false, true} {
			o := workspaceSearchOptions{Query: query, RegularExpr: true, CaseSensitive: exact}
			want := naiveWorkspaceSearch(t, root, paths, o)
			got, err := l.search(t.Context(), paths, o, codeSearchAllResults)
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

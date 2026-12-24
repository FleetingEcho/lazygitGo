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
		"Café", "CAFÉ", "Ошибка", "ОШИБКА", "\xff", "，", " ", " ", "\n", "\r\n", "\n\n"}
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
			o.Query, o.RegularExpr = regexp.QuoteMeta(query)+"(理|r)?", true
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

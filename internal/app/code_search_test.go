package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func writeWorkspaceSearchTestFile(t *testing.T, root, name, content string) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWorkspaceSearchCountsEveryMatchOnALine(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "source.txt", "needle needle\nneedle: needle\n")
	options := workspaceSearchOptions{Query: "needle", CaseSensitive: true}
	wantColumns := []int{1, 8, 1, 9}
	assertMatches := func(backend string, matches []workspaceSearchMatch, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s search: %v", backend, err)
		}
		if len(matches) != len(wantColumns) {
			t.Fatalf("%s returned %d matches, want every occurrence (%d): %+v", backend, len(matches), len(wantColumns), matches)
		}
		for index, match := range matches {
			wantLine := index/2 + 1
			if match.Line != wantLine || match.Column != wantColumns[index] {
				t.Errorf("%s match %d = line %d column %d, want line %d column %d", backend, index, match.Line, match.Column, wantLine, wantColumns[index])
			}
		}
	}

	native, err := searchWorkspaceFilesGoWithOptions(context.Background(), root, []string{"source.txt"}, options, 20)
	assertMatches("native", native, err)
}

func TestWorkspaceSearchExcludesConfiguredDirectories(t *testing.T) {
	root := t.TempDir()
	paths := []string{
		"source/main.go",
		"source/node_modules-file.txt",
		"source/node_modules/generated.js",
		"nested/dist/output.txt",
		"vendor/library.go",
	}
	for _, name := range paths {
		writeWorkspaceSearchTestFile(t, root, name, "needle\n")
	}
	options := workspaceSearchOptions{
		Query: "needle", CaseSensitive: true,
		ExcludedDirectories: defaultWorkspaceSearchExcludedDirectories(),
	}
	wantPaths := []string{"source/main.go", "source/node_modules-file.txt", "vendor/library.go"}
	if got := filterWorkspaceSearchPaths(paths, options); !slices.Equal(got, wantPaths) {
		t.Fatalf("filtered paths = %v, want %v", got, wantPaths)
	}

	assertMatches := func(backend string, matches []workspaceSearchMatch, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s search: %v", backend, err)
		}
		gotPaths := make([]string, len(matches))
		for index, match := range matches {
			gotPaths[index] = match.Path
		}
		if !slices.Equal(gotPaths, wantPaths) {
			t.Fatalf("%s paths = %v, want %v", backend, gotPaths, wantPaths)
		}
	}
	native, err := searchWorkspaceFilesGoWithOptions(context.Background(), root, paths, options, 20)
	assertMatches("native", native, err)

	// Clearing the setting is meaningful: no hidden defaults are put back.
	options.ExcludedDirectories = []string{}
	native, err = searchWorkspaceFilesGoWithOptions(context.Background(), root, paths, options, 20)
	if err != nil || len(native) != len(paths) {
		t.Fatalf("empty exclusions native matches = %+v, err %v; want every file", native, err)
	}
}

func TestWorkspaceSearchUsesTheBuiltInScannerWithoutAnIndex(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "source.txt", "before Needle after\n")
	want := []workspaceSearchMatch{{Path: "source.txt", Line: 1, Column: 8, Text: "before Needle after"}}
	matches, backend, err := searchWorkspaceFilesWithOptions(context.Background(), root, []string{"source.txt"}, workspaceSearchOptions{Query: "needle"}, 20)
	if err != nil {
		t.Fatal(err)
	}
	if backend != workspaceSearchBackendGo {
		t.Fatalf("native fallback backend = %v, want Go", backend)
	}
	if !slices.Equal(matches, want) {
		t.Fatalf("native fallback matches = %+v, want %+v", matches, want)
	}
}

func TestWorkspaceSearchOptionsOnTheBuiltInScanner(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "profiles/web/first.go", "needle Needle needlefish\nprefixNeedle suffix\nra_playbook(\"one\") RA_PLAYBOOK\n")
	writeWorkspaceSearchTestFile(t, root, "profiles/web/second.txt", "needle\nra_other\n")
	writeWorkspaceSearchTestFile(t, root, "profiles/other/skip.go", "needle\nra_playbook\n")

	tests := []workspaceSearchOptions{
		{Query: "needle", WholeWord: true},
		{Query: "Needle", CaseSensitive: true, Include: "./profiles/web", Exclude: "**/second.txt"},
		{Query: "needle", Include: "*.go", Exclude: "profiles/other"},
		{Query: "ra_(playbook|other)", RegularExpr: true, Include: "**/web/**"},
		{Query: "RA_[A-Z]+", RegularExpr: true, CaseSensitive: true, Include: "**/*.go"},
	}
	paths := []string{"profiles/web/second.txt", "profiles/other/skip.go", "profiles/web/first.go"}
	for _, options := range tests {
		want, err := searchWorkspaceFilesGoWithOptions(context.Background(), root, paths, options, 50)
		if err != nil {
			t.Fatalf("native options %+v: %v", options, err)
		}
		got, backend, err := searchWorkspaceFilesWithOptions(context.Background(), root, paths, options, 50)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("options %+v = %+v, err %v; native = %+v", options, got, err, want)
		}
		if backend != workspaceSearchBackendGo {
			t.Errorf("options %+v backend = %v, want the built-in scanner", options, backend)
		}
		if len(got) == 0 {
			t.Errorf("options %+v fixture returned no matches", options)
		}
	}

	_, _, err := searchWorkspaceFilesWithOptions(context.Background(), root, []string{"profiles/web/first.go"}, workspaceSearchOptions{
		Query: "([unclosed", RegularExpr: true,
	}, 50)
	if err == nil {
		t.Fatal("an invalid regular expression was not reported")
	}
}

func TestWorkspaceSearchUnicodeRegexAndWholeWordParity(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "unicode.txt", "écat cat\nκόσμε cafe\n")
	options := []workspaceSearchOptions{
		{Query: "cat", WholeWord: true, CaseSensitive: true},
		{Query: `\w+`, RegularExpr: true, CaseSensitive: true},
		{Query: `[[:word:]]+`, RegularExpr: true, CaseSensitive: true},
	}
	var wholeWord []workspaceSearchMatch
	for _, option := range options {
		native, err := searchWorkspaceFilesGoWithOptions(context.Background(), root, []string{"unicode.txt"}, option, 20)
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := searchWorkspaceFilesWithOptions(context.Background(), root, []string{"unicode.txt"}, option, 20)
		if err != nil || !slices.Equal(got, native) {
			t.Errorf("Unicode options %+v = %+v, err %v; native = %+v", option, got, err, native)
		}
		if len(native) == 0 {
			t.Fatalf("Unicode options %+v returned no fixture matches", option)
		}
		if option.Query == "cat" {
			wholeWord = native
		}
	}

	if len(wholeWord) != 1 || wholeWord[0].Line != 1 || wholeWord[0].Column != 7 {
		t.Fatalf("Unicode whole-word match = %+v, want only the standalone cat at byte column 7", wholeWord)
	}
}

func TestWorkspaceSearchZeroWidthAnchors(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "anchors.txt", "alpha\r\n\r\nbeta\n")
	writeWorkspaceSearchTestFile(t, root, "empty.txt", "")
	paths := []string{"anchors.txt", "empty.txt"}
	for _, query := range []string{"^", "$"} {
		options := workspaceSearchOptions{Query: query, RegularExpr: true, CaseSensitive: true}
		native, err := searchWorkspaceFilesGoWithOptions(context.Background(), root, paths, options, 20)
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := searchWorkspaceFilesWithOptions(context.Background(), root, paths, options, 20)
		if err != nil || !slices.Equal(got, native) {
			t.Errorf("anchor %q = %+v, err %v; native = %+v", query, got, err, native)
		}
		if len(native) != 3 {
			t.Errorf("anchor %q returned %d matches, want three real document lines: %+v", query, len(native), native)
		}
	}
}

func TestWorkspaceSearchCaseBehaviorAndByteColumns(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "source.txt", "Alpha needle needle\nalpha Needle\né Kelvin\nfinal ς\n")

	caseSensitive := searchWorkspaceFiles(context.Background(), root, []string{"source.txt"}, "needle", true, 20)
	wantCaseSensitive := []workspaceSearchMatch{
		{Path: "source.txt", Line: 1, Column: 7, Text: "Alpha needle needle"},
		{Path: "source.txt", Line: 1, Column: 14, Text: "Alpha needle needle"},
	}
	if !slices.Equal(caseSensitive, wantCaseSensitive) {
		t.Fatalf("case-sensitive matches = %+v, want %+v", caseSensitive, wantCaseSensitive)
	}

	caseInsensitive := searchWorkspaceFiles(context.Background(), root, []string{"source.txt"}, "NEEDLE", false, 20)
	wantCaseInsensitive := []workspaceSearchMatch{
		{Path: "source.txt", Line: 1, Column: 7, Text: "Alpha needle needle"},
		{Path: "source.txt", Line: 1, Column: 14, Text: "Alpha needle needle"},
		{Path: "source.txt", Line: 2, Column: 7, Text: "alpha Needle"},
	}
	if !slices.Equal(caseInsensitive, wantCaseInsensitive) {
		t.Fatalf("case-insensitive matches = %+v, want every occurrence: %+v", caseInsensitive, wantCaseInsensitive)
	}

	for _, test := range []struct {
		query string
		line  int
		col   int
		text  string
	}{
		{query: "k", line: 3, col: 4, text: "é Kelvin"},
		{query: "Σ", line: 4, col: 7, text: "final ς"},
	} {
		matches := searchWorkspaceFiles(context.Background(), root, []string{"source.txt"}, test.query, false, 20)
		want := []workspaceSearchMatch{{Path: "source.txt", Line: test.line, Column: test.col, Text: test.text}}
		if !slices.Equal(matches, want) {
			t.Errorf("Unicode case-folding query %q = %+v, want byte columns %+v", test.query, matches, want)
		}
	}
}

func TestWorkspaceSearchOrderingMultipleLinesAndLimit(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "first.txt", "nothing\n  needle and needle\nneedle last\n")
	writeWorkspaceSearchTestFile(t, root, "second.txt", "needle second\nnone\nxx needle\n")
	paths := []string{"second.txt", "./first.txt"}

	matches := searchWorkspaceFiles(context.Background(), root, paths, "needle", true, 20)
	want := []workspaceSearchMatch{
		{Path: "second.txt", Line: 1, Column: 1, Text: "needle second"},
		{Path: "second.txt", Line: 3, Column: 4, Text: "xx needle"},
		{Path: "first.txt", Line: 2, Column: 3, Text: "  needle and needle"},
		{Path: "first.txt", Line: 2, Column: 14, Text: "  needle and needle"},
		{Path: "first.txt", Line: 3, Column: 1, Text: "needle last"},
	}
	if !slices.Equal(matches, want) {
		t.Fatalf("matches = %+v, want stable path and line order %+v", matches, want)
	}

	limited := searchWorkspaceFiles(context.Background(), root, paths, "needle", true, 2)
	if !slices.Equal(limited, want[:2]) {
		t.Fatalf("limited matches = %+v, want first two %+v", limited, want[:2])
	}
}

func TestWorkspaceSearchSkipsBinaryMissingNonregularAndOversizeFiles(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "binary.dat", "needle before\n\x00needle after")
	writeWorkspaceSearchTestFile(t, root, "image.png", "needle")
	writeWorkspaceSearchTestFile(t, root, "oversize.dat", "needle\n"+strings.Repeat("b", workspaceSearchMaxFileSize))
	exactContent := "needle\n" + strings.Repeat("a", workspaceSearchMaxFileSize-len("needle\n"))
	writeWorkspaceSearchTestFile(t, root, "exact.txt", exactContent)
	if err := os.Mkdir(filepath.Join(root, "directory"), 0o755); err != nil {
		t.Fatal(err)
	}

	paths := []string{"missing.txt", "binary.dat", "image.png", "oversize.dat", "directory", "exact.txt"}
	matches := searchWorkspaceFiles(context.Background(), root, paths, "needle", true, 20)
	want := []workspaceSearchMatch{{Path: "exact.txt", Line: 1, Column: 1, Text: "needle"}}
	if !slices.Equal(matches, want) {
		t.Fatalf("matches after skipped files = %+v, want only the exact-size text file %+v", matches, want)
	}
}

func TestWorkspaceSearchRejectsPathsEscapingRoot(t *testing.T) {
	root := t.TempDir()
	outsideRoot := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "inside.txt", "safe needle\n")
	writeWorkspaceSearchTestFile(t, root, "sub/placeholder.txt", "placeholder\n")
	outside := filepath.Join(outsideRoot, "outside.txt")
	if err := os.WriteFile(outside, []byte("outside needle\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	relativeOutside, err := filepath.Rel(root, outside)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideRoot, filepath.Join(root, "linked-directory")); err != nil {
		t.Fatal(err)
	}

	paths := []string{
		outside,
		filepath.ToSlash(relativeOutside),
		"sub/../../outside.txt",
		"linked.txt",
		"linked-directory/outside.txt",
		"sub/../inside.txt",
	}
	matches := searchWorkspaceFiles(context.Background(), root, paths, "needle", true, 20)
	want := []workspaceSearchMatch{{Path: "inside.txt", Line: 1, Column: 6, Text: "safe needle"}}
	if !slices.Equal(matches, want) {
		t.Fatalf("escaping path search = %+v, want only the contained cleaned path %+v", matches, want)
	}
}

func TestWorkspaceSearchEmptyQueryLimitsAndCancellation(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "source.txt", "needle\n")
	for _, test := range []struct {
		name  string
		query string
		limit int
	}{
		{name: "empty query", query: "", limit: 10},
		{name: "zero limit", query: "needle", limit: 0},
		{name: "negative limit", query: "needle", limit: -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			if matches := searchWorkspaceFiles(context.Background(), root, []string{"source.txt"}, test.query, true, test.limit); matches != nil {
				t.Fatalf("matches = %+v, want nil", matches)
			}
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if matches := searchWorkspaceFiles(ctx, root, []string{"source.txt"}, "needle", true, 10); matches != nil {
		t.Fatalf("pre-cancelled search = %+v, want nil", matches)
	}
}

func TestWorkspaceSearchCRLFAndLongLineSnippet(t *testing.T) {
	root := t.TempDir()
	longLine := strings.Repeat("x", 300) + "needle" + strings.Repeat("y", 300)
	writeWorkspaceSearchTestFile(t, root, "windows.txt", longLine+"\r\nshort needle\r\n")

	matches := searchWorkspaceFiles(context.Background(), root, []string{"windows.txt"}, "needle", true, 10)
	if len(matches) != 2 {
		t.Fatalf("CRLF search returned %+v, want two matches", matches)
	}
	if matches[0].Line != 1 || matches[0].Column != 301 || !strings.Contains(matches[0].Text, "needle") {
		t.Errorf("long-line match did not retain its match and byte column: %+v", matches[0])
	}
	if utf8.RuneCountInString(matches[0].Text) > workspaceSearchMaxText+2 {
		t.Errorf("snippet contains %d runes, want around %d: %q", utf8.RuneCountInString(matches[0].Text), workspaceSearchMaxText, matches[0].Text)
	}
	wantSecond := workspaceSearchMatch{Path: "windows.txt", Line: 2, Column: 7, Text: "short needle"}
	if matches[1] != wantSecond {
		t.Errorf("CRLF match = %+v, want no carriage return %+v", matches[1], wantSecond)
	}
}

// scanWithoutPrefilter is the reference: every file is split into lines.
func scanWithoutPrefilter(t *testing.T, root string, paths []string, options workspaceSearchOptions, limit int) []workspaceSearchMatch {
	t.Helper()
	expression, err := options.regularExpression()
	if err != nil {
		t.Fatal(err)
	}
	scanner := newWorkspaceFileScanner(root, options, expression)
	scanner.needles = nil
	var matches []workspaceSearchMatch
	for _, name := range paths {
		matches = append(matches, scanner.scan(context.Background(), name, limit-len(matches))...)
		if len(matches) >= limit {
			break
		}
	}
	return matches
}

func TestWorkspaceSearchWholeFilePrefilterNeverChangesResults(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"ascii.txt":   "Alpha needle\nNEEDLE again\nplain\n",
		"kelvin.txt":  "temperature \u212a here\nk lower\n",
		"unicode.txt": "κόσμε needle Σ\nfinal ς\n",
		"none.txt":    "nothing to see\n",
		"empty.txt":   "",
	}
	var paths []string
	for name, content := range files {
		writeWorkspaceSearchTestFile(t, root, name, content)
		paths = append(paths, name)
	}
	slices.Sort(paths)
	for _, options := range []workspaceSearchOptions{
		{Query: "needle"}, {Query: "NEEDLE"}, {Query: "needle", CaseSensitive: true}, {Query: "Needle", CaseSensitive: true},
		{Query: "k"}, {Query: "K", CaseSensitive: true}, {Query: "Σ"}, {Query: "σ"}, {Query: "ς", CaseSensitive: true},
		{Query: "absent"}, {Query: "needle", WholeWord: true}, {Query: "e.d", RegularExpr: true},
	} {
		want := scanWithoutPrefilter(t, root, paths, options, 100)
		got, err := searchWorkspaceFilesGoWithOptions(context.Background(), root, paths, options, 100)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("options %+v = %+v, err %v; reference %+v", options, got, err, want)
		}
	}
}

func TestWorkspaceSearchParallelScanKeepsPathOrderAndLimit(t *testing.T) {
	root := t.TempDir()
	var paths []string
	for i := range 300 {
		name := fmt.Sprintf("dir%d/file%03d.txt", i%9, i)
		body := "nothing here\n"
		if i%7 == 0 {
			body = fmt.Sprintf("needle one %d\nmore needle needle\n", i)
		}
		writeWorkspaceSearchTestFile(t, root, name, body)
		paths = append(paths, name)
	}
	options := workspaceSearchOptions{Query: "needle", CaseSensitive: true}
	for _, limit := range []int{1, 2, 3, 50, 131, 10_000} {
		want := scanWithoutPrefilter(t, root, paths, options, limit)
		got, err := searchWorkspaceFilesGoWithOptions(context.Background(), root, paths, options, limit)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("limit %d: %d matches, want %d; err %v", limit, len(got), len(want), err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, _ := searchWorkspaceFilesGoWithOptions(ctx, root, paths, options, 50); len(got) != 0 {
		t.Fatalf("canceled search returned %d matches", len(got))
	}
}

func TestWorkspaceSearchDenseLinePage(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceSearchTestFile(t, root, "dense.json", strings.Repeat("Id", workspaceSearchMaxFileSize/2))
	for _, regex := range []bool{false, true} {
		got, err := searchWorkspaceFilesGoWithOptions(t.Context(), root, []string{"dense.json"}, workspaceSearchOptions{Query: "id", RegularExpr: regex}, 500)
		if err != nil || len(got) != 500 || got[499].Column != 999 || len(got[499].Text) > workspaceSearchMaxText+6 {
			t.Fatalf("got %d matches, err=%v", len(got), err)
		}
	}
}

func BenchmarkWorkspaceSearchDenseLinePage(b *testing.B) {
	line := strings.Repeat("Id", workspaceSearchMaxFileSize/2)
	o := workspaceSearchOptions{Query: "id"}
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		count := 0
		visitWorkspaceMatches(ctx, line, o, nil, 500, func(start, end int, _ []int) {
			if workspaceSearchSnippet(line, start) != "" {
				count++
			}
		})
		if count != 500 {
			b.Fatal(count)
		}
	}
}

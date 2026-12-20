//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func BenchmarkFlitRanking(b *testing.B) {
	for _, n := range []int{500, 1000, 10000} {
		matches := make([]workspaceSearchMatch, n)
		for i := range matches {
			matches[i] = workspaceSearchMatch{Path: fmt.Sprintf("internal/pkg%04d/file.go", n-i), Line: 12, Column: 6, Text: "func Prompt() string {"}
		}
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			for b.Loop() {
				rankWorkspaceSearchMatches(matches, workspaceSearchOptions{Query: "prompt"})
			}
		})
	}
}

func BenchmarkFlitFrequent(b *testing.B) {
	root, dir := b.TempDir(), filepath.Join(b.TempDir(), "index")
	paths := make([]string, 1000)
	for i := range paths {
		paths[i] = fmt.Sprintf("file%04d.go", i)
		if i == 999 {
			paths[i] = "prompt.go"
		}
		if err := os.WriteFile(filepath.Join(root, paths[i]), []byte(strings.Repeat("func prompt() string { return value }\n", 10)), 0600); err != nil {
			b.Fatal(err)
		}
	}
	ctx := b.Context()
	if _, err := buildCodeSearchIndex(ctx, root, paths, nil, dir); err != nil {
		b.Fatal(err)
	}
	live, err := openLiveFlit(ctx, ctx, dir, root, paths, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer live.close()
	o := workspaceSearchOptions{Query: "prompt", IndexDirectory: dir, live: live}
	b.Run("stream", func(b *testing.B) {
		var elapsed time.Duration
		for b.Loop() {
			start := time.Now()
			o.rank = &searchRanking{preview: func(page []workspaceSearchMatch) {
				ranked := rankWorkspaceSearchMatches(page, o)
				elapsed += time.Since(start)
				if len(ranked) != codeSearchPageSize || ranked[0].Path != "prompt.go" {
					b.Fatal("missed exact filename on first page")
				}
			}}
			m, err := live.search(ctx, paths, o, codeSearchPageSize)
			if err != nil || len(m) != 10000 {
				b.Fatal(err, len(m))
			}
			rankWorkspaceSearchMatches(m, o)
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/preview")
	})
}

func TestFlitSearchRankingSignals(t *testing.T) {
	files := []workspaceSearchMatch{
		{Path: "docs/guide.md", Line: 1, Column: 1, Text: "prompt"},
		{Path: "cmd/run.go", Line: 2, Column: 1, Text: "prompt()"},
		{Path: "pkg/handler.go", Line: 30, Column: 6, Text: "func Prompt() error {"},
		{Path: "pkg/handler.go", Line: 3, Column: 4, Text: "// prompt"},
		{Path: "misc.go", Line: 1, Column: 5, Text: "BootPrompt"},
	}
	o := workspaceSearchOptions{Query: "prompt", rank: &searchRanking{}}
	for _, tc := range []struct {
		order searchOrder
		first string
	}{
		{byRelevance, "pkg/handler.go"}, {byPath, "cmd/run.go"}, {byFilename, "docs/guide.md"}, {byMatches, "pkg/handler.go"},
	} {
		o.rank.order = tc.order
		got := rankWorkspaceSearchMatches(files, o)
		if got[0].Path != tc.first || len(got) != len(files) {
			t.Fatalf("order %d: %+v", tc.order, got)
		}
		if tc.order == byRelevance && (got[0].Line != 3 || got[1].Line != 30) {
			t.Fatal("source order lost")
		}
	}
	o.rank.order = byRelevance
	o.rank.boost = map[string]int{"z.go": 15}
	pair := []workspaceSearchMatch{{Path: "a.go", Text: "prompt"}, {Path: "z.go", Text: "prompt"}}
	if got := rankWorkspaceSearchMatches(pair, o); got[0].Path != "z.go" {
		t.Fatal(got)
	}
}

func TestFlitStreamingGlobalRanking(t *testing.T) {
	root := t.TempDir()
	paths := make([]string, 80)
	for i := range paths {
		paths[i] = fmt.Sprintf("file%02d.go", i)
		body := strings.Repeat("// prompt\n", 10)
		if i == 79 {
			body = "func prompt() {}\n"
		}
		writeWorkspaceSearchTestFile(t, root, paths[i], body)
	}
	dir := buildZoektSearchTestIndex(t, root, paths, nil)
	ctx := t.Context()
	live, err := openLiveFlit(ctx, ctx, dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer live.close()
	o := workspaceSearchOptions{Query: "prompt", live: live, IndexDirectory: dir, rank: &searchRanking{}}
	var first []workspaceSearchMatch
	o.rank.preview = func(page []workspaceSearchMatch) { first = rankWorkspaceSearchMatches(page, o) }
	got, err := live.search(ctx, paths, o, codeSearchPageSize)
	if err != nil || len(first) != 500 || len(got) != 791 {
		t.Fatalf("preview %d complete %d err %v", len(first), len(got), err)
	}
	if ranked := rankWorkspaceSearchMatches(got, o); ranked[0].Path != paths[79] {
		t.Fatal("late definition did not reach the top")
	}
	o.rank.order = byModified
	live.mu.Lock()
	d := live.entry(paths[19])
	d.ModTime = 1 << 62
	live.delta[paths[19]] = flitChange{Entry: d}
	live.mu.Unlock()
	if ranked := rankWorkspaceSearchMatches(got, o); ranked[0].Path != paths[19] {
		t.Fatal("mtime order")
	}
}

func TestFlitSearchSortMenu(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%t", dark), func(t *testing.T) {
			h := menuTestApp(t)
			h.tester.SetDark(dark)
			h.app.pathCache = t.TempDir()
			useRealCodeWorkspace(t, h, map[string]string{"z.go": "prompt()\nprompt()", "a.go": "prompt()"})
			h.waitFor(t, "ready index", func() bool { return h.app.code.searchIndex.live != nil && !h.app.code.searchIndex.busy })
			h.app.code.sidebar = codeSidebarSearch
			h.app.code.searchOrder = byPath
			h.app.code.searchQuery = "prompt"
			h.app.beginCodeSearch()
			h.waitFor(t, "results", func() bool { return !h.app.code.searchRunning && len(h.app.code.searchResults) == 3 })
			if h.app.code.searchResults[0].Path != "a.go" {
				t.Fatal("initial path order")
			}
			token := h.app.code.searchToken
			h.refresh()
			if err := h.tester.Click("Sort search results"); err != nil {
				t.Fatal(err)
			}
			h.refresh()
			if err := h.tester.Click("Match count"); err != nil {
				t.Fatal(err)
			}
			h.waitFor(t, "match count", func() bool {
				return h.app.code.searchOrder == byMatches && !h.app.code.searchRunning && len(h.app.code.searchResults) == 3 && h.app.code.searchResults[0].Path == "z.go"
			})
			if token != h.app.code.searchToken {
				t.Fatal("sorting reran search")
			}
			h.app.resetCodeSearchIndex()
		})
	}
}

func TestFlitStreamingHeavyFileAndExactPage(t *testing.T) {
	root := t.TempDir()
	paths := []string{"big.go", "tail.go"}
	writeWorkspaceSearchTestFile(t, root, paths[1], "prompt")
	ctx := t.Context()
	o := workspaceSearchOptions{Query: "prompt", rank: &searchRanking{streaming: true}}
	for _, n := range []int{codeSearchPageSize + 60, codeSearchPageSize - 1} {
		writeWorkspaceSearchTestFile(t, root, paths[0], strings.Repeat("prompt\n", n))
		previews := 0
		o.rank.preview = func(page []workspaceSearchMatch) {
			previews++
			if len(page) != codeSearchPageSize {
				t.Fatalf("partial page: %d", len(page))
			}
		}
		got, err := searchWorkspaceFilesGoWithOptions(ctx, root, paths, o, codeSearchAllResults)
		if err != nil || len(got) != n+1 || got[n].Path != "tail.go" || previews > 1 || (previews == 1) != (n+1 > codeSearchPageSize) {
			t.Fatalf("got %d hits and %d previews, err %v", len(got), previews, err)
		}
	}
}

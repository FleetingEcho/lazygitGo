//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package flit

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
		matches := make([]Match, n)
		for i := range matches {
			matches[i] = Match{Path: fmt.Sprintf("internal/pkg%04d/file.go", n-i), Line: 12, Column: 6, Text: "func Prompt() string {"}
		}
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			for b.Loop() {
				Rank(matches, Options{Query: "prompt"})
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
	if _, err := Build(ctx, root, paths, nil, dir); err != nil {
		b.Fatal(err)
	}
	live, err := openLive(ctx, ctx, dir, root, paths, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer live.Close()
	o := Options{Query: "prompt", IndexDirectory: dir, Live: live}
	b.Run("stream", func(b *testing.B) {
		var elapsed time.Duration
		for b.Loop() {
			start := time.Now()
			o.Rank = &Ranking{Preview: func(page []Match) {
				ranked := Rank(page, o)
				elapsed += time.Since(start)
				if len(ranked) != PageSize || ranked[0].Path != "prompt.go" {
					b.Fatal("missed exact filename on first page")
				}
			}}
			m, err := live.search(ctx, paths, o, PageSize)
			if err != nil || len(m) != 10000 {
				b.Fatal(err, len(m))
			}
			Rank(m, o)
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/preview")
	})
}

func TestFlitSearchRankingSignals(t *testing.T) {
	files := []Match{
		{Path: "docs/guide.md", Line: 1, Column: 1, Text: "prompt"},
		{Path: "cmd/run.go", Line: 2, Column: 1, Text: "prompt()"},
		{Path: "pkg/handler.go", Line: 30, Column: 6, Text: "func Prompt() error {"},
		{Path: "pkg/handler.go", Line: 3, Column: 4, Text: "// prompt"},
		{Path: "misc.go", Line: 1, Column: 5, Text: "BootPrompt"},
	}
	o := Options{Query: "prompt", Rank: &Ranking{}}
	for _, tc := range []struct {
		order Order
		first string
	}{
		{ByRelevance, "pkg/handler.go"}, {ByPath, "cmd/run.go"}, {ByFilename, "docs/guide.md"}, {ByMatches, "pkg/handler.go"},
	} {
		o.Rank.Order = tc.order
		got := Rank(files, o)
		if got[0].Path != tc.first || len(got) != len(files) {
			t.Fatalf("order %d: %+v", tc.order, got)
		}
		if tc.order == ByRelevance && (got[0].Line != 3 || got[1].Line != 30) {
			t.Fatal("source order lost")
		}
	}
	o.Rank.Order = ByRelevance
	o.Rank.Boost = map[string]int{"z.go": 15}
	pair := []Match{{Path: "a.go", Text: "prompt"}, {Path: "z.go", Text: "prompt"}}
	if got := Rank(pair, o); got[0].Path != "z.go" {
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
		writeTestFile(t, root, paths[i], body)
	}
	dir := buildTestIndex(t, root, paths, nil)
	ctx := t.Context()
	live, err := openLive(ctx, ctx, dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	o := Options{Query: "prompt", Live: live, IndexDirectory: dir, Rank: &Ranking{}}
	var first []Match
	o.Rank.Preview = func(page []Match) { first = Rank(page, o) }
	got, err := live.search(ctx, paths, o, PageSize)
	if err != nil || len(first) != 500 || len(got) != 791 {
		t.Fatalf("preview %d complete %d err %v", len(first), len(got), err)
	}
	if ranked := Rank(got, o); ranked[0].Path != paths[79] {
		t.Fatal("late definition did not reach the top")
	}
	o.Rank.Order = ByModified
	live.mu.Lock()
	d := live.entry(paths[19])
	d.ModTime = 1 << 62
	live.delta[paths[19]] = fileChange{Entry: d}
	live.mu.Unlock()
	if ranked := Rank(got, o); ranked[0].Path != paths[19] {
		t.Fatal("mtime order")
	}
}

func TestFlitStreamingHeavyFileAndExactPage(t *testing.T) {
	root := t.TempDir()
	paths := []string{"big.go", "tail.go"}
	writeTestFile(t, root, paths[1], "prompt")
	ctx := t.Context()
	o := Options{Query: "prompt", Rank: &Ranking{Streaming: true}}
	for _, n := range []int{PageSize + 60, PageSize - 1} {
		writeTestFile(t, root, paths[0], strings.Repeat("prompt\n", n))
		previews := 0
		o.Rank.Preview = func(page []Match) {
			previews++
			if len(page) != PageSize {
				t.Fatalf("partial page: %d", len(page))
			}
		}
		got, err := scanFiles(ctx, root, paths, o, AllResults)
		if err != nil || len(got) != n+1 || got[n].Path != "tail.go" || previews > 1 || (previews == 1) != (n+1 > PageSize) {
			t.Fatalf("got %d hits and %d previews, err %v", len(got), previews, err)
		}
	}
}

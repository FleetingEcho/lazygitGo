//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package flit

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestFlitPerformance is opt-in. Run each fixture in a separate process to
// measure peak RSS. See docs/performance.md for the exact measurement scope.
func TestFlitPerformance(t *testing.T) {
	fixture := os.Getenv("FLIT_PERF")
	if fixture == "" {
		t.Skip("set FLIT_PERF to kernel, logs or json")
	}
	root := t.TempDir()
	var paths, queries []string
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const marker = "ConnectionTimeoutException"
	switch fixture {
	case "kernel":
		root = os.Getenv("FLIT_ROOT")
		if !filepath.IsAbs(root) {
			t.Fatal("FLIT_ROOT must be an absolute path")
		}
		listing, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
		check(err)
		for _, name := range strings.Split(string(listing), "\x00") {
			if name == "" {
				continue
			}
			st, err := os.Lstat(filepath.Join(root, name))
			check(err)
			if st.Mode().IsRegular() {
				paths = append(paths, name)
			}
		}
		queries = []string{"spin_lock_irqsave", "dma_alloc_coherent", "TODO", "prompt", "properties", "内存管理", "错误", "CPU 的", "müller", "привет", "re:spin_(lock|unlock)_irqsave", "re:static .*_probe\\(", "re:错误|内存"}
	case "logs", "json":
		count := 1
		block := bytes.Repeat([]byte("x"), 1<<20)
		if fixture == "logs" {
			count = 14
			block = bytes.Repeat([]byte("2026-12-20 INFO worker finished\n"), 1<<15)
		}
		for i := range count {
			name := fmt.Sprintf("server-%02d.log", i)
			if fixture == "json" {
				name = "data.json"
			}
			paths = append(paths, name)
			file, err := os.Create(filepath.Join(root, name))
			check(err)
			write := func(text string) { _, err := file.WriteString(text); check(err) }
			if fixture == "json" {
				write("{\"payload\":\"")
			}
			for j := range 150 {
				_, err = file.Write(block)
				check(err)
				if j == 73 {
					write(marker)
					if fixture == "logs" {
						write("\n")
					}
				}
			}
			if fixture == "json" {
				write("\"}")
			}
			check(file.Close())
		}
		queries = []string{marker, strings.ToLower(marker)}
		if fixture == "logs" {
			queries = append(queries, "re:Timeout[A-Z]xception")
		}
	default:
		t.Fatal("unknown FLIT_PERF", fixture)
	}
	ctx := t.Context()
	measure := func(label string, run func() time.Duration) {
		samples := make([]time.Duration, 5)
		run()
		for i := range samples {
			samples[i] = run()
		}
		ordered := slices.Clone(samples)
		slices.Sort(ordered)
		t.Logf("%s median=%v samples=%v", label, ordered[2], samples)
	}
	var live *Live
	defer func() {
		if live != nil {
			live.Close()
		}
	}()
	dir := filepath.Join(t.TempDir(), "index")
	waitBlocks := func() {
		for _, job := range live.large {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-job.ready:
			}
			check(job.err)
		}
	}
	measure("build", func() time.Duration {
		if live != nil {
			live.Close()
			live = nil
		}
		check(os.RemoveAll(dir))
		start := time.Now()
		_, err := Build(ctx, root, paths, nil, dir)
		check(err)
		live, err = openLive(ctx, ctx, dir, root, paths, nil)
		check(err)
		waitBlocks()
		return time.Since(start)
	})
	info := live.Info()
	t.Logf("fixture=%s regular=%d indexed=%d blocks_files=%d cache_bytes=%d", fixture, len(paths), info.Documents, len(live.large), DiskBytes(dir))
	if fixture != "kernel" && len(live.large) != len(paths) {
		t.Fatal("missing block index")
	}
	ignoreCase := []string{"prompt", "properties", "内存管理", "错误", "CPU 的", "müller", "привет", strings.ToLower(marker)}
	for _, q := range queries {
		var counts map[string]int
		var pages []time.Duration
		measure(q+" all", func() time.Duration {
			var first time.Duration
			// "re:" marks a regular expression.
			pattern, regular := strings.CutPrefix(q, "re:")
			o := Options{Query: pattern, RegularExpr: regular, CaseSensitive: !slices.Contains(ignoreCase, q), IndexDirectory: dir, Live: live, Rank: &Ranking{}}
			start := time.Now()
			o.Rank.Preview = func(page []Match) {
				// A short page is what ordinary files gave before the large ones.
				if len(page) == 0 || len(page) > PageSize {
					t.Fatalf("unexpected page length %d", len(page))
				}
				rows := resultRows(Rank(page, o))
				first = time.Since(start)
				if len(rows) < len(page) {
					t.Fatal("incomplete page")
				}
			}
			hits, err := searchIndexed(ctx, root, paths, o, PageSize)
			check(err)
			rows := resultRows(Rank(hits, o))
			elapsed := time.Since(start)
			byFile := map[string]int{}
			for _, hit := range hits {
				byFile[hit.Path]++
			}
			if len(rows) != len(hits)+len(byFile) || o.Rank.LargeTruncated || len(hits) == 0 && q != "привет" || counts != nil && !maps.Equal(byFile, counts) {
				t.Fatal("inconsistent results", q)
			}
			if fixture != "kernel" && (len(hits) != len(paths) || len(byFile) != len(paths)) {
				t.Fatal("missing marker", q)
			}
			if len(hits) > PageSize && first == 0 {
				t.Fatal("missing first page")
			}
			counts = byFile
			pages = append(pages, first)
			return elapsed
		})
		pages = pages[1:]
		ordered := slices.Clone(pages)
		slices.Sort(ordered)
		total := 0
		for _, n := range counts {
			total += n
		}
		if total > PageSize {
			t.Logf("%s matches=%d files=%d first500=%v samples=%v", q, total, len(counts), ordered[2], pages)
		} else {
			t.Logf("%s matches=%d files=%d", q, total, len(counts))
		}
	}
	if fixture == "kernel" {
		measure("check after a search", func() time.Duration {
			start := time.Now()
			if live.verifyFiles(); live.rerun.Load() {
				t.Fatal("the fixture changed")
			}
			return time.Since(start)
		})
	}
	if fixture == "logs" {
		name := paths[0]
		extra := bytes.Repeat([]byte("2026-12-20 INFO worker finished\n"), 1<<15)
		measure("append refresh", func() time.Duration {
			file, err := os.OpenFile(filepath.Join(root, name), os.O_WRONLY|os.O_APPEND, 0600)
			check(err)
			_, err = file.Write(extra)
			check(err)
			check(file.Close())
			start := time.Now()
			live.Changed(name, false)
			live.flush()
			waitBlocks()
			elapsed := time.Since(start)
			if live.large[name].blocks.Stamp.Size <= 150<<20 {
				t.Fatal("stale log index")
			}
			return elapsed
		})
	}
}

type resultRow struct {
	path           string
	match, matches int
}

// resultRows groups matches under their file as a result list does, so the
// times cover everything up to a list that is ready to draw.
func resultRows(matches []Match) []resultRow {
	var rows []resultRow
	for first := 0; first < len(matches); {
		path, end := matches[first].Path, first+1
		for end < len(matches) && matches[end].Path == path {
			end++
		}
		rows = append(rows, resultRow{path: path, match: -1, matches: end - first})
		for match := first; match < end; match++ {
			rows = append(rows, resultRow{path: path, match: match})
		}
		first = end
	}
	return rows
}

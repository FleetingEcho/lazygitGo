//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package flit

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/flitindex"
)

func testLargeLive(t *testing.T, root string, paths []string) *Live {
	t.Helper()
	dir := buildTestIndex(t, root, paths, nil)
	l, err := openLive(t.Context(), t.Context(), dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	return l
}

func TestFlitLargeBoundaryAndPreview(t *testing.T) {
	root := t.TempDir()
	paths := []string{"events.json", "ordinary.go"}
	prefix := "first\r\n" + strings.Repeat("x", flitindex.BlockSize-10) + " "
	body := prefix + "KelvinValue " + strings.Repeat("a", 8<<20) + " needle"
	writeTestFile(t, root, paths[0], body)
	writeTestFile(t, root, paths[1], "kelvinValue")
	l := testLargeLive(t, root, paths)
	var page []Match
	o := Options{Query: "kelvinvalue", WholeWord: true, Rank: &Ranking{Preview: func(p []Match) { page = p }}}
	got, err := l.search(t.Context(), paths, o, PageSize)
	if err != nil || len(page) != 1 || page[0].Path != "ordinary.go" || len(got) != 2 {
		t.Fatalf("page=%v got=%v err=%v", page, got, err)
	}
	m := got[1]
	if m.Line != 2 || m.Column != len(prefix)-6 || m.large == nil || m.large.offset != int64(len(prefix)) {
		t.Fatal(m)
	}
	_, hit, _, err := ReadLargePreview(root, m)
	if err != nil || hit != "KelvinValue" {
		t.Fatal(hit, err)
	}
	got, err = l.search(t.Context(), paths, Options{Query: "needle"}, 10)
	if err != nil || len(got) != 1 || got[0].Column != strings.Index(body, "needle")-6 {
		t.Fatal(got, err)
	}
	got, err = l.search(t.Context(), paths, Options{Query: "needle", Exclude: "*.json"}, 10)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	got, err = l.search(t.Context(), paths, Options{Query: "nee.le", RegularExpr: true}, 10)
	if err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Fatal(got, err)
	}
	writeTestFile(t, root, paths[0], "replaced")
	if _, _, _, err := ReadLargePreview(root, m); err == nil {
		t.Fatal("stale preview")
	}
}

func TestFlitLargeAppendAndRotation(t *testing.T) {
	root := t.TempDir()
	paths := []string{"events.log"}
	path := filepath.Join(root, paths[0])
	body := strings.Repeat("ordinary log entry\n", 450000)
	writeTestFile(t, root, paths[0], body+"partial")
	l := testLargeLive(t, root, paths)
	check := func(query string, regex bool, want int) {
		t.Helper()
		hits, err := l.search(t.Context(), paths, Options{Query: query, RegularExpr: regex}, 20)
		if err != nil || len(hits) != want {
			t.Fatalf("%s got %v err %v", query, hits, err)
		}
	}
	check("partial", false, 1)
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.WriteString("Complete\r\nsecondMarker\n"); err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	update := func() { l.Changed(paths[0], false); l.flush() }
	update()
	check("partialComplete", false, 1)
	check("^second[Mm]arker$", true, 1)
	entries, err := os.ReadDir(filepath.Join(l.dir, largeCacheDir))
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	if err = os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, root, paths[0], body+"differentMarker")
	update()
	check("partialComplete", false, 0)
	check("differentMarker", false, 1)
	writeTestFile(t, root, paths[0], body+"\x00differentMarker")
	update()
	check("differentMarker", false, 0)
}

func TestFlitLargeBudgetAndCancel(t *testing.T) {
	root := t.TempDir()
	paths := []string{"big.log"}
	writeTestFile(t, root, paths[0], strings.Repeat("z", MaxFileSize+1))
	dir := buildTestIndex(t, root, paths, nil)
	l, err := openLiveWithLimit(t.Context(), t.Context(), dir, root, paths, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if len(l.large) != 0 || len(l.Info().Skipped) != 1 || l.Info().Skipped[0].Name != "big.log" {
		t.Fatal(l.Info())
	}
	l.largeLimit = DefaultLargeLimit
	l.limit = MaxFileSize
	l.scheduleLarge()
	if len(l.large) != 0 {
		t.Fatal("repository budget exceeded")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = l.searchLarge(ctx, []*largeSearchFile{{ready: make(chan struct{})}}, Options{Query: "x"}, 1); err != context.Canceled {
		t.Fatal(err)
	}
}

// Opt in to the real I/O and disk cost of a two-gigabyte log directory.
func TestFlitLargeLogDirectory(t *testing.T) {
	if os.Getenv("FLIT_LARGE_TEST") == "" {
		t.Skip("set FLIT_LARGE_TEST for the 2 GiB log fixture")
	}
	root := t.TempDir()
	block := bytes.Repeat([]byte("2026-12-20 INFO worker finished\n"), flitindex.BlockSize/32)
	if len(block) != flitindex.BlockSize {
		t.Fatal(len(block))
	}
	var paths []string
	for i := range 14 {
		name := fmt.Sprintf("server-%02d.log", i)
		paths = append(paths, name)
		f, err := os.Create(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		for j := range 150 {
			if _, err = f.Write(block); err != nil {
				t.Fatal(err)
			}
			if j == 73 {
				if _, err = fmt.Fprintln(f, "ConnectionTimeoutException"); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	l := testLargeLive(t, root, paths)
	for _, job := range l.large {
		<-job.ready
	}
	t.Logf("indexed %d logs in %v, cache %d bytes", len(l.large), time.Since(start), DiskBytes(l.dir))
	query := func() {
		start := time.Now()
		hits, err := l.search(t.Context(), paths, Options{Query: "ConnectionTimeoutException"}, 500)
		if err != nil || len(hits) != len(paths) {
			t.Fatal(len(hits), err)
		}
		t.Logf("14 hits in %v", time.Since(start))
	}
	query()
	query()
}

func TestFlitLargeDenseResultLimit(t *testing.T) {
	root := t.TempDir()
	paths := []string{"events.log"}
	writeTestFile(t, root, paths[0], strings.Repeat("INFO\n", 1800000))
	l := testLargeLive(t, root, paths)
	o := Options{Query: "INFO", Rank: &Ranking{}}
	hits, err := l.search(t.Context(), paths, o, AllResults)
	if err != nil || !o.Rank.LargeTruncated || len(hits) != largeResultLimit || hits[len(hits)-1].Line != largeResultLimit {
		t.Fatal(len(hits), err)
	}
}

func TestFlitLargeDiskSnapshot(t *testing.T) {
	root := t.TempDir()
	paths := []string{"log.txt"}
	writeTestFile(t, root, paths[0], strings.Repeat("x", MaxFileSize)+"findme")
	dir := buildTestIndex(t, root, paths, nil)
	o := Options{Query: "findme", IndexDirectory: dir}
	for range 2 {
		hits, err := searchIndexed(t.Context(), root, paths, o, 10)
		if err != nil || len(hits) != 1 || hits[0].Column != MaxFileSize+1 || hits[0].large == nil {
			t.Fatal(hits, err)
		}
	}
}

//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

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

func testLargeLive(t *testing.T, root string, paths []string) *liveFlit {
	t.Helper()
	dir := buildFlitSearchTestIndex(t, root, paths, nil)
	l, err := openLiveFlit(t.Context(), t.Context(), dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.close)
	return l
}

func TestFlitLargeBoundaryAndPreview(t *testing.T) {
	root := t.TempDir()
	paths := []string{"events.json", "ordinary.go"}
	prefix := "first\r\n" + strings.Repeat("x", flitindex.BlockSize-10) + " "
	body := prefix + "KelvinValue " + strings.Repeat("a", 8<<20) + " needle"
	writeWorkspaceSearchTestFile(t, root, paths[0], body)
	writeWorkspaceSearchTestFile(t, root, paths[1], "kelvinValue")
	l := testLargeLive(t, root, paths)
	var page []workspaceSearchMatch
	o := workspaceSearchOptions{Query: "kelvinvalue", WholeWord: true, rank: &searchRanking{preview: func(p []workspaceSearchMatch) { page = p }}}
	got, err := l.search(t.Context(), paths, o, codeSearchPageSize)
	if err != nil || len(page) != 1 || page[0].Path != "ordinary.go" || len(got) != 2 {
		t.Fatalf("page=%v got=%v err=%v", page, got, err)
	}
	m := got[1]
	if m.Line != 2 || m.Column != len(prefix)-6 || m.large == nil || m.large.offset != int64(len(prefix)) {
		t.Fatal(m)
	}
	_, hit, _, err := readLargePreview(root, m)
	if err != nil || hit != "KelvinValue" {
		t.Fatal(hit, err)
	}
	got, err = l.search(t.Context(), paths, workspaceSearchOptions{Query: "needle"}, 10)
	if err != nil || len(got) != 1 || got[0].Column != strings.Index(body, "needle")-6 {
		t.Fatal(got, err)
	}
	got, err = l.search(t.Context(), paths, workspaceSearchOptions{Query: "needle", Exclude: "*.json"}, 10)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	got, err = l.search(t.Context(), paths, workspaceSearchOptions{Query: "nee.le", RegularExpr: true}, 10)
	if err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Fatal(got, err)
	}
	writeWorkspaceSearchTestFile(t, root, paths[0], "replaced")
	if _, _, _, err := readLargePreview(root, m); err == nil {
		t.Fatal("stale preview")
	}
}

func TestFlitLargeAppendAndRotation(t *testing.T) {
	root := t.TempDir()
	paths := []string{"events.log"}
	path := filepath.Join(root, paths[0])
	body := strings.Repeat("ordinary log entry\n", 450000)
	writeWorkspaceSearchTestFile(t, root, paths[0], body+"partial")
	l := testLargeLive(t, root, paths)
	check := func(query string, regex bool, want int) {
		t.Helper()
		hits, err := l.search(t.Context(), paths, workspaceSearchOptions{Query: query, RegularExpr: regex}, 20)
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
	update := func() { l.mark(paths[0], false); l.flush() }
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
	writeWorkspaceSearchTestFile(t, root, paths[0], body+"differentMarker")
	update()
	check("partialComplete", false, 0)
	check("differentMarker", false, 1)
	writeWorkspaceSearchTestFile(t, root, paths[0], body+"\x00differentMarker")
	update()
	check("differentMarker", false, 0)
}

func TestFlitLargeBudgetAndCancel(t *testing.T) {
	root := t.TempDir()
	paths := []string{"big.log"}
	writeWorkspaceSearchTestFile(t, root, paths[0], strings.Repeat("z", workspaceSearchMaxFileSize+1))
	dir := buildFlitSearchTestIndex(t, root, paths, nil)
	l, err := openLiveFlitWithLimit(t.Context(), t.Context(), dir, root, paths, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	if len(l.large) != 0 || !strings.Contains(l.info().oversized, "big.log") {
		t.Fatal(l.info())
	}
	l.largeLimit = largeLimitBytes(0)
	l.limit = workspaceSearchMaxFileSize
	l.scheduleLarge()
	if len(l.large) != 0 {
		t.Fatal("repository budget exceeded")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = l.searchLarge(ctx, []*largeSearchFile{{ready: make(chan struct{})}}, workspaceSearchOptions{Query: "x"}, 1); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestFlitLargeReadOnlyDialog(t *testing.T) {
	for _, dark := range []bool{false, true} {
		h := menuTestApp(t)
		h.tester.SetDark(dark)
		h.app.pathUserData = t.TempDir()
		h.app.snapshot.Root = t.TempDir()
		name := "events.log"
		writeWorkspaceSearchTestFile(t, h.app.snapshot.Root, name, "one\nreadOnlyMarker\nthree")
		st, err := os.Stat(filepath.Join(h.app.snapshot.Root, name))
		if err != nil {
			t.Fatal(err)
		}
		m := workspaceSearchMatch{Path: name, Line: 2, Column: 1, large: &largeLocation{offset: 4, length: 14, stamp: largeStamp(st)}}
		h.app.code.searchResults = []workspaceSearchMatch{m}
		if h.app.hasWritableSearchResults() {
			t.Fatal("large file exposed to replace")
		}
		h.app.openCodeSearchMatch(m)
		h.waitFor(t, "preview", func() bool { return h.app.confirm != nil })
		if !h.app.confirm.informational || h.app.code.documents[name] != nil || !h.tester.HasText("Large file preview (read-only)") {
			t.Fatal(dark, h.texts())
		}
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
	t.Logf("indexed %d logs in %v, cache %d bytes", len(l.large), time.Since(start), codeSearchIndexDiskBytes(l.dir))
	query := func() {
		start := time.Now()
		hits, err := l.search(t.Context(), paths, workspaceSearchOptions{Query: "ConnectionTimeoutException"}, 500)
		if err != nil || len(hits) != len(paths) {
			t.Fatal(len(hits), err)
		}
		t.Logf("14 hits in %v", time.Since(start))
	}
	query()
	query()
}

func TestFlitLargeExplicitIgnoredScope(t *testing.T) {
	root := t.TempDir()
	runGitIn(t, root, "init", "--quiet")
	writeWorkspaceSearchTestFile(t, root, ".gitignore", "*.log\n")
	writeWorkspaceSearchTestFile(t, root, "logs/private.log", strings.Repeat("x", workspaceSearchMaxFileSize)+"privateMarker")
	writeWorkspaceSearchTestFile(t, root, "logs/listed.json", strings.Repeat("x", workspaceSearchMaxFileSize)+"privateMarker")
	paths := []string{"logs/listed.json"}
	l := testLargeLive(t, root, paths)
	o := workspaceSearchOptions{Folder: "logs", Query: "privateMarker"}
	listed := scopedCodeSearchPaths(t.Context(), root, paths, o, nil)
	got, err := l.search(t.Context(), listed, o, 20)
	if err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	got, err = l.search(t.Context(), paths, workspaceSearchOptions{Query: o.Query}, 20)
	if err != nil || len(got) != 1 || got[0].Path != paths[0] {
		t.Fatal(got, err)
	}
	cached, err := os.ReadDir(filepath.Join(l.dir, largeCacheDir))
	if err != nil || len(cached) != 1 {
		t.Fatal(cached, err)
	}
}

func TestFlitLargeMixedWorkspaceReplace(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	h.app.pathUserData = t.TempDir()
	body := strings.Repeat("a", workspaceSearchMaxFileSize) + "needle"
	root := useRealCodeWorkspace(t, h, map[string]string{"small.txt": "needle", "events.log": body})
	h.waitFor(t, "live large index", func() bool { return h.app.code.searchIndex.live != nil && !h.app.code.searchIndex.busy })
	h.app.code.searchQuery = "needle"
	h.app.code.searchReplaceQuery = "changed"
	h.app.beginCodeSearch()
	h.waitFor(t, "both files", func() bool { return !h.app.code.searchRunning })
	if len(h.app.code.searchResults) != 2 || h.app.code.searchNotice == "" {
		t.Fatalf("matches=%v error=%s notice=%s", h.app.code.searchResults, h.app.code.searchError, h.app.code.searchNotice)
	}
	h.app.startCodeSearchReplaceAll()
	h.waitFor(t, "replace", func() bool { return !h.app.code.searchReplaceRunning && !h.app.code.searchRunning })
	for name, want := range map[string]string{"small.txt": "changed", "events.log": body} {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(got) != want {
			t.Fatal(name, err, len(got))
		}
	}
	h.app.resetCodeSearchIndex()
}

func TestFlitLargeDenseResultLimit(t *testing.T) {
	root := t.TempDir()
	paths := []string{"events.log"}
	writeWorkspaceSearchTestFile(t, root, paths[0], strings.Repeat("INFO\n", 1800000))
	l := testLargeLive(t, root, paths)
	o := workspaceSearchOptions{Query: "INFO", rank: &searchRanking{}}
	hits, err := l.search(t.Context(), paths, o, codeSearchAllResults)
	if err != nil || !o.rank.largeTruncated || len(hits) != largeResultLimit || hits[len(hits)-1].Line != largeResultLimit {
		t.Fatal(len(hits), err)
	}
}

func TestFlitLargeDiskSnapshot(t *testing.T) {
	root := t.TempDir()
	paths := []string{"log.txt"}
	writeWorkspaceSearchTestFile(t, root, paths[0], strings.Repeat("x", workspaceSearchMaxFileSize)+"findme")
	dir := buildFlitSearchTestIndex(t, root, paths, nil)
	o := workspaceSearchOptions{Query: "findme", IndexDirectory: dir}
	for range 2 {
		hits, err := searchWorkspaceFilesIndexed(t.Context(), root, paths, o, 10)
		if err != nil || len(hits) != 1 || hits[0].Column != workspaceSearchMaxFileSize+1 || hits[0].large == nil {
			t.Fatal(hits, err)
		}
	}
}

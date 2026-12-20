//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestTrigramKernelEndToEnd builds the trigram index of a real worktree through
// the app's own code path and compares first pages with the built-in matcher.
// It is skipped unless TRIG_ROOT names a checked-out Git worktree.
func TestTrigramKernelEndToEnd(t *testing.T) {
	root := os.Getenv("TRIG_ROOT")
	if root == "" {
		t.Skip("TRIG_ROOT is not set")
	}
	listing, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, p := range strings.Split(string(listing), "\x00") {
		if info, statErr := os.Lstat(filepath.Join(root, p)); p != "" && statErr == nil && info.Mode().IsRegular() {
			paths = append(paths, p)
		}
	}
	directory := filepath.Join(t.TempDir(), "index")
	started := time.Now()
	info, err := buildCodeSearchIndex(context.Background(), root, paths, nil, directory)
	if err != nil || info.status != codeSearchIndexReady {
		t.Fatalf("build = %+v, %v", info, err)
	}
	t.Logf("built %d documents, %.1f MB, in %v", info.documents, float64(info.bytes)/1e6, time.Since(started).Round(time.Millisecond))
	phase := func(label string, run func()) {
		start := time.Now()
		run()
		t.Logf("  %-34s %v", label, time.Since(start).Round(time.Millisecond))
	}
	phase("inspect (manifest + stat all files)", func() {
		_, _ = inspectCodeSearchIndex(context.Background(), root, paths, nil, directory)
	})
	phase("load manifest", func() { _, _ = loadCodeSearchIndexManifest(directory) })
	phase("candidates", func() {
		_, _ = codeSearchIndexCandidates(context.Background(), directory, workspaceSearchOptions{Query: "spin_lock_irqsave", CaseSensitive: true})
	})
	for _, options := range []workspaceSearchOptions{
		{Query: "hello world", CaseSensitive: true},
		{Query: "dma_alloc_coherent"},
		{Query: `xa_(load|store)\(`, RegularExpr: true, CaseSensitive: true},
		{Query: "spin_lock_irqsave", WholeWord: true},
		{Query: "EXPORT_SYMBOL_GPL", CaseSensitive: true},
		// Not selective for the index, so the built-in scanner reads every file.
		{Query: "zzqqx", CaseSensitive: true},
		{Query: "zzqqx"},
		{Query: `\bqqzx\w+`, RegularExpr: true},
		{Query: "TODO", CaseSensitive: true},
	} {
		start := time.Now()
		options.IndexDirectory = directory
		got, backend, searchErr := searchWorkspaceFilesWithOptions(context.Background(), root, paths, options, 50)
		indexed := time.Since(start)
		if searchErr != nil || (backend != workspaceSearchBackendZoekt && backend != workspaceSearchBackendGo) {
			t.Fatalf("%q: backend %v, err %v", options.Query, backend, searchErr)
		}
		options.IndexDirectory = ""
		start = time.Now()
		want, searchErr := searchWorkspaceFilesGoWithOptions(context.Background(), root, paths, options, 50)
		native := time.Since(start)
		if searchErr != nil || !slices.Equal(got, want) {
			t.Fatalf("%q: indexed first page differs from the built-in matcher\n got %d, want %d", options.Query, len(got), len(want))
		}
		t.Logf("%-22q backend=%v %d matches   indexed %-8v built-in %v", options.Query, backend, len(got), indexed.Round(time.Millisecond), native.Round(time.Millisecond))
	}
}

package flit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func requireIndexing(t *testing.T) {
	t.Helper()
	if !Supported() {
		t.Skip("the index is not available on this platform")
	}
}

func makeGrowthRepository(t *testing.T) (string, []string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(filepath.Join(root, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	contents := strings.Repeat("package sample\nfunc RepeatedSearchTerm() string { return \"needle\" }\n", 80)
	if err := os.WriteFile(filepath.Join(root, "pkg", "sample.go"), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, []string{"pkg/sample.go"}
}

// Reopening the same unchanged repository must not accumulate index files.
func TestRepeatedFlitInspectionDoesNotGrowDiskUsage(t *testing.T) {
	requireIndexing(t)
	root, paths := makeGrowthRepository(t)
	directory := filepath.Join(t.TempDir(), "index")
	ctx := context.Background()

	var sizes []int64
	var statuses []Status
	for generation := 0; generation < 6; generation++ {
		info, err := Inspect(ctx, root, paths, nil, directory)
		if err != nil {
			t.Fatalf("generation %d inspect: %v", generation, err)
		}
		if info.Status == StatusMissing || info.Status == StatusStale {
			info, err = Build(ctx, root, paths, nil, directory)
			if err != nil {
				t.Fatalf("generation %d build: %v", generation, err)
			}
		}
		if info.Status != StatusReady {
			t.Fatalf("generation %d status = %v; info=%+v", generation, info.Status, info)
		}
		statuses = append(statuses, info.Status)
		sizes = append(sizes, DiskBytes(directory))
	}
	t.Logf("sizes=%v statuses=%v", sizes, statuses)
	if sizes[len(sizes)-1] > sizes[0] {
		t.Fatalf("unchanged repository index grew from %d to %d bytes across inspections", sizes[0], sizes[len(sizes)-1])
	}
}

func TestForcedFlitRebuildDoesNotAccumulateGenerations(t *testing.T) {
	requireIndexing(t)
	root, paths := makeGrowthRepository(t)
	directory := filepath.Join(t.TempDir(), "index")
	ctx := context.Background()
	var sizes []int64
	for generation := 0; generation < 6; generation++ {
		info, err := Build(ctx, root, paths, nil, directory)
		if err != nil {
			t.Fatalf("generation %d build: %v", generation, err)
		}
		if info.Status != StatusReady {
			t.Fatalf("generation %d status = %v; info=%+v", generation, info.Status, info)
		}
		sizes = append(sizes, DiskBytes(directory))
	}
	entries, _ := os.ReadDir(directory)
	var names []string
	shardCount := 0
	for _, entry := range entries {
		names = append(names, entry.Name())
		if entry.Name() == indexFile {
			shardCount++
		}
	}
	t.Logf("sizes=%v directory=%v", sizes, names)
	if shardCount != 1 || sizes[len(sizes)-1] > sizes[0]+64 {
		t.Fatalf("forced rebuilds accumulated index data: sizes=%v shards=%d directory=%v", sizes, shardCount, names)
	}
}

func growPastSourceBudget(t *testing.T, root, name string) {
	t.Helper()
	// A small budget keeps the fixture a small file, under the size at which a
	// file is left out of the index altogether.
	previous := SourceLimit()
	SetSourceLimit(64 << 10)
	t.Cleanup(func() { SetSourceLimit(previous) })
	path := filepath.Join(root, name)
	if err := os.WriteFile(path, []byte("oversized source fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, SourceLimit()+1); err != nil {
		t.Fatal(err)
	}
}

func TestFlitSourceBudgetSkipsIndexWithoutLosingNativeSearch(t *testing.T) {
	requireIndexing(t)
	root, paths := makeGrowthRepository(t)
	growPastSourceBudget(t, root, "huge.dat")
	paths = append([]string{"huge.dat"}, paths...)
	directory := filepath.Join(t.TempDir(), "index")
	ctx := context.Background()

	info, err := Build(ctx, root, paths, nil, directory)
	if !errors.Is(err, ErrSourceBudget) || info.Status != StatusUnavailable {
		t.Fatalf("oversized build = info %+v, err %v", info, err)
	}
	if _, statErr := os.Stat(directory); !os.IsNotExist(statErr) {
		t.Fatalf("oversized repository left index data behind: %v", statErr)
	}
	options := Options{Query: "needle", IndexDirectory: directory}
	if _, err := searchIndexed(ctx, root, paths, options, 10); !errors.Is(err, ErrIndexRequired) {
		t.Fatalf("over-budget repository search error = %v, want the index requirement", err)
	}
}

// Binary and oversized files stay out of the index; data files of any
// reasonable size go in, and the ones that are left out are reported.
func TestFlitIndexSkipsOnlyBinaryAndOversizedFiles(t *testing.T) {
	requireIndexing(t)
	if skipsFile("src/app.go", 10<<10) {
		t.Fatal("an ordinary source file is skipped")
	}
	for _, name := range []string{"dist/app.min.js", "web/package-lock.json", "icons/logo.svg", "build/app.js.map"} {
		if skipsFile(name, MaxFileSize) {
			t.Errorf("%s is a text file and should be indexed", name)
		}
	}
	for _, name := range []string{"img/photo.png", "bin/tool.exe", "lib/libx.so"} {
		if !skipsFile(name, 10) {
			t.Errorf("%s is binary and should be left out", name)
		}
	}
	if !skipsFile("include/registers.h", MaxFileSize+1) || skipsFile("include/registers.h", MaxFileSize) {
		t.Error("a source file is limited to 8 MiB")
	}
	if !skipsFile("data/dump.json", MaxFileSize+1) || skipsFile("data/dump.json", MaxFileSize) {
		t.Error("a data file is limited to 8 MiB")
	}
	big := OversizedFiles(map[string]File{
		"a/huge.json": {Present: true, Size: MaxFileSize + 10},
		"b/big.png":   {Present: true, Size: 1 << 30},
		"c/ok.json":   {Present: true, Size: 1 << 20},
	})
	if len(big) != 1 || big[0].Name != "a/huge.json" {
		t.Fatalf("oversized = %v", big)
	}

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "small.go"), []byte("package app // findme in an indexed file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bundle.min.js"), []byte("var a = 'findme in a skipped file'"), 0o600); err != nil {
		t.Fatal(err)
	}
	paths := []string{"small.go", "bundle.min.js"}
	directory := filepath.Join(t.TempDir(), "index")
	info, err := Build(context.Background(), root, paths, nil, directory)
	if err != nil || info.Status != StatusReady {
		t.Fatalf("build = %+v, %v", info, err)
	}
	if info.Documents != 2 {
		t.Fatalf("indexed %d documents, want both text files", info.Documents)
	}
	matches, err := searchIndexed(context.Background(), root, paths,
		Options{Query: "findme", IndexDirectory: directory}, 10)
	if err != nil || len(matches) != 2 {
		t.Fatalf("matches = %+v, err = %v: the skipped file was not searched", matches, err)
	}
}

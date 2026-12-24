//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package flit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// benchmarkIndex creates a fixed repository once. The candidate
// query matches only a few files, making freshness-check and full-scan costs
// easy to compare as the number of repository files grows.
func benchmarkIndex(b *testing.B, fileCount int) (root string, paths []string, directory string) {
	b.Helper()
	root = b.TempDir()
	paths = make([]string, 0, fileCount)
	for index := range fileCount {
		name := fmt.Sprintf("file-%04d.txt", index)
		content := fmt.Sprintf("ordinary source line %d\n", index)
		if index%97 == 0 {
			content += "needle on the matching line\n"
		}
		filename := filepath.Join(root, name)
		if err := os.WriteFile(filename, []byte(content), 0o644); err != nil {
			b.Fatal(err)
		}
		paths = append(paths, name)
	}
	directory = filepath.Join(b.TempDir(), "index")
	info, err := Build(context.Background(), root, paths, nil, directory)
	if err != nil || info.Status != StatusReady {
		b.Fatalf("build benchmark index: %+v, %v", info, err)
	}
	return root, paths, directory
}

func BenchmarkIndexedSearch(b *testing.B) {
	for _, fileCount := range []int{200, 2000} {
		b.Run(fmt.Sprintf("%d_files", fileCount), func(b *testing.B) {
			root, paths, directory := benchmarkIndex(b, fileCount)
			options := Options{Query: "needle", CaseSensitive: true, IndexDirectory: directory}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				matches, err := searchIndexed(context.Background(), root, paths, options, PageSize)
				if err != nil || len(matches) == 0 {
					b.Fatalf("indexed candidate search = %d matches, err=%v", len(matches), err)
				}
			}
		})
	}
}

func BenchmarkScan(b *testing.B) {
	for _, fileCount := range []int{200, 2000} {
		b.Run(fmt.Sprintf("%d_files", fileCount), func(b *testing.B) {
			root, paths, directory := benchmarkIndex(b, fileCount)
			_ = directory // the native comparison deliberately does not use the index.
			options := Options{Query: "needle", CaseSensitive: true}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				matches, err := scanFiles(context.Background(), root, paths, options, PageSize)
				if err != nil || len(matches) == 0 {
					b.Fatalf("native full scan = %d matches, %v", len(matches), err)
				}
			}
		})
	}
}

func BenchmarkBuild(b *testing.B) {
	for _, fileCount := range []int{200, 2000} {
		b.Run(fmt.Sprintf("%d_files", fileCount), func(b *testing.B) {
			root, paths, directory := benchmarkIndex(b, fileCount)
			b.ResetTimer()
			for b.Loop() {
				info, err := Build(context.Background(), root, paths, nil, directory)
				if err != nil || info.Status != StatusReady {
					b.Fatalf("rebuild benchmark index: %+v, %v", info, err)
				}
			}
		})
	}
}

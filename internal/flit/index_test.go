//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package flit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func buildTestIndex(t *testing.T, root string, paths, excluded []string) string {
	t.Helper()
	directory := filepath.Join(t.TempDir(), "index")
	info, err := Build(context.Background(), root, paths, excluded, directory)
	if err != nil {
		t.Fatalf("build Flit index: %v", err)
	}
	if info.Status != StatusReady {
		t.Fatalf("built index status = %v, want ready", info.Status)
	}
	inspected, err := Inspect(context.Background(), root, paths, excluded, directory)
	if err != nil || inspected.Status != StatusReady {
		t.Fatalf("inspect new index = %+v, %v; want ready", inspected, err)
	}
	return directory
}

func TestFlitWorkspaceSearchPaginationReachesFilesAfterMatchHeavyResults(t *testing.T) {
	root := t.TempDir()
	paths := []string{"heavy.txt", "later.txt"}
	writeTestFile(t, root, "heavy.txt", strings.Repeat("needle\n", 300))
	writeTestFile(t, root, "later.txt", "needle at the end\n")
	directory := buildTestIndex(t, root, paths, nil)

	for _, limit := range []int{1, PageSize, 2 * PageSize} {
		t.Run(fmt.Sprintf("limit %d", limit), func(t *testing.T) {
			options := Options{Query: "needle", CaseSensitive: true}
			want, err := scanFiles(context.Background(), root, paths, options, limit)
			if err != nil {
				t.Fatal(err)
			}
			options.IndexDirectory = directory
			got, backend, err := Search(context.Background(), root, paths, options, limit)
			if err != nil || backend != BackendFlit {
				t.Fatalf("indexed page backend = %v, err %v; want Flit", backend, err)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("indexed page = %+v, want native %+v", got, want)
			}
			if limit == 2*PageSize {
				last := got[len(got)-1]
				if last.Path != "later.txt" || last.Line != 1 {
					t.Fatalf("load more did not reach the later file: %+v", got)
				}
			}
		})
	}
}

func TestFlitWorkspaceSearchHandlesUnicodeLiteralAndRefusesStaleIndex(t *testing.T) {

	root := t.TempDir()
	paths := []string{"source.txt"}
	writeTestFile(t, root, "source.txt", "final ς\nneedle\n")
	directory := buildTestIndex(t, root, paths, nil)
	options := Options{Query: "Σ", IndexDirectory: directory}
	got, backend, err := Search(context.Background(), root, paths, options, 20)
	if err != nil || backend != BackendFlit {
		t.Fatalf("non-ASCII literal search = backend %v, err %v", backend, err)
	}
	want := []Match{{Path: "source.txt", Line: 1, Column: 7, Text: "final ς"}}
	if !slices.Equal(got, want) {
		t.Fatalf("non-ASCII fallback matches = %+v, want %+v", got, want)
	}

	// Introducing a match after indexing must not be hidden by the old shard.
	writeTestFile(t, root, "source.txt", "unused\nΣ\n")
	got, backend, err = Search(context.Background(), root, paths, options, 20)
	if !errors.Is(err, ErrIndexRequired) || len(got) != 0 {
		t.Fatalf("stale index search = %+v, backend %v, err %v; want the index requirement", got, backend, err)
	}
}

func TestFlitWorkspaceSearchRefusesCorruptIndex(t *testing.T) {
	root := t.TempDir()
	paths := []string{"source.txt"}
	writeTestFile(t, root, "source.txt", "needle\ninfo\n")
	directory := buildTestIndex(t, root, paths, nil)
	if err := os.WriteFile(filepath.Join(directory, ManifestFile), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	indexed, indexErr := searchIndexed(context.Background(), root, paths, Options{Query: "needle", IndexDirectory: directory}, 20)
	if !errors.Is(indexErr, ErrIndexRequired) || indexed != nil {
		t.Fatalf("direct corrupt indexed search = %v, err %v; want the index requirement", indexed, indexErr)
	}
	got, backend, err := Search(context.Background(), root, paths, Options{Query: "needle", IndexDirectory: directory}, 20)
	if !errors.Is(err, ErrIndexRequired) || len(got) != 0 {
		t.Fatalf("corrupt-index search = %+v, backend %v, err %v; want the index requirement", got, backend, err)
	}
}

func TestFlitIndexCancellationDoesNotPublish(t *testing.T) {
	root := t.TempDir()
	paths := []string{"first.txt", "second.txt"}
	writeTestFile(t, root, "first.txt", "needle\n")
	writeTestFile(t, root, "second.txt", "needle\n")
	directory := filepath.Join(t.TempDir(), "index")
	originalRead := ReadFile
	t.Cleanup(func() { ReadFile = originalRead })
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	ReadFile = func(ctx context.Context, filename string) ([]byte, bool) {
		data, ok := originalRead(ctx, filename)
		if strings.HasSuffix(filename, "first.txt") {
			select {
			case <-started:
			default:
				close(started)
			}
			<-ctx.Done()
			return nil, false
		}
		return data, ok
	}
	done := make(chan error, 1)
	go func() {
		_, err := Build(ctx, root, paths, nil, directory)
		done <- err
	}()
	<-started
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled build error = %v, want context cancellation", err)
	}
	if _, err := os.Stat(directory); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled build published %q: %v", directory, err)
	}
}

func TestCleanStagingOnlyRemovesAbandonedFolders(t *testing.T) {
	parent := t.TempDir()
	now := time.Now()
	for _, name := range []string{".lazygitgo-index-abandoned", ".lazygitgo-index-active", "published-generation"} {
		if err := os.Mkdir(filepath.Join(parent, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(parent, ".lazygitgo-index-abandoned"), "partial.shard", "incomplete")
	staleFile := filepath.Join(parent, ".lazygitgo-index-not-a-directory")
	if err := os.WriteFile(staleFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".lazygitgo-index-abandoned", ".lazygitgo-index-not-a-directory"} {
		if err := os.Chtimes(filepath.Join(parent, name), now.Add(-48*time.Hour), now.Add(-48*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}

	CleanStaging(parent, now)
	if _, err := os.Stat(filepath.Join(parent, ".lazygitgo-index-abandoned")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("abandoned staging directory was not removed: %v", err)
	}
	for _, name := range []string{".lazygitgo-index-active", "published-generation", ".lazygitgo-index-not-a-directory"} {
		if _, err := os.Stat(filepath.Join(parent, name)); err != nil {
			t.Fatalf("cleanup removed active or non-staging content %q: %v", name, err)
		}
	}
}

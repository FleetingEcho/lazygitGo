//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFlitLiveUpdatesAndRecovery(t *testing.T) {
	root := t.TempDir()
	paths := []string{"first.go", "other.go"}
	writeWorkspaceSearchTestFile(t, root, paths[0], "original value")
	writeWorkspaceSearchTestFile(t, root, paths[1], "unrelated")
	dir := buildZoektSearchTestIndex(t, root, paths, nil)
	ctx := t.Context()
	open := func() *liveFlit {
		l, err := openLiveFlit(ctx, ctx, dir, root, paths, nil)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := open()
	defer func() { l.close() }()
	base := l.base.Updated
	check := func(query string) {
		t.Helper()
		o := workspaceSearchOptions{Query: query, IndexDirectory: dir, live: l}
		got, err := searchWorkspaceFilesIndexed(ctx, root, paths, o, 100)
		if err != nil {
			t.Fatal(err)
		}
		want, err := searchWorkspaceFilesGoWithOptions(ctx, root, paths, o, 100)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("%s: got %v, want %v (%v)", query, got, want, err)
		}
	}
	writeWorkspaceSearchTestFile(t, root, paths[0], "changed needle")
	for range 50 {
		l.mark(paths[0], false)
	}
	check("needle")
	l.flush()
	if len(l.delta) != 1 || l.index.Overlay() != 1 {
		t.Fatal("expected one changed file")
	}
	check("original")
	check("needle")
	if err := l.persist(); err != nil {
		t.Fatal(err)
	}
	l.close()
	l = open()
	if !l.updated.Equal(base) || l.index.Overlay() != 1 {
		t.Fatal("persisted delta was not reused")
	}
	check("needle")
	if err := os.Remove(filepath.Join(root, paths[0])); err != nil {
		t.Fatal(err)
	}
	writeWorkspaceSearchTestFile(t, root, "added.go", "added needle")
	paths = []string{"other.go", "added.go"}
	l.setPaths(paths)
	l.flush()
	check("needle")
	check("added")
	if l.entry("first.go").Present || l.documents != 2 {
		t.Fatal("deletion not applied")
	}
	l.close()
	if err := os.WriteFile(filepath.Join(dir, "delta.idx"), []byte("truncated"), 0600); err != nil {
		t.Fatal(err)
	}
	writeWorkspaceSearchTestFile(t, root, "other.go", "offline modification")
	l = open()
	check("offline")
	check("needle")
	if !l.base.Updated.Equal(base) {
		t.Fatal("base rebuilt")
	}
}

func TestFlitExternalAtomicSave(t *testing.T) {
	root := t.TempDir()
	paths := []string{"src/main.go"}
	writeWorkspaceSearchTestFile(t, root, paths[0], "original")
	dir := buildZoektSearchTestIndex(t, root, paths, nil)
	ctx, cancel := context.WithCancel(t.Context())
	l, err := openLiveFlit(ctx, ctx, dir, root, paths, nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	updates := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		l.run(func(bool, bool) {
			select {
			case updates <- struct{}{}:
			default:
			}
		})
	}()
	defer func() { cancel(); <-done }()
	writeWorkspaceSearchTestFile(t, root, "src/.tmp", "external needle")
	if err := os.Rename(filepath.Join(root, "src/.tmp"), filepath.Join(root, paths[0])); err != nil {
		t.Fatal(err)
	}
	timeout := time.After(6 * time.Second)
	for {
		select {
		case <-updates:
			if l.index.Overlay() == 0 {
				continue
			}
			got, err := l.search(ctx, paths, workspaceSearchOptions{Query: "needle"}, 10)
			if err != nil || len(got) != 1 {
				t.Fatalf("external update: %v, %v", got, err)
			}
			return
		case <-timeout:
			t.Fatal("external save did not reach overlay")
		}
	}
}

func TestFlitCompactionKeepsSearchAvailable(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	root := useRealCodeWorkspace(t, h, map[string]string{"main.go": "original"})
	state := &h.app.code.searchIndex
	h.waitFor(t, "live index", func() bool { return state.live != nil && !state.busy })
	old := state.live
	writeWorkspaceSearchTestFile(t, root, "main.go", "updated needle")
	h.app.flitChanged("main.go")
	if state.busy || state.rebuildScheduled || state.status != codeSearchIndexReady {
		t.Fatal("save invalidated the base")
	}
	state.compact = true
	state.requested = false
	h.app.ensureCodeSearchIndex()
	if h.app.codeSearchIndexDirectory() == "" {
		t.Fatal("search disabled during compaction")
	}
	h.waitFor(t, "compaction", func() bool { return state.live != old && !state.busy })
	got, err := state.live.search(t.Context(), []string{"main.go"}, workspaceSearchOptions{Query: "needle"}, 10)
	if err != nil || len(got) != 1 || !state.live.base.Updated.After(old.base.Updated) {
		t.Fatalf("bad generation: %v %v", got, err)
	}
	h.app.resetCodeSearchIndex()
}

// BenchmarkFlitBatch measures queueing, disk reads, trigram extraction and
// overlay publication separately from the intentional debounce and snapshot.
func BenchmarkFlitBatch(b *testing.B) {
	root := b.TempDir()
	dir := filepath.Join(b.TempDir(), "index")
	paths := make([]string, 1000)
	for i := range paths {
		paths[i] = fmt.Sprintf("file%d.go", i)
		body := strings.Repeat(fmt.Sprintf("func handler%d() string { return \"needle\" }\n", i), 100)
		if err := os.WriteFile(filepath.Join(root, paths[i]), []byte(body), 0600); err != nil {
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
	for _, count := range []int{1, 100} {
		b.Run(fmt.Sprintf("%d_files", count), func(b *testing.B) {
			for b.Loop() {
				for _, name := range paths[:count] {
					live.mark(name, false)
				}
				live.flush()
			}
		})
	}
}

func TestFlitOverlayBudgetKeepsChangedFilesSearchable(t *testing.T) {
	root := t.TempDir()
	paths := []string{"main.go"}
	writeWorkspaceSearchTestFile(t, root, paths[0], "old value")
	dir := buildZoektSearchTestIndex(t, root, paths, nil)
	ctx := t.Context()
	l, err := openLiveFlit(ctx, ctx, dir, root, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	l.memory = flitOverlayLimit
	writeWorkspaceSearchTestFile(t, root, paths[0], "new needle")
	l.mark(paths[0], false)
	l.flush()
	if !l.saturated || !l.needsCompaction() || l.entry(paths[0]).Indexed {
		t.Fatal("expected bounded overlay and compaction")
	}
	got, err := l.search(ctx, paths, workspaceSearchOptions{Query: "needle"}, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("missing match under memory pressure: %v %v", got, err)
	}
}

package app

import (
	"fmt"
	"runtime"
	"testing"
	"weak"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestLeavingACommitPageCutsItsList(t *testing.T) {
	restore := releaseMemory
	released := 0
	releaseMemory = func() { released++ }
	t.Cleanup(func() { releaseMemory = restore })

	commits := make([]repository.Commit, 5000)
	for i := range commits {
		commits[i].Hash = fmt.Sprintf("c%d", i)
	}
	for _, test := range []struct {
		name     string
		selected int
		checked  string
		reread   int
	}{
		{"nothing picked", 0, "", 0},
		{"a deep selection", 2500, "", 2501},
		{"a checked commit", 0, "c3000", 3001},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := newApp(fakeOpener{})
			a.historyFilter = commitQuery{
				applied: repository.CommitFilter{Branch: "main"},
				matches: commits, limit: 6400, loading: true, token: 7,
			}
			a.selectedCommit = test.selected
			if test.checked != "" {
				a.commitSelection = map[string]bool{test.checked: true}
			}
			a.trimCommitList(sectionHistory)
			q := &a.historyFilter
			if len(q.matches) != commitListKept || cap(q.matches) >= len(commits) {
				t.Fatalf("kept %d commits in room for %d", len(q.matches), cap(q.matches))
			}
			if q.limit != commitListKept || !q.more || q.loading || q.token != 8 || q.leftLimit != test.reread {
				t.Fatalf("limit=%d more=%v loading=%v token=%d reread=%d", q.limit, q.more, q.loading, q.token, q.leftLimit)
			}
		})
	}
	if released != 3 {
		t.Fatalf("memory released %d times", released)
	}
}

// The list a page held must be collectable once the page is left, and a commit
// picked deep in it chosen again on return.
func TestLeftCommitListIsCollectedAndReadAgain(t *testing.T) {
	restore := releaseMemory
	releaseMemory = func() {}
	t.Cleanup(func() { releaseMemory = restore })

	const total, deep = 6000, 4000
	row := func(i int) repository.Commit {
		return repository.Commit{Hash: fmt.Sprintf("%040d", i), ShortHash: fmt.Sprintf("%07d", i), Subject: fmt.Sprintf("Commit %d", i)}
	}
	session := &pagedCommitSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Root: "/work/project", Branch: "main", Commits: []repository.Commit{row(0)}}},
		total:       total,
	}
	a := newApp(fixedSessionOpener{session: session})
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1280, 800)
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	a.path = "/work/project"
	openFixture(t, h.tester)
	h.settle(t)

	a.setWorkspaceTab(sectionHistory)
	h.settle(t)
	a.historyFilter.limit = total
	a.historyFilter.applied = repository.CommitFilter{Branch: "main"}
	a.runCommitFilter(sectionHistory, "")
	h.waitFor(t, "the whole list", func() bool { return len(a.historyFilter.matches) == total })
	a.commitList.Choose(deep)
	a.commitList.ScrollTo(deep, style.Center)
	h.refresh()
	chosen := a.historyFilter.matches[deep].Hash
	old := weak.Make(&a.historyFilter.matches[0])

	a.setWorkspaceTab(sectionChanges)
	h.refresh()
	h.settle(t)
	for range 3 {
		h.refresh()
		runtime.GC()
	}
	if old.Value() != nil {
		t.Error("the list the page held is still referenced")
	}
	if len(a.historyFilter.matches) != commitListKept {
		t.Fatalf("kept %d commits", len(a.historyFilter.matches))
	}

	a.setWorkspaceTab(sectionHistory)
	h.waitFor(t, "the chosen commit again", func() bool {
		return commitHashAt(a.visibleCommits(), a.selectedCommit) == chosen
	})
}

func TestCommitFileRowsAreMadeOnceWhileUnchanged(t *testing.T) {
	files := []repository.CommitFile{{Path: "a.go"}, {Path: "b.go"}}
	paths := []string{"a.go", "b.go"}
	a := newApp(fakeOpener{})
	rows := a.fileTreeRows(fileTreeCommitScope, paths)

	var cache commitFileRowsCache
	first := cache.get("one", files, rows)
	if fmt.Sprint(first) != fmt.Sprint(commitFileRows("one", files, rows)) {
		t.Fatalf("cached rows differ: %v", first)
	}
	if allocs := testing.AllocsPerRun(10, func() { cache.get("one", files, rows) }); allocs != 0 {
		t.Fatalf("unchanged rows were made again: %v allocations", allocs)
	}
	files[1].LinesAdded = 3
	if got := cache.get("one", files, rows); fmt.Sprint(got) != fmt.Sprint(commitFileRows("one", files, rows)) {
		t.Fatalf("a changed file was not picked up: %v", got)
	}
	for _, shorter := range [][]fileTreeRow{rows[:1], rows, nil} {
		if got := cache.get("two", files, shorter); fmt.Sprint(got) != fmt.Sprint(commitFileRows("two", files, shorter)) {
			t.Fatalf("rows did not follow the tree: %v", got)
		}
	}
}

package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
)

func TestWorkbenchSummaryNamesTheWorstNewsFirst(t *testing.T) {
	const now = 1000
	fresh := func(st workbench.Status) *workbench.Worktree {
		st.At = now
		return &workbench.Worktree{Status: st}
	}
	cases := []struct {
		name          string
		wt            *workbench.Worktree
		ahead, behind int32
		want          string
	}{
		{"conflicts beat changes", fresh(workbench.Status{Changed: 2, Conflicts: 1}), 3, 0, "Conflicts"},
		{"changes beat behind", fresh(workbench.Status{Changed: 1}), 0, 2, "Changed"},
		{"behind beats ahead", fresh(workbench.Status{}), 1, 1, "Behind"},
		{"ahead", fresh(workbench.Status{}), 2, 0, "Ahead"},
		{"clean", fresh(workbench.Status{}), 0, 0, "Clean"},
		{"never read", &workbench.Worktree{}, 0, 0, "Unknown"},
		{"missing", &workbench.Worktree{Missing: true}, 0, 0, "Missing"},
	}
	for _, c := range cases {
		if got := wbSummarize(c.wt, true, c.ahead, c.behind, now).id; got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if got := wbSummarize(nil, false, 0, 0, now).id; got != "" {
		t.Errorf("a branch with no worktree and nothing to push or pull says %q", got)
	}
}

func TestWorkbenchColumnsDropFromTheLeastUseful(t *testing.T) {
	w := newWorkbenchState(workbenchMemory{})
	shown := func(window float32) (out []string) {
		for _, id := range wbColumnPriority {
			if w.colShown(id, window) {
				out = append(out, id)
			}
		}
		return out
	}
	if got := shown(2400); len(got) != len(wbColumns) {
		t.Errorf("a wide window should show every column, got %v", got)
	}
	narrow := shown(500)
	if len(narrow) < 2 || narrow[0] != "status" || narrow[1] != "last" {
		t.Errorf("status and the last commit always stay, got %v", narrow)
	}
	if len(narrow) >= len(wbColumns) {
		t.Errorf("a narrow window should drop columns, got %v", narrow)
	}
}

func TestWorkbenchSortsByStatusAndUpstream(t *testing.T) {
	const now = 1000
	repo := func(id string, st workbench.Status) workbench.Repo {
		st.At = now
		return workbench.Repo{ID: id, Path: "/" + id, Branches: []workbench.Branch{{Name: "main", Upstream: "origin/main"}},
			Worktrees: []workbench.Worktree{{Path: "/" + id, Main: true, Branch: "main", Status: st}}}
	}
	w := newWorkbenchState(workbenchMemory{})
	w.repos = []workbench.Repo{
		repo("a-changed", workbench.Status{Changed: 2}),
		repo("b-clean", workbench.Status{}),
		repo("c-ahead", workbench.Status{Ahead: 3}),
		repo("d-clean", workbench.Status{}),
	}
	w.rebuild()
	order := func() (out []string) {
		for _, item := range w.nodes() {
			out = append(out, item.key.repo)
		}
		return out
	}
	w.toggleSort("status")
	if got := order(); got[0] != "b-clean" || got[1] != "d-clean" || got[3] != "a-changed" {
		t.Errorf("status ascending: %v", got)
	}
	w.toggleSort("updown")
	if got := order(); got[3] != "c-ahead" {
		t.Errorf("upstream ascending: %v", got)
	}
}

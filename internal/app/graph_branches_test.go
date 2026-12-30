package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestBranchesHoldingACommit(t *testing.T) {
	commit := func(hash string, parents []string, refs ...repository.CommitRef) repository.Commit {
		return repository.Commit{Hash: hash, Parents: parents, Marks: &repository.CommitMarks{Refs: refs}}
	}
	branch := func(name string) repository.CommitRef {
		return repository.CommitRef{Name: name, Kind: repository.CommitRefBranch}
	}
	remote := func(name string) repository.CommitRef {
		return repository.CommitRef{Name: name, Kind: repository.CommitRefRemote}
	}
	// main merged topic; old grew from main before that and kept going.
	commits := []repository.Commit{
		commit("merge", []string{"m2", "t2"}, branch("main"), remote("origin/main"), remote("origin/HEAD")),
		commit("o1", []string{"m1"}, branch("old"), repository.CommitRef{Name: "v1", Kind: repository.CommitRefTag}),
		commit("t2", []string{"t1"}, remote("origin/topic")),
		commit("t1", []string{"m1"}),
		commit("m2", []string{"m1"}),
		commit("m1", []string{"m0"}),
		commit("m0", nil),
	}
	for hash, want := range map[string][]string{
		"merge": {"main"},
		// Made on the topic branch, then merged.
		"t1": {"origin/topic", "main"},
		// Every branch grew from it: main first.
		"m1":      {"main", "old", "origin/topic"},
		"o1":      {"old"},
		"missing": nil,
	} {
		var got []string
		for _, ref := range branchesHolding(commits, hash) {
			got = append(got, ref.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("branches holding %s = %q, want %q", hash, got, want)
		}
	}
}

func TestHighlightingShowsTheCommitsBranches(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	h.app.snapshot.Commits = traceHistory()
	h.app.snapshotSeq++
	h.app.graphTrace.hash = "t1"
	for range 4 {
		h.refresh()
	}
	want := branchesHolding(h.app.visibleCommits(), "t1")
	if len(want) == 0 {
		t.Fatal("the fixture names no branch for t1")
	}
	row, ok := h.tester.Find("Chosen commit")
	tags := requireRect(t, h.tester, "On branch: "+want[0].Name)
	named := tags.Y >= row.Y-4 && tags.Y < row.Y+40
	if !ok || !named {
		t.Fatalf("the highlighted commit's branch %q is not shown: %q", want[0].Name, h.texts())
	}
}

// Of many branches the bar names one, cut short where it is long.
func TestTheHighlightBarNamesOneBranch(t *testing.T) {
	h, _ := historyHarness(t)
	a := h.app
	a.workspaceTab = sectionGraph
	a.graphFilter.applied, a.graphFilter.defaulted = repository.CommitFilter{}, false
	ref := func(name string) repository.CommitRef {
		return repository.CommitRef{Name: name, Kind: repository.CommitRefRemote}
	}
	long := "upstream/" + strings.Repeat("a-long-name-", 8)
	a.snapshot.Commits = []repository.Commit{
		{Hash: "tip0000000", ShortHash: "tip", Subject: "subject tip", Parents: []string{"base000000"}, Marks: &repository.CommitMarks{Refs: []repository.CommitRef{ref("upstream/z-one"), ref("upstream/z-two")}}},
		{Hash: "base000000", ShortHash: "base", Subject: "subject base", Marks: &repository.CommitMarks{Refs: []repository.CommitRef{ref(long)}}},
	}
	a.snapshotSeq++
	a.graphTrace.hash = "base000000"
	for _, width := range []float32{450, 760} {
		a.filePaneWidth = width
		h.tester.Resize(2000, 800)
		redraw()
		for range 4 {
			h.refresh()
		}
		tag, choice := requireRect(t, h.tester, "On branch: "+long), requireRect(t, h.tester, "Branch line")
		if tag.X+tag.W > choice.X {
			t.Errorf("at %v the branch %v is under the choice %v", width, tag, choice)
		}
		if width > 500 {
			hostedShot(t, "bar-many", h.tester)
		} else {
			hostedShot(t, "bar-many-narrow", h.tester)
		}
	}
}

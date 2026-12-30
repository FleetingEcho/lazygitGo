package app

import (
	"fmt"
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Without the merges the Graph's lines go on to the commits below them, and the
// highlights light what they do with them.
func TestHidingTheMergesKeepsTheLines(t *testing.T) {
	h, git := workHarness(t)
	a := h.app
	settle := func() {
		t.Helper()
		h.waitFor(t, "the list", func() bool {
			h.refresh()
			return !a.graphFilter.loading && !a.graphMerges.loading && len(a.visibleCommits()) > 0
		})
	}
	click := func() {
		t.Helper()
		if err := h.tester.Click("Hide merge commits"); err != nil {
			t.Fatal(err)
		}
		settle()
	}
	lit := func(mode int) []string {
		t.Helper()
		a.traceGraphHead(mode)
		h.waitFor(t, "HEAD", func() bool { h.refresh(); return !a.graphTrace.goHead })
		settle()
		text, _ := workShown(a)
		return slices.DeleteFunc(text, func(subject string) bool { return subject == "mine merge" })
	}
	settle()
	modes := []int{graphTraceLine, graphTraceRelated, graphTraceUnpushed, graphTraceOwn}
	with := map[int][]string{}
	for _, mode := range modes {
		with[mode] = lit(mode)
	}
	a.clearGraphTrace()
	count := len(a.visibleCommits())
	click()
	if h.tester.HasText("mine merge") || len(a.visibleCommits()) != count-1 {
		t.Fatalf("the merge is still listed: %q", h.texts())
	}
	commits := a.visibleCommits()
	layout, _ := a.graphLayoutFor(commits)
	hash := func(subject string) string {
		return commits[slices.IndexFunc(commits, func(c repository.Commit) bool { return c.Subject == subject })].Hash
	}
	top := slices.IndexFunc(commits, func(c repository.Commit) bool { return c.Subject == "mine 2" })
	if got := layout.parents[top]; !slices.Equal(got, []string{hash("mine 1")}) {
		t.Errorf("the line of mine 2 goes to %q", got)
	}
	for _, mode := range modes {
		if got := lit(mode); !slices.Equal(got, with[mode]) {
			t.Errorf("mode %d lights %q, and with the merges %q", mode, got, with[mode])
		}
		if traced := a.graphTraceFor(a.visibleCommits(), layout); mode == graphTraceLine && !traced.edge(hash("mine 2"), hash("mine 1")) {
			t.Error("the line stops at the merge")
		}
	}
	hostedShot(t, "merges-hidden", h.tester)

	// HEAD itself can be one: the list goes to the commit below it.
	git("merge", "-q", "--no-ff", "-m", "top merge", "side")
	a.requestQuietRefresh()
	h.waitFor(t, "the merge", func() bool { h.refresh(); return a.snapshot.HeadHash == git("rev-parse", "HEAD") })
	settle()
	if got := lit(graphTraceLine); !slices.Contains(got, "mine 2") || !slices.Contains(got, "main 1") {
		t.Errorf("a merge checked out lights %q", got)
	}
	if got := a.visibleCommits()[a.selectedCommit].Subject; got != "mine 2" {
		t.Errorf("the list went to %q", got)
	}
	a.clearGraphTrace()
	click()
	if !h.tester.HasText("mine merge") {
		t.Error("the merges do not come back")
	}
}

// The button is on the three pages, and a list that follows the branch checked
// out goes on doing so without its merges.
func TestHidingTheMergesInTheLists(t *testing.T) {
	h, git := workHarness(t)
	a := h.app
	has := func(subject string) bool { _, ok := h.tester.AccessByRole(ui.RoleListItem, subject); return ok }
	click := func() {
		t.Helper()
		if err := h.tester.Click("Hide merge commits"); err != nil {
			t.Fatal(err)
		}
	}
	a.setWorkspaceTab(sectionHistory)
	h.waitFor(t, "History", func() bool { h.refresh(); return has("mine merge") })
	following := a.historyFilter.defaulted
	click()
	h.waitFor(t, "no merges", func() bool { h.refresh(); return has("mine 2") && !has("mine merge") })
	hostedShot(t, "history-merges-hidden", h.tester)
	if a.historyFilter.defaulted != following {
		t.Error("the list no longer follows the branch checked out")
	}
	if following {
		git("checkout", "-q", "side")
		a.requestQuietRefresh()
		h.waitFor(t, "side", func() bool { h.refresh(); return has("side 1") && !has("mine 2") })
		if !a.historyFilter.applied.NoMerges {
			t.Error("a checkout brings the merges back")
		}
	}
	a.revealBranch("topic")
	h.waitFor(t, "the branch", func() bool { h.refresh(); return has("mine merge") })
	click()
	h.waitFor(t, "no merges", func() bool { h.refresh(); return has("mine 2") && !has("mine merge") })
	click()
	h.waitFor(t, "the merges again", func() bool { h.refresh(); return has("mine merge") })
}

// Far down a list the way back to its top is first of its buttons.
func TestBackToTopAppearsFarDown(t *testing.T) {
	h, _ := historyHarness(t)
	a := h.app
	a.snapshot.Commits = nil
	for i := range 200 {
		hash := fmt.Sprintf("%040d", i+1)
		a.snapshot.Commits = append(a.snapshot.Commits, repository.Commit{
			Hash: hash, ShortHash: hash[33:], Subject: fmt.Sprintf("subject %d", i), Parents: []string{fmt.Sprintf("%040d", i+2)}})
	}
	a.snapshotSeq++
	for _, section := range []int{sectionHistory, sectionGraph} {
		a.commitQueryFor(section).reset()
		a.setWorkspaceTab(section)
		shown := func(row int) bool {
			a.commitList.ScrollTo(row, s.Start)
			for range 4 {
				h.refresh()
			}
			_, ok := h.tester.AccessNamed("Back to top")
			return ok
		}
		if shown(0) || shown(20) {
			t.Errorf("%s: the button shows near the top", workspaceSectionIDs[section])
		}
		if !shown(60) {
			t.Fatalf("%s: no button 60 commits down", workspaceSectionIDs[section])
		}
		top, refresh := requireRect(t, h.tester, "Back to top"), requireRect(t, h.tester, "Refresh commits")
		if top.X >= refresh.X || top.Y != refresh.Y {
			t.Errorf("%s: the button at %v is not before %v", workspaceSectionIDs[section], top, refresh)
		}
		hostedShot(t, "far-down-"+workspaceSectionIDs[section], h.tester)
		if err := h.tester.Click("Back to top"); err != nil {
			t.Fatal(err)
		}
		for range 4 {
			h.refresh()
		}
		if first, _ := a.commitList.Visible(); first != 0 {
			t.Errorf("%s: the list is at row %d", workspaceSectionIDs[section], first)
		}
		if _, ok := h.tester.AccessNamed("Back to top"); ok {
			t.Errorf("%s: the button stays at the top", workspaceSectionIDs[section])
		}
	}
}

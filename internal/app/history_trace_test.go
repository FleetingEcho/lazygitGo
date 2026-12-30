package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func historyLitSubjects(a *app) []string {
	var lit []string
	for _, commit := range a.visibleCommits() {
		if a.listLit(sectionHistory, commit.Hash) {
			lit = append(lit, commit.Subject)
		}
	}
	return lit
}

func TestHistoryHighlightsTheBranchsWork(t *testing.T) {
	h, git := workHarness(t)
	a := h.app
	a.setWorkspaceTab(sectionHistory)
	h.waitFor(t, "the list", func() bool {
		h.refresh()
		return a.historyFilter.defaulted && !a.historyFilter.loading && a.currentGraphWork() != nil
	})
	all := len(a.visibleCommits())
	check := func(what string, want ...string) {
		t.Helper()
		h.refresh()
		if got := historyLitSubjects(a); !slices.Equal(got, want) {
			t.Errorf("%s: lit %q, want %q", what, got, want)
		}
	}
	click := func(name string) {
		t.Helper()
		if err := h.tester.Click(name); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	compared := func(base string) {
		t.Helper()
		h.waitFor(t, "the counts against "+base, func() bool {
			h.refresh()
			face := a.graphApartFace(historyCurrentBranch)
			return face.known && face.branch == "refs/heads/topic" && face.base == base
		})
	}
	unpushed, own := []string{"mine 2", "mine merge", "mine 1"}, []string{"mine 2", "mine merge", "mine 1", "pushed 2", "pushed 1"}

	h.rightClick(t, "main 1")
	h.chooseHighlight(t, trf("Highlight unpushed commits (%s)", "3"))
	check("from the menu", unpushed...)
	if a.graphTracing() {
		t.Error("the Graph is highlighted too")
	}
	compared("refs/remotes/origin/main") // topic is not on the remote by name
	hostedShot(t, "history-unpushed", h.tester)
	click("Own changes")
	check("in the bar", own...)
	hostedShot(t, "history-own", h.tester)

	a.keyboardBack()
	if h.refresh(); a.listTracing(sectionHistory) || len(historyLitSubjects(a)) != all {
		t.Errorf("Escape leaves %+v", a.historyTrace)
	}
	click("Highlight unpushed commits")
	check("from the button", unpushed...)
	a.toggleHistoryRows()
	check("in compact rows", unpushed...)

	// Another branch's list has none of them: the highlight goes back to this one.
	a.clearListTrace(sectionHistory)
	a.filterTarget = sectionHistory
	a.historyFilter.draft = repository.CommitFilter{Branch: "main"}
	a.applyCommitFilter()
	h.waitFor(t, "main's list", func() bool { h.refresh(); return !a.historyFilter.loading && a.visibleCommits()[0].Subject == "main 3" })
	click("Highlight unpushed commits")
	h.waitFor(t, "topic's list", func() bool { h.refresh(); return slices.Equal(historyLitSubjects(a), unpushed) })

	// Once pushed there is nothing left to light, and choosing it again says so.
	git("push", "-q", "origin", "topic")
	a.requestQuietRefresh()
	h.waitFor(t, "the end of the highlight", func() bool { h.refresh(); return !a.listTracing(sectionHistory) })
	click("Highlight unpushed commits")
	check("nothing to push")
	compared("refs/remotes/origin/topic")
	if !h.tester.HasText("Every commit of this branch is on a remote.") {
		t.Errorf("the bar does not say why nothing is lit: %q", h.texts())
	}
	click("Own changes")
	check("pushed", own...)
	var on []string
	for _, info := range h.tester.AccessAll() {
		if info.Role == ui.RoleRadio && info.Checked && (info.Name == "Unpushed" || info.Name == "Own changes") {
			on = append(on, info.Name)
		}
	}
	if !slices.Equal(on, []string{"Own changes"}) {
		t.Errorf("chosen in the bar: %q", on)
	}
	click("Stop highlighting")
	if a.listTracing(sectionHistory) {
		t.Error("the close button leaves the highlight on")
	}
}

// Branches and Worktrees mark what no remote has, of any branch or worktree
// chosen, and a worktree is counted against the default branch.
func TestBranchesAndWorktreesMarkWhatIsNotPushed(t *testing.T) {
	h, git := workHarness(t)
	a := h.app
	sideTree, looseTree := filepath.Join(t.TempDir(), "side-tree"), filepath.Join(t.TempDir(), "loose-tree")
	git("worktree", "add", "-q", sideTree, "side")
	git("worktree", "add", "-q", "--detach", looseTree, "main")
	git("-C", looseTree, "commit", "-q", "--allow-empty", "-m", "loose 1")
	a.graphWork = graphWorkState{}
	a.requestQuietRefresh()
	h.waitFor(t, "the worktrees", func() bool { h.refresh(); return len(a.snapshot.Worktrees) == 3 })
	marks := func() int {
		h.refresh()
		count := 0
		for _, info := range h.tester.AccessAll() {
			if info.Name == "Not pushed yet" {
				count++
			}
		}
		return count
	}

	a.revealBranch("topic")
	h.waitFor(t, "topic's marks", func() bool { return a.workspaceTab == sectionBranches && marks() == 3 })
	hostedShot(t, "branch-marks", h.tester)
	a.revealBranch("side")
	h.waitFor(t, "side's marks", func() bool { return marks() == 1 && h.tester.HasText("side 1") })
	a.revealBranch("main")
	h.waitFor(t, "main without marks", func() bool { return marks() == 0 && h.tester.HasText("main 3") })

	a.setWorkspaceTab(sectionWorktrees)
	choose := func(path string) {
		t.Helper()
		for row, at := range a.visibleWorktrees() {
			if filepath.Base(a.displayedWorktrees()[at].Path) == path {
				a.selectWorktreeRow(row)
				return
			}
		}
		t.Fatalf("no worktree %q: %+v", path, a.displayedWorktrees())
	}
	counted := func(what string, base string, ahead, behind int) {
		t.Helper()
		h.waitFor(t, what, func() bool {
			h.refresh()
			face := a.graphApartFace(worktreeBranch)
			return face.known && face.base == base && face.ahead == ahead && face.behind == behind && h.hasNamed(face.says())
		})
	}
	for _, step := range []struct {
		path, subject string
		marks, ahead  int
	}{{"mine", "mine 2", 3, 5}, {"side-tree", "side 1", 1, 1}, {"loose-tree", "loose 1", 1, 1}} {
		choose(step.path)
		h.waitFor(t, step.path+"'s marks", func() bool { return marks() == step.marks && h.tester.HasText(step.subject) })
		counted(step.path+" against main", "refs/remotes/origin/main", step.ahead, 0)
	}
	// The list counts every worktree against the default branch too, whatever
	// the chosen one is compared with, and says so.
	listed := func() []string {
		var counts []string
		for _, worktree := range a.displayedWorktrees() {
			face := a.worktreeApartFace(worktree)
			counts = append(counts, fmt.Sprintf("%s %v %d/%d %s", filepath.Base(worktree.Path), face.known, face.ahead, face.behind, face.base))
			if face.known && !strings.Contains(face.counted(), "origin/main") {
				t.Errorf("%s: %q does not name the base", worktree.Path, face.counted())
			}
		}
		slices.Sort(counts)
		return counts
	}
	want := []string{"loose-tree true 1/0 refs/remotes/origin/main", "mine true 5/0 refs/remotes/origin/main", "side-tree true 1/0 refs/remotes/origin/main"}
	h.waitFor(t, "the counts of the list", func() bool { h.refresh(); return slices.Equal(listed(), want) })
	if !h.tester.HasText("↑5") || !h.tester.HasText("↑1") {
		t.Errorf("the list does not show the counts: %q", h.texts())
	}
	if tip := a.notPushedTooltip(); !strings.Contains(tip, "(origin)") {
		t.Errorf("the arrow's tooltip does not name the remote: %q", tip)
	}
	hostedShot(t, "worktree-marks", h.tester)
	// Another branch to compare with holds for the next worktree, but not for
	// the one that has it out.
	a.graphAparts.bases[worktreeBranch] = "refs/heads/topic"
	counted("against topic", "refs/heads/topic", 1, 5)
	choose("side-tree")
	counted("side against topic", "refs/heads/topic", 1, 5)
	choose("mine")
	counted("topic itself", "refs/remotes/origin/main", 5, 0)

	git("push", "-q", "origin", "topic:elsewhere")
	a.requestQuietRefresh()
	h.waitFor(t, "the marks to go", func() bool { return marks() == 0 })
}

// Branches and Worktrees highlight the work of what is chosen there, which need
// not be the branch checked out.
func TestBranchesAndWorktreesHighlightTheirWork(t *testing.T) {
	h, git := workHarness(t)
	a := h.app
	// side has one commit pushed under another name and one that is not.
	git("push", "-q", "origin", "side:other")
	sideTree := filepath.Join(t.TempDir(), "side-tree")
	git("worktree", "add", "-q", sideTree, "side")
	git("-C", sideTree, "commit", "-q", "--allow-empty", "-m", "side 2")
	a.requestQuietRefresh()
	h.waitFor(t, "the worktree", func() bool { h.refresh(); return len(a.snapshot.Worktrees) == 2 })
	lit := func(section int, commits []repository.Commit) []string {
		var subjects []string
		for _, commit := range commits {
			if a.listLit(section, commit.Hash) {
				subjects = append(subjects, commit.Subject)
			}
		}
		return subjects
	}
	click := func(name string) {
		t.Helper()
		if err := h.tester.Click(name); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	check := func(section int, what string, want ...string) {
		t.Helper()
		var got []string
		h.waitFor(t, what, func() bool {
			h.refresh()
			commits := a.branchCommits
			if section == sectionWorktrees {
				commits = a.worktreeCommits.rows
			}
			got = lit(section, commits)
			return a.listWork(section) != nil && slices.Equal(got, want)
		})
	}

	a.revealBranch("side")
	h.waitFor(t, "side", func() bool {
		h.refresh()
		work := a.listWork(sectionBranches)
		return work != nil && len(work.Unpushed) == 1 && len(a.branchCommits) > 0
	})
	h.settle(t)
	h.rightClick(t, "side 1")
	h.chooseHighlight(t, trf("Highlight unpushed commits (%s)", "1"))
	check(sectionBranches, "side's unpushed", "side 2")
	hostedShot(t, "branches-unpushed", h.tester)
	click("Own changes")
	check(sectionBranches, "side's own", "side 2", "side 1")
	if a.graphTracing() || a.listTracing(sectionHistory) || a.listTracing(sectionWorktrees) {
		t.Error("another page is highlighted too")
	}
	// It stays on for the next branch, and lights that one's.
	a.revealBranch("topic")
	check(sectionBranches, "topic's own", "mine 2", "mine merge", "mine 1", "pushed 2", "pushed 1")
	a.revealBranch("main")
	check(sectionBranches, "main's own")
	if h.refresh(); !h.tester.HasText("This branch has no commits of its own.") {
		t.Errorf("main does not say why nothing is lit: %q", h.texts())
	}
	a.keyboardBack()
	if a.listTracing(sectionBranches) {
		t.Error("Escape leaves the highlight on")
	}

	a.setWorkspaceTab(sectionWorktrees)
	for row, at := range a.visibleWorktrees() {
		if filepath.Base(a.displayedWorktrees()[at].Path) == "side-tree" {
			a.selectWorktreeRow(row)
		}
	}
	h.waitFor(t, "the worktree's commits", func() bool { h.refresh(); return a.listWork(sectionWorktrees) != nil && h.tester.HasText("side 2") })
	click("Highlight unpushed commits")
	check(sectionWorktrees, "the worktree's unpushed", "side 2")
	hostedShot(t, "worktrees-unpushed", h.tester)
	click("Own changes")
	check(sectionWorktrees, "the worktree's own", "side 2", "side 1")
	// How many that are is told beside the choices.
	if !h.tester.HasText("2 commits since origin/main") {
		t.Errorf("the worktree's own changes are not counted: %q", h.texts())
	}
	click("Unpushed")
	if !h.tester.HasText("1 commits not pushed") {
		t.Errorf("the worktree's unpushed commits are not counted: %q", h.texts())
	}
	git("-C", sideTree, "push", "-q", "origin", "side:other")
	click("Unpushed")
	a.requestQuietRefresh()
	check(sectionWorktrees, "nothing left to push")
	click("Stop highlighting")
	if a.listTracing(sectionWorktrees) {
		t.Error("the close button leaves the highlight on")
	}
}

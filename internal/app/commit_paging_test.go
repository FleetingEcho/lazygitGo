package app

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestChildBelowParent(t *testing.T) {
	c := func(hash string, parents ...string) repository.Commit {
		return repository.Commit{Hash: hash, Parents: parents}
	}
	inOrder := []repository.Commit{c("m", "b", "a"), c("b", "r"), c("a", "r"), c("r")}
	for name, test := range map[string]struct {
		commits []repository.Commit
		from    int
		want    bool
	}{
		"in order":             {inOrder, 0, false},
		"nothing":              {nil, 0, false},
		"child last":           {append(inOrder[:4:4], c("late", "a")), 0, true},
		"child in a page":      {append(inOrder[:4:4], c("late", "a")), 4, true},
		"page of other roots":  {append(inOrder[:4:4], c("x", "y"), c("y")), 4, false},
		"inside the same page": {append(inOrder[:4:4], c("y"), c("x", "y")), 4, true},
	} {
		if got := childBelowParent(test.commits, test.from); got != test.want {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

// openWrongClock opens a repository with a commit made while a clock was years behind: by date it is
// listed far below its parent.
func openWrongClock(t *testing.T, commits int) (*harness, *updates) {
	t.Helper()
	root := t.TempDir()
	run := func(stdin string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Stdin = strings.NewReader(stdin)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	var b strings.Builder
	for i := 1; i <= commits; i++ {
		subject := fmt.Sprintf("commit %d", i)
		fmt.Fprintf(&b, "commit refs/heads/main\nmark :%d\ncommitter Test <test@example.com> %d +0000\ndata %d\n%s\n\n", i, 1700000000+i*60, len(subject), subject)
	}
	// On the newest commit, dated between the oldest two.
	fmt.Fprintf(&b, "commit refs/heads/late\ncommitter Test <test@example.com> %d +0000\ndata 4\nlate\nfrom :%d\n\n", 1700000000+90, commits-1)
	run("", "init", "-q", "--initial-branch=main")
	run(b.String(), "fast-import", "--quiet")
	run("", "reset", "-q", "--hard")
	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.path = root
	updated := newUpdates()
	a.update = updated.update
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)
	return h, updated
}

// The Graph lists by date, which is fast, until that would put a commit below
// its parent, on the first page or on a later one.
func TestGraphOrdersItselfWhereAClockWasWrong(t *testing.T) {
	for _, commits := range []int{10, 180} {
		t.Run(fmt.Sprint(commits), func(t *testing.T) {
			h, _ := openWrongClock(t, commits)
			a := h.app
			a.setWorkspaceTab(sectionGraph)
			a.openGraphAllBranches()
			// Fewer commits than this and the page is not there yet.
			h.waitFor(t, "every commit", func() bool {
				if a.graphFilter.loading {
					return false
				}
				a.commitList.EndReached(0)
				return !a.graphFilter.loading && len(a.visibleCommits()) == commits+1
			})
			if !a.graphClocksWrong {
				t.Error("the wrong clock was not noticed")
			}
			if childBelowParent(a.visibleCommits(), 0) {
				t.Error("a commit is listed below its parent")
			}
			seen := map[string]bool{}
			for _, commit := range a.visibleCommits() {
				if seen[commit.Hash] {
					t.Errorf("%q is listed twice", commit.Subject)
				}
				seen[commit.Hash] = true
			}
		})
	}
}

// A page read after those held has to give the list one read would.
func TestBranchCommitsPageOnWithoutGaps(t *testing.T) {
	h, _ := openWrongClock(t, 430)
	a := h.app
	a.setWorkspaceTab(sectionBranches)
	h.waitFor(t, "every commit of the branch", func() bool {
		if len(a.branchCommits) == 0 || a.branchCommitsLoading || a.branchCommitsLoadingMore {
			return false
		}
		if a.branchCommitsMore {
			a.branchCommitList.EndReached(0)
			return false
		}
		return true
	})
	if len(a.branchCommits) != 430 {
		t.Fatalf("%d commits, want 430", len(a.branchCommits))
	}
	for i, commit := range a.branchCommits {
		if want := fmt.Sprintf("commit %d", 430-i); commit.Subject != want {
			t.Fatalf("row %d is %q, want %q", i, commit.Subject, want)
		}
	}
}

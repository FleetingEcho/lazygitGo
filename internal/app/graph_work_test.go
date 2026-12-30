package app

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// workHarness opens a clone on "topic", which has two commits pushed under
// another name and three that are not, main merged in between, over a main that
// went on. "side" is another branch with a commit of its own.
func workHarness(t *testing.T) (*harness, func(args ...string) string) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "mine")
	clock := 0
	raw := func(in string, args ...string) string {
		t.Helper()
		clock++
		cmd := exec.Command("git", append([]string{"-C", in, "-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...)
		date := fmt.Sprintf("%d +0000", 1700000000+clock*60)
		cmd.Env = append(cmd.Environ(), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git := func(args ...string) string { t.Helper(); return raw(root, args...) }
	commit := func(subject string) { git("commit", "-q", "--allow-empty", "-m", subject) }
	raw(dir, "init", "-q", "--bare", "--initial-branch=main", "remote.git")
	raw(dir, "init", "-q", "--initial-branch=main", root)
	git("remote", "add", "origin", filepath.Join(dir, "remote.git"))
	commit("main 1")
	commit("main 2")
	git("checkout", "-q", "-b", "topic")
	commit("pushed 1")
	commit("pushed 2")
	git("push", "-q", "origin", "topic:elsewhere")
	git("checkout", "-q", "main")
	commit("main 3")
	git("push", "-q", "origin", "main")
	git("checkout", "-q", "-b", "side")
	commit("side 1")
	git("checkout", "-q", "topic")
	commit("mine 1")
	git("merge", "-q", "--no-ff", "-m", "mine merge", "main")
	commit("mine 2")

	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.path = root
	a.settings.GraphAllBranches = true
	updated := newUpdates()
	a.update = updated.update
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)
	a.setWorkspaceTab(sectionGraph)
	h.waitFor(t, "every branch and what is not pushed", func() bool {
		h.refresh()
		return len(a.visibleCommits()) == 9 && !a.graphFilter.loading && a.currentGraphWork() != nil && !a.repositoryDetailsLoading
	})
	return h, git
}

// workShown lists the subjects whose text is lit, and those whose dot is.
func workShown(a *app) (text, dots []string) {
	commits := a.visibleCommits()
	layout, _ := a.graphLayoutFor(commits)
	trace := a.graphTraceFor(commits, layout)
	for _, commit := range commits {
		if trace.commit(commit.Hash) {
			text = append(text, commit.Subject)
		}
		if trace.dot(commit.Hash) {
			dots = append(dots, commit.Subject)
		}
	}
	slices.Sort(text)
	slices.Sort(dots)
	return text, dots
}

func TestHighlightWhatIsNotPushedAndWhatABranchChanged(t *testing.T) {
	h, _ := workHarness(t)
	a := h.app
	unpushed := []string{"mine 1", "mine 2", "mine merge"}
	own := []string{"mine 1", "mine 2", "mine merge", "pushed 1", "pushed 2"}
	line := []string{"main 1", "main 2", "mine 1", "mine 2", "mine merge", "pushed 1", "pushed 2"}
	check := func(what string, wantText []string) {
		t.Helper()
		h.refresh()
		text, dots := workShown(a)
		if !slices.Equal(text, wantText) || !slices.Equal(dots, line) {
			t.Errorf("%s: text %q, dots %q", what, text, dots)
		}
		commits := a.visibleCommits()
		if got := commits[a.selectedCommit].Subject; got != "mine 2" {
			t.Errorf("%s: the chosen commit is %q", what, got)
		}
	}
	hostedShot(t, "work-marks", h.tester)
	h.rightClick(t, "side 1")
	h.chooseHighlight(t, trf("Highlight unpushed commits (%s)", "3"))
	check("not pushed", unpushed)
	hostedShot(t, "work-unpushed", h.tester)
	h.rightClick(t, "main 1")
	h.chooseHighlight(t, trf("Highlight this branch's changes (%s)", "5"))
	check("the branch's own", own)
	hostedShot(t, "work-own", h.tester)
	// The bar changes between them.
	if err := h.tester.Click("Unpushed"); err != nil {
		t.Fatal(err)
	}
	check("chosen in the bar", unpushed)
	// Another commit's branch has no such list.
	h.rightClick(t, "side 1")
	h.chooseHighlight(t, "Highlight this branch")
	if a.graphTrace.mode != graphTraceLine || a.graphTrace.head {
		t.Errorf("highlighted %+v", a.graphTrace)
	}
}

func TestThePushedStopBeingMarked(t *testing.T) {
	h, git := workHarness(t)
	a := h.app
	marked := func() []string {
		var subjects []string
		for _, commit := range a.visibleCommits() {
			if a.notPushed(commit.Hash) {
				subjects = append(subjects, commit.Subject)
			}
		}
		slices.Sort(subjects)
		return subjects
	}
	if got := marked(); !slices.Equal(got, []string{"mine 1", "mine 2", "mine merge", "side 1"}) {
		t.Errorf("marked %q", got)
	}
	a.traceGraphHead(graphTraceUnpushed)
	h.refresh()
	// Pushed from a terminal to a branch the remote had already: no name, count
	// or commit in the window changes.
	git("push", "-q", "origin", "topic:elsewhere")
	a.requestQuietRefresh()
	h.waitFor(t, "the marks to go", func() bool { h.refresh(); return len(marked()) == 1 })
	if a.graphTracing() {
		t.Error("the highlight stays with nothing to light")
	}
	if got := marked(); !slices.Equal(got, []string{"side 1"}) {
		t.Errorf("after the push: marked %q", got)
	}
	a.settings.HideUnpushedMarks = true
	if got := marked(); len(got) > 0 {
		t.Errorf("turned off, and marked %q", got)
	}
}

func TestGoToWhereTheBranchStarted(t *testing.T) {
	h, _ := workHarness(t)
	a := h.app
	h.rightClick(t, "mine 2")
	h.chooseHighlight(t, "Go to where this branch started")
	h.refresh()
	if got := a.visibleCommits()[a.selectedCommit].Subject; got != "main 2" {
		t.Errorf("went to %q", got)
	}
	if a.graphTracing() {
		t.Error("going there began a highlight")
	}
	// HEAD is gone to again afterwards, not the last place.
	a.traceGraphHead(graphTraceLine)
	h.refresh()
	if got := a.visibleCommits()[a.selectedCommit].Subject; got != "mine 2" {
		t.Errorf("the highlight went to %q", got)
	}
}

// The bar is one and the same however the highlight began, and goes back to
// what was highlighted before.
func TestTheHighlightBarHasEveryChoice(t *testing.T) {
	h, git := workHarness(t)
	a := h.app
	side := git("rev-parse", "side")
	click := func(label string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			h.refresh()
		}
	}
	for name, begin := range map[string]func(){
		"a commit": func() { a.toggleGraphTrace(side) },
		"follow":   func() { a.graphTrace.follow = true },
	} {
		a.clearGraphTrace()
		begin()
		h.refresh()
		was := graphTraceBack{a.graphTrace.follow, a.graphTrace.hash}
		hostedShot(t, "bar-"+strings.ReplaceAll(name, " ", "-"), h.tester)
		click("Branch changes")
		if !a.graphTrace.head || a.graphTrace.mode != graphTraceOwn {
			t.Fatalf("%s: highlighted %+v", name, a.graphTrace)
		}
		click("Unpushed")
		if text, _ := workShown(a); len(text) != 3 {
			t.Errorf("%s: lit %q", name, text)
		}
		click("Current branch")
		if a.graphTrace.mode != graphTraceLine || !a.graphTrace.head {
			t.Errorf("%s: highlighted %+v", name, a.graphTrace)
		}
		hostedShot(t, "bar-current", h.tester)
		click("All related")
		if now := (graphTraceBack{a.graphTrace.follow, a.graphTrace.hash}); now != was || a.graphTrace.head || a.graphTrace.mode != graphTraceRelated {
			t.Errorf("%s: went back to %+v", name, a.graphTrace)
		}
		a.graphTrace.mode = graphTraceLine
	}
	// The arrow keys write the choice themselves.
	a.graphTrace.keyed[graphCurrentBranch] = 1
	for range 3 {
		h.refresh()
	}
	if !a.graphTrace.head || a.graphTrace.mode != graphTraceUnpushed {
		t.Errorf("by key: highlighted %+v", a.graphTrace)
	}
	// With everything pushed the choice is not taken.
	a.clearGraphTrace()
	git("push", "-q", "origin", "topic:elsewhere")
	a.requestQuietRefresh()
	h.waitFor(t, "the push", func() bool { h.refresh(); return len(a.graphWork.read.Unpushed) == 0 })
	a.graphTrace.follow = true
	h.refresh()
	click("Unpushed")
	if a.graphTrace.head || a.graphTraceChosen() != [2]int{0, -1} {
		t.Errorf("nothing to push, and highlighted %+v", a.graphTrace)
	}
	// On a wide pane the bar is one line.
	h.tester.Resize(2200, 900)
	a.filePaneWidth = 760
	redraw()
	for range 4 {
		h.refresh()
	}
	button, found := h.tester.AccessByRole(ui.RoleButton, "Stop highlighting")
	if !found {
		t.Fatal("no close button")
	}
	choice, closing := requireRect(t, h.tester, "Branch changes"), button.Bounds
	if choice.Y > closing.Y+closing.H || closing.Y > choice.Y+choice.H {
		t.Errorf("the choice at %v and the close button at %v are on two lines", choice, closing)
	}
	hostedShot(t, "bar-wide", h.tester)
}

// The choices keep inside a list as narrow as it opens, in every language.
func TestTheHighlightBarFitsInEveryLanguage(t *testing.T) {
	h, _ := historyHarness(t)
	a := h.app
	a.workspaceTab = sectionGraph
	a.graphFilter.applied, a.graphFilter.defaulted = repository.CommitFilter{}, false
	a.snapshot.Commits, a.snapshot.HeadHash = traceHistory(), "m2"
	a.snapshotSeq++
	a.graphTrace.follow = true
	defer func() { a.settings.Language = "en"; h.refresh() }()
	for _, language := range []string{"en", "zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		a.settings.Language = language
		for range 4 {
			h.refresh()
		}
		hostedShot(t, "bar-"+language, h.tester)
		row, ok := h.tester.AccessByRole(ui.RoleListItem, "subject m3")
		closing, found := h.tester.AccessByRole(ui.RoleButton, tr("Stop highlighting"))
		last := requireRect(t, h.tester, tr("Branch changes"))
		if !ok || !found {
			t.Fatalf("%s: row %v, close button %v", language, ok, found)
		}
		edge := row.Bounds.X + row.Bounds.W + 1
		if closing.Bounds.X+closing.Bounds.W > edge || last.X+last.W > edge {
			t.Errorf("%s: the close button %v or the last choice %v is past %v", language, closing.Bounds, last, edge)
		}
	}
}

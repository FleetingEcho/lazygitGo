package app

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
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
		click("Own changes")
		if !a.graphTrace.head || a.graphTrace.mode != graphTraceOwn {
			t.Fatalf("%s: highlighted %+v", name, a.graphTrace)
		}
		click("Unpushed")
		if text, _ := workShown(a); len(text) != 3 {
			t.Errorf("%s: lit %q", name, text)
		}
		click("Whole")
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
	// With everything pushed the choice is taken all the same.
	a.clearGraphTrace()
	git("push", "-q", "origin", "topic:elsewhere")
	a.requestQuietRefresh()
	h.waitFor(t, "the push", func() bool { h.refresh(); return len(a.graphWork.read.Unpushed) == 0 })
	a.graphTrace.follow = true
	h.refresh()
	click("Unpushed")
	if text, _ := workShown(a); !a.graphTrace.head || a.graphTrace.mode != graphTraceUnpushed || len(text) != 0 {
		t.Errorf("nothing to push, and lit %q by %+v", text, a.graphTrace)
	}
	if !h.tester.HasText("Every commit of this branch is on a remote.") {
		t.Errorf("the bar does not say why nothing is lit: %q", h.texts())
	}
	// Whatever is clicked, one choice of the two rows is on: the last.
	for _, name := range []string{"All related", "Unpushed", "Branch line", "Own changes", "Unpushed", "Whole", "All related"} {
		click(name)
		var on []string
		for _, info := range h.tester.AccessAll() {
			if info.Role == ui.RoleRadio && info.Checked {
				on = append(on, info.Name)
			}
		}
		if !slices.Equal(on, []string{name}) {
			t.Errorf("after %q these are on: %q", name, on)
		}
	}
	// Each row says what it is about.
	a.traceGraphHead(graphTraceLine)
	h.tester.Resize(2200, 900)
	a.filePaneWidth = 760
	redraw()
	for range 4 {
		h.refresh()
	}
	for title, choice := range map[string]string{"Chosen commit": "All related", "Current branch": "Whole"} {
		at, of := requireRect(t, h.tester, title), requireRect(t, h.tester, choice)
		if at.Y > of.Y+of.H || of.Y > at.Y+at.H || at.X > of.X {
			t.Errorf("%q at %v is not before its choices at %v", title, at, of)
		}
	}
	hostedShot(t, "bar-wide", h.tester)
}

// The choices keep inside a list as narrow as it opens, in every language.
func TestTheHighlightBarFitsInEveryLanguage(t *testing.T) {
	h, _ := historyHarness(t)
	a := h.app
	a.workspaceTab = sectionGraph
	a.graphFilter.reset()
	a.snapshot.Commits, a.snapshot.HeadHash = traceHistory(), "m2"
	a.snapshotSeq++
	a.snapshot.Branch, a.snapshot.Branches = "feature/a-long-name", []repository.Branch{{Name: "feature/a-long-name", Head: true}}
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
		last := requireRect(t, h.tester, tr("Own changes"))
		if !ok || !found {
			t.Fatalf("%s: row %v, close button %v", language, ok, found)
		}
		if name := requireRect(t, h.tester, "feature/a-long-name"); name.W < 60 {
			t.Errorf("%s: the branch's name has %v", language, name.W)
		}
		edge := row.Bounds.X + row.Bounds.W + 1
		if closing.Bounds.X+closing.Bounds.W > edge || last.X+last.W > edge {
			t.Errorf("%s: the close button %v or the last choice %v is past %v", language, closing.Bounds, last, edge)
		}
	}
}

// A click on a commit of another branch takes the highlight there. One on a
// commit of the branch highlighted does not, greyed or not.
func TestClickingAnotherBranchsCommitTakesTheHighlight(t *testing.T) {
	h, git := workHarness(t)
	a := h.app
	click := func(subject string) {
		t.Helper()
		row, ok := h.tester.AccessByRole(ui.RoleListItem, subject)
		if !ok {
			t.Fatalf("no row %q", subject)
		}
		h.tester.ClickAt(ui.Point{X: row.Bounds.X + row.Bounds.W - 12, Y: row.Bounds.Y + row.Bounds.H/2})
		for range 3 {
			h.refresh()
		}
	}
	side := git("rev-parse", "side")
	for name, mode := range map[string]int{"whole": graphTraceLine, "unpushed": graphTraceUnpushed, "own": graphTraceOwn} {
		a.clearGraphTrace()
		a.traceGraphHead(mode)
		h.waitFor(t, "HEAD", func() bool { h.refresh(); return !a.graphTrace.goHead })
		for _, own := range []string{"mine 1", "pushed 1"} {
			click(own)
			if !a.graphTrace.head || a.graphTrace.mode != mode {
				t.Errorf("%s: a click on %q, of the branch itself, left %+v", name, own, a.graphTrace)
			}
		}
		click("side 1")
		if a.graphTrace.head || a.graphTraceHash() != side || a.graphTraceChosen() != [2]int{0, -1} {
			t.Errorf("%s: a click on another branch left %+v", name, a.graphTrace)
		}
	}
	// So does a highlight pinned to one commit.
	a.clearGraphTrace()
	a.toggleGraphTrace(git("rev-parse", "topic"))
	h.refresh()
	click("side 1")
	if a.graphTraceHash() != side {
		t.Errorf("the highlight stayed with %+v", a.graphTrace)
	}
}

// The bar's arrow goes back to the newest commit, also once the newest were let
// go, and leaves the choice and the highlight alone.
func TestTheHighlightBarGoesBackToTheTop(t *testing.T) {
	h, git := workHarness(t)
	a := h.app
	tree := git("rev-parse", "HEAD^{tree}")
	tip := git("rev-parse", "HEAD")
	for i := range 60 {
		tip = git("commit-tree", tree, "-p", tip, "-m", fmt.Sprintf("more %d", i))
	}
	git("reset", "-q", "--soft", tip)
	a.requestQuietRefresh()
	h.waitFor(t, "the commits", func() bool { h.refresh(); return commitHashAt(a.visibleCommits(), 0) == tip && !a.graphFilter.loading })
	top := tip
	a.graphTrace.follow = true
	press := func(name string) {
		t.Helper()
		if err := h.tester.Click("Back to top"); err != nil {
			t.Fatal(err)
		}
		h.waitFor(t, name, func() bool {
			h.refresh()
			first, _ := a.commitList.Visible()
			return !a.graphFilter.loading && first == 0 && a.graphFilter.base == 0 && commitHashAt(a.visibleCommits(), 0) == top
		})
	}
	a.commitList.chooseRow(45)
	a.commitList.ScrollTo(45, s.Center)
	for range 4 {
		h.refresh()
	}
	if first, _ := a.commitList.Visible(); first == 0 {
		t.Fatal("the list did not scroll")
	}
	press("the top")
	if a.selectedCommit != 45 || !a.graphTracing() {
		t.Errorf("chosen %d, highlighted %+v", a.selectedCommit, a.graphTrace)
	}
	a.graphFilter.base, a.graphFilter.limit = 20, 40
	a.readCommitQueries("", false, 0, sectionGraph)
	h.waitFor(t, "the lower part", func() bool { h.refresh(); return !a.graphFilter.loading && commitHashAt(a.visibleCommits(), 0) != top })
	press("the top, read again")
}

// Each row of the bar counts its branch against the default branch, or against
// another once that is chosen for the row.
func TestTheHighlightBarComparesBranches(t *testing.T) {
	h, git := workHarness(t)
	a := h.app
	a.filePaneWidth = 760
	h.tester.Resize(2000, 800)
	git("push", "-q", "-u", "origin", "side")
	git("checkout", "-q", "side")
	git("commit", "-q", "--allow-empty", "-m", "side 2")
	git("checkout", "-q", "-b", "gone", "main")
	git("commit", "-q", "--allow-empty", "-m", "away 1")
	git("push", "-q", "origin", "gone:away")
	git("checkout", "-q", "topic")
	git("branch", "-q", "-D", "gone")
	a.requestQuietRefresh()
	row := func(subject string) int {
		return slices.IndexFunc(a.visibleCommits(), func(c repository.Commit) bool { return c.Subject == subject })
	}
	h.waitFor(t, "the new commits", func() bool { h.refresh(); return row("side 2") >= 0 && row("away 1") >= 0 && !a.graphFilter.loading })
	a.graphTrace.follow = true
	told := func(rev, base string) string {
		counts := strings.Fields(git("rev-list", "--left-right", "--count", rev+"..."+base))
		return trf("Compared with %s: ahead %s · behind %s", base, counts[0], counts[1])
	}
	shows := func(what, label string) {
		t.Helper()
		h.waitFor(t, what+": "+label, func() bool { h.refresh(); _, ok := h.tester.Find(label); return ok })
	}
	a.commitList.chooseRow(row("away 1"))
	shows("the current branch", told("topic", "origin/main"))
	shows("a remote branch", told("origin/away", "origin/main"))
	if !h.tester.HasText("vs origin/main") {
		t.Errorf("it does not say against what: %q", h.texts())
	}
	hostedShot(t, "bar-remote-apart", h.tester)
	a.commitList.chooseRow(row("side 2"))
	shows("a local branch", told("side", "origin/main"))

	// Another one is chosen for the current branch alone.
	click := func(label string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			h.refresh()
		}
	}
	click(told("topic", "origin/main"))
	hostedShot(t, "bar-bases", h.tester)
	h.tester.Type("origin/els")
	h.refresh()
	h.refresh()
	h.tester.Key(0, ui.KeyEnter)
	shows("against the one chosen", told("topic", "origin/elsewhere"))
	shows("the other row", told("side", "origin/main"))
	hostedShot(t, "bar-chosen-base", h.tester)

	// The counts follow a push, and a base that is gone gives way.
	before := told("topic", "origin/elsewhere")
	git("push", "-q", "origin", "topic:elsewhere")
	a.requestQuietRefresh()
	shows("after a push", told("topic", "origin/elsewhere"))
	if _, old := h.tester.Find(before); old {
		t.Error("the old counts stayed")
	}
	git("push", "-q", "origin", ":elsewhere")
	a.requestQuietRefresh()
	shows("without the one chosen", told("topic", "origin/main"))

	// What is highlighted chooses too, in place of what was chosen by hand.
	git("push", "-q", "origin", "HEAD~1:refs/heads/topic")
	a.requestQuietRefresh()
	h.waitFor(t, "topic on the remote", func() bool { h.refresh(); return a.remoteTwin("refs/heads/topic") == "refs/remotes/origin/topic" })
	for _, step := range []struct{ button, base string }{
		{"Unpushed", "origin/topic"}, {"Whole", "origin/main"}, {"Own changes", "origin/topic"},
	} {
		a.graphAparts.bases[graphCurrentBranch] = "refs/heads/side"
		click(step.button)
		shows(step.button, told("topic", step.base))
	}
	for _, button := range []string{"Branch line", "All related"} {
		a.graphAparts.bases[graphChosenCommit] = "refs/heads/side"
		click(button)
		shows(button, told("topic", "origin/main"))
	}
	// So does one that has nothing to light.
	git("push", "-q", "origin", "HEAD:refs/heads/topic")
	a.requestQuietRefresh()
	h.waitFor(t, "nothing to push", func() bool { h.refresh(); return len(a.graphWork.read.Unpushed) == 0 })
	click("Unpushed")
	shows("nothing to push", told("topic", "origin/topic"))

	// The default branch has nothing to be compared with until one is chosen.
	if base := a.defaultBase("refs/remotes/origin/main"); base != "" {
		t.Errorf("the default branch is compared with %q", base)
	}
	if base := a.defaultBase("refs/heads/main"); base != "refs/remotes/origin/main" {
		t.Errorf("the local one is compared with %q", base)
	}
}

func TestDefaultBaseGoesByTheRemote(t *testing.T) {
	a := newApp(repository.Opener{})
	t.Cleanup(a.shutdown)
	a.snapshot.HeadHash = "h"
	a.graphWork.read = &graphWork{head: "h", HeadWork: repository.HeadWork{BaseRefs: []string{"refs/remotes/origin/main", "refs/remotes/upstream/trunk"}}}
	a.snapshot.Branches = []repository.Branch{{Name: "mine", UpstreamRemote: "upstream", UpstreamBranch: "mine"}, {Name: "alone"}}
	for branch, want := range map[string]string{
		"refs/remotes/upstream/fix": "refs/remotes/upstream/trunk", "refs/remotes/origin/fix": "refs/remotes/origin/main",
		"refs/heads/mine": "refs/remotes/upstream/trunk", "refs/heads/alone": "refs/remotes/origin/main", "refs/remotes/upstream/trunk": "",
	} {
		if got := a.defaultBase(branch); got != want {
			t.Errorf("%s is compared with %q, want %q", branch, got, want)
		}
	}
}

// The list stays where it is as the counts come, on a narrow pane and a wide.
func TestTheHighlightBarKeepsItsHeight(t *testing.T) {
	h, _ := workHarness(t)
	a := h.app
	a.traceGraphHead(graphTraceLine)
	top := func() float32 {
		for range 3 {
			h.refresh()
		}
		row, ok := h.tester.AccessByRole(ui.RoleListItem, "side 1")
		if !ok {
			t.Fatal("no row")
		}
		return row.Bounds.Y
	}
	var whole [2]float32
	for _, width := range []float32{0, 760} {
		if width > 0 {
			a.filePaneWidth = width
			h.tester.Resize(2000, 800)
			redraw()
		}
		h.waitFor(t, "the counts", func() bool { h.refresh(); return len(a.graphAparts.found) > 0 && !a.graphAparts.loading })
		with, counts := top(), a.graphAparts.found
		// What a row is compared with is written out, whatever the width.
		names := 0
		for _, text := range h.texts() {
			if text == "vs origin/main" {
				names++
			}
		}
		if names != 2 {
			t.Errorf("at %v the bar names the base %d times: %q", width, names, h.texts())
		}
		if h.tester.HasText("0 commits") || a.graphTraceCount(graphCurrentBranch) != "" {
			t.Error("the whole branch is counted as its work")
		}
		stop, up := requireRect(t, h.tester, "Stop highlighting"), requireRect(t, h.tester, "Back to top")
		if chosen := requireRect(t, h.tester, "Chosen commit"); stop.Y > chosen.Y+chosen.H || up.Y != stop.Y || up.X+up.W > stop.X {
			t.Errorf("at %v the close button at %v is not in the corner, right of %v", width, stop, up)
		}
		base := requireRect(t, h.tester, "vs origin/main").W
		if tag := requireRect(t, h.tester, "On branch: topic").W; width == 0 {
			whole = [2]float32{base, tag}
		} else if whole != [2]float32{base, tag} {
			t.Errorf("the names are cut short on a narrow pane: %v, of %v", whole, [2]float32{base, tag})
		}
		hostedShot(t, fmt.Sprintf("bar-names-%v", width), h.tester)
		a.graphAparts.found, a.graphAparts.loading = nil, true
		if without := top(); without != with {
			t.Errorf("at %v the list starts at %v, and at %v once the counts are there", width, without, with)
		}
		a.graphAparts.found, a.graphAparts.loading = counts, false
	}
}

// History marks the commits that are only here as the Graph does, without the
// Graph having been open, in both kinds of rows, and as they are pushed.
func TestHistoryMarksWhatIsNotPushed(t *testing.T) {
	h, git := workHarness(t)
	a := h.app
	a.setWorkspaceTab(sectionHistory)
	a.graphWork = graphWorkState{}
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
	h.waitFor(t, "the marks", func() bool { return marks() == 3 })
	hostedShot(t, "history-marks", h.tester)
	a.toggleHistoryRows()
	h.waitFor(t, "the marks of compact rows", func() bool { return marks() == 3 })
	hostedShot(t, "history-marks-compact", h.tester)
	a.settings.HideUnpushedMarks = true
	if got := marks(); got != 0 {
		t.Errorf("turned off, and %d are marked", got)
	}
	a.settings.HideUnpushedMarks = false
	git("push", "-q", "origin", "topic:elsewhere")
	a.requestQuietRefresh()
	h.waitFor(t, "the marks to go", func() bool { return marks() == 0 })
}

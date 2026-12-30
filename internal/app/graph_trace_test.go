package app

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// traceHistory is newest first: main is m3-m2-m1-m0, "topic" forked from m1
// and was merged by m3, and "open" forked from m1 and is still its own tip.
func traceHistory() []repository.Commit {
	commit := func(hash string, parents ...string) repository.Commit {
		return repository.Commit{Hash: hash, ShortHash: hash, Subject: "subject " + hash, Parents: parents}
	}
	history := []repository.Commit{
		commit("open", "m1"),
		commit("m3", "m2", "t2"),
		commit("t2", "t1"),
		commit("m2", "m1"),
		commit("t1", "m1"),
		commit("m1", "m0"),
		commit("m0"),
	}
	history[1].Marks = &repository.CommitMarks{Refs: []repository.CommitRef{{Name: "main", Kind: repository.CommitRefBranch}}}
	return history
}

func litCommits(t *graphTraced) []string {
	var out []string
	for hash := range t.commits {
		out = append(out, hash)
	}
	slices.Sort(out)
	return out
}

func TestGraphTraceLineAndRelated(t *testing.T) {
	commits := traceHistory()
	layout := newGraphLayout(commits)
	for _, tc := range []struct {
		from          string
		line, related []string
	}{
		// A topic commit: its line runs down to the root and up into the merge.
		{"t1", []string{"m0", "m1", "m3", "t1", "t2"}, []string{"m0", "m1", "m3", "t1", "t2"}},
		// A commit on main: the line stays on main, while everything built on
		// it includes both branches.
		{"m1", []string{"m0", "m1", "m2", "m3"}, []string{"m0", "m1", "m2", "m3", "open", "t1", "t2"}},
		{"open", []string{"m0", "m1", "open"}, []string{"m0", "m1", "open"}},
	} {
		if got := litCommits(traceLine(commits, layout, tc.from, true)); !slices.Equal(got, tc.line) {
			t.Errorf("line of %s = %v, want %v", tc.from, got, tc.line)
		}
		if got := litCommits(traceRelated(commits, tc.from, true)); !slices.Equal(got, tc.related) {
			t.Errorf("related to %s = %v, want %v", tc.from, got, tc.related)
		}
	}
	// The merge's other side is not part of main's line.
	if line := traceLine(commits, layout, "m2", true); line.edge("m3", "t2") || !line.edge("m3", "m2") {
		t.Errorf("edges of main's line = %v", line.edges)
	}
}

func TestClickingAGraphDotHighlightsAndEscapeStops(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	// All branches: no filter of its own, so the graph lists the snapshot.
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	h.app.snapshot.Commits = traceHistory()
	h.app.snapshotSeq++
	for range 4 {
		h.refresh()
	}
	row, ok := h.tester.Find("subject t1")
	if !ok {
		t.Fatalf("no row for t1: %q", h.tester.Texts())
	}
	// A click on the text only chooses the commit.
	h.tester.ClickAt(ui.Point{X: row.X + 4, Y: row.Y + row.H/2})
	h.refresh()
	if h.app.graphTrace.hash != "" {
		t.Fatalf("a click on the subject highlighted %q", h.app.graphTrace.hash)
	}
	// The dot sits in t1's lane, in the gutter left of the row's text.
	item, ok := h.tester.AccessByRole(ui.RoleListItem, "subject t1")
	if !ok {
		t.Fatal("t1 has no list row")
	}
	rows := graphLayout(h.app.visibleCommits())
	at := slices.IndexFunc(h.app.visibleCommits(), func(c repository.Commit) bool { return c.Hash == "t1" })
	pitch := graphPitch(graphLaneCount(rows))
	dot := ui.Point{X: item.Bounds.X + 6 + graphLanePad + (float32(rows[at].pos)+0.5)*pitch, Y: item.Bounds.Y + item.Bounds.H/2}
	h.tester.ClickAt(dot)
	h.refresh()
	h.refresh()
	if h.app.graphTrace.hash != "t1" {
		t.Fatalf("a click on t1's dot highlighted %q", h.app.graphTrace.hash)
	}
	for _, text := range []string{"Branch line", "All related"} {
		if !h.tester.HasText(text) {
			t.Fatalf("the highlight bar lacks %q: %q", text, h.tester.Texts())
		}
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	h.refresh()
	if h.app.graphTrace.hash != "" || h.tester.HasText("All related") {
		t.Fatal("Escape did not stop the highlighting")
	}
}

func TestTheHighlightButtonFollowsTheChosenCommit(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	h.app.snapshot.Commits = traceHistory()
	h.app.snapshotSeq++
	for range 4 {
		h.refresh()
	}
	h.tester.Resize(1600, 900)
	h.refresh()
	if err := h.tester.Click("Highlight this branch"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	for _, hash := range []string{"t1", "open"} {
		if err := h.tester.Click("subject " + hash); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		if got := h.app.graphTraceHash(); got != hash {
			t.Fatalf("the highlight is on %q, want the chosen %q", got, hash)
		}
	}
	if err := h.tester.Click("Highlight this branch"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.graphTracing() {
		t.Fatal("the button did not take the highlight off")
	}
}

// Neither a long subject nor a narrow list pane pushes the highlight's close
// button out of the pane.
func TestTheHighlightBarStaysInThePane(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	h.app.snapshot.Commits = traceHistory()
	h.app.snapshot.Commits[4].Subject = strings.Repeat("git://git.kernel.org/pub/scm/", 6)
	h.app.snapshotSeq++
	for range 4 {
		h.refresh()
	}
	h.app.toggleGraphTrace("t1")
	for _, percent := range []float32{25, 55} {
		h.app.graphListPercent = percent
		redraw()
		for _, width := range []float32{900, 1150, 1500, 2200} {
			h.tester.Resize(width, 700)
			for range 4 {
				h.refresh()
			}
			row, ok := h.tester.AccessByRole(ui.RoleListItem, "subject m3")
			closing, found := h.tester.AccessByRole(ui.RoleButton, "Stop highlighting")
			if !ok || !found {
				t.Fatalf("at %v%% of %v: row %v, close button %v", percent, width, ok, found)
			}
			if end, edge := closing.Bounds.X+closing.Bounds.W, row.Bounds.X+row.Bounds.W; end > edge+1 {
				t.Errorf("at %v%% of %v the close button ends at %v, past the pane at %v", percent, width, end, edge)
			}
		}
	}
}

// A graph with more branches than fit pans to the chosen commit's lane, and a
// sideways scroll over the lanes pans it by hand.
func TestAWideGraphPansItsLanes(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	var commits []repository.Commit
	for i := range 45 {
		hash := fmt.Sprintf("tip%02d", i)
		commits = append(commits, repository.Commit{Hash: hash, ShortHash: hash, Subject: "subject " + hash, Parents: []string{"root"}})
	}
	h.app.snapshot.Commits = append(commits, repository.Commit{Hash: "root", ShortHash: "root", Subject: "root"})
	h.app.snapshotSeq++
	for range 4 {
		h.refresh()
	}
	h.app.selectedCommit = 44
	h.app.commitList.ScrollTo(44, s.Center)
	for range 6 {
		h.refresh()
	}
	followed := h.app.graphPan
	if followed <= 0 {
		t.Fatalf("the graph did not follow the last lane: pan %v", followed)
	}
	item, ok := h.tester.AccessByRole(ui.RoleListItem, "subject tip44")
	if !ok {
		t.Fatal("tip44 has no list row")
	}
	over := ui.Point{X: item.Bounds.X + 40, Y: item.Bounds.Y + item.Bounds.H/2}
	h.tester.Wheel(over, -60, 0, true, 0)
	h.refresh()
	if got := h.app.graphPan; got != followed-60 {
		t.Fatalf("a sideways scroll left the pan at %v, want %v", got, followed-60)
	}
	// A scroll down the list is the list's own.
	h.tester.Wheel(over, 0, -30, true, 0)
	h.refresh()
	if got := h.app.graphPan; got != followed-60 {
		t.Fatalf("a vertical scroll panned the graph to %v", got)
	}
}

// Folding the panes around the Graph, and changing its rows, keep the place in
// the list.
func TestTheGraphKeepsItsPlace(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	// One line at the top, then forty-five branches far below it.
	var commits []repository.Commit
	for i := range 100 {
		commits = append(commits, repository.Commit{Hash: fmt.Sprintf("m%03d", i), Subject: fmt.Sprintf("main %03d", i), Parents: []string{fmt.Sprintf("m%03d", i+1)}})
	}
	for i := range 45 {
		commits = append(commits, repository.Commit{Hash: fmt.Sprintf("tip%02d", i), Subject: fmt.Sprintf("tip %02d", i), Parents: []string{"m100"}})
	}
	h.app.snapshot.Commits = append(commits, repository.Commit{Hash: "m100", Subject: "root"})
	h.app.snapshotSeq++
	for range 4 {
		h.refresh()
	}
	h.app.selectedCommit = 144
	h.app.commitList.ScrollTo(144, s.Center)
	for range 6 {
		h.refresh()
	}
	if h.app.graphPan <= 0 {
		t.Fatal("the graph did not pan to the last branch")
	}
	first, _ := h.app.commitList.Visible()
	for _, step := range []func(){h.app.toggleMaximizeGraph, h.app.toggleMaximizeGraph, h.app.toggleGraphRows} {
		step()
		redraw()
		for range 6 {
			h.refresh()
		}
		if at, last := h.app.commitList.Visible(); at > first+2 || last < first {
			t.Fatalf("the list moved from row %d to %d..%d", first, at, last)
		}
	}
}

// The branch checked out can be highlighted from any commit's menu. What is on
// top of it, such as commits not pulled yet, stays gray.
func TestHighlightingTheCurrentBranchFromAnyCommit(t *testing.T) {
	h, _ := historyHarness(t)
	a := h.app
	a.workspaceTab = sectionGraph
	a.graphFilter.applied, a.graphFilter.defaulted = repository.CommitFilter{}, false
	a.snapshot.Commits, a.snapshot.HeadHash = traceHistory(), "m2"
	a.snapshotSeq++
	for range 4 {
		h.refresh()
	}
	label := trf("Highlight current branch (%s)", a.followedRef())
	choose := func(label string) {
		t.Helper()
		h.rightClick(t, "subject open")
		h.chooseHighlight(t, label)
		h.refresh()
	}
	lit := func() []string {
		layout, _ := a.graphLayoutFor(a.visibleCommits())
		return litCommits(a.graphTraceFor(a.visibleCommits(), layout))
	}
	choose(label)
	if got := lit(); !slices.Equal(got, []string{"m0", "m1", "m2"}) {
		t.Errorf("the line of HEAD = %v", got)
	}
	// The highlight goes along with a checkout, and everything merged into the
	// branch is related to it.
	a.snapshot.HeadHash, a.graphTrace.mode = "m3", graphTraceRelated
	if got := lit(); !slices.Equal(got, []string{"m0", "m1", "m2", "m3", "t1", "t2"}) {
		t.Errorf("related to HEAD = %v", got)
	}
	// Another commit's branch takes its place.
	choose("Highlight this branch")
	if a.graphTrace.head || a.graphTraceHash() != "open" {
		t.Errorf("highlighted %+v", a.graphTrace)
	}
	choose(label)
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if a.graphTracing() {
		t.Error("Escape did not stop the highlight")
	}
}

func TestHighlightingTheCurrentBranchGoesToIt(t *testing.T) {
	h, _ := historyHarness(t)
	a := h.app
	a.workspaceTab = sectionGraph
	a.graphFilter.applied, a.graphFilter.defaulted = repository.CommitFilter{}, false
	var commits []repository.Commit
	for i := range 200 {
		hash := fmt.Sprintf("other%03d", i)
		commits = append(commits, repository.Commit{Hash: hash, ShortHash: hash, Subject: "subject " + hash, Parents: []string{fmt.Sprintf("other%03d", i+1)}})
	}
	commits[199].Parents = []string{"m0"}
	a.snapshot.Commits, a.snapshot.HeadHash = append(commits, traceHistory()...), "m2"
	a.snapshotSeq++
	a.graphHeadSeen = "m2"
	a.selectedCommit = 0
	a.commitList.ScrollTo(0, s.Start)
	for range 4 {
		h.refresh()
	}
	h.rightClick(t, "subject other003")
	h.chooseHighlight(t, trf("Highlight current branch (%s)", a.followedRef()))
	for range 4 {
		h.refresh()
	}
	if got := a.visibleCommits()[a.selectedCommit].Hash; got != "m2" {
		t.Errorf("the chosen commit is %s", got)
	}
	if _, shown := h.tester.AccessByRole(ui.RoleListItem, "subject m2"); !shown {
		t.Error("the list did not go to the current branch")
	}
}

// The branch checked out can be far below the newest commits of the others, or
// left out by a filter. It is found all the same.
func TestHighlightingTheCurrentBranchReadsOnToIt(t *testing.T) {
	for name, test := range map[string]struct {
		newer  int
		filter repository.CommitFilter
	}{
		"every branch": {newer: 400},
		"filtered":     {newer: 400, filter: repository.CommitFilter{Query: "busy 39"}},
		// So far down that the newest commits are left out of the list.
		"very far": {newer: commitPageLimit + 100},
	} {
		t.Run(name, func(t *testing.T) { testHighlightFarHead(t, test.newer, test.filter) })
	}
}

func testHighlightFarHead(t *testing.T, newer int, filter repository.CommitFilter) {
	root := t.TempDir()
	run := func(stdin string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	var history strings.Builder
	add := func(branch, from, subject string, at int) {
		fmt.Fprintf(&history, "commit refs/heads/%s\nmark :%d\ncommitter Test <test@example.com> %d +0000\ndata %d\n%s\n", branch, at+1, 1700000000+at*60, len(subject), subject)
		if from != "" {
			fmt.Fprintf(&history, "from %s\n", from)
		}
		history.WriteString("\n")
	}
	add("mine", "", "root", 0)
	add("mine", "", "my newest commit", 1)
	add("busy", ":1", "busy 0", 2)
	for i := 1; i < newer; i++ {
		add("busy", "", fmt.Sprintf("busy %d", i), i+2)
	}
	run("", "init", "-q", "--initial-branch=mine")
	run(history.String(), "fast-import", "--quiet")
	run("", "reset", "-q", "--hard")
	head := run("", "rev-parse", "HEAD")

	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.path = root
	updated := newUpdates()
	a.update = updated.update
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	newest := fmt.Sprintf("busy %d", newer-1)
	openFixture(t, h.tester)
	h.settle(t)
	a.setWorkspaceTab(sectionGraph)
	a.openGraphAllBranches()
	if commitFilterNarrows(filter) {
		a.filterTarget, a.graphFilter.draft = sectionGraph, filter
		a.applyCommitFilter()
	}
	h.waitFor(t, "the newest commits", func() bool {
		commits := a.visibleCommits()
		return !a.graphFilter.loading && len(commits) > 0 && commits[0].Subject == newest
	})
	if a.graphHeadRow() >= 0 {
		t.Fatal("HEAD is in the first page: the test shows nothing")
	}
	reads := a.graphFilter.token
	h.rightClick(t, newest)
	h.chooseHighlight(t, trf("Highlight current branch (%s)", "mine"))
	h.waitFor(t, "HEAD in the list", func() bool { return !a.graphTrace.goHead && a.graphHeadRow() >= 0 })
	for range 4 {
		h.refresh()
	}
	if got := commitHashAt(a.visibleCommits(), a.selectedCommit); got != head {
		t.Errorf("the chosen commit is %s, want %s", got, head)
	}
	if _, shown := h.tester.AccessByRole(ui.RoleListItem, "my newest commit"); !shown {
		t.Error("the list did not go to the current branch")
	}
	if commitFilterNarrows(filter) {
		reads++
	}
	if got := a.graphFilter.token - reads; got != 1 {
		t.Errorf("the list was read %d times, want once", got)
	}
	if far := newer > commitPageLimit; far != (a.graphFilter.base > 0) {
		t.Errorf("%d newer commits are left out", a.graphFilter.base)
	}
	layout, _ := a.graphLayoutFor(a.visibleCommits())
	if got := len(litCommits(a.graphTraceFor(a.visibleCommits(), layout))); got != 2 {
		t.Errorf("%d commits are lit, want the 2 of the branch", got)
	}
}

// A long branch name is cut short in the menu, and told in full as the pointer
// rests there. One that fits needs no tooltip.
func TestHighlightingTheCurrentBranchCutsALongName(t *testing.T) {
	for name, cut := range map[string]bool{
		"lazygitGo-development":                               false,
		strings.Repeat("a", 32):                               false,
		"feature/a-name-far-too-long-for-the-menu-to-show-it": true,
	} {
		h, _ := historyHarness(t)
		a := h.app
		a.workspaceTab = sectionGraph
		a.graphFilter.applied, a.graphFilter.defaulted = repository.CommitFilter{}, false
		a.snapshot.Commits, a.snapshot.HeadHash = traceHistory(), "m2"
		a.snapshot.Branch, a.snapshot.Branches = name, []repository.Branch{{Name: name, Head: true}}
		a.snapshotSeq++
		h.refresh()
		h.rightClick(t, "subject m2")
		if !clickDrawnItem(h.tester, "Highlight") {
			t.Fatalf("no Highlight in the menu: %q", h.texts())
		}
		label := trf("Highlight current branch (%s)", shorten(name, 32))
		if err := h.tester.Hover(label); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		h.tester.Advance(2 * time.Second)
		if cut == strings.Contains(label, name) {
			t.Errorf("%q: the item says %q", name, label)
		}
		if got := h.tester.HasText(name); cut && !got {
			t.Errorf("%q is not told in full: %q", name, h.texts())
		}
	}
}

// What the branch checked out has not pulled yet is greyed, but its line is
// not. It is shown even where the list had the branch's own commits alone.
func TestHighlightingTheCurrentBranchShowsWhatIsNotPulled(t *testing.T) {
	for name, own := range map[string]int{"behind": 0, "diverged": 2} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			upstream, root := filepath.Join(dir, "upstream"), filepath.Join(dir, "mine")
			clock := 0
			git := func(in string, args ...string) {
				t.Helper()
				clock++
				cmd := exec.Command("git", append([]string{"-C", in, "-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...)
				date := fmt.Sprintf("%d +0000", 1700000000+clock*60)
				cmd.Env = append(cmd.Environ(), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v\n%s", args, err, out)
				}
			}
			commit := func(in, subject string) { git(in, "commit", "-q", "--allow-empty", "-m", subject) }
			git(dir, "init", "-q", "--initial-branch=main", upstream)
			commit(upstream, "pulled 1")
			commit(upstream, "pulled 2")
			git(dir, "clone", "-q", upstream, root)
			git(upstream, "branch", "other")
			for i := 1; i <= 5; i++ {
				commit(upstream, fmt.Sprintf("not pulled %d", i))
			}
			git(upstream, "checkout", "-q", "other")
			commit(upstream, "other 1")
			for i := 1; i <= own; i++ {
				commit(root, fmt.Sprintf("own %d", i))
			}
			git(root, "fetch", "-q")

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
			top := "pulled 2"
			if own > 0 {
				top = "own 2"
			}
			h.waitFor(t, "the branch's own commits", func() bool {
				commits := a.visibleCommits()
				_, behind := a.headUpstream()
				return behind && !a.graphFilter.loading && len(commits) == 2+own && commits[0].Subject == top
			})
			h.rightClick(t, top)
			h.chooseHighlight(t, trf("Highlight current branch (%s)", "main"))
			h.waitFor(t, "every branch", func() bool { return !a.graphTrace.goHead && len(a.visibleCommits()) == 8+own })
			for range 4 {
				h.refresh()
			}
			hostedShot(t, "highlight-"+name, h.tester)
			commits := a.visibleCommits()
			layout, _ := a.graphLayoutFor(commits)
			trace := a.graphTraceFor(commits, layout)
			for _, commit := range commits {
				text, line := true, true
				switch {
				case strings.HasPrefix(commit.Subject, "not pulled"):
					text = false
				case strings.HasPrefix(commit.Subject, "other"):
					text, line = false, false
				}
				if trace.commit(commit.Hash) != text || trace.dot(commit.Hash) != line {
					t.Errorf("%s: text lit %v, dot lit %v; want %v, %v", commit.Subject, trace.commit(commit.Hash), trace.dot(commit.Hash), text, line)
				}
				for _, parent := range commit.Parents {
					if trace.edge(commit.Hash, parent) != line {
						t.Errorf("%s: its line is lit %v, want %v", commit.Subject, !line, line)
					}
				}
			}
			if got := commits[a.selectedCommit].Subject; got != top {
				t.Errorf("the chosen commit is %q, want %q", got, top)
			}
		})
	}
}

// chooseHighlight chooses label from the open commit menu's Highlight submenu.
func (h *harness) chooseHighlight(t *testing.T, label string) {
	t.Helper()
	if h.tester.SystemMenu() != nil {
		if err := h.tester.ChooseMenuItem("Highlight", label); err != nil {
			t.Fatal(err)
		}
	} else if !clickDrawnItem(h.tester, "Highlight") || !clickDrawnItem(h.tester, label) {
		t.Fatalf("no menu item %q: %q", label, h.tester.Texts())
	}
	h.tester.Frame()
	h.settle(t)
}

// The line of a commit is that of the branch named for it: up to that branch's
// tip, and not into a branch that grew from there, whichever remote has it.
func TestTheLineEndsAtItsBranch(t *testing.T) {
	commit := func(hash, parent string, refs ...string) repository.Commit {
		c := repository.Commit{Hash: hash, ShortHash: hash, Subject: "subject " + hash}
		if parent != "" {
			c.Parents = []string{parent}
		}
		if len(refs) > 0 {
			c.Marks = &repository.CommitMarks{}
		}
		for _, name := range refs {
			kind := repository.CommitRefBranch
			if strings.Contains(name, "/") {
				kind = repository.CommitRefRemote
			}
			c.Marks.Refs = append(c.Marks.Refs, repository.CommitRef{Name: name, Kind: kind})
		}
		return c
	}
	for name, tc := range map[string]struct {
		commits []repository.Commit
		lines   map[string][]string
		branch  map[string]string
	}{
		"a fork from the tip of a remote's main": {
			[]repository.Commit{commit("f1", "m2", "upstream/fix"), commit("m2", "m1", "upstream/main", "upstream/HEAD"),
				commit("g1", "m0", "origin/other"), commit("m1", "m0"), commit("m0", "")},
			map[string][]string{"m1": {"m0", "m1", "m2"}, "m2": {"m0", "m1", "m2"}, "f1": {"f1", "m0", "m1", "m2"}, "g1": {"g1", "m0"}},
			map[string]string{"m1": "upstream/main", "f1": "upstream/fix", "g1": "origin/other"},
		},
		"a local main behind its remote": {
			[]repository.Commit{commit("f1", "m3", "fix"), commit("m3", "m2", "origin/main"), commit("m2", "m1"), commit("m1", "m0", "main"), commit("m0", "")},
			map[string][]string{"m0": {"m0", "m1", "m2", "m3"}, "m2": {"m0", "m1", "m2", "m3"}},
			map[string]string{"m0": "main", "m2": "origin/main"},
		},
	} {
		layout := newGraphLayout(tc.commits)
		for from, want := range tc.lines {
			if got := litCommits(traceLine(tc.commits, layout, from, true)); !slices.Equal(got, want) {
				t.Errorf("%s: the line of %s = %v, want %v", name, from, got, want)
			}
		}
		for from, want := range tc.branch {
			if got := branchesHolding(tc.commits, from); len(got) == 0 || got[0].Name != want {
				t.Errorf("%s: %s is on %v, want %s", name, from, got, want)
			}
		}
	}
}

func BenchmarkTraceLine(b *testing.B) {
	commits := make([]repository.Commit, 100_000)
	for i := range commits {
		commits[i].Hash = fmt.Sprintf("%040d", i)
		if i+1 < len(commits) {
			commits[i].Parents = []string{fmt.Sprintf("%040d", i+1)}
		}
	}
	commits[0].Marks = &repository.CommitMarks{Refs: []repository.CommitRef{{Name: "main", Kind: repository.CommitRefBranch}}}
	layout := newGraphLayout(commits)
	for b.Loop() {
		traceLine(commits, layout, commits[50_000].Hash, true)
	}
}

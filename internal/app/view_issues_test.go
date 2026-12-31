package app

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// issueSession is a GitHub server with two open issues and a pull request
// listed among them.
type issueSession struct {
	fakeSession
	mu     sync.Mutex
	writes []string
	posted bool
	closed bool // issue 12, once it was closed
	// listsLate has the list go on saying that it is open.
	listsLate bool
	// gate is what a write waits for.
	gate chan struct{}
	// texts are what single issues and comments say when they are read alone.
	texts map[string]string
}

func (s *issueSession) PullRequestTool(context.Context) (string, error) { return "gh", nil }

func (s *issueSession) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	s.mu.Lock()
	gate := s.gate
	s.mu.Unlock()
	if gate != nil && len(args) > 2 && args[1] == "--method" {
		<-gate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	one := `{"number":12,"title":"Crash when a repository has no commits yet","state":"open","html_url":"https://github.com/octo/project/issues/12",
		"body":"Opening a fresh repository closes the window.\n\n**Steps**\n\n1. ` + "`git init demo`" + `\n2. Open ` + "`demo`" + ` in the app\n\nExpected the Changes page. Seen on macOS 26 and Windows 11.",
		"user":{"login":"mira"},"assignees":[{"login":"octo"},{"login":"mira"}],"comments":2,"created_at":"2026-12-19T10:00:00Z","updated_at":"2026-12-22T08:00:00Z",
		"labels":[{"name":"bug","color":"d73a4a"},{"name":"help wanted","color":"008672"},{"name":"good first issue","color":"c5def5"}],"milestone":{"title":"v1.52"}}`
	if s.closed && !(s.listsLate && len(args) > 1 && strings.Contains(args[1], "issues?")) {
		one = strings.Replace(one, `"state":"open"`, `"state":"closed","closed_at":"2026-12-23T08:00:00Z"`, 1)
		one = strings.Replace(one, "2026-12-22T08", "2026-12-23T08", 1)
	}
	if len(args) > 2 && args[0] == "api" && args[1] == "--method" {
		s.writes = append(s.writes, strings.Join(args[2:], " "))
		s.posted = true
		if args[2] == "PATCH" && strings.HasSuffix(args[3], "issues/12") {
			s.closed = slices.Contains(args, "state=closed")
		}
		return `{"number":14,"title":"New one","state":"open"}`, nil
	}
	if len(args) < 2 || args[0] != "api" {
		return "", nil
	}
	for name, text := range s.texts {
		if strings.HasSuffix(args[1], name) && len(args) == 2 {
			answer, err := json.Marshal(map[string]any{"number": 12, "state": "open", "body": text})
			return string(answer), err
		}
	}
	switch path := args[1]; {
	case strings.HasPrefix(path, "search/issues"):
		if strings.Contains(path, "closed") {
			return `{"total_count":7}`, nil
		}
		return `{"total_count":3}`, nil
	case path == "repos/{owner}/{repo}/issues/11":
		return `{"number":11,"title":"Make the sidebar width adjustable","state":"open","body":"The second one.","user":{"login":"lee"}}`, nil
	case strings.HasPrefix(path, "repos/{owner}/{repo}/issues/11/comments"):
		return `[]`, nil
	case path == "user":
		return `{"login":"octo"}`, nil
	case path == "repos/{owner}/{repo}/issues/12":
		return one, nil
	case strings.HasPrefix(path, "repos/{owner}/{repo}/issues/12/comments"):
		return `[{"id":501,"body":"I can reproduce it. The history walk fails on an unborn branch.","user":{"login":"sam"},"created_at":"2026-12-20T09:00:00Z"},
			{"id":502,"body":"Thanks, I will take this one. A fix is on the way.","user":{"login":"octo"},"created_at":"2026-12-21T09:00:00Z"}]`, nil
	case strings.HasPrefix(path, "repos/{owner}/{repo}/issues?"):
		if strings.Contains(path, "state=closed") {
			return `[]`, nil
		}
		return `[` + one + `,
			{"number":11,"title":"Make the sidebar width adjustable and remember it for every repository that is opened","state":"open","html_url":"https://github.com/octo/project/issues/11","user":{"login":"lee"},"comments":0,"updated_at":"2026-12-15T08:00:00Z","labels":[{"name":"enhancement","color":"a2eeef"}]},
			{"number":10,"title":"A pull request","state":"open","pull_request":{}},
			{"number":9,"title":"Japanese input loses the last character","state":"open","user":{"login":"aki"},"assignees":[{"login":"sam"}],"comments":5,"updated_at":"2026-12-01T08:00:00Z"}]`, nil
	}
	return "", nil
}

func (s *issueSession) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
}

func (s *issueSession) written() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.writes)
}

func openIssuesHarness(t *testing.T) (*harness, *issueSession) {
	t.Helper()
	h := menuTestApp(t)
	snapshot := repository.Snapshot{Branch: "main", Remotes: []repository.Remote{{Name: "origin", URLs: []string{"git@github.com:octo/project.git"}}}}
	session := &issueSession{fakeSession: fakeSession{snapshot: snapshot}}
	h.app.snapshot, h.app.session, h.app.state = snapshot, session, stateReady
	h.app.openExternalURL = func(string) {}
	h.app.setWorkspaceTab(sectionIssues)
	h.waitFor(t, "the first issue", func() bool { return h.app.issues.detail != nil && !h.app.issues.reading })
	h.refresh()
	return h, session
}

func issueShot(t *testing.T, h *harness, name string) {
	t.Helper()
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		h.refresh()
		saveScreenshot(t, shots, name, h.tester)
	}
}

func TestIssuesPageShowsUnlessHidden(t *testing.T) {
	h, _ := openIssuesHarness(t)
	h.app.setSectionVisible(sectionIssues, false)
	if h.app.sectionVisible(sectionIssues) {
		t.Fatal("Issues is still shown once hidden")
	}
	// A profile from when the page had to be turned on gets it once.
	old := defaultSettings()
	old.VisibleSections, old.IssuesPageMigrated = []string{"code", "changes"}, false
	upgraded := normalizeSettings(old)
	if !slices.Contains(upgraded.VisibleSections, "issues") {
		t.Errorf("upgraded sections = %v", upgraded.VisibleSections)
	}
	upgraded.VisibleSections = []string{"code", "changes"}
	if again := normalizeSettings(upgraded); slices.Contains(again.VisibleSections, "issues") {
		t.Error("hidden Issues came back")
	}
	got := normalizeSectionOrder([]string{"code", "pull-requests", "changes"})
	if at := slices.Index(got, "issues"); at < 0 || got[at+1] != "pull-requests" {
		t.Errorf("an order saved before Issues puts it at %v", got)
	}
}

func TestIssuesStandAbovePullRequests(t *testing.T) {
	above := func(order []string) bool {
		return slices.Index(order, "issues")+1 == slices.Index(order, "pull-requests")
	}
	if fresh := defaultSettings(); !above(fresh.SectionOrder) || !slices.Contains(fresh.VisibleSections, "issues") {
		t.Errorf("a fresh profile has %v, showing %v", fresh.SectionOrder, fresh.VisibleSections)
	}
	old := defaultSettings()
	old.IssuesPlacementMigrated = false
	old.SectionOrder = slices.Clone(workspaceSectionIDs)
	moved := normalizeSettings(old)
	if !above(moved.SectionOrder) {
		t.Errorf("an older profile keeps %v", moved.SectionOrder)
	}
	// Moved back, or somewhere else before, it stays.
	moved.SectionOrder = slices.Clone(workspaceSectionIDs)
	if again := normalizeSettings(moved); above(again.SectionOrder) {
		t.Error("the user's own order was changed")
	}
	old.SectionOrder = append([]string{"issues"}, slices.DeleteFunc(slices.Clone(workspaceSectionIDs), func(id string) bool { return id == "issues" })...)
	if own := normalizeSettings(old); own.SectionOrder[0] != "issues" {
		t.Errorf("Issues left the user's place: %v", own.SectionOrder)
	}
}

func TestIssuesPageReadsAndComments(t *testing.T) {
	h, session := openIssuesHarness(t)
	issueShot(t, h, "issues-detail")
	if len(h.app.issues.items) != 3 {
		t.Fatalf("listed %d issues, want 3 without the pull request", len(h.app.issues.items))
	}
	for _, want := range []string{"Crash when a repository has no commits yet", "bug", "v1.52", "Thanks, I will take this one. A fix is on the way.", "3 Participants"} {
		if !h.reads(want) {
			t.Errorf("the page lacks %q: %q", want, h.texts())
		}
	}
	// Scroll to the composer, which only then takes a click.
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	issueShot(t, h, "issues-composer")
	h.app.issues.comment = "Fixed in the next build."
	h.refresh()
	if err := h.tester.Click("Post comment"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the comment to be posted", func() bool { return h.app.issues.busy == "" && h.app.issues.comment == "" })
	if got := session.written(); len(got) != 1 || !strings.HasPrefix(got[0], "POST repos/{owner}/{repo}/issues/12/comments") {
		t.Errorf("wrote %v", got)
	}

	// Closing asks first.
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	if err := h.tester.Click("Close issue"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	issueShot(t, h, "issues-confirm")
	if h.app.confirm == nil || len(session.written()) != 1 {
		t.Fatalf("closing did not ask first: %v", session.written())
	}
	h.app.confirm = nil

	h.app.openNewIssue()
	h.app.issues.newTitle = "Remember the window size"
	h.refresh()
	issueShot(t, h, "issues-new")
	if err := h.tester.Click("Create issue"); err != nil {
		t.Fatal(err)
	}
	// The server's list does not have it yet; the page shows it all the same.
	h.waitFor(t, "the new issue to be listed", func() bool {
		made, ok := h.app.selectedIssue()
		return ok && made.Number == 14 && !h.app.issues.loading
	})
}

// turnIssue closes or reopens the chosen issue, as its dialog does.
func (h *harness) turnIssue(t *testing.T) {
	t.Helper()
	issue, _ := h.app.selectedIssue()
	h.app.confirmIssueState(issue)
	h.app.confirm.run()
	h.app.confirm = nil
}

// issueRows counts the rows of the list that show a state.
func (h *harness) issueRows(state string) (n int) {
	h.refresh()
	for _, info := range h.tester.AccessAll() {
		if info.Name == state && info.Bounds.W == 15 {
			n++
		}
	}
	return n
}

// An issue closed on the page leaves the open ones, also when the server's own
// list and count do not know yet, and comes back when it is opened again.
func TestClosingAnIssueTakesItsRow(t *testing.T) {
	h, session := openIssuesHarness(t)
	h.waitFor(t, "the counts", func() bool { return h.app.issues.counts != nil })
	settled := func() bool { return h.app.issues.busy == "" && !h.app.issues.reading && !h.app.issues.loading }
	check := func(when string, open, closed int, state forge.State, tabs ...string) {
		t.Helper()
		if o, c := h.issueRows("Open"), h.issueRows("Closed"); o != open || c != closed {
			t.Errorf("%s: %d rows are open and %d closed, want %d and %d", when, o, c, open, closed)
		}
		if issue, ok := h.app.selectedIssue(); !ok || issue.Number != 12 || issue.State != state || h.app.issues.detail == nil || h.app.issues.detail.Issue.State != state {
			t.Errorf("%s: the page is on %+v", when, issue)
		}
		for _, tab := range tabs {
			if !h.tester.HasText(tab) {
				t.Errorf("%s: no tab %q", when, tab)
			}
		}
	}
	check("at first", 3, 0, forge.StateOpen, "Open (3)", "Closed (7)")
	// What a look begun before the change found, and a slow server still says.
	stale := slices.Clone(h.app.issues.items)

	session.set(func() { session.listsLate = true })
	h.turnIssue(t)
	h.waitFor(t, "the issue to be closed", settled)
	check("once closed", 2, 0, forge.StateClosed, "Open (2)", "Closed (8)", "Reopen issue")
	issueShot(t, h, "issue-closed")
	h.app.showFreshIssues(slices.Clone(stale), "")
	check("after an old list came in", 2, 0, forge.StateClosed, "Open (2)", "Closed (8)")
	h.app.refreshIssues()
	h.waitFor(t, "the list", settled)
	check("after the open issues were read again", 2, 0, forge.StateClosed, "Open (2)", "Closed (8)")

	h.turnIssue(t)
	h.waitFor(t, "the issue to be opened", settled)
	check("opened again", 3, 0, forge.StateOpen, "Open (3)", "Closed (7)")

	// Every state together: its row stays and says so.
	h.app.issues.filter = 2
	h.app.chooseIssueFilter()
	h.waitFor(t, "every issue", settled)
	h.turnIssue(t)
	h.waitFor(t, "the issue to be closed", settled)
	check("closed among all", 2, 1, forge.StateClosed)

	// A later change on the server is not held back.
	later := stale[0]
	later.UpdatedAt = time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	h.app.showFreshIssues(append([]forge.Issue{later}, stale[1:]...), "")
	if open := h.issueRows("Open"); open != 3 || len(h.app.issues.newer) != 0 {
		t.Errorf("opened again elsewhere: %d rows are open, %d remembered", open, len(h.app.issues.newer))
	}
}

// The last open issue leaves an empty list, not one that says it is open.
func TestClosingTheLastOpenIssue(t *testing.T) {
	h, _ := openIssuesHarness(t)
	h.waitFor(t, "the counts", func() bool { return h.app.issues.counts != nil })
	h.app.showFreshIssues(h.app.issues.items[:1:1], "")
	h.turnIssue(t)
	h.waitFor(t, "the issue to be closed", func() bool { return h.app.issues.busy == "" && !h.app.issues.reading })
	h.refresh()
	for _, want := range []string{"Open (0)", "No open issues", "Reopen issue"} {
		if !h.tester.HasText(want) {
			t.Errorf("no %q: %q", want, h.texts())
		}
	}
	issueShot(t, h, "issue-closed-last")
}

// It leaves too if another issue was chosen meanwhile, which stays chosen.
func TestClosingAnIssueWhileReadingAnother(t *testing.T) {
	h, session := openIssuesHarness(t)
	gate := make(chan struct{})
	session.set(func() { session.gate = gate })
	h.turnIssue(t)
	h.app.chooseIssueRow(1)
	close(gate)
	h.waitFor(t, "the issue to be closed", func() bool {
		return h.app.issues.busy == "" && !h.app.issues.reading && h.app.issues.newer[12].State == forge.StateClosed
	})
	if open, closed := h.issueRows("Open"), h.issueRows("Closed"); open != 2 || closed != 0 {
		t.Errorf("%d rows are open and %d closed", open, closed)
	}
	if issue, _ := h.app.selectedIssue(); issue.Number != 11 || h.app.issues.detail == nil || h.app.issues.detail.Issue.Number != 11 {
		t.Errorf("the page went to #%d", issue.Number)
	}
}

func TestIssuesPageReadOnlyAndEmpty(t *testing.T) {
	h, _ := openIssuesHarness(t)
	h.app.issues.readOnly = forge.HintGiteaNoIssues
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 2000)
	h.refresh()
	issueShot(t, h, "issues-readonly")
	if h.tester.HasText("Markdown is supported") {
		t.Error("a read-only token still has the composer")
	}
	h.app.issues.filter = 1
	h.app.chooseIssueFilter()
	h.waitFor(t, "the closed list", func() bool { return !h.app.issues.loading })
	h.refresh()
	issueShot(t, h, "issues-empty")
	if !h.tester.HasText("No matching issues") {
		t.Errorf("no empty state: %q", h.texts())
	}
}

func TestIssuesChipHidesAndShowsThePage(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	h.app.settingsUI.page = settingsPageWorkspace
	h.app.openSettings()
	h.refresh()
	for _, want := range []bool{false, true} {
		if err := h.tester.Click("Show Issues"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		if got := slices.Contains(h.app.settings.VisibleSections, "issues"); got != want {
			t.Fatalf("shown = %v, want %v: %v", got, want, h.app.settings.VisibleSections)
		}
	}
}

func TestHTMLImagesBecomeMarkdown(t *testing.T) {
	for in, want := range map[string]string{
		`<img width="7" alt="shot [1]" src="https://x.test/a.png?x=1&amp;y=2" />`: "![shot (1)](<https://x.test/a.png?x=1&y=2>)",
		`<p align="center"><img src='/uploads/a.png'></p>`:                        "![image](</uploads/a.png>)",
		"`<img src=a>` and\n```\n<img src=\"b\">\n```":                            "`<img src=a>` and\n```\n<img src=\"b\">\n```",
		"a < b": "a < b",
	} {
		if got := htmlImagesToMarkdown(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}

// A plain click on a row shows that issue, and the tabs say how many each has.
func TestIssuesRowClickChoosesAndTabsCount(t *testing.T) {
	h, _ := openIssuesHarness(t)
	h.waitFor(t, "the counts", func() bool { return h.app.issues.counts != nil })
	h.refresh()
	for _, want := range []string{"Open (3)", "Closed (7)", "All (10)"} {
		if !h.tester.HasText(want) {
			t.Errorf("no %q tab: %q", want, h.texts())
		}
	}
	for _, theme := range []string{"", "GitHub Light"} {
		rowShot(t, h, theme, "issues")
	}
	rect, ok := h.tester.Find("#11 · lee")
	if !ok {
		rect, ok = h.tester.Find("Make the sidebar width adjustable and remember it for every repository that is opened")
	}
	if !ok {
		t.Fatal("no second row")
	}
	h.tester.ClickAt(ui.Point{X: rect.X + 4, Y: rect.Y + 4})
	h.refresh()
	h.waitFor(t, "the second issue", func() bool {
		return h.app.issues.detail != nil && h.app.issues.detail.Issue.Number == 11
	})
}

// The draft shows in the block editor, and as source in the Markdown tab,
// without either one rewriting it.
func TestIssueCommentPreview(t *testing.T) {
	h, _ := openIssuesHarness(t)
	const draft = "## Plan\n\n* [x] reproduce\n* [ ] fix\n\nSee @mira and #11 about some_name, then **open** `git init`.\n\n```go\nfmt.Println(1)\n```"
	h.app.issues.comment = draft
	h.refresh()
	h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 4000)
	h.refresh()
	issueShot(t, h, "issues-preview")
	for _, tab := range []string{"Markdown", "Rich text"} {
		if err := h.tester.Click(tab); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		h.tester.Scroll(ui.Point{X: 700, Y: 500}, 0, 4000)
		h.refresh()
	}
	if h.app.issues.comment != draft {
		t.Errorf("changing tabs rewrote the draft: %q", h.app.issues.comment)
	}
	// What the editor writes after a change keeps what a server reads.
	if err := h.tester.Click("Add comment"); err != nil {
		t.Fatal(err)
	}
	h.tester.Key(ui.Cmd, ui.KeyEnd)
	h.tester.Type("x")
	h.refresh()
	for _, want := range []string{"@mira", "#11", "some_name", "**open**", "`git init`", "[x] reproduce", "fmt.Println(1)"} {
		if !strings.Contains(h.app.issues.comment, want) {
			t.Errorf("editing lost %q: %q", want, h.app.issues.comment)
		}
	}
}

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestChangeRequestCountBadgeExplainsPaging(t *testing.T) {
	if tooltip := changeRequestCountTooltip(50, true); !strings.Contains(tooltip, "50") || !strings.Contains(tooltip, "Scroll down to load more") {
		t.Fatalf("paged count tooltip = %q", tooltip)
	}
}

func TestPullRequestCountIsNotShownInWorkspaceSidebar(t *testing.T) {
	a := newApp(fakeOpener{})
	a.changeRequests.items = make([]forge.ChangeRequest, 50)
	if got := a.sectionCount(sectionPullRequests); got != 0 {
		t.Fatalf("Pull Request sidebar count = %d, want none", got)
	}
}

type changeRequestListSession struct {
	fakeSession
	tool   string
	output string
	err    error
	calls  [][]string
}

func TestPullRequestCommentMutationClearsDraftAndRefreshesDetail(t *testing.T) {
	h := menuTestApp(t)
	session := &changeRequestListSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "feature"}},
		tool:        "gh",
		output:      `[{"number":42,"title":"Ship it","state":"OPEN","url":"https://example.com/pull/42","author":{"login":"octo"},"headRefName":"feature","baseRefName":"main"}]`,
	}
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the pull request detail", func() bool { return h.app.changeRequests.detail != nil })

	h.app.changeRequests.commentDraft = "hello review"
	h.app.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationComment, Body: h.app.changeRequests.commentDraft})
	h.waitFor(t, "the comment mutation", func() bool {
		return !h.app.changeRequests.mutationBusy && h.app.changeRequests.commentDraft == ""
	})

	wantEndpoint := "repos/{owner}/{repo}/issues/42/comments"
	found := false
	for _, args := range session.calls {
		if len(args) == 6 && args[0] == "api" && args[1] == "--method" && args[2] == "POST" && args[3] == wantEndpoint && args[5] == "body=hello review" {
			found = true
		}
	}
	if !found {
		t.Fatalf("comment command missing from calls %q", session.calls)
	}
}

func TestParseReviewPatchTracksOldAndNewCoordinates(t *testing.T) {
	lines := parseReviewPatch("@@ -10,3 +20,4 @@ heading\n context\n-old\n+new\n+more\n tail\n")
	if len(lines) != 6 {
		t.Fatalf("lines = %#v", lines)
	}
	wants := [][2]int{{0, 0}, {10, 20}, {11, 0}, {0, 21}, {0, 22}, {12, 23}}
	for i, want := range wants {
		if lines[i].oldLine != want[0] || lines[i].newLine != want[1] {
			t.Errorf("line %d coordinates = %d/%d, want %d/%d", i, lines[i].oldLine, lines[i].newLine, want[0], want[1])
		}
	}
}

func (s *changeRequestListSession) PullRequestTool(context.Context) (string, error) {
	return s.tool, nil
}

func (s *changeRequestListSession) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	s.calls = append(s.calls, append([]string(nil), args...))
	if s.tool == "gh" && len(args) > 1 && args[0] == "api" {
		if args[1] == "repos/{owner}/{repo}/pulls/42" {
			return `{"body":"Details","mergeable_state":"clean"}`, nil
		}
		return `[]`, nil
	}
	return s.output, s.err
}

func TestChangeRequestFailureUsesNotificationAndRefresh(t *testing.T) {
	h := menuTestApp(t)
	session := &changeRequestListSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "feature"}},
		tool:        "glab",
		err:         errors.New("glab: not logged in"),
	}
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the pull request failure", func() bool {
		return h.app.changeRequests.loaded && h.app.changeRequests.err != ""
	})
	h.tester.Frame()

	const guidance = "Check your Git hosting settings, then click Refresh to try again."
	if !h.tester.HasText("Git action failed") || !h.tester.HasText("glab: not logged in") {
		t.Fatalf("failure did not produce an error notification: %q", h.texts())
	}
	if !h.tester.HasText("Sign in to view pull requests") || !h.tester.HasText(guidance) || h.tester.HasText("Retry") {
		t.Fatalf("error pane did not explain the sign-in problem: %q", h.texts())
	}
	if _, ok := h.tester.Find("Git hosting settings"); !ok {
		t.Fatalf("error pane has no host configuration action: %q", h.texts())
	}

	before := len(session.calls)
	session.err = nil
	session.output = `[{"iid":7,"title":"Ready","state":"opened","web_url":"https://gitlab.example.com/group/project/-/merge_requests/7","source_branch":"feature","target_branch":"main"}]`
	if err := h.tester.Click("Refresh pull requests"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the refreshed pull request list", func() bool {
		return h.app.changeRequests.err == "" && len(h.app.changeRequests.items) == 1
	})
	if len(session.calls) <= before {
		t.Fatal("Refresh did not retry the host request")
	}
}

func TestPullRequestsSectionLoadsGitHubAndPublishesSelection(t *testing.T) {
	h := menuTestApp(t)
	session := &changeRequestListSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "feature"}},
		tool:        "gh",
		output:      `[{"number":42,"title":"Ship it","state":"OPEN","url":"https://example.com/pull/42","author":{"login":"octo"},"headRefName":"feature","baseRefName":"main"}]`,
	}
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the pull request list", func() bool { return h.app.changeRequests.loaded })
	h.waitFor(t, "the pull request detail", func() bool { return h.app.changeRequests.detail != nil })

	if h.app.changeRequests.err != "" || len(h.app.changeRequests.items) != 1 {
		t.Fatalf("change requests = %#v, error %q", h.app.changeRequests.items, h.app.changeRequests.err)
	}
	if h.app.changeRequests.selected != 0 || h.app.changeRequests.items[0].Number != 42 {
		t.Fatalf("selection = %d, requests %#v", h.app.changeRequests.selected, h.app.changeRequests.items)
	}
	if len(session.calls) == 0 || len(session.calls[0]) < 2 || session.calls[0][0] != "pr" || session.calls[0][1] != "list" {
		t.Fatalf("hosting calls = %q", session.calls)
	}
	if h.app.changeRequests.detail.Description != "Details" {
		t.Fatalf("detail = %#v", h.app.changeRequests.detail)
	}
}

func TestEmptyGitHubPullRequestListKeepsToolbarLinks(t *testing.T) {
	h := menuTestApp(t)
	snapshot := repository.Snapshot{
		Branch: "feature",
		Remotes: []repository.Remote{
			{Name: "backup", URLs: []string{"https://github.com/octo/backup.git"}},
			{Name: "origin", URLs: []string{"git@github.com:octo/project.git"}},
		},
	}
	h.app.snapshot = snapshot
	h.app.session = &changeRequestListSession{fakeSession: fakeSession{snapshot: snapshot}, tool: "gh", output: `[]`}
	h.app.state = stateReady
	var opened string
	h.app.openExternalURL = func(address string) { opened = address }
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the empty pull request list", func() bool { return h.app.changeRequests.loaded })
	h.tester.Frame()
	if !h.tester.HasText("Connected · No open pull requests") || !h.tester.HasText("github.com/octo/project") {
		t.Fatalf("expected the empty state, got %q", h.texts())
	}
	for _, button := range []struct{ label, address string }{
		{"New pull request", "https://github.com/octo/project/compare"},
		{"Issues", "https://github.com/octo/project/issues"},
	} {
		if err := h.tester.Click(button.label); err != nil {
			t.Fatal(err)
		}
		if opened != button.address {
			t.Errorf("%s opened %q, want %q", button.label, opened, button.address)
		}
	}
	h.app.changeRequests.search = "no matches"
	h.app.chooseChangeRequestFilter()
	h.waitFor(t, "the filtered result", func() bool { return !h.app.changeRequests.loading })
	if !h.tester.HasText("Connected · No matching pull requests") {
		t.Fatalf("expected the filtered empty state, got %q", h.texts())
	}
}

type pendingHostingListSession struct {
	fakeSession
	lists      atomic.Int32
	started    chan context.Context
	release    chan struct{}
	responding chan struct{}
}

func (s *pendingHostingListSession) RunHostingCommand(ctx context.Context, _ string, args []string) (string, error) {
	if len(args) == 2 && args[0] == "api" && args[1] == "repos/{owner}/{repo}/pulls/2" {
		return `{"body":"New review"}`, nil
	}
	if len(args) < 2 || args[0] != "pr" || args[1] != "list" {
		return `[]`, nil
	}
	if s.lists.Add(1) == 1 {
		s.started <- ctx
		// A transport can finish with a response even after cancellation.
		<-s.release
		close(s.responding)
		return `[{"number":1,"title":"Old project","state":"OPEN","url":"https://github.com/octo/old/pull/1"}]`, nil
	}
	return `[{"number":2,"title":"New project","state":"OPEN","url":"https://github.com/octo/new/pull/2"}]`, nil
}

func TestHostingChangeCancelsInFlightPullRequests(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		name := "switch project"
		if disabled {
			name = "turn hosting off"
		}
		t.Run(name, func(t *testing.T) {
			h := menuTestApp(t)
			h.app.sshSecretBackend = &fakeSSHKeychain{}
			session := &pendingHostingListSession{
				started: make(chan context.Context, 1), release: make(chan struct{}), responding: make(chan struct{}),
			}
			t.Cleanup(func() { close(session.release) })
			h.app.session = session
			h.app.setWorkspaceTab(sectionPullRequests)
			var old context.Context
			select {
			case old = <-session.started:
			case <-time.After(5 * time.Second):
				t.Fatal("original list request did not start")
			}
			h.app.settings.HostingAccounts = []hostingAccount{{ID: "profile", Provider: hostingProviderGitHub, URL: "https://github.com"}}
			h.app.settings.HostingBindings = map[string]hostingBinding{
				h.app.remoteWebRepositoryKey(): {ProfileID: "profile", Project: "octo/new", Disabled: disabled},
			}
			h.app.reloadChangeRequestsAfterAccessChange()
			if old.Err() != context.Canceled || len(h.app.changeRequests.items) != 0 {
				t.Fatalf("configuration change left the old read active: %v, %+v", old.Err(), h.app.changeRequests.items)
			}
			// Let the old transport finish while the replacement load is active.
			session.release <- struct{}{}
			<-session.responding
			if disabled {
				h.updates.flushPending()
				h.tester.Frame()
				if session.lists.Load() != 1 || !h.tester.HasText("Git hosting is turned off") {
					t.Fatalf("hosting off started a new read or showed the wrong state: %q", h.texts())
				}
				return
			}
			h.waitFor(t, "the new project’s list", func() bool { return h.app.changeRequests.loaded })
			if len(h.app.changeRequests.items) != 1 || h.app.changeRequests.items[0].Number != 2 || !h.tester.HasText("github.com/octo/new") {
				t.Fatalf("new project was not published: %q", h.texts())
			}
		})
	}
}

type bitbucketReviewSession struct {
	fakeSession
	tool      string
	responses map[string]string
}

func (s *bitbucketReviewSession) PullRequestTool(context.Context) (string, error) {
	return s.tool, nil
}

func (s *bitbucketReviewSession) RunHostingCommand(_ context.Context, tool string, args []string) (string, error) {
	if tool != s.tool || len(args) != 2 || args[0] != "api" {
		return "", fmt.Errorf("unexpected hosting command %s %q", tool, args)
	}
	endpoint, _, _ := strings.Cut(args[1], "?")
	if response, ok := s.responses[endpoint]; ok {
		return response, nil
	}
	return "", fmt.Errorf("no fixture for %s", endpoint)
}

const bitbucketReviewDiff = "diff --git a/review.txt b/review.txt\n--- a/review.txt\n+++ b/review.txt\n@@ -1 +1 @@\n-before\n+after\n"

func TestBitbucketCloudPullRequestRendersReview(t *testing.T) {
	const list = "{repository}/pullrequests"
	const base = list + "/12"
	const pull = `{"id":12,"title":"Update the project","description":"Review description","state":"OPEN",
		"source":{"branch":{"name":"feature"},"commit":{"hash":"abcdef"}},"destination":{"branch":{"name":"main"}},
		"author":{"nickname":"author"},"reviewers":[{"nickname":"reviewer"}],
		"links":{"html":{"href":"https://bitbucket.org/team/project/pull-requests/12"}}}`
	assertBitbucketReviewRenders(t, repository.BitbucketCloudTool, map[string]string{
		list:               `{"values":[` + pull + `]}`,
		base:               pull,
		base + "/diffstat": `{"values":[{"status":"modified","new":{"path":"review.txt"},"lines_added":1,"lines_removed":1}]}`,
		base + "/diff":     bitbucketReviewDiff,
		base + "/commits":  `{"values":[{"hash":"abcdef","message":"Update review file","author":{"raw":"author"}}]}`,
		base + "/comments": `{"values":[{"id":1,"content":{"raw":"Review comment"},"user":{"nickname":"reviewer"}}]}`,
		base + "/statuses": `{"values":[{"state":"FAILED","key":"ci","name":"Project build","description":"Tests failed"}]}`,
	})
}

func TestBitbucketDataCenterPullRequestRendersReview(t *testing.T) {
	const list = "{repository}/pull-requests"
	const base = list + "/12"
	const pull = `{"id":12,"title":"Update the project","description":"Review description",
		"state":"OPEN","fromRef":{"displayId":"feature","latestCommit":"abcdef"},"toRef":{"displayId":"main"},
		"author":{"user":{"name":"author"}},"reviewers":[{"user":{"name":"reviewer"},"approved":true}],
		"links":{"self":[{"href":"https://bitbucket.example.com/projects/PROJ/repos/project/pull-requests/12"}]}}`
	assertBitbucketReviewRenders(t, repository.BitbucketServerTool, map[string]string{
		list:                                   `{"values":[` + pull + `]}`,
		base:                                   pull,
		base + "/merge":                        `{"canMerge":true}`,
		base + "/changes":                      `{"values":[{"type":"MODIFY","path":{"toString":"review.txt"}}]}`,
		base + ".diff":                         bitbucketReviewDiff,
		base + "/commits":                      `{"values":[{"id":"abcdef","message":"Update review file","author":{"name":"author"}}]}`,
		base + "/activities":                   `{"isLastPage":true,"values":[{"action":"COMMENTED","comment":{"id":1,"text":"Review comment","author":{"name":"reviewer"}}}]}`,
		"rest/build-status/1.0/commits/abcdef": `{"values":[{"state":"FAILED","key":"ci","name":"Project build","description":"Tests failed"}]}`,
	})
}

func assertBitbucketReviewRenders(t *testing.T, tool string, responses map[string]string) {
	t.Helper()
	h := menuTestApp(t)
	h.app.session = &bitbucketReviewSession{tool: tool, responses: responses}
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the Bitbucket review", func() bool {
		return h.app.changeRequests.detail != nil || h.app.changeRequests.err != "" || h.app.changeRequests.detailErr != ""
	})
	if h.app.changeRequests.detail == nil {
		t.Fatalf("Bitbucket review failed: list %q, detail %q", h.app.changeRequests.err, h.app.changeRequests.detailErr)
	}
	assertText := func(labels ...string) {
		t.Helper()
		h.tester.Frame()
		for _, label := range labels {
			if !h.tester.HasText(label) {
				t.Errorf("Pull Request missing %q in %q", label, h.texts())
			}
		}
	}
	assertText("Update the project", "Review description", "Review comment", "reviewer")
	h.app.changeRequests.tab = 1
	assertText("Update review file")
	h.app.changeRequests.tab = 2
	assertText("Changed files", "review.txt")
	if h.app.changeRequests.diffState == nil || h.app.changeRequests.diffErr != "" {
		t.Fatalf("diff viewer did not load the Bitbucket patch: %q", h.app.changeRequests.diffErr)
	}
	h.app.changeRequests.tab = 3
	assertText("Project build", "Tests failed")
}

// Unticking the configuration switches Git hosting off for the repository: the
// list it had is dropped and nothing is read from whatever login gh or glab
// hold, until a configuration is applied again.
func TestPullRequestsAreNotLoadedWhenHostingIsSwitchedOff(t *testing.T) {
	h := menuTestApp(t)
	session := &changeRequestListSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "feature"}},
		tool:        "glab",
		output:      `[{"iid":7,"title":"Ready","state":"opened","web_url":"https://gitlab.example.com/group/project/-/merge_requests/7","source_branch":"feature","target_branch":"main"}]`,
	}
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the pull request list", func() bool { return len(h.app.changeRequests.items) == 1 })

	key := h.app.remoteWebRepositoryKey()
	h.app.settings.HostingBindings = map[string]hostingBinding{hostingBindingKey(key): {Disabled: true}}
	before := len(session.calls)
	h.app.pendingToasts = nil
	h.app.reloadChangeRequestsAfterAccessChange()
	// The notice is a notification with a way to the configuration modal, not
	// red text in the page.
	if len(h.app.pendingToasts) != 1 {
		t.Fatalf("toasts = %+v, want one error notification", h.app.pendingToasts)
	}
	toast := h.app.pendingToasts[0]
	if toast.kind != "error" || toast.title != "Git hosting is not applied" || toast.action != tr("Set up configuration") || toast.onAction == nil {
		t.Fatalf("notification = %+v, want an error with a Set up configuration action", toast)
	}
	toast.onAction()
	if !h.app.hostingAccess.open {
		t.Fatal("the notification's action did not open the Git hosting modal")
	}
	h.app.closeHostingAccess()
	h.tester.Frame()

	if len(h.app.changeRequests.items) != 0 {
		t.Fatal("the old pull request list stayed after hosting was switched off")
	}
	if len(session.calls) != before {
		t.Fatalf("a pull request read ran with hosting switched off: %v", session.calls[before:])
	}
	// The message is drawn once, by the notification; the page itself adds no
	// red copy of it.
	copies := 0
	for _, text := range h.texts() {
		if text == tr(hostingNotAppliedMessage) {
			copies++
		}
	}
	if copies > 1 {
		t.Fatalf("the error is drawn %d times, want the notification only", copies)
	}
	if !h.tester.HasText(tr("Select a Git hosting configuration for this repository to see its pull requests.")) {
		t.Fatalf("the page does not guide the user to a configuration: %q", h.texts())
	}
	if _, ok := h.tester.Find(tr("Set up configuration")); !ok {
		t.Fatalf("the page has no way to set up a configuration: %q", h.texts())
	}

	// Opening the branch’s request stops at the same gate.
	h.app.pendingToasts = nil
	h.app.confirmOpenPullRequest()
	if len(h.app.pendingToasts) != 1 || h.app.pendingToasts[0].title != "Git hosting is not applied" {
		t.Fatalf("a pull request action did not explain itself: %+v", h.app.pendingToasts)
	}
	if h.app.prSetupBusy || h.app.confirm != nil {
		t.Fatal("the pull request action ran with hosting switched off")
	}
	if len(session.calls) != before {
		t.Fatalf("a pull request command ran with hosting switched off: %v", session.calls[before:])
	}

	// Applying a configuration again reads the list again.
	h.app.settings.HostingBindings = nil
	h.app.reloadChangeRequestsAfterAccessChange()
	h.waitFor(t, "the list after hosting is applied again", func() bool { return len(h.app.changeRequests.items) == 1 })
}

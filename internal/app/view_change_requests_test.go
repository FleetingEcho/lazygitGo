package app

import (
	"context"
	"errors"
	"strings"
	"testing"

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
		t.Fatalf("PR/MR sidebar count = %d, want none", got)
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
		err:         errors.New("glab: host is not configured"),
	}
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the pull request failure", func() bool {
		return h.app.changeRequests.loaded && h.app.changeRequests.err != ""
	})
	h.tester.Frame()

	const guidance = "Check your Git hosting settings, then click Refresh to try again."
	if !h.tester.HasText("Git action failed") || !h.tester.HasText("glab: host is not configured") {
		t.Fatalf("failure did not produce an error notification: %q", h.texts())
	}
	if !h.tester.HasText(guidance) || h.tester.HasText("Retry") {
		t.Fatalf("error pane should contain only configuration guidance: %q", h.texts())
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

	// The create, open and checks actions stop at the same gate.
	h.app.pendingToasts = nil
	h.app.openPullRequestChecks()
	if len(h.app.pendingToasts) != 1 || h.app.pendingToasts[0].title != "Git hosting is not applied" {
		t.Fatalf("a pull request action did not explain itself: %+v", h.app.pendingToasts)
	}
	if h.app.prSetupBusy || h.app.prChecksOpen {
		t.Fatal("pull request checks ran with hosting switched off")
	}
	if len(session.calls) != before {
		t.Fatalf("a pull request command ran with hosting switched off: %v", session.calls[before:])
	}

	// Applying a configuration again reads the list again.
	h.app.settings.HostingBindings = nil
	h.app.reloadChangeRequestsAfterAccessChange()
	h.waitFor(t, "the list after hosting is applied again", func() bool { return len(h.app.changeRequests.items) == 1 })
}

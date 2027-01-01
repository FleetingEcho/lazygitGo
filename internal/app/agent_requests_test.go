package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// agentHosted is an agent's window on a clone whose server has a request.
func agentHosted(t *testing.T, author string) (*agentWindow, *hostedWork) {
	t.Helper()
	hosted := prepareHostedWork(t, func(w *hostedWork) {
		w.git("checkout", "-q", "-b", "feature/words")
		w.commit("readme.txt", "one\n2\n3\nfour\nfive\n", "Count in digits")
		w.git("push", "-q", "-u", "origin", "HEAD")
		pull := w.host.openPull("octo/app", "feature/words", "main", "Count in digits", "Digits are shorter.")
		pull["user"] = map[string]any{"login": author}
		w.host.talk = []map[string]any{{"id": 11, "body": "Why digits?", "user": map[string]any{"login": "bob"}, "created_at": "2026-12-24T11:00:00Z", "updated_at": "2026-12-24T11:00:00Z"}}
	})
	w := newAgentWindowAt(t, cleanRepoPath(hosted.dir))
	hosted.signIn(w.s.activeApp())
	return w, hosted
}

func TestAgentReadsARequest(t *testing.T) {
	w, hosted := agentHosted(t, "ann")
	for _, arguments := range []string{`{}`, `{"request":"1"}`, `{"request":"feature/words"}`} {
		result := w.want(w.follow(w.ask(w.bridge, "get_change_request", arguments)), agentDone, "")
		threads, _ := result["threads"].([]any)
		if result["description"] != "Digits are shorter." || result["head"] != hosted.git("rev-parse", "HEAD") || len(threads) != 1 {
			t.Fatalf("%s: %v", arguments, result)
		}
		if said := threads[0].(map[string]any); said["author"] != "bob" || said["text"] != "Why digits?" {
			t.Errorf("thread: %v", said)
		}
	}
	w.want(w.follow(w.ask(w.bridge, "get_change_request", `{"request":"main"}`)), agentFailed, "target_not_found")
	w.want(w.follow(w.ask(w.bridge, "get_change_request", `{"request":"https://example.com/x"}`)), agentFailed, "invalid_params")
	w.want(w.follow(w.ask(w.bridge, "show_hosting_list", `{"kind":"issues","reviewer":"ann"}`)), agentFailed, "invalid_params")
	w.want(w.follow(w.ask(w.bridge, "show_hosting_list", `{"kind":"change_requests"}`)), agentDone, "")
	if result := w.want(w.follow(w.ask(w.bridge, "show_change_request", `{"file":"readme.txt"}`)), agentDone, ""); result["tab"] != "changes" {
		t.Errorf("shown: %v", result)
	}
}

// An issue that the list names is read and shown, and opens from its address in
// the app, also before the list was read.
func TestAgentReadsAndShowsAnIssue(t *testing.T) {
	w, _ := agentHosted(t, "ann")
	a := w.s.activeApp()
	address := "http://" + strings.TrimPrefix(a.hostIssuesURL(), "http://") + "/42"
	opened := ""
	a.openExternalURL = func(url string) { opened = url }
	a.openIssueHere(42, address)
	w.until("the issue", func() bool { return opened != "" || a.issues.created != nil || a.issues.detail != nil })
	if opened != "" {
		t.Errorf("it left the app for %s", opened)
	}
	found := w.want(w.follow(w.ask(w.bridge, "search_issues", `{}`)), agentDone, "")
	if items, _ := found["items"].([]any); len(items) != 1 {
		t.Fatalf("found %v", found)
	}
	result := w.want(w.follow(w.ask(w.bridge, "get_issue", `{"issue":"42"}`)), agentDone, "")
	if comments, _ := result["comments"].([]any); result["description"] != "From three on." || len(comments) != 1 {
		t.Errorf("read %v", result)
	}
	if result = w.want(w.follow(w.ask(w.bridge, "show_issue", `{"issue":"42"}`)), agentDone, ""); result["page"] != "issue" || a.workspaceTab != sectionIssues {
		t.Errorf("shown %v on page %d", result, a.workspaceTab)
	}
}

func TestAgentPreparesAReview(t *testing.T) {
	w, hosted := agentHosted(t, "ann")
	cr := &w.s.activeApp().changeRequests
	posts := func() []map[string]any { return hosted.host.changes("POST", "octo/app/pulls/1/reviews") }
	w.want(w.follow(w.ask(w.bridge, "prepare_review", `{"comments":[{"file":"readme.txt","line":99,"text":"x"}]}`)), agentFailed, "invalid_params")
	w.want(w.ask(w.bridge, "prepare_review", `{}`), agentFailed, "invalid_params")
	arguments := `{"request":"1","body":"Please use words","comments":[{"file":"readme.txt","line":2,"end_line":3,"text":"Two and three?"},{"file":"readme.txt","line":2,"side":"old","text":"This was fine"}]}`
	answer := w.ask(w.bridge, "prepare_review", arguments)
	for answer.Status == agentRunning {
		answer = w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`"}`)
	}
	w.want(answer, agentAsking, "")
	if !cr.reviewing || len(cr.review.notes) != 2 || cr.review.body != "Please use words" || len(posts()) != 0 {
		t.Fatalf("open %v, review %+v, sent %v", cr.reviewing, cr.review, posts())
	}
	// Closing the dialog is no answer yet.
	cr.reviewing = false
	w.want(w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`","wait_seconds":1}`), agentAsking, "")
	w.s.activeApp().openReview(forge.VerdictComment)
	w.press("Send review")
	w.until("the review is sent", func() bool { return !cr.mutationBusy && (len(posts()) == 1 || cr.mutationErr != "") })
	if cr.mutationErr != "" {
		t.Fatal(cr.mutationErr)
	}
	if result := w.want(w.follow(answer), agentDone, ""); result["outcome"] != "sent" || result["number"] != 1.0 {
		t.Errorf("result: %v", result)
	}
	// Gitea takes a comment on one line only.
	if first := cr.review; len(first.notes) != 0 {
		t.Errorf("kept: %+v", first)
	}
	if sent := posts(); len(sent) != 1 || !strings.Contains(fmt.Sprint(sent[0]["comments"]), "Lines 2–3: Two and three?") || len(sent[0]["comments"].([]any)) != 2 || sent[0]["event"] != "COMMENT" {
		t.Errorf("sent: %v", sent)
	}

	answer = w.untilAsked(w.ask(w.bridge, "prepare_review", `{"request":"1","body":"More"}`))
	w.want(answer, agentAsking, "")
	cr.review, cr.reviewing = requestReview{}, false // as Discard review does
	if result := w.want(w.follow(answer), agentDone, ""); result["outcome"] != "dismissed" {
		t.Errorf("discarded: %v", result)
	}
}

// untilAsked waits until a call is at the user.
func (w *agentWindow) untilAsked(answer agentAnswer) agentAnswer {
	w.t.Helper()
	for answer.Status == agentRunning || answer.Status == agentOpened {
		answer = w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`"}`)
	}
	return answer
}

// checkedSession is a repository whose request 42 has checks.
type checkedSession struct {
	repository.Session
	mu    sync.Mutex
	head  string
	state []string // of lint and unit tests, "" for one that still runs
	log   string
}

func (s *checkedSession) ResolveCommit(ctx context.Context, ref string) (string, error) {
	return resolveRef(ctx, s.Session, ref)
}

func (*checkedSession) PullRequestTool(context.Context) (string, error) { return "gh", nil }

func (s *checkedSession) set(head string, state ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.head, s.state = head, state
}

func (s *checkedSession) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	const item = `{"number":42,"title":"Ship it","state":"OPEN","url":"https://github.com/octo/project/pull/42","author":{"login":"octo"},"headRefName":"feature","baseRefName":"main"}`
	all := strings.Join(args, " ")
	switch {
	case strings.HasPrefix(all, "pr view"):
		return item, nil
	case strings.HasPrefix(all, "pr list"):
		return "[" + item + "]", nil
	case strings.Contains(all, "/jobs/70/logs"):
		return s.log, nil
	case strings.Contains(all, "/logs"):
		return "", errors.New("gh: Not Found (HTTP 404)")
	case strings.Contains(all, "/status?"):
		return `{"statuses":[]}`, nil
	case strings.Contains(all, "check-runs"):
		var runs []string
		for i, state := range s.state {
			run := `{"name":"` + []string{"unit tests", "lint"}[i] + `","status":"completed","conclusion":"` + state + `",`
			if state == "" {
				run = strings.NewReplacer("completed", "in_progress", `"conclusion":"",`, "").Replace(run)
			}
			runs = append(runs, run+`"html_url":"https://github.com/octo/project/actions/runs/7/job/7`+[]string{"0", "1"}[i]+`","app":{"name":"GitHub Actions","slug":"github-actions"}}`)
		}
		return `{"check_runs":[` + strings.Join(runs, ",") + `]}`, nil
	case len(args) > 1 && args[1] == "repos/{owner}/{repo}/pulls/42":
		return `{"body":"Details","mergeable_state":"clean","head":{"sha":"` + s.head + `"}}`, nil
	}
	return `[]`, nil
}

func newCheckedWindow(t *testing.T) (*agentWindow, *checkedSession) {
	t.Helper()
	w := newAgentWindow(t)
	a := w.s.activeApp()
	session := &checkedSession{Session: a.session}
	a.session = session
	return w, session
}

func TestAgentReadsACheckLog(t *testing.T) {
	w, session := newCheckedWindow(t)
	session.set("abcdef0", "failure", "success")
	session.log = strings.Repeat("2026-12-24T03:29:27.3037890Z step output\n", 200) + "2026-12-24T03:29:28.3Z ##[error]Tests failed\n" + strings.Repeat("2026-12-24T03:29:29.3Z cleaning up\n", 60)
	result := w.want(w.follow(w.ask(w.bridge, "get_check_log", `{}`)), agentDone, "")
	text, _ := result["log"].(string)
	if result["name"] != "unit tests" || result["total_lines"] != 261.0 || !strings.Contains(text, "201| Error: Tests failed\n") || strings.Count(text, "\n") > 20 {
		t.Errorf("log: %v", result)
	}
	result = w.want(w.follow(w.ask(w.bridge, "get_check_log", `{"check":"unit","from_line":250,"lines":3}`)), agentDone, "")
	if text, _ = result["log"].(string); !strings.HasPrefix(text, "250| cleaning up\n") || strings.Count(text, "\n") != 3 {
		t.Errorf("from a line: %q", text)
	}
	w.want(w.follow(w.ask(w.bridge, "get_check_log", `{"check":"lint"}`)), agentFailed, "unsupported")
	w.want(w.follow(w.ask(w.bridge, "get_check_log", `{"check":"nothing"}`)), agentFailed, "target_not_found")
	session.set("abcdef0", "success")
	w.want(w.follow(w.ask(w.bridge, "get_check_log", `{}`)), agentFailed, "target_not_found")
}

func TestLogExcerptKeepsTheErrors(t *testing.T) {
	log := forge.CheckLogText{Text: strings.TrimSuffix(strings.Repeat("line\n", 1000), "\n"), Errors: []int{0, 500, 999}}
	text, shown := logExcerpt(log, 0, 10)
	for _, want := range []string{"1| ", "\n501| ", "\n1000| "} {
		if !strings.Contains("\n"+text, want) {
			t.Errorf("%q is not in %q", want, text)
		}
	}
	if shown != 10 {
		t.Errorf("%d lines are shown", shown)
	}
	log.Errors = nil
	if text, _ = logExcerpt(log, 0, 2); text != "999| line\n1000| line\n" {
		t.Errorf("without errors: %q", text)
	}
}

func TestAgentWaitsForChecks(t *testing.T) {
	pause := agentChecksPause
	agentChecksPause = 20 * time.Millisecond
	t.Cleanup(func() { agentChecksPause = pause })
	w, session := newCheckedWindow(t)
	session.set("aaaaaaaaaa", "success", "success")
	// The commit that was just pushed is not there yet, and the old checks passed.
	answer := w.ask(w.bridge, "wait_for_checks", `{"request":"42","commit":"bbbbbbbb"}`)
	if answer.Status != agentRunning {
		t.Fatalf("the checks of another commit count: %+v", answer)
	}
	session.set("bbbbbbbbbb", "", "failure")
	list := w.want(w.ask(w.bridge, "list_tasks", ""), agentDone, "")["tasks"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["task_id"] != answer.Task || list[0].(map[string]any)["tool"] != "wait_for_checks" {
		t.Errorf("tasks: %v", list)
	}
	answer = w.ask(w.bridge, "get_task", `{"task_id":"`+answer.Task+`","wait_seconds":1}`)
	if checks := w.want(answer, agentRunning, "")["checks"].(map[string]any); checks["state"] != "pending" || !slices.Equal(checks["pending"].([]any), []any{"unit tests"}) {
		t.Errorf("on the way: %v", checks)
	}
	session.set("bbbbbbbbbb", "success", "failure")
	checks := w.want(w.follow(answer), agentDone, "")["checks"].(map[string]any)
	if checks["state"] != "failed" || checks["passed"] != 1.0 {
		t.Errorf("at the end: %v", checks)
	}
	w.want(w.ask(w.bridge, "wait_for_checks", `{"commit":"HEAD"}`), agentFailed, "invalid_params")
}

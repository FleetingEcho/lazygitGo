package forge

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func fullIssueQuery() IssueQuery {
	return IssueQuery{State: FilterClosed, Text: "crash", Author: "@mira", Assignee: "sam", Label: "help wanted", Milestone: "v1.52",
		UpdatedAfter: "2026-12-01", UpdatedBefore: "2026-12-20", OrderBy: SortCreated, Sort: SortAscending}
}

// issueAddress is the query of the one address a list was read from.
func issueAddress(t *testing.T, tool string, query IssueQuery) (path string, values url.Values) {
	t.Helper()
	path, raw, _ := strings.Cut(issueListPath(tool, query, 2, 30), "?")
	values, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	return path, values
}

func TestIssueFiltersInEachServersWords(t *testing.T) {
	query := fullIssueQuery()
	from, to := query.updatedRange()
	begin, end := from.Format("2006-01-02T15:04:05Z07:00"), to.Format("2006-01-02T15:04:05Z07:00")
	for tool, want := range map[string]map[string]string{
		"gh": {"q": `repo:{owner}/{repo} is:issue state:closed author:mira assignee:sam label:"help wanted" milestone:v1.52 updated:` + begin + ".." + end + " crash",
			"sort": "created", "order": "asc", "page": "2", "per_page": "30"},
		"glab": {"search": "crash", "author_username": "mira", "assignee_username": "sam", "labels": "help wanted", "milestone": "v1.52",
			"updated_after": begin, "updated_before": end, "order_by": "created_at", "sort": "asc", "state": "closed", "page": "2", "per_page": "30"},
		giteaTool: {"q": "crash", "created_by": "mira", "assigned_by": "sam", "labels": "help wanted", "milestones": "v1.52",
			"since": begin, "before": end, "state": "closed", "type": "issues", "page": "2", "limit": "30"},
	} {
		_, got := issueAddress(t, tool, query)
		for key, value := range want {
			if got.Get(key) != value {
				t.Errorf("%s: %s = %q, want %q", tool, key, got.Get(key), value)
			}
		}
	}
}

func TestAnIssueOrderAloneNeedsNoSearch(t *testing.T) {
	query := IssueQuery{State: FilterOpen, OrderBy: SortComments}
	if path, values := issueAddress(t, "gh", query); path != "repos/{owner}/{repo}/issues" || values.Get("sort") != "comments" || values.Get("direction") != "desc" {
		t.Errorf("listed from %s %v", path, values)
	}
	r := &issueRunner{tool: "gh"}
	_, _ = NewIssueClient(r).ListIssuePage(context.Background(), query, "", 20)
	if !strings.Contains(r.calls[0], "orderBy:{field:COMMENTS,direction:DESC}") {
		t.Errorf("asked %s", r.calls[0])
	}
	// An order the server does not have is left out.
	if _, values := issueAddress(t, "glab", query); values.Get("order_by") != "updated_at" {
		t.Errorf("GitLab was asked for %v", values)
	}
}

func TestFilteredIssuesArePagedThroughGitHubsSearch(t *testing.T) {
	r := &issueRunner{tool: "gh", answers: map[string]string{
		"graphql": `{"data":{"list":{"pageInfo":{"hasNextPage":true,"endCursor":"abc"},"nodes":[{"number":3}]}}}`,
	}}
	client, query := NewIssueClient(r), IssueQuery{State: FilterOpen, Author: "dependabot[bot]", Label: "a,b"}
	page, err := client.ListIssuePage(context.Background(), query, "", 20)
	if err != nil || len(page.Items) != 1 || page.Next != "abc" {
		t.Fatalf("%+v, %v", page, err)
	}
	if _, err := client.ListIssuePage(context.Background(), query, page.Next, 20); err != nil {
		t.Fatal(err)
	}
	for i, call := range r.calls {
		if !strings.Contains(call, `sort:updated-desc is:issue state:open author:app/dependabot label:"a,b"`) {
			t.Errorf("page %d asked %s", i+1, call)
		}
	}
	if !strings.Contains(r.calls[1], "after=abc") {
		t.Errorf("the second page asked %s", r.calls[1])
	}
}

func TestIssueCountsTakeTheFilters(t *testing.T) {
	for tool, test := range map[string]struct{ prefix, answer, want string }{
		"gh":   {"search/issues", `{"total_count":4}`, "label%3Abug"},
		"glab": {"projects/:fullpath/issues_statistics", `{"statistics":{"counts":{"opened":4,"closed":4}}}`, "labels=bug"},
	} {
		r := &issueRunner{tool: tool, answers: map[string]string{test.prefix: test.answer}}
		counts, err := NewIssueClient(r).CountIssues(context.Background(), IssueQuery{State: FilterClosed, Label: "bug"})
		if err != nil || counts.Open != 4 || counts.Closed != 4 {
			t.Errorf("%s: %+v, %v", tool, counts, err)
		}
		all := strings.Join(r.calls, "\n")
		if !strings.Contains(all, test.want) || tool == "gh" && !(strings.Contains(all, "state%3Aopen") && strings.Contains(all, "state%3Aclosed")) {
			t.Errorf("%s asked %s", tool, all)
		}
	}
}

type unknownUserRunner struct{ issueRunner }

func (r *unknownUserRunner) RunHostingCommand(context.Context, string, []string) (string, error) {
	return "", errUnknownUser
}

var errUnknownUser = Notice("user does not exist [name: nobody]")

// Gitea refuses a name it does not know, which only means that nothing matches.
func TestGiteaIssuesOfAnUnknownPersonAreNone(t *testing.T) {
	client := NewIssueClient(&unknownUserRunner{issueRunner{tool: giteaTool}})
	page, err := client.ListIssuePage(context.Background(), IssueQuery{Author: "nobody"}, "", 20)
	if err != nil || len(page.Items) != 0 || page.Next != "" {
		t.Errorf("%+v, %v", page, err)
	}
	if _, err := client.ListIssuePage(context.Background(), IssueQuery{}, "", 20); err == nil {
		t.Error("the same answer without a name was taken for an empty list")
	}
}

package forge

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

// IssueQuery narrows a list of issues. Empty fields do not narrow. Dates are as
// in Query.
type IssueQuery struct {
	// State is FilterOpen, FilterClosed or FilterAll.
	State StateFilter
	// Text is searched for in titles and descriptions.
	Text                        string
	Author, Assignee            string
	Label                       string
	Milestone                   string // by its title
	UpdatedAfter, UpdatedBefore string
	// OrderBy is one of IssueSorts, the last update when empty.
	OrderBy SortField
	Sort    SortDirection
}

// IssueSorts are the orders a provider can list its issues in. The issue lists
// of Gitea and Forgejo have one order alone.
func IssueSorts(provider Provider) []SortField {
	switch provider {
	case GitHub:
		return []SortField{SortCreated, SortUpdated, SortComments}
	case GitLab:
		return []SortField{SortCreated, SortUpdated, SortMilestoneDue, SortPopularity, SortLabelPriority, SortPriority, SortTitle}
	}
	return nil
}

func (q IssueQuery) updatedRange() (from, to time.Time) {
	return Query{UpdatedAfter: q.UpdatedAfter, UpdatedBefore: q.UpdatedBefore}.updatedRange()
}

// sorted is the field and direction to list by, for a provider.
func (q IssueQuery) sorted(provider Provider) (SortField, SortDirection) {
	field, direction := SortUpdated, SortDescending
	for _, offered := range IssueSorts(provider) {
		if q.OrderBy == offered {
			field = offered
		}
	}
	if q.Sort == SortAscending {
		direction = SortAscending
	}
	return field, direction
}

// narrowed says that the query asks for more than a state and an order.
func (q IssueQuery) narrowed() bool {
	q.State, q.OrderBy, q.Sort = "", "", ""
	q.Text = strings.TrimSpace(q.Text)
	return q != IssueQuery{}
}

func username(name string) string { return strings.TrimPrefix(strings.TrimSpace(name), "@") }

// githubIssueSearch are the qualifiers GitHub's search finds the issues with.
func (q IssueQuery) githubIssueSearch() string {
	parts := []string{"is:issue"}
	switch q.State {
	case FilterAll:
	case FilterClosed:
		parts = append(parts, "state:closed")
	default:
		parts = append(parts, "state:open")
	}
	add := func(qualifier, value string) {
		if value = githubValue(value); value != "" {
			parts = append(parts, qualifier+":"+value)
		}
	}
	// The search has its own name for an app, which issues show as name[bot].
	person := func(name string) string {
		if app, bot := strings.CutSuffix(username(name), "[bot]"); bot {
			return "app/" + app
		}
		return username(name)
	}
	add("author", person(q.Author))
	add("assignee", person(q.Assignee))
	add("label", q.Label)
	add("milestone", q.Milestone)
	if updated := githubUpdated(q.updatedRange()); updated != "" {
		parts = append(parts, updated)
	}
	if text := strings.TrimSpace(q.Text); text != "" {
		parts = append(parts, text)
	}
	return strings.Join(parts, " ")
}

// githubOrder is the order as GitHub's addresses and search name it.
func (q IssueQuery) githubOrder() (field, direction string) {
	by, way := q.sorted(GitHub)
	return strings.TrimSuffix(string(by), "_at"), string(way)
}

// gitlabValues are the filters both GitLab's list and its statistics take.
func (q IssueQuery) gitlabValues() url.Values {
	values := url.Values{}
	setValue(values, "search", q.Text)
	setValue(values, "author_username", username(q.Author))
	setValue(values, "assignee_username", username(q.Assignee))
	setValue(values, "labels", q.Label)
	setValue(values, "milestone", q.Milestone)
	q.setDates(values, "updated_after", "updated_before")
	return values
}

func (q IssueQuery) giteaValues() url.Values {
	values := url.Values{}
	setValue(values, "q", q.Text)
	setValue(values, "created_by", username(q.Author))
	setValue(values, "assigned_by", username(q.Assignee))
	setValue(values, "labels", q.Label)
	setValue(values, "milestones", q.Milestone)
	q.setDates(values, "since", "before")
	return values
}

func (q IssueQuery) setDates(values url.Values, after, before string) {
	from, to := q.updatedRange()
	if !from.IsZero() {
		values.Set(after, from.Format(time.RFC3339))
	}
	if !to.IsZero() {
		values.Set(before, to.Format(time.RFC3339))
	}
}

func setValue(values url.Values, key, value string) {
	if value = strings.TrimSpace(value); value != "" {
		values.Set(key, value)
	}
}

// issueListPath is the address of one page of a list.
func issueListPath(tool string, query IssueQuery, page, size int) string {
	state := "open"
	switch query.State {
	case FilterClosed:
		state = "closed"
	case FilterAll:
		state = "all"
	}
	var values url.Values
	switch tool {
	case "gh":
		field, direction := query.githubOrder()
		if query.narrowed() {
			// Only the search endpoint looks into the text, and knows every filter.
			return "search/issues?q=repo:{owner}/{repo}+" + url.QueryEscape(query.githubIssueSearch()) +
				"&sort=" + field + "&order=" + direction + "&per_page=" + strconv.Itoa(size) + "&page=" + strconv.Itoa(page)
		}
		values = url.Values{"state": {state}, "sort": {field}, "direction": {direction}, "per_page": {strconv.Itoa(size)}}
	case "glab":
		values = query.gitlabValues()
		if state == "open" {
			state = "opened"
		}
		if state != "all" {
			values.Set("state", state)
		}
		field, direction := query.sorted(GitLab)
		values.Set("order_by", string(field))
		values.Set("sort", string(direction))
		values.Set("with_labels_details", "true")
		values.Set("per_page", strconv.Itoa(size))
	default:
		values = query.giteaValues()
		values.Set("type", "issues")
		values.Set("state", state)
		values.Set("limit", strconv.Itoa(size))
	}
	values.Set("page", strconv.Itoa(page))
	return issueBase(tool) + "?" + values.Encode()
}

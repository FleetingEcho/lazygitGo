package app

import (
	"net/url"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

var (
	requestOpenIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><circle cx="8" cy="8" r="6"/><circle cx="8" cy="8" r="2" fill="currentColor"/></svg>`))
	requestClosedIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><circle cx="8" cy="8" r="6"/><path d="m5.8 5.8 4.4 4.4M10.2 5.8l-4.4 4.4"/></svg>`))
	requestDraftIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><path d="M3 11.5 3.5 9l6-6 2.5 2.5-6 6z"/></svg>`))
	issueIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><circle cx="8" cy="8" r="6"/><path d="M8 4.5v4"/><circle cx="8" cy="11.5" r=".75" fill="currentColor" stroke="none"/></svg>`))
)

// pill is a rounded, tinted badge: the color names the meaning (green open,
// blue merged, red closed), with an optional glyph in front of the text.
func pill(text string, color s.Color, icon *ui.SVG) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_pills.go
}

func requestStateIcon(state forge.State) *ui.SVG {
	switch state {
	case forge.StateMerged:
		return mergeIcon
	case forge.StateClosed:
		return requestClosedIcon
	}
	return requestOpenIcon
}

// requestStatePill is the Open / Merged / Closed badge with its glyph.
func (a *app) requestStatePill(item forge.ChangeRequest) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_pills.go
}

// labelColor gives a label the same theme color every time it is drawn.
func labelColor(theme *ui.Theme, name string) s.Color {
	if scope, value, scoped := strings.Cut(name, "::"); scoped && scope != "" && value != "" {
		return theme.Accent
	}
	return theme.Success
}

// labelPill draws a label as GitLab does: "scope::value" is a solid scope
// beside a tinted value, any other label a single tinted pill.
func labelPill(name string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_pills.go
}

// decisionLabel is the wording shown for a review or merge status.
func decisionLabel(status string) string {
	if status == "Not approved" {
		return "Not approved yet"
	}
	return status
}

// requestWebBase is the repository page a request URL sits under:
// https://host/group/project/-/merge_requests/7 or https://host/owner/repo/pull/7.
func requestWebBase(requestURL string) (base string, gitlab bool) {
	if _, ok := bitbucketRequestBase(requestURL); ok {
		return "", false
	}
	for _, marker := range []string{"/-/merge_requests/", "/pull/"} {
		if i := strings.Index(requestURL, marker); i > 0 {
			return requestURL[:i], marker != "/pull/"
		}
	}
	return "", false
}

// bitbucketRequestBase is the repository page of a Bitbucket pull request:
// https://bitbucket.org/workspace/repo/pull-requests/7 or, on Data Center,
// https://host/projects/KEY/repos/repo/pull-requests/7.
func bitbucketRequestBase(requestURL string) (string, bool) {
	i := strings.Index(requestURL, "/pull-requests/")
	if i <= 0 {
		return "", false
	}
	return requestURL[:i], true
}

// giteaRequestBase is the repository page of a Gitea or Forgejo pull request:
// https://host/owner/repo/pulls/7.
func giteaRequestBase(requestURL string) (string, bool) {
	i := strings.LastIndex(requestURL, "/pulls/")
	if i <= 0 {
		return "", false
	}
	return requestURL[:i], true
}

// bitbucketServerWebBase tells a Data Center repository page from a Cloud one.
func bitbucketServerWebBase(base string) bool {
	return strings.Contains(base, "/projects/") && strings.Contains(base, "/repos/") ||
		strings.Contains(base, "/users/") && strings.Contains(base, "/repos/")
}

func escapePathKeepingSlashes(value string) string {
	parts := strings.Split(value, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// requestBranchURL is the page of a branch on the hosting site. The source
// branch of a fork's request lives in the fork, not in the repository the
// request is in: its address comes from the provider, and is left empty when
// the provider did not say, rather than pointing at the wrong repository.
func requestBranchURL(item forge.ChangeRequest, branch string, source bool) string {
	if item.Provider == forge.Gitea {
		base, _ := giteaRequestBase(item.URL)
		if source && item.CrossRepo {
			base = item.SourceRepoURL
		}
		if base == "" || branch == "" {
			return ""
		}
		return base + "/src/branch/" + escapePathKeepingSlashes(branch)
	}
	if base, ok := bitbucketRequestBase(item.URL); ok {
		if source && item.CrossRepo {
			base = item.SourceRepoURL
		}
		if base == "" || branch == "" {
			return ""
		}
		if bitbucketServerWebBase(base) {
			return base + "/browse?at=" + url.QueryEscape("refs/heads/"+branch)
		}
		return base + "/branch/" + escapePathKeepingSlashes(branch)
	}
	base, gitlab := requestWebBase(item.URL)
	if source && item.CrossRepo {
		base = item.SourceRepoURL
	}
	if base == "" || branch == "" {
		return ""
	}
	if gitlab {
		return base + "/-/tree/" + escapePathKeepingSlashes(branch)
	}
	return base + "/tree/" + escapePathKeepingSlashes(branch)
}

func requestCommitURL(item forge.ChangeRequest, sha string) string {
	if item.Provider == forge.Gitea {
		base, _ := giteaRequestBase(item.URL)
		if base == "" || sha == "" {
			return ""
		}
		return base + "/commit/" + url.PathEscape(sha)
	}
	if base, ok := bitbucketRequestBase(item.URL); ok {
		if sha == "" {
			return ""
		}
		return base + "/commits/" + url.PathEscape(sha)
	}
	base, gitlab := requestWebBase(item.URL)
	if base == "" || sha == "" {
		return ""
	}
	if gitlab {
		return base + "/-/commit/" + url.PathEscape(sha)
	}
	return base + "/commit/" + url.PathEscape(sha)
}

// requestSectionURL is the request's own commits or changes page.
func requestSectionURL(item forge.ChangeRequest, section string) string {
	if item.URL == "" {
		return ""
	}
	if _, ok := bitbucketRequestBase(item.URL); ok {
		if section == "commits" {
			return item.URL + "/commits"
		}
		return item.URL + "/diff"
	}
	_, gitlab := requestWebBase(item.URL)
	switch {
	case section == "commits" && gitlab:
		return item.URL + "/commits"
	case section == "commits":
		return item.URL + "/commits"
	case gitlab:
		return item.URL + "/diffs"
	}
	return item.URL + "/files"
}

// branchChip is a branch name in a tinted, monospace chip. Clicking opens the
// branch on the hosting site; the button beside it copies the name.
func (a *app) branchChip(item forge.ChangeRequest, name string, source bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_pills.go
}

func decisionColor(text string) s.Color {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_pills.go
	return *new(s.Color)
}

// relativeTime says how long ago t was, as "2 days ago".
func relativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	age := time.Since(t)
	unit := func(n int, one, many string) string {
		if n == 1 {
			return trf("%d "+one+" ago", n)
		}
		return trf("%d "+many+" ago", n)
	}
	switch {
	case age < time.Minute:
		return tr("just now")
	case age < time.Hour:
		return unit(int(age.Minutes()), "minute", "minutes")
	case age < 24*time.Hour:
		return unit(int(age.Hours()), "hour", "hours")
	case age < 30*24*time.Hour:
		return unit(int(age.Hours()/24), "day", "days")
	case age < 365*24*time.Hour:
		return unit(int(age.Hours()/24/30), "month", "months")
	}
	return unit(int(age.Hours()/24/365), "year", "years")
}

// monoChip is a branch name in a small tinted, monospace chip.
func (a *app) monoChip(name string, color s.Color) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_pills.go
	return *new(ui.Element)
}

// branchBadge is a branch (or worktree) name as a rounded, tinted badge with the
// branch glyph, in the theme's accent (success for a worktree).
func (a *app) branchBadge(name string, worktree bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_pills.go
}

// noGitBadge marks a recent folder that is not a Git repository, in the muted
// look of the branch badge it stands in for.
func (a *app) noGitBadge() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_pills.go
}

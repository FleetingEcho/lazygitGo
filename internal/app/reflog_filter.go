package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// reflogOperations are the kinds of movement a reflog entry records, in the
// order the filter offers them. Git names an entry by its operation ahead of the
// colon ("checkout: moving from a to b", "commit (amend): fix"), which is what
// reflogOperation reads.
var reflogOperations = []string{
	"Commit", "Amend", "Merge", "Checkout", "Reset", "Rebase",
	"Pull", "Cherry-pick", "Revert", "Branch", "Clone", "Other",
}

// reflogOperation names the operation a reflog subject records.
func reflogOperation(subject string) string {
	s := strings.ToLower(strings.TrimSpace(subject))
	switch {
	case strings.HasPrefix(s, "commit (amend)"):
		return "Amend"
	case strings.HasPrefix(s, "commit (merge)"), strings.HasPrefix(s, "merge"):
		return "Merge"
	case strings.HasPrefix(s, "commit"):
		return "Commit"
	case strings.HasPrefix(s, "checkout"):
		return "Checkout"
	case strings.HasPrefix(s, "reset"):
		return "Reset"
	case strings.HasPrefix(s, "rebase"):
		return "Rebase"
	case strings.HasPrefix(s, "pull"):
		return "Pull"
	case strings.HasPrefix(s, "cherry-pick"):
		return "Cherry-pick"
	case strings.HasPrefix(s, "revert"):
		return "Revert"
	case strings.HasPrefix(s, "branch"):
		return "Branch"
	case strings.HasPrefix(s, "clone"):
		return "Clone"
	}
	return "Other"
}

// reflogFilter narrows the reflog list beyond its quick search: by operation,
// by words in the entry or the ref it names, by author, by hash and by time. A
// field left empty leaves that side open, and the fields all have to hold.
type reflogFilter struct {
	Kinds  map[string]bool
	Text   string
	Author string
	Hash   string
	Since  time.Time
	Until  time.Time
}

func (f reflogFilter) normalized() reflogFilter {
	kinds := map[string]bool{}
	for kind, on := range f.Kinds {
		if on {
			kinds[kind] = true
		}
	}
	return reflogFilter{
		Kinds:  kinds,
		Text:   strings.TrimSpace(f.Text),
		Author: strings.TrimSpace(f.Author),
		Hash:   strings.TrimSpace(f.Hash),
		Since:  commitFilterMinute(f.Since),
		Until:  commitFilterMinute(f.Until),
	}
}

func (f reflogFilter) cloneWithKinds() reflogFilter {
	kinds := map[string]bool{}
	for kind, on := range f.Kinds {
		kinds[kind] = on
	}
	f.Kinds = kinds
	return f
}

func (f reflogFilter) active() bool {
	for _, on := range f.Kinds {
		if on {
			return true
		}
	}
	return f.Text != "" || f.Author != "" || f.Hash != "" || !f.Since.IsZero() || !f.Until.IsZero()
}

// matches reports whether one reflog entry passes every field. A time window
// takes its end to the whole minute, like the commit filter's.
func (f reflogFilter) matches(entry repository.Commit) bool {
	anyKind := false
	for _, on := range f.Kinds {
		anyKind = anyKind || on
	}
	if anyKind && !f.Kinds[reflogOperation(entry.Subject)] {
		return false
	}
	if f.Text != "" && !strings.Contains(strings.ToLower(entry.Subject), strings.ToLower(f.Text)) {
		return false
	}
	if f.Author != "" {
		needle := strings.ToLower(f.Author)
		if !strings.Contains(strings.ToLower(entry.AuthorName), needle) &&
			!strings.Contains(strings.ToLower(entry.AuthorEmail), needle) {
			return false
		}
	}
	if f.Hash != "" && !strings.Contains(strings.ToLower(entry.Hash), strings.ToLower(f.Hash)) {
		return false
	}
	if !f.Since.IsZero() || !f.Until.IsZero() {
		at := time.Unix(entry.UnixTimestamp, 0)
		if !f.Since.IsZero() && at.Before(f.Since) {
			return false
		}
		if !f.Until.IsZero() && at.After(f.Until.Add(time.Minute-time.Second)) {
			return false
		}
	}
	return true
}

// summary says what the filter narrows to, for the chip beside the list's title.
func (f reflogFilter) summary() string {
	var parts []string
	var kinds []string
	for _, kind := range reflogOperations {
		if f.Kinds[kind] {
			kinds = append(kinds, tr(kind))
		}
	}
	if len(kinds) > 0 {
		parts = append(parts, strings.Join(kinds, ", "))
	}
	if f.Text != "" {
		parts = append(parts, fmt.Sprintf("%q", f.Text))
	}
	if f.Author != "" {
		parts = append(parts, f.Author)
	}
	if f.Hash != "" {
		parts = append(parts, f.Hash)
	}
	if window := commitFilterTimeSummary(repository.CommitFilter{Since: f.Since, Until: f.Until}); window != "" {
		parts = append(parts, window)
	}
	summary := strings.Join(parts, " · ")
	if runes := []rune(summary); len(runes) > 40 {
		return string(runes[:39]) + "…"
	}
	return summary
}

// reflogFilterCache remembers the rows one filter left, so an idle frame does
// not test every entry again.
type reflogFilterCache struct {
	set      bool
	snapshot uint64
	seq      uint64
	length   int
	query    string
	rows     []int
}

// filterReflogRows narrows rows (the quick search's) by the applied filter.
func (a *app) filterReflogRows(rows []int, query string) []int {
	if !a.reflogFilterApplied.active() {
		return rows
	}
	cache := &a.reflogFilterRows
	q := strings.ToLower(strings.TrimSpace(query))
	if cache.set && cache.snapshot == a.snapshotSeq && cache.seq == a.reflogFilterSeq &&
		cache.length == len(a.snapshot.Reflog) && cache.query == q {
		return cache.rows
	}
	kept := make([]int, 0, len(rows))
	for _, source := range rows {
		if source >= 0 && source < len(a.snapshot.Reflog) && a.reflogFilterApplied.matches(a.snapshot.Reflog[source]) {
			kept = append(kept, source)
		}
	}
	*cache = reflogFilterCache{set: true, snapshot: a.snapshotSeq, seq: a.reflogFilterSeq,
		length: len(a.snapshot.Reflog), query: q, rows: kept}
	return kept
}

func (a *app) openReflogFilter() {
	a.reflogFilterDraft = a.reflogFilterApplied.cloneWithKinds()
	a.reflogFilterOpen = true
	a.loadCommitAuthors()
}

func (a *app) closeReflogFilter() { a.reflogFilterOpen = false }

func (a *app) applyReflogFilter() {
	a.reflogFilterApplied = a.reflogFilterDraft.normalized()
	a.reflogFilterDraft = a.reflogFilterApplied.cloneWithKinds()
	a.reflogFilterSeq++
	a.reflogFilterOpen = false
	a.selectReflogRow(0)
	a.reflogList.ScrollTo(0, style.Start)
}

func (a *app) clearReflogFilter() {
	a.reflogFilterApplied = reflogFilter{}
	a.reflogFilterDraft = reflogFilter{}
	a.reflogFilterSeq++
	a.reflogFilterOpen = false
	a.selectReflogRow(0)
	a.reflogList.ScrollTo(0, style.Start)
}

// reflogFilterModal is the reflog's filter dialog, over the page it filters.
func (a *app) reflogFilterModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/reflog_filter.go
}

// reflogFilterBody lays the fields out in sections of one label over one
// control, on a grid: operations four to a row, author and hash side by side.
func (a *app) reflogFilterBody(draft *reflogFilter, counts map[string]int) {
	// uiport: stub. Original: git show 6290ff7:internal/app/reflog_filter.go
}

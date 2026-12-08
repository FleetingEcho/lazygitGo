package app

import (
	"slices"
	"strings"
)

// recentRequestSearches bounds the searches kept per repository; pinned ones
// are kept besides these until the user removes them.
const recentRequestSearches = 50

// savedRequestSearch is a search of the pull request page that can be run
// again: the text of the box and the Filter dialog's values.
type savedRequestSearch struct {
	Search  string                    `json:"search,omitempty"`
	Filters changeRequestFilterValues `json:"filters"`
	Pinned  bool                      `json:"pinned,omitempty"`
}

func (s savedRequestSearch) empty() bool { return s.Search == "" && s.Filters.active() == 0 }

func (s savedRequestSearch) same(other savedRequestSearch) bool {
	return s.Search == other.Search && s.Filters == other.Filters
}

func (s savedRequestSearch) label() string {
	var parts []string
	if s.Search != "" {
		parts = append(parts, s.Search)
	}
	f := s.Filters
	for _, field := range [][2]string{
		{"Author", f.Author}, {"Assignee", f.Assignee}, {"Reviewer", f.Reviewer}, {"Source branch", f.Source},
		{"Target branch", f.Target}, {"Label", f.Label}, {"Updated after", f.After}, {"Updated before", f.Before},
	} {
		if value := strings.TrimSpace(field[1]); value != "" {
			parts = append(parts, tr(field[0])+": "+value)
		}
	}
	switch f.Draft {
	case 1:
		parts = append(parts, tr("Only drafts"))
	case 2:
		parts = append(parts, tr("Exclude drafts"))
	}
	return middleEllipsis(strings.Join(parts, " · "), 60)
}

func (a *app) requestSearches() []savedRequestSearch {
	return a.settings.RequestSearches[hostingBindingKey(a.remoteWebRepositoryKey())]
}

func (a *app) setRequestSearches(searches []savedRequestSearch) {
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	if key == "" {
		return
	}
	if len(searches) == 0 {
		delete(a.settings.RequestSearches, key)
	} else {
		if a.settings.RequestSearches == nil {
			a.settings.RequestSearches = map[string][]savedRequestSearch{}
		}
		a.settings.RequestSearches[key] = searches
	}
	a.saveSettings()
}

// currentRequestSearch is the search the page is showing.
func (a *app) currentRequestSearch() savedRequestSearch {
	return savedRequestSearch{Search: a.changeRequests.searchApplied, Filters: a.changeRequests.filters}
}

// searchChangeRequests runs the search the user just asked for and keeps it in
// the history.
func (a *app) searchChangeRequests() {
	a.recordRequestSearch(savedRequestSearch{Search: strings.TrimSpace(a.changeRequests.search), Filters: a.changeRequests.filters})
	a.chooseChangeRequestFilter()
}

// recordRequestSearch puts a search at the head of the history. A pinned one
// stays where it is, so its badge does not move.
func (a *app) recordRequestSearch(search savedRequestSearch) {
	if search.empty() {
		return
	}
	old := a.requestSearches()
	if slices.ContainsFunc(old, func(s savedRequestSearch) bool { return s.Pinned && s.same(search) }) {
		return
	}
	searches := []savedRequestSearch{search}
	recent := 1
	for _, entry := range old {
		if entry.same(search) {
			continue
		}
		if !entry.Pinned {
			if recent == recentRequestSearches {
				continue
			}
			recent++
		}
		searches = append(searches, entry)
	}
	a.setRequestSearches(searches)
}

func (a *app) applyRequestSearch(search savedRequestSearch) {
	a.changeRequests.search, a.changeRequests.filters = search.Search, search.Filters
	a.changeRequests.filterDraft = search.Filters
	a.searchChangeRequests()
}

func (a *app) pinRequestSearch(search savedRequestSearch, pinned bool) {
	if search.empty() {
		return
	}
	searches := slices.Clone(a.requestSearches())
	index := slices.IndexFunc(searches, search.same)
	if index < 0 {
		searches = append([]savedRequestSearch{search}, searches...)
		index = 0
	}
	searches[index].Pinned = pinned
	a.setRequestSearches(searches)
}

func (a *app) removeRequestSearch(search savedRequestSearch) {
	a.setRequestSearches(slices.DeleteFunc(slices.Clone(a.requestSearches()), search.same))
}

func (a *app) clearRequestSearchHistory() {
	a.setRequestSearches(slices.DeleteFunc(slices.Clone(a.requestSearches()), func(s savedRequestSearch) bool { return !s.Pinned }))
}

func (a *app) openRequestSearches()  { a.changeRequests.historyOpen = true }
func (a *app) closeRequestSearches() { a.changeRequests.historyOpen = false }

// requestSearchModal lists the recent searches, pinned first. Choosing one
// fills the search box and runs it.
func (a *app) requestSearchModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/change_request_history.go
}

// requestSearchBadges shows the pinned searches, each run with one click.
func (a *app) requestSearchBadges() {
	// uiport: stub. Original: git show 6290ff7:internal/app/change_request_history.go
}

package app

import (
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

type changeRequestSortChoice struct {
	label string
	field forge.SortField
}

func changeRequestSortChoices(provider forge.Provider) []changeRequestSortChoice {
	choices := []changeRequestSortChoice{
		{"Created date", forge.SortCreated},
		{"Updated date", forge.SortUpdated},
	}
	if provider == forge.GitLab {
		choices = append(choices,
			changeRequestSortChoice{"Merged date", forge.SortMerged},
			changeRequestSortChoice{"Milestone due date", forge.SortMilestoneDue},
			changeRequestSortChoice{"Popularity", forge.SortPopularity},
			changeRequestSortChoice{"Label priority", forge.SortLabelPriority},
			changeRequestSortChoice{"Priority", forge.SortPriority},
			changeRequestSortChoice{"Title", forge.SortTitle},
		)
	}
	return choices
}

func (a *app) openChangeRequestFilters() {
	a.changeRequests.filterDraft = a.changeRequests.filters
	a.changeRequests.filterErr = ""
	a.changeRequests.afterAt = parseFilterDate(a.changeRequests.filters.After)
	a.changeRequests.beforeAt = parseFilterDate(a.changeRequests.filters.Before)
	a.changeRequests.filterOpen = true
	a.loadChangeRequestFacets()
}

// loadChangeRequestFacets fetches the people and labels once per repository, in
// the background, so the dialog opens at once and its fields fill in as they come.
func (a *app) loadChangeRequestFacets() {
	state := &a.changeRequests
	if state.facetsLoaded || state.facetsLoading || a.session == nil || a.hostingNotApplied() {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	a.applyHostingHints(a.session)
	state.facetsLoading = true
	state.facetsToken++
	token, generation := state.facetsToken, a.generation
	client := forge.NewCLIClient(runner)
	ctx := a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		facets, err := client.Facets(ctx)
		a.update(func() {
			if token != a.changeRequests.facetsToken || generation != a.generation {
				return
			}
			a.changeRequests.facetsLoading = false
			a.changeRequests.facetsLoaded = err == nil
			a.changeRequests.facets = facets
		})
	}()
}

// changeRequestSuggestions merges what the provider listed with what is
// already known: people and branches seen in the loaded requests, and this
// repository's own branches.
func (a *app) changeRequestSuggestions() (people, branches, labels []string) {
	add := func(list *[]string, value string) {
		if value = strings.TrimSpace(value); value != "" && !slices.Contains(*list, value) {
			*list = append(*list, value)
		}
	}
	for _, name := range a.changeRequests.facets.People {
		add(&people, name)
	}
	for _, name := range a.changeRequests.facets.Labels {
		add(&labels, name)
	}
	for _, item := range a.changeRequests.items {
		add(&people, item.Author)
		add(&branches, item.SourceBranch)
		add(&branches, item.TargetBranch)
		for _, label := range item.Labels {
			add(&labels, label)
		}
	}
	for _, branch := range a.snapshot.Branches {
		if !branch.DetachedHead {
			add(&branches, branch.Name)
		}
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			add(&branches, strings.TrimPrefix(branch.Name, remote.Name+"/"))
		}
	}
	slices.Sort(people)
	slices.Sort(branches)
	slices.Sort(labels)
	return people, branches, labels
}

func (a *app) closeChangeRequestFilters() { a.changeRequests.filterOpen = false }

func parseFilterDate(value string) time.Time {
	at, err := time.ParseInLocation("2006-01-02", value, time.Local)
	if err != nil {
		return time.Time{}
	}
	return at
}

func formatFilterDate(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.Format("2006-01-02")
}

// filterDateField is an unset field that reads "Any date" until clicked, then a
// date picker with a button that unsets it again.
func filterDateField(label string, value *time.Time, extra func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_change_request_filters.go
}

func (a *app) applyChangeRequestFilters() {
	v := a.changeRequests.filterDraft
	v.After = formatFilterDate(a.changeRequests.afterAt)
	v.Before = formatFilterDate(a.changeRequests.beforeAt)
	if !forge.ValidDate(v.After) || !forge.ValidDate(v.Before) {
		a.changeRequests.filterErr = tr("Dates use the form YYYY-MM-DD.")
		return
	}
	if v.After != "" && v.Before != "" && v.After > v.Before {
		a.changeRequests.filterErr = tr("The start date is after the end date.")
		return
	}
	a.changeRequests.filters = v
	a.changeRequests.filterOpen = false
	a.chooseChangeRequestFilter()
}

func (a *app) clearChangeRequestFilters() {
	a.changeRequests.filters = changeRequestFilterValues{}
	a.changeRequests.filterDraft = changeRequestFilterValues{}
	a.changeRequests.search = ""
	a.changeRequests.filterOpen = false
	a.chooseChangeRequestFilter()
}

// recentDate is today minus days, for the quick date buttons.
func recentDate(days int) string {
	return time.Now().AddDate(0, 0, -days).Format("2006-01-02")
}

func (a *app) changeRequestFilterModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_change_request_filters.go
}

// pickerField is a text field with a drop-down list: a click or Down shows
// every option, typing narrows them, and any text can still be entered.
func (a *app) pickerField(label string, value *string, options []string, placeholder string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_change_request_filters.go
}

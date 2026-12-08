package app

import (
	"slices"
	"strings"
)

func (a *app) languageServerCatalog() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_language_server_catalog.go
}

func (a *app) toggleLanguageServerProfile(profile languageServerProfile, enabled bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_language_server_catalog.go
}

func (a *app) customLanguageServerEditor() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_language_server_catalog.go
}

func (a *app) languageServerCatalogProfileEnabled(profile languageServerProfile) bool {
	if profile.ID == goLanguageServerID {
		return a.lsp.goEnabled
	}
	draft := a.lsp.drafts[profile.ID]
	return draft != nil && draft.Enabled
}

func (a *app) sortLanguageServerCatalogProfiles(profiles []languageServerProfile) {
	slices.SortStableFunc(profiles, func(left, right languageServerProfile) int {
		leftEnabled := a.languageServerCatalogProfileEnabled(left)
		rightEnabled := a.languageServerCatalogProfileEnabled(right)
		if leftEnabled != rightEnabled {
			if leftEnabled {
				return -1
			}
			return 1
		}
		if order := strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)); order != 0 {
			return order
		}
		return strings.Compare(left.ID, right.ID)
	})
}

func languageServerCatalogMatches(profile languageServerProfile, query string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	values := []string{profile.ID, profile.Name, profile.Program, profile.Description}
	for extension, language := range profile.Extensions {
		values = append(values, extension, language)
	}
	for filename, language := range profile.Filenames {
		values = append(values, filename, language)
	}
	return slices.ContainsFunc(values, func(value string) bool { return strings.Contains(strings.ToLower(value), query) })
}

func (a *app) languageServerCatalogRow(profile languageServerProfile) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_language_server_catalog.go
}

func (a *app) languageServerCatalogConfiguration(profile languageServerProfile) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_language_server_catalog.go
}

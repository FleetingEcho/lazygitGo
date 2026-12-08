package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/legacy/ui"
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
func (a *app) requestSearchModal(c *ui.Context) {
	if !a.changeRequests.historyOpen {
		return
	}
	theme := c.Theme()
	searches := slices.Clone(a.requestSearches())
	slices.SortStableFunc(searches, func(x, y savedRequestSearch) int {
		switch {
		case x.Pinned == y.Pinned:
			return 0
		case x.Pinned:
			return -1
		}
		return 1
	})
	current := a.currentRequestSearch()
	ui.Overlay(c, func() {
		back := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Justify(ui.Center).AlignItems(ui.Center).
			Background(ui.RGBA(0, 0, 0, 0.35)).Modal()
		modalEnter(c, back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column(c).Width(520).MaxWidthPercent(94).MaxHeightPercent(80).
				Padding(22).Gap(10).Background(theme.Background).
				Border(1, theme.Border).Radius(theme.Radius + 8).
				Role(ui.RoleDialog).Label(tr("Recent searches"))
			panel.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Icon(c, historyIcon).FontSize(18).TextColor(theme.Accent)
					ui.Text(c, tr("Recent searches")).FontSize(18).Bold().Grow(1)
					iconButton(c, "Close", "Escape", closeIcon, false, a.closeRequestSearches)
				})
				if len(searches) == 0 {
					ui.Text(c, tr("No recent searches")).TextColor(theme.TextMuted).Padding(12, 0)
					return
				}
				ui.Scroll(c).Shrink(1).MinHeight(0).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						for _, search := range searches {
							label := search.label()
							c.Key("recent-search:" + search.Search + "\x00" + label)
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
								entry := navButtonBase(c).Grow(1).MinWidth(0).Padding(8, 10).Radius(theme.Radius).
									Label(label).Checked(search.same(current))
								if entry.Hovered() {
									entry.Background(theme.SurfaceHover)
								} else if search.same(current) {
									entry.Background(theme.Surface)
								}
								entry.Children(func() {
									text := label
									if search.Pinned {
										text = "★ " + label
									}
									ui.Text(c, text).SingleLine().Grow(1)
								})
								if entry.Clicked() {
									a.closeRequestSearches()
									a.applyRequestSearch(search)
								}
								pin := "Pin"
								if search.Pinned {
									pin = "Unpin"
								}
								iconButton(c, pin, pin, pinIcon, false, func() { a.pinRequestSearch(search, !search.Pinned) })
								c.Key("remove")
								iconButton(c, "Remove search", "Remove search", closeIcon, false, func() {
									a.removeRequestSearch(search)
								})
							})
						}
					})
				})
				ui.Row(c).Justify(ui.End).Children(func() {
					recent := slices.ContainsFunc(searches, func(s savedRequestSearch) bool { return !s.Pinned })
					if dialogSecondaryButton(c, tr("Clear search history")).Disabled(!recent).Clicked() {
						a.clearRequestSearchHistory()
					}
				})
			})
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeRequestSearches()
			}
		})
	})
}

// requestSearchBadges shows the pinned searches, each run with one click.
func (a *app) requestSearchBadges(c *ui.Context) {
	var pinned []savedRequestSearch
	for _, search := range a.requestSearches() {
		if search.Pinned {
			pinned = append(pinned, search)
		}
	}
	if len(pinned) == 0 {
		return
	}
	theme := c.Theme()
	current := a.currentRequestSearch()
	c.Key("request-search-badges")
	ui.Row(c).Gap(5).Wrap().Children(func() {
		for _, search := range pinned {
			label := search.label()
			c.Key("request-search-badge:" + label)
			badge := navButton(c, label).Padding(2, 8).Radius(10).FontSize(theme.FontSize - 1).Tooltip(label).
				Checked(search.same(current))
			if search.same(current) {
				badge.Border(1, theme.Accent).TextColor(theme.Accent)
			}
			badge.PopoverMenu(func(m *ui.Menu) {
				if m.Item(tr("Unpin")).Chosen() {
					a.pinRequestSearch(search, false)
				}
				if m.Item(tr("Remove")).Chosen() {
					a.removeRequestSearch(search)
				}
			})
			if badge.Clicked() {
				a.applyRequestSearch(search)
			}
		}
	})
}

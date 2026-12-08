package app

import (
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if value.IsZero() {
		field := navButtonBase().Style(s.Grow(1), s.Padding(7, 10), s.Gap(8), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Radius(theme.Radius))
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		clicked := field.Label(trf("Set %s", label)).Tooltip(tr("Choose a date")).Clicked()
		field.Children(func() {
			ui.Icon(historyIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(tr("Any date")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
		})
		if clicked {
			*value = parseFilterDate(time.Now().Format("2006-01-02"))
		}
	} else {
		recordedInput(ui.DateInput(value)).Style(s.Grow(1)).Label(label)
		iconButton(trf("Clear %s", label), "Leave this date unset", closeIcon, false, func() {
			*value = time.Time{}
		})
	}
	if extra != nil {
		extra()
	}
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
	c := ui.Current()
	if !a.changeRequests.filterOpen {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(600), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(10), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+8)).
				Role(ui.RoleDialog).Label(tr("Filter pull requests"))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(filterIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Text(tr("Filter pull requests")).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
					iconButton("Close", "Escape", closeIcon, false, a.closeChangeRequestFilters)
				})
				draft := &a.changeRequests.filterDraft
				ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						people, branches, labels := a.changeRequestSuggestions()
						field := func(label, hint string, value *string, placeholder string, options []string) {
							hostingSettingRow(label, hint, func() {
								a.pickerField(label, value, options, placeholder)
							})
						}
						ui.Row().Style(s.Height(20), s.Align(s.Center)).Children(func() {
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if a.changeRequests.facetsLoading {
								ui.Text(tr("Loading people and labels…")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
							}
						})
						field("Author", "Username of who opened it", &draft.Author, tr("Type or pick a username"), people)
						// Bitbucket pull requests have neither assignees nor labels.
						bitbucket := a.changeRequests.provider == forge.Bitbucket
						if !bitbucket {
							field("Assignee", "Username it is assigned to", &draft.Assignee, tr("Type or pick a username"), people)
						}
						field("Reviewer", "Username asked to review", &draft.Reviewer, tr("Type or pick a username"), people)
						field("Source branch", "The branch with the changes", &draft.Source, tr("Type or pick a branch"), branches)
						field("Target branch", "The branch it merges into", &draft.Target, tr("Type or pick a branch"), branches)
						if !bitbucket {
							field("Label", "One label name", &draft.Label, tr("Type or pick a label"), labels)
						}
						hostingSettingRow("Updated after", "Only requests updated on or after this date. Leave unset for no limit.", func() {
							filterDateField(tr("Updated after"), &a.changeRequests.afterAt, func() {
								for _, days := range []int{7, 30, 90} {
									days := days
									// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
									c.Key("recent:" + strconv.Itoa(days))
									// TODO(mygo 1.0): this handler changes a.changeRequests.afterAt, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
									navButton(strconv.Itoa(days) + "d").Tooltip(trf("Last %d days", days)).OnClick(func() {
										a.changeRequests.afterAt = parseFilterDate(recentDate(days))
									})
								}
							})
						})
						hostingSettingRow("Updated before", "Only requests updated on or before this date. Leave unset for no limit.", func() {
							filterDateField(tr("Updated before"), &a.changeRequests.beforeAt, nil)
						})
						hostingSettingRow("Drafts", "Include or leave out drafts", func() {
							names := []string{tr("Any"), tr("Only drafts"), tr("Exclude drafts")}
							chosen := names[draft.Draft]
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
							recordedInput(ui.Select(&chosen, names)).Label(tr("Draft filter")).Style(s.Grow(1))
							for index, name := range names {
								if name == chosen {
									draft.Draft = index
								}
							}
						})
						hostingSettingRow("Sort by", "Order returned by the hosting provider", func() {
							choices := changeRequestSortChoices(a.changeRequests.provider)
							field := draft.OrderBy
							if field == "" {
								field = forge.SortUpdated
							}
							fieldNames := make([]string, len(choices))
							chosenField := ""
							for i, choice := range choices {
								fieldNames[i] = tr(choice.label)
								if choice.field == field {
									chosenField = tr(choice.label)
								}
							}
							if chosenField == "" {
								chosenField = tr("Updated date")
							}
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosenField in a *ui.Signal and pass it
							recordedInput(ui.Select(&chosenField, fieldNames)).Label(tr("Sort field")).Style(s.Grow(1))
							for _, choice := range choices {
								if tr(choice.label) == chosenField {
									draft.OrderBy = choice.field
								}
							}
							directions := []string{tr("Descending"), tr("Ascending")}
							chosenDirection := directions[0]
							if draft.Sort == forge.SortAscending {
								chosenDirection = directions[1]
							}
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosenDirection in a *ui.Signal and pass it
							recordedInput(ui.Select(&chosenDirection, directions)).Label(tr("Sort direction")).Style(s.Width(150))
							if chosenDirection == directions[1] {
								draft.Sort = forge.SortAscending
							} else {
								draft.Sort = forge.SortDescending
							}
						})
					})
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.changeRequests.filterErr != "" {
					ui.Text(a.changeRequests.filterErr).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
				}
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Clear all")).OnClick(func() {
						a.clearChangeRequestFilters()
					})
					dialogSecondaryButton(tr("Cancel")).OnClick(func() {
						a.closeChangeRequestFilters()
					})
					navPrimaryButton(tr("Apply")).OnClick(func() {
						a.applyChangeRequestFilters()
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeChangeRequestFilters()
			}
		})
	})
}

// pickerField is a text field with a drop-down list: a click or Down shows
// every option, typing narrows them, and any text can still be entered.
func (a *app) pickerField(label string, value *string, options []string, placeholder string) {
	c := ui.Current()
	theme := c.Theme()
	box := ui.ComboboxBase(value)
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
	box.Input.Label(tr(label)).Placeholder(placeholder).Grow(1).Padding(7, 10).
		Border(1, s.Palette.Border).Radius(theme.Radius).Background(s.Palette.Surface)
	typed := strings.ToLower(strings.TrimSpace(*value))
	var shown []string
	for _, option := range options {
		if typed == "" || strings.Contains(strings.ToLower(option), typed) {
			shown = append(shown, option)
		}
	}
	if len(shown) > 80 {
		shown = shown[:80]
	}
	box.Popup(func(panel ui.Element) {
		// TODO(mygo 1.0): .MaxHeight is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		panel.Padding(4).Background(s.Palette.Background).Border(1, s.Palette.Border).Radius(theme.Radius).MaxHeight(260)
		if len(shown) == 0 {
			ui.Text(tr("No suggestions")).Style(s.TextColor(s.Palette.TextMuted), s.Padding(6, 10))
			return
		}
		ui.ScrollView().Children(func() {
			ui.Column().Children(func() {
				for _, option := range shown {
					// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					item := box.Item(option).Padding(6, 10).Radius(theme.Radius - 2)
					if item.Highlighted() {
						item.Background(s.Palette.Accent).TextColor(s.Palette.AccentText)
					}
					item.Children(func() { ui.Text(option).Style(s.SingleLine(true)) })
				}
			})
		})
	})
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if chosen, ok := box.Chosen(); ok {
		*value = chosen
	}
}

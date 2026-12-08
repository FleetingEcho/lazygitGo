package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	c := ui.Current()
	if !a.reflogFilterOpen {
		return
	}
	theme := c.Theme()
	draft := &a.reflogFilterDraft
	if draft.Kinds == nil {
		draft.Kinds = map[string]bool{}
	}
	counts := map[string]int{}
	for _, entry := range a.snapshot.Reflog {
		counts[reflogOperation(entry.Subject)]++
	}
	ui.Overlay(func() {
		back := ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(style.Width(580), style.MaxWidth(style.Percent(92)), style.MaxHeight(style.Percent(94)), style.Padding(22), style.Gap(16), style.Background(style.Palette.
				Background), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border), style.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Filter reflog")).
				Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(style.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(34), style.Height(34), style.Radius(9), style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.
							Accent.Alpha(0.14))).Children(func() {
							ui.Icon(filterIcon).Style(style.FontSize(18), style.TextColor(style.Palette.Accent))
						})
						ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
							ui.Text(tr("Filter reflog")).Style(style.FontSize(19), style.FontWeight(style.Bold))
							ui.Text(tr("Narrow the reference movements by operation, text, author, hash and time.")).
								Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
						})
						iconButton("Close filter", "Escape", closeIcon, false, a.closeReflogFilter)
					})
					ui.Divider()
					ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
						a.reflogFilterBody(draft, counts)
					})
					ui.Divider()
					ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Spacer().Style(style.Grow(1))
						dialogSecondaryButton(tr("Clear")).OnClick(func() {
							a.clearReflogFilter()
						})
						navPrimaryButton(tr("Apply filter")).OnClick(func() {
							a.applyReflogFilter()
						})
					})
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeReflogFilter()
			}
		})
	})
}

// reflogFilterBody lays the fields out in sections of one label over one
// control, on a grid: operations four to a row, author and hash side by side.
func (a *app) reflogFilterBody(draft *reflogFilter, counts map[string]int) {
	c := ui.Current()
	theme := c.Theme()
	label := func(icon *ui.SVG, text string) {
		ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			}
			ui.Text(tr(text)).Style(style.FontWeight(style.Bold), style.FontSize(theme.FontSize-1))
		})
	}
	const columns = 4
	ui.Column().Style(style.Width(style.Fill), style.Gap(18), style.Padding(0, 6, 0, 0)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				label(nil, "Operation")
				ui.Spacer().Style(style.Grow(1))
				navButtonBase().Style(style.Padding(2, 6)).Label(tr("Any operation")).OnClick(func() {
					draft.Kinds = map[string]bool{}
				}).Children(func() {
					ui.Text(tr("Any operation")).Style(style.TextColor(style.Palette.Accent), style.FontSize(theme.FontSize-1))
				})
			})
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for start := 0; start < len(reflogOperations); start += columns {
				ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					for _, kind := range reflogOperations[start:min(start+columns, len(reflogOperations))] {
						on := draft.Kinds[kind]
						ui.Row().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
							recordedInput(ui.Checkbox(&on, fmt.Sprintf("%s (%d)", tr(kind), counts[kind]))).
								Disabled(counts[kind] == 0 && !on)
						})
						if on != draft.Kinds[kind] {
							draft.Kinds[kind] = on
						}
					}
				})
			}
		})
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			label(nil, "Message or branch")
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep draft.Text in a *ui.Signal and pass it
			field := recordedField(ui.SearchField(&draft.Text)).
				Placeholder(tr("Words in the entry, such as a branch name")).
				Label(tr("Words in the entry, such as a branch name"))
			field.OnSubmit(func() {
				a.applyReflogFilter()
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8)).Children(func() {
				label(personIcon, "Author")
				// TODO(mygo 1.0): ui.ComboboxBase takes a signal in 1.0, not a pointer: keep draft.Author in a *ui.Signal and pass it
				combo := ui.ComboboxBase(&draft.Author)
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
				combo.Input.FillWidth().Padding(7, 10).
					Background(style.Palette.Surface).Border(1, style.Palette.Border).Radius(theme.Radius).
					Label(tr("Filter by author")).Placeholder(tr("Any author"))
				combo.Popup(func(panel ui.Element) {
					// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					panel.Padding(4).Background(style.Palette.Surface).Border(1, style.Palette.Border).Radius(theme.Radius)
					choices := a.filterAuthorChoices(draft.Author, combo.Filtering())
					filterPopupList(theme, func() {
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if len(choices) == 0 {
							ui.Row().Style(style.Padding(7, 10)).Children(func() {
								ui.Text(tr("No authors match")).Style(style.TextColor(style.Palette.TextMuted))
							})
							return
						}
						// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						for _, author := range choices {
							// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
							item := combo.Item(author).Padding(7, 10)
							if item.Highlighted() {
								item.Background(style.Palette.SurfaceHover)
							}
							item.Children(func() { ui.Text(author).Style(style.SingleLine(true)).Tooltip(author) })
						}
					})
				})
				// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
				if author, ok := combo.Chosen(); ok {
					draft.Author = author
				}
			})
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8)).Children(func() {
				label(nil, "Commit hash")
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep draft.Hash in a *ui.Signal and pass it
				recordedField(ui.TextInput(&draft.Hash)).Label(tr("Commit hash")).Placeholder(tr("Any part of a hash")).Style(style.Width(style.Fill))
			})
		})
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				label(historyIcon, "Time range")
				ui.Spacer().Style(style.Grow(1))
				for _, preset := range []struct {
					label string
					days  int
				}{{"Today", 0}, {"7 days", 7}, {"30 days", 30}} {
					// TODO(mygo 1.0): this handler changes draft.Since, draft.Until, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					navButton(tr(preset.label)).Style(style.Padding(3, 9)).OnClick(func() {
						now := time.Now()
						start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
						draft.Since = start.AddDate(0, 0, -preset.days)
						draft.Until = time.Time{}
					})
				}
			})
			commitFilterTimeBound(tr("From"), &draft.Since)
			commitFilterTimeBound(tr("To"), &draft.Until)
		})
	})
}

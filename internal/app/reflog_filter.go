package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"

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
	a.reflogList.ScrollTo(0, ui.Start)
}

func (a *app) clearReflogFilter() {
	a.reflogFilterApplied = reflogFilter{}
	a.reflogFilterDraft = reflogFilter{}
	a.reflogFilterSeq++
	a.reflogFilterOpen = false
	a.selectReflogRow(0)
	a.reflogList.ScrollTo(0, ui.Start)
}

// reflogFilterModal is the reflog's filter dialog, over the page it filters.
func (a *app) reflogFilterModal(c *ui.Context) {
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
	ui.Overlay(c, func() {
		back := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Justify(ui.Center).AlignItems(ui.Center).
			Background(ui.RGBA(0, 0, 0, 0.35)).Modal()
		modalEnter(c, back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column(c).Width(580).MaxWidthPercent(92).MaxHeightPercent(94).
				Padding(22).Gap(16).Background(theme.Background).
				Border(1, theme.Border).Radius(theme.Radius + 4).
				Role(ui.RoleDialog).Label(tr("Filter reflog")).
				Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Box(c).Size(34, 34).Radius(9).Center().
							Background(theme.Accent.Alpha(0.14)).Children(func() {
							ui.Icon(c, filterIcon).FontSize(18).TextColor(theme.Accent)
						})
						ui.Column(c).Gap(2).Grow(1).Children(func() {
							ui.Text(c, tr("Filter reflog")).FontSize(19).Bold()
							ui.Text(c, tr("Narrow the reference movements by operation, text, author, hash and time.")).
								TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
						})
						iconButton(c, "Close filter", "Escape", closeIcon, false, a.closeReflogFilter)
					})
					ui.Divider(c)
					ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
						a.reflogFilterBody(c, draft, counts)
					})
					ui.Divider(c)
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Spacer(c).Grow(1)
						if dialogSecondaryButton(c, tr("Clear")).Clicked() {
							a.clearReflogFilter()
						}
						if navPrimaryButton(c, tr("Apply filter")).Clicked() {
							a.applyReflogFilter()
						}
					})
				})
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeReflogFilter()
			}
		})
	})
}

// reflogFilterBody lays the fields out in sections of one label over one
// control, on a grid: operations four to a row, author and hash side by side.
func (a *app) reflogFilterBody(c *ui.Context, draft *reflogFilter, counts map[string]int) {
	theme := c.Theme()
	label := func(icon *ui.SVG, text string) {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).FontSize(13).TextColor(theme.TextMuted)
			}
			ui.Text(c, tr(text)).Bold().FontSize(theme.FontSize - 1)
		})
	}
	const columns = 4
	ui.Column(c).FillWidth().Gap(18).Padding(0, 6, 0, 0).Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				label(nil, "Operation")
				ui.Spacer(c).Grow(1)
				navButtonBase(c).Padding(2, 6).Label(tr("Any operation")).OnClick(func() {
					draft.Kinds = map[string]bool{}
				}).Children(func() {
					ui.Text(c, tr("Any operation")).TextColor(theme.Accent).FontSize(theme.FontSize - 1)
				})
			})
			for start := 0; start < len(reflogOperations); start += columns {
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					for _, kind := range reflogOperations[start:min(start+columns, len(reflogOperations))] {
						on := draft.Kinds[kind]
						ui.Row(c).Grow(1).MinWidth(0).Children(func() {
							recordedInput(ui.Checkbox(c, &on, fmt.Sprintf("%s (%d)", tr(kind), counts[kind]))).
								Disabled(counts[kind] == 0 && !on)
						})
						if on != draft.Kinds[kind] {
							draft.Kinds[kind] = on
						}
					}
				})
			}
		})
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			label(nil, "Message or branch")
			field := recordedField(ui.SearchField(c, &draft.Text)).
				Placeholder(tr("Words in the entry, such as a branch name")).
				Label(tr("Words in the entry, such as a branch name"))
			if field.Submitted() {
				a.applyReflogFilter()
			}
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(8).Children(func() {
				label(personIcon, "Author")
				combo := ui.ComboboxBase(c, &draft.Author)
				combo.Input.FillWidth().Padding(7, 10).
					Background(theme.Surface).Border(1, theme.Border).Radius(theme.Radius).
					Label(tr("Filter by author")).Placeholder(tr("Any author"))
				combo.Popup(func(panel ui.Element) {
					panel.Padding(4).Background(theme.Surface).Border(1, theme.Border).Radius(theme.Radius)
					choices := a.filterAuthorChoices(draft.Author, combo.Filtering())
					filterPopupList(c, theme, func() {
						if len(choices) == 0 {
							ui.Row(c).Padding(7, 10).Children(func() {
								ui.Text(c, tr("No authors match")).TextColor(theme.TextMuted)
							})
							return
						}
						for _, author := range choices {
							item := combo.Item(author).Padding(7, 10)
							if item.Highlighted() {
								item.Background(theme.SurfaceHover)
							}
							item.Children(func() { ui.Text(c, author).SingleLine().Tooltip(author) })
						}
					})
				})
				if author, ok := combo.Chosen(); ok {
					draft.Author = author
				}
			})
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(8).Children(func() {
				label(nil, "Commit hash")
				recordedField(ui.TextInput(c, &draft.Hash)).Label(tr("Commit hash")).Placeholder(tr("Any part of a hash")).FillWidth()
			})
		})
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				label(historyIcon, "Time range")
				ui.Spacer(c).Grow(1)
				for _, preset := range []struct {
					label string
					days  int
				}{{"Today", 0}, {"7 days", 7}, {"30 days", 30}} {
					if navButton(c, tr(preset.label)).Padding(3, 9).Clicked() {
						now := time.Now()
						start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
						draft.Since = start.AddDate(0, 0, -preset.days)
						draft.Until = time.Time{}
					}
				}
			})
			commitFilterTimeBound(c, tr("From"), &draft.Since)
			commitFilterTimeBound(c, tr("To"), &draft.Until)
		})
	})
}

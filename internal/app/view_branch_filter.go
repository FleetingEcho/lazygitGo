package app

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Branches filter narrows the list the way the commit filter narrows
// commits: by name, scope (local or remote), remote, author, the last commit's
// message and date, upstream and state. Author, message and date are those of
// each branch's tip, read for all branches in one command when the filter needs
// them.

// branchListFilter is what the filter narrows the list to; the zero value
// shows every branch.
type branchListFilter struct {
	Name     string
	Scope    string // "", "local" or "remote"
	Remote   string // a remote's name; it implies remote branches
	Author   string
	Message  string
	Upstream string
	Status   string // "", "unpushed", "behind", "gone" or "none"
	Since    time.Time
	Until    time.Time
}

func (f branchListFilter) active() bool { return f != branchListFilter{} }

// usesTips says the filter needs the tips' authors, messages or dates.
func (f branchListFilter) usesTips() bool {
	return f.Author != "" || f.Message != "" || !f.Since.IsZero() || !f.Until.IsZero()
}

func containsFold(text, part string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(strings.TrimSpace(part)))
}

// tipMatches applies the filter's fields about the branch's last commit. While
// the tips are still being read they cannot exclude anything.
func (f branchListFilter) tipMatches(tips map[string]repository.BranchTip, name string) bool {
	if !f.usesTips() || tips == nil {
		return true
	}
	tip, ok := tips[name]
	if !ok {
		return false
	}
	if f.Author != "" && !containsFold(tip.Author, f.Author) && !containsFold(tip.Email, f.Author) {
		return false
	}
	if f.Message != "" && !containsFold(tip.Subject, f.Message) {
		return false
	}
	when := time.Unix(tip.Unix, 0)
	if !f.Since.IsZero() && when.Before(f.Since.Truncate(time.Minute)) {
		return false
	}
	if !f.Until.IsZero() && when.After(f.Until.Truncate(time.Minute).Add(time.Minute-time.Second)) {
		return false
	}
	return true
}

func (f branchListFilter) matchesLocal(branch repository.Branch, tips map[string]repository.BranchTip) bool {
	if f.Scope == "remote" || f.Remote != "" {
		return false
	}
	if f.Name != "" && !containsFold(branch.Name+" "+branch.DisplayName, f.Name) {
		return false
	}
	upstream := ""
	if branch.UpstreamRemote != "" {
		upstream = branch.UpstreamRemote + "/" + branch.UpstreamBranch
	}
	if f.Upstream != "" && !containsFold(upstream, f.Upstream) {
		return false
	}
	ahead, _ := strconv.Atoi(branch.Ahead)
	behind, _ := strconv.Atoi(branch.Behind)
	switch f.Status {
	case "unpushed":
		if ahead == 0 {
			return false
		}
	case "behind":
		if behind == 0 {
			return false
		}
	case "gone":
		if !branch.UpstreamGone {
			return false
		}
	case "none":
		if upstream != "" {
			return false
		}
	}
	return f.tipMatches(tips, branch.Name)
}

func (f branchListFilter) matchesRemote(entry remoteBranchEntry, tips map[string]repository.BranchTip) bool {
	if f.Scope == "local" || f.Status != "" || f.Upstream != "" {
		return false
	}
	if f.Remote != "" && entry.remote.Name != f.Remote {
		return false
	}
	if f.Name != "" && !containsFold(entry.ref(), f.Name) {
		return false
	}
	return f.tipMatches(tips, entry.ref())
}

// summary says what the filter narrows to, for the chip under the title.
func (f branchListFilter) summary() string {
	var parts []string
	add := func(text string) {
		if text != "" {
			parts = append(parts, text)
		}
	}
	add(f.Name)
	switch f.Scope {
	case "local":
		add(tr("Local"))
	case "remote":
		add(tr("Remote"))
	}
	add(f.Remote)
	add(f.Author)
	add(f.Message)
	add(f.Upstream)
	add(branchStatusLabel(f.Status))
	add(commitFilterTimeSummary(repository.CommitFilter{Since: f.Since, Until: f.Until}))
	summary := strings.Join(parts, " · ")
	if runes := []rune(summary); len(runes) > 44 {
		return string(runes[:43]) + "…"
	}
	return summary
}

func branchStatusLabel(status string) string {
	switch status {
	case "unpushed":
		return tr("Unpushed commits")
	case "behind":
		return tr("Behind upstream")
	case "gone":
		return tr("Upstream gone")
	case "none":
		return tr("No upstream")
	}
	return ""
}

// openBranchListFilter shows the modal on the filter that is applied.
func (a *app) openBranchListFilter() {
	a.branchListDraft = a.branchListFilterApplied
	a.branchListFilterOpen = true
	a.loadCommitAuthors()
	a.requestBranchTips(false)
}

func (a *app) closeBranchListFilter() { a.branchListFilterOpen = false }

// applyBranchListFilter narrows the list to the draft and closes the modal.
func (a *app) applyBranchListFilter() {
	a.setBranchListFilter(a.branchListDraft)
	a.branchListFilterOpen = false
}

func (a *app) clearBranchListFilter() {
	a.branchListDraft = branchListFilter{}
	a.setBranchListFilter(branchListFilter{})
}

func (a *app) setBranchListFilter(filter branchListFilter) {
	a.branchListFilterApplied = filter
	a.branchRowsVersion++
	if filter.usesTips() {
		a.requestBranchTips(false)
	}
	a.syncBranchRow()
	a.resetBranchCommits()
}

// requestBranchTips reads the branches' tips in the background, once for the
// snapshot on screen unless force asks again. The list rows are made again
// when they arrive.
func (a *app) requestBranchTips(force bool) {
	if a.session == nil || a.branchTipsLoading {
		return
	}
	if !force && a.branchTips != nil && a.branchTipsSeq == a.snapshotSeq {
		return
	}
	reader, ok := a.session.(repository.BranchTipsSession)
	if !ok {
		a.branchTipsError = tr("This repository cannot list its branch tips.")
		return
	}
	a.branchTipsLoading, a.branchTipsError = true, ""
	a.branchTipsToken++
	token, seq, generation := a.branchTipsToken, a.snapshotSeq, a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		tips, err := reader.BranchTips(ctx)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.branchTipsToken {
				return false
			}
			a.branchTipsLoading = false
			if err != nil {
				a.branchTipsError = safeError(err)
				return true
			}
			a.branchTips, a.branchTipsSeq = tips, seq
			a.branchRowsVersion++
			return true
		})
	}()
}

// ensureBranchTips reads the tips the applied filter depends on, when they are
// missing or belong to an older snapshot.
func (a *app) ensureBranchTips() {
	if a.branchListFilterApplied.usesTips() || a.branchSortKey() == branchSortRecent {
		a.requestBranchTips(false)
	}
}

// branchListFilterModal is the filter's dialog, in the commit filter's form.
func (a *app) branchListFilterModal() {
	c := ui.Current()
	if !a.branchListFilterOpen {
		return
	}
	theme := c.Theme()
	draft := &a.branchListDraft
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(560), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(94)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Filter branches")).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.14))).Children(func() {
							ui.Icon(filterIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(tr("Filter branches")).Style(s.FontSize(19), s.FontWeight(s.Bold))
							ui.Text(tr("Narrow the list by name, remote, author, last commit and state.")).
								Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						})
						iconButton("Close filter", "Escape", closeIcon, false, a.closeBranchListFilter)
					})
					ui.Divider()
					ui.ScrollView().Style(s.MaxHeight(520), s.Width(s.Fill)).Children(func() {
						a.branchListFilterBody(theme, draft)
					})
					ui.Divider()
					a.branchListFilterFooter(theme)
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeBranchListFilter()
			}
		})
	})
}

// filterField is one captioned field of the dialog.
func filterField(theme *ui.Theme, icon *ui.SVG, caption string, content func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if icon != nil {
				// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon).Style(s.FontSize(13), s.TextColor(theme.TextMuted))
			}
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr(caption)).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
		})
		content()
	})
}

// filterChoice builds a select over fixed choices, value/label pairs, the first
// of which is the empty value.
func filterChoice(theme *ui.Theme, value *string, label string, choices [][2]string) {
	selects := ui.SelectBase(value)
	shown := choices[0][1]
	for _, choice := range choices {
		if choice[0] == *value {
			shown = choice[1]
		}
	}
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
	selects.Trigger.Grow(1).Padding(7, 10).Gap(8).
		Background(theme.Surface).Border(1, theme.Border).Radius(theme.Radius).
		Label(tr(label)).Children(func() {
		ui.Text(tr(shown)).Style(s.Grow(1))
	})
	selects.Popup(func(panel ui.Element) {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		panel.Padding(4).Background(theme.Surface).Border(1, theme.Border).Radius(theme.Radius)
		filterPopupList(theme, func() {
			for _, choice := range choices {
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				item := selects.Item(choice[0]).Padding(7, 10)
				if item.Highlighted() {
					item.Background(theme.SurfaceHover)
				}
				item.Children(func() { ui.Text(tr(choice[1])).Style(s.SingleLine(true)) })
			}
		})
	})
}

func (a *app) branchListFilterBody(theme *ui.Theme, draft *branchListFilter) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(16), s.Padding(0, 6, 0, 0)).Children(func() {
		filterField(theme, searchIcon, "Name", func() {
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep draft.Name in a *ui.Signal and pass it
			recordedField(ui.SearchField(&draft.Name)).Placeholder(tr("Search branch names")).Label(tr("Search branch names")).OnSubmit(func() {
				a.applyBranchListFilter()
			})
		})
		filterField(theme, branchesIcon, "Show", func() {
			filterChoice(theme, &draft.Scope, "Local or remote branches", [][2]string{
				{"", "All branches"}, {"local", "Local branches"}, {"remote", "Remote branches"},
			})
		})
		if draft.Scope != "local" && len(a.snapshot.Remotes) > 0 {
			filterField(theme, remotesIcon, "Remote", func() {
				choices := [][2]string{{"", "Any remote"}}
				for _, remote := range a.snapshot.Remotes {
					choices = append(choices, [2]string{remote.Name, remote.Name})
				}
				filterChoice(theme, &draft.Remote, "Filter by remote", choices)
			})
		}
		filterField(theme, personIcon, "Author of the last commit", func() {
			// TODO(mygo 1.0): ui.ComboboxBase takes a signal in 1.0, not a pointer: keep draft.Author in a *ui.Signal and pass it
			combo := ui.ComboboxBase(&draft.Author)
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			combo.Input.Grow(1).Padding(7, 10).
				Background(theme.Surface).Border(1, theme.Border).Radius(theme.Radius).
				Label(tr("Filter by author")).Placeholder(tr("Any author"))
			combo.Popup(func(panel ui.Element) {
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				panel.Padding(4).Background(theme.Surface).Border(1, theme.Border).Radius(theme.Radius)
				choices := a.filterAuthorChoices(draft.Author, combo.Filtering())
				filterPopupList(theme, func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(choices) == 0 {
						ui.Row().Style(s.Padding(7, 10)).Children(func() {
							// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(tr("No authors match")).Style(s.TextColor(theme.TextMuted))
						})
						return
					}
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, author := range choices {
						// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
						item := combo.Item(author).Padding(7, 10)
						if item.Highlighted() {
							item.Background(theme.SurfaceHover)
						}
						item.Children(func() { ui.Text(author).Style(s.SingleLine(true)).Tooltip(author) })
					}
				})
			})
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if author, ok := combo.Chosen(); ok {
				draft.Author = author
			}
		})
		filterField(theme, commitIcon, "Last commit message", func() {
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep draft.Message in a *ui.Signal and pass it
			recordedField(ui.SearchField(&draft.Message)).Placeholder(tr("Search the last commit's message")).
				Label(tr("Search the last commit's message"))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if draft.Scope != "remote" && draft.Remote == "" {
			filterField(theme, pullIcon, "Upstream", func() {
				// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep draft.Upstream in a *ui.Signal and pass it
				recordedField(ui.SearchField(&draft.Upstream)).Placeholder(tr("Search upstream names")).
					Label(tr("Search upstream names"))
			})
			filterField(theme, branchIcon, "State", func() {
				filterChoice(theme, &draft.Status, "Filter by state", [][2]string{
					{"", "Any state"}, {"unpushed", "Unpushed commits"}, {"behind", "Behind upstream"},
					{"gone", "Upstream gone"}, {"none", "No upstream"},
				})
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(historyIcon).Style(s.FontSize(13), s.TextColor(theme.TextMuted))
				// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(tr("Last commit time")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
			})
			commitFilterTimeBound(tr("From"), &draft.Since)
			commitFilterTimeBound(tr("To"), &draft.Until)
		})
	})
}

// branchListFilterFooter says how many branches match, and offers the actions.
func (a *app) branchListFilterFooter(theme *ui.Theme) {
	text := ""
	color := theme.TextMuted
	switch {
	case a.branchTipsLoading && a.branchListDraft.usesTips():
		text = tr("Reading the branches' last commits…")
	case a.branchTipsError != "":
		text = a.branchTipsError
		color = theme.Danger
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		if text != "" {
			// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(s.TextColor(color), s.FontSize(theme.FontSize-1), s.Grow(1))
		} else {
			ui.Spacer().Style(s.Grow(1))
		}
		iconButton("Clear filters", "Show every branch again", closeIcon, false, a.clearBranchListFilter)
		primaryIconButton("Filter branches", "Apply the filter", searchIcon, false, a.applyBranchListFilter)
	})
}

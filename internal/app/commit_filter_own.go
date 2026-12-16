package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// defaultFilterBase is the ref a branch's own commits are counted from: the
// remote's default branch (origin/main), else main or master, else nothing.
func (a *app) defaultFilterBase() string {
	remoteBranch := func(remote repository.Remote, name string) bool {
		for _, branch := range remote.Branches {
			if branch.Name == name {
				return true
			}
		}
		return false
	}
	for _, remote := range a.snapshot.Remotes {
		if remote.Name != "origin" && len(a.snapshot.Remotes) > 1 {
			continue
		}
		if remote.DefaultBranch != "" {
			return remote.Name + "/" + remote.DefaultBranch
		}
		for _, name := range []string{"main", "master", "trunk"} {
			if remoteBranch(remote, name) {
				return remote.Name + "/" + name
			}
		}
	}
	for _, name := range []string{"main", "master", "trunk"} {
		for _, branch := range a.snapshot.Branches {
			if branch.Name == name {
				return name
			}
		}
	}
	return ""
}

// ownCommitsTabSignal is the selected tab of the own-commits part of the
// current target's filter, kept between draws so choosing a tab sticks.
func (a *app) ownCommitsTabSignal() *ui.Signal[int] {
	if a.ownCommitsTabs == nil {
		a.ownCommitsTabs = map[int]*ui.Signal[int]{}
	}
	tab := a.ownCommitsTabs[a.filterTarget]
	if tab == nil {
		tab = ui.NewSignal(0)
		a.ownCommitsTabs[a.filterTarget] = tab
	}
	return tab
}

// commitFilterOwnCommits is the filter's branch and base part: which branch's
// commits to read, and what to leave out of them, so a branch can be compared
// with the ref it was cut from. A branch's own commits are the ones it added
// on top of the base, without the merges. The first tab names only the branch
// to show. The second compares any branch with any base, with a swap button
// between the two inputs; both tabs edit the same branch. Returning to the
// first tab clears the comparison, rather than merely hiding its controls.
func (a *app) commitFilterOwnCommits(draft *repository.CommitFilter,
	field, popup s.Attr, option func(*ui.ComboboxParts, string) ui.Element) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(12), s.Background(s.Palette.Surface),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		base := a.defaultFilterBase()
		if a.filterTargetBranches() {
			// The Branches page reads one branch already, so it shows just the
			// own-commits pane rather than two tabs.
			a.commitFilterBaseField(draft, field, popup, option)
			a.commitFilterOwnCommitsControls(draft, base, false)
		} else {
			tab := a.ownCommitsTabSignal()
			recordedInput(ui.Tabs(tab, tr("Show Branch"), tr("Compare with Base")).FillEqually().Element).
				Label(tr("Own commits tabs"))
			ui.Watch(tab.Get, func(current, previous int) {
				if current != 0 || previous == 0 {
					return
				}
				if draft.Base == "" && !draft.NoMerges {
					return
				}
				// Show Branch is the ordinary, uncompared history: merge
				// commits and commits the base already has are included again.
				draft.Base = ""
				draft.NoMerges = false
				redraw()
			})
			ui.TabPanels(tab, func() {
				a.commitFilterBranchField(draft, field, popup, option)
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(8)).Children(func() {
						a.commitFilterBranchField(draft, field, popup, option)
						a.commitFilterSwapRefsButton(draft)
						a.commitFilterBaseField(draft, field, popup, option)
					})
					a.commitFilterOwnCommitsControls(draft, base, true)
				})
			})
		}
		if a.filterTarget == sectionGraph {
			ui.Watch(live(func() bool { return strings.TrimSpace(draft.Branch) != "" }), func(narrowed, _ bool) {
				if narrowed && draft.IncludeInternalRefs {
					draft.IncludeInternalRefs = false
					redraw()
				}
			})
			ui.Show(live(func() bool { return strings.TrimSpace(draft.Branch) == "" }), func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					recordedInput(ui.Checkbox(bind(&draft.IncludeInternalRefs), tr("Include internal recovery refs"))).Style(s.Grow(1))
					tooltip := tr("Off: show only normal branch, tag, remote and HEAD history. On: also show private refs/lazygitgo recovery and safety commits; the graph becomes denser and may load more slowly.")
					info := navButtonBase().Label(tr("About internal recovery refs")).Tooltip(tooltip)
					info.Style(s.Width(22), s.Height(22), s.Radius(11), s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(s.Palette.SurfaceHover)))
					info.Children(func() { ui.Icon(infoIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted)) })
				})
			})
		}
	})
}

// commitFilterSwapRefsButton exchanges the branch and base drafts. Both
// inputs redraw from the same draft fields, as do the two tabs.
func (a *app) commitFilterSwapRefsButton(draft *repository.CommitFilter) {
	swap := navButton("").Label(tr("Swap the branch and the base")).
		Tooltip(tr("Swap the branch and the base"))
	// Swapping with an unnamed side replaces the branch with the empty side,
	// which would display as All branches. Both refs must name something.
	swap.Disabled(live(func() bool {
		return strings.TrimSpace(draft.Branch) == "" || strings.TrimSpace(draft.Base) == ""
	}))
	swap.Style(s.Width(34), s.Height(34), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	swap.Children(func() { ui.Icon(swapIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Text)) })
	swap.OnClick(handler(func() {
		draft.Branch, draft.Base = draft.Base, draft.Branch
		redraw()
	}))
}

// commitFilterOwnCommitsControls is what follows the refs: the button that
// fills branch and base from the checkout and the default base, and the
// switch that leaves merges out.
func (a *app) commitFilterOwnCommitsControls(draft *repository.CommitFilter, base string, preset bool) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		if preset {
			presetButton := navButton(tr("This branch's own commits")).
				Tooltip(trf("Show the checked-out branch's commits that %s does not have yet", base))
			presetButton.Disabled(base == "")
			presetButton.OnClick(handler(func() {
				if branch := a.followedRef(); branch != "" && branch != "HEAD" {
					draft.Branch = branch
				}
				draft.Base, draft.NoMerges = base, true
				redraw()
			}))
		}
		recordedInput(ui.Checkbox(bind(&draft.NoMerges), tr("Hide merge commits"))).Style(s.Grow(1))
	})
}

// commitFilterBranchField is the filter's branch input: which branch's commits
// to read, under the caption naming its role.
func (a *app) commitFilterBranchField(draft *repository.CommitFilter, field, popup s.Attr,
	option func(*ui.ComboboxParts, string) ui.Element) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
		ui.Text(tr("Branch (to show)")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true))
		// Typing finds the branch among local and remote ones alike: a
		// repository can have thousands, which a plain list could not hold.
		// The field says "All branches" while no branch narrows the filter:
		// the filter's branch stays empty behind it.
		text := bindFunc(func() string {
			if strings.TrimSpace(draft.Branch) == "" {
				return tr("All branches")
			}
			return draft.Branch
		}, func(value string) {
			if strings.TrimSpace(value) == tr("All branches") {
				value = ""
			}
			draft.Branch = value
		})
		combo := ui.ComboboxBase(text)
		combo.Input.Placeholder(tr("All branches, or one (for example feature)"))
		recordedInput(combo.Input.Element).Label(tr("Filter by branch")).Style(field)
		combo.Popup(func(panel ui.Element) {
			panel.Style(popup)
			type choices struct {
				branches string
				every    bool
			}
			filterPopupList(ui.Untrack(ui.Current().Theme), func() {
				ui.DynamicOn(live(func() choices {
					filtering := combo.Filtering()
					return choices{strings.Join(a.filterBranchChoices(combo.Filter(), filtering), "\x00"),
						!filtering || strings.Contains("all branches", strings.ToLower(strings.TrimSpace(combo.Filter())))}
				}), func(now choices) {
					// Every branch, local and remote, is the first choice and in
					// bold. It stands for the empty branch of the filter.
					if now.every {
						option(combo, tr("All branches")).Children(func() {
							ui.Text(tr("All branches")).Style(s.FontWeight(s.Bold), s.SingleLine(true))
						})
					}
					if now.branches == "" {
						return
					}
					for _, name := range strings.Split(now.branches, "\x00") {
						option(combo, name).Children(func() {
							ui.Text(a.filterBranchChoiceLabel(name)).Style(s.SingleLine(true)).Tooltip(name)
						})
					}
				})
				comboEmpty(combo, tr("No branches match"))
			})
		})
	})
}

// commitFilterBaseField is the filter's base input: the ref whose commits are
// left out of the branch's, under the caption naming its role.
func (a *app) commitFilterBaseField(draft *repository.CommitFilter, field, popup s.Attr,
	option func(*ui.ComboboxParts, string) ui.Element) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
		ui.Text(tr("Base (to leave out)")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true))
		combo := ui.ComboboxBase(bind(&draft.Base))
		combo.Input.Placeholder(tr("Leave out commits already in… (for example origin/main)"))
		recordedInput(combo.Input.Element).Label(tr("Leave out commits already in this branch or ref")).Style(field)
		combo.Popup(func(panel ui.Element) {
			panel.Style(popup)
			filterPopupList(ui.Untrack(ui.Current().Theme), func() {
				ui.DynamicOn(live(func() string {
					return strings.Join(a.filterBranchChoices(combo.Filter(), combo.Filtering()), "\x00")
				}), func(names string) {
					if names == "" {
						return
					}
					for _, name := range strings.Split(names, "\x00") {
						option(combo, name).Children(func() {
							ui.Text(a.filterBranchChoiceLabel(name)).Style(s.SingleLine(true)).Tooltip(name)
						})
					}
				})
				comboEmpty(combo, tr("No branches match"))
			})
		})
	})
}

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

// commitFilterOwnCommits is the filter's branch and base part: which branch's
// commits to read, and what to leave out of them, so a branch can be compared
// with the ref it was cut from. A branch's own commits are the ones it added
// on top of the base, without the merges. One button fills both inputs from
// the branch checked out and the default base.
func (a *app) commitFilterOwnCommits(draft *repository.CommitFilter, titled func(*ui.SVG, string),
	field, popup s.Attr, option func(*ui.ComboboxParts, string) ui.Element) {
	window := ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		titled(branchIcon, "Only a branch's own commits")
		ui.Text(tr("Show the exact commits of a branch that the base does not have.")).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		// The Branches page reads one branch already, so it only asks for the
		// base; the other pages pick the branch here.
		if !a.filterTargetBranches() {
			a.commitFilterBranchInput(draft, field, popup, option)
		}
		combo := ui.ComboboxBase(bind(&draft.Base))
		combo.Input.Placeholder(tr("Leave out commits already in… (for example origin/main)"))
		recordedInput(combo.Input.Element).Label(tr("Leave out commits already in this branch or ref")).Style(field)
		combo.Popup(func(panel ui.Element) {
			panel.Style(popup)
			filterPopupList(ui.Untrack(window.Theme), func() {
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
		base := a.defaultFilterBase()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			if !a.filterTargetBranches() {
				preset := navButton(tr("This branch's own commits")).
					Tooltip(trf("Show the checked-out branch's commits that %s does not have yet", base))
				preset.Disabled(base == "")
				preset.OnClick(handler(func() {
					if branch := a.followedRef(); branch != "" && branch != "HEAD" {
						draft.Branch = branch
					}
					draft.Base, draft.NoMerges = base, true
					redraw()
				}))
			}
			recordedInput(ui.Checkbox(bind(&draft.NoMerges), tr("Hide merge commits"))).Style(s.Grow(1))
		})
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

// commitFilterBranchInput names the branch the filter reads. Typing finds the
// branch among local and remote ones alike: a repository can have thousands,
// which a plain list could not hold. The field says "All branches" while no
// branch narrows the filter: the filter's branch stays empty behind it.
func (a *app) commitFilterBranchInput(draft *repository.CommitFilter, field, popup s.Attr,
	option func(*ui.ComboboxParts, string) ui.Element) {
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
}

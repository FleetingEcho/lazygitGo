package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"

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
func (a *app) branchListFilterModal(c *ui.Context) {
	if !a.branchListFilterOpen {
		return
	}
	theme := c.Theme()
	draft := &a.branchListDraft
	ui.Overlay(c, func() {
		back := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Justify(ui.Center).AlignItems(ui.Center).
			Background(ui.RGBA(0, 0, 0, 0.35)).Modal()
		modalEnter(c, back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column(c).Width(560).MaxWidthPercent(92).MaxHeightPercent(94).
				Padding(22).Gap(16).Background(theme.Background).
				Border(1, theme.Border).Radius(theme.Radius + 4).
				Role(ui.RoleDialog).Label(tr("Filter branches")).
				Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Box(c).Size(34, 34).Radius(9).Center().
							Background(theme.Accent.Alpha(0.14)).Children(func() {
							ui.Icon(c, filterIcon).FontSize(18).TextColor(theme.Accent)
						})
						ui.Column(c).Gap(2).Grow(1).Children(func() {
							ui.Text(c, tr("Filter branches")).FontSize(19).Bold()
							ui.Text(c, tr("Narrow the list by name, remote, author, last commit and state.")).
								TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
						})
						iconButton(c, "Close filter", "Escape", closeIcon, false, a.closeBranchListFilter)
					})
					ui.Divider(c)
					ui.Scroll(c).MaxHeight(520).FillWidth().Children(func() {
						a.branchListFilterBody(c, theme, draft)
					})
					ui.Divider(c)
					a.branchListFilterFooter(c, theme)
				})
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeBranchListFilter()
			}
		})
	})
}

// filterField is one captioned field of the dialog.
func filterField(c *ui.Context, theme *ui.Theme, icon *ui.SVG, caption string, content func()) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).FontSize(13).TextColor(theme.TextMuted)
			}
			ui.Text(c, tr(caption)).Bold().FontSize(theme.FontSize - 1)
		})
		content()
	})
}

// filterChoice builds a select over fixed choices, value/label pairs, the first
// of which is the empty value.
func filterChoice(c *ui.Context, theme *ui.Theme, value *string, label string, choices [][2]string) {
	selects := ui.SelectBase(c, value)
	shown := choices[0][1]
	for _, choice := range choices {
		if choice[0] == *value {
			shown = choice[1]
		}
	}
	selects.Trigger.Grow(1).Padding(7, 10).Gap(8).
		Background(theme.Surface).Border(1, theme.Border).Radius(theme.Radius).
		Label(tr(label)).Children(func() {
		ui.Text(c, tr(shown)).Grow(1)
	})
	selects.Popup(func(panel ui.Element) {
		panel.Padding(4).Background(theme.Surface).Border(1, theme.Border).Radius(theme.Radius)
		filterPopupList(c, theme, func() {
			for _, choice := range choices {
				item := selects.Item(choice[0]).Padding(7, 10)
				if item.Highlighted() {
					item.Background(theme.SurfaceHover)
				}
				item.Children(func() { ui.Text(c, tr(choice[1])).SingleLine() })
			}
		})
	})
}

func (a *app) branchListFilterBody(c *ui.Context, theme *ui.Theme, draft *branchListFilter) {
	ui.Column(c).FillWidth().Gap(16).Padding(0, 6, 0, 0).Children(func() {
		filterField(c, theme, searchIcon, "Name", func() {
			if recordedField(ui.SearchField(c, &draft.Name)).Placeholder(tr("Search branch names")).Label(tr("Search branch names")).Submitted() {
				a.applyBranchListFilter()
			}
		})
		filterField(c, theme, branchesIcon, "Show", func() {
			filterChoice(c, theme, &draft.Scope, "Local or remote branches", [][2]string{
				{"", "All branches"}, {"local", "Local branches"}, {"remote", "Remote branches"},
			})
		})
		if draft.Scope != "local" && len(a.snapshot.Remotes) > 0 {
			filterField(c, theme, remotesIcon, "Remote", func() {
				choices := [][2]string{{"", "Any remote"}}
				for _, remote := range a.snapshot.Remotes {
					choices = append(choices, [2]string{remote.Name, remote.Name})
				}
				filterChoice(c, theme, &draft.Remote, "Filter by remote", choices)
			})
		}
		filterField(c, theme, personIcon, "Author of the last commit", func() {
			combo := ui.ComboboxBase(c, &draft.Author)
			combo.Input.Grow(1).Padding(7, 10).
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
		filterField(c, theme, commitIcon, "Last commit message", func() {
			recordedField(ui.SearchField(c, &draft.Message)).Placeholder(tr("Search the last commit's message")).
				Label(tr("Search the last commit's message"))
		})
		if draft.Scope != "remote" && draft.Remote == "" {
			filterField(c, theme, pullIcon, "Upstream", func() {
				recordedField(ui.SearchField(c, &draft.Upstream)).Placeholder(tr("Search upstream names")).
					Label(tr("Search upstream names"))
			})
			filterField(c, theme, branchIcon, "State", func() {
				filterChoice(c, theme, &draft.Status, "Filter by state", [][2]string{
					{"", "Any state"}, {"unpushed", "Unpushed commits"}, {"behind", "Behind upstream"},
					{"gone", "Upstream gone"}, {"none", "No upstream"},
				})
			})
		}
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Icon(c, historyIcon).FontSize(13).TextColor(theme.TextMuted)
				ui.Text(c, tr("Last commit time")).Bold().FontSize(theme.FontSize - 1)
			})
			commitFilterTimeBound(c, tr("From"), &draft.Since)
			commitFilterTimeBound(c, tr("To"), &draft.Until)
		})
	})
}

// branchListFilterFooter says how many branches match, and offers the actions.
func (a *app) branchListFilterFooter(c *ui.Context, theme *ui.Theme) {
	text := ""
	color := theme.TextMuted
	switch {
	case a.branchTipsLoading && a.branchListDraft.usesTips():
		text = tr("Reading the branches' last commits…")
	case a.branchTipsError != "":
		text = a.branchTipsError
		color = theme.Danger
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		if text != "" {
			ui.Text(c, text).TextColor(color).FontSize(theme.FontSize - 1).Grow(1)
		} else {
			ui.Spacer(c).Grow(1)
		}
		iconButton(c, "Clear filters", "Show every branch again", closeIcon, false, a.clearBranchListFilter)
		primaryIconButton(c, "Filter branches", "Apply the filter", searchIcon, false, a.applyBranchListFilter)
	})
}

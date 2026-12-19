package app

import (
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) workbenchView() {
	ui.DynamicOn(live(func() *workbenchState { return a.workbench }), func(w *workbenchState) {
		if w == nil {
			return
		}
		page := func() {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Background(s.Palette.Background)).Children(func() {
				a.workbenchHeader(w)
				wbRule()
				ui.Show(live(func() bool { return len(w.repos) == 0 }), func() { a.workbenchEmpty(w) }, func() {
					a.workbenchToolbar(w)
					wbRule()
					size := ui.Current().Size()
					// The list, with the pane's collapse button over its top right corner
					// when it sits beside the details.
					list := func(corner func()) func() {
						return func() {
							ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
									ui.Show(live(func() bool { return w.mem.flt.changes == "changed" && w.results.Unconfirmed > 0 }), func() {
										ui.Text(live(func() string {
											return trf("%d worktrees have no confirmed status yet: not read, out of date or failed.", w.results.Unconfirmed)
										})).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(6, 20))
									})
									a.workbenchBody(w)
								})
								if corner != nil {
									corner()
								}
							})
						}
					}
					// The details sit beside the list on a wide window, behind a divider
					// the user drags; the list's share is kept while the tab is closed.
					// The collapse buttons show only while a commit's diff is open: they
					// make room for it.
					diffOpen := live(func() bool { return w.cv != nil })
					ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						beside := live(func() bool { return size.Get().Width >= 1080 && w.currentKey().kind != 0 })
						ui.Show(beside, func() {
							collapsiblePaneSplitPercent(&w.mem.listPercent, &w.mem.listCollapsed, "Show the list",
								list(func() {
									ui.Show(diffOpen, func() {
										wbCornerButton("Collapse the list", "Collapse the list", func() { w.mem.listCollapsed = true })
									})
								}), func() {
									ui.Show(diffOpen, func() {
										ui.Show(live(func() bool { return w.mem.detailsCollapsed }), func() { a.workbenchDiffPane(w) }, func() {
											paneSplitPercent(&w.mem.diffPercent, func() { a.workbenchDetails(w) }, func() { a.workbenchDiffPane(w) })
										})
									}, func() { a.workbenchDetails(w) })
								})
						}, list(nil))
					})
				})
			})
		}
		// The page and the terminal dock share the window above the bottom island,
		// which carries the terminal button, the resource readout and the log.
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
			themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) })).Children(func() {
			a.mainAreaOf(page)
			a.workbenchStatusBar()
		})
		a.workbenchScanDialog(w)
		a.workbenchFilterModal(w)
		a.workbenchNickModal(w)
	})
}

// workbenchStatusBar is the bottom island of the Workbench: what the
// repository tab's has that does not need a repository.
func (a *app) workbenchStatusBar() {
	radius := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 6))).PopoverMenu(a.statusBarMenu).Children(func() {
		ui.Text(live(func() string {
			if a.working() {
				return tr("Working…")
			}
			return ""
		})).Style(s.Grow(1), s.TextColor(s.Palette.Warning), smallText(1))
		buttons := ui.Row().Style(s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(4))
		buttons.Children(func() {
			a.resourceUsageView()
			ui.Show(liveBool(func() bool { return a.statusActionVisible("terminal") }), a.terminalButton)
			ui.Show(liveBool(func() bool { return a.statusActionVisible("command-log") }), func() {
				button := navButtonBase().Style(s.Align(s.Center), s.Gap(5), s.Padding(2, 7), s.Height(iconButtonHeight), radius,
					classicFrame(), classicBevel(true), s.Hover(s.Background(s.Palette.SurfaceHover))).
					Label(tr("Command log")).Tooltip(tr("Every Git command and its output (Ctrl+L)")).
					OnClick(handler(a.openCommandLog))
				button.Children(func() {
					ui.Icon(logIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("Command log")).Style(themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - 1) }))
				})
			})
		})
	})
}

// wbDetailsMinWidth is the least width the dragged divider leaves the details.
const wbDetailsMinWidth float32 = 260

func wbRule() {
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(.55)))
}

func wbIcon(icon *ui.SVG, ink s.Color, size float32) {
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Background(ink.Alpha(.12))).Children(func() {
		ui.Icon(icon).Style(s.FontSize(size/2+1), s.TextColor(ink))
	})
}

func wbControl(label string, run func()) ui.Element {
	return navButtonBase().Label(tr(label)).Tooltip(tr(label)).OnClick(handler(run)).Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(7), s.Padding(7, 10), s.Radius(6), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Focused(s.BorderColor(s.Palette.Accent)))
}

func (a *app) workbenchHeader(w *workbenchState) {
	size := ui.Current().Size()
	ui.Row().Label(tr("Workbench header")).Style(s.Padding(14, 20), s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
		wbIcon(worktreesIcon, s.Palette.Accent, 32)
		ui.Text(tr("Workbench")).Style(s.FontSize(19), s.FontWeight(s.Bold), s.SingleLine(true))
		ui.Box().Style(s.Grow(1))
		ui.DynamicOn(live(func() bool { return size.Get().Width >= 800 }), func(wide bool) {
			button := wbControl("Add recent repositories", a.importWorkbenchRecents)
			button.Children(func() {
				ui.Icon(historyIcon).Style(s.FontSize(15))
				if wide {
					ui.Text(tr("Add recent repositories")).Style(smallText(1))
				}
			})
			wbControl("Scan folder", func() { w.scan = &workbenchScan{} }).Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(15))
				if wide {
					ui.Text(tr("Scan folder")).Style(smallText(1))
				}
			})
			wbControl("Add folder", a.addWorkbenchFolder).Disabled(live(func() bool { return w.adding })).Style(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.Hover(s.Background(s.Palette.Accent.Alpha(.85)))).Children(func() {
				ui.Icon(initRepoIcon).Style(s.FontSize(15))
				if wide {
					ui.Text(tr("Add folder")).Style(s.FontWeight(s.Semibold), smallText(1))
				}
			})
		})
		toolbarSeparator()
		wbControl("Refresh Workbench", func() { a.refreshWorkbench(true) }).Disabled(live(func() bool { return len(w.repos) == 0 })).Children(func() { ui.Icon(refreshIcon).Style(s.FontSize(16)) })
		ui.Show(live(func() bool { return a.headerActionVisible("theme") }), func() {
			a.themeMenuButton(navButtonBase().Style(s.Padding(7), s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover))))
		})
		ui.Show(live(func() bool { return a.headerActionVisible("settings") }), func() {
			wbControl("Settings", a.openSettings).Children(func() { ui.Icon(settingsIcon).Style(s.FontSize(16)) })
		})
	})
}

func (a *app) workbenchEmpty(w *workbenchState) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
		ui.Box().Style(s.Width(56), s.Height(56), cornerRadius(16), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Accent.Alpha(0.12))).Children(func() {
			ui.Icon(worktreesIcon).Style(s.FontSize(28), s.TextColor(s.Palette.Accent))
		})
		ui.Text(tr("Find any worktree or branch from one place")).Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text(tr("Add the repositories you work in. Workbench reads them in the background and never fetches.")).
			Style(s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8)).Children(func() {
			iconTextButtonState("Add folder", "Add a repository folder to Workbench", initRepoIcon, true,
				func() bool { return w.adding }, a.addWorkbenchFolder)
			iconTextButton("Add recent repositories", "Add the repositories you opened recently", historyIcon, false,
				a.importWorkbenchRecents)
		})
	})
}

func (a *app) workbenchToolbar(w *workbenchState) {
	ui.Column().Style(s.Padding(12, 20, 0), s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(9), s.Padding(0, 12), s.Radius(7), s.Height(37),
				s.Background(s.Palette.Text.Alpha(.035)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Hover(s.BorderColor(s.Palette.Accent))).Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
				input := ui.TextInputBase(bind(&w.mem.query)).Placeholder(tr("Search repository, branch, folder or ticket number")).OnChange(handler(w.search)).OnSubmit(handler(func() {
					for i, item := range w.nodes() {
						if !item.key.isGroup() || !w.filtering() {
							w.list.chooseRow(i)
							w.list.Focus()
							w.list.ScrollIntoView(i)
							if !item.key.isGroup() {
								a.activateWorkbenchRow(w, item.key)
							}
							return
						}
					}
				}))
				recordedField(input.Element).Label(tr("Search Workbench")).Style(s.Height(32), s.MinWidth(0), s.Grow(1)).AutoFocus()
				ui.Show(live(w.filtering), func() {
					bareIconButton("Clear search", "Clear search", closeIcon, func() { w.mem.query = ""; w.search() })
				})
			})
			a.workbenchFilterButton(w)
			ui.Show(live(func() bool { return w.mem.repoScope != "" }), func() {
				wbControl("Show every repository", func() { w.mem.repoScope = ""; w.search() }).Style(s.Background(s.Palette.Accent.Alpha(.12))).Children(func() {
					ui.Text(live(func() string {
						if r, ok := w.repoAt(w.mem.repoScope); ok {
							return r.DisplayName()
						}
						return tr("Only one repository")
					})).Style(s.MaxWidth(155), s.SingleLine(true))
					ui.Icon(closeIcon).Style(s.FontSize(12))
				})
			})
		})
	})
}

func (a *app) workbenchBody(w *workbenchState) {
	ui.Show(live(func() bool { return len(w.nodes()) == 0 }), func() {
		ui.Show(live(func() bool { return w.loadingNow() }), func() {
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Spinner().Label(tr("Reading repositories…"))
				ui.Text(tr("Reading repositories…")).Style(s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			ui.Show(live(w.filtering), func() { listSearchEmpty("Nothing matches this search") }, func() { listSearchEmpty("Nothing to show with these filters") })
		})
	}, func() {
		a.workbenchTree(w)
	})
}

// loadingNow says that nothing is listed yet because the first read of the
// repositories has not answered.
func (w *workbenchState) loadingNow() bool {
	repos, worktrees, branches := w.counts()
	if repos == 0 || worktrees+branches > 0 {
		return false
	}
	for i := range w.repos {
		if w.repos[i].Meta.Refreshing {
			return true
		}
	}
	return false
}

func (a *app) workbenchTree(w *workbenchState) {
	state := &w.list
	state.Selected = &w.sel
	state.Chosen = func(row int) { w.choose(row) }
	items := func() []workbenchItem { return w.nodes() }
	list := appList(state, items, func(item workbenchItem) workbenchKey { return item.key },
		func(item workbenchItem, row ui.ListRow) { a.workbenchRow(w, item.key, row) })
	list.Style(s.Grow(1), s.MinHeight(0), s.Gap(0), s.Padding(5, 12))
	list.RowHighlighted(func(workbenchItem) bool { return false })
	list.OnActivate(safeEvent(func(item workbenchItem) {
		handler(func() { a.activateWorkbenchRow(w, item.key) })()
	}))
}

// wbInfo is a comparable projection of a row. Never retain index pointers
// across refreshes. Only rebuild content whose displayed values changed.
type wbInfo struct {
	title, detail, qualifier, path, branch, repo, upstream, problem, remote, nick string
	remoteGone                                                                    bool
	trees, branches                                                               int
	wt                                                                            workbench.Worktree
	hasTree, opened                                                               bool
	commit                                                                        int64
	// Branch numbers: against its upstream, and against the default branch.
	ahead, behind, baseAhead, baseBehind int32
	base                                 string
	baseKnown, hasUpstream               bool
	diff                                 wbDiff
	diffKnown                            bool
	isBranch                             bool
	// det is the history and changed files of the chosen row, nil until read.
	det    *wbDetail
	status string
}

func (a *app) workbenchInfo(w *workbenchState, key workbenchKey) wbInfo {
	r, ok := w.repoAt(key.repo)
	if !ok {
		return wbInfo{}
	}
	d := wbInfo{det: w.details[key], repo: r.DisplayName(), qualifier: w.qualifiers[r.ID], path: r.Path, nick: r.Nick, trees: linkedWorktrees(r), branches: len(r.Branches), problem: r.Meta.Err}
	if r.Meta.TimedOut {
		d.problem = tr("Timed out")
	}
	var wt *workbench.Worktree
	switch key.kind {
	case wbBranch:
		_, b, ok := w.branchAt(key)
		if !ok {
			return wbInfo{}
		}
		d.title, d.branch, d.commit, d.isBranch = b.Name, b.Name, b.Commit, true
		d.upstream = b.Upstream
		if b.Gone {
			d.upstream += " · " + tr("upstream gone")
		} else if b.Upstream == "" {
			d.upstream = tr("No upstream")
		}
		// The repository is named only where the list mixes several of them.
		d.detail = ""
		if w.mem.view != 0 && len(w.repos) > 1 {
			d.detail = d.repo
		}
		d.remote, d.remoteGone = workbenchRemoteBadge(b), b.Gone
		d.ahead, d.behind, d.hasUpstream = b.Ahead, b.Behind, b.Upstream != "" && !b.Gone
		d.base, d.baseKnown = r.Base, b.BaseAt != 0 && r.Base != ""
		d.baseAhead, d.baseBehind = b.BaseAhead, b.BaseBehind
		d.diff, d.diffKnown = w.diffs[key], false
		if _, ok := w.diffs[key]; ok {
			d.diffKnown = true
		}
		if b.WT >= 0 && int(b.WT) < len(r.Worktrees) {
			wt = &r.Worktrees[b.WT]
		}
	case wbWorktree:
		_, wt, _ = w.worktreeAt(key)
		if wt == nil {
			return wbInfo{}
		}
		d.title = wt.Name()
		d.detail = wt.Path
		if flags := workbenchFlags(wt); flags != "" {
			d.detail = wt.Path + flags
		}
	default:
		d.title, d.detail = d.repo, workbenchShortPath(d.path)
		if d.qualifier != "" {
			d.title = d.qualifier + "/" + d.repo
		}
		for i := range r.Worktrees {
			if r.Worktrees[i].Main || len(r.Worktrees) == 1 {
				wt = &r.Worktrees[i]
				break
			}
		}
	}
	if wt != nil {
		d.hasTree, d.wt = true, *wt
		d.opened = a.workbenchIsOpen != nil && a.workbenchIsOpen(wt.Path)
		if key.kind != wbBranch {
			d.branch = wt.Branch
			if wt.Detached {
				d.branch = tr("Detached HEAD") + " " + wt.Head
			}
			d.commit = wt.Commit
		}
		d.status = workbenchStatusLabel(wt.Status, time.Now().Unix())
	}
	return d
}

func (a *app) workbenchRow(w *workbenchState, key workbenchKey, row ui.ListRow) {
	services := currentServices()
	size := ui.Current().Size()
	selected := live(func() bool { return w.currentKey() == key })
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.MinWidth(0), s.Radius(7),
		s.Dynamic(func() s.Attr {
			if selected() {
				return s.Background(s.Palette.Accent.Alpha(.13))
			}
			return s.Of()
		})).Children(func() {
		ui.Box().Style(s.Width(3), s.Radius(2), s.Height(26), s.Dynamic(func() s.Attr {
			if selected() {
				return s.Background(s.Palette.Accent)
			}
			return s.Of()
		}))
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center), s.MinHeight(rowHeight(key)), themed(func(t *ui.Theme) s.Attr {
			indent := float32(10)
			if w.mem.view == 0 {
				indent += float32(key.depth() * 23)
			}
			return s.Padding(2, 14+scrollbarGutter(t), 2, indent)
		})).Children(func() {
			if key.isGroup() {
				// The list handles selection and keyboard activation. The entire
				// heading, including its chevron, has one click target.
				row.Element().OnClick(handler(func() { w.toggle(key) }))
				ui.Box().Style(s.Padding(4)).Label(tr("Open or close")).Children(func() {
					ui.Icon(live(func() *ui.SVG {
						if w.expanded(key) {
							return chevronDownIcon
						}
						return chevronRightIcon
					})).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				})
			}
			ui.DynamicOn(live(func() wbInfo { return a.workbenchInfo(w, key) }), func(d wbInfo) {
				icon, ink := folderIcon, s.Palette.Accent
				if key.kind == wbBranch {
					icon = branchIcon
				} else if key.kind == wbWorktree {
					icon = worktreesIcon
				}
				if d.problem != "" {
					icon, ink = warningIcon, s.Palette.Warning
				}
				// A child's icon is smaller than its parent's.
				iconSize := float32(20)
				if key.kind == wbRepo {
					iconSize = 26
				}
				wbIcon(icon, ink, iconSize)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(0)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
						ui.Text(d.title).Style(s.SingleLine(true), s.MinWidth(0), s.FontWeight(s.Semibold)).TooltipTruncated()
						if key.kind == wbBranch && d.hasTree && d.wt.Main {
							// The branch the repository's own folder has checked out.
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true), s.Background(s.Palette.Success)).
								Tooltip(tr("Current branch"))
						}
						if key.kind == wbRepo && d.nick != "" {
							ui.Text(d.nick).Style(s.SingleLine(true), s.NoShrink(true), smallText(2), s.Padding(1, 7), s.Radius(8),
								s.Background(s.Palette.Accent.Alpha(.14)), s.TextColor(s.Palette.Accent)).Tooltip(tr("Nickname"))
						}
						if key.kind == wbRepo && d.problem == "" {
							ui.Text(d.detail).Style(s.SingleLine(true), s.MinWidth(0), smallText(1), themed(func(t *ui.Theme) s.Attr {
								if t.Dark {
									return s.TextColor(s.Hex("#989898"))
								}
								return s.TextColor(s.Hex("#696969"))
							})).Tooltip(d.path)
						}
						if key.kind == wbWorktree {
							ui.Text(workbenchCheckoutLabel(d.wt)).Style(s.SingleLine(true), smallText(2), s.Padding(1, 6), s.Radius(4), s.Background(s.Palette.Accent.Alpha(.1)), s.TextColor(s.Palette.Accent)).TooltipTruncated()
						}
						if d.opened {
							ui.Text(tr("Open")).Style(smallText(2), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						}
					})
					if key.kind == wbRepo && d.problem == "" {
						return
					}
					if key.kind == wbBranch {
						// A branch is one line: what it shows beyond its name has columns of
						// its own on the right. Only a list that mixes repositories names them.
						if d.detail == "" {
							return
						}
					}
					ui.Text(func() string {
						if size.Get().Width < 790 && key.kind != wbBranch && d.branch != "" {
							return d.branch + " · " + d.detail
						}
						return d.detail
					}).Style(s.SingleLine(true), smallText(1), themed(func(t *ui.Theme) s.Attr {
						if t.Dark {
							return s.TextColor(s.Hex("#989898"))
						}
						return s.TextColor(s.Hex("#696969"))
					})).TooltipTruncated()
				})
				if d.problem != "" {
					ui.Text(d.problem).Style(s.SingleLine(true), s.MaxWidth(s.Percent(40)), smallText(1),
						s.Padding(3, 9), s.Radius(6), s.Background(s.Palette.Danger.Alpha(.11)),
						themed(func(t *ui.Theme) s.Attr { return s.TextColor(t.Danger.Mix(t.Text, .23)) })).TooltipTruncated()
					if key.kind == wbRepo {
						path, name := d.path, d.repo
						bareIconButton("Remove from Workbench", "Remove this repository from Workbench", closeIcon,
							func() { a.confirmRemoveWorkbenchRepo(w, path, name) })
					}
					return
				}
				ui.Show(func() bool { return size.Get().Width >= 790 }, func() {
					// A branch row has its own columns, so its name gets the room; the

					width := s.Percent(31)
					if key.kind == wbBranch {
						width = s.Px(170)
					}
					ui.Row().Style(s.Width(width), s.MinWidth(0), s.Align(s.Center), s.Gap(7)).Children(func() {
						if key.kind == wbBranch {
							value := tr("No worktree")
							if d.hasTree {
								value = d.wt.Name()
								if d.wt.Main {
									value = workbenchCheckoutLabel(d.wt)
								}
							}
							ui.Icon(worktreesIcon).Style(s.FontSize(14), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
							ui.Text(value).Style(s.SingleLine(true), smallText(1), s.MinWidth(0)).TooltipTruncated()
							return
						}
						if d.branch == "" {
							return
						}
						ui.Icon(branchIcon).Style(s.FontSize(14), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
						ui.Text(d.branch).Style(s.SingleLine(true), smallText(1), s.MinWidth(0)).TooltipTruncated()
					})
				})
				if key.kind == wbRepo {
					// Only a folder with something to say gets a chip; a clean one stays quiet.
					if d.hasTree && d.status != tr("Clean") {
						wbStatus(d)
					}
					for _, c := range []struct {
						icon  *ui.SVG
						count int
						label string
					}{{worktreesIcon, d.trees, "Linked worktrees"}, {branchesIcon, d.branches, "Branches"}} {
						ui.Row().Style(s.Width(56), s.Gap(7), s.Align(s.Center)).Tooltip(tr(c.label)).Children(func() {
							ui.Icon(c.icon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
							ui.Text(strconv.Itoa(c.count)).Style(smallText(1))
						})
					}
				} else if key.kind == wbBranch {
					ui.Show(func() bool { return size.Get().Width >= 790 }, func() {
						// The upstream: a badge, then what is left to push and pull.
						ink := s.Palette.TextMuted
						if d.remoteGone {
							ink = s.Palette.Danger
						} else if d.hasUpstream {
							ink = s.Palette.Accent
						}
						ui.Row().Style(s.Width(150), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Text(d.remote).Style(s.SingleLine(true), s.MinWidth(0), smallText(2), s.Padding(1, 6), s.Radius(4),
								s.Background(ink.Alpha(.1)), s.TextColor(ink)).Tooltip(d.upstream)
						})
						ui.Row().Style(s.Width(84), s.Align(s.Center)).Children(func() {
							if d.hasUpstream {
								wbDivergence(d.ahead, d.behind, trf("%d to push, %d to pull from %s", d.ahead, d.behind, d.upstream))
							}
						})
						// Against the default branch.
						ui.Row().Style(s.Width(96), s.Align(s.Center)).Children(func() {
							if d.baseKnown {
								wbDivergence(d.baseAhead, d.baseBehind, trf("%d commits ahead of %s, %d behind", d.baseAhead, d.base, d.baseBehind))
							}
						})
					})
					ui.Text(relTime(d.commit)).Style(s.Width(94), s.TextAlign(s.End), smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				} else {
					ui.Row().Style(s.Width(108), s.Justify(s.End)).Children(func() { wbStatus(d) })
				}
			})
		})
	})
	// A right click shows which row the menu is about.
	row.Element().ObserveInput(func(event ui.InputEvent) {
		if event.Kind == ui.InputPointerDown && event.Button == 1 {
			w.list.chooseRow(row.Index())
			w.choose(row.Index())
		}
	})
	row.Element().PopoverMenu(func(m *ui.Menu) { a.workbenchRowMenu(m, w, key, services); redraw() })
}

// rowHeight is the least height of a row. A repository is drawn 1.5 times as
// tall as a worktree or branch line so the top level reads as the outline.
func rowHeight(key workbenchKey) float32 {
	if key.kind == wbRepo {
		return 54
	}
	// Group headings, worktrees and branches are all the same height, so the
	// list never changes height from one row to the next.
	return 42
}

// linkedWorktrees counts the worktrees added to a repository, not its own folder.
func linkedWorktrees(r *workbench.Repo) int {
	n := 0
	for i := range r.Worktrees {
		if !r.Worktrees[i].Main {
			n++
		}
	}
	return n
}

// wbDivergence shows commits ahead (green, up) and behind (orange, down). A
// side with none is dimmed, so what matters stands out.
func wbDivergence(ahead, behind int32, tip string) {
	one := func(icon *ui.SVG, n int32, ink s.Color) {
		if n == 0 {
			ink = s.Palette.TextMuted.Alpha(.5)
		}
		ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(13), s.TextColor(ink))
			ui.Text(strconv.Itoa(int(n))).Style(smallText(1), s.TextColor(ink), s.SingleLine(true))
		})
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Tooltip(tip).Children(func() {
		one(arrowUpIcon, ahead, s.Palette.Success)
		one(arrowDownIcon, behind, s.Palette.Warning)
	})
}

func wbStatus(d wbInfo) {
	if !d.hasTree {
		return
	}
	ink := s.Palette.TextMuted
	label := d.status
	if strings.HasPrefix(label, "● ") {
		label = trf("%d changed", d.wt.Status.Dirty()) + strings.TrimPrefix(label, workbenchChangeText(d.wt.Status))
	}
	if d.wt.Missing {
		label, ink = tr("Missing"), s.Palette.Danger
	} else if d.wt.Status.State(time.Now().Unix(), workbenchTTL) == workbench.StateFresh {
		ink = s.Palette.Success
		if d.wt.Status.Dirty() > 0 {
			ink = s.Palette.Warning
		}
		if d.wt.Status.Conflicts > 0 {
			ink = s.Palette.Danger
		}
	}
	ui.Text(label).Style(s.SingleLine(true), s.MaxWidth(128), s.TextColor(ink), s.Background(ink.Alpha(.11)), s.Padding(3, 8), s.Radius(6), smallText(1)).TooltipTruncated()
}

func (a *app) workbenchDetails(w *workbenchState) {
	services := currentServices()
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Background(s.Palette.Text.Alpha(.022))).Children(func() {
		ui.Show(live(func() bool { return w.cv != nil }), func() {
			wbCornerButton("Collapse the details", "Collapse the details", func() { w.mem.detailsCollapsed = true })
		})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			top := func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
					a.workbenchDetailsBody(w, services)
				})
			}
			// The divider between the details and the history is dragged; until it is,
			// the details are as tall as what they hold, so no room is left empty.
			selectable := live(func() bool {
				k := w.mem.selected
				return k.kind == wbRepo || k.kind == wbWorktree || k.kind == wbBranch
			})
			ui.Show(selectable, func() {
				collapsiblePaneSplitVertical(&w.topHeight, &w.mem.infoCollapsed, "Show the details", top, func() { a.workbenchCommits(w) })
			}, top)
		})
	})
}

func (a *app) workbenchDetailsBody(w *workbenchState, services uiServices) {
	type selection struct {
		key  workbenchKey
		info wbInfo
	}
	ui.DynamicOn(live(func() selection { k := w.currentKey(); return selection{k, a.workbenchInfo(w, k)} }), func(sel selection) {
		k, d := sel.key, sel.info
		column := ui.Column().Style(s.Width(s.Fill), s.Padding(10), s.Gap(8))
		column.Draw(func(_ *ui.Painter, r ui.Rect) { a.fitDetailsTop(w, r.H) })
		column.Children(func() {
			card := ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(5), s.Radius(8), s.BorderWidth(1),
				s.BorderColor(s.Palette.Border.Alpha(.6)), s.Background(s.Palette.Text.Alpha(.035)))
			card.Children(func() {
				label, icon := "Repository", folderIcon
				switch k.kind {
				case wbBranch:
					label, icon = "Branch", branchIcon
				case wbWorktree:
					label, icon = "Worktree", worktreesIcon
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(7), s.MinWidth(0), s.Padding(0, 30, 0, 0)).Children(func() {
					ui.Icon(icon).Style(s.FontSize(14), s.NoShrink(true), s.TextColor(s.Palette.Accent))
					ui.Text(d.title).Style(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0), s.Grow(1)).TooltipTruncated()
					ui.Text(tr(label)).Style(smallText(2), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
				})
				// One line each: a short label, then the value, cut at the end with the
				// whole of it in the tooltip.
				line := func(name, value, whole string, copyable bool) {
					if value == "" {
						return
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
						ui.Text(tr(name)).Style(s.Width(74), s.NoShrink(true), smallText(1), s.TextColor(s.Palette.TextMuted))
						ui.Text(value).Style(s.SingleLine(true), s.MinWidth(0), s.Grow(1), smallText(1)).Tooltip(whole)
						if copyable {
							copyLabel := "Copy path"
							if name == "Branch" {
								copyLabel = "Copy branch name"
							}
							bareIconButton(copyLabel, copyLabel, copyIcon, func() { a.notifyCopied(services, name, whole) })
						}
					})
				}
				if k.kind != wbRepo && !k.isGroup() {
					line("Repository", d.repo, d.repo, false)
				}
				path := d.path
				if !k.isGroup() && d.hasTree {
					path = d.wt.Path
				}
				line("Path", workbenchShortPath(path), path, true)
				if d.problem != "" {
					ui.Text(d.problem).Style(s.TextColor(s.Palette.Danger), smallText(1))
					return
				}
				if k.kind == wbBranch {
					line("Upstream", d.upstream, d.upstream, false)
					if d.hasUpstream {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(tr("Push / pull")).Style(s.Width(74), s.NoShrink(true), smallText(1), s.TextColor(s.Palette.TextMuted))
							wbDivergence(d.ahead, d.behind, trf("%d to push, %d to pull", d.ahead, d.behind))
						})
					}
				} else {
					line("Branch", d.branch, d.branch, !d.wt.Detached)
				}
				if d.commit > 0 {
					line("Last commit", relTime(d.commit), relTime(d.commit), false)
				}
				if d.hasTree {
					line("Checkout", workbenchCheckoutLabel(d.wt)+workbenchFlags(&d.wt), d.wt.Name(), false)
					if d.wt.Status.At != 0 && !d.wt.Missing {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(tr("Changes")).Style(s.Width(74), s.NoShrink(true), smallText(1), s.TextColor(s.Palette.TextMuted))
							wbStatus(d)
							ui.Text(trf("%d tracked · %d untracked · %d conflicts", d.wt.Status.Changed, d.wt.Status.Untracked, d.wt.Status.Conflicts)).
								Style(smallText(2), s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.TextMuted))
						})
					}
				} else if k.kind == wbBranch {
					line("Worktree", tr("Not checked out"), tr("No worktree has this branch checked out"), false)
				}
				if k.kind == wbBranch {
					a.workbenchBranchNumbers(d)
				}
			})
			if d.problem == "" && d.hasTree && !d.wt.Missing && !d.wt.Bare {
				action := "Open in tab"
				if d.opened {
					action = "Go to tab"
				}
				wbControl(action, func() { a.openWorkbenchWorktree(&d.wt) }).Style(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.Padding(7), s.Hover(s.Background(s.Palette.Accent.Alpha(.85)))).Children(func() {
					ui.Icon(openInTabIcon).Style(s.FontSize(14))
					ui.Text(tr(action)).Style(s.FontWeight(s.Semibold), smallText(1))
				})
			}
			if d.problem == "" {
				a.workbenchHistory(d)
			}
		})
	})
}

// Git lists the original checkout along with directories added by git worktree.
func workbenchCheckoutLabel(wt workbench.Worktree) string {
	switch {
	case wt.Bare:
		return tr("Bare repository")
	case wt.Main:
		return tr("Main checkout")
	default:
		return tr("Linked worktree")
	}
}

func workbenchFlags(wt *workbench.Worktree) string {
	var flags []string
	if wt.Locked {
		flags = append(flags, tr("locked"))
	}
	if wt.Missing {
		flags = append(flags, tr("missing"))
	} else if wt.Prunable {
		flags = append(flags, tr("prunable"))
	}
	if len(flags) == 0 {
		return ""
	}
	return "  ·  " + strings.Join(flags, " · ")
}

func (a *app) workbenchRowMenu(m *ui.Menu, w *workbenchState, key workbenchKey, services uiServices) {
	var repo *workbench.Repo
	path, branch := "", ""
	switch key.kind {
	case wbWorktree:
		r, wt, ok := w.worktreeAt(key)
		if !ok {
			return
		}
		repo, path, branch = r, wt.Path, wt.Branch
	case wbBranch:
		r, b, ok := w.branchAt(key)
		if !ok {
			return
		}
		repo, branch = r, b.Name
		if b.WT >= 0 && int(b.WT) < len(r.Worktrees) {
			path = r.Worktrees[b.WT].Path
		}
	default:
		r, ok := w.repoAt(key.repo)
		if !ok {
			return
		}
		repo, path = r, r.Path
	}
	label := "Open"
	if key.isGroup() {
		label = "Open or close"
	}
	m.Item(tr(label)).OnClick(handler(func() { a.activateWorkbenchRow(w, key) }))
	m.Separator()
	if path != "" {
		m.Item(tr("Copy path")).OnClick(handler(func() { a.notifyCopied(services, "path", path) }))
	}
	if branch != "" {
		m.Item(tr("Copy branch name")).OnClick(handler(func() { a.notifyCopied(services, "branch name", branch) }))
	}
	id, repoPath, name := repo.ID, repo.Path, repo.DisplayName()
	m.Item(tr("Nickname…")).OnClick(handler(func() { a.openWorkbenchNick(w, id) }))
	m.Item(tr("Show only this repository")).OnClick(handler(func() {
		w.mem.repoScope = id
		w.search()
	}))
	m.Separator()
	m.Item(tr("Remove repository from Workbench")).Danger().Disabled(a.confirm != nil).OnClick(handler(func() {
		a.confirmRemoveWorkbenchRepo(w, repoPath, name)
	}))
}

// confirmRemoveWorkbenchRepo asks, then forgets the repository; its files stay.
func (a *app) confirmRemoveWorkbenchRepo(w *workbenchState, repoPath, name string) {
	a.askConfirm(confirmRequest{
		title:        "Remove repository",
		message:      trf("Remove %s from Workbench?", name),
		detail:       "The repository and its files will remain on disk.",
		confirmLabel: "Remove",
		destructive:  true,
		run: func() {
			if a.workbench == w {
				a.removeWorkbenchRepo(w, repoPath)
			}
		},
	})
}

// workbenchBranchNumbers is what the chosen branch is worth against the default
// branch: how far apart they are and how much it changes. They are read when
// the branch is looked at, so a number may still say it is being read.
func (a *app) workbenchBranchNumbers(d wbInfo) {
	if d.base == "" {
		return
	}
	ui.Text(trf("Compared with %s", d.base)).Style(s.FontWeight(s.Semibold), smallText(1), s.Padding(4, 0, 0, 0))
	row := func(name string, body func()) {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr(name)).Style(s.Grow(1), s.TextColor(s.Palette.TextMuted), smallText(1))
			body()
		})
	}
	if d.baseKnown {
		row("Ahead / behind", func() {
			wbDivergence(d.baseAhead, d.baseBehind, trf("%d commits ahead of %s, %d behind", d.baseAhead, d.base, d.baseBehind))
		})
	}
	row("Changed files", func() {
		switch {
		case !d.diffKnown:
			ui.Text("…").Style(s.TextColor(s.Palette.TextMuted))
		case d.diff.bad:
			ui.Text("—").Style(s.TextColor(s.Palette.TextMuted))
		default:
			ui.Text(strconv.Itoa(int(d.diff.size.Files))).Style(s.FontWeight(s.Semibold))
			ui.Text("+"+strconv.Itoa(int(d.diff.size.Added))).Style(smallText(1), s.TextColor(s.Palette.Success))
			ui.Text("−"+strconv.Itoa(int(d.diff.size.Removed))).Style(smallText(1), s.TextColor(s.Palette.Danger))
		}
	})
}

// workbenchRemoteBadge is the short name of a branch's upstream: just the
// remote when the branch has the same name there, which is the usual case.
func workbenchRemoteBadge(b *workbench.Branch) string {
	switch {
	case b.Upstream == "":
		return tr("local only")
	case b.Gone:
		return tr("gone from") + " " + b.Upstream
	}
	remote, name, ok := strings.Cut(b.Upstream, "/")
	if ok && name == b.Name {
		return remote
	}
	return b.Upstream
}

// workbenchHistory lists the changed files of the chosen row. Names only: no
// file is opened and no diff is drawn.
func (a *app) workbenchHistory(d wbInfo) {
	if d.det == nil && d.isBranch && d.base == "" {
		return // the files of a branch are read once the default branch is known
	}
	if d.det == nil {
		wbRule()
		ui.Text(tr("Reading changed files…")).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
		return
	}
	det := d.det
	if det.failed && len(det.files.List) == 0 {
		return
	}
	if det.files.Total > 0 {
		wbRule()
		w := a.workbench
		// Uncommitted changes start closed; what a branch changes starts open.
		open := func() bool {
			if v, ok := w.filesOpen[d.isBranch]; ok {
				return v
			}
			return d.isBranch
		}
		header := ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(2, 0)).Label(tr("Open or close"))
		header.OnClick(handler(func() {
			if w.filesOpen == nil {
				w.filesOpen = map[bool]bool{}
			}
			w.filesOpen[d.isBranch] = !open()
		}))
		header.Children(func() {
			ui.Icon(live(func() *ui.SVG {
				if open() {
					return chevronDownIcon
				}
				return chevronRightIcon
			})).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(det.filesTitle).Style(s.Grow(1), s.FontWeight(s.Semibold))
			ui.Text(strconv.Itoa(det.files.Total)).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(live(open), func() {
			rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				for i, f := range det.files.List {
					dir, name := path.Split(f.Path)
					status := repository.File{Added: f.Status == "A" || f.Status == "?", Deleted: f.Status == "D"}
					row := ui.Row().Tooltip(f.Path).Style(s.Width(s.Fill), s.Height(28), s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.Padding(0, 8))
					if i%2 != 0 {
						row.Style(s.Background(s.Palette.Surface))
					}
					row.Children(func() {
						ui.Box().Style(s.Width(22), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), rounded,
							themed(func(t *ui.Theme) s.Attr { return s.Background(statusColor(t, status).Alpha(0.13)) })).Children(func() {
							ui.Text(f.Status).Style(themed(func(t *ui.Theme) s.Attr { return s.TextColor(statusColor(t, status)) }), smallText(2), s.SingleLine(true))
						})
						fileTypeMark(f.Path, 14, nil)
						ui.Text(name).Style(smallText(1), s.SingleLine(true), s.MinWidth(0))
						ui.Text(dir).Style(smallText(2), s.SingleLine(true), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
					})
				}
				if more := det.files.Total - len(det.files.List); more > 0 {
					ui.Text(trf("and %d more", more)).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(4, 8))
				}
			})
		})
	}
}

// fitDetailsTop makes the details as tall as their content, up to 60% of the
// window, until the user drags the divider: a height set by hand is kept.
func (a *app) fitDetailsTop(w *workbenchState, content float32) {
	if w.topHeight != 0 && w.topHeight != w.autoTop {
		return
	}
	limit := ui.Untrack(func() float32 { return ui.Current().Size().Get().Height }) * 0.6
	want := min(max(content+2, 90), max(limit, 160))
	if want-w.topHeight < 1 && w.topHeight-want < 1 {
		return
	}
	a.update(func() {
		if a.workbench == w && (w.topHeight == 0 || w.topHeight == w.autoTop) {
			w.topHeight, w.autoTop = want, want
		}
	})
}

// wbCornerButton is a pane's collapse button, over the pane's top right corner.
func wbCornerButton(label, tooltip string, run func()) {
	button := bareIconButton(label, tooltip, paneCollapsedIcon, run)
	button.Style(s.Position(s.Absolute), s.Top(4), s.Right(10), s.Background(s.Palette.Background.Alpha(.85)))
}

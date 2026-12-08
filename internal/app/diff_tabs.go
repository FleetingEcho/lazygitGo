package app

import (
	"path"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Diff tabs keep the files of a commit (or of the working tree) open beside one
// another above their diff. Clicking a file shows it in the one temporary
// ("preview") tab, in italics, which the next file replaces. Double-clicking a
// tab pins it, so it stays while others come and go. Tabs are not saved: they
// belong to what is on screen and start again with another commit.

const diffTabLimit = 20

type diffTab struct {
	// label is the file's path, which is what names a tab: the same file keeps
	// its tab as it moves between the staged and unstaged lists.
	label  string
	staged bool
	pinned bool
}

type diffTabDrag struct{ label string }

type diffTabsState struct {
	// scope names what the tabs belong to (a commit, the working tree…); a
	// different one starts from no tabs.
	scope string
	tabs  []diffTab
	// pending are changes a menu or a click asked for while the strip was
	// being drawn; they run once it has been.
	pending []func()
}

// diffFileSource is the list of files the page in front reads, cheaply: the
// tabs need to know the chosen file and how to choose another, not the whole
// list built afresh each frame.
type diffFileSource struct {
	scope   string
	count   int
	label   func(i int) string // "" for a row that is not a file
	staged  func(i int) bool
	current int
	choose  func(i int)
}

func (s diffFileSource) currentLabel() (string, bool) {
	if s.current < 0 || s.current >= s.count {
		return "", false
	}
	label := s.label(s.current)
	return label, label != ""
}

// indexOf finds the row of a file, preferring the staged side when the file is
// listed on both, as the Changes list does.
func (s diffFileSource) indexOf(label string, staged bool) int {
	found := -1
	for i := 0; i < s.count; i++ {
		if s.label(i) != label {
			continue
		}
		if s.staged == nil || s.staged(i) == staged {
			return i
		}
		if found < 0 {
			found = i
		}
	}
	return found
}

// diffFileSource reads the files of the page the diff belongs to.
func (a *app) diffFileSource() (diffFileSource, bool) {
	if a.fileHistoryOpen {
		if a.fileHistorySelected < 0 || a.fileHistorySelected >= len(a.fileHistoryCommits) {
			return diffFileSource{}, false
		}
		commit := a.fileHistoryCommits[a.fileHistorySelected]
		return diffFileSource{
			scope: "file-history\x00" + commit.Hash, count: len(a.fileHistoryFiles),
			label:   func(i int) string { return a.fileHistoryFiles[i].Path },
			current: a.fileHistorySelectedFile,
			choose: func(i int) {
				a.fileHistorySelectedFile = i
				a.loadFileHistoryDiff(commit, a.fileHistoryFiles[i], false)
			},
		}, true
	}
	switch a.workspaceTab {
	case sectionChanges:
		return diffFileSource{
			scope: "changes", count: len(a.changeRows),
			label: func(i int) string {
				if row := a.changeRows[i]; row.isFile() {
					return row.file.Path
				}
				return ""
			},
			staged:  func(i int) bool { return a.changeRows[i].staged },
			current: a.selectedFile,
			choose:  func(i int) { a.selectedFile = i },
		}, true
	case sectionWorktrees:
		state := &a.worktreeChanges
		scope := "worktree"
		if a.selectedWorktree >= 0 && a.selectedWorktree < len(a.snapshot.Worktrees) {
			scope += "\x00" + a.snapshot.Worktrees[a.selectedWorktree].Path
		}
		return diffFileSource{
			scope: scope, count: len(state.files),
			label:   func(i int) string { return state.files[i].Path },
			current: state.selected,
			choose:  func(i int) { state.selected = i },
		}, true
	case sectionHistory, sectionGraph, sectionTags, sectionReflog:
		scope := "commit"
		if commit, _, ok := a.fullscreenCommitDetail(); ok {
			scope += "\x00" + commit.Hash
		}
		return diffFileSource{
			scope: scope, count: len(a.commitFiles),
			label:   func(i int) string { return a.commitFiles[i].Path },
			current: a.selectedCommitFile,
			choose:  func(i int) { a.selectedCommitFile = i },
		}, true
	case sectionBranches:
		scope := "branch-commit"
		if a.selectedBranchCommit >= 0 && a.selectedBranchCommit < len(a.branchCommits) {
			scope += "\x00" + a.branchCommits[a.selectedBranchCommit].Hash
		}
		return diffFileSource{
			scope: scope, count: len(a.branchCommitFiles),
			label:   func(i int) string { return a.branchCommitFiles[i].Path },
			current: a.selectedBranchCommitFile,
			choose:  func(i int) { a.selectedBranchCommitFile = i },
		}, true
	case sectionCompare:
		if a.compareEffectiveTab() != compareTabFiles {
			state := &a.compare.commits
			scope := "compare-commit"
			if commit, ok := a.compareCommitsSelected(); ok {
				scope += "\x00" + commit.Hash
			}
			return diffFileSource{
				scope: scope, count: len(state.files),
				label:   func(i int) string { return state.files[i].Path },
				current: state.selectedFile,
				choose:  func(i int) { state.selectedFile = i },
			}, true
		}
		return diffFileSource{
			scope: "compare\x00" + a.compare.from + "\x00" + a.compare.to, count: len(a.compare.files),
			label:   func(i int) string { return a.compare.files[i].Path },
			current: a.compare.selected,
			choose:  func(i int) { a.selectCompareSource(i) },
		}, true
	case sectionStash:
		scope := "stash"
		if a.selectedStash >= 0 && a.selectedStash < len(a.snapshot.Stashes) {
			scope += "\x00" + a.snapshot.Stashes[a.selectedStash].Hash
		}
		return diffFileSource{
			scope: scope, count: len(a.stashFiles),
			label:   func(i int) string { return a.stashFiles[i].Path },
			current: a.selectedStashFile,
			choose:  func(i int) { a.selectedStashFile = i },
		}, true
	}
	return diffFileSource{}, false
}

func (s *diffTabsState) index(label string) int {
	return slices.IndexFunc(s.tabs, func(t diffTab) bool { return t.label == label })
}

// pinnedCount is how many tabs, all at the left, are pinned.
func (s *diffTabsState) pinnedCount() int {
	n := 0
	for _, t := range s.tabs {
		if t.pinned {
			n++
		}
	}
	return n
}

// sync follows the page: a file that went away loses its tab, and the chosen
// file has one. The chosen file takes the temporary tab's place when it has
// none yet; with every tab pinned it opens a new one.
func (s *diffTabsState) sync(src diffFileSource) {
	if s.scope != src.scope {
		s.scope, s.tabs = src.scope, nil
	}
	if len(s.tabs) > 0 {
		present := make(map[string]bool, len(s.tabs))
		wanted := make(map[string]bool, len(s.tabs))
		for _, t := range s.tabs {
			wanted[t.label] = true
		}
		for i := 0; i < src.count && len(present) < len(wanted); i++ {
			if label := src.label(i); label != "" && wanted[label] {
				present[label] = true
			}
		}
		s.tabs = slices.DeleteFunc(s.tabs, func(t diffTab) bool { return !present[t.label] })
	}
	label, ok := src.currentLabel()
	if !ok {
		return
	}
	staged := src.staged != nil && src.staged(src.current)
	if i := s.index(label); i >= 0 {
		s.tabs[i].staged = staged
		return
	}
	tab := diffTab{label: label, staged: staged}
	if preview := slices.IndexFunc(s.tabs, func(t diffTab) bool { return !t.pinned }); preview >= 0 {
		s.tabs[preview] = tab
		return
	}
	s.tabs = append(s.tabs, tab)
	for len(s.tabs) > diffTabLimit {
		// The oldest tab that is not the one on screen goes.
		drop := 0
		if s.tabs[drop].label == label {
			drop = 1
		}
		s.tabs = slices.Delete(s.tabs, drop, drop+1)
	}
}

// pin keeps a tab: it moves to the end of the pinned tabs. unpin lets it be
// replaced again, at the front of the unpinned ones.
func (s *diffTabsState) setPinned(label string, pinned bool) {
	i := s.index(label)
	if i < 0 || s.tabs[i].pinned == pinned {
		return
	}
	tab := s.tabs[i]
	s.tabs = slices.Delete(s.tabs, i, i+1)
	tab.pinned = pinned
	at := s.pinnedCount()
	s.tabs = slices.Insert(s.tabs, at, tab)
	if pinned {
		// Only one tab is temporary: unpinning another one replaces it.
		return
	}
	// A second temporary tab would never be replaced; the older one goes.
	for j := range s.tabs {
		if !s.tabs[j].pinned && s.tabs[j].label != label {
			s.tabs = slices.Delete(s.tabs, j, j+1)
			break
		}
	}
}

// move puts the dragged tab where the target is, within the pinned or the
// unpinned tabs: a drag never changes whether a tab is pinned.
func (s *diffTabsState) move(from, to string) {
	i, j := s.index(from), s.index(to)
	if i < 0 || j < 0 || i == j || s.tabs[i].pinned != s.tabs[j].pinned {
		return
	}
	tab := s.tabs[i]
	s.tabs = slices.Delete(s.tabs, i, i+1)
	s.tabs = slices.Insert(s.tabs, j, tab)
}

// close removes tabs by what the menu asked for. A bulk close is an explicit
// request, so it closes pinned tabs too; the file on screen keeps a temporary
// tab, as the strip always shows it.
func (s *diffTabsState) close(kind, label string) {
	keep := func(i int, t diffTab) bool {
		at := s.index(label)
		switch kind {
		case "one":
			return t.label != label
		case "others":
			return t.label == label
		case "right":
			return i <= at
		default: // all
			return false
		}
	}
	kept := make([]diffTab, 0, len(s.tabs))
	for i, t := range s.tabs {
		if keep(i, t) {
			kept = append(kept, t)
		}
	}
	s.tabs = kept
}

func (a *app) runDiffTabPending() {
	pending := a.diffTabs.pending
	a.diffTabs.pending = nil
	for _, run := range pending {
		run()
	}
}

// pinDiffTabOnDoubleClick pins a file's tab when its row in a file list is
// double-clicked, as double-clicking the tab does. The first click of the
// double click already chose the file, so its tab exists.
func (a *app) pinDiffTabOnDoubleClick(row ui.Element, path string) {
	// TODO(mygo 1.0): RowDoubleClicked is gone: the collection's .OnActivate(func(item T) { … }) runs on a double click and on Enter
	if row.RowDoubleClicked() {
		a.queueDiffTab(func() { a.diffTabs.setPinned(path, true) })
	}
}

// queueDiffTab runs a change once the strip is not being drawn.
func (a *app) queueDiffTab(run func()) { a.diffTabs.pending = append(a.diffTabs.pending, run) }

// diffTabNames gives each tab its file name, with the folder added where two
// open tabs share a name.
func diffTabNames(tabs []diffTab) []string {
	count := map[string]int{}
	for _, t := range tabs {
		count[path.Base(t.label)]++
	}
	names := make([]string, len(tabs))
	for i, t := range tabs {
		names[i] = path.Base(t.label)
		if count[names[i]] > 1 {
			if dir := path.Base(path.Dir(t.label)); dir != "." && dir != "/" {
				names[i] += " · " + dir
			}
		}
	}
	return names
}

// diffTabsVisible says a strip names the file above the diff in a pane, so the
// pane need not print the file's path again.
func (a *app) diffTabsVisible() bool {
	if a.diffFullscreen {
		return false
	}
	src, ok := a.diffFileSource()
	return ok && src.count > 0
}

// diffTabStrip is the strip in a pane. While the diff is shown over the whole
// window, the strip in front (zen mode's) is the one that exists.
func (a *app) diffTabStrip() { a.diffTabStripWith(nil) }

// diffTabStripWith adds a control at the strip's right end, where a pane puts
// its expand button rather than spend a row of its own on it.
func (a *app) diffTabStripWith(trailing func()) {
	if a.diffFullscreen {
		return
	}
	a.drawDiffTabStripWith(trailing)
}

// drawDiffTabStrip draws the open files above a diff. It draws nothing for a
// page with no files.
func (a *app) drawDiffTabStrip() { a.drawDiffTabStripWith(nil) }

func (a *app) drawDiffTabStripWith(trailing func()) {
	c := ui.Current()
	src, ok := a.diffFileSource()
	if !ok || src.count == 0 {
		return
	}
	a.runDiffTabPending()
	st := &a.diffTabs
	st.sync(src)
	if len(st.tabs) == 0 {
		return
	}
	theme := c.Theme()
	current, _ := src.currentLabel()
	active := max(st.index(current), 0)
	shown := active
	names := diffTabNames(st.tabs)
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	// The tabs and the line under them are one unit: a pane that spaces its
	// children apart must not put its own gap between them.
	ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Role(ui.RoleGroup).Label(tr("Open diffs")).Children(func() {
		a.keyboardBar("tabs", ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)), func() {
			ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1)).Children(func() {
				// TODO(mygo 1.0): ui.TabsBase takes a signal in 1.0, not a pointer: keep active in a *ui.Signal and pass it
				tabs := ui.TabsBase(&active)
				// Room under the tabs: the line below the strip is not to touch them.
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
				tabs.List.Gap(2).Padding(1, 4, 5, 4).Background(style.Palette.Background).Children(func() {
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for index, t := range st.tabs {
						label, staged, pinned := t.label, t.staged, t.pinned
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						c.Key("diff-tab:" + label)
						// TODO(mygo 1.0): .Tab() takes no index in 1.0: the first call makes tab 0, the next tab 1, so call it in their order (it was index)
						// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
						tab := tabs.Tab().Gap(6).Padding(2, 8).Radius(theme.Radius).
							Label(tr("Diff tab") + " " + label)
						barTab(tab)
						if index == shown {
							tab.Background(style.Palette.Surface)
						} else if tab.Hovered() {
							tab.Background(style.Palette.SurfaceHover)
						}
						tab.Drag(diffTabDrag{label: label})
						// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
						if dragged, over := ui.DragOver[diffTabDrag](tab); over && dragged.label != label {
							tab.Border(2, style.Palette.Accent)
						}
						// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
						if dragged, dropped := ui.Drop[diffTabDrag](tab); dropped {
							from := dragged.label
							a.queueDiffTab(func() { st.move(from, label) })
						}
						if tab.DoubleClicked() {
							a.queueDiffTab(func() { st.setPinned(label, true) })
						}
						tab.PopoverMenu(func(m *ui.Menu) { a.diffTabMenu(m, label, pinned, services) })
						tab.Children(func() {
							fileTypeMark(label, 12, false)
							title := ui.Text(names[index]).Style(style.SingleLine(true), style.MaxWidth(180))
							if !pinned {
								// TODO(mygo 1.0): .Italic is an attribute now: put s.Italic(true) in the element's Style, given a signal or a function of the state
								title.Italic()
							}
							if pinned {
								ui.Icon(pinIcon).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
							}
							closeButton := compactIconButton(navButtonBase()).Label(tr("Close") + " " + label).Tooltip(tr("Close tab"))
							closeButton.Children(func() {
								ui.Icon(closeIcon).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
							})
							closeButton.OnClick(func() {
								a.queueDiffTab(func() { a.closeDiffTab(src, "one", label, staged) })
							})
						})
						hint := "Preview tab. Double-click to keep it open."
						if pinned {
							hint = "Pinned tab. It stays open until you close it."
						}
						richTooltip(tab, richTip{
							Title: names[index], Body: tr(hint), Mono: []string{label}, Font: a.settings.BufferFont,
						})
					}
				})
			})
			if trailing != nil {
				trailing()
			}
		})
		ui.Box().Style(style.Height(1), style.Background(style.Palette.Border))
	})
	if active != shown && active >= 0 && active < len(st.tabs) {
		// A tab was clicked: show its file.
		target := st.tabs[active]
		a.queueDiffTab(func() {
			if i := src.indexOf(target.label, target.staged); i >= 0 {
				src.choose(i)
			}
		})
	}
	a.runDiffTabPending()
}

// closeDiffTab closes tabs; when the one on screen goes, a neighbour's file is
// shown in its place.
func (a *app) closeDiffTab(src diffFileSource, kind, label string, staged bool) {
	st := &a.diffTabs
	current, _ := src.currentLabel()
	before := slices.Clone(st.tabs)
	at := st.index(label)
	st.close(kind, label)
	if a.diffFullscreen && (kind == "all" || len(st.tabs) == 0) {
		// Nothing is left open to read, so the full-window view has no purpose.
		a.closeDiffFullscreen()
		return
	}
	if st.index(current) >= 0 || len(st.tabs) == 0 {
		return
	}
	// The file on screen lost its tab: show the nearest tab that is left.
	neighbour := st.tabs[len(st.tabs)-1]
	for i := at; i >= 0 && i < len(before); i++ {
		if j := st.index(before[i].label); j >= 0 {
			neighbour = st.tabs[j]
			break
		}
	}
	if i := src.indexOf(neighbour.label, neighbour.staged); i >= 0 {
		src.choose(i)
	}
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *app) diffTabMenu(m *ui.Menu, label string, pinned bool, services ui.Services) {
	st := &a.diffTabs
	src, _ := a.diffFileSource()
	index := st.index(label)
	staged := index >= 0 && st.tabs[index].staged
	pin := "Pin tab"
	if pinned {
		pin = "Unpin tab"
	}
	m.Item(tr(pin)).OnClick(func() {
		a.queueDiffTab(func() { st.setPinned(label, !pinned) })
	})
	m.Separator()
	m.Item(tr("Close Tab")).OnClick(func() {
		a.queueDiffTab(func() { a.closeDiffTab(src, "one", label, staged) })
	})
	m.Item(tr("Close Other Tabs")).Disabled(len(st.tabs) <= 1).OnClick(func() {
		a.queueDiffTab(func() { a.closeDiffTab(src, "others", label, staged) })
	})
	m.Item(tr("Close Tabs to the Right")).Disabled(index < 0 || index >= len(st.tabs)-1).OnClick(func() {
		a.queueDiffTab(func() { a.closeDiffTab(src, "right", label, staged) })
	})
	m.Item(tr("Close All Tabs")).OnClick(func() {
		a.queueDiffTab(func() { a.closeDiffTab(src, "all", label, staged) })
	})
	m.Separator()
	m.Item(tr("Copy relative path")).OnClick(func() {
		a.notifyCopied(services, "relative path", label)
	})
}

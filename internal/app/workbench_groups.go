package app

import (
	"context"
	"slices"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep the original Overview file as the source of group membership. A
// checkout may belong to several groups, each with its own label and color.
func (a *app) importWorkbenchGroups(w *workbenchState) {
	var paths []string
	for _, g := range w.groups.config.Overviews {
		for _, r := range g.Repos {
			paths = append(paths, r.Path)
		}
	}
	if len(w.config.AddPaths(paths)) > 0 {
		a.saveWorkbenchConfig(w)
	}
}

// Resolve symlinks only on group changes, never on each index rebuild.
func (w *workbenchState) indexGroupPaths() {
	w.groupPaths = nil
	if w.groups.all {
		return
	}
	w.groupPaths = map[string]overviewRepo{}
	for _, r := range w.groups.cur().Repos {
		w.groupPaths[workbench.CleanPath(r.Path)] = r
	}
}

func (w *workbenchState) inGroup(path string) bool {
	if w.groupPaths == nil {
		return true
	}
	_, ok := w.groupPaths[path]
	return ok
}

// Filter before deduplicating by common Git directory. A group containing
// just a linked checkout must show that checkout even if main was added first.
func (w *workbenchState) scopedRepos() []workbench.Repo {
	if w.groupPaths == nil {
		return workbench.Unique(w.repos)
	}
	var repos []workbench.Repo
	for _, r := range w.repos {
		if member, ok := w.groupPaths[r.Path]; ok {
			if member.Name != "" {
				r.Name = member.Name
			}
			repos = append(repos, r)
		}
	}
	return workbench.Unique(repos)
}

func (a *app) selectWorkbenchGroup(id string) {
	w := a.workbench
	o := w.groups
	if o.config.byID(id) == nil {
		id = ""
	}
	if a.overview != nil {
		a.pauseTimeline()
	} else if w.visible {
		a.workbenchHidden()
	}
	o.all = id == ""
	if o.config.Active != id {
		o.config.Active = id
		if err := saveOverviewConfig(a.dataDir(), o.config); err != nil {
			a.notifyError(err)
		}
	}
	w.indexGroupPaths()
	o.selection, o.colors, o.sync = nil, nil, nil
	o.filter, o.query = "", ""
	o.started = false
	o.syncRange()
	w.mem.repoScope = ""
	w.logs, w.resumeLog, w.detailKey = nil, workbenchKey{}, workbenchKey{}
	w.multi, w.picked = false, nil
	w.rebuild()
	a.workbenchShown()
}

func (a *app) saveWorkbenchGroup(o *overviewState, def overviewDef, create bool) error {
	saved, err := saveOverviewDef(a.dataDir(), def, create)
	if err != nil {
		return err
	}
	o.config = saved
	w := a.workbench
	a.importWorkbenchGroups(w)
	w.repos = workbench.Merge(w.config, w.repos)
	w.pathIdx, w.wtIdx = nil, nil
	a.selectWorkbenchGroup(def.ID)
	return nil
}

func (a *app) confirmDeleteWorkbenchGroup(def overviewDef) {
	a.askConfirm(confirmRequest{
		title:        "Delete group",
		message:      trf("Delete group %s?", def.Name),
		detail:       "Only this list of repositories is removed. The repositories themselves are not touched.",
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			config := loadOverviewConfig(a.dataDir())
			config.Overviews = slices.DeleteFunc(config.Overviews, func(d overviewDef) bool { return d.ID == def.ID })
			if config.Active == def.ID {
				config.Active = ""
			}
			if err := saveOverviewConfig(a.dataDir(), config); err != nil {
				a.notifyError(err)
				return
			}
			o := a.workbench.groups
			removedActive := !o.all && o.config.Active == def.ID
			o.config = config
			if removedActive {
				a.selectWorkbenchGroup("")
			}
			if len(config.Overviews) == 0 {
				a.closeOverviewPicker()
			}
		},
	})
}

// Removing rows from a named group never removes them from another group.
// In All repositories the confirmation explicitly covers every group.
func (a *app) removeWorkbenchPaths(w *workbenchState, paths []string) {
	o := w.groups
	remove := map[string]bool{}
	for _, path := range paths {
		remove[path] = true
	}
	config := loadOverviewConfig(a.dataDir())
	changed := false
	for i := range config.Overviews {
		d := &config.Overviews[i]
		if !o.all && d.ID != o.config.Active {
			continue
		}
		n := len(d.Repos)
		d.Repos = slices.DeleteFunc(d.Repos, func(r overviewRepo) bool { return remove[workbench.CleanPath(r.Path)] })
		changed = changed || n != len(d.Repos)
	}
	if changed {
		config.Active = o.config.Active
		if err := saveOverviewConfig(a.dataDir(), config); err != nil {
			a.notifyError(err)
			return
		}
		o.config = config
	}
	if !o.all {
		a.selectWorkbenchGroup(o.config.Active)
		return
	}
	a.removeWorkbenchRepos(w, remove)
}

// Keep navigation in the same place as the actions on the right change.
func workbenchHeaderBar() ui.Element {
	return islandCard(ui.Row().Style(s.Padding(3, 10), s.Align(s.Center), s.Gap(8), s.NoShrink(true))).
		Label(tr("Workbench header"))
}

func (a *app) workbenchNavigation(w *workbenchState) {
	o := w.groups
	size := ui.Current().Size()
	group := compactTextButton(navButton("")).Label(tr("Repository group")).Style(s.Gap(5), s.MinWidth(0))
	group.PopoverMenuButton(func(m *ui.Menu) {
		m.Item(tr("All repositories")).Checked(o.all).OnClick(handler(func() { a.selectWorkbenchGroup("") }))
		for _, d := range o.config.Overviews {
			m.Item(d.Name).Checked(!o.all && d.ID == o.config.Active).OnClick(handler(func() { a.selectWorkbenchGroup(d.ID) }))
		}
		m.Separator()
		m.Item(tr("New group")).OnClick(handler(a.newOverview))
		if len(o.config.Overviews) > 0 {
			m.Item(tr("Manage groups")).OnClick(handler(func() { w.manageGroups = true }))
		}
		if !o.all {
			m.Item(tr("Edit group")).OnClick(handler(a.openOverviewSetup))
			m.Item(tr("Delete group")).Danger().OnClick(handler(func() { a.confirmDeleteWorkbenchGroup(*o.cur()) }))
		}
	}, ui.PopoverMenuButtonOptions{})
	group.Children(func() {
		name := live(func() string {
			if o.all {
				return tr("All repositories")
			}
			return o.cur().Name
		})
		ui.Text(name).Tooltip(name).Style(s.SingleLine(true), s.MaxWidth(165), s.MinWidth(0))
		ui.Icon(chevronDownIcon).Style(s.FontSize(13))
	})
	toolbarSeparator()
	// The two views are one switch, framed as a group like the layout switch in
	// the repository header: the shown one is filled, the other is flat.
	tab := func(label string, icon *ui.SVG, timeline bool, run func()) {
		on := liveBool(func() bool { return (a.overview != nil) == timeline })
		// Not quietButton: that one is a fixed square, which cuts the label off.
		b := navButtonBase()
		b.Label(tr(label)).Tooltip(tr(label)).Checked(on).OnClick(handler(run))
		b.Style(s.Height(iconButtonHeight), s.MinWidth(iconButtonWidth), s.NoShrink(true), s.Padding(0, 7), s.Gap(5),
			s.Align(s.Center), s.Justify(s.Center),
			themed(func(t *ui.Theme) s.Attr {
				if currentChrome().square {
					return s.Radius(0)
				}
				return s.Radius(t.Radius)
			}),
			classicFrame(), classicBevel(true), s.Hover(s.Background(s.Palette.SurfaceHover)), selectedButtonLook(on))
		b.Children(func() {
			ink := s.Dynamic(func() s.Attr {
				if on() {
					return s.TextColor(s.Palette.AccentText)
				}
				return s.TextColor(s.Palette.Text)
			})
			ui.Icon(icon).Style(s.FontSize(14), ink)
			ui.Show(func() bool { return size.Get().Width >= 900 }, func() {
				ui.Text(tr(label)).Style(s.SingleLine(true), smallText(1), ink)
			})
		})
	}
	cockpitToggleGroup(func() {
		tab("Repositories", workbenchIcon, false, func() { a.showRepositories("") })
		tab("Timeline", overviewIcon, true, func() { a.showTimeline(nil) })
	})
}

func (a *app) showTimeline(paths []string) {
	w := a.workbench
	o := w.groups
	if a.overview != nil {
		if o.selection == nil && paths == nil {
			return
		}
		a.pauseTimeline()
	} else {
		// Keep just the selected history while the other view is in use.
		key, log := w.mem.selected, w.currentLog()
		a.workbenchHidden()
		if log != nil && !log.loading && !log.failed {
			w.logs = map[workbenchKey]*wbLog{key: log}
			w.detailKey = key
			w.detailFiles, w.detailLog = false, false
			w.resumeLog = key
		}
	}
	a.overview = o
	var selected []overviewRepo
	for _, path := range paths {
		r := w.groupPaths[path]
		if r.Path == "" {
			r = overviewRepo{Path: path, Name: w.config.NickOf(path)}
		}
		selected = append(selected, r)
	}
	if !slices.Equal(o.selection, selected) {
		o.filter, o.query = "", ""
		o.selection = selected
		o.started = false
	}
	a.resumeTimeline()
}

func (a *app) showRepositories(path string) {
	w := a.workbench
	if a.overview != nil {
		a.pauseTimeline()
		a.overview = nil
		w.indexGroupPaths()
		w.rebuild()
		a.workbenchShown()
	}
	if path == "" {
		return
	}
	i := w.repoIndexByPath(workbench.CleanPath(path))
	if i < 0 {
		return
	}
	key := workbenchKey{repo: w.repos[i].ID, kind: wbRepo}
	w.mem.selected = key
	w.mem.listCollapsed = false
	w.search()
	if w.currentKey() != key {
		w.mem.query, w.mem.repoScope, w.mem.flt = "", "", wbFilters{}
		w.mem.view = w.mem.flt.view()
		w.mem.selected = key
		w.search()
	}
	if w.sel >= 0 {
		w.list.ScrollIntoView(w.sel)
	}
	a.wantBranchData()
}

// Invalidate callbacks before leaving the timeline. Completed pages and
// their scroll position survive; interrupted initial reads must be retried.
func (a *app) pauseTimeline() {
	o := a.overview
	if o.anyLoading() || o.searchTimer != nil {
		o.started = false
	}
	if w := a.workbench; w.cv != nil {
		a.closeWorkbenchCommit(w)
	}
	detail := o.detail
	a.stopOverview()
	if detail != nil && !detail.loading {
		o.detail = detail
	}
}

func (a *app) resumeTimeline() {
	o, w := a.overview, a.workbench
	if o.ctx != nil {
		return
	}
	if o.all {
		var repos []overviewRepo
		for _, r := range workbench.Unique(w.repos) {
			name := r.Name
			if r.Nick != "" {
				name = r.Nick
			}
			repos = append(repos, overviewRepo{Path: r.Path, Name: name})
		}
		if !slices.Equal(o.allRepos, repos) {
			o.started = false
			o.allRepos = repos
		}
	}
	if !o.started {
		o.started = true
		o.sync = nil
		o.colors = nil
		if o.selection == nil {
			o.markSeen(a.dataDir())
		} else {
			o.seenBefore = o.cur().LastSeen
		}
		a.reloadOverview()
		return
	}
	o.ctx, o.cancel = context.WithCancel(context.Background())
}

func (a *app) workbenchTimelineMenu(m *ui.Menu, paths []string) {
	m.Item(tr("View timeline")).OnClick(handler(func() { a.showTimeline(paths) }))
	if len(a.workbench.groups.config.Overviews) > 0 {
		m.Submenu(tr("Add to group"), func(sub *ui.Menu) {
			for _, group := range a.workbench.groups.config.Overviews {
				sub.Item(group.Name).OnClick(handler(func() {
					o := a.workbench.groups
					def := *o.config.byID(group.ID)
					def.Repos = slices.Clone(def.Repos)
					known := map[string]bool{}
					for _, r := range def.Repos {
						known[workbench.CleanPath(r.Path)] = true
					}
					for _, path := range paths {
						if !known[path] {
							def.Repos = append(def.Repos, overviewRepo{Path: path})
						}
					}
					if err := a.saveWorkbenchGroup(o, def, false); err != nil {
						a.notifyError(err)
					}
				}))
			}
		})
	}
	m.Item(tr("New group")).OnClick(handler(func() {
		a.newOverview()
		setup := &a.workbench.groups.setup
		clear(setup.selected)
		for _, p := range paths {
			setup.selected[p] = true
		}
	}))
}

func (w *workbenchState) removalMessage(paths []string, fallback string) string {
	if !w.groups.all {
		return trf("Remove from group %s?", w.groups.cur().Name)
	}
	for _, g := range w.groups.config.Overviews {
		for _, r := range g.Repos {
			if slices.Contains(paths, workbench.CleanPath(r.Path)) {
				return tr("Remove from Workbench and all groups?")
			}
		}
	}
	return fallback
}

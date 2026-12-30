package app

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// graphApartsState is what the rows of the highlight bar compare their branch
// with, and the counts read so far.
type graphApartsState struct {
	generation uint64
	loading    bool
	// bases are the branches chosen for each row, by full name. "" goes by what
	// is highlighted.
	bases [2]string
	found map[graphApartKey]graphApartRead
}

type graphApartKey struct{ branch, base string } // full names

type graphApartRead struct {
	// state is where every branch was when this was read.
	state         string
	ahead, behind int
	known         bool
}

// graphApartsKept bounds the counts kept, for a list with many branches.
const graphApartsKept = 500

// graphRowBranch is the full name of the branch a row of the bar is about, ""
// for none.
func (a *app) graphRowBranch(group int) string {
	if a.jjMode() {
		return ""
	}
	if group == graphCurrentBranch {
		if name := a.currentBranchName(); name != "" {
			return "refs/heads/" + name
		}
		return ""
	}
	refs := a.graphTraceBranches()
	if len(refs) == 0 {
		return ""
	}
	if refs[0].Kind == repository.CommitRefRemote {
		return "refs/remotes/" + refs[0].Name
	}
	return "refs/heads/" + refs[0].Name
}

// graphRowBase is what a row compares branch with: the one chosen, or else the
// branch's own on the remote while its unpushed commits or its changes are
// highlighted, or else the default branch. That is "" for the default branch
// itself and where there is none.
func (a *app) graphRowBase(group int, branch string) string {
	if base := a.graphAparts.bases[group]; base != "" {
		return base
	}
	if group == graphCurrentBranch && a.graphTrace.head && graphTraceOfWork(a.graphTrace.mode) {
		return cmp.Or(a.remoteTwin(branch), a.defaultBase(branch))
	}
	return a.defaultBase(branch)
}

// remoteTwin is where a local branch is on a remote: under its own name, on the
// remote it pulls from if there, or else what it pulls from.
func (a *app) remoteTwin(branch string) string {
	name, local := strings.CutPrefix(branch, "refs/heads/")
	if !local {
		return ""
	}
	upstream, twin := a.branchUpstream(branch), ""
	for _, remote := range a.snapshot.Remotes {
		if !slices.ContainsFunc(remote.Branches, func(one repository.RemoteBranch) bool { return one.Name == name }) {
			continue
		}
		full := "refs/remotes/" + remote.Name + "/" + name
		if strings.HasPrefix(upstream, "refs/remotes/"+remote.Name+"/") {
			return full
		}
		if twin == "" || remote.Name == "origin" {
			twin = full
		}
	}
	return cmp.Or(twin, upstream)
}

// defaultBase is the default branch of the remote that branch is of or pulls
// from, or else of the first remote.
func (a *app) defaultBase(branch string) string {
	work := a.currentGraphWork()
	if work == nil || len(work.BaseRefs) == 0 || slices.Contains(work.BaseRefs, branch) {
		return ""
	}
	of, remote := strings.CutPrefix(branch, "refs/remotes/")
	if !remote {
		of = strings.TrimPrefix(a.branchUpstream(branch), "refs/remotes/")
	}
	for _, base := range work.BaseRefs {
		if name, _, _ := strings.Cut(shortBranchRef(base), "/"); of != "" && strings.HasPrefix(of, name+"/") {
			return base
		}
	}
	return work.BaseRefs[0]
}

// branchUpstream is the full name of what a local branch pulls from.
func (a *app) branchUpstream(branch string) string {
	name, local := strings.CutPrefix(branch, "refs/heads/")
	if !local {
		return ""
	}
	for _, one := range a.snapshot.Branches {
		if one.Name == name && one.UpstreamRemote != "" && one.UpstreamBranch != "" && !one.UpstreamGone {
			return "refs/remotes/" + one.UpstreamRemote + "/" + one.UpstreamBranch
		}
	}
	return ""
}

func shortBranchRef(full string) string {
	return strings.TrimPrefix(strings.TrimPrefix(full, "refs/remotes/"), "refs/heads/")
}

// readGraphApart has Git count for the bar's rows, behind the window and once
// for as long as no branch moves. One is counted at a time, so that choosing
// commit after commit counts only for those it rests on.
func (a *app) readGraphApart() {
	state := &a.graphAparts
	if state.generation != a.generation {
		*state = graphApartsState{generation: a.generation}
	}
	session, ok := a.session.(repository.BranchApartSession)
	work := a.currentGraphWork()
	if !ok || work == nil || state.loading || !a.graphTracing() || a.actionBusy {
		return
	}
	for group := range state.bases {
		branch := a.graphRowBranch(group)
		base := a.graphRowBase(group, branch)
		key := graphApartKey{branch, base}
		if branch == "" || base == "" || state.found[key].state == work.State {
			continue
		}
		state.loading = true
		generation, read := a.generation, graphApartRead{state: work.State}
		ctx := a.repositoryWork.Context()
		go func() {
			defer a.recoverBackground()
			var err error
			read.ahead, read.behind, err = session.BranchApart(ctx, key.branch, key.base)
			read.known = err == nil // one that failed is asked again once a branch moves
			a.update(func() {
				if generation != a.generation || a.graphAparts.generation != generation {
					return
				}
				state := &a.graphAparts
				if state.found == nil || len(state.found) >= graphApartsKept {
					state.found = map[graphApartKey]graphApartRead{}
				}
				state.loading = false
				state.found[key] = read
				if !read.known && state.bases[group] == key.base {
					state.bases[group] = "" // it is gone
				}
			})
		}()
		return
	}
}

// graphApartFace is what the button that compares a row's branch shows.
type graphApartFace struct {
	branch, base  string
	ahead, behind int
	known, wide   bool
	// upstream says that base is what branch pulls from.
	upstream bool
}

func (a *app) graphApartFace(group int, wide bool) graphApartFace {
	face := graphApartFace{branch: a.graphRowBranch(group), wide: wide}
	face.base = a.graphRowBase(group, face.branch)
	read := a.graphAparts.found[graphApartKey{face.branch, face.base}]
	face.ahead, face.behind, face.known = read.ahead, read.behind, read.known && face.base != ""
	face.upstream = face.base != "" && face.base == a.branchUpstream(face.branch)
	return face
}

// graphApartButton tells how far a row's branch leads and trails another, and
// opens the list to choose that other one from.
func (a *app) graphApartButton(group int, wide bool) {
	open := ui.NewSignal(false)
	face := live(func() graphApartFace { return a.graphApartFace(group, wide) })
	button := navButtonBase().Label(live(func() string { return face().says() })).Tooltip(live(func() string { return face().explains() }))
	button.Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.MinWidth(0), s.Shrink(1), s.Padding(1, 4), cornerRadius(4),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	button.HasPopup(ui.PopupDialog).Expanded(open).OnClick(handler(func() { open.Set(!open.Peek()) }))
	button.Children(func() { ui.DynamicOn(face, func(now graphApartFace) { now.view() }) })
	ui.Popover(button, open, func(panel ui.Element) { a.graphBasePanel(panel, group, open) })
}

func (f graphApartFace) says() string {
	switch {
	case f.known:
		return trf("Compared with %s: ahead %s · behind %s", shortBranchRef(f.base), strconv.Itoa(f.ahead), strconv.Itoa(f.behind))
	case f.base == "":
		return tr("Compare with another branch")
	}
	return trf("vs %s", shortBranchRef(f.base))
}

func (f graphApartFace) explains() string {
	if !f.known {
		return tr("Compare with another branch")
	}
	base := shortBranchRef(f.base)
	ahead, behind := trf("Commits on this branch that %s does not have.", base), trf("Commits on %s that this branch does not have.", base)
	if f.upstream {
		ahead = trf("Commits here are not on %s yet. Push to publish them.", base)
		behind = trf("%s has commits this branch does not. Pull to bring them in.", base)
	}
	text := f.says()
	if f.ahead > 0 {
		text += "\n↑ " + ahead
	}
	if f.behind > 0 {
		text += "\n↓ " + behind
	}
	return text + "\n" + tr("Click to compare with another branch.")
}

// view draws the counts, in color where there are any, and with room for it
// what they are against.
func (f graphApartFace) view() {
	muted := s.TextColor(s.Palette.TextMuted)
	if f.known {
		count := func(icon *ui.SVG, n int, some s.Color) {
			color := muted
			if n > 0 {
				color = s.TextColor(some)
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
				ui.Icon(icon).Style(s.FontSize(11), color)
				ui.Text(strconv.Itoa(n)).Style(smallText(1), color)
			})
		}
		count(arrowUpIcon, f.ahead, s.Palette.Success)
		count(arrowDownIcon, f.behind, s.Palette.Warning)
	}
	text := ""
	switch {
	case f.base == "":
		text = tr("Compare")
	case f.wide:
		text = trf("vs %s", shortBranchRef(f.base))
	}
	if text != "" {
		ui.Text(text).Style(smallText(1), muted, s.SingleLine(true), s.MinWidth(0))
	}
	ui.Icon(chevronDownIcon).Style(s.FontSize(9), muted, s.NoShrink(true))
}

// graphBase is one branch to compare with.
type graphBase struct{ full, name, note string }

// graphBases are the branches a row can compare with, those containing typed:
// the default and the upstream first.
func (a *app) graphBases(group int, typed string) []graphBase {
	typed = strings.ToLower(strings.TrimSpace(typed))
	branch := a.graphRowBranch(group)
	var found []graphBase
	add := func(full, note string) {
		if name := shortBranchRef(full); full != branch && strings.Contains(strings.ToLower(name), typed) {
			found = append(found, graphBase{full, name, note})
		}
	}
	fallback, upstream := a.defaultBase(branch), a.branchUpstream(branch)
	if fallback != "" {
		add(fallback, tr("Default branch"))
	}
	if upstream != "" && upstream != fallback {
		add(upstream, tr("Upstream"))
	}
	for _, one := range a.snapshot.Branches {
		if full := "refs/heads/" + one.Name; !one.DetachedHead && full != fallback {
			add(full, "")
		}
	}
	for _, remote := range a.snapshot.Remotes {
		for _, one := range remote.Branches {
			if full := "refs/remotes/" + remote.Name + "/" + one.Name; one.Name != "HEAD" && full != fallback && full != upstream {
				add(full, "")
			}
		}
	}
	return found
}

// graphBasePanel is the searchable list of what to compare with.
func (a *app) graphBasePanel(panel ui.Element, group int, open *ui.Signal[bool]) {
	title := tr("Compare with another branch")
	choose := func(base graphBase) {
		a.graphAparts.bases[group] = base.full
		open.Set(false)
		redraw()
	}
	typed := ui.NewSignal("")
	panel.Role(ui.RoleDialog).Label(title).Style(s.Width(320), s.Gap(6), s.Padding(8)).Children(func() {
		field := searchField(typed).Placeholder(tr("Search branches"))
		field.OnSubmit(handler(func() {
			if found := a.graphBases(group, typed.Peek()); len(found) > 0 {
				choose(found[0])
			}
		}))
		recordedField(field.Element).Label(tr("Search branches")).AutoFocus().Style(s.Width(s.Fill))
		filterPopupList(ui.Untrack(ui.Current().Theme), func() {
			type listed struct {
				names  string
				chosen string
			}
			ui.DynamicOn(live(func() listed {
				now := listed{chosen: a.graphRowBase(group, a.graphRowBranch(group))}
				for _, base := range a.graphBases(group, typed.Get()) {
					now.names += base.full + "\x00" + base.name + "\x00"
				}
				return now
			}), func(now listed) {
				found := a.graphBases(group, typed.Peek())
				if len(found) == 0 {
					ui.Text(tr("No branches match")).Style(s.Padding(7, 10), s.TextColor(s.Palette.TextMuted))
				}
				for _, base := range found[:min(len(found), refPickerLimit)] {
					row := navButtonBase().Label(base.name).Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
						s.Padding(6, 10), cornerRadius(4), s.Hover(s.Background(s.Palette.SurfaceHover)))
					row.OnClick(handler(func() { choose(base) }))
					row.Children(func() {
						ui.Text(base.name).Tooltip(base.name).Style(s.SingleLine(true), s.MinWidth(0), s.Grow(1))
						if base.note != "" {
							ui.Text(base.note).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
						}
						if base.full == now.chosen {
							ui.Icon(commitIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						}
					})
				}
				if more := len(found) - refPickerLimit; more > 0 {
					ui.Text(trf("%d more — type to narrow the list", more)).Style(s.Padding(7, 10), smallText(1), s.TextColor(s.Palette.TextMuted))
				}
			})
		})
	})
}

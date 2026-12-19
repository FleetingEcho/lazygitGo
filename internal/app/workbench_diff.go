package app

import (
	"context"
	"errors"
	"path"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// wbListWithDiff is the share of the width the list keeps while a diff is open.
const wbListWithDiff float32 = 34

// wbCommitFilesLimit bounds the files listed for one commit; the count is whole.
const wbCommitFilesLimit = 300

// wbCommitView is the commit whose diff is open in the Workbench: its files,
// and the diff of the chosen one drawn by the same viewer the repository tab
// uses. It is read straight from Git, with no repository session, one file at a
// time, so a commit of thousands of files costs a list and a single patch.
type wbCommitView struct {
	commit repository.Commit
	dir    string
	ctx    context.Context
	cancel context.CancelFunc

	files   workbench.Files
	loading bool
	err     string

	sel         int
	token       int
	state       *editor.DiffState
	diffLoading bool
	diffErr     string
}

// openWorkbenchCommit shows a commit of the chosen row beside the history.
func (a *app) openWorkbenchCommit(w *workbenchState, commit repository.Commit) {
	dir, _, _, _, ok := w.detailTarget(w.mem.selected)
	if !ok {
		return
	}
	if w.cv != nil && w.cv.commit.Hash == commit.Hash && w.cv.dir == dir {
		return
	}
	if w.cv == nil && w.mem.listPercent > wbListWithDiff {
		// A diff needs room: the list gives way while it is open.
		w.listBeforeDiff, w.mem.listPercent = w.mem.listPercent, wbListWithDiff
	}
	a.closeWorkbenchCommit(w)
	ctx, cancel := context.WithCancel(context.Background())
	cv := &wbCommitView{commit: commit, dir: dir, ctx: ctx, cancel: cancel, loading: true, sel: -1}
	w.cv = cv
	git := w.git
	go func() {
		defer a.recoverBackground()
		files, err := git.ReadCommitFiles(ctx, dir, commit.Hash, wbCommitFilesLimit)
		if ctx.Err() != nil {
			return
		}
		a.update(func() {
			if a.workbench != w || w.cv != cv {
				return
			}
			cv.loading = false
			if err != nil {
				cv.err = safeError(err)
				return
			}
			cv.files = files
			if len(files.List) > 0 {
				a.chooseWorkbenchCommitFile(w, cv, 0)
			}
		})
	}()
}

func (a *app) closeWorkbenchCommit(w *workbenchState) {
	if w.cv != nil {
		w.cv.cancel()
		w.cv = nil
	}
	// Nothing is left to make room for: both panes come back.
	w.mem.listCollapsed, w.mem.detailsCollapsed = false, false
}

// closeWorkbenchDiff is the user's way out of the diff: the list takes back the
// width it gave up.
func (a *app) closeWorkbenchDiff(w *workbenchState) {
	a.closeWorkbenchCommit(w)
	if w.listBeforeDiff > 0 {
		w.mem.listPercent, w.listBeforeDiff = w.listBeforeDiff, 0
	}
}

// chooseWorkbenchCommitFile reads the patch of one file of the commit.
func (a *app) chooseWorkbenchCommitFile(w *workbenchState, cv *wbCommitView, i int) {
	if i < 0 || i >= len(cv.files.List) {
		return
	}
	cv.sel, cv.state, cv.diffErr, cv.diffLoading = i, nil, "", true
	cv.token++
	token, file := cv.token, cv.files.List[i]
	git, layout, wrap := w.git, a.diffLayout(), a.diffWrap
	go func() {
		defer a.recoverBackground()
		patch, err := git.ReadCommitPatch(cv.ctx, cv.dir, cv.commit.Hash, file.Path)
		var state *editor.DiffState
		if err == nil && patch != "" {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, repository.Diff{Patch: patch},
				repository.DiffOptions{ContextLines: 3})
		}
		if cv.ctx.Err() != nil {
			return
		}
		a.update(func() {
			if a.workbench != w || w.cv != cv || cv.token != token {
				return
			}
			cv.diffLoading = false
			switch {
			case errors.Is(err, workbench.ErrOutputTooLarge):
				cv.diffErr = tr("This file's diff is too large to show here. Open the commit in its tab.")
			case err != nil:
				cv.diffErr = safeError(err)
			default:
				cv.state = state
			}
		})
	}()
}

// workbenchDiffPane is the commit's header, its files and the diff of the one
// chosen: the viewer is the repository tab's own.
func (a *app) workbenchDiffPane(w *workbenchState) {
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Background(s.Palette.Background)).Children(func() {
		ui.DynamicOn(live(func() *wbCommitView { return w.cv }), func(cv *wbCommitView) {
			if cv == nil {
				return
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(8, 10)).Children(func() {
				ui.Show(live(func() bool { return w.mem.detailsCollapsed }), func() {
					bareIconButton("Show the details", "Show the details", paneCollapsedIcon, func() { w.mem.detailsCollapsed = false })
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(cv.commit.Subject).Style(s.SingleLine(true), s.FontWeight(s.Semibold)).TooltipTruncated()
					ui.Text(shortHash(cv.commit.Hash)+"  "+cv.commit.AuthorName).Style(smallText(1), muted, s.SingleLine(true))
				})
				if a.openOverviewCommitTab != nil {
					flatIconButton("Open commit in its tab", "Open this commit in the repository's tab", openInTabIcon, 16, 5, nil,
						func() { a.openOverviewCommitTab(cv.dir, cv.commit) })
				}
				bareIconButton("Close diff", "Close the diff", closeIcon, func() { a.closeWorkbenchDiff(w) })
			})
			wbRule()
			ui.Show(live(func() bool { return cv.loading }), func() {
				ui.Text(tr("Reading changed files…")).Style(smallText(1), muted, s.Padding(10))
			}, func() {
				ui.Show(live(func() bool { return cv.err != "" }), func() {
					ui.Text(live(func() string { return cv.err })).Style(smallText(1), s.TextColor(s.Palette.Danger), s.Padding(10))
				}, func() { a.workbenchCommitFiles(w, cv) })
			})
		})
	})
}

func (a *app) workbenchCommitFiles(w *workbenchState, cv *wbCommitView) {
	muted := s.TextColor(s.Palette.TextMuted)
	rows := len(cv.files.List)
	ui.ScrollView().Label(tr("Changed files")).Style(s.Width(s.Fill), s.MaxHeight(float32(min(rows, 6)*26+2)), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for i, f := range cv.files.List {
				dir, name := path.Split(f.Path)
				status := repository.File{Added: f.Status == "A", Deleted: f.Status == "D"}
				row := ui.Row().Tooltip(f.Path).Style(s.Width(s.Fill), s.Height(26), s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.Padding(0, 8),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
					s.Dynamic(live(func() s.Attr {
						if cv.sel == i {
							return s.Background(s.Palette.Accent.Alpha(.14))
						}
						return s.Of()
					})))
				row.OnClick(handler(func() { a.chooseWorkbenchCommitFile(w, cv, i) }))
				row.Children(func() {
					ui.Box().Style(s.Width(22), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
						themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
						themed(func(t *ui.Theme) s.Attr { return s.Background(statusColor(t, status).Alpha(0.13)) })).Children(func() {
						ui.Text(f.Status).Style(themed(func(t *ui.Theme) s.Attr { return s.TextColor(statusColor(t, status)) }), smallText(2), s.SingleLine(true))
					})
					fileTypeMark(f.Path, 14, nil)
					ui.Text(name).Style(smallText(1), s.SingleLine(true), s.MinWidth(0))
					ui.Text(dir).Style(smallText(2), s.SingleLine(true), muted, s.Grow(1), s.MinWidth(0))
				})
			}
			if more := cv.files.Total - rows; more > 0 {
				ui.Text(trf("and %d more", more)).Style(smallText(1), muted, s.Padding(4, 8))
			}
		})
	})
	wbRule()
	type shown struct {
		loading bool
		err     string
		diff    *editor.DiffState
	}
	ui.DynamicOn(live(func() shown { return shown{cv.diffLoading, cv.diffErr, cv.state} }), func(now shown) {
		switch {
		case now.loading:
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(10)).Children(func() {
				ui.Spinner().Label(tr("Loading diff"))
				ui.Text(tr("Loading diff…")).Style(muted)
			})
		case now.err != "":
			ui.Text(now.err).Selectable().Style(s.TextColor(s.Palette.Danger), s.Padding(10))
		case now.diff != nil:
			a.keyboardDiffViewer(now.diff)
		default:
			ui.Text(tr("No textual diff")).Style(muted, s.Padding(10))
		}
	})
}

func shortHash(hash string) string {
	if len(hash) > 8 {
		return hash[:8]
	}
	return hash
}

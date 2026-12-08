package app

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const fileTreeCompareCommitScope = "compare-commit"

// commitComparisonSession is optional: a session that cannot list the commits
// between two revisions still compares files.
type commitComparisonSession interface {
	CompareCommits(ctx context.Context, from, to string, limit int) (repository.CommitComparison, error)
}

// compareMode is what "from → to" means; it is the index of the mode tab.
// Branch changes show what `to` adds on top of the point where the two
// diverged (Git's from...to), the answer to "what is on this branch that main
// does not have". Exact compares the two ends as they are now (Git's from..to),
// including whatever `from` gained since.
type compareMode = int

const (
	compareModeBranch compareMode = iota
	compareModeExact
)

// compareTab is the index of the results tab: the commits only the second ref
// has, the commits only the first has, or the changed files.
type compareTab = int

const (
	compareTabAhead compareTab = iota
	compareTabBehind
	compareTabFiles
)

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// compareCommitsState holds the commit view of the applied comparison and the
// commit chosen in it. The fields after selected mirror what History and
// Branches keep for their chosen commit, so the shared commit detail renderer
// draws this one too (commitDetailBody).
type compareCommitsState struct {
	loaded     bool
	comparison repository.CommitComparison
	selected   int
	list       ui.ListState

	message         commitMessageDetailState
	filesHash       string
	filesLoading    bool
	filesError      string
	files           []repository.CommitFile
	fileRows        []fileTreeRow
	fileList        ui.ListState
	selectedFileRow int
	selectedFile    int
	filesHeight     float32
	filesWidth      float32
	filesCollapsed  bool

	diffHash    string
	diffPath    string
	diffPatch   string
	diffError   string
	diffLoading bool
	diffState   *editor.DiffState
	diffMedia   *mediaReview
	token       uint64
}

// compareCommitsShown is the commit list of the chosen tab.
func (a *app) compareCommitsShown() []repository.Commit {
	if a.compare.tab == compareTabBehind {
		return a.compare.commits.comparison.Behind
	}
	return a.compare.commits.comparison.Ahead
}

func (a *app) compareCommitsMore() bool {
	if a.compare.tab == compareTabBehind {
		return a.compare.commits.comparison.BehindMore
	}
	return a.compare.commits.comparison.AheadMore
}

// compareCommitsSelected is the commit chosen in the shown list.
func (a *app) compareCommitsSelected() (repository.Commit, bool) {
	shown := a.compareCommitsShown()
	index := a.compare.commits.selected
	if a.compareEffectiveTab() == compareTabFiles || index < 0 || index >= len(shown) {
		return repository.Commit{}, false
	}
	return shown[index], true
}

// compareCommitsAvailable reports whether the commit view has anything to
// show; otherwise the page falls back to the file view alone.
func (a *app) compareCommitsAvailable() bool {
	state := &a.compare.commits
	return state.loaded && len(state.comparison.Ahead)+len(state.comparison.Behind) > 0
}

func (a *app) compareEffectiveTab() compareTab {
	if a.compare.tab != compareTabFiles && !a.compareCommitsAvailable() {
		return compareTabFiles
	}
	return a.compare.tab
}

// compareFilesFrom is the revision the file view starts from: the merge base
// in branch mode, else the typed ref.
func (a *app) compareFilesFrom() string {
	if a.compare.appliedBase != "" {
		return a.compare.appliedBase
	}
	return a.compare.appliedFrom
}

// shortCompareRef drops the namespace of a fully spelled ref for display.
func shortCompareRef(ref string) string {
	for _, prefix := range []string{"refs/heads/", "refs/remotes/", "refs/tags/"} {
		if strings.HasPrefix(ref, prefix) {
			return strings.TrimPrefix(ref, prefix)
		}
	}
	return ref
}

// shortCompareRevision is shortCompareRef that also abbreviates a full hash.
func shortCompareRevision(ref string) string {
	ref = shortCompareRef(ref)
	if len(ref) == 40 && strings.Trim(ref, "0123456789abcdef") == "" {
		return ref[:8]
	}
	return ref
}

// setCompareCommits installs a finished commit read and opens the tab that has
// something to show: the commits the second ref adds, else the first's, else
// the files.
func (a *app) setCompareCommits(comparison repository.CommitComparison) {
	a.resetCompareCommits()
	a.compare.commits.loaded = true
	a.compare.commits.comparison = comparison
	switch {
	case len(comparison.Ahead) > 0:
		a.compare.tab = compareTabAhead
	case len(comparison.Behind) > 0:
		a.compare.tab = compareTabBehind
	default:
		a.compare.tab = compareTabFiles
	}
}

// resetCompareCommits drops the commit view of the previous comparison. The
// room the files and diff share is the user's and survives it; a first
// comparison starts from the sizes History and Branches start from.
func (a *app) resetCompareCommits() {
	old := a.compare.commits
	state := compareCommitsState{
		selectedFileRow: -1, selectedFile: -1,
		filesHeight: old.filesHeight, filesWidth: old.filesWidth, filesCollapsed: old.filesCollapsed,
	}
	if state.filesHeight <= 0 {
		state.filesHeight = 150
	}
	if state.filesWidth <= 0 {
		state.filesWidth = 300
	}
	a.compare.commits = state
}

// chooseCompareTab changes the results tab. The commit list is a different one
// on each side, so the choice starts at its first commit.
func (a *app) chooseCompareTab() {
	a.compare.commits.selected = 0
	a.clearCompareDiff()
}

func (a *app) requestCompareCommitMessage(commit repository.Commit) {
	a.requestCommitMessage(&a.compare.commits.message, commit, func() bool {
		return a.workspaceTab == sectionCompare
	})
}

// requestCompareCommitFiles lists the files the chosen commit changed, unless
// the pane already holds them. It is asked for while the pane draws, so a read
// an action dropped starts again on the next frame. The files and the diff
// read the commit's own hashes, so neither touches the working tree.
func (a *app) requestCompareCommitFiles(commit repository.Commit) {
	state := &a.compare.commits
	if a.session == nil || state.filesHash == commit.Hash {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	state.token++
	token := state.token
	state.filesHash = commit.Hash
	state.filesLoading = true
	state.filesError = ""
	// Keep the last painted files and diff while this commit loads; the shared
	// renderer shows progress beside that content.
	state.diffLoading = false
	state.diffError = ""
	go func() {
		defer a.recoverBackground()
		files, err := requireHistorySession(session).CommitFiles(ctx, commit)
		a.updateChanged(func() bool {
			current := &a.compare.commits
			if token != current.token {
				return false
			}
			if repositoryGeneration != a.generation {
				current.filesHash = ""
				current.filesLoading = false
				return a.workspaceTab == sectionCompare
			}
			if current.filesHash != commit.Hash {
				return false
			}
			current.filesLoading = false
			if err != nil {
				current.filesError = safeError(err)
				return a.workspaceTab == sectionCompare
			}
			current.files = files
			if len(files) > 0 {
				current.selectedFile = 0
			}
			return a.workspaceTab == sectionCompare
		})
	}()
}

// requestCompareCommitFileDiff reads the diff of the file chosen in the chosen
// commit, unless it is already the one on screen.
func (a *app) requestCompareCommitFileDiff(commit repository.Commit, file repository.CommitFile) {
	state := &a.compare.commits
	if a.session == nil || (state.diffHash == commit.Hash && state.diffPath == file.Path) {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	state.token++
	token := state.token
	state.diffHash, state.diffPath = commit.Hash, file.Path
	state.diffLoading = true
	state.diffError = ""
	layout, wrap := a.diffLayout(), a.diffWrap
	options := a.diffOptions
	go func() {
		defer a.recoverBackground()
		diff, err := requireHistorySession(session).CommitFileDiff(ctx, commit, file, options)
		var diffState *editor.DiffState
		var media *mediaReview
		if err == nil {
			diffState, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, options)
			if err == nil && diffState == nil && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{
					Source: repository.MediaCommit, Commit: commit, CommitFile: file,
				})
			}
		}
		a.updateChanged(func() bool {
			current := &a.compare.commits
			if token != current.token {
				return false
			}
			if repositoryGeneration != a.generation {
				current.diffHash, current.diffPath, current.diffPatch = "", "", ""
				current.diffLoading = false
				return a.workspaceTab == sectionCompare
			}
			if current.diffHash != commit.Hash || current.diffPath != file.Path {
				return false
			}
			current.diffLoading = false
			if err != nil {
				current.diffError = safeError(err)
				return a.workspaceTab == sectionCompare
			}
			current.diffPatch = diff.Patch
			current.diffState = diffState
			current.diffMedia = media
			return a.workspaceTab == sectionCompare
		})
	}()
}

func (a *app) selectCompareCommitFileRow(row int) {
	state := &a.compare.commits
	selectFileTreeRow(state.fileRows, row, &state.selectedFileRow, &state.selectedFile)
	if state.selectedFile >= 0 {
		return
	}
	a.resetCompareCommitDiff()
}

// resetCompareCommitDiff drops the commit diff, so it is read again, with the
// diff options now in force.
func (a *app) resetCompareCommitDiff() {
	state := &a.compare.commits
	state.token++
	state.diffHash, state.diffPath, state.diffPatch = "", "", ""
	state.diffState, state.diffMedia = nil, nil
	state.diffLoading = false
	state.diffError = ""
}

// compareCommitDetailViewState binds the Compare page's commit to the detail
// renderer History, Graph, Reflog and Branches share.
func (a *app) compareCommitDetailViewState() commitDetailViewState {
	state := &a.compare.commits
	// The shared renderer draws a list whose chosen row is this state's; History
	// and Branches bind theirs once at start, this one is replaced with each
	// comparison, so it is bound each time.
	state.fileList.Selected = &state.selectedFileRow
	state.fileList.Key = func(row int) any { return fileTreeKey(state.fileRows, row) }
	state.fileList.Label = func(row int) string { return fileTreeLabel(state.fileRows, row) }
	return commitDetailViewState{
		scope:          fileTreeCompareCommitScope,
		message:        &state.message,
		requestMessage: a.requestCompareCommitMessage,
		filesHash:      &state.filesHash, filesLoading: &state.filesLoading, filesError: &state.filesError,
		files: &state.files, fileRows: &state.fileRows, fileList: &state.fileList,
		selectedFileRow: &state.selectedFileRow, selectedFile: &state.selectedFile,
		filesHeight: &state.filesHeight, filesWidth: &state.filesWidth, filesCollapsed: &state.filesCollapsed,
		diffLoading: &state.diffLoading, diffError: &state.diffError, diffPath: &state.diffPath,
		diffState: &state.diffState, diffMedia: &state.diffMedia,
		requestDetails: a.requestCompareCommitFiles, requestDiff: a.requestCompareCommitFileDiff,
		selectFileRow: a.selectCompareCommitFileRow,
	}
}

// compareModeTabs chooses what the refs mean. Changing it re-reads an applied
// comparison at once.
func (a *app) compareModeTabs() {
	c := ui.Current()
	theme := c.Theme()
	modes := [...]struct{ label, tooltip string }{
		compareModeBranch: {"Branch changes", "Compare the common ancestor with the To ref to see what changed on that side since the refs diverged."},
		compareModeExact:  {"Exact difference", "Compare the current contents of the From and To refs, including changes made on either side."},
	}
	// TODO(mygo 1.0): ui.TabsBase takes a signal in 1.0, not a pointer: keep a.compare.mode in a *ui.Signal and pass it
	tabs := ui.TabsBase(&a.compare.mode)
	recordedInput(tabs.List)
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	tabs.List.Gap(theme.Space(1)).Label(tr("Compare as")).Children(func() {
		for index, mode := range modes {
			// TODO(mygo 1.0): .Tab() takes no index in 1.0: the first call makes tab 0, the next tab 1, so call it in their order (it was index)
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			tab := tabs.Tab().Padding(theme.Space(2), theme.Space(3)).
				Radius(theme.Radius).Tooltip(tr(mode.tooltip)).TextColor(s.Palette.TextMuted)
			if index == a.compare.mode {
				tab.TextColor(s.Palette.Text).FontWeight(600).DrawOver(func(p *ui.Painter, r ui.Rect) {
					inset, height := theme.Space(1.5), theme.Space(0.5)
					line := ui.Rect{X: r.X + inset, Y: r.Y + r.H - height, W: r.W - 2*inset, H: height}
					p.Fill(line, s.Palette.Accent, height/2)
				})
			} else if tab.Hovered() {
				tab.TextColor(s.Palette.Text)
			}
			tab.Children(func() { ui.Text(tr(mode.label)).Style(s.SingleLine(true)) })
		}
	})
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if tabs.List.Changed() {
		a.refreshAppliedCompare()
	}
}

// compareSummary is the one-line account of the comparison: where the two
// diverged, and what the files changed in total.
func (a *app) compareSummary() {
	c := ui.Current()
	theme := c.Theme()
	from, to := shortCompareRef(a.compare.appliedFrom), shortCompareRef(a.compare.appliedTo)
	added, deleted := 0, 0
	for _, file := range a.compare.files {
		added += file.LinesAdded
		deleted += file.LinesDeleted
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		if state := &a.compare.commits; state.loaded {
			if base := state.comparison.MergeBase; base != "" {
				short := base
				if len(short) > 8 {
					short = short[:8]
				}
				cockpitChipTip(trf("merge base %s", short),
					trf("The latest commit %s and %s have in common", from, to)+"\n"+base, s.Palette.TextMuted, nil)
			} else {
				cockpitChipTip(tr("no common history"),
					tr("These refs share no commits; Branch changes compares them directly."), s.Palette.TextMuted, nil)
			}
		}
		cockpitChip(trf("%d files changed", len(a.compare.files)), s.Palette.TextMuted, nil)
		if added+deleted > 0 {
			ui.Text("+"+groupedNumber(added)).Style(s.TextColor(s.Palette.Success), s.FontSize(theme.FontSize-1))
			ui.Text("−"+groupedNumber(deleted)).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
		}
	})
}

// compareResultTabs is one row of tabs for the whole result: the commits only
// the second ref has, those only the first has, and the changed files.
func (a *app) compareResultTabs() {
	if !a.compareCommitsAvailable() {
		return
	}
	state := &a.compare.commits
	from, to := shortCompareRef(a.compare.appliedFrom), shortCompareRef(a.compare.appliedTo)
	count := func(n int, more bool) string {
		if more {
			return fmt.Sprintf("%d+", n)
		}
		return fmt.Sprintf("%d", n)
	}
	// TODO(mygo 1.0): ui.Tabs takes a signal in 1.0, not a pointer: keep a.compare.tab in a *ui.Signal and pass it
	tabs := recordedInput(ui.Tabs(&a.compare.tab,
		trf("Only in %s", to)+" · "+count(len(state.comparison.Ahead), state.comparison.AheadMore),
		trf("Only in %s", from)+" · "+count(len(state.comparison.Behind), state.comparison.BehindMore),
		tr("Files")+" · "+count(len(a.compare.files), false))).
		Label(tr("Comparison results"))
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if tabs.Changed() {
		a.chooseCompareTab()
	}
}

// compareCommitsView is the commit tabs: the commits on one side of the
// comparison, and the shared detail of the chosen one.
func (a *app) compareCommitsView(theme *ui.Theme) {
	// One frame draws the detail once: a click that opens the modal takes effect
	// on the next frame, or both copies would bind the same handles.
	maximized := a.compare.detailMax
	collapsiblePaneSplitNested(&a.compare.listWidth, &a.workspacePaneCollapsed[sectionCompare],
		"Expand list pane", func() {
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Padding(0, comparePaneDividerInset/4, 0, 0)).Children(func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
					a.compareCommitList(theme)
				})
			})
		}, func() {
			var commit *repository.Commit
			if selected, ok := a.compareCommitsSelected(); ok {
				commit = &selected
			}
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Padding(0, 0, 0, comparePaneDividerInset/4)).Children(func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(10), s.Padding(16))).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if maximized {
						// The detail is open in the modal; one copy keeps its
						// lists and scroll positions unambiguous.
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(tr("Shown in the full-size view.")).Style(s.TextColor(theme.TextMuted))
						})
						return
					}
					a.commitDetailBody(commit, "Select a commit to see its files and diff.",
						func(commit repository.Commit) {
							a.commitActionIconsWithHistory(commit, false)
						}, a.compareCommitDetailViewState())
				})
			})
		})
	if maximized {
		a.compareDetailModal(theme)
	}
}

// compareDetailModal is the chosen commit's detail at the size of the window,
// with a button to close it. It closes by itself when the commit goes away.
func (a *app) compareDetailModal(theme *ui.Theme) {
	selected, ok := a.compareCommitsSelected()
	if !ok {
		a.compare.detailMax = false
		return
	}
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.5))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			panel := ui.Column().Style(s.Width(s.Percent(100)), s.Height(s.Percent(100)), s.Padding(16), s.Gap(10), s.Background(theme.Background)).
				Role(ui.RoleDialog).Label(tr("Commit"))
			a.compare.inDetailModal = true
			defer func() { a.compare.inDetailModal = false }()
			panel.Children(func() {
				a.commitDetailBody(&selected, "Select a commit to see its files and diff.",
					func(commit repository.Commit) {
						a.commitActionIconsWithHistory(commit, false)
					}, a.compareCommitDetailViewState())
			})
			// TODO(mygo 1.0): this handler changes a.compare.detailMax, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			back.OverlayShortcut(0, ui.KeyEscape, func() {
				a.compare.detailMax = false
			})
		})
	})
}

func (a *app) compareCommitList(theme *ui.Theme) {
	state := &a.compare.commits
	shown := a.compareCommitsShown()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(commitIcon).Style(s.FontSize(13), s.TextColor(theme.Accent))
		ui.Text(tr("Commits")).Style(s.FontWeight(s.Bold), s.Grow(1))
		commitCountBadge(len(shown), a.compareCommitsMore())
		paneCollapseButton(&a.workspacePaneCollapsed[sectionCompare], "Collapse list pane")
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(shown) == 0 {
		ref := shortCompareRef(a.compare.appliedTo)
		if a.compare.tab == compareTabBehind {
			ref = shortCompareRef(a.compare.appliedFrom)
		}
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(trf("No commits only in %s.", ref)).Style(s.TextColor(theme.TextMuted))
		})
		return
	}
	if state.selected < 0 || state.selected >= len(shown) {
		state.selected = 0
	}
	state.list.Selected = &state.selected
	state.list.Key = func(index int) any { return shown[index].Hash }
	state.list.Label = func(index int) string { return shown[index].Subject }
	// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
	a.keyboardList(&state.list, len(shown)).Style(s.Grow(1)).Rows(func(row ui.ListRow) {
		commit := shown[row.Index]
		services := row.Context.Services()
		element := ui.Row(row.Context).Style(s.Gap(8), s.Align(s.Center), s.Padding(6, 8+scrollbarGutter(theme), 6, 8))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		reveal := element.Hovered() && a.sectionVisible(sectionHistory)
		element.Children(func() {
			a.authorAvatar(row.Context, commit, 18)
			ui.Column(row.Context).Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(row.Context, commit.Subject).Style(s.SingleLine(true)).Tooltip(commit.Subject)
				ui.Row(row.Context).Style(s.Gap(8), s.MinWidth(0)).Children(func() {
					ui.Text(row.Context, commit.ShortHash).Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true), s.MinWidth(0))
					ui.Text(row.Context, commit.AuthorName).Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true), s.MinWidth(0)).Tooltip(commit.AuthorName)
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if rel := relTime(commit.UnixTimestamp); rel != "" {
						ui.Text(row.Context, rel).Style(s.TextColor(secondaryRowColor(theme, row)), s.SingleLine(true), s.MinWidth(0))
					}
				})
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if reveal {
				row.Context.Key("compare-open-in-history")
				ui.ButtonBase(row.Context).Style(s.Padding(3), s.NoShrink(true)).
					Label(tr("Open in History")).Tooltip(tr("Open this commit in History")).
					OnClick(func() { a.showCommitInHistory(commit.Hash) }).
					Children(func() {
						ui.Icon(row.Context, historyIcon).Style(s.FontSize(rowActionIconSize(theme)), s.TextColor(secondaryRowColor(theme, row)))
					})
			}
		}).ObserveInput(a.rightClickChooses(func() { state.selected = row.Index })).PopoverMenu(func(m *ui.Menu) {
			a.commitRowMenuWithHistory(m, commit, services, false)
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.compareCommitsMore() {
		// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(trf("Showing the newest %d commits.", repository.CompareCommitsLimit)).
			Style(s.TextColor(theme.TextMuted), s.FontSize(theme.FontSize-1))
	}
}

// compareShownDiff is the diff on screen in the Compare section, for the
// full-window view and the save action.
func (a *app) compareShownDiff() (shownDiff, bool) {
	if a.compareEffectiveTab() != compareTabFiles {
		state := &a.compare.commits
		commit, ok := a.compareCommitsSelected()
		if !ok || state.selectedFile < 0 || state.selectedFile >= len(state.files) {
			return shownDiff{}, false
		}
		file := state.files[state.selectedFile]
		return shownDiff{
			title:    file.Path,
			subtitle: commit.ShortHash + " " + commit.Subject,
			path:     file.Path,
			patch:    state.diffPatch,
			state:    state.diffState,
			media:    state.diffMedia,
		}, true
	}
	if a.compare.selected < 0 || a.compare.selected >= len(a.compare.files) {
		return shownDiff{}, false
	}
	file := a.compare.files[a.compare.selected]
	return shownDiff{
		title:    file.Path,
		subtitle: shortCompareRevision(a.compareFilesFrom()) + " → " + shortCompareRevision(a.compare.appliedTo),
		path:     file.Path,
		patch:    a.compare.diffPatch,
		state:    a.compare.diffState,
	}, true
}

// compareDetailMaxButton opens the commit detail in the full-size modal, or
// closes it from inside. It stands in for the pane maximize button, which the Compare page has no use for.
func (a *app) compareDetailMaxButton() {
	c := ui.Current()
	if a.compare.inDetailModal {
		// In the modal the same spot, on the title's line, closes it.
		iconButton("Close", "Escape", closeIcon, false, func() { a.compare.detailMax = false })
		return
	}
	theme := c.Theme()
	button := navButtonBase().Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.Radius), s.NoShrink(true)).
		Label(tr("Maximize")).Tooltip(tr("Show this commit in a full-size view"))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Clicked()
	button.Children(func() {
		ui.Icon(expandIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
	})
	if clicked {
		a.compare.detailMax = true
	}
}

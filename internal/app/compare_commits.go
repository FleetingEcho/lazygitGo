package app

import (
	"context"
	"strings"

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

// compareCommitsState holds the commit view of the applied comparison and the
// commit chosen in it. The fields after selected mirror what History and
// Branches keep for their chosen commit, so the shared commit detail renderer
// draws this one too (commitDetailBody).
type compareCommitsState struct {
	loaded     bool
	comparison repository.CommitComparison
	selected   int
	list       listState

	message         commitMessageDetailState
	filesHash       string
	filesLoading    bool
	filesError      string
	files           []repository.CommitFile
	fileRows        []fileTreeRow
	fileList        listState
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
	// uiport: stub. Original: git show 6290ff7:internal/app/compare_commits.go
}

// compareSummary is the one-line account of the comparison: where the two
// diverged, and what the files changed in total.
func (a *app) compareSummary() {
	// uiport: stub. Original: git show 6290ff7:internal/app/compare_commits.go
}

// compareResultTabs is one row of tabs for the whole result: the commits only
// the second ref has, those only the first has, and the changed files.
func (a *app) compareResultTabs() {
	// uiport: stub. Original: git show 6290ff7:internal/app/compare_commits.go
}

// compareCommitsView is the commit tabs: the commits on one side of the
// comparison, and the shared detail of the chosen one.
func (a *app) compareCommitsView(theme *ui.Theme) {
	// uiport: stub. Original: git show 6290ff7:internal/app/compare_commits.go
}

// compareDetailModal is the chosen commit's detail at the size of the window,
// with a button to close it. It closes by itself when the commit goes away.
func (a *app) compareDetailModal(theme *ui.Theme) {
	// uiport: stub. Original: git show 6290ff7:internal/app/compare_commits.go
}

func (a *app) compareCommitList(theme *ui.Theme) {
	// uiport: stub. Original: git show 6290ff7:internal/app/compare_commits.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/compare_commits.go
}

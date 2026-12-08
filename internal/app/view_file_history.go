package app

import (
	"context"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// fileHistoryPage is how many commits the drawer reads at a time: it shows
// the first page, and reads another as the list scrolls to the end, so a long
// file history keeps paging in rather than stopping at a fixed count.
const fileHistoryPage = 100

// commitFileMenu adds the actions of a changed file to m: read or restore its
// history, and copy either of its paths.
func (a *app) commitFileMenu(m *ui.Menu, commit *repository.Commit, file repository.CommitFile, services uiServices) {
	root := a.snapshot.Root
	m.Item(tr("Open in built-in editor")).OnClick(handler(func() { a.openGitFileInBuiltInEditor(root, file.Path) }))
	m.Item(tr("Blame")).OnClick(handler(func() { a.openGitFileBlameInBuiltInEditor(root, file.Path) }))
	m.Separator()
	m.Item(tr("View file changes")).OnClick(handler(func() {
		if commit == nil {
			a.openFileHistory(file.Path)
		} else {
			a.openFileHistoryFrom(file.Path, *commit)
		}
	}))
	if commit != nil && a.customPatchActive() {
		m.Item(tr("Add file to Custom Patch")).Shortcut(a.menuKey("Historical files", ui.Ctrl, ui.KeyB)).
			Disabled(a.actionBusy || a.session == nil).OnClick(handler(func() { a.beginAddCustomPatchFile(*commit, file, nil) }))
	}
	if commit != nil {
		m.Item(tr("Restore this historical file")).Shortcut(a.menuKey("Historical files", ui.Shift, ui.KeyR)).
			Disabled(a.actionBusy || a.session == nil).OnClick(handler(func() { a.confirmRestoreCommitFile(*commit, file) }))
	}
	m.Separator()
	a.copyPathItems(m, services, file.Path)
}

// findFileHistories opens the drawer only when Git has commits for path. A
// working-tree file can be new or unknown to history, in which case the action
// just reports that result instead of leaving an empty drawer open.
func (a *app) findFileHistories(path string) {
	session := a.session
	if session == nil {
		return
	}
	ctx := a.repositoryWork.Context()
	a.fileHistoryToken++
	token := a.fileHistoryToken
	go func() {
		defer a.recoverBackground()
		commits, err := requireHistorySession(session).FileCommits(ctx, path, fileHistoryPage, 0)
		a.updateChanged(func() bool {
			if token != a.fileHistoryToken {
				return false
			}
			if err != nil {
				a.notifyError(err)
				return true
			}
			if len(commits) == 0 {
				a.notify("", "No commits changed this file.", path)
				return true
			}
			a.openFileHistory(path)
			return true
		})
	}()
}

// openFileHistory opens the drawer that lists the commits that changed path,
// read from the repository rather than from the commits on screen.
func (a *app) openFileHistory(path string) {
	a.openFileHistoryFrom(path, repository.Commit{})
}

func (a *app) openFileHistoryFrom(path string, origin repository.Commit) {
	if a.editorOnlyWorkspace() {
		return
	}
	a.fileHistoryOpen = true
	a.fileHistoryPath = path
	a.fileHistoryOrigin = origin
	a.fileHistoryCommits = nil
	a.fileHistorySelected = 0
	a.fileHistoryList.Choose(0)
	a.fileHistoryError = ""
	a.fileHistoryLoading = true
	a.fileHistoryMore = true
	a.fileHistoryMoreError = ""
	a.fileHistoryLoadingMore = false
	a.fileHistoryRead = 0
	a.fileHistoryToken++
	token := a.fileHistoryToken
	a.resetFileHistoryCommit()
	session := a.session
	if session == nil {
		a.fileHistoryLoading = false
		a.fileHistoryMore = false
		a.fileHistoryError = "No repository is open."
		return
	}
	ctx := a.repositoryWork.Context()
	if origin.Hash != "" {
		// Show the entry point's details immediately. The completed Git log
		// replaces this provisional row and selects the same commit by hash.
		a.fileHistoryCommits = []repository.Commit{origin}
		a.fileHistoryList.ScrollTo(0, s.Start)
		a.loadFileHistoryCommit(origin, true)
	}
	go func() {
		defer a.recoverBackground()
		commits, read, more, err := readFileHistoryForDrawer(ctx, session, path, origin.Hash)
		a.updateChanged(func() bool {
			if token != a.fileHistoryToken || !a.fileHistoryOpen || a.fileHistoryPath != path {
				return false
			}
			a.fileHistoryLoading = false
			a.fileHistoryCommits = nil
			a.storeFileHistoryPage(commits, read, more)
			if origin.Hash != "" {
				index := slices.IndexFunc(a.fileHistoryCommits, func(commit repository.Commit) bool {
					return commit.Hash == origin.Hash
				})
				if index < 0 {
					// The file's own log can leave out the commit it was opened
					// from, as it does a merge whose parents carry the change.
					// Keep that commit as a row, in date order, so the selection
					// and the files and diff already shown stay what they were.
					index = len(a.fileHistoryCommits)
					for i, commit := range a.fileHistoryCommits {
						if commit.UnixTimestamp <= origin.UnixTimestamp {
							index = i
							break
						}
					}
					a.fileHistoryCommits = slices.Insert(a.fileHistoryCommits, index, origin)
				}
				a.fileHistorySelected = index
				a.fileHistoryList.Choose(index)
				a.fileHistoryList.ScrollTo(index, s.Center)
				if err != nil {
					a.fileHistoryMoreError = safeError(err)
				}
				return true
			}
			if err != nil {
				a.fileHistoryMore = false
				a.fileHistoryError = safeError(err)
				return true
			}
			if len(a.fileHistoryCommits) == 0 {
				return true
			}
			// Select through the list, not only the index: it tracks the
			// chosen row by key, so a stale choice from an earlier open
			// would otherwise leave the first commit unhighlighted.
			a.fileHistorySelected = 0
			a.fileHistoryList.Choose(0)
			a.fileHistoryList.ScrollTo(0, s.Start)
			a.loadFileHistoryCommit(a.fileHistoryCommits[0], true)
			return true
		})
	}()
}

// readFileHistoryForDrawer reads the newest page, and for a historical entry
// point keeps reading in Git's own order until the chosen commit is visible.
// A single revision union supplies every page, so the result needs no merge
// or timestamp sort and the entry point can be below the first 100 rows.
func readFileHistoryForDrawer(ctx context.Context, session repository.Session, path, originHash string) (commits []repository.Commit, read int, more bool, err error) {
	history := requireHistorySession(session)
	seen := map[string]bool{}
	more = true
	for {
		var page []repository.Commit
		if originHash == "" {
			page, err = history.FileCommits(ctx, path, fileHistoryPage, read)
		} else {
			page, err = history.FileCommitsIncluding(ctx, path, originHash, fileHistoryPage, read)
		}
		if err != nil {
			return commits, read, true, err
		}
		read += len(page)
		more = len(page) == fileHistoryPage
		for _, commit := range page {
			if !seen[commit.Hash] {
				seen[commit.Hash] = true
				commits = append(commits, commit)
			}
		}
		if !more || originHash == "" || seen[originHash] {
			return commits, read, more, nil
		}
	}
}

// loadMoreFileHistory reads the page of commits after those the drawer shows,
// as its list scrolls to the end, so a file changed hundreds of times pages
// in instead of stopping at the first read.
func (a *app) loadMoreFileHistory() {
	if !a.fileHistoryOpen || a.fileHistoryLoading || a.fileHistoryLoadingMore ||
		!a.fileHistoryMore || a.fileHistoryMoreError != "" {
		return
	}
	session := a.session
	if session == nil {
		return
	}
	path := a.fileHistoryPath
	originHash := a.fileHistoryOrigin.Hash
	skip := a.fileHistoryRead
	token := a.fileHistoryToken
	a.fileHistoryLoadingMore = true
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		history := requireHistorySession(session)
		var commits []repository.Commit
		var err error
		if originHash == "" {
			commits, err = history.FileCommits(ctx, path, fileHistoryPage, skip)
		} else {
			commits, err = history.FileCommitsIncluding(ctx, path, originHash, fileHistoryPage, skip)
		}
		a.updateChanged(func() bool {
			if token != a.fileHistoryToken || !a.fileHistoryOpen || a.fileHistoryPath != path {
				return false
			}
			a.fileHistoryLoadingMore = false
			a.storeFileHistoryPage(commits, skip+len(commits), err != nil || len(commits) == fileHistoryPage)
			if err != nil {
				a.fileHistoryMoreError = safeError(err)
				return true
			}
			return true
		})
	}()
}

// storeFileHistoryPage appends in Git's order. read includes duplicate rows
// from a history that shifted between reads, so the next Git offset is exact.
func (a *app) storeFileHistoryPage(commits []repository.Commit, read int, more bool) {
	a.fileHistoryRead = read
	a.fileHistoryMore = more
	selected := commitHashAt(a.fileHistoryCommits, a.fileHistorySelected)
	seen := make(map[string]bool, len(a.fileHistoryCommits)+len(commits))
	for _, commit := range a.fileHistoryCommits {
		seen[commit.Hash] = true
	}
	for _, commit := range commits {
		if !seen[commit.Hash] {
			seen[commit.Hash] = true
			a.fileHistoryCommits = append(a.fileHistoryCommits, commit)
		}
	}
	if selected != "" {
		a.fileHistorySelected = selectedCommitIndex(a.fileHistoryCommits, selected)
		a.fileHistoryList.Choose(a.fileHistorySelected)
	}
}

// closeFileHistory hides the drawer and drops every read it had in flight.
func (a *app) closeFileHistory() {
	a.fileHistoryOpen = false
	a.fileHistoryToken++
	a.fileHistoryPath = ""
	a.fileHistoryOrigin = repository.Commit{}
	a.fileHistoryCommits = nil
	a.fileHistoryLoading = false
	a.fileHistoryError = ""
	a.fileHistorySelected = 0
	a.fileHistoryMore = false
	a.fileHistoryMoreError = ""
	a.fileHistoryLoadingMore = false
	a.fileHistoryRead = 0
	a.resetFileHistoryCommit()
}

func (a *app) openFileHistoryCommitInHistory(hash string) {
	if !a.sectionVisible(sectionHistory) {
		return
	}
	a.closeFileHistory()
	a.showCommitInHistory(hash)
}

// showCommitInHistory opens History on a commit, searching for it by hash when
// the loaded page or the active filter does not contain it.
func (a *app) showCommitInHistory(hash string) {
	a.showCommitInSection(sectionHistory, hash)
}

// showCommitInSection is showCommitInHistory for either commit list, History
// or Graph.
func (a *app) showCommitInSection(section int, hash string) {
	if !a.sectionVisible(section) {
		return
	}
	a.setWorkspaceTab(section)
	for index, commit := range a.visibleCommits() {
		if commit.Hash == hash {
			a.commitList.Choose(index)
			a.commitList.ScrollTo(index, s.Center)
			return
		}
	}

	// The file's commits can be older than the loaded History page or outside its filter.
	query := a.commitQueryFor(section)
	query.reset()
	query.applied = repository.CommitFilter{Query: hash}
	query.draft = query.applied
	query.limit = repository.SnapshotCommitLimit
	a.commitList.Choose(-1)
	a.resetCommitDetails()
	a.runCommitFilter(section, "")
}

// resetFileHistoryCommit drops the second and third columns, and the reads
// they had in flight.
func (a *app) resetFileHistoryCommit() {
	a.fileHistoryFiles = nil
	a.fileHistoryFilesLoading = false
	a.fileHistoryFilesError = ""
	a.fileHistoryFilesHash = ""
	a.fileHistoryFilesToken++
	a.fileHistorySelectedFile = -1
	a.resetFileHistoryDiff()
}

// resetFileHistoryDiff drops the diff column and the read it had in flight.
func (a *app) resetFileHistoryDiff() {
	a.fileHistoryDiffState = nil
	a.fileHistoryDiffMedia = nil
	a.fileHistoryDiffPatch = ""
	a.fileHistoryDiffLoading = false
	a.fileHistoryDiffError = ""
	a.fileHistoryDiffHash = ""
	a.fileHistoryDiffPath = ""
	a.fileHistoryDiffToken++
}

// loadFileHistoryCommit reads the files the chosen commit changed, then the
// diff of the file the drawer is about, or of the first file when that commit
// did not touch it directly.
func (a *app) loadFileHistoryCommit(commit repository.Commit, force bool) {
	if !a.fileHistoryOpen || a.session == nil {
		return
	}
	if !force && a.fileHistoryFilesHash == commit.Hash && (a.fileHistoryFilesLoading || a.fileHistoryFilesError == "") {
		return
	}
	a.fileHistoryFiles = nil
	a.fileHistorySelectedFile = -1
	a.fileHistoryFilesLoading = true
	a.fileHistoryFilesError = ""
	a.fileHistoryFilesHash = commit.Hash
	a.resetFileHistoryDiff()
	a.fileHistoryFilesToken++
	token := a.fileHistoryFilesToken
	path := a.fileHistoryPath
	session := a.session
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		files, err := requireHistorySession(session).CommitFilesWithoutStats(ctx, commit)
		a.updateChanged(func() bool {
			if token != a.fileHistoryFilesToken || !a.fileHistoryOpen || a.fileHistoryPath != path {
				return false
			}
			a.fileHistoryFilesLoading = false
			if err != nil {
				a.fileHistoryFilesError = safeError(err)
				return true
			}
			a.fileHistoryFiles = files
			if len(files) == 0 {
				return true
			}
			choice := 0
			for i, file := range files {
				if file.Path == path || file.PreviousPath == path {
					choice = i
					break
				}
			}
			a.fileHistorySelectedFile = choice
			a.fileHistoryFileList.Choose(choice)
			a.fileHistoryFileList.ScrollTo(choice, s.Center)
			a.loadFileHistoryDiff(commit, files[choice], true)
			return true
		})
	}()
}

// loadFileHistoryDiff reads the diff of one file in one commit into the third
// column.
func (a *app) loadFileHistoryDiff(commit repository.Commit, file repository.CommitFile, force bool) {
	if !a.fileHistoryOpen || a.session == nil {
		return
	}
	if !force && a.fileHistoryDiffHash == commit.Hash && a.fileHistoryDiffPath == file.Path &&
		(a.fileHistoryDiffLoading || a.fileHistoryDiffError == "") {
		return
	}
	a.fileHistoryDiffState = nil
	a.fileHistoryDiffMedia = nil
	a.fileHistoryDiffPatch = ""
	a.fileHistoryDiffLoading = true
	a.fileHistoryDiffError = ""
	a.fileHistoryDiffHash = commit.Hash
	a.fileHistoryDiffPath = file.Path
	a.fileHistoryDiffToken++
	token := a.fileHistoryDiffToken
	session := a.session
	layout, wrap := a.diffLayout(), a.diffWrap
	options := a.diffOptions
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		diff, err := requireHistorySession(session).CommitFileDiff(ctx, commit, file, options)
		var state *editor.DiffState
		var media *mediaReview
		if err == nil {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, options)
			if err == nil && state == nil && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{
					Source: repository.MediaCommit, Commit: commit, CommitFile: file,
				})
			}
		}
		a.updateChanged(func() bool {
			if token != a.fileHistoryDiffToken || !a.fileHistoryOpen {
				return false
			}
			a.fileHistoryDiffLoading = false
			if err != nil {
				a.fileHistoryDiffError = safeError(err)
				return true
			}
			a.fileHistoryDiffPatch = diff.Patch
			// Bring the first change into view, as the Changes diff does,
			// so a hunk far down the file doesn't need a manual scroll.
			if state != nil && len(state.Hunks()) > 0 {
				state.GoToHunk(0)
			}
			a.fileHistoryDiffState = state
			a.fileHistoryDiffMedia = media
			return true
		})
	}()
}

// fileHistoryDrawer is the drawer listing the commits that changed a file,
// the files of the chosen commit, and the diff of the chosen file. Its outward
// edge and both inner dividers drag.
func (a *app) fileHistoryDrawer(overlayTopInset float32) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_file_history.go
}

// fileHistoryPanel is the drawer's contents: its header, then the three
// columns.
func (a *app) fileHistoryPanel() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_file_history.go
}

// fileHistoryCommitsView is the first column: the commits that changed the
// file, newest first.
func (a *app) fileHistoryCommitsView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_file_history.go
}

// fileHistoryFilesView is the second column: the files the chosen commit
// changed.
func (a *app) fileHistoryFilesView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_file_history.go
}

// fileHistoryDiffView is the third column: the diff of the chosen file in the
// chosen commit.
func (a *app) fileHistoryDiffView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_file_history.go
}

// fileHistorySubtitle names the commit whose file the drawer is showing, for
// the full-window diff's header.
func fileHistorySubtitle(commits []repository.Commit, hash string) string {
	for _, commit := range commits {
		if commit.Hash != hash {
			continue
		}
		subject := commit.ShortHash
		if commit.Subject != "" {
			subject += " · " + commit.Subject
		}
		return subject
	}
	return ""
}

// diffFileStyle colors a changed file's status letter, as the commit detail
// panes do.
func diffFileStyle(theme *ui.Theme, status string) s.Color {
	switch {
	case status == "":
		return theme.TextMuted
	case status[0] == 'A':
		return theme.Success
	case status[0] == 'D':
		return theme.Danger
	case status[0] == 'R' || status[0] == 'C':
		return theme.Accent
	default:
		return theme.Warning
	}
}

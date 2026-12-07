package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Worktrees page shows what a worktree has not committed the way a commit
// shows what it changed: the files, and the diff of the one chosen. A worktree's
// work is first made into a commit of its own (its HEAD plus everything staged,
// modified and untracked) without touching the worktree, and that commit is read
// with the readers the commit details use.

const fileTreeWorktreeScope = "worktree"

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
type worktreeChangesState struct {
	key      string
	building bool
	err      string
	token    uint64
	commit   repository.Commit

	filesHash    string
	filesLoading bool
	filesError   string
	files        []repository.CommitFile
	fileRows     []fileTreeRow
	fileList     ui.ListState
	selectedRow  int
	selected     int
	filesHeight  float32
	filesWidth   float32
	collapsed    bool

	diffHash    string
	diffPath    string
	diffPatch   string
	diffLoading bool
	diffError   string
	diffState   *editor.DiffState
	diffMedia   *mediaReview
}

func (a *app) initWorktreeChangesList() {
	state := &a.worktreeChanges
	state.selectedRow, state.selected = -1, -1
	state.filesHeight, state.filesWidth = 150, 300
	state.fileList.Selected = &state.selectedRow
	state.fileList.Key = func(row int) any { return fileTreeKey(state.fileRows, row) }
	state.fileList.Label = func(row int) string { return fileTreeLabel(state.fileRows, row) }
}

func worktreeDirty(w repository.Worktree) bool { return w.Staged+w.Modified+w.Untracked > 0 }

// worktreeChangesKey changes whenever what the worktree holds does, so the
// commit is made again after an edit.
func worktreeChangesKey(w repository.Worktree) string {
	return fmt.Sprintf("%s|%s|%d|%d|%d|%d", w.Path, w.Head, w.Staged, w.Modified, w.Untracked, w.LastCommitAt)
}

// requestWorktreeChanges makes the commit of the worktree's work, once for each
// state of it. A clean worktree has none.
func (a *app) requestWorktreeChanges(worktree repository.Worktree) {
	state := &a.worktreeChanges
	key := worktreeChangesKey(worktree)
	if state.key == key {
		return
	}
	reader, ok := a.session.(worktreeStateSession)
	state.key = key
	state.err = ""
	state.commit = repository.Commit{}
	state.filesHash, state.files, state.fileRows = "", nil, nil
	state.selectedRow, state.selected = -1, -1
	state.diffHash, state.diffPath, state.diffPatch = "", "", ""
	state.diffState, state.diffMedia, state.diffError = nil, nil, ""
	state.token++
	token := state.token
	if !worktreeDirty(worktree) || worktree.Missing {
		state.building = false
		return
	}
	if !ok {
		state.building = false
		state.err = tr("The changes of this worktree cannot be read here.")
		return
	}
	state.building = true
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		hash, err := reader.WorktreeStateCommit(ctx, worktree.Path)
		a.updateChanged(func() bool {
			if token != state.token || generation != a.generation {
				return false
			}
			state.building = false
			if err != nil {
				state.err = safeError(err)
				return a.workspaceTab == sectionWorktrees
			}
			short := hash
			if len(short) > 8 {
				short = short[:8]
			}
			state.commit = repository.Commit{
				Hash: hash, ShortHash: short, Subject: worktree.Name,
				Parents: []string{hash + "^"},
			}
			return a.workspaceTab == sectionWorktrees
		})
	}()
}

func (a *app) requestWorktreeFiles(commit repository.Commit) {
	state := &a.worktreeChanges
	if a.session == nil || state.filesHash == commit.Hash {
		return
	}
	session := a.session
	generation := a.generation
	ctx := a.repositoryWork.Context()
	state.token++
	token := state.token
	state.filesHash = commit.Hash
	state.filesLoading = true
	state.filesError = ""
	state.diffLoading = false
	state.diffError = ""
	go func() {
		defer a.recoverBackground()
		files, err := requireHistorySession(session).CommitFiles(ctx, commit)
		a.updateChanged(func() bool {
			if token != state.token {
				return false
			}
			if generation != a.generation {
				state.filesHash = ""
				state.filesLoading = false
				return a.workspaceTab == sectionWorktrees
			}
			state.filesLoading = false
			if err != nil {
				state.filesError = safeError(err)
				return a.workspaceTab == sectionWorktrees
			}
			state.files = files
			if len(files) > 0 {
				state.selected = 0
			}
			return a.workspaceTab == sectionWorktrees
		})
	}()
}

func (a *app) selectWorktreeFileRow(row int) {
	state := &a.worktreeChanges
	selectFileTreeRow(state.fileRows, row, &state.selectedRow, &state.selected)
	if state.selected >= 0 {
		return
	}
	state.token++
	state.diffHash, state.diffPath, state.diffPatch = "", "", ""
	state.diffState, state.diffMedia = nil, nil
	state.diffLoading, state.diffError = false, ""
}

func (a *app) requestWorktreeFileDiff(commit repository.Commit, file repository.CommitFile) {
	state := &a.worktreeChanges
	if a.session == nil || (state.diffHash == commit.Hash && state.diffPath == file.Path) {
		return
	}
	session := a.session
	generation := a.generation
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
			if token != state.token {
				return false
			}
			if generation != a.generation {
				state.diffHash, state.diffPath, state.diffPatch = "", "", ""
				state.diffLoading = false
				return a.workspaceTab == sectionWorktrees
			}
			state.diffLoading = false
			if err != nil {
				state.diffError = safeError(err)
				return a.workspaceTab == sectionWorktrees
			}
			state.diffPatch = diff.Patch
			state.diffState = diffState
			state.diffMedia = media
			return a.workspaceTab == sectionWorktrees
		})
	}()
}

func (a *app) worktreeChangesViewState() commitDetailViewState {
	state := &a.worktreeChanges
	return commitDetailViewState{
		scope:      fileTreeWorktreeScope,
		filesTitle: "Uncommitted files",
		message:    &commitMessageDetailState{},
		filesHash:  &state.filesHash, filesLoading: &state.filesLoading, filesError: &state.filesError,
		files: &state.files, fileRows: &state.fileRows, fileList: &state.fileList,
		selectedFileRow: &state.selectedRow, selectedFile: &state.selected,
		filesHeight: &state.filesHeight, filesWidth: &state.filesWidth, filesCollapsed: &state.collapsed,
		diffLoading: &state.diffLoading, diffError: &state.diffError, diffPath: &state.diffPath,
		diffState: &state.diffState, diffMedia: &state.diffMedia,
		requestMessage: func(repository.Commit) {},
		requestDetails: a.requestWorktreeFiles,
		requestDiff:    a.requestWorktreeFileDiff,
		selectFileRow:  a.selectWorktreeFileRow,
	}
}

// worktreeChangesPane fills the rest of the detail card with the worktree's
// uncommitted files and the diff of the one chosen.
func (a *app) worktreeChangesPane(worktree repository.Worktree) {
	state := &a.worktreeChanges
	a.requestWorktreeChanges(worktree)
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case !worktreeDirty(worktree):
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(worktreesIcon).Style(s.FontSize(22), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("No uncommitted changes")).Style(s.TextColor(s.Palette.TextMuted))
			})
		case state.building:
			loadingPane("Reading the worktree's changes", "Reading the worktree's changes…")
		case state.err != "":
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text(state.err).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
				// TODO(mygo 1.0): this handler changes state.key, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				navButton(tr("Try again")).OnClick(func() {
					state.key = ""
				})
			})
		default:
			// What shapes the diff and re-reads the changes is a different kind of
			// control from the worktree's own actions, so it has a row of its own.
			// The options sit at the left of their row and Expand at its right
			// end, where the other pages put the whole-window control.
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8)).Children(func() {
				a.diffViewOptionsWith(func() {
					iconButton("Refresh changes", "Read this worktree's changes again", refreshIcon, a.actionBusy, func() {
						// The counts come from the repository's own read, then the
						// worktree's commit is made again from what it holds now.
						state.key = ""
						a.beginRefresh()
					})
				}, false)
				ui.Spacer().Style(s.Grow(1))
				a.expandDiffButton()
			})
			view := a.worktreeChangesViewState()
			// The files are read as soon as the commit exists.
			view.requestDetails(state.commit)
			a.commitFilesAndDiff(&state.commit, view)
		}
	})
}

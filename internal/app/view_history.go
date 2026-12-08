package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) confirmCommitAction(revert bool) {
	if commit, ok := a.selectedVisibleCommit(); ok {
		a.confirmCommitActionFor(commit, revert)
	}
}

// confirmCommitActionFor asks before cherry-picking or reverting commit.
// It backs both the details-pane buttons and the history row context menu.
func (a *app) confirmCommitActionFor(commit repository.Commit, revert bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	title := "Cherry-pick Commit"
	message := trf("Cherry-pick %s onto %s?", commit.ShortHash, a.snapshot.Branch)
	detail := commit.Subject
	button := "Cherry-pick"
	if revert {
		title = "Revert Commit"
		message = trf("Create a commit that reverts %s?", commit.ShortHash)
		button = "Revert"
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      message,
		detail:       detail,
		confirmLabel: button,
		run: func() {
			message := trf("Cherry-picked %s", commit.ShortHash)
			if revert {
				message = trf("Reverted %s", commit.ShortHash)
			}
			a.beginRepositoryActionMessage(message, "",
				func(ctx context.Context, session repository.Session) error {
					if revert {
						return requireHistorySession(session).RevertCommit(ctx, commit)
					}
					return requireHistorySession(session).CherryPickCommit(ctx, commit)
				}, nil)
		},
	})
}

func (a *app) confirmAbortOperation() {
	if a.actionBusy || a.session == nil || a.snapshot.Operation == "" {
		return
	}
	operation := a.snapshot.Operation
	expected := snapshotOperationFingerprint(a.snapshot)
	a.askConfirm(confirmRequest{
		title:        "Abort Operation",
		message:      trf("Abort the current %s?", operation),
		detail:       "Git will restore the repository to its state before this operation began.",
		confirmLabel: "Abort",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Aborted the %s", operation), "",
				func(ctx context.Context, session repository.Session) error {
					return driveOperation(ctx, session, repository.OperationActionAbort, expected)
				}, nil)
		},
	})
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// commitMessageDetailState is the lazily read, read-only message of the
// selected commit. Its generation rejects an A-B-A completion even when a
// backend returns a result after its context has been cancelled.
type commitMessageDetailState struct {
	hash            string
	message         repository.CommitMessage
	loading         bool
	showLoading     bool
	reserveHeight   bool
	cachedMessages  map[string]repository.CommitMessage
	cacheGeneration uint64
	error           string
	height          float32
	heightByCommit  map[string]float32
	raw             bool
	markdown        *markdown.Options
	scroll          ui.ScrollState
	cancel          context.CancelFunc
	generation      uint64
}

func (s *commitMessageDetailState) reset() {
	s.resetSelection()
	s.cachedMessages = nil
}

func (s *commitMessageDetailState) resetSelection() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.generation++
	s.hash = ""
	s.message = repository.CommitMessage{}
	s.loading = false
	s.showLoading = false
	s.reserveHeight = false
	s.error = ""
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	s.scroll = ui.ScrollState{}
}

func (a *app) requestCommitMessage(state *commitMessageDetailState, commit repository.Commit, visible func() bool) {
	if a.session == nil || state.hash == commit.Hash {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	reserveHeight := state.reserveHeight || state.message.Description != ""
	state.resetSelection()
	if state.cacheGeneration != repositoryGeneration {
		state.cachedMessages = nil
		state.cacheGeneration = repositoryGeneration
	}
	state.hash = commit.Hash
	if cached, ok := state.cachedMessages[commit.Hash]; ok {
		state.message = cached
		return
	}
	requestGeneration := state.generation
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state.cancel = cancel
	state.loading = true
	state.reserveHeight = reserveHeight

	// Fast reads render directly. Slow reads still get feedback for the
	// currently selected commit.
	timer := time.AfterFunc(200*time.Millisecond, func() {
		a.updateChanged(func() bool {
			if ctx.Err() != nil || state.generation != requestGeneration || !state.loading {
				return false
			}
			state.showLoading = true
			return visible()
		})
	})
	go func() {
		defer a.recoverBackground()
		defer cancel()
		defer timer.Stop()
		message, err := requireHistorySession(session).CommitMessage(ctx, commit)
		a.updateChanged(func() bool {
			if requestGeneration != state.generation || state.hash != commit.Hash {
				return false
			}
			state.cancel = nil
			state.loading = false
			state.showLoading = false
			state.reserveHeight = false
			if repositoryGeneration != a.generation {
				// An action rewrote the repository. Drop the key so the next
				// frame reads the selected commit again.
				state.hash = ""
				state.message = repository.CommitMessage{}
				return visible()
			}
			if err != nil {
				state.error = safeError(err)
				return visible()
			}
			state.message = message
			if state.cachedMessages == nil || len(state.cachedMessages) >= 128 {
				state.cachedMessages = make(map[string]repository.CommitMessage)
			}
			state.cachedMessages[commit.Hash] = message
			return visible()
		})
	}()
}

func (a *app) requestHistoryCommitMessage(commit repository.Commit) {
	a.requestCommitMessage(&a.commitDetailMessage, commit, a.commitDetailsVisible)
}

// resetCommitDetails drops what the commit detail pane read, so the next
// frame reads the chosen commit again after an action changed it.
func (a *app) resetCommitDetails() {
	a.commitDetailMessage.reset()
	a.historyDiffTarget = nil
	if a.cancelCommitFiles != nil {
		a.cancelCommitFiles()
		a.cancelCommitFiles = nil
	}
	if a.cancelCommitDiff != nil {
		a.cancelCommitDiff()
		a.cancelCommitDiff = nil
	}
	a.commitFilesGeneration++
	a.commitDiffGeneration++
	a.commitFilesHash = ""
	a.commitFiles = nil
	a.commitFilesLoading = false
	a.commitFilesError = ""
	a.selectedCommitFileRow = -1
	a.selectedCommitFile = -1
	a.commitDiffHash = ""
	a.commitDiffPath = ""
	a.commitDiffPatch = ""
	a.commitDiffState = nil
	a.commitDiffMedia = nil
	a.commitDiffLoading = false
	a.commitDiffError = ""
}

// commitDetailsVisible reports whether the shared commit file/diff model is
// on screen. Results still publish while another section is active, but only
// these sections need a frame for that publication.
func (a *app) commitDetailsVisible() bool {
	return isCommitSection(a.workspaceTab) || a.workspaceTab == sectionReflog || a.workspaceTab == sectionTags
}

// requestCommitDetails lists the files commit changed, unless the pane
// already holds them. It is asked for while the pane draws, so a read that an
// action dropped, or a newer choice replaced, starts again on the next frame
// rather than leaving the pane loading forever.
func (a *app) requestCommitDetails(commit repository.Commit) {
	if a.session == nil || a.commitFilesHash == commit.Hash {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	if a.cancelCommitFiles != nil {
		a.cancelCommitFiles()
	}
	if a.cancelCommitDiff != nil {
		a.cancelCommitDiff()
		a.cancelCommitDiff = nil
		// A quick return to this file needs to start the canceled read again.
		a.commitDiffHash = ""
	}
	a.commitFilesGeneration++
	a.commitDiffGeneration++
	requestGeneration := a.commitFilesGeneration
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.cancelCommitFiles = cancel
	a.commitFilesHash = commit.Hash
	a.commitFilesLoading = true
	a.commitFilesError = ""
	// The current details remain on screen until the next ones are ready.
	// In particular, do not flash a blank file list and diff between two
	// commits whose contents are both already painted.
	a.commitDiffLoading = false
	a.commitDiffError = ""

	go func() {
		defer a.recoverBackground()
		defer cancel()
		files, err := requireHistorySession(session).CommitFiles(ctx, commit)
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation {
				// An action rewrote the repository: drop the request so
				// the next frame reads the commit again.
				if requestGeneration == a.commitFilesGeneration && a.commitFilesHash == commit.Hash {
					a.cancelCommitFiles = nil
					a.commitFilesHash = ""
					a.commitFilesLoading = false
					return a.commitDetailsVisible()
				}
				return false
			}
			if requestGeneration != a.commitFilesGeneration || a.commitFilesHash != commit.Hash {
				return false
			}
			a.cancelCommitFiles = nil
			a.commitFilesLoading = false
			if err != nil {
				a.commitFilesError = safeError(err)
				return a.commitDetailsVisible()
			}
			a.commitFiles = files
			if len(files) == 0 {
				a.historyDiffTarget = nil
				// Nothing changed against the first parent (a merge whose result
				// equals it): the previous commit's diff must not stay behind.
				a.clearCommitDiff()
				a.selectedCommitFileRow = -1
				a.selectedCommitFile = -1
				return a.commitDetailsVisible()
			}
			a.selectedCommitFile = 0
			if target := a.historyDiffTarget; target != nil && target.hash == commit.Hash {
				matched := false
				for index, file := range files {
					if file.Path != target.path {
						continue
					}
					a.selectedCommitFile = index
					matched = true
					// Keep the requested file visible when its parent directories
					// were folded by an earlier commit.
					if a.fileTreeCollapsed == nil {
						a.fileTreeCollapsed = make(map[string]bool)
					}
					for _, directory := range fileTreeDirectories([]string{file.Path}) {
						a.fileTreeCollapsed[fileTreeCollapseKey(fileTreeCommitScope, directory)] = false
					}
					break
				}
				if !matched {
					a.historyDiffTarget = nil
				}
			}
			return a.commitDetailsVisible()
		})
	}()
}

// requestCommitFileDiff reads the diff of the file chosen in commit, unless
// it is already the one the pane shows.
func (a *app) requestCommitFileDiff(commit repository.Commit, file repository.CommitFile) {
	if target := a.historyDiffTarget; target != nil && (target.hash != commit.Hash || target.path != file.Path) {
		a.historyDiffTarget = nil
	}
	if a.session == nil || (a.commitDiffHash == commit.Hash && a.commitDiffPath == file.Path &&
		a.commitDiffOptions == a.diffOptions) {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	if a.cancelCommitDiff != nil {
		a.cancelCommitDiff()
	}
	a.commitDiffGeneration++
	requestGeneration := a.commitDiffGeneration
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.cancelCommitDiff = cancel
	a.stopLineSelection()
	a.commitDiffHash = commit.Hash
	a.commitDiffPath = file.Path
	a.commitDiffOptions = a.diffOptions
	a.commitDiffLoading = true
	a.commitDiffError = ""
	// Retain the previous diff until this request can replace it: progress
	// belongs beside content, not in place of the whole viewer.

	layout, wrap := a.diffLayout(), a.diffWrap
	options := a.diffOptions
	customPatchSelection := isCommitSection(a.workspaceTab)
	go func() {
		defer a.recoverBackground()
		defer cancel()
		diff, err := requireHistorySession(session).CommitFileDiff(ctx, commit, file, options)
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		var state *editor.DiffState
		var media *mediaReview
		if err == nil {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, options)
			if err == nil && state != nil && customPatchSelection {
				state.LineSelection = true
				state.OnLineSelection = func(clicked editor.DiffLineRange) {
					a.extendLineSelection(state, clicked)
				}
			}
			if err == nil && state == nil && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{
					Source: repository.MediaCommit, Commit: commit, CommitFile: file,
				})
			}
		}
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation {
				if requestGeneration == a.commitDiffGeneration && a.commitDiffHash == commit.Hash && a.commitDiffPath == file.Path &&
					a.commitDiffOptions == options {
					a.cancelCommitDiff = nil
					a.commitDiffHash = ""
					a.commitDiffPath = ""
					a.commitDiffPatch = ""
					a.commitDiffLoading = false
					return a.commitDetailsVisible()
				}
				return false
			}
			if requestGeneration != a.commitDiffGeneration || a.commitDiffHash != commit.Hash || a.commitDiffPath != file.Path ||
				a.commitDiffOptions != options {
				return false
			}
			a.cancelCommitDiff = nil
			a.commitDiffLoading = false
			if err != nil {
				a.commitDiffError = safeError(err)
				return a.commitDetailsVisible()
			}
			a.commitDiffPatch = diff.Patch
			a.noteFileLines(commit.Hash, &a.commitFiles, file.Path, diff.Patch)
			a.commitDiffState = state
			a.commitDiffMedia = media
			if target := a.historyDiffTarget; target != nil && target.hash == commit.Hash && target.path == file.Path && state == nil {
				a.historyDiffTarget = nil
			}
			return a.commitDetailsVisible()
		})
	}()
}

// requestMoreCommits reads the page of commits after those the list shows.
// History and the Graph call it while they draw, when the list reaches its
// end, so a long history pages in rather than stopping at the snapshot page.
func (a *app) requestMoreCommits() {
	if isCommitSection(a.workspaceTab) && a.commitQueryFor(a.workspaceTab).narrows() {
		a.requestMoreFilteredCommits(a.workspaceTab)
		return
	}
	if a.session == nil || a.commitsLoading || !a.commitsMore {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	a.commitsToken++
	token := a.commitsToken
	a.commitsLoading = true
	a.commitsError = ""
	skip := len(a.snapshot.Commits)
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		commits, err := requireHistorySession(session).RecentCommits(ctx, repository.SnapshotCommitLimit, skip)
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation || token != a.commitsToken {
				return false
			}
			a.commitsLoading = false
			if err != nil {
				a.commitsError = safeError(err)
				return isCommitSection(a.workspaceTab)
			}
			a.commitsMore = len(commits) == repository.SnapshotCommitLimit
			a.snapshot.Commits = append(a.snapshot.Commits, commits...)
			return isCommitSection(a.workspaceTab)
		})
	}()
}

// commitListFooter says whether older commits remain, and reports the read of
// them, under the commit list History and the Graph share.
func (a *app) commitListFooter() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// filteredCommitFooter says whether more matches remain below a narrowed
// commit list, and reports the read of them. The list is History's or the
// Graph's, whichever the user is on.
func (a *app) filteredCommitFooter(theme *ui.Theme, target int, query *commitQuery) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

func (a *app) historyView() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// historyListHeader keeps the title, match count and controls on the first
// line. The applied filter, including a long branch name, gets the second.
func (a *app) historyListHeader() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// commitEmptyView explains an empty commit list: a filter with no matches, a
// read still running, a failed read, or a repository without commits. target
// names the page, History or the Graph, so the clear and retry controls act on
// the filter that emptied it.
func (a *app) commitEmptyView(theme *ui.Theme, target int) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// commitDetailPane is the chosen History or Graph commit. The card itself is
// also used by Reflog, whose entries name commits but offer different actions.
func (a *app) commitDetailPane() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// commitDetailCard renders one commit's metadata, changed files, and selected
// file diff. Keeping the data source outside the card lets History, Graph and
// Reflog share the useful detail view without making their list selections
// alias one another.
func (a *app) selectCommitFileRow(row int) {
	selectFileTreeRow(a.commitFileRows, row, &a.selectedCommitFileRow, &a.selectedCommitFile)
	if a.selectedCommitFile >= 0 {
		return
	}
	// A directory has no diff.
	a.clearCommitDiff()
}

// clearCommitDiff cancels and versions the old diff request, so even a
// non-cooperative reader cannot repaint or populate the pane later, and drops
// the diff on screen. A commit with no files, or a folder row, shows none.
func (a *app) clearCommitDiff() {
	if a.cancelCommitDiff != nil {
		a.cancelCommitDiff()
		a.cancelCommitDiff = nil
	}
	a.commitDiffGeneration++
	a.commitDiffHash = ""
	a.commitDiffPath = ""
	a.commitDiffPatch = ""
	a.commitDiffState = nil
	a.commitDiffMedia = nil
	a.commitDiffLoading = false
	a.commitDiffError = ""
}

const (
	commitDetailsLeftRight = iota
	commitDetailsTopBottom
	commitDetailsPaneGap float32 = 12
)

// commitDetailsLayoutControl switches the changed files and their diff between
// side-by-side and stacked panes. The two icons stay visible together so the
// current choice is clear without opening a menu.
func (a *app) commitDetailsLayoutControl() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// commitDetailsSplit keeps independent divider positions for the two layouts,
// so trying one never loses the size the user chose in the other. Each pane
// leaves half the visual gap beside the divider, keeping the draggable line
// centered in open space instead of pressed against either pane's content.
func (a *app) commitDetailsSplit(first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
	return *new(ui.Element)
}

// commitDetailsSplitWith shares the layout while keeping each data source's
// divider and collapse state independent.
func (a *app) commitDetailsSplitWith(width, height *float32, collapsed *bool,
	first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
	return *new(ui.Element)
}

// commitDetailsMinSideBySide is the narrowest pane that still holds a file list
// and a diff side by side with their controls.
const commitDetailsMinSideBySide = float32(420)

// commitDetailViewState binds the shared commit-detail renderer to one data
// source. Keeping these as pointers preserves History and Branches' separate
// selections, async reads, keyboard identities, and pane sizes.
type commitDetailViewState struct {
	scope           string
	message         *commitMessageDetailState
	requestMessage  func(repository.Commit)
	filesHash       *string
	filesLoading    *bool
	filesError      *string
	files           *[]repository.CommitFile
	fileRows        *[]fileTreeRow
	fileList        *listState
	selectedFileRow *int
	selectedFile    *int
	filesHeight     *float32
	filesWidth      *float32
	filesCollapsed  *bool
	diffLoading     *bool
	diffError       *string
	diffPath        *string
	diffState       **editor.DiffState
	diffMedia       **mediaReview
	requestDetails  func(repository.Commit)
	requestDiff     func(repository.Commit, repository.CommitFile)
	selectFileRow   func(int)
	// filesTitle heads the file list; empty reads "Commit files".
	filesTitle string
	// fileMenu, when set, replaces the right-click menu of a file row, and
	// fileActions adds icon buttons to a row on the pointer's row or the chosen
	// one. The Stash page uses both for applying and discarding one saved file.
	fileMenu    func(m *ui.Menu, commit repository.Commit, file repository.CommitFile, services uiServices)
	fileActions func(commit repository.Commit, file repository.CommitFile)
}

func (a *app) historyCommitDetailViewState() commitDetailViewState {
	return commitDetailViewState{
		scope:          fileTreeCommitScope,
		message:        &a.commitDetailMessage,
		requestMessage: a.requestHistoryCommitMessage,
		filesHash:      &a.commitFilesHash, filesLoading: &a.commitFilesLoading, filesError: &a.commitFilesError,
		files: &a.commitFiles, fileRows: &a.commitFileRows, fileList: &a.commitFileList,
		selectedFileRow: &a.selectedCommitFileRow, selectedFile: &a.selectedCommitFile,
		filesHeight: &a.commitFilesHeight, filesWidth: &a.commitFilesWidth, filesCollapsed: &a.commitFilesCollapsed,
		diffLoading: &a.commitDiffLoading, diffError: &a.commitDiffError, diffPath: &a.commitDiffPath,
		diffState: &a.commitDiffState, diffMedia: &a.commitDiffMedia,
		requestDetails: a.requestCommitDetails, requestDiff: a.requestCommitFileDiff,
		selectFileRow: a.selectCommitFileRow,
	}
}

func (a *app) commitDetailCard(commit *repository.Commit, emptyLabel string,
	actionIcons func(repository.Commit)) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

const commitMessageDefaultHeight = float32(120)

// commitMessageBody shows the message read-only. When a body is present,
// commitDetailBody places this view above a draggable middle divider.
func (a *app) commitMessageBody(commit repository.Commit, state commitDetailViewState) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// commitMessageBodyWithScrollState accepts a distinct widget state when the
// normal details and fullscreen details are mounted together. A nil state
// keeps scrolling in the element's own identity instead of sharing a Handle.
func (a *app) commitMessageBodyWithScrollState(commit repository.Commit, state commitDetailViewState, scrollState *ui.ScrollState) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// commitDetailBody is the one presentation used by History, Graph, Reflog,
// and Branches. Data loading and commit actions remain specific to the caller.
func (a *app) commitDetailBody(commit *repository.Commit, emptyLabel string,
	actionIcons func(repository.Commit), state commitDetailViewState) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// commitDetailMetadataBody reuses the commit metadata and Markdown body
// without duplicating the files/diff that the fullscreen diff already owns.
func (a *app) commitDetailMetadataBody(commit *repository.Commit, state commitDetailViewState, scrollState *ui.ScrollState) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// commitDetailBodyWithOptions optionally restricts the shared renderer to
// metadata and message content for the expandable full-window detail pane.
func (a *app) commitDetailBodyWithOptions(commit *repository.Commit, emptyLabel string,
	actionIcons func(repository.Commit), state commitDetailViewState, metadataOnly bool, scrollState *ui.ScrollState) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// commitFilesAndDiff is the changed files of a commit beside the diff of the one
// chosen, on the sash the user drags. The commit details and the Worktrees page
// both draw their changes with it.
func (a *app) commitFilesAndDiff(commit *repository.Commit, state commitDetailViewState) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

// emptyCommitNotice says why a commit lists no files. A merge is compared with
// its first parent, so one whose result equals it kept nothing from the other
// parents; that is a finding about the merge, not a failed read.
func emptyCommitNotice(commit repository.Commit) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

func internalRecoveryMetadataNotice() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

func shortParentHash(hash string) string {
	return hash[:min(len(hash), 7)]
}

// commitInfoToggle folds or unfolds the author, time and description of the
// commit shown in the detail pane.
func (a *app) commitInfoToggle() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_history.go
}

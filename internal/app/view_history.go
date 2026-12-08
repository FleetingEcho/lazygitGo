package app

import (
	"cmp"
	"strings"

	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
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
	c := ui.Current()
	theme := c.Theme()
	if isCommitSection(a.workspaceTab) {
		if query := a.commitQueryFor(a.workspaceTab); query.narrows() {
			a.filteredCommitFooter(theme, a.workspaceTab, query)
			return
		}
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case a.commitsLoading:
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Spinner().Label(tr("Loading older commits"))
			ui.Text(tr("Loading older commits…")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
		})
	case a.commitsError != "":
		ui.Column().Style(style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(tr("Could not load older commits.")).Style(style.TextColor(style.Palette.Danger), style.FontSize(theme.FontSize-1), style.Grow(1))
				// TODO(mygo 1.0): this handler changes a.commitsError, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				navButton(tr("Retry")).OnClick(func() {
					a.commitsError = ""
					a.requestMoreCommits()
				})
			})
			ui.Text(a.commitsError).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-2), style.SingleLine(true)).Tooltip(a.commitsError)
		})
	case !a.commitsMore:
		ui.Text(tr("Beginning of history")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
	}
}

// filteredCommitFooter says whether more matches remain below a narrowed
// commit list, and reports the read of them. The list is History's or the
// Graph's, whichever the user is on.
func (a *app) filteredCommitFooter(theme *ui.Theme, target int, query *commitQuery) {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case query.loading:
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Spinner().Label(tr("Loading older matches"))
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Loading older matches…")).Style(style.TextColor(theme.TextMuted), style.FontSize(theme.FontSize-1))
		})
	case query.err != "":
		ui.Column().Style(style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(tr("Could not load older matches.")).Style(style.TextColor(theme.Danger), style.FontSize(theme.FontSize-1), style.Grow(1))
				// TODO(mygo 1.0): this handler changes query.err, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				navButton(tr("Retry")).OnClick(func() {
					query.err = ""
					a.requestMoreFilteredCommits(target)
				})
			})
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(query.err).Style(style.TextColor(theme.TextMuted), style.FontSize(theme.FontSize-2), style.SingleLine(true)).Tooltip(query.err)
		})
	case !query.more:
		// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(tr("Every matching commit is shown")).Style(style.TextColor(theme.TextMuted), style.FontSize(theme.FontSize-1))
	}
}

func (a *app) historyView() {
	c := ui.Current()
	theme := c.Theme()
	a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionHistory],
		"Expand list pane", func() {
			islandCard(ui.Column().Style(style.Grow(1), style.Gap(8), style.Padding(12))).Children(func() {
				a.historyListHeader()
				a.commitSelectionBar()
				commits := a.visibleCommits()
				if len(commits) == 0 {
					a.commitEmptyView(theme, sectionHistory)
					return
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.historyFilter.err != "" {
					ui.Text(a.historyFilter.err).Style(style.TextColor(style.Palette.Danger), style.SingleLine(true)).
						Tooltip(a.historyFilter.err)
				}
				// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
				a.commitListElement(commits).Style(style.Grow(1)).Rows(func(row ui.ListRow) {
					commit := commits[row.Index]
					services := row.Context.Services()
					rowElement := ui.Row(row.Context).Style(style.Gap(8), style.Align(style.Center), style.Padding(7, 8+scrollbarGutter(theme), 7, 8))
					if a.markedBaseCommit.Hash != "" && a.markedBaseCommit.Hash == commit.Hash {
						// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						rowElement.Background(style.Palette.Warning.Alpha(0.12)).Border(1, style.Palette.Warning.Alpha(0.55)).Radius(theme.Radius)
					}
					rowElement.Children(func() {
						a.commitSelectionCheckbox(row.Context, commit)
						a.authorAvatar(row.Context, commit, 18)
						ui.Column(row.Context).Style(style.Gap(2), style.Grow(1)).Children(func() {
							ui.Text(row.Context, commit.Subject).Style(style.SingleLine(true), style.Grow(1))
							ui.Row(row.Context).Style(style.Gap(8)).Children(func() {
								ui.Text(row.Context, commit.ShortHash).Style(style.TextColor(secondaryRowColor(theme, row)), style.SingleLine(true))
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if a.markedBaseCommit.Hash != "" && a.markedBaseCommit.Hash == commit.Hash {
									ui.Badge(row.Context, tr("Rebase base"))
								}
								ui.Text(row.Context, commit.AuthorName).Style(style.TextColor(secondaryRowColor(theme, row)), style.SingleLine(true))
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if rel := relTime(commit.UnixTimestamp); rel != "" {
									ui.Text(row.Context, rel).Style(style.TextColor(secondaryRowColor(theme, row)), style.SingleLine(true))
								}
							})
						})
						a.commitDiffStatBlocks(row.Context, commit)
					})
					// TODO(mygo 1.0): RowClicked() is gone: use the collection's OnActivate or a row's OnClick
					// TODO(mygo 1.0): RowDoubleClicked is gone: the collection's .OnActivate(func(item T) { … }) runs on a double click and on Enter
					if a.commitSelectionMode && (rowElement.RowClicked() || rowElement.RowDoubleClicked()) {
						a.toggleCommitForBatch(commit)
					}
					rowElement.ObserveInput(a.rightClickChooses(func() { a.selectedCommit = row.Index })).
						PopoverMenu(func(m *ui.Menu) {
							a.selectedCommit = row.Index
							a.commitRowMenu(m, commit, services)
						})
				})
				a.commitListFooter()
			})
		}, func() {
			a.commitDetailPane()
		})
}

// historyListHeader keeps the title, match count and controls on the first
// line. The applied filter, including a long branch name, gets the second.
func (a *app) historyListHeader() {
	// History opens on the branch checked out, and follows a checkout while
	// it holds that default. Keeping it here reads it as the pane draws.
	a.keepCommitFilterDefault(sectionHistory)
	filtered := a.historyFilter.narrows()
	ui.Column().Style(style.Gap(6)).Children(func() {
		header := ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(8))
		need := commitHeaderRoomyWidth
		if filtered {
			need += 32 // the button that clears the filter is one more
		}
		roomy := a.headerHasRoom(header, need)
		header.Children(func() {
			paneTitle(historyIcon, "Commits")
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if filtered {
				if a.historyFilter.loading {
					ui.Spinner().Label(tr("Searching commits"))
				} else if a.historyFilter.err == "" {
					commitCountBadge(len(a.historyFilter.matches), a.historyFilter.more)
				}
			}
			ui.Spacer().Style(style.Grow(1))
			a.commitRefreshButton()
			if roomy {
				commitHeaderButton("Open Rebase TODO", "Start or inspect a real Git rebase plan", rebaseIcon, a.openRebaseWorkspace)
			}
			if roomy || a.commitSelectionMode {
				a.commitSelectionModeButton()
			}
			if roomy && a.historyChangesAvailable() {
				commitHeaderButton(historyChangesLabel, "Find text added or removed in commit history", fileCodeIcon, func() {
					a.openHistoryChanges(nil)
				})
			}
			commitFilterButton("Search and filter the commit list", filtered, func() {
				a.openCommitFilter(sectionHistory)
			})
			if filtered {
				clearFilterButton("Clear every filter and show all commits", func() {
					a.clearCommitFilter(sectionHistory)
				})
			}
			paneCollapseButton(&a.workspacePaneCollapsed[sectionHistory], "Collapse list pane")
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if filtered {
			ui.Row().Children(func() {
				ui.Badge(commitFilterSummary(a.historyFilter.applied))
			})
		} else if !a.historyFilter.defaulted && !a.historyFilter.pending && a.snapshot.Branch != "" {
			// Clearing the filter drops the default of the checked-out branch:
			// the list is every branch's commits, and the page says so.
			ui.Row().Children(func() {
				ui.Badge(tr("All branches")).Tooltip(tr("Showing the commits of every branch. Filter by branch to narrow the list."))
			})
		}
	})
}

// commitEmptyView explains an empty commit list: a filter with no matches, a
// read still running, a failed read, or a repository without commits. target
// names the page, History or the Graph, so the clear and retry controls act on
// the filter that emptied it.
func (a *app) commitEmptyView(theme *ui.Theme, target int) {
	if a.repositoryDetailsLoading {
		// A progressive core has no commits until its deferred history lands.
		// That is a loading state, not an empty repository.
		loadingPane("Loading commits", "Reading the branch's history…")
		return
	}
	query := a.commitQueryFor(target)
	filtered := query.narrows()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case filtered && query.loading:
		loadingPane("Searching commits", "Searching commits…")
	case filtered && query.err != "":
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(24)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(filterIcon).Style(style.FontSize(24), style.TextColor(theme.Danger))
			ui.Text(tr("The filter could not read the commits.")).Style(style.FontWeight(style.Bold), style.TextAlign(style.Center))
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(query.err).Style(style.TextColor(theme.TextMuted), style.TextAlign(style.Center))
			// TODO(mygo 1.0): this handler changes query.err, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			navPrimaryButton(tr("Try again")).OnClick(func() {
				query.err = ""
				a.runCommitFilter(target, "")
			})
		})
	case filtered:
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(24)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(filterIcon).Style(style.FontSize(24), style.TextColor(theme.TextMuted))
			ui.Text(tr("No commits match the filter.")).Style(style.FontWeight(style.Bold), style.TextAlign(style.Center))
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Clear the filter to see every commit again.")).
				Style(style.TextColor(theme.TextMuted), style.TextAlign(style.Center))
			navButton(tr("Clear filters")).OnClick(func() {
				a.clearCommitFilter(target)
			})
		})
	default:
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("No commits yet")).Style(style.TextColor(theme.TextMuted))
		})
	}
}

// commitDetailPane is the chosen History or Graph commit. The card itself is
// also used by Reflog, whose entries name commits but offer different actions.
func (a *app) commitDetailPane() {
	commits := a.visibleCommits()
	if a.selectedCommit < 0 || a.selectedCommit >= len(commits) {
		a.commitDetailCard(nil, "Select a commit", nil)
		return
	}
	commit := commits[a.selectedCommit]
	a.commitDetailCard(&commit, "Select a commit", func(commit repository.Commit) {
		a.commitActionIcons(commit)
	})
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
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): ui.SegmentedBase takes a signal in 1.0, not a pointer: keep a.commitDetailsLayout in a *ui.Signal and pass it
	parts := ui.SegmentedBase(&a.commitDetailsLayout)
	recordedInput(parts.Group)
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
	track := parts.Group.AlignItems(style.Center).Padding(2).Gap(2).
		Radius(theme.Radius).Background(style.Palette.Surface).Border(1, style.Palette.Border).
		Label(tr("Commit details layout"))
	track.Children(func() {
		options := []struct {
			label string
			icon  *ui.SVG
		}{
			{label: "Switch layout (Left/Right)", icon: splitIcon},
			{label: "Switch layout (Top/Bottom)", icon: diffUnifiedIcon},
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, option := range options {
			chosen := i == a.commitDetailsLayout
			// TODO(mygo 1.0): .Segment() takes no index in 1.0: the first call makes segment 0, the next segment 1, so call it in their order (it was i)
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
			segment := parts.Segment().Size(26, 22).Padding(0).Center().
				Radius(max(theme.Radius-2, 0)).Border(1, style.Palette.Border.Alpha(0)).
				Label(tr(option.label)).Tooltip(tr(option.label))
			switch {
			case chosen:
				segment.Background(style.Palette.Accent.Alpha(0.14)).TextColor(style.Palette.Accent).
					Border(1, style.Palette.Accent.Alpha(0.55))
			case segment.Hovered():
				segment.Background(style.Palette.SurfaceHover)
			}
			segment.Children(func() {
				ui.Icon(option.icon).Style(style.FontSize(14))
			})
		}
	})
	if track.Changed() {
		a.settings.CommitDetailsLayout = a.commitDetailsLayout
		a.saveSettings()
	}
}

// commitDetailsSplit keeps independent divider positions for the two layouts,
// so trying one never loses the size the user chose in the other. Each pane
// leaves half the visual gap beside the divider, keeping the draggable line
// centered in open space instead of pressed against either pane's content.
func (a *app) commitDetailsSplit(first, second func()) ui.Element {
	return a.commitDetailsSplitWith(&a.commitFilesWidth, &a.commitFilesHeight,
		&a.commitFilesCollapsed, first, second)
}

// commitDetailsSplitWith shares the layout while keeping each data source's
// divider and collapse state independent.
func (a *app) commitDetailsSplitWith(width, height *float32, collapsed *bool,
	first, second func()) ui.Element {
	// A pane too narrow for the files beside the diff stacks them instead, so
	// the file list keeps its search and collapse controls whatever layout is
	// chosen. The width read is the previous frame's, kept per pane.
	vertical := a.commitDetailsLayout == commitDetailsTopBottom || a.commitDetailsNarrow[width]
	withDividerSpace := func(before bool, content func()) func() {
		return func() {
			pane := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
			inset := commitDetailsPaneGap / 2
			switch {
			case vertical && before:
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				pane.Padding(0, 0, inset, 0)
			case vertical:
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				pane.Padding(inset, 0, 0, 0)
			case before:
				// TODO(mygo 1.0): .PaddingEnd is an attribute now: put s.PaddingEnd(…) in the element's Style, given a signal or a function of the state
				pane.PaddingEnd(inset)
			default:
				// TODO(mygo 1.0): .PaddingStart is an attribute now: put s.PaddingStart(…) in the element's Style, given a signal or a function of the state
				pane.PaddingStart(inset)
			}
			pane.Children(content)
		}
	}
	first = withDividerSpace(true, first)
	second = withDividerSpace(false, second)
	host := ui.Box().Style(style.Grow(1))
	host.Children(func() {
		if vertical {
			collapsiblePaneSplitVertical(height, collapsed,
				"Expand changed files", first, second)
			return
		}
		collapsiblePaneSplitNested(width, collapsed,
			"Expand changed files", first, second)
	})
	if w := host.Bounds().W; w > 0 {
		if a.commitDetailsNarrow == nil {
			a.commitDetailsNarrow = map[*float32]bool{}
		}
		// A hysteresis band keeps the layout from flipping at the threshold.
		switch {
		case w < commitDetailsMinSideBySide:
			a.commitDetailsNarrow[width] = true
		case w > commitDetailsMinSideBySide+40:
			a.commitDetailsNarrow[width] = false
		}
	}
	return host
}

// commitDetailsMinSideBySide is the narrowest pane that still holds a file list
// and a diff side by side with their controls.
const commitDetailsMinSideBySide = float32(420)

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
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
	fileList        *ui.ListState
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
	fileMenu    func(m *ui.Menu, commit repository.Commit, file repository.CommitFile, services ui.Services)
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
	islandCard(ui.Column().Style(style.Grow(1), style.Gap(10), style.Padding(16))).Children(func() {
		a.commitDetailBody(commit, emptyLabel, actionIcons, a.historyCommitDetailViewState())
	})
}

const commitMessageDefaultHeight = float32(120)

// commitMessageBody shows the message read-only. When a body is present,
// commitDetailBody places this view above a draggable middle divider.
func (a *app) commitMessageBody(commit repository.Commit, state commitDetailViewState) {
	a.commitMessageBodyWithScrollState(commit, state, &state.message.scroll)
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// commitMessageBodyWithScrollState accepts a distinct widget state when the
// normal details and fullscreen details are mounted together. A nil state
// keeps scrolling in the element's own identity instead of sharing a Handle.
func (a *app) commitMessageBodyWithScrollState(commit repository.Commit, state commitDetailViewState, scrollState *ui.ScrollState) {
	_ = a.preferredCommitDescriptionHeight(commit, state, scrollState)
}

// commitDetailBody is the one presentation used by History, Graph, Reflog,
// and Branches. Data loading and commit actions remain specific to the caller.
func (a *app) commitDetailBody(commit *repository.Commit, emptyLabel string,
	actionIcons func(repository.Commit), state commitDetailViewState) {
	a.commitDetailBodyWithOptions(commit, emptyLabel, actionIcons, state, false, nil)
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// commitDetailMetadataBody reuses the commit metadata and Markdown body
// without duplicating the files/diff that the fullscreen diff already owns.
func (a *app) commitDetailMetadataBody(commit *repository.Commit, state commitDetailViewState, scrollState *ui.ScrollState) {
	a.commitDetailBodyWithOptions(commit, "Select a commit", nil, state, true, scrollState)
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// commitDetailBodyWithOptions optionally restricts the shared renderer to
// metadata and message content for the expandable full-window detail pane.
func (a *app) commitDetailBodyWithOptions(commit *repository.Commit, emptyLabel string,
	actionIcons func(repository.Commit), state commitDetailViewState, metadataOnly bool, scrollState *ui.ScrollState) {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if commit == nil {
		a.emptyRegion("empty-commit-details", tr(emptyLabel), ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center))).Children(func() {
			ui.Text(tr(emptyLabel)).Style(style.TextColor(style.Palette.TextMuted))
		})
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
		title := ui.Text(commit.Subject).Style(style.FontSize(18), style.FontWeight(style.Bold), style.SingleLine(true), style.Grow(1), style.MinWidth(0)).Tooltip(commit.Subject)

		// The title is text worth taking: a double click copies it.
		// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
		if title.DoubleClicked() {
			// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
			a.notifyCopied(c.Services(), "title", commit.Subject)
		}
		if !metadataOnly {
			if a.workspaceTab == sectionCompare {
				a.compareDetailMaxButton()
			} else {
				a.expandDiffButton()
			}
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if actionIcons != nil {
		a.keyboardBar("actions", ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(4), style.Wrap(true)), func() { actionIcons(*commit) })
	}
	if !metadataOnly {
		a.diffViewOptionsWith(a.commitDetailsLayoutControl, false)
		a.customPatchBar()
	}
	copyLabel := "Copy commit hash"
	if a.workspaceTab == sectionReflog {
		copyLabel = "Copy reflog commit hash"
	}
	// The author, the time and the description can be folded away, so the files
	// and the diff below get the room; the choice is kept between runs.
	folded := !metadataOnly && a.settings.CommitInfoCollapsed && !commit.IsInternalRecoveryMetadata()
	if metadataOnly {
		a.commitHashRow(*commit, copyLabel)
	} else {
		a.commitHashRowWith(*commit, copyLabel, func() { a.commitInfoToggle() })
	}
	if folded {
		state.requestDetails(*commit)
		a.commitFilesAndDiff(commit, state)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if commit.AuthorName != "" || commit.AuthorEmail != "" {
		// The Co-authored-by lines of the message follow the author, on the
		// same line while they fit. They are known once the message is read.
		var coAuthors []coAuthor
		if m := state.message; m.hash == commit.Hash && !m.loading && m.error == "" {
			coAuthors = commitCoAuthors(m.message.Description)
		}
		person := func(avatar repository.Commit, label, tooltip string) {
			ui.Row().Style(style.MinWidth(0), style.MaxWidth(style.Percent(100)), style.Align(style.Center), style.Gap(8)).Children(func() {
				a.authorAvatar(avatar, 24)
				ui.Text(label).Style(style.SingleLine(true), style.MinWidth(0)).Tooltip(tooltip)
			})
		}
		ui.Row().Style(style.MinWidth(0), style.MaxWidth(style.Percent(100)), style.Align(style.Center), style.Gap(10), style.Wrap(true)).Children(func() {
			switch {
			case commit.AuthorName == "":
				person(*commit, commit.AuthorEmail, commit.AuthorEmail)
			case commit.AuthorEmail == "":
				person(*commit, commit.AuthorName, commit.AuthorName)
			default:
				who := fmt.Sprintf("%s <%s>", commit.AuthorName, commit.AuthorEmail)
				person(*commit, who, who)
			}
			for _, other := range coAuthors {
				person(repository.Commit{Hash: commit.Hash, AuthorName: other.Name, AuthorEmail: other.Email},
					other.label(), trf("Co-author: %s", other.label()))
			}
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if rel := relTime(commit.UnixTimestamp); rel != "" {
		ui.Text(rel).Style(style.TextColor(style.Palette.TextMuted))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(commit.Tags) > 0 {
		ui.Textf(tr("Tags: %s"), strings.Join(commit.Tags, ", ")).Style(style.TextColor(style.Palette.TextMuted))
	}
	state.requestMessage(*commit)
	if metadataOnly {
		a.commitMessageBodyWithScrollState(*commit, state, scrollState)
		return
	}
	if commit.IsInternalRecoveryMetadata() {
		a.commitMessageBody(*commit, state)
		internalRecoveryMetadataNotice()
		return
	}
	state.requestDetails(*commit)
	filesAndDiff := func() { a.commitFilesAndDiff(commit, state) }
	if state.message.reserveHeight || state.message.message.Description != "" {
		a.commitDescriptionSplit(*commit, state, filesAndDiff).Style(style.Grow(1))
		return
	}
	a.commitMessageBody(*commit, state)
	filesAndDiff()
}

// commitFilesAndDiff is the changed files of a commit beside the diff of the one
// chosen, on the sash the user drags. The commit details and the Worktrees page
// both draw their changes with it.
func (a *app) commitFilesAndDiff(commit *repository.Commit, state commitDetailViewState) {
	c := ui.Current()
	theme := c.Theme()
	if *state.filesLoading && *state.files == nil {
		a.delayedLoadingPane("commit-files-pane", "Loading commit details", "Loading commit details…")
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if *state.filesError != "" {
		ui.Text(*state.filesError).Style(style.TextColor(style.Palette.Danger))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if *state.files == nil {
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): this handler changes *state.filesHash, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			navButton(tr("Load changed files")).OnClick(func() {
				// Drop the failed read's key so this click reads it again.
				*state.filesHash = ""
				state.requestDetails(*commit)
			})
		})
		return
	}
	files := *state.files
	if len(files) == 0 && !*state.filesLoading && *state.filesError == "" {
		// Once an empty result is final, a zero-row file list and its divider
		// have no controls or content to offer. Give the explanation the whole
		// remaining pane instead of reserving half of it for an empty list.
		emptyCommitNotice(*commit)
		return
	}
	previousSelectedRow := *state.selectedFileRow
	*state.fileRows = a.syncCommitFileRows(state, files)
	revealSelectedRow := *state.selectedFileRow >= 0 && *state.selectedFileRow != previousSelectedRow
	// The files and the diff share the rest of the pane, and the line
	// between them is dragged to give one more room than the other.
	a.commitDetailsSplitWith(state.filesWidth, state.filesHeight, state.filesCollapsed, func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(6)).Children(func() {
			a.keyboardBar("files", ui.Row().Style(style.Align(style.Center), style.Gap(7)), func() {
				ui.Icon(folderIcon).Style(style.FontSize(13), style.TextColor(style.Palette.Accent))
				ui.Text(tr(cmp.Or(state.filesTitle, "Commit files"))).Style(style.FontWeight(style.Bold), style.Grow(1))
				ui.Badge(fmt.Sprintf("%d", len(files)))
				a.largeCommitBadge(*commit, files, state)
				a.commitFileFinderButton()
				a.fileTreeModeButton()
				a.delayedSpinner("commit-files-header", *state.filesLoading, "Loading commit details")
				paneCollapseButton(state.filesCollapsed, "Collapse changed files").Style(style.MarginEnd(8))
			})
			a.commitFileFinderRow(files)
			if len(*state.fileRows) == 0 && a.commitFileFinderQuery() != "" {
				listSearchEmpty("No files match this filter")
				return
			}
			guides := treeGuideGroups(*state.fileRows)
			// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
			list := a.keyboardList(state.fileList, len(*state.fileRows)).Style(style.Grow(1)).Rows(func(row ui.ListRow) {
				item := (*state.fileRows)[row.Index]
				if item.isDirectory() {
					directory := a.fileTreeDirectoryRow(row.Context, state.scope, item, row.Selected(), func() {
						state.selectFileRow(row.Index)
					})
					guides.decorate(directory, item, row)
					return
				}
				file := files[item.source]
				services := row.Context.Services()
				// TODO(mygo 1.0): .Padding(float32(8 + 16*item.depth)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				fileRow := ui.Row(row.Context).Style(style.Gap(8), style.Align(style.Center), style.Padding(6, 8, 6, float32(8+16*item.depth)))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				reveal := state.fileActions != nil && (fileRow.Hovered() || row.Selected())
				a.pinDiffTabOnDoubleClick(fileRow, file.Path)
				guides.decorate(fileRow, item, row).Children(func() {
					fileTypeMark(row.Context, file.Path, 13, row.Selected())
					ui.Text(row.Context, item.name).Style(style.Grow(1), style.SingleLine(true)).Tooltip(file.Path)
					if reveal {
						state.fileActions(row.Context, *commit, file)
					}
					commitFileDiffStat(row.Context, file, row.Selected())
					statusSlot(row.Context, statusLetter(file.Status),
						rowStatusColor(theme, row, style.Palette.Warning))
				}).ObserveInput(a.rightClickChooses(func() { state.selectFileRow(row.Index) })).PopoverMenu(func(m *ui.Menu) {
					if state.fileMenu != nil {
						state.fileMenu(m, *commit, file, services)
						return
					}
					a.commitFileMenu(m, commit, file, services)
				})
			})
			if a.keyboardListChanged(state.fileList, list) {
				state.selectFileRow(*state.selectedFileRow)
			}
			if revealSelectedRow {
				// A programmatic choice has no list input for MyGo to reveal.
				// Scroll after its rows exist, not when the async read chooses it.
				state.fileList.ScrollIntoView(*state.selectedFileRow)
			}
			normalizeFileTreeRow(*state.fileRows, state.selectedFileRow, state.selectedFile)
		})
	}, func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			a.zenTabStrip()
			if *state.selectedFile >= 0 && *state.selectedFile < len(files) && !*state.filesLoading && *state.filesError == "" {
				state.requestDiff(*commit, files[*state.selectedFile])
			}
			loading := *state.filesLoading || *state.diffLoading
			hasDiff := *state.diffState != nil || *state.diffMedia != nil
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case loading && !hasDiff:
				a.delayedLoadingPane("commit-diff-pane", "Loading diff", "Loading diff…")
			case *state.diffError != "":
				ui.Text(*state.diffError).Style(style.TextColor(style.Palette.Danger))
			case *state.diffState != nil:
				a.keyboardDiffViewer(*state.diffState)
			case len(files) == 0 && !*state.filesLoading && *state.filesError == "":
				emptyCommitNotice(*commit)
			default:
				noTextualDiffOrMedia(*state.diffMedia, *state.diffPath)
			}
		})
	}).Style(style.Grow(1))
}

// emptyCommitNotice says why a commit lists no files. A merge is compared with
// its first parent, so one whose result equals it kept nothing from the other
// parents; that is a finding about the merge, not a failed read.
func emptyCommitNotice(commit repository.Commit) {
	c := ui.Current()
	theme := c.Theme()
	title, detail := tr("This commit changes no files"), ""
	if commit.RecoveryPoint {
		title = tr("Recovery snapshot")
		detail = tr("This recovery snapshot has no changes against its first parent. Its saved index, untracked files, and recovery metadata are retained in the other parents. Nothing failed to load.")
	} else if commit.IsInternalRecoveryHelper() {
		title = tr("Internal recovery structure")
		detail = tr("This helper commit has no changes against its first parent. Nothing failed to load.")
	} else if len(commit.Parents) > 1 {
		title = tr("No changes against the first parent")
		detail = trf("This merge produced the same files as its first parent (%s), so nothing from the other parent changed the result. Its other parents differ from it, but those changes were not kept.",
			shortParentHash(commit.Parents[0]))
	}
	ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(6), style.Padding(16)).Children(func() {
		ui.Text(title).Style(style.FontWeight(style.Bold), style.TextAlign(style.Center))
		if detail != "" {
			ui.Text(detail).Style(style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center), style.FontSize(theme.FontSize-1))
		}
	})
}

func internalRecoveryMetadataNotice() {
	c := ui.Current()
	theme := c.Theme()
	ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(6), style.Padding(16)).Children(func() {
		ui.Text(tr("Internal recovery structure")).Style(style.FontWeight(style.Bold), style.TextAlign(style.Center))
		ui.Text(tr("This commit stores the app's recovery archive. Its raw tree is intentionally not diffed because it can contain the full index, worktree, and pinned objects.")).
			Style(style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center), style.FontSize(theme.FontSize-1))
	})
}

func shortParentHash(hash string) string {
	return hash[:min(len(hash), 7)]
}

// commitInfoToggle folds or unfolds the author, time and description of the
// commit shown in the detail pane.
func (a *app) commitInfoToggle() {
	c := ui.Current()
	theme := c.Theme()
	label, tooltip, icon := "Hide commit information", "Hide the author, time and description to give the files and diff more room", chevronUpIcon
	if a.settings.CommitInfoCollapsed {
		label, tooltip, icon = "Show commit information", "Show the author, time and description", chevronDownIcon
	}
	button := navButtonBase().Style(style.Padding(3), style.NoShrink(true), style.Radius(theme.Radius)).Label(tr(label)).Tooltip(tr(tooltip))
	barMember(button)
	ink := style.Palette.TextMuted
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if a.settings.CommitInfoCollapsed {
		// Folded: the button shows it, as the diff options show what is on, so
		// the hidden information is not mistaken for missing.
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.Accent.Alpha(0.22)).Border(1, style.Palette.Accent.Alpha(0.55))
		ink = style.Palette.Accent
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if button.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			button.Background(style.Palette.Accent.Alpha(0.32))
		}
	} else if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(style.Palette.SurfaceHover)
	}
	button.Children(func() { ui.Icon(icon).Style(style.FontSize(14), style.TextColor(ink)) })
	// TODO(mygo 1.0): this handler changes a.settings.CommitInfoCollapsed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	button.OnClick(func() {
		a.settings.CommitInfoCollapsed = !a.settings.CommitInfoCollapsed
		a.applySettingsChange()
	})
}

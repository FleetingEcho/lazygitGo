package app

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// largeCommitState is what the info badge of a capped file list knows about its
// commit: how many files it changes, and whether they are being loaded.
type largeCommitState struct {
	// seen and skipped say, from the commit's list when it first appeared,
	// whether its lines were not counted.
	seen    bool
	skipped bool
	// opened is how many files had their lines counted by being opened, and
	// addedLines and deletedLines are their totals.
	opened       int
	addedLines   int
	deletedLines int
	total        int
	counting     bool
	counted      bool
	loading      bool
	err          string
	open         bool
	// blocked keeps the popover shut after it was dismissed until the pointer
	// has left the badge, so it does not open again under the pointer.
	blocked bool
}

const largeCommitCountTimeout = 8 * time.Second

func (a *app) largeCommitFor(hash string) *largeCommitState {
	if a.largeCommitsGeneration != a.generation || a.largeCommits == nil {
		a.largeCommits = map[string]*largeCommitState{}
		a.largeCommitsGeneration = a.generation
	}
	state := a.largeCommits[hash]
	if state == nil {
		state = &largeCommitState{}
		a.largeCommits[hash] = state
	}
	return state
}

// countLargeCommit reads how many files the commit changes, once, off the UI
// thread: the number decides whether a button to load them is offered at all.
func (a *app) countLargeCommit(commit repository.Commit, state *largeCommitState) {
	counter, ok := a.session.(repository.CommitFileCountSession)
	if !ok || state.counting || state.counted {
		return
	}
	state.counting = true
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		countCtx, cancel := context.WithTimeout(ctx, largeCommitCountTimeout)
		count, err := counter.CommitFileCount(countCtx, commit)
		cancel()
		if ctx.Err() != nil {
			return
		}
		a.updateChanged(func() bool {
			if generation != a.generation {
				return false
			}
			state.counting = false
			state.counted = true
			if err == nil {
				state.total = count
			}
			return a.commitDetailsVisible() || a.workspaceTab == sectionBranches
		})
	}()
}

// canLoadAllFiles says the commit has few enough files to be loaded whole. Past
// repository.LoadAllCommitFilesLimit no button is ever offered.
func (a *app) canLoadAllFiles(state *largeCommitState) bool {
	_, ok := a.session.(repository.AllCommitFilesSession)
	return ok && state.counted && state.total > 0 && state.total <= repository.LoadAllCommitFilesLimit
}

// loadAllCommitFiles lists every file of the commit with its lines, in place of
// the capped list, keeping the chosen file chosen.
func (a *app) loadAllCommitFiles(commit repository.Commit, state *largeCommitState, view commitDetailViewState) {
	all, ok := a.session.(repository.AllCommitFilesSession)
	if !ok || state.loading {
		return
	}
	state.loading = true
	state.err = ""
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		files, err := all.CommitFilesAll(ctx, commit)
		if ctx.Err() != nil {
			return
		}
		a.updateChanged(func() bool {
			if generation != a.generation {
				return false
			}
			state.loading = false
			if err != nil {
				state.err = safeError(err)
				return true
			}
			state.skipped = false
			if *view.filesHash != commit.Hash {
				return false
			}
			chosen := ""
			if index := *view.selectedFile; index >= 0 && index < len(*view.files) {
				chosen = (*view.files)[index].Path
			}
			*view.files = files
			for index, file := range files {
				if file.Path == chosen {
					*view.selectedFile = index
					break
				}
			}
			state.open = false
			return true
		})
	}()
}

// largeCommitBadge is the info mark beside a file list's count when the commit
// was too big to count the lines of. Pointing at it says why and, for a commit
// of up to repository.LoadAllCommitFilesLimit files, offers to load them all.
func (a *app) largeCommitBadge(c *ui.Context, commit repository.Commit, files []repository.CommitFile, view commitDetailViewState) {
	if len(files) == 0 {
		return
	}
	state := a.largeCommitFor(commit.Hash)
	if !state.seen {
		state.seen, state.skipped = true, files[0].LinesSkipped
	}
	if !state.skipped {
		return
	}
	theme := c.Theme()
	a.countLargeCommit(commit, state)
	badge := navButtonBase(c).Padding(2).Radius(theme.Radius).Label(tr("Lines not counted")).HasPopup(ui.PopupDialog).Expanded(state.open)
	if badge.Hovered() {
		badge.Background(theme.SurfaceHover)
	}
	badge.Children(func() {
		ui.Icon(c, infoIcon).FontSize(15).TextColor(theme.Warning)
	})
	if state.opened > 0 {
		// What the files opened so far added and deleted, in total.
		ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).
			Tooltip(trf("Lines of the %d files opened so far", state.opened)).Children(func() {
			ui.Textf(c, "+%d", state.addedLines).TextColor(theme.Success).FontSize(theme.FontSize - 1)
			ui.Textf(c, "−%d", state.deletedLines).TextColor(theme.Danger).FontSize(theme.FontSize - 1)
		})
	}
	if !badge.Hovered() {
		state.blocked = false
	} else if !state.blocked {
		state.open = true
	}
	if badge.Clicked() {
		state.blocked = false
		state.open = !state.open
	}
	popover := ui.Popover(c, badge, &state.open, func() {
		ui.Column(c).Width(340).Gap(8).Padding(12).Role(ui.RoleDialog).Label(tr("Lines not counted")).Children(func() {
			ui.Text(c, tr("Lines not counted")).Bold().FontSize(theme.FontSize + 1)
			switch {
			case state.total > 0:
				ui.Text(c, trf("This commit changes %d files. The diff is too big to calculate, so their lines are not shown.",
					state.total)).TextColor(theme.TextMuted)
			case state.counting:
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Spinner(c).Label(tr("Counting files"))
					ui.Text(c, tr("Counting files…")).TextColor(theme.TextMuted)
				})
			default:
				ui.Text(c, trf("This commit changes %d files. The diff is too big to calculate, so their lines are not shown.",
					len(files))).TextColor(theme.TextMuted)
			}
			ui.Text(c, tr("Open a file to see its lines: they are counted as you go.")).
				TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
			if state.opened > 0 {
				ui.Text(c, trf("%d files opened so far: +%d −%d", state.opened, state.addedLines, state.deletedLines)).Bold().FontSize(theme.FontSize - 1)
			}
			switch {
			case a.canLoadAllFiles(state):
				label := trf("Count the lines of all %d files", state.total)
				if state.loading {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Spinner(c).Label(tr("Loading changed files"))
						ui.Text(c, tr("Loading changed files…")).TextColor(theme.TextMuted)
					})
				} else if navPrimaryButton(c, label).Clicked() {
					a.loadAllCommitFiles(commit, state, view)
				}
			case state.counted && state.total > repository.LoadAllCommitFilesLimit:
				ui.Text(c, trf("Lines are never counted for a commit of more than %d files.", repository.LoadAllCommitFilesLimit)).
					TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
			}
			if state.err != "" {
				ui.Text(c, state.err).TextColor(theme.Danger)
			}
		})
	})
	if popover.Dismissed() {
		state.blocked = true
	}
}

// countPatchLines is the lines a file's patch adds and deletes.
func countPatchLines(patch string) (added, deleted int) {
	inHunk := false
	for len(patch) > 0 {
		line := patch
		if end := strings.IndexByte(patch, '\n'); end >= 0 {
			line, patch = patch[:end], patch[end+1:]
		} else {
			patch = ""
		}
		switch {
		case strings.HasPrefix(line, "@@"):
			inHunk = true
		case !inHunk:
		case strings.HasPrefix(line, "+"):
			added++
		case strings.HasPrefix(line, "-"):
			deleted++
		}
	}
	return added, deleted
}

// noteFileLines is called with the patch of a file just opened. A commit too big
// to count the lines of still has them for the files looked at: they are read
// anyway, so the file's row shows them from then on, and the commit keeps a total
// of the files opened so far.
func (a *app) noteFileLines(hash string, files *[]repository.CommitFile, path, patch string) {
	for i := range *files {
		file := &(*files)[i]
		if file.Path != path {
			continue
		}
		if !file.LinesSkipped {
			return
		}
		added, deleted := countPatchLines(patch)
		file.LinesAdded, file.LinesDeleted, file.LinesSkipped = added, deleted, false
		state := a.largeCommitFor(hash)
		state.opened++
		state.addedLines += added
		state.deletedLines += deleted
		return
	}
}

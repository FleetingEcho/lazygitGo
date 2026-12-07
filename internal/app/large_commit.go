package app

import (
	"context"
	"strings"
	"time"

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
func (a *app) largeCommitBadge(commit repository.Commit, files []repository.CommitFile, view commitDetailViewState) {
	// uiport: stub. Original: git show a64f6cf:internal/app/large_commit.go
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

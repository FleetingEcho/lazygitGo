package app

import (
	"runtime/debug"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
)

// commitListKept is how many commits a commit page holds on to once it is left.
// A list scrolled to its end holds every commit of the history, tens of
// megabytes of them, for a page no longer on screen.
const commitListKept = 1000

// releaseMemory hands freed memory back to the system after a list is cut. It
// waits for the page that showed the list to be taken down.
var releaseMemory = func() {
	time.AfterFunc(time.Second, debug.FreeOSMemory)
}

// leaveCommitList is called as target's page is left for the section tab.
// Between History and Graph nothing is let go: each is still there to come back
// to. Leaving both ends what they were reading past commitListKept and cuts
// their lists to that, since what is left is not wanted any more. Coming back
// shows the newest commits, and scrolling to their end reads further again.
func (a *app) leaveCommitList(target, tab int) {
	if isCommitSection(tab) {
		return
	}
	clear(a.commitPlaces)
	cut := false
	for _, section := range []int{sectionHistory, sectionGraph} {
		query := a.commitQueryFor(section)
		shortened := false
		// A first read, with nothing yet to show, is left to finish.
		if query.loading && query.limit > commitListKept && len(query.matches) > 0 {
			query.stop()
			query.token++
			query.loading = false
			query.limit = len(query.matches)
			query.more = true
			shortened = true
		}
		if len(query.matches) > commitListKept {
			// A copy, so that the longer array can be collected.
			query.matches = slices.Clone(query.matches[:commitListKept])
			query.limit = commitListKept
			query.more = true
			shortened = true
		}
		if shortened && section == sectionGraph {
			a.forgetGraphLayout()
		}
		cut = cut || shortened
	}
	// History and the Graph share the repository's own list.
	if len(a.snapshot.Commits) >= commitListKept {
		if a.commitsLoading {
			a.stopMoreCommits()
			cut = true
		}
		if len(a.snapshot.Commits) > commitListKept {
			a.snapshot.Commits = slices.Clone(a.snapshot.Commits[:commitListKept])
			a.commitsMore = true
			cut = true
		}
	}
	if !cut {
		return
	}
	a.forgetCutCommits(target)
	releaseMemory()
}

func (a *app) forgetGraphLayout() {
	a.graphLayoutCache = graphLayoutCacheState{}
	a.graphTrace.cache = graphTraceCache{}
	a.graphTrace.branches = graphBranchesCache{}
}

// commitPlace is where History's or Graph's list was left: the commit at its
// top and the chosen one.
type commitPlace struct {
	hash   string
	row    int
	chosen string
}

// keepCommitPlace notes where the list of the mode being left was scrolled.
func (a *app) keepCommitPlace(section int) {
	first, _ := a.commitList.Visible()
	hash := commitHashAt(a.visibleCommits(), first)
	if hash == "" {
		return
	}
	if a.commitPlaces == nil {
		a.commitPlaces = map[int]commitPlace{}
	}
	a.commitPlaces[section] = commitPlace{hash, first, commitHashAt(a.visibleCommits(), a.selectedCommit)}
}

// restoreCommitPlace puts the mode come back to where it was left, when the
// commits it showed are still listed. ownChoice brings back the chosen commit
// too: it is for when the other mode never had it, so that what is chosen
// there was not the user's pick.
func (a *app) restoreCommitPlace(section int, ownChoice bool) {
	place, ok := a.commitPlaces[section]
	if !ok {
		return
	}
	commits := a.visibleCommits()
	if ownChoice {
		chosen := selectedCommitIndex(commits, place.chosen)
		if commitHashAt(commits, chosen) == place.chosen {
			a.commitList.Choose(chosen)
		}
	}
	row := selectedCommitIndexNear(commits, place.hash, place.row)
	if commitHashAt(commits, row) == place.hash {
		queueScroll(&a.commitList, row, len(commits))
	}
}

// forgetCutCommits drops what points at rows no longer held: a commit checked
// there would be acted on unseen.
func (a *app) forgetCutCommits(target int) {
	commits := a.snapshot.Commits
	if query := a.commitQueryFor(target); query.narrows() {
		commits = query.matches
	}
	if len(a.commitSelection) > 0 {
		kept := map[string]bool{}
		for _, commit := range commits {
			if a.commitSelection[commit.Hash] {
				kept[commit.Hash] = true
			}
		}
		a.commitSelection = kept
	}
	if a.selectedCommit >= len(commits) {
		a.selectedCommit = -1
	}
	// From the top: the end of what is kept would read further at once.
	a.commitList.ScrollTo(0, s.Start)
}

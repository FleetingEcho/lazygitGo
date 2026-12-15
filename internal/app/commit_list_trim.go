package app

import (
	"runtime/debug"
	"slices"
	"time"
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

// trimCommitList cuts target's matches, when its page is left, to its first
// commitListKept commits. Scrolling to the end of what is kept reads further
// again. A commit picked deeper than that is read again on return
// (restoreCommitList): keeping the list up to it would keep nearly all of it.
func (a *app) trimCommitList(target int) {
	query := a.commitQueryFor(target)
	commits := query.matches
	if len(commits) <= commitListKept {
		return
	}
	deepest := -1
	if a.selectedCommit < len(commits) {
		deepest = a.selectedCommit
	}
	chosen := commitHashAt(commits, a.selectedCommit)
	for i := len(commits) - 1; i > max(deepest, commitListKept-1); i-- {
		hash := commits[i].Hash
		if a.commitSelection[hash] || (target == sectionGraph && hash == a.graphTrace.hash) {
			deepest = i
			break
		}
	}
	query.leftLimit, query.leftAt = 0, ""
	if deepest >= commitListKept {
		query.leftLimit, query.leftAt = deepest+1, chosen
	}
	// A copy, so that the longer array can be collected.
	query.matches = slices.Clone(commits[:commitListKept])
	query.limit = commitListKept
	query.more = true
	if query.loading {
		// A read under way would put the whole list back.
		query.token++
		query.loading = false
	}
	if target == sectionGraph {
		a.graphLayoutCache = graphLayoutCacheState{}
		a.graphTrace.cache = graphTraceCache{}
		a.graphTrace.branches = graphBranchesCache{}
	}
	releaseMemory()
}

// restoreCommitList reads target's list, as its page is entered again, up to
// the commit that was picked deep in it. carried is the commit chosen on the
// commit page just left, which wins over the one chosen here before. It says
// whether a read began, which chooses the commit when it arrives.
func (a *app) restoreCommitList(target int, carried string) bool {
	query := a.commitQueryFor(target)
	limit, chosen := query.leftLimit, query.leftAt
	query.leftLimit, query.leftAt = 0, ""
	// A filter changed meanwhile has read its own list.
	if limit == 0 || a.session == nil || query.loading || !query.narrows() ||
		query.limit != commitListKept || len(query.matches) != commitListKept {
		return false
	}
	if carried != "" {
		chosen = carried
	}
	query.limit = limit
	a.selectedCommit = -1
	a.revealChosenCommit = true
	a.runCommitFilterMode(target, chosen, false)
	return true
}

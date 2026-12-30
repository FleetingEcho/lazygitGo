package app

import (
	"context"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitsPageOn says whether a further page of filter's list can be read after
// the commits held. jj, a commit named by its hash, which is listed first, and
// messages merged from two author logs are read from the top again.
func (a *app) commitsPageOn(filter repository.CommitFilter) bool {
	return !a.jjMode() && filter.Limit <= 0 && !repository.IsCommitHashPrefix(filter.Query) &&
		(filter.Query == "" || filter.Author == "")
}

// nextCommitLimit is how long a list of held commits becomes with its next
// page. Pages double up to a bound: growing by a fixed 50 would walk the
// history again and again as the user scrolls.
func nextCommitLimit(held int) int {
	return held + min(max(repository.SnapshotCommitLimit, held), commitPageLimit)
}

// readBranchCommitsOn reads branch's list up to limit commits, after the held
// ones where there are any. Should the branch have moved since those were read,
// it is all read again.
func readBranchCommitsOn(ctx context.Context, session repository.Session, filter repository.CommitFilter, held []repository.Commit, limit int) ([]repository.Commit, error) {
	if last := len(held) - 1; last >= 0 && last < limit {
		further := filter
		further.Skip, further.Limit = last, limit-last
		page, err := requireCommitSearchSession(session).SearchCommits(ctx, further)
		if err != nil {
			return nil, err
		}
		// The page begins with the last commit held.
		if len(page) > 0 && page[0].Hash == held[last].Hash {
			commits := make([]repository.Commit, 0, last+len(page))
			return append(append(commits, held[:last]...), page...), nil
		}
	}
	if commitFilterNarrows(filter) && commitFilterNarrows(withoutBranch(filter)) {
		filter.Limit = limit
		return requireCommitSearchSession(session).SearchCommits(ctx, filter)
	}
	return requireBranchCommitsSession(session).BranchCommits(ctx, filter.Branch, limit)
}

func withoutBranch(filter repository.CommitFilter) repository.CommitFilter {
	filter.Branch = ""
	return filter
}

// childBelowParent reports whether a commit from row from on is listed below
// one of its parents. Git lists commits by their dates, so that happens only
// where a clock was wrong, and a graph cannot be drawn through it.
func childBelowParent(commits []repository.Commit, from int) bool {
	parents := make(map[string]bool, len(commits)-from)
	for i := len(commits) - 1; i >= 0; i-- {
		if parents[commits[i].Hash] {
			return true
		}
		if i >= from {
			for _, parent := range commits[i].Parents {
				parents[parent] = true
			}
		}
	}
	return false
}

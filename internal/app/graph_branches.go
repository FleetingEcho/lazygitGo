package app

import (
	"cmp"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// branchesHolding names the branches, among those whose tips are listed, that
// hold hash. The commits are newest first with parents after their children,
// so every tip that holds it is above it and one pass up finds them all.
//
// Those reaching it by first parents, the branches it was made on, come first,
// and of them main or master, then the one checked out, local before remote,
// then the nearest. A remote branch is left out when its local one is listed.
func branchesHolding(commits []repository.Commit, hash string) []repository.CommitRef {
	all := branchesReaching(commits, hash)
	local := map[string]bool{}
	for _, f := range all {
		if f.ref.Kind == repository.CommitRefBranch {
			local[f.ref.Name] = true
		}
	}
	var refs []repository.CommitRef
	for _, f := range all {
		if f.ref.Kind == repository.CommitRefRemote && local[f.short()] {
			continue
		}
		refs = append(refs, f.ref)
	}
	return refs
}

// reachingBranch is a branch that holds a commit: the row of its tip, and how
// many first parents lead down to the commit, -1 where only a merge's other
// side does.
type reachingBranch struct {
	ref              repository.CommitRef
	tip, steps, rank int
}

// short is the branch's name without the remote's.
func (f reachingBranch) short() string {
	if f.ref.Kind == repository.CommitRefRemote {
		_, name, _ := strings.Cut(f.ref.Name, "/")
		return name
	}
	return f.ref.Name
}

// lineTip is the row of the tip that hash's line runs up to: that of the branch
// branchesHolding names first or, where a remote's branch of the same name is
// further on along the line, of that. It is -1 where no branch holds hash by
// first parents.
func lineTip(commits []repository.Commit, hash string) int {
	all := branchesReaching(commits, hash)
	if len(all) == 0 || all[0].steps < 0 {
		return -1
	}
	best := all[0]
	for _, f := range all {
		if f.steps > best.steps && f.short() == best.short() {
			best = f
		}
	}
	return best.tip
}

// branchesReaching is every branch that holds hash, in branchesHolding's order.
func branchesReaching(commits []repository.Commit, hash string) []reachingBranch {
	start := slices.IndexFunc(commits, func(c repository.Commit) bool { return c.Hash == hash })
	if start < 0 {
		return nil
	}
	// How many first parents lead from each holding commit down to hash, or
	// -1 where only a merge's other side does.
	steps := map[string]int{hash: 0}
	var all []reachingBranch
	for i := start; i >= 0; i-- {
		commit := commits[i]
		if i < start {
			distance, holds := -1, false
			for n, parent := range commit.Parents {
				if d, ok := steps[parent]; ok {
					holds = true
					if n == 0 && d >= 0 {
						distance = d + 1
					}
				}
			}
			if !holds {
				continue
			}
			steps[commit.Hash] = distance
		}
		for _, ref := range commit.Refs() {
			if ref.Kind != repository.CommitRefBranch && ref.Kind != repository.CommitRefRemote {
				continue
			}
			name := ref.Name
			if ref.Kind == repository.CommitRefRemote {
				_, name, _ = strings.Cut(name, "/")
				if name == "HEAD" {
					continue
				}
			}
			rank := 3
			switch {
			case name == "main" || name == "master":
				rank = 0
			case ref.Head:
				rank = 1
			case ref.Kind == repository.CommitRefBranch:
				rank = 2
			}
			if steps[commit.Hash] < 0 {
				rank += 4
			}
			all = append(all, reachingBranch{ref, i, steps[commit.Hash], rank})
		}
	}
	slices.SortStableFunc(all, func(a, b reachingBranch) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(a.steps, b.steps), strings.Compare(a.ref.Name, b.ref.Name))
	})
	return all
}

// graphBranchesCache keeps the last answer of graphTraceBranches.
type graphBranchesCache struct {
	layout *graphLayoutData
	hash   string
	refs   []repository.CommitRef
}

// graphTraceBranches is branchesHolding for the commit the highlight bar names.
func (a *app) graphTraceBranches() []repository.CommitRef {
	hash := a.graphChosenHash()
	if hash == "" {
		return nil
	}
	commits := a.visibleCommits()
	layout, _ := a.graphLayoutFor(commits)
	if layout.whole != nil {
		commits, layout = layout.whole.commits, layout.whole.layout
	}
	cache := &a.graphTrace.branches
	if cache.layout != layout || cache.hash != hash {
		*cache = graphBranchesCache{layout, hash, branchesHolding(commits, hash)}
	}
	return cache.refs
}

// graphBranchTag shows the branch whose line the commit in the highlight bar is
// on, which is the one highlighted. Others that hold it, having grown from that
// line later, are not told: it reads as if the commit were on their lines too.
func (a *app) graphBranchTag() {
	refs := a.graphTraceBranches()
	if len(refs) == 0 {
		return
	}
	ui.Row().Style(s.Align(s.Center), s.MinWidth(0), s.Shrink(1)).Label(tr("On branch") + ": " + refs[0].Name).Children(func() {
		commitRefBadge(refs[0], nil).Style(s.NoShrink(false), s.Shrink(1), s.MinWidth(0))
	})
}

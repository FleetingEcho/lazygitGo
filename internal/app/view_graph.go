package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
)

// graphView is the Graph section: every branch's history drawn as lanes,
// newest first, beside the chosen commit's details. A filter narrows the
// lanes to its matches, which is how an older commit is found without
// scrolling the whole graph.
func (a *app) graphView() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_graph.go
}

// graphRowStyleButton switches between the compact one-line rows and the roomy
// two-line ones. It is the size of its neighbours, the selection and filter
// buttons, and filled with the accent while the rows are compact.
func (a *app) graphRowStyleButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_graph.go
}

// selectGraphHead chooses the commit HEAD is on and scrolls to it, once for each
// HEAD, so a checkout shows where it landed even in a graph of every branch.
// Until the commit is among those read, nothing is marked as done.
func (a *app) selectGraphHead(commits []repository.Commit) {
	head := a.snapshot.HeadHash
	if head == "" || head == a.graphHeadSeen || a.graphFilter.loading {
		return
	}
	for index, commit := range commits {
		if commit.Hash == head {
			a.graphHeadSeen = head
			a.selectedCommit = index
			a.commitList.ScrollTo(index, s.Center)
			return
		}
	}
}

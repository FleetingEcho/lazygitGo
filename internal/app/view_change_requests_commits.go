package app

import (
	"slices"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// requestCommitCard is one commit of a request. A click shows it in Branches;
// its menu also opens it on the hosting site.
func (a *app) requestCommitCard(item forge.ChangeRequest, sha string, content func()) {
	address := requestCommitURL(item, sha)
	canBrowse := address != "" && a.openExternalURL != nil
	services := currentServices()
	card := navButtonBase().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(5, 10),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).
		Tooltip(tr("Show this commit in Branches"))
	card.OnClick(handler(func() { a.openRequestCommit(item, sha) }))
	card.PopoverMenu(func(m *ui.Menu) {
		m.Item(tr("Open in Branches")).OnClick(handler(func() { a.openRequestCommit(item, sha) }))
		m.Item(tr("Open in browser")).Disabled(!canBrowse).OnClick(handler(func() { a.openExternalURL(address) }))
		m.Separator()
		m.Item(tr("Copy commit hash")).OnClick(handler(func() { a.notifyCopied(services, "commit hash", sha) }))
	})
	card.Children(content)
}

// openRequestCommit selects, in Branches, a local branch holding the commit,
// the request's own branch first, and the commit in it. A commit only on a
// remote branch is shown in the Graph, which draws those too.
func (a *app) openRequestCommit(item forge.ChangeRequest, sha string) {
	finder, ok := a.session.(branchesContainingSession)
	if !ok || sha == "" {
		return
	}
	ctx := a.repositoryWork.Context()
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		names, err := finder.BranchesContaining(ctx, repository.Commit{Hash: sha})
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.notify("warning", tr("This commit is not in the repository yet"), tr("Fetch, then try again."))
				return
			}
			if len(names) == 0 {
				a.showCommitInSection(sectionGraph, sha)
				return
			}
			chosen := names[0]
			if slices.Contains(names, item.SourceBranch) {
				chosen = item.SourceBranch
			}
			// The branch is read afresh and unfiltered, keeping this commit
			// chosen and scrolled to.
			a.branchFilter = repository.CommitFilter{}
			a.revealBranch(chosen)
			a.branchCommitsBranch = ""
			a.branchCommitsKeep, a.branchCommitReveal = sha, sha
		})
	}()
}

// showRevealedBranchCommit scrolls to the commit asked for, once read.
func (a *app) showRevealedBranchCommit(commits []repository.Commit) {
	sha := a.branchCommitReveal
	if sha == "" {
		return
	}
	a.branchCommitReveal = ""
	index := slices.IndexFunc(commits, func(c repository.Commit) bool { return c.Hash == sha })
	if index < 0 {
		a.showCommitInSection(sectionGraph, sha)
		return
	}
	a.selectedBranchCommit = index
	scrollAfterFrames(func() { a.branchCommitList.ScrollTo(index, s.Center) })
}

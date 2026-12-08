package app

import (
	"context"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// withPullRequestSetup performs an explicit, user-initiated auth preflight.
// It never runs while building views, and prevents duplicate checks. The
// original action continues on the UI thread once gh or glab is ready.
func (a *app) withPullRequestSetup(onReady func()) {
	if a.prSetupBusy || a.actionBusy || a.session == nil {
		return
	}
	if a.hostingNotApplied() {
		a.notifyHostingNotApplied()
		return
	}
	a.prSetupBusy = true
	session := a.session
	a.applyHostingHints(session)
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		err := requireHostingSession(session).CheckPullRequestReady(ctx)
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.prSetupBusy = false
			if err != nil {
				a.notifyError(err)
				return
			}
			onReady()
		})
	}()
}

func (a *app) confirmOpenPullRequest() {
	if a.snapshot.Branch == "" {
		return
	}
	a.withPullRequestSetup(a.confirmOpenPullRequestReady)
}

func (a *app) confirmOpenPullRequestReady() {
	if a.actionBusy || a.session == nil || a.snapshot.Branch == "" {
		return
	}
	branch := a.snapshot.Branch
	a.confirmAttention("Open Pull Request", a.snapshot.Branch,
		"This opens the branch's existing pull request in a browser using gh or glab, whichever supports your remote.", func() {
			var url string
			a.beginRepositoryActionMessage(tr("Opened the pull request"), "",
				func(ctx context.Context, session repository.Session) error {
					var err error
					url, err = requireHostingSession(session).OpenPullRequest(ctx, branch)
					return err
				}, func() {
					if a.openExternalURL != nil && url != "" {
						a.openExternalURL(url)
					}
				})
		})
}

func (a *app) hostingSettingsButton(c *ui.Context) {
	theme := c.Theme()
	button := compactIconButton(navButton(c, "")).Center().Label(tr("Git hosting settings")).
		Tooltip(tr("Create, edit and load named Git hosting settings"))
	button.Children(func() {
		ui.Icon(c, gitIcon).FontSize(15).TextColor(theme.Text)
	})
	if button.Hovered() {
		button.Background(theme.SurfaceHover)
	}
	button.OnClick(a.openHostingAccess)
}

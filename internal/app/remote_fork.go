package app

import (
	"context"
	"net/url"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// forkRemoteURL is base with the account that owns the repository replaced by
// owner (a group path becomes owner/repo): the address of that account's fork. It reads the usual shapes (an
// https or ssh URL, and the scp-like git@host:owner/repo) and reports false for
// one that has no owner to replace, such as a local path.
func forkRemoteURL(base, owner string) (string, bool) {
	base, owner = strings.TrimSpace(base), strings.Trim(strings.TrimSpace(owner), "/")
	if base == "" || owner == "" || strings.ContainsAny(owner, " \t:@\\") {
		return "", false
	}
	if strings.Contains(base, "://") {
		u, err := url.Parse(base)
		if err != nil || u.Host == "" {
			return "", false
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 {
			return "", false
		}
		u.Path = "/" + owner + "/" + parts[len(parts)-1]
		return u.String(), true
	}
	colon := strings.Index(base, ":")
	if colon <= 0 || strings.Contains(base[:colon], "/") {
		return "", false
	}
	parts := strings.Split(strings.Trim(base[colon+1:], "/"), "/")
	if len(parts) < 2 {
		return "", false
	}
	return base[:colon+1] + owner + "/" + parts[len(parts)-1], true
}

func (a *app) beginAddForkRemote() {
	owner := strings.TrimSpace(a.forkRemoteOwner)
	forkURL, ok := forkRemoteURL(a.forkRemoteBase, owner)
	if !ok || a.actionBusy || a.session == nil {
		return
	}
	a.beginRepositoryActionMessage(trf("Added remote %s", owner), "",
		func(ctx context.Context, session repository.Session) error {
			return requireBranchRemoteSession(session).AddRemote(ctx, owner, forkURL)
		}, func() {
			a.selectedRemote = selectedRemoteIndex(a.snapshot.Remotes, owner)
			a.syncRemoteRow()
			a.showForkRemote = false
		})
}

func (a *app) forkRemoteModal() {
	a.repositoryFormModal(&a.showForkRemote, 520, "Add Fork Remote",
		"Name the account that owns the fork. The remote takes its name and this repository's address.",
		remotesIcon, func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.forkRemoteOwner in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.forkRemoteOwner)).Label(tr("Fork owner")).
				Placeholder(tr("octocat")).AutoFocus()
			preview, ok := forkRemoteURL(a.forkRemoteBase, a.forkRemoteOwner)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ok {
				ui.Text(preview).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0)).Tooltip(preview)
			}
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.showForkRemote, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
					a.showForkRemote = false
				})
				navPrimaryButton(tr("Add fork remote")).Disabled(a.actionBusy || !ok).OnClick(func() {
					a.beginAddForkRemote()
				})
			})
		})
}

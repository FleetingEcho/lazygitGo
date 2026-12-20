package app

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// userBannerState is who Git commits as in the open repository.
type userBannerState struct {
	name, email string
	generation  uint64
	token       uint64
}

// loadUserIdentity reads the repository's identity off the UI thread. A reread
// of the same repository keeps the old one on screen until the new one is in.
func (a *app) loadUserIdentity() {
	state := &a.userBanner
	if state.generation != a.generation {
		state.name, state.email, state.generation = "", "", a.generation
	}
	state.token++
	session, ok := a.session.(interface {
		UserIdentity(context.Context) (string, string, error)
	})
	if !ok {
		state.name, state.email = "", ""
		return
	}
	token, ctx := state.token, a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		name, email, err := session.UserIdentity(ctx)
		a.update(func() {
			if err == nil && token == a.userBanner.token {
				a.userBanner.name, a.userBanner.email = name, email
			}
		})
	}()
}

// userBannerView sits under the workspace sidebar's list.
func (a *app) userBannerView() {
	shown := func() bool {
		return !a.settings.HideUserBanner && (a.userBanner.name != "" || a.userBanner.email != "")
	}
	ui.Show(liveBool(shown), func() {
		// The buttons float over the corner of the banner and show while the
		// pointer is in it, or Tab has reached one of them. A click leaves the
		// focus behind, so focus alone must not keep them up. They are beside
		// the button below, not inside it: a button cannot hold another.
		reveal := s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1)))
		ui.Column().Group().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
			type shownIdentity struct {
				name, email string
				hideEmail   bool
			}
			ui.DynamicOn(live(func() shownIdentity {
				return shownIdentity{a.userBanner.name, a.userBanner.email, a.settings.HideUserBannerEmail}
			}), func(who shownIdentity) {
				commit := repository.Commit{AuthorName: who.name, AuthorEmail: who.email}
				// A hidden email stays out of the tooltip and the label too.
				identity := authorIdentity(commit)
				if who.hideEmail {
					identity = who.name
				}
				button := navButtonBase().Label(trf("Show details for %s", identity)).Tooltip(identity)
				button.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(4, 6), s.NoShrink(true),
					s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
				button.OnClick(handler(a.showOwnContributions))
				button.Children(func() {
					// The same photo the commit rows load from the repository's host,
					// with the initial until it arrives or when there is none.
					a.authorAvatarSized(commit, a.avatarSize)
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						// While the buttons show, the name makes room for them.
						ui.Text(who.name).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.GroupHover(s.Padding(0, 44, 0, 0)))
						if !who.hideEmail {
							ui.Text(who.email).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true))
						}
					})
				})
			})
			// They stay where they are whether or not the email shows.
			corner := ui.Row().Style(s.Position(s.Absolute), s.Top(4), s.Right(4))
			corner.Children(func() {
				ui.DynamicOn(live(func() bool { return a.settings.HideUserBannerEmail }), func(hidden bool) {
					label, icon := "Hide email in user banner", mailOffIcon
					if hidden {
						label, icon = "Show email in user banner", mailIcon
					}
					rowIconButton(label, label, icon, func() {
						a.settings.HideUserBannerEmail = !hidden
						a.settingsChanged()
					}).Style(reveal)
				})
				rowIconButton("Hide user banner", "Hide user banner. Settings can show it again.", eyeOffIcon, func() {
					a.settings.HideUserBanner = true
					a.settingsChanged()
				}).Style(reveal)
			})
		})
	})
}

// showOwnContributions opens the contributor list searched for the identity the
// banner shows.
func (a *app) showOwnContributions() {
	// The search box shows its query, so a hidden email is not put in it.
	query := a.userBanner.email
	if query == "" || a.settings.HideUserBannerEmail && a.userBanner.name != "" {
		query = a.userBanner.name
	}
	if a.showContributors != nil {
		a.showContributors(query)
	}
}

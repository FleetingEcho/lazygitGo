package app

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type packageUpdateState struct {
	open, checking, installing, installed bool
	applying                              bool
	release                               *packageRelease
	err                                   string
	install                               func(context.Context, packageRelease, func()) error
	restart                               func()
}

func (p *packageUpdateState) canInstall() bool {
	return p.install != nil && p.release != nil && trustedDebianAsset(*p.release)
}

func (s *shell) startPackageInstall() {
	p := &s.packageUpdate
	if p.checking || p.installing || p.installed || !p.canInstall() {
		return
	}
	p.installing = true
	p.applying = false
	p.err = ""
	release, install := *p.release, p.install
	go func() {
		err := install(context.Background(), release, func() {
			s.update(func() { p.applying = true })
		})
		s.update(func() {
			p.installing = false
			p.applying = false
			p.err = safeError(err)
			if err == nil {
				p.installed = true
				s.availableUpdate = ""
			}
		})
	}()
}

func (s *shell) packageUpdateView() {
	c := ui.Current()
	p := &s.packageUpdate
	if !p.open {
		return
	}
	theme := c.Theme()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	services := c.Services()
	closeDialog := func() { p.open = false }
	ui.Overlay(func() {
		back := ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		if !p.installing {
			back.OnShortcut(0, ui.KeyEscape, closeDialog)
		}
		back.Children(func() {
			ui.Column().Style(style.Width(460), style.MaxWidth(style.Percent(92)), style.Padding(18), style.Gap(12), style.Background(style.Palette.
				Background), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border), style.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Software update")).Children(func() {
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Icon(updateIcon).Style(style.FontSize(20), style.TextColor(style.Palette.Accent))
					ui.Text(tr("Software update")).Style(style.FontSize(19), style.FontWeight(style.Bold))
				})
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case p.checking:
					packageUpdateStatus(tr("Checking for updates…"))
				case p.installing && p.applying:
					packageUpdateStatus(tr("Installing update…"))
				case p.installing:
					packageUpdateStatus(tr("Downloading update…"))
				case p.installed:
					ui.Text(trf("Version %s is installed. Restart to use it.", p.release.Version))
				case p.release != nil && p.canInstall():
					ui.Text(trf("Version %s is available", p.release.Version))
					ui.Text(tr("Your system will ask for permission to install the update.")).Style(style.TextColor(style.Palette.TextMuted))
				case p.release != nil:
					ui.Text(packageUpdateAdvice(*p.release))
				case p.err == "":
					ui.Text(trf("Version %s is the latest release.", currentAppVersion()))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if p.err != "" {
					ui.ScrollView().Style(style.MaxHeight(140), style.Width(style.Fill)).Children(func() {
						ui.Text(p.err).Style(style.TextColor(style.Palette.Danger)).Selectable()
					})
				}
				ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
					dialogSecondaryButton(tr("Close")).Disabled(p.installing).OnClick(closeDialog)
					if p.release != nil && p.err != "" && !p.installing {
						dialogSecondaryButton(tr("Open GitHub releases")).OnClick(func() {
							services.OpenURL(projectRepositoryURL + "/releases")
						})
					}
					switch {
					case p.installed:
						navPrimaryButton(tr("Restart now")).OnClick(p.restart)
					case p.checking || p.installing:
					case p.canInstall():
						navPrimaryButton(tr("Download and install")).OnClick(s.startPackageInstall)
					case p.release != nil:
						page := p.release.Page
						if page == "" {
							page = projectRepositoryURL + "/releases"
						}
						navPrimaryButton(tr("Release notes and downloads")).OnClick(func() { services.OpenURL(page) })
					case p.err != "":
						navPrimaryButton(tr("Try again")).OnClick(s.checkForUpdates)
					}
				})
			})
		})
	})
}

func packageUpdateStatus(text string) {
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Spinner().Label(text)
		ui.Text(text)
	})
}

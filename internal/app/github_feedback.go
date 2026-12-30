package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// githubFeedbackButton is the status bar's way to lazygitGo's own project: a
// problem or an idea to file there, or something to talk over.
func (a *app) githubFeedbackButton() {
	open := ui.NewSignal(false)
	anchor := iconButton("GitHub feedback", "Send feedback about lazygitGo on GitHub", githubIcon, nil, func() { open.Set(!open.Peek()) })
	anchor.HasPopup(ui.PopupDialog).Expanded(open)
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Role(ui.RoleDialog).Label(tr("GitHub feedback")).Style(s.Width(300), s.Gap(2), s.Padding(6)).Children(func() {
			choice := func(title, detail string, icon *ui.SVG, page string) {
				button := navButtonBase().Label(tr(title)).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(8, 10),
					cockpitRadius(0), s.Hover(s.Background(s.Palette.SurfaceHover)))
				button.OnClick(handler(func() {
					open.Set(false)
					a.openProjectPage(page)
				}))
				button.Children(func() {
					ui.Icon(icon).Style(s.FontSize(16), s.NoShrink(true), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
						ui.Text(tr(detail)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
				})
			}
			choice("Open an issue or proposal", "Report a problem or suggest a feature", issueIcon, "/issues/new/choose")
			choice("Start a discussion", "Ask a question or share an idea", discussionIcon, "/discussions/new/choose")
		})
	})
}

// openProjectPage opens a page of lazygitGo's own project in the browser.
func (a *app) openProjectPage(page string) {
	address := projectRepositoryURL + page
	if err := openReportPage(address); err != nil {
		a.keyServices.WriteClipboard(address)
		a.notifyToast(appToast{kind: "warning", title: "The browser could not be opened",
			description: tr("The address was copied:") + "\n" + address, timeout: 20 * time.Second, keepTimeout: true})
	}
}

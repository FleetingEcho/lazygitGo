package app

import (
	"runtime"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/gitidentity"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshkeys"
)

var keyIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="7.5" cy="15.5" r="4.5"/><path d="m10.7 12.3 9.3-9.3M16 7l3 3M13.5 9.5l2 2"/></svg>`))

// gitChipWide is the window's width from which the chip in Home's header has room
// for its words.
const gitChipWide float32 = 900

func gitVersionText(info repository.GitInfo) string {
	if !info.VersionKnown {
		return "Git"
	}
	return "Git " + info.Version.String()
}

// gitReadyChip says in Home's header which Git and author are in use, once
// nothing is missing, and opens the setup.
func (a *app) gitReadyChip() {
	window := ui.Current()
	type chip struct {
		shown, wide, warn bool
		git, email        string
	}
	ui.DynamicOn(live(func() chip {
		g := &a.gitReady
		if !g.read || a.showGitReadyCard() {
			return chip{}
		}
		c := chip{shown: true, wide: window.Size().Get().Width >= gitChipWide, email: g.author.Email,
			warn: g.issue() != gitFine || !g.knowsAuthor() || g.search.EntryError != nil}
		c.git = tr("Git is not installed")
		if g.usable() {
			c.git = gitVersionText(g.search.Current)
		}
		return c
	}), func(c chip) {
		if !c.shown {
			return
		}
		color := s.Palette.Success
		if c.warn {
			color = s.Palette.Warning
		}
		tooltip := c.git
		if c.email != "" {
			tooltip += " · " + c.email
		}
		button := navButtonBase().Label(tr("Git setup")).Tooltip(tooltip+"\n"+tr("Git, identity, accounts and SSH keys of this computer")).
			Style(s.Height(28), s.NoShrink(true), s.Padding(0, 9), s.Gap(7), s.Align(s.Center), cornerRadius(14),
				homeButtonHover(s.Palette.SurfaceHover), s.TextColor(s.Palette.TextMuted))
		button.Children(func() {
			ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(color))
			if !c.wide {
				ui.Icon(gitIcon).Style(s.FontSize(14))
				return
			}
			ui.Text(c.git).Style(s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.Text))
			if c.email != "" {
				ui.Text(c.email).Style(s.FontSize(12), s.SingleLine(true), s.MaxWidth(190), s.Ellipsis("…"))
			}
		}).OnClick(handler(func() { a.openGitReady(gitReadyGit) }))
	})
}

type stepLook int

const (
	stepWaiting stepLook = iota
	stepNow
	stepBusy
	stepWarn
	stepDone
)

// setupStep is one line of the card: a mark, what it is about, and below it what
// there is to do.
func setupStep(number int, look stepLook, title, text string, body func()) {
	row := ui.Row().Key(number).Style(s.Width(s.Fill), s.Gap(11), s.Align(s.Start), s.Padding(9, 4))
	if look == stepWaiting {
		row.Style(s.Opacity(0.55))
	}
	row.Children(func() {
		color := s.Palette.Accent
		switch look {
		case stepWaiting:
			color = s.Palette.TextMuted
		case stepWarn:
			color = s.Palette.Warning
		case stepDone:
			color = s.Palette.Success
		}
		ui.Box().Style(s.Width(24), s.Height(24), s.Radius(12), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
			tintedChip(color, 0.14, 0.4)).Children(func() {
			switch look {
			case stepBusy:
				ui.Spinner().Style(s.FontSize(13), s.TextColor(color)).Label(tr("Working"))
			case stepDone:
				ui.Icon(menuCheckIcon).Style(s.FontSize(13), s.TextColor(color))
			default:
				ui.Text(strconv.Itoa(number)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(color))
			}
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3), s.Padding(3, 0, 0)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold))
			if text != "" {
				line := ui.Text(text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				if look == stepDone {
					line.Style(s.SingleLine(true), s.Ellipsis("…")).Tooltip(text)
				}
			}
			if body != nil {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(6, 0, 2)).Children(body)
			}
		})
	})
}

// gitReadyCard is what Home asks a new user for: Git, a name and an email, and,
// if they like, an account.
func (a *app) gitReadyCard(split bool) {
	g := &a.gitReady
	card := recordGroup(ui.Column().Key("git-ready")).Label(tr("Get started with Git")).Style(s.Width(s.Fill), s.Padding(12, 12, 8),
		a.homeFill(homeSurface), s.BorderWidth(1), homeEdge(), cornerRadius(10))
	if !split {
		card.Style(s.MaxWidth(560), s.AlignSelf(s.Center))
	}
	modalEnter(card)
	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9), s.Padding(0, 0, 4, 4)).Children(func() {
			ui.Icon(gitIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
			ui.Text(tr("Get started with Git")).Style(s.FontSize(14), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
			rowIconButton("Close Git setup", "Close. The button in Home's header brings it back.", closeIcon, a.closeGitReadyCard)
		})
		type look struct {
			issue                      gitIssue
			usable, reading, author    bool
			installing, hasInstaller   bool
			version, problem, identity string
		}
		ui.DynamicOn(live(func() look {
			l := look{issue: g.issue(), usable: g.usable(), reading: g.reading, author: g.knowsAuthor(), installing: g.installing,
				hasInstaller: g.hasInstaller, problem: g.search.Current.Problem, identity: g.author.Email}
			if l.usable {
				l.version = gitVersionText(g.search.Current)
				l.reading = false
			}
			return l
		}), func(l look) {
			if l.usable {
				look, text := stepDone, l.version
				if l.issue == gitOld {
					look, text = stepWarn, trf("%s is old; some features need %s or newer.", l.version, repository.MinimumGitVersion)
				}
				var body func()
				if l.issue == gitOld {
					body = func() { ui.Row().Children(func() { a.gitDownloadButton(false) }) }
				}
				setupStep(1, look, tr("Git is ready"), text, body)
			} else {
				a.gitMissingStep(l.issue, l.problem, l.reading, l.installing, l.hasInstaller)
			}
			switch {
			case !l.usable:
				setupStep(2, stepWaiting, tr("Say who you are"), "", nil)
			case !l.author:
				setupStep(2, stepNow, tr("Say who you are"), tr("Every commit carries a name and an email, for everyone to see. This is not a login."), a.authorForm)
			default:
				text := l.identity
				if text == "" {
					text = tr("Chosen by your rules")
				}
				setupStep(2, stepDone, tr("Git knows who you are"), text, nil)
			}
			if !l.usable || !l.author {
				setupStep(3, stepWaiting, tr("Connect an account (optional)"), "", nil)
				return
			}
			setupStep(3, stepNow, tr("Connect an account (optional)"), tr("Needed to push, and for private repositories and pull requests."), func() {
				ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
					stepButton("GitHub", githubIcon, false, func() { a.openGitReady(gitReadyAccounts) })
					stepButton(tr("SSH key"), keyIcon, false, func() { a.openGitReady(gitReadyKeys) })
					stepButton(tr("Other service"), remotesIcon, false, a.openOtherAccount)
					navPrimaryButton(tr("Done")).Style(stepButtonStyle).OnClick(handler(a.closeGitReadyCard))
				})
			})
		})
	})
}

// stepButtonStyle is narrow enough for two in a line of the card.
var stepButtonStyle = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(32), s.Padding(0, 10), s.FontSize(13))

func stepButton(label string, icon *ui.SVG, primary bool, run func()) ui.Element {
	make := navButton
	if primary {
		make = navPrimaryButton
	}
	return make("").Label(label).Style(stepButtonStyle).Children(func() {
		ui.Icon(icon).Style(s.FontSize(14), s.NoShrink(true))
		ui.Text(label).Style(s.SingleLine(true))
	}).OnClick(handler(run))
}

func (a *app) gitDownloadButton(primary bool) {
	stepButton(tr("Download Git"), downloadIcon, primary, a.openGitDownloadPage).Tooltip(repository.GitDownloadURL)
}

func (a *app) gitCheckAgainButton() {
	label := tr("Check again")
	navButton("").Label(label).Tooltip(tr("Look for Git again. No restart is needed.")).
		Disabled(live(func() bool { return a.gitReady.reading })).
		Style(stepButtonStyle).Children(func() {
		ui.DynamicOn(live(func() bool { return a.gitReady.reading }), func(reading bool) {
			if reading {
				ui.Spinner().Style(s.FontSize(13)).Label(tr("Looking for Git…"))
				return
			}
			ui.Icon(refreshIcon).Style(s.FontSize(14), s.NoShrink(true))
		})
		ui.Text(label).Style(s.SingleLine(true))
	}).OnClick(handler(func() { a.readGitReady(true) }))
}

func gitProblemText(issue gitIssue, problem string) (title, text string) {
	switch issue {
	case gitStub:
		return tr("Git is not installed"), tr("This Mac has only a placeholder for it. Apple's command line tools bring the real one.")
	case gitBroken:
		return tr("Git does not start"), problem
	}
	return tr("Git is not installed"), tr("lazygitGo needs Git, a free program that keeps the history of your files.")
}

func (a *app) gitMissingStep(issue gitIssue, problem string, reading, installing, hasInstaller bool) {
	title, text := gitProblemText(issue, problem)
	look := stepNow
	switch {
	case installing:
		look, title, text = stepBusy, tr("Installing Git…"), tr("This can take a few minutes. Look for a window that asks for permission.")
	case reading:
		look = stepBusy
	case issue == gitBroken:
		look = stepWarn
	}
	setupStep(1, look, title, text, func() {
		if installing {
			return
		}
		a.gitGetButtons(hasInstaller)
	})
}

// gitGetButtons are the ways to a Git that works, on Home and in the dialog.
func (a *app) gitGetButtons(hasInstaller bool) {
	g := &a.gitReady
	installer := ui.Untrack(func() repository.GitInstaller { return g.installer })
	if hasInstaller && !installer.Run {
		installCommandLine(a, installer.String())
	}
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
		if hasInstaller && installer.Run {
			stepButton(tr("Install Git"), downloadIcon, true, a.installGit)
		}
		a.gitDownloadButton(!hasInstaller)
		a.gitCheckAgainButton()
		ui.Show(live(func() bool { return !g.open }), func() {
			stepButton(tr("Choose Git…"), folderIcon, false, func() { a.openGitReady(gitReadyGit) }).Tooltip(tr("Say where Git is, if it is not found"))
		})
	})
	problemLine(func() string { return g.installError })
}

// problemLine shows what went wrong, while something did.
func problemLine(text func() string) {
	ui.Show(live(func() bool { return text() != "" }), func() {
		ui.Text(live(text)).Role(ui.RoleStatus).Style(s.TextColor(s.Palette.Danger), smallText(1), s.MaxWidth(s.Percent(100)))
	})
}

// installCommandLine is a command to run in a terminal, with a button that copies it.
func installCommandLine(a *app, command string) {
	services := currentServices()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(3, 4, 3, 9), settingsCard(0.55, 2)).Children(func() {
		ui.Text(command).Style(s.Font("monospace"), smallText(1), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).Tooltip(command)
		rowIconButton("Copy command", "Copy command", copyIcon, func() { a.notifyCopied(services, "command", command) })
	})
}

func (a *app) authorForm() {
	g := &a.gitReady
	field := func(label, placeholder string, value *string) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(tr(label)).Style(s.FontSize(12), s.FontWeight(s.Semibold))
			input := textInput(bind(value)).Placeholder(placeholder)
			input.OnSubmit(handler(a.saveAuthor))
			recordedField(input.Element).Label(tr(label)).Style(s.Width(s.Fill))
		})
	}
	type common struct {
		author gitidentity.Author
		count  int
	}
	ui.DynamicOn(live(func() common {
		author, count := g.commonAuthor()
		if author.Email == g.email && author.Name == g.name {
			return common{}
		}
		return common{author, count}
	}), func(c common) {
		if c.count == 0 {
			return
		}
		stepButton(trf("Use %s", c.author.Email), identityIcon, false, func() { g.name, g.email = c.author.Name, c.author.Email }).
			Tooltip(trf("%s, as in %d of your repositories", c.author.Name, c.count)).Style(s.MaxWidth(s.Percent(100)))
	})
	field("Your name", "Ada Lovelace", &g.name)
	field("Your email", "ada@example.com", &g.email)
	ui.Text(tr("Use the address of your GitHub or GitLab account, so that your commits count as yours. GitHub also has a private one for you under Settings → Emails.")).
		Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	problemLine(func() string { return g.formError })
	ui.Row().Children(func() {
		navPrimaryButton(tr("Save")).Label(tr("Save name and email")).Disabled(live(func() bool { return g.saving })).OnClick(handler(a.saveAuthor))
	})
}

// gitReadyModal is the setup of this computer's Git, a tab for each part.
func (a *app) gitReadyModal() {
	g := &a.gitReady
	covered := func() bool { return a.confirm != nil || a.identity.formOpen }
	a.repositoryFormModalUnder(&g.open, covered, 640, "Git setup", "Git, identity, accounts and SSH keys of this computer", gitIcon, func() {
		// However it is closed, a sign-in and a typed passphrase end with it.
		ui.OnCleanup(safeEvent0(func() {
			if !g.open {
				a.closeGitReady()
			}
		}))
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
			for _, tab := range []struct {
				tab   gitReadyTab
				label string
				icon  *ui.SVG
			}{{gitReadyGit, "Git", gitIcon}, {gitReadyIdentity, tr("Identity"), identityIcon},
				{gitReadyAccounts, tr("Accounts"), personIcon}, {gitReadyKeys, tr("SSH keys"), keyIcon}} {
				chosen := func() bool { trackUI(); return g.tab == tab.tab }
				settingsOptionButton("", chosen).Label(tab.label).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7)).
					AccessSelected(chosen).Children(func() {
					ui.Icon(tab.icon).Style(s.FontSize(14), s.NoShrink(true))
					ui.Text(tab.label).Style(s.SingleLine(true))
				}).OnClick(handler(func() { a.chooseGitReadyTab(tab.tab) }))
			}
		})
		window := ui.Current()
		ui.DynamicOn(live(func() gitReadyTab { return g.tab }), func(tab gitReadyTab) {
			ui.ScrollView().Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(0), s.Dynamic(func() s.Attr {
				return s.MaxHeight(max(window.Size().Get().Height-230, 200))
			})).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(14), s.MinHeight(250),
					themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t), 0, 0) })).Children(func() {
					switch tab {
					case gitReadyGit:
						a.gitReadyGitTab()
					case gitReadyIdentity:
						a.gitReadyIdentityTab()
					case gitReadyAccounts:
						a.gitReadyAccountsTab()
					case gitReadyKeys:
						a.gitReadyKeysTab()
					}
				})
			})
		})
	}, nil)
}

func setupHeading(title, hint string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.Text(title).Style(s.FontWeight(s.Bold))
		if hint != "" {
			settingsNote(hint, 1)
		}
	})
}

// factRow is a card with an icon, two lines, and what can be done with it.
func factRow(icon *ui.SVG, title, text string, actions func()) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(10), s.Padding(10, 12), settingsCard(0.55, 3)).Children(func() {
		settingsBadge(icon, 34, 17, 2, 0.12)
		ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"))
			if text != "" {
				ui.Text(text).Tooltip(text).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"))
			}
		})
		if actions != nil {
			actions()
		}
	})
}

func stateBadge(text string, color s.Color) {
	ui.Box().Style(s.NoShrink(true), s.Padding(2, 8), cornerRadius(9), tintedChip(color, 0.12, 0.3)).Children(func() {
		ui.Text(text).Style(s.TextColor(color), smallText(2), s.SingleLine(true))
	})
}

func (a *app) gitReadyGitTab() {
	g := &a.gitReady
	type look struct {
		issue                              gitIssue
		read, installing, hasInstaller     bool
		version, path, problem, entry, bad string
	}
	ui.DynamicOn(live(func() look {
		l := look{issue: g.issue(), read: g.read, installing: g.installing, hasInstaller: g.hasInstaller,
			version: gitVersionText(g.search.Current), path: g.search.Current.Path, problem: g.search.Current.Problem, entry: g.search.Entry}
		if g.search.EntryError != nil {
			l.bad = gitPathProblem(g.search.EntryError)
		}
		return l
	}), func(l look) {
		switch {
		case !l.read:
			factRow(gitIcon, tr("Looking for Git…"), "", nil)
		case l.issue == gitFine || l.issue == gitOld:
			factRow(gitIcon, l.version, l.path, func() {
				switch {
				case l.issue == gitOld:
					stateBadge(tr("Needs an upgrade"), s.Palette.Warning)
				case l.entry != "" && l.bad == "":
					stateBadge(tr("Your choice"), s.Palette.Accent)
				default:
					stateBadge(tr("Found by itself"), s.Palette.Success)
				}
				a.gitCheckAgainButton()
			})
			if l.issue == gitOld {
				settingsNote(trf("%s is old; some features need %s or newer.", l.version, repository.MinimumGitVersion), 1)
				ui.Row().Children(func() { a.gitDownloadButton(true) })
			}
		case l.installing:
			factRow(gitIcon, tr("Installing Git…"), tr("This can take a few minutes. Look for a window that asks for permission."), func() { ui.Spinner().Label(tr("Working")) })
		default:
			title, text := gitProblemText(l.issue, l.problem)
			factRow(gitIcon, title, "", nil)
			settingsNote(text, 1)
			a.gitGetButtons(l.hasInstaller)
		}
		if l.bad != "" {
			ui.Text(trf("Your choice %s cannot be used: %s. The Git found by itself is used instead.", l.entry, l.bad)).
				Style(s.TextColor(s.Palette.Warning), smallText(1))
		}
	})
	ui.Show(live(func() bool { return len(g.search.Others) > 0 }), func() {
		setupHeading(tr("Also on this computer"), "")
		ui.For(func() []repository.GitInfo { trackUI(); return slices.Clone(g.search.Others) }, func(info repository.GitInfo) string { return info.Path }, func(info repository.GitInfo) {
			factRow(gitIcon, gitVersionText(info), info.Path, func() {
				navButton(tr("Use this")).Label(trf("Use %s", info.Path)).OnClick(handler(func() { a.useGit(info.Path) }))
			})
		})
	})
	setupHeading(tr("Use another Git"), tr("The program, or the folder it is in. It works at once, without a restart."))
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		example := "/usr/local/bin/git"
		if runtime.GOOS == "windows" {
			example = `C:\Program Files\Git`
		}
		input := textInput(bindFunc(func() string { return g.path }, func(v string) { g.path, g.pathError = v, "" })).Placeholder(example)
		input.OnSubmit(handler(func() { a.useGit(g.path) }))
		recordedField(input.Element).Label(tr("Path of Git")).Style(s.Grow(1), s.MinWidth(80))
		iconButton("Choose folder", "Choose the folder Git is in", folderIcon, nil, a.browseGit)
		navButton(tr("Use")).Label(tr("Use this path")).Disabled(live(func() bool {
			return strings.TrimSpace(g.path) == "" || strings.TrimSpace(g.path) == a.settings.GitPath
		})).OnClick(handler(func() { a.useGit(g.path) }))
		ui.Show(live(func() bool { return a.settings.GitPath != "" }), func() {
			navButton(tr("Automatic")).Tooltip(tr("Forget this path and use the Git the app finds")).OnClick(handler(func() { a.useGit("") }))
		})
	})
	problemLine(func() string { return g.pathError })
}

func (a *app) gitReadyIdentityTab() {
	g := &a.gitReady
	if ui.Untrack(func() bool { return g.read && !g.usable() }) {
		settingsNote(tr("Install Git first. Your name and email are kept in its configuration."), 0)
		return
	}
	setupHeading(tr("Your identities"), tr("Who your commits are from. Everyone can see it; it is not a login."))
	ui.For(func() []gitidentity.Identity { trackUI(); return slices.Clone(a.identity.set.Identities) }, identityRowKey, a.identityRow)
	ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
		stepButton(tr("Add identity"), plusIcon, false, func() { a.openIdentityForm(gitidentity.Identity{Name: g.author.Name}) })
	})
	a.identitySuggestions()
	a.identityLookup()
}

// identitySuggestions are the authors found in single repositories that a rule
// could bring in by itself. They are in the dialog and in Settings.
func (a *app) identitySuggestions() {
	g := &a.gitReady
	ui.Show(live(func() bool { return g.scanning && !g.scanned }), func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner().Label(tr("Working"))
			settingsNote(tr("Looking at who your repositories commit as…"), 1)
		})
	})
	ui.Show(live(func() bool { return len(g.suggestions) > 0 }), func() {
		setupHeading(tr("Found in your repositories"), tr("These set their own author one by one. As a rule, new repositories get it too."))
		ui.For(func() []gitidentity.Suggestion { trackUI(); return slices.Clone(g.suggestions) }, func(found gitidentity.Suggestion) string {
			return identityRowKey(found.Identity) + strconv.Itoa(len(found.Folders))
		}, func(found gitidentity.Suggestion) {
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(10), s.Padding(10, 12), settingsCard(0.55, 3)).Children(func() {
				settingsBadge(identityIcon, 34, 17, 2, 0.12)
				ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(identityAuthor(found.Identity)).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"))
					count := trf("%d repositories", len(found.Folders))
					if len(found.Folders) == 1 {
						count = tr("1 repository")
					}
					settingsNote(count, 1).Tooltip(strings.Join(found.Folders[:min(len(found.Folders), 12)], "\n"))
					if len(found.Added) == 0 {
						settingsNote(tr("No server or folder has only this author, so the rule is yours to choose."), 2)
						return
					}
					ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
						for _, rule := range found.Added {
							identityRuleBadge(rule)
						}
					})
				})
				navButton(tr("Make a rule")).Label(trf("Make a rule for %s", found.Identity.Email)).OnClick(handler(func() { a.openIdentityForm(found.Identity) }))
			})
		})
	})
}

// identityLookup answers who commits in a folder, and why.
func (a *app) identityLookup() {
	g := &a.gitReady
	setupHeading(tr("Which identity does a repository use?"), "")
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		input := textInput(bindFunc(func() string { return g.folder }, func(v string) { g.folder, g.explained, g.explainError = v, false, "" })).Placeholder("~/work")
		input.OnSubmit(handler(a.explainFolder))
		recordedField(input.Element).Label(tr("Repository folder")).Style(s.Grow(1), s.MinWidth(80))
		iconButton("Choose folder", "Choose a repository", folderIcon, nil, a.chooseExplainedFolder)
		navButton(tr("Check")).Label(tr("Check this repository")).Disabled(live(func() bool { return g.explaining || strings.TrimSpace(g.folder) == "" })).
			OnClick(handler(a.explainFolder))
	})
	ui.Show(live(func() bool { return g.explained }), func() {
		found := ui.Untrack(func() gitidentity.Explanation { return g.explanation })
		title := explanationText(found)
		if found.Email == "" {
			factRow(identityIcon, title, "", nil)
			return
		}
		factRow(identityIcon, identityAuthor(gitidentity.Identity{Name: found.Name, Email: found.Email}), title, nil)
	})
	problemLine(func() string { return g.explainError })
}

func (a *app) gitReadyAccountsTab() {
	g := &a.gitReady
	services := currentServices()
	setupHeading("GitHub", tr("For pull requests and issues in the app, and to pull and push private repositories."))
	type look struct {
		read, signing bool
		code          repository.GitHubCode
		who           repository.GitHubSignIn
	}
	ui.DynamicOn(live(func() look { return look{g.gitHubRead, g.signing != nil, g.code, g.gitHub} }), func(l look) {
		host := ui.Untrack(func() string { return g.host })
		switch {
		case l.signing && l.code.Code != "":
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(18, 14), settingsCard(0.55, 3)).Children(func() {
				ui.Text(tr("Enter this code on GitHub")).Style(s.FontWeight(s.Bold))
				ui.Text(l.code.Code).Label(l.code.Code).Style(s.Font("monospace"), s.FontSize(30), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent), s.SingleLine(true))
				ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.Center)).Children(func() {
					stepButton(tr("Copy code and open GitHub"), externalLinkIcon, true, func() {
						services.WriteClipboard(l.code.Code)
						if a.openExternalURL != nil {
							a.openExternalURL(l.code.URL)
						}
					}).Tooltip(l.code.URL)
					dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel sign-in")).OnClick(handler(a.cancelGitHubSignIn))
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner().Style(s.FontSize(13)).Label(tr("Working"))
					settingsNote(tr("Waiting for you to finish in the browser…"), 1)
				})
			})
		case l.signing:
			factRow(githubIcon, tr("Asking GitHub for a code…"), host, func() {
				ui.Spinner().Label(tr("Working"))
				dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel sign-in")).OnClick(handler(a.cancelGitHubSignIn))
			})
		case !l.read:
			factRow(githubIcon, tr("Looking for your sign-in…"), host, nil)
		case !l.who.Tool:
			factRow(githubIcon, tr("The GitHub CLI is missing"), "gh", nil)
			settingsNote(tr("GitHub's own free tool keeps your sign-in and talks to GitHub for the app."), 1)
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				stepButton(tr("Get GitHub CLI"), downloadIcon, true, func() {
					if a.openExternalURL != nil {
						a.openExternalURL("https://cli.github.com")
					}
				}).Tooltip("https://cli.github.com")
				stepButton(tr("Check again"), refreshIcon, false, func() { a.readGitReady(true); a.readGitHubSignIn() })
			})
		default:
			title, text := tr("Not signed in"), host
			if l.who.SignedIn {
				title = tr("Signed in")
				if l.who.Account != "" {
					title = trf("Signed in as %s", l.who.Account)
				}
			}
			factRow(githubIcon, title, text, func() {
				if l.who.SignedIn {
					stateBadge(tr("Connected"), s.Palette.Success)
					navButton(tr("Sign in again")).OnClick(handler(a.signInGitHub))
					return
				}
				navPrimaryButton(tr("Sign in with the browser")).OnClick(handler(a.signInGitHub))
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(tr("Server")).Style(smallText(1), s.NoShrink(true))
				input := textInput(bindFunc(func() string { return g.host }, func(v string) { g.host = v })).Placeholder("github.com")
				input.OnSubmit(handler(a.readGitHubSignIn))
				recordedField(input.Element).Label(tr("GitHub server")).Style(s.Width(220))
			})
			settingsSwitch("Let Git pull and push with this sign-in", "Adds gh to your Git configuration as the credential helper for this server", bind(&g.useForGit))
		}
	})
	problemLine(func() string { return g.signInError })
	ui.Divider()
	setupHeading(tr("Other services"), tr("GitLab, Gitea, Forgejo, Bitbucket and Gerrit use an access token. It is kept in the system's keychain."))
	ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
		stepButton(tr("Add an access token"), remotesIcon, false, a.openOtherAccount)
	})
}

func (a *app) gitReadyKeysTab() {
	g := &a.gitReady
	services := currentServices()
	setupHeading(tr("Your SSH keys"), tr("A key signs you in without a password, for addresses such as git@github.com. The public half goes to the server; the private one never leaves this computer."))
	ui.Show(live(func() bool { return g.keysRead && len(g.keys) == 0 && !g.makingKey && g.keysError == "" }), func() {
		factRow(keyIcon, tr("No SSH key yet"), tr("Make one, then add it to your account."), nil)
	})
	problemLine(func() string { return g.keysError })
	type row struct {
		key    sshkeys.Key
		chosen bool
	}
	ui.For(live(func() []row {
		rows := make([]row, len(g.keys))
		for i, key := range g.keys {
			rows[i] = row{key, key.Path == g.key}
		}
		return rows
	}), func(r row) row { return r }, func(r row) {
		choose := func() { g.key = r.key.Path; a.forgetTry() }
		line := navButtonBase().Label(trf("Choose key %s", r.key.Name())).AccessSelected(func() bool { return r.chosen }).OnClick(handler(choose))
		line.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(10), s.Padding(9, 12), settingsCard(0.55, 3),
			s.Hover(s.Background(s.Palette.SurfaceHover)))
		if r.chosen {
			line.Style(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.08)))
		}
		line.Children(func() {
			ui.Icon(keyIcon).Style(s.FontSize(17), s.NoShrink(true), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0), s.Align(s.Start)).Children(func() {
				ui.Text(r.key.Name()).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(strings.Trim(r.key.Comment+" · "+r.key.Type, " ·")).Tooltip(r.key.Fingerprint).
					Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"))
			})
			if !r.key.Found {
				stateBadge(tr("Needs an identity"), s.Palette.Warning)
			}
			rowIconButton(trf("Copy public key %s", r.key.Name()), "Copy the public key", copyIcon, func() { a.notifyCopied(services, "public key", r.key.Public) })
		})
	})
	ui.Show(live(func() bool { return g.makingKey }), a.sshKeyForm, func() {
		ui.Row().Children(func() { stepButton(tr("New key"), plusIcon, false, a.beginSSHKey) })
	})
	ui.Show(live(func() bool { return len(g.keys) > 0 && !g.makingKey }), func() {
		ui.Divider()
		setupHeading(tr("Add it to a server and try it"), "")
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			input := textInput(bindFunc(func() string { return g.keyHost }, func(v string) { g.keyHost = v; a.forgetTry() })).Placeholder("github.com")
			input.OnSubmit(handler(func() { a.trySSHKey("") }))
			recordedField(input.Element).Label(tr("SSH server")).Style(s.Grow(1), s.MinWidth(140))
			stepButton(tr("Copy key and open the page"), externalLinkIcon, false, func() {
				if key, ok := g.chosenKey(); ok {
					a.notifyCopied(services, "public key", key.Public)
					if page := sshKeysPage(g.keyHost); page != "" && a.openExternalURL != nil {
						a.openExternalURL(page)
					}
				}
			}).Tooltip(live(func() string { return sshKeysPage(g.keyHost) }))
			navPrimaryButton(tr("Try the connection")).Disabled(live(func() bool { return g.trying })).OnClick(handler(func() { a.trySSHKey("") }))
		})
		ui.DynamicOn(live(func() *sshkeys.Result { return g.tried }), func(result *sshkeys.Result) {
			if result != nil {
				a.sshResultView(*result)
			}
		})
		ui.Show(live(func() bool { return g.trying }), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner().Label(tr("Working"))
				settingsNote(tr("Connecting…"), 1)
			})
		})
		ui.Show(live(func() bool { key, ok := g.chosenKey(); return ok && !key.Found }), func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(9, 12), tintedChip(s.Palette.Warning, 0.07, 0.3), cockpitRadius(2)).Children(func() {
				ui.Text(tr("Git does not try a key of this name by itself. Give it to an identity, and that identity's repositories use it.")).
					Style(s.Grow(1), s.MinWidth(0), smallText(1))
				navButton(tr("Give it to an identity")).OnClick(handler(func() {
					if key, ok := g.chosenKey(); ok {
						a.giveKeyToIdentity(key)
					}
				}))
			})
		})
	})
}

func (a *app) sshResultView(result sshkeys.Result) {
	g := &a.gitReady
	host := ui.Untrack(func() string { return strings.TrimSpace(g.keyHost) })
	color, icon := s.Palette.Danger, errorIcon
	switch result.Outcome {
	case sshkeys.Connected:
		color, icon = s.Palette.Success, checkCircleIcon
	case sshkeys.UnknownHost, sshkeys.Refused, sshkeys.Locked:
		color, icon = s.Palette.Warning, warningIcon
	}
	ui.Column().Role(ui.RoleStatus).Style(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12), tintedChip(color, 0.07, 0.3), cockpitRadius(2)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(15), s.NoShrink(true), s.TextColor(color))
			ui.Text(sshResultText(result, host)).Style(s.Grow(1), s.MinWidth(0), smallText(1))
		})
		if result.Fingerprint != "" && (result.Outcome == sshkeys.UnknownHost || result.Outcome == sshkeys.ChangedHost) {
			ui.Text(result.Fingerprint).Style(s.Font("monospace"), smallText(1))
		}
		if result.Outcome == sshkeys.UnknownHost && result.Fingerprint != "" {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
				if page := fingerprintsPage(host); page != "" && a.openExternalURL != nil {
					stepButton(tr("See the published ones"), externalLinkIcon, false, func() { a.openExternalURL(page) }).Tooltip(page)
				}
				navButton(tr("It matches: trust and connect")).OnClick(handler(func() { a.trySSHKey(result.Fingerprint) }))
			})
		}
	})
}

func (a *app) sshKeyForm() {
	g := &a.gitReady
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12), settingsCard(0.55, 3)).Children(func() {
		field := func(row, hint string, value *string, secret bool) {
			settingRowInfo(row, hint, func() {
				input := textInput(bind(value)).Password(secret)
				input.OnSubmit(handler(a.makeSSHKey))
				recordedField(input.Element).Label(tr(row)).Style(s.Grow(1))
			})
		}
		field("File name", "It is made in the .ssh folder. Git finds id_ed25519 by itself.", &g.keyName, false)
		field("New passphrase", "Protects the key if somebody gets the file. You then need an SSH agent, or Git cannot use the key. Leave it empty for none.", &g.passphrase, true)
		ui.Show(live(func() bool { return g.passphrase != "" }), func() {
			field("Repeat the passphrase", "", &g.repeated, true)
		})
		problemLine(func() string { return g.keyError })
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel new key")).OnClick(handler(func() {
				g.makingKey, g.passphrase, g.repeated = false, "", ""
			}))
			navPrimaryButton(tr("Make key")).Disabled(live(func() bool { return g.keyBusy })).OnClick(handler(a.makeSSHKey))
		})
	})
}

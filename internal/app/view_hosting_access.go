package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const hostingAccessListHeight float32 = 280

// hostingSettingRow keeps the form compact: explanations live in an info
// badge instead of permanently taking several lines beside each control.
func hostingSettingRow(label, explanation string, control func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.MinHeight(42)).Children(func() {
		ui.Box().Style(s.Width(154)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(tr(label)).Style(s.FontWeight(s.Bold), s.Shrink(1), s.MinWidth(0))
				ui.Box().Style(s.NoShrink(true)).Children(func() { cacheInfoBadge(label, explanation) })
			})
		})
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(control)
	})
}

// hostingAccessModal first presents the saved configurations, then opens a
// separate add/edit layer. Tokens remain in the keychain rather than settings.
func (a *app) hostingAccessModal() {
	c := ui.Current()
	if !a.hostingAccess.open || a.hostingToolPaths.open {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(620), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+8)).
				Role(ui.RoleDialog).Label(tr("Git hosting settings"))
			panel.Children(func() {
				state := &a.hostingAccess
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if state.editing {
						iconButton("Back to configurations", "Back to configurations", backIcon, false, a.closeHostingAccessEditor)
					} else {
						ui.Icon(settingsIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
					}
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						title := "Git hosting settings"
						if state.editing && state.profileID == "" {
							title = "Add Git host"
						} else if state.editing {
							title = "Edit Git host"
						}
						ui.Text(tr(title)).Style(s.FontSize(18), s.FontWeight(s.Bold))
						ui.Text(tr("The token is kept in your system keychain, not in settings.")).
							Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					})
					closeAction := a.closeHostingAccess
					closeTooltip := "Close"
					if state.editing {
						closeAction = a.closeHostingAccessEditor
						closeTooltip = "Close editor and return to configurations"
					}
					iconButton(closeTooltip, "Escape", closeIcon, false, closeAction)
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !state.editing {
					a.hostingAccessList()
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						iconTextButton("Set gh/glab path", "Set gh/glab path", folderIcon, false, a.openHostingToolPaths)
					})
				} else {
					a.hostingAccessEditor()
				}
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if a.confirm == nil && panel.PressedOutside() {
				a.closeHostingAccess()
			} else if a.confirm == nil && back.OverlayShortcut(0, ui.KeyEscape) {
				if a.hostingAccess.editing {
					a.closeHostingAccessEditor()
				} else {
					a.closeHostingAccess()
				}
			}
		})
	})
}

// hostingNoneAppliedWarning is shown while saved configurations exist but this
// repository uses none of them.
const hostingNoneAppliedWarning = "No configuration is applied to this repository. Pull requests, Open on remote and the remote's web links may not work until you select one."

func (a *app) hostingAccessList() {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(tr("Saved configurations")).Style(s.FontWeight(s.Bold), s.Grow(1))
		a.hostingImportButton()
		iconTextButton("Add configuration", "Add a Git host", plusIcon, true, a.beginHostingProfile)
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.hostingAccess.err != "" {
		ui.Text(a.hostingAccess.err).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.hostingAccess.notice != "" {
		ui.Text(a.hostingAccess.notice).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.hostingAccess.repoKey != "" && a.session != nil && len(a.snapshot.Remotes) == 0 &&
		a.hostingAccess.repoKey == hostingBindingKey(a.remoteWebRepositoryKey()) {
		ui.Text(tr("This repository has no remote yet. A configuration chosen now applies once you add one.")).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.hostingAccess.repoKey != "" && len(a.settings.HostingAccounts) > 0 {
		if _, ok := a.hostingBindingForRepository(a.hostingAccess.repoKey); !ok {
			// Nothing is applied: pull requests, Open on remote and the remote's
			// web links have no server or token to use, so say so up front.
			// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(9, 12), s.Background(s.Palette.
				Danger.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(s.Palette.
				Danger.Alpha(0.35)), s.Radius(theme.Radius)).Children(func() {
				ui.Icon(infoIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Danger), s.NoShrink(true))
				ui.Text(tr(hostingNoneAppliedWarning)).Style(s.Grow(1), s.MinWidth(0))
			})
		}
		hint := "Click a configuration to switch this repository to it, or add a new one."
		if _, ok := a.hostingBindingForRepository(a.hostingAccess.repoKey); !ok {
			hint = "Select a configuration for this repository by clicking it, or add a new one."
		}
		ui.Text(tr(hint)).Style(s.TextColor(s.Palette.Accent), s.FontSize(theme.FontSize-1))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(a.settings.HostingAccounts) == 0 {
		// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(hostingAccessListHeight), s.Gap(7), s.Padding(28), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
			Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.BorderStyle(s.Dashed), s.Radius(theme.Radius+5)).Children(func() {
			ui.Icon(settingsIcon).Style(s.FontSize(24), s.TextColor(s.Palette.Accent))
			ui.Text(tr("No Git hosts yet")).Style(s.FontWeight(s.Bold))
			ui.Text(tr("Add a GitHub or GitLab host and keep its token in the system keychain.")).
				Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		})
		return
	}
	bound, hasBinding := a.hostingBindingForRepository(a.hostingAccess.repoKey)
	var editID, deleteID string
	// The card's own configuration is kept, not looked up again by ID, so a
	// button always shares the configuration of the card it sits on.
	var exportAccount, copyAccount *hostingAccount
	// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	var copyServices ui.Services
	ui.ScrollView().Key("hosting-configurations-list").Style(s.Height(hostingAccessListHeight), s.NoShrink(true), s.Width(s.Fill)).
		Label(tr("Git hosting list")).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(2)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, account := range a.settings.HostingAccounts {
				account := account
				// A button on the card is not a click on the card: the card's own
				// click switches the repository to it, which must not also happen
				// when Copy, Export, Edit or Delete is pressed.
				actionClicked := false
				selected := hasBinding && bound.ProfileID == account.ID
				hostMatch := a.hostingAccountFitsRepository(account)
				selectionTooltip := tr("Click to select this configuration")
				if selected {
					selectionTooltip = tr("Click to deselect this configuration")
				}
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				c.Key("hosting-profile:" + account.ID)
				var item ui.Element
				if a.hostingAccess.repoKey != "" {
					item = navButtonBase().Role(ui.RoleCheckBox).Checked(selected).
						Label(trf("Use configuration %s", account.Name)).
						Tooltip(selectionTooltip)
				} else {
					item = ui.Row()
				}
				// With a repository open, only the configuration it uses has a
				// background; the others are bare until pointed at.
				background, border := s.Palette.Surface.Alpha(0.55), s.Palette.Border
				if a.hostingAccess.repoKey != "" {
					background = s.Color{}
					if selected {
						background, border = s.Palette.Success.Alpha(0.14), s.Palette.Success.Alpha(0.5)
					}
				}
				// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
				item.FillWidth().Gap(0).AlignItems(s.Stretch).
					Background(background).Border(1, border).
					Radius(theme.Radius + 3).Clip()
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if a.hostingAccess.repoKey != "" && item.Hovered() {
					if selected {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						item.Background(s.Palette.Success.Alpha(0.2))
					} else {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						item.Background(s.Palette.SurfaceHover)
					}
				}
				item.Children(func() {
					if a.hostingAccess.repoKey != "" {
						barColor := s.Color{}
						if selected {
							barColor = s.Palette.Success
						}
						ui.Box().Style(s.Width(4), s.NoShrink(true), s.AlignSelf(s.Stretch), s.Background(barColor))
					}
					ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10), s.Padding(11, 12)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(34), s.Height(34), s.Radius(theme.Radius+2), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.12))).Children(func() {
							ui.Icon(hostingProviderIcon(hostingProviderName(account.Provider))).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
							nameTooltip := account.Name
							summary := hostingProviderName(account.Provider) + " · " + hostingHostname(account.URL)
							summaryTooltip := summary
							if a.hostingAccess.repoKey != "" {
								nameTooltip = selectionTooltip
								summaryTooltip = selectionTooltip
							}
							ui.Text(account.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(nameTooltip)
							ui.Text(summary).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.SingleLine(true), s.MinWidth(0)).Tooltip(summaryTooltip)
							if a.hostingAccess.repoKey != "" {
								// Every card keeps this third line so a warning never makes one
								// taller than the others.
								warning, color := "\u00a0", s.Palette.TextMuted
								if !hostMatch && !selected {
									warning, color = tr("Different host from this repository"), s.Palette.Danger
								}
								ui.Text(warning).Style(s.TextColor(color), s.FontSize(theme.FontSize-2), s.SingleLine(true), s.MinWidth(0))
							}
						})
						usageButton := navButtonBase().Style(s.Width(30), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.Radius)).
							Label(trf("Repositories using %s", account.Name)).
							Tooltip(trf("Repositories using %s", account.Name))
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if usageButton.Hovered() {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							usageButton.Background(s.Palette.SurfaceHover)
						}
						usageButton.Children(func() {
							ui.Icon(selectCommitsIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
						})
						// TODO(mygo 1.0): this handler changes actionClicked, a.hostingAccess.usageOpen, a.hostingAccess.usageID, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						usageButton.OnClick(func() {
							actionClicked = true
							if a.hostingAccess.usageID == account.ID {
								a.hostingAccess.usageOpen = !a.hostingAccess.usageOpen
							} else {
								a.hostingAccess.usageID = account.ID
								a.hostingAccess.usageOpen = true
							}
						})
						if a.hostingAccess.usageID == account.ID {
							// TODO(mygo 1.0): ui.Popover takes a signal in 1.0, not a pointer: keep a.hostingAccess.usageOpen in a *ui.Signal and pass it
							popover := ui.Popover(usageButton, &a.hostingAccess.usageOpen, func() {
								a.hostingRepositoryUsagePopover(account)
							})
							if popover.Dismissed() {
								a.hostingAccess.usageID = ""
							}
						}
						copyLabel := trf("Copy configuration %s", account.Name)
						// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
						services := c.Services()
						flatIconButton(copyLabel, copyLabel,
							copyIcon, 14, 6, false, func() { actionClicked = true; chosen := account; copyAccount, copyServices = &chosen, services })
						exportLabel := trf("Export configuration %s", account.Name)
						flatIconButton(exportLabel, exportLabel,
							downloadIcon, 14, 6, false, func() { actionClicked = true; chosen := account; exportAccount = &chosen })
						editLabel := trf("Edit configuration %s", account.Name)
						flatIconButton(editLabel, editLabel,
							editIcon, 14, 6, false, func() { actionClicked = true; editID = account.ID })
						deleteTooltip := trf("Delete configuration %s", account.Name)
						flatIconButton(deleteTooltip, deleteTooltip,
							trashIcon, 14, 6, false, func() { actionClicked = true; deleteID = account.ID })
					})
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if a.hostingAccess.repoKey != "" && item.Clicked() && !actionClicked {
					a.toggleHostingBinding(account.ID)
				}
			}
		})
	})
	if exportAccount != nil {
		a.exportHostingProfile(*exportAccount)
	}
	if copyAccount != nil {
		a.copyHostingProfile(*copyAccount, copyServices)
	}
	if editID != "" {
		a.selectHostingProfile(editID)
	}
	if deleteID != "" {
		a.confirmDeleteHostingProfile(deleteID)
	}
}

func (a *app) hostingRepositoryUsagePopover(account hostingAccount) {
	c := ui.Current()
	theme := c.Theme()
	repositories := a.hostingRepositories(account.ID)
	ui.Column().Style(s.Width(310), s.Gap(8), s.Padding(5)).Children(func() {
		ui.Text(trf("Repositories using %s", account.Name)).Style(s.FontWeight(s.Bold), s.Padding(3, 5))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(repositories) == 0 {
			ui.Text(tr("No repositories use this configuration.")).
				Style(s.TextColor(s.Palette.TextMuted), s.Padding(8, 5))
			return
		}
		ui.ScrollView().Key("hosting-usage:"+account.ID).Style(s.Width(s.Fill), s.MaxHeight(220)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, repository := range repositories {
					repository := repository
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					c.Key("hosting-repository:" + repository.Path)
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(6, 5)).Children(func() {
						ui.Icon(folderIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
							ui.Text(repository.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(repository.Name)
							ui.Text(repository.Path).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(repository.Path)
						})
					})
				}
			})
		})
	})
}

func (a *app) hostingAccessEditor() {
	c := ui.Current()
	theme := c.Theme()
	state := &a.hostingAccess
	if state.profileID == "" {
		// A new configuration can be typed in the form, or pasted as JSON.
		a.hostingModeTabs()
		if state.jsonMode {
			a.hostingJSONEditor()
			return
		}
	}
	hostingSettingRow("Provider", "Choose the GitHub, GitLab, Bitbucket or Gitea server type", func() {
		names := []string{"GitLab", "GitHub", "Bitbucket", "Gitea"}
		chosen := hostingProviderName(state.provider)
		// TODO(mygo 1.0): ui.SelectBase takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
		selects := ui.SelectBase(&chosen)
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		selects.Trigger.Grow(1).Padding(7, 10).Gap(8).
			Background(s.Palette.Surface).Border(1, s.Palette.Border).Radius(theme.Radius).
			Label(tr("Hosting provider")).Children(func() {
			ui.Icon(hostingProviderIcon(chosen)).Style(s.FontSize(15))
			ui.Text(chosen).Style(s.Grow(1))
			ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		selects.Popup(func(panel ui.Element) {
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			panel.Padding(4).Background(s.Palette.Surface).Border(1, s.Palette.Border).Radius(theme.Radius)
			for _, name := range names {
				// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				item := selects.Item(name).Padding(7, 10).Gap(8).AlignItems(s.Center)
				if item.Highlighted() {
					item.Background(s.Palette.SurfaceHover)
				}
				item.Children(func() {
					ui.Icon(hostingProviderIcon(name)).Style(s.FontSize(15))
					ui.Text(name).Style(s.SingleLine(true))
				})
			}
		})
		if next := hostingProviderForName(chosen); next != "" && next != state.provider {
			state.provider = next
		}
	})
	hostingSettingRow("Configuration name", "A unique, memorable name for this saved account and token", func() {
		placeholder := defaultHostingProfileName(hostingAccount{Provider: state.provider, URL: state.url})
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep state.name in a *ui.Signal and pass it
		recordedField(ui.TextInput(&state.name)).Label(tr("Configuration name")).Placeholder(placeholder).Style(s.Grow(1)).AutoFocus()
	})
	serverHint, serverPlaceholder := "For example https://gitlab.example.com", "https://gitlab.example.com"
	projectHint, projectPlaceholder := "Optional: enter group/project, or leave empty to use each repository's remote", "group/project"
	if state.provider == hostingProviderBitbucket {
		serverHint, serverPlaceholder = "https://bitbucket.org for Bitbucket Cloud, or your Bitbucket Data Center address", "https://bitbucket.example.com"
		projectHint, projectPlaceholder = "Optional: enter workspace/repository (Cloud) or PROJECT/repository (Data Center), or leave empty to use each repository's remote", "workspace/repository"
	}
	if state.provider == hostingProviderGitea {
		serverHint, serverPlaceholder = "Your Gitea or Forgejo address, such as https://codeberg.org", "https://gitea.example.com"
		projectHint, projectPlaceholder = "Optional: enter owner/repository, or leave empty to use each repository's remote", "owner/repository"
	}
	hostingSettingRow("Server address", serverHint, func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep state.url in a *ui.Signal and pass it
		recordedField(ui.TextInput(&state.url)).Label(tr("Server address")).
			Placeholder(tr(serverPlaceholder)).Style(s.Grow(1))
	})
	hostingSettingRow("Project", projectHint, func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep state.project in a *ui.Signal and pass it
		recordedField(ui.TextInput(&state.project)).Label(tr("Project path")).
			Placeholder(tr(projectPlaceholder)).Style(s.Grow(1))
	})
	hostingSettingRow("Remote host", "Optional: use this when the Git remote has another host name, such as git.example.com", func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep state.alias in a *ui.Signal and pass it
		recordedField(ui.TextInput(&state.alias)).Label(tr("Git remote host")).
			Placeholder(tr("git.example.com")).Style(s.Grow(1))
	})
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for i := range state.webRemotes {
		label := "Web address"
		if len(state.webRemotes) > 1 {
			label = "Web · " + state.webRemotes[i].name
		}
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("hosting-web:" + state.webRemotes[i].name)
		hostingSettingRow(label, "Optional: the repository page used by Open on remote and Copy web URL. Leave it empty to derive it from the Git remote", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep state.webRemotes[i].url in a *ui.Signal and pass it
			recordedField(ui.TextInput(&state.webRemotes[i].url)).Label(trf("Web address of remote %s", state.webRemotes[i].name)).
				Placeholder(tr("https://git.example.com/group/project")).Style(s.Grow(1))
		})
	}
	hostingSettingRow("Issue link", "The project issue-list page opened by the Issues toolbar button", func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep state.issuesURL in a *ui.Signal and pass it
		recordedField(ui.TextInput(&state.issuesURL)).Label(tr("Issue link")).
			Placeholder(tr("https://github.example.com/group/project/issues")).Style(s.Grow(1))
	})
	hostingSettingRow("Description issue link", "Turns #1234 in descriptions into a link; use {id} for the issue number", func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep state.issueLink in a *ui.Signal and pass it
		recordedField(ui.TextInput(&state.issueLink)).Label(tr("Issue link in descriptions")).
			Placeholder(tr("https://tracker.example.com/view?id={id}")).Style(s.Grow(1))
	})
	hint := "Optional: paste a personal access token (read_api is enough to browse). Leave it empty to use the login of gh or glab"
	if state.provider == hostingProviderBitbucket {
		hint = "Bitbucket access is read-only and has no CLI login, so add a token with read access (anonymous requests are heavily rate limited). Cloud: email:API token with repository and pull request read scopes. Data Center: an HTTP access token with repository read"
	}
	if state.provider == hostingProviderGitea {
		hint = "Gitea and Forgejo have no CLI login, so add an access token with the read:repository and read:user scopes"
	}
	if state.hasToken {
		hint = "A token is saved. It is hidden until you press the eye"
	}
	hostingSettingRow("Access token", hint, func() {
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep state.token in a *ui.Signal and pass it
			input := recordedField(ui.TextInput(&state.token)).Label(tr("Access token")).
				Placeholder(tr("Optional · not stored in settings")).Style(s.Grow(1))
			if !state.showToken {
				input.Password()
			}
			eye, tip := eyeIcon, "Show token"
			if state.showToken {
				eye, tip = eyeOffIcon, "Hide token"
			}
			iconButton(tip, tip, eye, false, func() { state.showToken = !state.showToken })
			iconButton("Copy token", "Copy the token", copyIcon, strings.TrimSpace(state.token) == "",
				func() { a.notifyCopied(a.services, "access token", strings.TrimSpace(state.token)) })
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if count := a.hostingBindingCount(state.profileID); count > 0 {
		ui.Text(trf("Used by %d repositories; changes apply to all of them.", count)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
	}
	ui.Text(tr("Applies to local repositories. SSH workspaces keep using the remote machine's own login.")).
		Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if state.err != "" {
		ui.Text(state.err).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if state.notice != "" {
		noticeColor := s.Palette.TextMuted
		if state.noticeOK {
			noticeColor = s.Palette.Success
		}
		ui.Text(state.notice).Style(s.TextColor(noticeColor), s.FontSize(theme.FontSize-1))
	}
	// Checking and removing the token sit on the left, the way out of the
	// dialog on the right.
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			iconTextButtonState("Test connection", "Check the server and token", plugIcon, false, state.busy, a.testHostingAccess)
			if state.hasToken {
				iconTextButtonState("Remove token", "Delete the saved token from the keychain", trashIcon, false, state.busy, a.removeHostingToken)
			}
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			compactTextButton(dialogSecondaryButton("")).Label(tr("Cancel")).Style(s.Gap(6)).
				Tooltip(tr("Return to configurations without saving")).Children(func() {
				ui.Icon(closeIcon).Style(s.FontSize(14))
				ui.Text(tr("Cancel"))
			}).OnClick(a.closeHostingAccessEditor)
			saveLabel := "Save"
			if state.repoKey != "" {
				saveLabel = "Save & use"
			}
			iconTextButtonState(saveLabel, "Save the configuration and token, using it for this repository when one is selected", commandSuccessIcon, true, state.busy, a.saveHostingAccess)
		})
	})
}

// hostingModeTabs switches the add dialog between the form and a box for a
// configuration pasted as JSON.
func (a *app) hostingModeTabs() {
	c := ui.Current()
	theme := c.Theme()
	state := &a.hostingAccess
	active := 0
	if state.jsonMode {
		active = 1
	}
	shown := active
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Role(ui.RoleGroup).Label(tr("Add a configuration")).Children(func() {
		// TODO(mygo 1.0): ui.TabsBase takes a signal in 1.0, not a pointer: keep active in a *ui.Signal and pass it
		tabs := ui.TabsBase(&active)
		recordedInput(tabs.List)
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		tabs.List.Gap(2).Padding(1, 0, 5, 0).Children(func() {
			for index, name := range []string{"Form", "JSON"} {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				c.Key("hosting-mode:" + name)
				// TODO(mygo 1.0): .Tab() takes no index in 1.0: the first call makes tab 0, the next tab 1, so call it in their order (it was index)
				// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
				tab := tabs.Tab().Gap(6).Padding(5, 14).Radius(theme.Radius).Label(tr(name))
				if index == shown {
					tab.Background(s.Palette.Surface)
				} else if tab.Hovered() {
					tab.Background(s.Palette.SurfaceHover)
				}
				tab.Children(func() {
					icon := editIcon
					if index == 1 {
						icon = fileBracesIcon
					}
					ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr(name)).Style(s.SingleLine(true))
				})
			}
		})
		ui.Box().Style(s.Height(1), s.Background(s.Palette.Border))
	})
	if active != shown {
		state.jsonMode = active == 1
		state.err, state.notice = "", ""
	}
}

// hostingJSONEditor takes a configuration pasted as JSON, in the file format
// Export and Copy make, and adds and applies it as a new configuration.
func (a *app) hostingJSONEditor() {
	c := ui.Current()
	theme := c.Theme()
	state := &a.hostingAccess
	ui.Text(tr("Paste a configuration as JSON. It is checked, added as a new configuration and applied at once.")).
		Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
	// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep state.jsonText in a *ui.Signal and pass it
	ui.TextArea(&state.jsonText).
		Placeholder(hostingJSONExample()).Label(tr("Configuration JSON")).
		Style(s.Width(s.Fill), s.Height(230), s.Font("monospace"))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if state.err != "" {
		ui.Text(state.err).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
	}
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
		compactTextButton(dialogSecondaryButton("")).Label(tr("Cancel")).Style(s.Gap(6)).
			Tooltip(tr("Return to configurations without saving")).Children(func() {
			ui.Icon(closeIcon).Style(s.FontSize(14))
			ui.Text(tr("Cancel"))
		}).OnClick(a.closeHostingAccessEditor)
		iconTextButtonState("Apply", "Check the JSON, add it as a new configuration and apply it", commandSuccessIcon, true,
			strings.TrimSpace(state.jsonText) == "" || state.busy, a.applyHostingJSON)
	})
}

// applyHostingJSON checks the pasted text with the same rules as an imported
// file, then adds and applies what it holds.
func (a *app) applyHostingJSON() {
	state := &a.hostingAccess
	imports, err := parseHostingTransfer([]byte(state.jsonText))
	if err != nil {
		state.err = safeError(err)
		return
	}
	state.jsonText = ""
	a.addImportedHostingProfiles(imports)
}

// hostingJSONExample is the shape the JSON box asks for. It is built, not
// written as one literal, because it is sample data and not text to translate.
func hostingJSONExample() string {
	return strings.Join([]string{
		"{",
		`  "provider": "gitlab",`,
		`  "url": "https://gitlab.example.com",`,
		`  "token": "…"`,
		"}",
	}, "\n")
}

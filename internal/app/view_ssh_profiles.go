package app

import (
	"os"
	"path"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) sshProfileSettings() {
	c := ui.Current()
	settingsSection(func() {
		settingsGroup(remotesIcon, "SSH profiles", "Remote Git workspaces, without credentials in settings")
		if a.ssh.profileFormOpen {
			a.sshProfileForm()
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr("Passwords and key passphrases use the system keychain when available.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().FontSize-1), s.Grow(1))
			iconTextButton("Add SSH profile", "Create an SSH connection profile", plusIcon, false, func() {
				a.openSSHProfileForm("")
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.settings.SSHProfiles) == 0 {
			// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(c.Theme().Radius + 5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Gap(7), s.Padding(24), s.Align(s.Center), s.Background(s.Palette.
				Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.BorderStyle(s.Dashed), s.Radius(c.Theme().Radius+5)).Children(func() {
				ui.Icon(remotesIcon).Style(s.FontSize(24), s.TextColor(s.Palette.Accent))
				ui.Text(tr("No SSH profiles yet")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Add a host to open a Git folder on it from Home.")).
					Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
			return
		}
		var editID, deleteID string
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, profile := range a.settings.SSHProfiles {
			profile := profile
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			c.Key("ssh-profile:" + profile.ID)
			// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(c.Theme().Radius + 3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(11, 12), s.Background(s.Palette.
				Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(c.Theme().Radius+3)).Children(func() {
				// TODO(mygo 1.0): .Radius(c.Theme().Radius + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(34), s.Height(34), s.Radius(c.Theme().Radius+2), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
					Accent.Alpha(0.12))).Children(func() {
					ui.Icon(remotesIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
				})
				ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
					ui.Text(profile.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
					// TODO(mygo 1.0): .FontSize(c.Theme().FontSize - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(sshProfileSummary(profile)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(c.Theme().FontSize-2), s.SingleLine(true)).Tooltip(sshProfileSummary(profile))
				})
				// TODO(mygo 1.0): this handler changes editID, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				navButton(tr("Edit")).Label(trf("Edit SSH profile %s", profile.Name)).OnClick(func() {
					editID = profile.ID
				})
				// TODO(mygo 1.0): this handler changes deleteID, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				navButton(tr("Delete")).Label(trf("Delete SSH profile %s", profile.Name)).OnClick(func() {
					deleteID = profile.ID
				})
			})
		}
		if editID != "" {
			a.openSSHProfileForm(editID)
		}
		if deleteID != "" {
			a.deleteSSHProfile(deleteID)
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		}
	})
}

// sshProfileForm is shared by Settings and Home's first-profile flow. Sensitive
// values are write-only drafts: editing never loads an existing secret into a
// visible field, and an empty field keeps the stored value.
func (a *app) sshProfileForm() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(s.Palette.Surface.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(14), s.Background(s.Palette.Surface.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius+5)).Children(func() {
		title := tr("Add SSH profile")
		if a.ssh.profileDraft.ID != "" {
			title = tr("Edit SSH profile")
		}
		ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(16))
		settingRow("Profile name", "A label for this connection", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.ssh.profileDraft.Name in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.ssh.profileDraft.Name)).Label(tr("SSH profile name")).
				Placeholder("Production").Style(s.Grow(1)).AutoFocus()
		})
		settingRow("Host", "DNS name or IP address, without a port", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.ssh.profileDraft.Host in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.ssh.profileDraft.Host)).Label(tr("SSH host")).
				Placeholder("server.example.com").Style(s.Grow(1))
		})
		settingRow("Username", "Remote login name", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.ssh.profileDraft.Username in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.ssh.profileDraft.Username)).Label(tr("SSH username")).
				Placeholder("git").Style(s.Grow(1))
		})
		settingRow("Port", "SSH defaults to 22", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.ssh.profileDraft.Port in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.ssh.profileDraft.Port)).Label(tr("SSH port")).
				Placeholder("22").Style(s.Width(110))
		})
		settingRow("Authentication", "Agent, private key, or password", func() {
			a.sshAuthModeSelect()
		})
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch a.ssh.profileDraft.AuthMode {
		case sshAuthKey:
			settingRow("Private key", "A path on this machine", func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.ssh.profileDraft.PrivateKeyPath in a *ui.Signal and pass it
				recordedField(ui.TextInput(&a.ssh.profileDraft.PrivateKeyPath)).Label(tr("SSH private-key path")).
					Placeholder("~/.ssh/id_ed25519").Style(s.Grow(1))
			})
			settingRow("Key passphrase", "Leave blank to keep the saved passphrase", func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.ssh.profileDraft.Passphrase in a *ui.Signal and pass it
				recordedField(ui.TextInput(&a.ssh.profileDraft.Passphrase)).Label(tr("SSH private-key passphrase")).
					Placeholder(tr("Not stored in settings")).Password(true).Style(s.Grow(1))
			})
		case sshAuthPassword:
			settingRow("Password", "Leave blank to keep the saved password", func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.ssh.profileDraft.Password in a *ui.Signal and pass it
				recordedField(ui.TextInput(&a.ssh.profileDraft.Password)).Label(tr("SSH password")).
					Placeholder(tr("Not stored in settings")).Password(true).Style(s.Grow(1))
			})
		}
		settingRow("Default remote folder", "Absolute, ~, or ~/folder", func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.ssh.profileDraft.DefaultRoot in a *ui.Signal and pass it
			recordedField(ui.TextInput(&a.ssh.profileDraft.DefaultRoot)).Label(tr("SSH default remote folder")).
				Placeholder("~/src/project").Style(s.Grow(1))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !validSSHRoot(a.ssh.profileDraft.DefaultRoot) {
			ui.Text(tr("Use an absolute POSIX path, ~, or a path beginning with ~/.")).
				Style(s.TextColor(s.Palette.Warning), s.FontSize(theme.FontSize-1))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.ssh.profileFormError != "" {
			ui.Text(a.ssh.profileFormError).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.ssh.profileFormNotice != "" {
			ui.Text(a.ssh.profileFormNotice).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		}
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
			navButton(tr("Test connection")).Disabled(a.ssh.profileTestBusy).OnClick(func() {
				a.testSSHProfile()
			})
			dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel SSH profile form")).OnClick(func() {
				a.closeSSHProfileForm()
			})
			navPrimaryButton(tr("Save SSH profile")).OnClick(func() {
				a.submitSSHProfileForm()
			})
		})
	})
}

// sshAuthModeSelect keeps persisted SSH mode IDs stable while presenting each
// choice in the interface language, just like the language picker does.
func (a *app) sshAuthModeSelect() {
	modes := []string{sshAuthAgent, sshAuthKey, sshAuthPassword}
	names := make([]string, len(modes))
	for index, mode := range modes {
		names[index] = sshAuthModeName(mode)
	}
	current := sshAuthModeName(a.ssh.profileDraft.AuthMode)
	chosen := current
	// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
	recordedInput(ui.Select(&chosen, names)).Label(tr("SSH authentication")).Style(s.Grow(1))
	if chosen == current {
		return
	}
	for index, name := range names {
		if name == chosen {
			a.ssh.profileDraft.AuthMode = modes[index]
			return
		}
	}
}

func sshAuthModeName(mode string) string {
	switch mode {
	case sshAuthAgent:
		return tr("SSH agent")
	case sshAuthKey:
		return tr("Private key")
	case sshAuthPassword:
		return tr("Password")
	default:
		return mode
	}
}

// sshWorkspaceModal is Home's remote launcher and folder browser.
func (a *app) sshWorkspaceModal() {
	c := ui.Current()
	if !a.ssh.workspaceOpen {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(760), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+8)).
				Role(ui.RoleDialog).Label(tr("Open SSH workspace"))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(36), s.Height(36), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
						Accent.Alpha(0.14))).Children(func() {
						ui.Icon(remotesIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr("Open SSH workspace")).Style(s.FontSize(19), s.FontWeight(s.Bold))
						ui.Text(tr("Choose a profile and a remote Git folder")).
							Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					})
					iconButton("Close SSH workspace", "Escape", closeIcon, false, a.closeSSHWorkspacePicker)
				})
				ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(2)).Children(func() {
						if a.ssh.profileFormOpen {
							a.sshProfileForm()
							return
						}
						a.sshWorkspaceProfiles()
					})
				})
			})
			// The host-key dialog owns input while a handshake waits. Its
			// separate overlay is outside this panel, even when it overlaps it.
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if a.ssh.hostKeyPrompt == nil && a.confirm == nil && (panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape)) {
				a.closeSSHWorkspacePicker()
			}
		})
	})
}

func (a *app) sshWorkspaceProfiles() {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(tr("SSH profiles")).Style(s.FontWeight(s.Bold), s.Grow(1))
		iconTextButton("New SSH profile", "Create a profile without leaving Home", plusIcon, false, func() {
			a.openSSHProfileForm("")
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(a.settings.SSHProfiles) == 0 {
		ui.Text(tr("No SSH profiles yet. Create one to continue.")).Style(s.TextColor(s.Palette.TextMuted))
		return
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, profile := range a.settings.SSHProfiles {
		profile := profile
		selected := profile.ID == a.ssh.workspaceProfileID
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("ssh-workspace-profile:" + profile.ID)
		button := navButtonBase().Style(s.Width(s.Fill), s.Padding(11, 12), s.Gap(10), s.Align(s.Center), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Radius(theme.Radius+3)).Role(ui.RoleRadio).Checked(selected).Label(trf("Use SSH profile %s", profile.Name))

		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if selected {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			button.Background(s.Palette.Accent.Alpha(0.13)).Border(1, s.Palette.Accent.Alpha(0.55))
		} else if button.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			button.Background(s.Palette.SurfaceHover)
		}
		button.Children(func() {
			ui.Icon(remotesIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(profile.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(sshProfileSummary(profile)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.SingleLine(true))
			})
			if selected {
				ui.Icon(commitIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
			}
		})
		button.OnClick(func() {
			a.selectSSHWorkspaceProfile(profile.ID)
		})
	}
	ui.Divider()
	ui.Column().Style(s.Gap(5)).Children(func() {
		ui.Text(tr("Remote folder")).Style(s.FontWeight(s.Bold))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.ssh.workspaceRoot in a *ui.Signal and pass it
			input := recordedField(ui.TextInput(&a.ssh.workspaceRoot)).Label(tr("SSH workspace remote folder")).
				Placeholder("/home/user/project").Style(s.Grow(1))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if input.Changed() {
				a.editSSHFolderPath()
			}
			input.OnSubmit(func() {
				a.loadSSHFolder(a.ssh.workspaceRoot, false, false)
			})
			flatIconButton("Browse remote folder", "Browse remote folder", folderOpenIcon, 16, 6, a.ssh.workspaceResolving, func() { a.loadSSHFolder(a.ssh.workspaceRoot, false, false) })
		})
		ui.Text(tr("Use an absolute POSIX path, ~, or a path beginning with ~/.")).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
	})
	a.sshFolderBrowser()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.ssh.workspaceError != "" {
		ui.Text(a.ssh.workspaceError).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if selected, ok := a.selectedSSHProfile(); ok {
		ui.Textf("%s · %s", selected.Name, sshAuthModeName(string(selected.AuthMode))).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
	}
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel SSH workspace")).OnClick(func() {
			a.closeSSHWorkspacePicker()
		})
		navPrimaryButton(tr("Open")).Disabled(a.ssh.workspaceResolving || a.ssh.workspaceProfileID == "").
			Label(tr("Open selected SSH workspace")).OnClick(func() {
			a.openSelectedSSHWorkspace()
		})
	})
}

func (a *app) sshFolderBrowser() {
	c := ui.Current()
	busy := a.ssh.workspaceResolving
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep a.ssh.browser.AllowInit in a *ui.Signal and pass it
		// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
		recordedInput(ui.Switch(&a.ssh.browser.AllowInit)).Label(tr("Allow creating a Git repository")).Disabled(busy)
		ui.Text(tr("Allow creating a Git repository"))
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.ssh.browser.AllowInit {
		ui.Text(tr("Open creates a Git repository here if needed.")).Style(s.TextColor(s.Palette.TextMuted))
	}
	listing := a.ssh.browser.Listing
	ui.Text(a.ssh.workspaceRoot).Style(s.SingleLine(true), s.FontWeight(s.Bold)).Tooltip(a.ssh.workspaceRoot)
	virtual := !busy && listing.Root != "" && len(listing.Entries) > 0
	parentRows := 0
	if virtual && listing.Root != "/" {
		parentRows = 1
	}
	browser := ui.ScrollView()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if virtual {
		// Only visible directory entries are built. Large remote folders must
		// not turn hover and unrelated updates into thousands of new widgets.
		a.ssh.browser.List.Key = func(row int) any {
			if parentRows == 1 && row == 0 {
				return "ssh-browser-parent"
			}
			return "ssh-browser:" + listing.Entries[row-parentRows].Name()
		}
		a.ssh.browser.List.Label = func(row int) string {
			if parentRows == 1 && row == 0 {
				return tr("Parent folder")
			}
			return listing.Entries[row-parentRows].Name()
		}
		// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
		browser = ui.List(&a.ssh.browser.List, len(listing.Entries)+parentRows).Style(s.Padding(6))
	}
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	browser.Label(tr("Remote folder contents")).Height(180).FillWidth().Border(1, s.Palette.Border).Radius(c.Theme().Radius).PopoverMenu(a.sshBrowserContextMenu)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if virtual {
		// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
		browser.Rows(func(row ui.ListRow) {
			if parentRows == 1 && row.Index == 0 {
				a.sshBrowserFolderRow(row.Context, "..", tr("Parent folder"), path.Dir(listing.Root), busy)
				return
			}
			entry := listing.Entries[row.Index-parentRows]
			if entry.IsDir() || entry.Mode()&os.ModeSymlink != 0 {
				a.sshBrowserFolderRow(row.Context, entry.Name(), trf("Browse remote folder %s", entry.Name()), path.Join(listing.Root, entry.Name()), busy)
			} else {
				ui.Text(row.Context, entry.Name()).Style(s.SingleLine(true), s.TextColor(s.Palette.TextMuted), s.Padding(6, 8)).Tooltip(entry.Name())
			}
		})
	} else {
		browser.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(6)).Children(func() {
				if busy || listing.Root == "" {
					ui.Row().Style(s.Width(s.Fill), s.MinHeight(166), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
						if busy {
							ui.Spinner().Label(tr("Loading remote folder…"))
							ui.Text(tr("Loading remote folder…")).Style(s.TextColor(s.Palette.TextMuted))
						} else {
							ui.Text(tr("No folder loaded")).Style(s.TextColor(s.Palette.TextMuted))
						}
					})
					return
				}
				if listing.Root != "/" {
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					c.Key("ssh-browser-parent")
					a.sshBrowserFolderRow("..", tr("Parent folder"), path.Dir(listing.Root), busy)
				}
				ui.Text(tr("This folder is empty")).Style(s.TextColor(s.Palette.TextMuted))
			})
		})
	}
	if busy || listing.Root == "" {
		return
	}
	a.sshBrowserCreateForm()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if listing.Repository {
		ui.Text(tr("This folder is managed by Git")).Style(s.TextColor(s.Palette.Accent))
	} else {
		ui.Text(tr("This folder is not a Git repository")).Style(s.TextColor(s.Palette.Warning))
	}
}

func (a *app) sshBrowserFolderRow(name, label, target string, busy bool) {
	c := ui.Current()
	// TODO(mygo 1.0): .Radius(c.Theme().Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	button := navButtonBase().Label(label).Tooltip(target).Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(8), s.Align(s.Center), s.Radius(c.Theme().Radius)).Disabled(busy).
		OnClick(func() { a.loadSSHFolder(target, false, false) })
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.Children(func() {
		ui.Icon(folderOpenIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
		ui.Text(name).Style(s.SingleLine(true), s.Grow(1))
	})
}

func (a *app) sshBrowserContextMenu(m *ui.Menu) {
	disabled := a.ssh.workspaceResolving || a.ssh.browser.Listing.Root == "" || a.ssh.workspaceRoot != a.ssh.browser.Listing.Root
	m.Item(tr("New Folder")).Disabled(disabled).OnClick(func() {
		a.beginSSHBrowserCreate(true)
	})
	m.Item(tr("New File")).Disabled(disabled).OnClick(func() {
		a.beginSSHBrowserCreate(false)
	})
}

func (a *app) sshBrowserCreateForm() {
	if !a.ssh.browser.CreateOpen {
		return
	}
	ui.Column().Style(s.Gap(6)).Children(func() {
		title := "New File"
		if a.ssh.browser.CreateDirectory {
			title = "New Folder"
		}
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
		ui.Text(a.ssh.browser.CreateRoot).Style(s.SingleLine(true)).Tooltip(a.ssh.browser.CreateRoot)
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.ssh.browser.CreateName in a *ui.Signal and pass it
		input := recordedField(ui.TextInput(&a.ssh.browser.CreateName)).Label(tr("Name")).AutoFocus()
		input.OnSubmit(func() {
			a.submitSSHBrowserCreate()
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel creating remote entry")).OnClick(func() { a.ssh.browser.CreateOpen = false })
			navPrimaryButton(tr("Create")).Label(tr("Create remote entry")).OnClick(a.submitSSHBrowserCreate)
		})
	})
}

package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const terminalNameLimit = 80

func (a *app) openTerminalRename(id uint64) {
	_, session := a.terminalSessionByID(id)
	if session == nil {
		return
	}
	a.term.renameID = id
	a.term.renameGroup = 0
	a.term.renameName = session.name
}

func (a *app) openTerminalGroupRename(group uint64) {
	if a.terminalGroupSession(group) == nil {
		return
	}
	a.term.renameID = 0
	a.term.renameGroup = group
	a.term.renameName = a.term.groupNames[group]
}

func (a *app) closeTerminalRename() {
	a.term.renameID = 0
	a.term.renameGroup = 0
	a.term.renameName = ""
}

func (a *app) beginTerminalRename() {
	name := normalizedTerminalName(a.term.renameName)
	if group := a.term.renameGroup; group != 0 {
		if a.terminalGroupSession(group) == nil {
			a.closeTerminalRename()
			return
		}
		if name == "" {
			delete(a.term.groupNames, group)
		} else {
			if a.term.groupNames == nil {
				a.term.groupNames = make(map[uint64]string)
			}
			a.term.groupNames[group] = name
		}
		a.closeTerminalRename()
		return
	}
	_, session := a.terminalSessionByID(a.term.renameID)
	if session == nil {
		a.closeTerminalRename()
		return
	}
	session.name = name
	a.closeTerminalRename()
}

func normalizedTerminalName(value string) string {
	name := strings.TrimSpace(value)
	runes := []rune(name)
	if len(runes) > terminalNameLimit {
		name = string(runes[:terminalNameLimit])
	}
	return name
}

// terminalRenameModal changes only the card's label. The shell process, its
// OSC title and its working directory remain independent of this name.
func (a *app) terminalRenameModal() {
	c := ui.Current()
	var session *terminalSessionState
	if a.term.renameGroup != 0 {
		session = a.terminalGroupSession(a.term.renameGroup)
	} else {
		_, session = a.terminalSessionByID(a.term.renameID)
	}
	if session == nil {
		return
	}
	theme := c.Theme()
	defaultSession := *session
	defaultSession.name = ""
	placeholder := terminalSessionLabel(&defaultSession)
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(440), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Rename terminal"))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
						Accent.Alpha(0.14))).Children(func() {
						ui.Icon(editIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr("Rename terminal")).Style(s.FontSize(17), s.FontWeight(s.Bold))
						ui.Text(tr("Give this terminal a name of its own.")).
							Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					})
					iconButton("Close rename form", "Escape", closeIcon, false, a.closeTerminalRename)
				})
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text(tr("Terminal name")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.term.renameName in a *ui.Signal and pass it
					input := recordedField(ui.TextInput(&a.term.renameName)).
						Label(tr("Terminal name")).Placeholder(placeholder).AutoFocus()
					input.OnSubmit(func() {
						a.beginTerminalRename()
					})
				})
				ui.Text(tr("This only changes the terminal tab label; the shell and its working directory are unchanged.")).
					Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
				ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text(trf("Up to %d characters. Leave it empty to show the default name again.", terminalNameLimit)).
						Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1))
					dialogSecondaryButton(tr("Cancel")).OnClick(func() {
						a.closeTerminalRename()
					})
					navPrimaryButton(tr("Save name")).OnClick(func() {
						a.beginTerminalRename()
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeTerminalRename()
			}
		})
	})
}

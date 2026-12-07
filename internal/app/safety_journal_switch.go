package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// setSafetyJournal asks to turn the recovery point that precedes most actions on
// or off. Turning it off is immediate. Turning it on first says what it costs and
// waits for the answer: it stays off unless the user confirms. With it off,
// actions run without being backed up or listed for Undo.
func (a *app) setSafetyJournal(enabled bool) {
	if enabled && !a.settings.EnableSafetyJournal {
		// Whoever flips the switch, wherever it is, is told what it costs first.
		a.showSafetyJournalWarning = true
		return
	}
	a.applySafetyJournal(enabled)
}

// applySafetyJournal puts the choice in force and saves it.
func (a *app) applySafetyJournal(enabled bool) {
	a.settings.EnableSafetyJournal = enabled
	a.applySettingsChange()
}

// safetyJournalWarningModal asks before the journal is turned on, and says it can
// make some actions very slow. Dismissing it leaves the journal off.
func (a *app) safetyJournalWarningModal() {
	c := ui.Current()
	if !a.showSafetyJournalWarning {
		return
	}
	theme := c.Theme()
	close := func() { a.showSafetyJournalWarning = false }
	ui.Overlay(func() {
		// Its own identity, so that it stays above the Settings dialog it can be
		// raised from and receives the pointer there, as the confirmation does.
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("safety-journal-question")
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(500), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Turn on the safety journal?"))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					// TODO(mygo 1.0): .Background(s.Palette.Warning.Alpha(0.16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
						Warning.Alpha(0.16))).Children(func() {
						ui.Icon(softResetIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Warning))
					})
					ui.Text(tr("Turn on the safety journal?")).Style(s.FontSize(17), s.FontWeight(s.Bold), s.Grow(1))
				})
				ui.Text(tr("Before most actions the app would save a recovery point of your working tree, so they can be undone.")).
					Style(s.TextColor(s.Palette.TextMuted))
				// TODO(mygo 1.0): .Background(s.Palette.Warning.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(s.Palette.Warning.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Align(s.Start), s.Gap(8), s.Padding(9, 11), s.Background(s.Palette.
					Warning.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(s.Palette.
					Warning.Alpha(0.5)), s.Radius(theme.Radius)).Children(func() {
					ui.Text(tr("In a large repository this can make some operations very slow, such as checkout, merge, deleting a branch or dropping a stash. You can turn it off again at any time.")).
						Style(s.Grow(1), s.MinWidth(0))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Justify(s.End)).Children(func() {
					dialogSecondaryButton(tr("Not now")).OnClick(func() {
						close()
					})
					navPrimaryButton(tr("Turn it on")).OnClick(func() {
						close()
						a.applySafetyJournal(true)
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				close()
			}
		})
	})
}

// safetyJournalEnabled is the window's current choice.
func (a *app) safetyJournalEnabled() bool {
	return a.settings.EnableSafetyJournal
}

// safetyJournalSetting is the Behavior page's switch for the journal.
func (a *app) safetyJournalSetting() {
	c := ui.Current()
	theme := c.Theme()
	enabled := a.safetyJournalEnabled()
	ui.Column().Style(s.Gap(6)).Children(func() {
		if settingsSwitch("Safety journal", "Save a recovery point before actions so they can be undone", &enabled) {
			a.setSafetyJournal(enabled)
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		}
		ui.Text(tr("Commit, amend, stash, rebase, soft and mixed reset, checkout, merge, branch changes and similar actions run faster while it is off, but no recovery point is saved for them. Staging, discarding selected lines, hard reset, Continue, Skip and Abort can still be recovered.")).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.MaxWidth(480))
	})
}

// safetyJournalToggle is the switch on the Recovery & checkpoints bottom bar,
// switch first and label after, as the Settings switches read. It turns the
// journal off or on from the place that shows it.
func (a *app) safetyJournalToggle() {
	enabled := a.safetyJournalEnabled()
	tooltip := "Turn the safety journal off"
	if !enabled {
		tooltip = "Turn the safety journal on"
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		if settingsSwitchControl("Safety journal", tooltip, &enabled) {
			a.setSafetyJournal(enabled)
		}
	})
}

// safetyJournalHeaderButton is the Changes header's switch for the journal. It
// shows the state at a glance (filled while on) and, on hover, says what the
// journal does and what it costs, so the choice is an informed one.
func (a *app) safetyJournalHeaderButton() {
	c := ui.Current()
	theme := c.Theme()
	enabled := a.safetyJournalEnabled()
	button := navButtonBase().Style(s.Padding(5), s.Radius(theme.Radius))
	barMember(button)
	button.Label(tr("Safety journal")).Checked(enabled)
	// Off reads as greyed out, so the bar shows at a glance that no recovery
	// point is being taken; hovering brings it back up to be clicked.
	color := s.Palette.TextMuted.Alpha(0.4)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if enabled {
		color = s.Palette.Accent
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.Accent.Alpha(0.14))
	} else if button.Hovered() {
		color = s.Palette.TextMuted
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.Children(func() {
		// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(softResetIcon).Style(s.FontSize(15), s.TextColor(color))
	})
	title := tr("Safety journal is off")
	body := tr("Staging and discarding selected lines can always be undone with Ctrl+Z. With this off, commit, stash, discarding whole files, checkout, merge, revert and branch changes take no recovery point and run faster. Click to turn it on.")
	if enabled {
		title = tr("Safety journal is on")
		body = tr("Staging and discarding selected lines can always be undone with Ctrl+Z. With this on, commit, stash, discarding whole files, checkout, merge, revert and branch changes are also backed up first, which costs time on each of them. Click to turn it off.")
	}
	richTooltip(button, richTip{Title: title, Body: body})
	button.OnClick(func() {
		a.setSafetyJournal(!enabled)
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	})
}

// safetyJournalOffNotice says plainly that nothing is being backed up, with a
// button to turn the journal back on.
func (a *app) safetyJournalOffNotice() {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(s.Palette.Warning.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(s.Palette.Warning.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(9, 12), s.Background(s.Palette.
		Warning.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Warning.Alpha(0.45)), s.Radius(theme.Radius)).Children(func() {
		ui.Icon(softResetIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Warning))
		ui.Text(tr("The safety journal is off. Commit, stash, checkout, merge and similar actions are not backed up. Staging and discarding selected lines can still be undone.")).
			Style(s.FontSize(theme.FontSize-1), s.Grow(1), s.MinWidth(0))
		compactTextButton(navButton(tr("Turn on"))).Label(tr("Turn the safety journal on")).OnClick(func() {
			a.setSafetyJournal(true)
		})
	})
}

// journalStatusColor is the dot that leads a journal card: what the entry
// means at a glance.
func journalStatusColor(theme *ui.Theme, record repository.OperationRecord) s.Color {
	switch {
	case record.CanUndo():
		return theme.Success
	case record.Status == repository.OperationFailed:
		return theme.Danger
	case record.Status == repository.OperationInterrupted || record.Status == repository.OperationPending ||
		record.UndoStartedAt != 0:
		return theme.Warning
	}
	return theme.TextMuted
}

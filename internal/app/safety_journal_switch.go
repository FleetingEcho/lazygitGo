package app

import (
	"github.com/egoist/mygo/legacy/ui"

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
func (a *app) safetyJournalWarningModal(c *ui.Context) {
	if !a.showSafetyJournalWarning {
		return
	}
	theme := c.Theme()
	close := func() { a.showSafetyJournalWarning = false }
	ui.Overlay(c, func() {
		// Its own identity, so that it stays above the Settings dialog it can be
		// raised from and receives the pointer there, as the confirmation does.
		c.Key("safety-journal-question")
		back := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Justify(ui.Center).AlignItems(ui.Center).
			Background(ui.RGBA(0, 0, 0, 0.35)).Modal()
		modalEnter(c, back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column(c).Width(500).MaxWidthPercent(92).
				Padding(22).Gap(16).Background(theme.Background).
				Border(1, theme.Border).Radius(theme.Radius + 4).
				Role(ui.RoleDialog).Label(tr("Turn on the safety journal?"))
			panel.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Box(c).Size(34, 34).Radius(9).Center().
						Background(theme.Warning.Alpha(0.16)).Children(func() {
						ui.Icon(c, softResetIcon).FontSize(18).TextColor(theme.Warning)
					})
					ui.Text(c, tr("Turn on the safety journal?")).FontSize(17).Bold().Grow(1)
				})
				ui.Text(c, tr("Before most actions the app would save a recovery point of your working tree, so they can be undone.")).
					TextColor(theme.TextMuted)
				ui.Row(c).AlignItems(ui.Start).Gap(8).Padding(9, 11).
					Background(theme.Warning.Alpha(0.14)).Border(1, theme.Warning.Alpha(0.5)).Radius(theme.Radius).Children(func() {
					ui.Text(c, tr("In a large repository this can make some operations very slow, such as checkout, merge, deleting a branch or dropping a stash. You can turn it off again at any time.")).
						Grow(1).MinWidth(0)
				})
				ui.Row(c).AlignItems(ui.Center).Gap(12).Justify(ui.End).Children(func() {
					if dialogSecondaryButton(c, tr("Not now")).Clicked() {
						close()
					}
					if navPrimaryButton(c, tr("Turn it on")).Clicked() {
						close()
						a.applySafetyJournal(true)
					}
				})
			})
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
func (a *app) safetyJournalSetting(c *ui.Context) {
	theme := c.Theme()
	enabled := a.safetyJournalEnabled()
	ui.Column(c).Gap(6).Children(func() {
		if settingsSwitch(c, "Safety journal", "Save a recovery point before actions so they can be undone", &enabled) {
			a.setSafetyJournal(enabled)
			c.Invalidate()
		}
		ui.Text(c, tr("Commit, amend, stash, rebase, soft and mixed reset, checkout, merge, branch changes and similar actions run faster while it is off, but no recovery point is saved for them. Staging, discarding selected lines, hard reset, Continue, Skip and Abort can still be recovered.")).
			TextColor(theme.TextMuted).FontSize(theme.FontSize - 1).MaxWidth(480)
	})
}

// safetyJournalToggle is the switch on the Recovery & checkpoints bottom bar,
// switch first and label after, as the Settings switches read. It turns the
// journal off or on from the place that shows it.
func (a *app) safetyJournalToggle(c *ui.Context) {
	enabled := a.safetyJournalEnabled()
	tooltip := "Turn the safety journal off"
	if !enabled {
		tooltip = "Turn the safety journal on"
	}
	ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
		if settingsSwitchControl(c, "Safety journal", tooltip, &enabled) {
			a.setSafetyJournal(enabled)
		}
	})
}

// safetyJournalHeaderButton is the Changes header's switch for the journal. It
// shows the state at a glance (filled while on) and, on hover, says what the
// journal does and what it costs, so the choice is an informed one.
func (a *app) safetyJournalHeaderButton(c *ui.Context) {
	theme := c.Theme()
	enabled := a.safetyJournalEnabled()
	button := navButtonBase(c).Padding(5).Radius(theme.Radius)
	barMember(button)
	button.Label(tr("Safety journal")).Checked(enabled)
	// Off reads as greyed out, so the bar shows at a glance that no recovery
	// point is being taken; hovering brings it back up to be clicked.
	color := theme.TextMuted.Alpha(0.4)
	if enabled {
		color = theme.Accent
		button.Background(theme.Accent.Alpha(0.14))
	} else if button.Hovered() {
		color = theme.TextMuted
		button.Background(theme.SurfaceHover)
	}
	button.Children(func() {
		ui.Icon(c, softResetIcon).FontSize(15).TextColor(color)
	})
	title := tr("Safety journal is off")
	body := tr("Staging and discarding selected lines can always be undone with Ctrl+Z. With this off, commit, stash, discarding whole files, checkout, merge, revert and branch changes take no recovery point and run faster. Click to turn it on.")
	if enabled {
		title = tr("Safety journal is on")
		body = tr("Staging and discarding selected lines can always be undone with Ctrl+Z. With this on, commit, stash, discarding whole files, checkout, merge, revert and branch changes are also backed up first, which costs time on each of them. Click to turn it off.")
	}
	richTooltip(c, button, richTip{Title: title, Body: body})
	if button.Clicked() {
		a.setSafetyJournal(!enabled)
		c.Invalidate()
	}
}

// safetyJournalOffNotice says plainly that nothing is being backed up, with a
// button to turn the journal back on.
func (a *app) safetyJournalOffNotice(c *ui.Context) {
	theme := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(9, 12).
		Background(theme.Warning.Alpha(0.12)).Border(1, theme.Warning.Alpha(0.45)).Radius(theme.Radius).Children(func() {
		ui.Icon(c, softResetIcon).FontSize(15).TextColor(theme.Warning)
		ui.Text(c, tr("The safety journal is off. Commit, stash, checkout, merge and similar actions are not backed up. Staging and discarding selected lines can still be undone.")).
			FontSize(theme.FontSize - 1).Grow(1).MinWidth(0)
		if compactTextButton(navButton(c, tr("Turn on"))).Label(tr("Turn the safety journal on")).Clicked() {
			a.setSafetyJournal(true)
		}
	})
}

// journalStatusColor is the dot that leads a journal card: what the entry
// means at a glance.
func journalStatusColor(theme *ui.Theme, record repository.OperationRecord) ui.Color {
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

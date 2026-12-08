package app

import (
	"strings"

	"github.com/egoist/mygo/legacy/ui"
)

// confirmRequest is a question an operation asks before it runs:
// what it is about to do, why, and the label of the button that does it.
type confirmRequest struct {
	title   string
	message string
	detail  string
	// badges are short facts shown as badges under the message, such as a
	// tool's version and location. They are already presentation-ready.
	badges       []confirmBadge
	confirmLabel string
	// disabled holds acceptance while the modal's read-only preflight runs.
	// It does not hide the question or present the preflight as repository work.
	disabled         bool
	alternativeLabel string
	alternative      func()
	destructive      bool
	run              func()
	// input, when set, adds a text area under the message, bound to it, that
	// run reads: the merge commit's message, for one. Enter then types a new
	// line, and Ctrl/Cmd+Enter confirms.
	input      *string
	inputLabel string
	// warning shows the dialog as a warning, in the warning color, for one that
	// stops the action rather than asking to confirm it.
	warning bool
}

// confirmBadge is one fact in a confirmation: a label, its value and the full
// text a tooltip shows when the value is long.
type confirmBadge struct {
	label, value string
}

// askConfirm opens the app's own confirmation dialog. It replaces the
// system's message box, so the question takes the window's theme and stays
// inside the app, as every other dialog does.
func (a *app) askConfirm(request confirmRequest) {
	if a.confirm != nil {
		return
	}
	if strings.TrimSpace(request.confirmLabel) == "" {
		request.confirmLabel = "Confirm"
	}
	request.title = tr(request.title)
	request.message = tr(request.message)
	request.detail = tr(request.detail)
	request.confirmLabel = tr(request.confirmLabel)
	run := request.run
	alternative := request.alternative
	generation, root, branch := a.generation, a.snapshot.Root, a.snapshot.Branch
	request.run = func() {
		if a.generation != generation || a.snapshot.Root != root || a.snapshot.Branch != branch {
			return
		}
		if run != nil {
			run()
		}
	}
	request.alternative = func() {
		if a.generation == generation && a.snapshot.Root == root && a.snapshot.Branch == branch && alternative != nil {
			alternative()
		}
	}
	request.alternativeLabel = tr(request.alternativeLabel)
	a.confirm = &request
}

func (a *app) cancelConfirm() {
	a.confirm = nil
}

// acceptConfirm clears the question before running it, so Enter and the
// button cannot run the same action twice during the following rebuild.
func (a *app) acceptConfirm() {
	request := a.confirm
	if request == nil || request.disabled {
		return
	}
	a.confirm = nil
	if request.run != nil {
		request.run()
	}
}

// confirmModal draws the pending question over the window. Escape and a
// press outside cancel it; Enter or the named button runs the action.
func (a *app) confirmModal(c *ui.Context) {
	if a.confirm == nil {
		return
	}
	request := a.confirm
	theme := c.Theme()
	icon, color := confirmIcon(theme, request.destructive)
	if request.warning {
		icon, color = conflictIcon, theme.Warning
	}
	ui.Overlay(c, func() {
		c.Key("confirm-modal")
		// A modal-scoped command claims Enter before the focused button,
		// including Cancel, can consume it as that button's click.
		back := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Justify(ui.Center).AlignItems(ui.Center).
			Background(ui.RGBA(0, 0, 0, 0.35)).Modal()
		modalEnter(c, back)
		if request.input == nil {
			a.onElementShortcut(back, 0, ui.KeyEnter, shortcut("confirmation/accept", "Enter", request.confirmLabel), a.acceptConfirm)
		} else {
			a.onElementShortcut(back, ui.Cmd, ui.KeyEnter, shortcut("confirmation/accept-input", cmdShortcutChord()+"+Enter", request.confirmLabel), a.acceptConfirm)
		}
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			width := float32(470)
			if request.input != nil {
				width = 560
			}
			panel := ui.Column(c).Width(width).MaxWidthPercent(92).
				Padding(22).Gap(14).Background(theme.Background).
				Border(1, theme.Border).Radius(theme.Radius + 4).
				Role(ui.RoleDialog).Label(request.title).
				Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Box(c).Size(34, 34).Radius(9).Center().
							Background(color.Alpha(0.14)).Children(func() {
							ui.Icon(c, icon).FontSize(18).TextColor(color)
						})
						ui.Text(c, request.title).FontSize(17).Bold().Grow(1)
					})
					ui.Text(c, request.message).FontSize(15)
					if request.input != nil {
						ui.TextArea(c, request.input).Label(tr(request.inputLabel)).Lines(3, 9).FillWidth()
					}
					if len(request.badges) > 0 {
						ui.Row(c).Gap(6).Wrap().Children(func() {
							for _, badge := range request.badges {
								full := badge.label + ": " + badge.value
								ui.Badge(c, full).SingleLine().MaxWidth(420).MinWidth(0).
									Label(full).Tooltip(full)
							}
						})
					}
					if request.detail != "" {
						ui.Text(c, request.detail).TextColor(theme.TextMuted)
					}
					if request.disabled {
						ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Spinner(c).TextColor(theme.Warning).Label(tr("Working"))
							ui.Text(c, tr("Checking stacked branches…")).TextColor(theme.TextMuted)
						})
					}
					ui.Row(c).Justify(ui.End).Gap(8).Padding(4, 0).Children(func() {
						if dialogSecondaryButton(c, tr("Cancel")).Clicked() {
							a.cancelConfirm()
						}
						if request.alternativeLabel != "" && dialogSecondaryButton(c, request.alternativeLabel).Clicked() {
							a.confirm = nil
							request.alternative()
						}
						button := navPrimaryButton(c, request.confirmLabel).Disabled(request.disabled)
						if request.destructive {
							button.Background(theme.Danger).TextColor(accentText(theme.Danger))
						}
						if button.Clicked() {
							a.acceptConfirm()
						}
					})
				})
			if panel.PressedOutside() || a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("confirmation/cancel-overlay", "Escape", tr("Cancel")), nil) {
				a.cancelConfirm()
			}
		})
	})
}

// confirmIcon picks the warning triangle for a destructive question and a
// question mark for one that only changes history.
func confirmIcon(theme *ui.Theme, destructive bool) (*ui.SVG, ui.Color) {
	if destructive {
		return conflictIcon, theme.Danger
	}
	return questionIcon, theme.Accent
}

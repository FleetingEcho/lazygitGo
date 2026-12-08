package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
func (a *app) confirmModal() {
	c := ui.Current()
	if a.confirm == nil {
		return
	}
	request := a.confirm
	theme := c.Theme()
	icon, color := confirmIcon(theme, request.destructive)
	if request.warning {
		icon, color = conflictIcon, s.Palette.Warning
	}
	ui.Overlay(func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("confirm-modal")
		// A modal-scoped command claims Enter before the focused button,
		// including Cancel, can consume it as that button's click.
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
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
			panel := ui.Column().Style(s.Width(width), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(14), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(request.title).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(color.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(color.Alpha(0.14))).Children(func() {
							// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(icon).Style(s.FontSize(18), s.TextColor(color))
						})
						ui.Text(request.title).Style(s.FontSize(17), s.FontWeight(s.Bold), s.Grow(1))
					})
					ui.Text(request.message).Style(s.FontSize(15))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if request.input != nil {
						ui.TextArea(request.input).Lines(3, 9).Label(tr(request.inputLabel)).Style(s.Width(s.Fill))
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(request.badges) > 0 {
						ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
							for _, badge := range request.badges {
								full := badge.label + ": " + badge.value
								ui.Badge(full).Style(s.SingleLine(true), s.MaxWidth(420), s.MinWidth(0)).
									Label(full).Tooltip(full)
							}
						})
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if request.detail != "" {
						ui.Text(request.detail).Style(s.TextColor(s.Palette.TextMuted))
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if request.disabled {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Spinner().Style(s.TextColor(s.Palette.Warning)).Label(tr("Working"))
							ui.Text(tr("Checking stacked branches…")).Style(s.TextColor(s.Palette.TextMuted))
						})
					}
					ui.Row().Style(s.Justify(s.End), s.Gap(8), s.Padding(4, 0)).Children(func() {
						dialogSecondaryButton(tr("Cancel")).OnClick(func() {
							a.cancelConfirm()
						})
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
						if request.alternativeLabel != "" && dialogSecondaryButton(request.alternativeLabel).Clicked() {
							a.confirm = nil
							request.alternative()
						}
						button := navPrimaryButton(request.confirmLabel).Disabled(request.disabled)
						if request.destructive {
							// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							button.Background(s.Palette.Danger).TextColor(accentText(s.Palette.Danger))
						}
						button.OnClick(func() {
							a.acceptConfirm()
						})
					})
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("confirmation/cancel-overlay", "Escape", tr("Cancel")), nil) {
				a.cancelConfirm()
			}
		})
	})
}

// confirmIcon picks the warning triangle for a destructive question and a
// question mark for one that only changes history.
func confirmIcon(theme *ui.Theme, destructive bool) (*ui.SVG, s.Color) {
	if destructive {
		return conflictIcon, theme.Danger
	}
	return questionIcon, theme.Accent
}

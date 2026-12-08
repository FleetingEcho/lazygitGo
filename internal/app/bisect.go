package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// openBisectStartForm starts a bisect with the selected commit as bad. The
// known-good revision is a separate input because choosing that boundary is
// the step that determines how much history Git must search.
func (a *app) openBisectStartForm(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	if a.snapshot.Bisect != nil && a.snapshot.Bisect.Active {
		a.confirmBisectMark("bad", commit.Hash)
		return
	}
	a.bisectBadCommit = commit
	a.bisectGoodRef = ""
	a.bisectFormError = ""
	a.showBisectForm = true
}

func (a *app) confirmBisectStart() {
	good := strings.TrimSpace(a.bisectGoodRef)
	bad := a.bisectBadCommit
	if bad.Hash == "" {
		return
	}
	if good == "" {
		a.bisectFormError = "Enter a known-good commit, branch or tag."
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Start Bisect",
		message:      trf("Start bisect with %s as bad and %s as good?", bad.ShortHash, good),
		detail:       tr("Git checks out commits between these revisions one by one. Mark each tested commit good, bad or skip, then reset to return to your original checkout."),
		confirmLabel: "Start bisect",
		run: func() {
			a.beginRepositoryActionMessage(tr("Started bisect"), "",
				func(ctx context.Context, session repository.Session) error {
					return requireHistorySession(session).BisectStart(ctx, bad.Hash, good)
				}, func() {
					a.showBisectForm = false
					a.bisectGoodRef = ""
				})
		},
	})
}

func (a *app) confirmBisectMark(term, ref string) {
	if a.actionBusy || a.session == nil {
		return
	}
	target := "the commit under test"
	if ref != "" {
		target = ref
		if shortHash := shortHashForBisect(ref); shortHash != "" {
			target = shortHash
		}
	}
	a.askConfirm(confirmRequest{
		title:        "Mark Bisect Commit",
		message:      trf("Mark %s as %s?", target, term),
		detail:       tr("Git advances to the next candidate, or reports the first bad commit when the search ends."),
		confirmLabel: "Mark commit",
		run: func() {
			var done string
			a.beginRepositoryActionMessage(trf("Marked commit %s", term), "",
				func(ctx context.Context, session repository.Session) error {
					var err error
					done, err = requireHistorySession(session).BisectMark(ctx, term, ref)
					return err
				}, func() {
					if done != "" {
						a.notify("success", "Bisect found the first bad commit", done)
					}
				})
		},
	})
}

func shortHashForBisect(ref string) string {
	// A full rev hash has a more readable short form in dialog labels.
	if len(ref) == 40 {
		return ref[:10]
	}
	return ""
}

func (a *app) confirmBisectReset() {
	if a.snapshot.Bisect == nil || !a.snapshot.Bisect.Active || a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Reset Bisect",
		message:      tr("Reset the current bisect and return to your original checkout?"),
		detail:       tr("The marks are discarded. This does not delete the commits or undo edits you made while testing."),
		confirmLabel: "Reset bisect",
		run: func() {
			a.beginRepositoryActionMessage(tr("Reset bisect"), "",
				func(ctx context.Context, session repository.Session) error {
					return requireHistorySession(session).BisectReset(ctx)
				}, nil)
		},
	})
}

func (a *app) bisectBanner() {
	c := ui.Current()
	state := a.snapshot.Bisect
	if state == nil || !state.Active {
		return
	}
	theme := c.Theme()
	// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(s.Palette.Accent.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Gap(5), s.Padding(10), s.Background(s.Palette.Accent.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Accent.Alpha(0.35)), s.Radius(theme.Radius)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(searchIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
			ui.Text(tr("Bisect in progress")).Style(s.FontWeight(s.Bold))
			current := state.Current
			if len(current) > 10 {
				current = current[:10]
			}
			found := state.Done
			if len(found) > 10 {
				found = found[:10]
			}
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case found != "":
				// Nothing is left to test: say which commit it found.
				ui.Text(trf("First bad commit: %s", found)).Style(s.TextColor(s.Palette.Accent), s.FontWeight(s.Bold))
			case current != "":
				ui.Text(trf("Testing %s", current)).Style(s.TextColor(s.Palette.TextMuted))
			}
			ui.Box().Style(s.Grow(1))
			if found == "" {
				navButton(tr("Bad")).Disabled(a.actionBusy).OnClick(func() {
					a.confirmBisectMark("bad", "")
				})
				navButton(tr("Good")).Disabled(a.actionBusy).OnClick(func() {
					a.confirmBisectMark("good", "")
				})
				navButton(tr("Skip")).Disabled(a.actionBusy).OnClick(func() {
					a.confirmBisectMark("skip", "")
				})
			}
			navButton(tr("Reset")).Disabled(a.actionBusy).OnClick(func() {
				a.confirmBisectReset()
			})
		})
		text := trf("Marks: %d bad · %d good · %d skipped", len(state.Bad), len(state.Good), len(state.Skipped))
		ui.Text(text).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *app) bisectFormModal() {
	c := ui.Current()
	if !a.showBisectForm {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(540), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Start Bisect")).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(searchIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr("Start Bisect")).Style(s.FontSize(17), s.FontWeight(s.Bold))
						ui.Text(trf("Known bad: %s %s", a.bisectBadCommit.ShortHash, a.bisectBadCommit.Subject)).
							Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					})
					iconButton("Close bisect form", "Escape", closeIcon, false,
						func() { a.showBisectForm = false })
				})
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.bisectGoodRef in a *ui.Signal and pass it
				goodField := recordedField(ui.TextInput(&a.bisectGoodRef)).Label(tr("Known good revision")).
					Placeholder(tr("commit, branch or tag")).AutoFocus()
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				if goodField.Submitted() && !a.actionBusy {
					a.confirmBisectStart()
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.bisectFormError != "" {
					ui.Text(tr(a.bisectFormError)).Style(s.TextColor(s.Palette.Danger))
				}
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					// TODO(mygo 1.0): this handler changes a.showBisectForm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					dialogSecondaryButton(tr("Cancel")).OnClick(func() {
						a.showBisectForm = false
					})
					navPrimaryButton(tr("Start bisect")).Disabled(a.actionBusy || strings.TrimSpace(a.bisectGoodRef) == "").OnClick(func() {
						a.confirmBisectStart()
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.showBisectForm = false
			}
		})
	})
}

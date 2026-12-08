package app

import (
	"context"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"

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
	ui.Show(live(func() bool { return a.snapshot.Bisect != nil && a.snapshot.Bisect.Active }), func() {
		short := func(hash string) string { return hash[:min(len(hash), 10)] }
		state := func() repository.BisectState {
			if a.snapshot.Bisect == nil {
				return repository.BisectState{}
			}
			return *a.snapshot.Bisect
		}
		found := func() bool { return state().Done != "" }
		busy := liveBool(func() bool { return a.actionBusy })
		ui.Column().Style(s.Gap(5), s.Padding(10), s.Background(s.Palette.Accent.Alpha(0.1)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.35)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
				ui.Text(tr("Bisect in progress")).Style(s.FontWeight(s.Bold))
				// Once nothing is left to test, say which commit it found.
				ui.Show(live(found), func() {
					ui.Text(live(func() string { return trf("First bad commit: %s", short(state().Done)) })).
						Style(s.TextColor(s.Palette.Accent), s.FontWeight(s.Bold))
				}, func() {
					ui.Text(live(func() string {
						if current := state().Current; current != "" {
							return trf("Testing %s", short(current))
						}
						return ""
					})).Style(s.TextColor(s.Palette.TextMuted))
				})
				ui.Spacer()
				ui.Show(live(func() bool { return !found() }), func() {
					for _, mark := range []struct{ label, term string }{{"Bad", "bad"}, {"Good", "good"}, {"Skip", "skip"}} {
						navButton(tr(mark.label)).Disabled(busy).OnClick(handler(func() { a.confirmBisectMark(mark.term, "") }))
					}
				})
				navButton(tr("Reset")).Disabled(busy).OnClick(handler(a.confirmBisectReset))
			})
			ui.Text(live(func() string {
				marks := state()
				return trf("Marks: %d bad · %d good · %d skipped", len(marks.Bad), len(marks.Good), len(marks.Skipped))
			})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
	})
}

func (a *app) bisectFormModal() {
	closeForm := func() { a.showBisectForm = false }
	a.actionDialog(func() bool { return a.confirm == nil && a.showBisectForm }, 540, "Start Bisect", closeForm, func(_, _ ui.Element) {
		a.dialogHeader(searchIcon, tr("Start Bisect"), func() string {
			return trf("Known bad: %s %s", a.bisectBadCommit.ShortHash, a.bisectBadCommit.Subject)
		}, "Close bisect form", closeForm)
		field := ui.TextInput(bind(&a.bisectGoodRef)).Placeholder(tr("commit, branch or tag"))
		field.OnSubmit(handler(func() {
			if !a.actionBusy {
				a.confirmBisectStart()
			}
		}))
		recordedField(field.Element).Label(tr("Known good revision")).AutoFocus()
		ui.Show(live(func() bool { return a.bisectFormError != "" }), func() {
			ui.Text(live(func() string { return tr(a.bisectFormError) })).Style(s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(closeForm))
			navPrimaryButton(tr("Start bisect")).Disabled(liveBool(func() bool {
				return a.actionBusy || strings.TrimSpace(a.bisectGoodRef) == ""
			})).OnClick(handler(a.confirmBisectStart))
		})
	})
}

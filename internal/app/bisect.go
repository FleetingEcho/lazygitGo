package app

import (
	"context"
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
	// uiport: stub. Original: git show 6290ff7:internal/app/bisect.go
}

func (a *app) bisectFormModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/bisect.go
}

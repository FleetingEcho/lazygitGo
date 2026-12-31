package app

import (
	"context"
	"errors"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitTemplateState is Git's commit.template as the commit box has it.
type commitTemplateState struct {
	// configured is the setting the words were read for.
	configured string
	words      commitWords
	// guide is the template's comments. They show where the description goes and
	// are in no commit.
	guide string
	// stale has the file read again with the next refresh.
	stale bool
	token uint64
}

// commitWritten says the commit box holds words of the user's, not nothing or
// the template as it came.
func (a *app) commitWritten() bool {
	words := a.commitWords()
	return !words.empty() && !words.same(a.commitTemplate.words)
}

// commitMessageReady says the message can be committed. Git refuses a template
// nobody changed, too.
func (a *app) commitMessageReady() bool {
	return strings.TrimSpace(a.commitSummary) != "" && (a.commitAmend || a.commitWritten())
}

// startCommitMessage empties the commit box, down to the template.
func (a *app) startCommitMessage() {
	a.setCommitWords(a.commitTemplate.words)
	a.commitBoxShown = strings.TrimSpace(a.commitTemplate.words.body) != ""
}

// setCommitTemplate puts a template in the box, unless something is written
// there. While the last commit is amended that is the draft put aside.
func (a *app) setCommitTemplate(words commitWords, guide string) {
	state := &a.commitTemplate
	old := state.words
	state.words, state.guide = words, guide
	if words == old {
		return
	}
	if a.commitAmend {
		if draft := a.amend.draft; draft.empty() || draft.same(old) {
			a.amend.draft = words
		}
		return
	}
	if current := a.commitWords(); current.empty() || current.same(old) {
		a.startCommitMessage()
	}
}

// followCommitTemplate reads the template when the configuration names another
// one, and again after each commit. Most repositories have none and pay nothing.
func (a *app) followCommitTemplate() {
	state, configured := &a.commitTemplate, a.userBanner.source.Template
	if a.jjMode() {
		configured = ""
	}
	if configured == state.configured && !state.stale {
		return
	}
	state.configured, state.stale = configured, false
	state.token++
	session, ok := a.session.(repository.CommitRequestSession)
	if configured == "" || !ok {
		a.setCommitTemplate(commitWords{}, "")
		return
	}
	token, ctx := state.token, a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		template, err := session.CommitTemplate(ctx)
		a.update(func() {
			if token != a.commitTemplate.token {
				return
			}
			if err != nil {
				a.setCommitTemplate(commitWords{}, "")
				if ctx.Err() == nil {
					a.notifyToast(appToast{id: "commit-template", kind: "warning", title: "Could not read the commit template",
						description: safeError(err), timeout: 8 * time.Second})
				}
				return
			}
			a.setCommitTemplate(commitWords{template.Summary, template.Description}, template.Guide)
		})
	}()
}

// dropCommitTemplate takes the template of the repository that was open before
// out of the box.
func (a *app) dropCommitTemplate() {
	a.setCommitTemplate(commitWords{}, "")
	a.commitTemplate = commitTemplateState{token: a.commitTemplate.token + 1}
}

// descriptionHint is what an empty description shows.
func (a *app) descriptionHint(usual string) func() string {
	return live(func() string {
		if a.commitTemplate.guide != "" && !a.jjMode() {
			return a.commitTemplate.guide
		}
		return tr(usual)
	})
}

// commitTemplateHints shows the template's comments below the description, once
// it has words in it and no longer shows them itself.
func (a *app) commitTemplateHints(body func() string) {
	ui.Show(live(func() bool { return a.commitTemplate.guide != "" && !a.jjMode() && body() != "" }), func() {
		ui.ScrollView().Label(tr("Hints of the commit template")).Style(s.Width(s.Fill), s.MaxHeight(130), s.Shrink(1), s.MinHeight(0)).Children(func() {
			ui.Text(live(func() string { return a.commitTemplate.guide })).Selectable().Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
	})
}

// signsOff says new commits here get a Signed-off-by line. It is kept with the
// repository: a project asks for it on every commit or on none.
func (a *app) signsOff() bool { return a.userBanner.source.SignOff && !a.jjMode() }

func (a *app) canSignOff() bool {
	_, ok := a.session.(repository.CommitRequestSession)
	source := a.userBanner.source
	return ok && a.userBanner.read && !a.actionBusy && !a.signOffSaving && (source.SignOff || source.Name != "" && source.Email != "")
}

func (a *app) setSignOff(on bool) {
	session, ok := a.session.(repository.CommitRequestSession)
	if !ok || !a.canSignOff() || on == a.userBanner.source.SignOff {
		return
	}
	a.userBanner.source.SignOff, a.signOffSaving = on, true
	a.userBanner.token++ // a read under way has the old choice
	generation, ctx := a.generation, a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		err := session.SetSignOff(ctx, on)
		a.update(func() {
			a.signOffSaving = false
			if generation != a.generation {
				return
			}
			if err != nil {
				a.userBanner.source.SignOff = !on
				a.notifyToast(appToast{kind: "error", title: "Could not save the sign-off choice", description: safeError(err)})
			}
			a.loadUserIdentity()
		})
	}()
}

// signedOffBody is the description as the commit will have it, for the hooks
// that look at the message before Git writes the line.
func (a *app) signedOffBody(body string) string {
	source := a.userBanner.source
	line := "Signed-off-by: " + source.Name + " <" + source.Email + ">"
	if !a.signsOff() || strings.HasSuffix(body, line) {
		return body
	}
	return strings.TrimSpace(body + "\n\n" + line)
}

func (a *app) commitSignOffCheckbox() {
	ui.Show(liveBool(func() bool { _, ok := a.session.(repository.CommitRequestSession); return ok }), func() {
		recordedInput(ui.Checkbox(bindFunc(a.signsOff, a.setSignOff), tr("Sign off"))).
			Label(tr("Sign off")).Tooltip(tr("Add a Signed-off-by line with your name and email to the commits of this repository, as --signoff does")).
			Style(smallText(1), s.NoShrink(true), s.TextColor(s.Palette.TextMuted)).
			Disabled(liveBool(func() bool { return !a.canSignOff() }))
	})
}

// commitWith makes the commit the box asks for.
func commitWith(ctx context.Context, session repository.Session, request repository.CommitRequest) error {
	if request.SignOff {
		full, ok := session.(repository.CommitRequestSession)
		if !ok {
			return errors.ErrUnsupported
		}
		return full.CommitWith(ctx, request)
	}
	switch request.Skip {
	case repository.SkipAllHooks:
		all, ok := session.(repository.AllHooksSkipper)
		if !ok {
			return errors.ErrUnsupported
		}
		return all.CommitWithoutAnyHooks(ctx, request.Summary, request.Description)
	case repository.SkipCheckHooks:
		return requireChangesSession(session).CommitWithoutHooks(ctx, request.Summary, request.Description)
	}
	return requireChangesSession(session).Commit(ctx, request.Summary, request.Description, request.Amend)
}

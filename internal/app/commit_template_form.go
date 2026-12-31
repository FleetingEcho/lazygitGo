package app

import (
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const (
	commitTemplateLabel  = "Commit template"
	commitTemplateDetail = "The text every new commit message starts with"
)

// commitTemplateDraft is the template of one configuration being edited.
type commitTemplateDraft struct {
	repository.CommitTemplateFile
	text string
}

// commitTemplateForm edits Git's commit.template, for this repository or for
// all of them.
type commitTemplateForm struct {
	open, loading, saving bool
	err                   string
	// scope is the chosen draft: the repository's own, or everywhere's.
	scope  int
	drafts [2]commitTemplateDraft
	token  uint64
	// examples says the examples show, and example is the one unfolded, or -1.
	examples bool
	example  int
	// fill writes an example in the field as an edit, which Undo takes back.
	fill func(string)
}

const (
	templateHere = iota
	templateEverywhere
)

func (f *commitTemplateForm) draft() *commitTemplateDraft { return &f.drafts[f.scope] }

func (f *commitTemplateForm) canSave() bool {
	draft := f.draft()
	return f.open && !f.loading && !f.saving && strings.TrimSpace(draft.text) != "" && (!draft.Configured || draft.text != draft.Content)
}

func (a *app) canEditCommitTemplate() bool {
	_, ok := a.session.(repository.CommitTemplateFileSession)
	return ok && !a.jjMode()
}

func commitTemplateCommandState(ctx commandContext) commandState {
	state := repositoryState(ctx)
	state.Visible = ctx.App == nil || !ctx.App.jjMode()
	state.Enabled = state.Enabled && ctx.App != nil && ctx.App.canEditCommitTemplate()
	return state
}

func (a *app) closeCommitTemplateForm() {
	a.templateForm = commitTemplateForm{token: a.templateForm.token + 1}
}

func (a *app) openCommitTemplateForm() {
	session, ok := a.session.(repository.CommitTemplateFileSession)
	if !ok || !a.canEditCommitTemplate() {
		return
	}
	a.closeCommitTemplateForm()
	form := &a.templateForm
	form.open, form.loading = true, true
	token, ctx := form.token, a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		var drafts [2]commitTemplateDraft
		var failed error
		for scope := range drafts {
			file, err := session.CommitTemplateFile(ctx, scope == templateEverywhere)
			if err != nil {
				failed = err
			}
			drafts[scope] = commitTemplateDraft{file, file.Content}
		}
		a.update(func() {
			form := &a.templateForm
			if token != form.token {
				return
			}
			form.loading = false
			if failed != nil {
				form.err = safeError(failed)
			}
			form.drafts = drafts
			if !drafts[templateHere].Configured && drafts[templateEverywhere].Configured {
				form.scope = templateEverywhere
			}
		})
	}()
}

// changeCommitTemplate saves the chosen draft or, with drop, turns the template
// off, and has the commit box follow.
func (a *app) changeCommitTemplate(drop bool) {
	form := &a.templateForm
	session, ok := a.session.(repository.CommitTemplateFileSession)
	if !ok || !drop && !form.canSave() || drop && (form.loading || form.saving || !form.draft().Configured) {
		return
	}
	form.saving, form.err = true, ""
	token, generation, ctx := form.token, a.generation, a.repositoryWork.Context()
	everywhere, text := form.scope == templateEverywhere, form.draft().text
	go func() {
		defer a.recoverBackground()
		var err error
		if drop {
			err = session.DropCommitTemplate(ctx, everywhere)
		} else {
			err = session.SaveCommitTemplate(ctx, everywhere, text)
		}
		a.update(func() {
			if generation != a.generation {
				return
			}
			// Even a failed save may have written the file.
			a.commitTemplate.stale = true
			a.loadUserIdentity()
			form := &a.templateForm
			if token != form.token {
				return
			}
			form.saving = false
			if err != nil {
				form.err = safeError(err)
				return
			}
			a.closeCommitTemplateForm()
		})
	}()
}

func (a *app) commitTemplateButton() {
	ui.Show(live(a.canEditCommitTemplate), func() {
		flatIconButton(commitTemplateLabel, tr(commitTemplateDetail), fileDocIcon, 14, 4, nil, a.openCommitTemplateForm)
	})
}

func (a *app) commitTemplateModal() {
	form := &a.templateForm
	covered := func() bool { return form.examples }
	a.repositoryFormModalUnder(&form.open, covered, 620, commitTemplateLabel, "Fills every new commit message. This is Git's commit.template, so Git on the command line uses it too.",
		fileDocIcon, func() {
			busy := liveBool(func() bool { return form.loading || form.saving })
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				recordedInput(ui.Segmented(bindFunc(func() int { return form.scope }, func(i int) {
					if !form.saving && (i == templateHere || i == templateEverywhere) {
						form.scope, form.err = i, ""
					}
				}), tr("This repository"), tr("All repositories")).Element).Label(tr("Use the template for")).Style(s.Grow(1))
				iconButton(templateExamplesLabel, "See examples and start from one", questionIcon, busy, func() { form.examples, form.example = true, -1 })
			})
			area := textArea(bindFunc(func() string { return form.draft().text }, func(text string) { form.draft().text = text }))
			area.Placeholder(tr("The first line is the summary, and the rest the description"))
			area.Label(tr("Template")).Style(s.Height(220)).Disabled(busy)
			// A field that is disabled while the file is read takes no focus.
			ui.Watch(liveBool(func() bool { return busy() || form.examples }), func(now, _ bool) {
				if !now {
					area.Focus()
				}
			})
			form.fill = func(text string) { area.ReplaceText(0, math.MaxInt, text) }
			muted := s.Of(s.TextColor(s.Palette.TextMuted), smallText(1))
			ui.Text(tr("Lines that start with # are in no commit. They show as hints while you write.")).Style(muted)
			ui.Text(live(func() string {
				if form.loading {
					return tr("Reading…")
				}
				return trf("File: %s", form.draft().Path)
			})).Style(muted)
			ui.Show(live(func() bool { return form.scope == templateEverywhere && form.drafts[templateHere].Configured }), func() {
				ui.Text(tr("This repository has a template of its own, which it uses instead.")).Style(s.TextColor(s.Palette.Warning), smallText(1))
			})
			dialogProblem(func() string { return form.err })
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Show(live(func() bool { return form.draft().Configured }), func() {
					dialogSecondaryButton(tr("Turn off")).Tooltip(tr("Stop using the template. Its file is kept.")).Disabled(busy).
						OnClick(handler(func() { a.changeCommitTemplate(true) }))
				})
				ui.Spacer()
				dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeCommitTemplateForm))
				navPrimaryButton(tr("Save")).Disabled(liveBool(func() bool { return !form.canSave() })).
					OnClick(handler(func() { a.changeCommitTemplate(false) }))
			})
		}, func(back ui.Element) {
			back.OverlayShortcut(ui.Ctrl, ui.KeyEnter, handler(func() {
				if !a.settings.DisableShortcuts {
					a.changeCommitTemplate(false)
				}
			}))
		})
}

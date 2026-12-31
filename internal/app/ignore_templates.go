package app

import (
	"context"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/gitignore"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const (
	ignoreTemplatesLabel  = "Add .gitignore templates"
	ignoreTemplatesDetail = "Add ready ignore rules for a language, an editor or a system to .gitignore"
)

func (a *app) canAddIgnoreTemplates() bool {
	_, ok := a.session.(repository.IgnoreTemplateSession)
	return ok && !a.actionBusy && a.canMutateGitWorkspace()
}

func ignoreTemplatesState(ctx commandContext) commandState {
	state := repositoryState(ctx)
	state.Visible = ctx.App == nil || !ctx.App.jjMode()
	if state.Enabled && !ctx.App.canAddIgnoreTemplates() {
		state.Enabled = false
		state.DisabledReason = "The files of this repository cannot be changed now"
	}
	return state
}

// openIgnoreTemplates chooses templates for the .gitignore at the root.
func (a *app) openIgnoreTemplates() {
	if !a.canAddIgnoreTemplates() {
		return
	}
	session := a.session.(repository.IgnoreTemplateSession)
	a.openPicker(pickerRequest{
		icon: eyeOffIcon, title: ignoreTemplatesLabel, search: "Search templates", none: "No templates found", save: "Add",
		hint: "Rules the file already has are not repeated. Files Git tracks stay tracked.",
		read: func(ctx context.Context, _ string) ([]pickItem, bool, error) {
			content, err := session.IgnoreRules(ctx)
			if err != nil {
				return nil, false, err
			}
			var items []pickItem
			for _, template := range gitignore.Templates() {
				detail := strings.Join(template.Rules(), "  ")
				if gitignore.Missing(content, []gitignore.Template{template}) == "" {
					detail = tr("Already in .gitignore")
				}
				items = append(items, pickItem{key: template.Name, name: template.Name, detail: detail, icon: eyeOffIcon})
			}
			return items, false, nil
		},
		done: func(chosen, _, _ []pickItem) { a.addIgnoreTemplates(chosen) },
	})
}

func (a *app) addIgnoreTemplates(chosen []pickItem) {
	var templates []gitignore.Template
	var names []string
	for _, template := range gitignore.Templates() {
		if hasPick(chosen, template.Name) {
			templates, names = append(templates, template), append(names, template.Name)
		}
	}
	if len(templates) == 0 {
		return
	}
	a.beginRepositoryActionMessage(trf("Added %s to .gitignore", strings.Join(names, ", ")), ".gitignore",
		func(ctx context.Context, session repository.Session) error {
			return session.(repository.IgnoreTemplateSession).AddIgnoreTemplates(ctx, templates)
		}, nil)
}

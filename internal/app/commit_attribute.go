package app

import (
	"context"
	"strings"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitAttributeMode is which identity the small form collects.
type commitAttributeMode uint8

const (
	commitAttributeAuthor commitAttributeMode = iota
	commitAttributeCoAuthor
	// commitAttributeTagPrefix names a tag for each selected commit: the text
	// typed, then the commit's short hash.
	commitAttributeTagPrefix
)

// commitAttributeState is the form that sets a commit's author or adds a
// co-author. It holds only the open form; nothing is read from Git while it
// is up, so it costs no more than the text it edits.
type commitAttributeState struct {
	open   bool
	mode   commitAttributeMode
	commit repository.Commit
	// batch is the selected run when the form acts on several commits.
	batch []repository.Commit
	value string
}

func (a *app) openCommitAttributeForm(commit repository.Commit, mode commitAttributeMode) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.showCommitTagForm = false
	a.showCommitBranchForm = false
	a.showCommitRewordForm = false
	value := ""
	if mode == commitAttributeAuthor && commit.AuthorName != "" {
		value = commit.AuthorName + " <" + commit.AuthorEmail + ">"
	}
	a.commitAttribute = commitAttributeState{open: true, mode: mode, commit: commit, value: value}
}

// openBatchCommitAttributeForm is the same form for the commits chosen in
// batch selection.
func (a *app) openBatchCommitAttributeForm(mode commitAttributeMode) {
	selected := a.selectedCommitsForBatch()
	if a.actionBusy || a.session == nil || len(selected) == 0 {
		return
	}
	a.openCommitAttributeForm(selected[0], mode)
	a.commitAttribute.batch = selected
	a.commitAttribute.value = ""
}

// confirmResetBatchCommitAuthor makes the configured Git user the author of
// every selected commit.
func (a *app) confirmResetBatchCommitAuthor() {
	selected := a.selectedCommitsForBatch()
	if a.actionBusy || a.session == nil || len(selected) == 0 {
		return
	}
	a.askConfirm(confirmRequest{
		title: "Reset Author", message: trf("Make you the author of %d selected commits?", len(selected)),
		detail:       tr("The author becomes the name and email in your Git configuration. Rewriting an older commit gives it and every later commit new hashes."),
		confirmLabel: "Reset author", destructive: true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Reset the author of %d commits", len(selected)), "",
				func(ctx context.Context, session repository.Session) error {
					return requireHistorySession(session).AmendCommitRange(ctx, selected, repository.AttributeResetAuthor, "")
				}, func() { a.commitSelection = nil })
		},
	})
}

func (a *app) closeCommitAttributeForm() { a.commitAttribute = commitAttributeState{} }

// commitAttributeProblem says why the text cannot be used yet; empty when it can.
func (a *app) commitAttributeProblem() string {
	value := strings.TrimSpace(a.commitAttribute.value)
	if value == "" {
		return ""
	}
	if state := a.commitAttribute; state.mode == commitAttributeTagPrefix {
		if strings.ContainsAny(value, " \t~^:?*[\\") || strings.Contains(value, "..") || strings.HasPrefix(value, "-") {
			return tr("A tag name cannot contain spaces or ~ ^ : ? * [ \\")
		}
		return ""
	}
	if repository.ValidateIdentity(value) != nil {
		return tr("Write it as Name <email@example.com>")
	}
	return ""
}

func (a *app) beginCommitAttribute() {
	state := a.commitAttribute
	value := strings.TrimSpace(state.value)
	if a.actionBusy || a.session == nil || value == "" || a.commitAttributeProblem() != "" {
		return
	}
	commit := state.commit
	if len(state.batch) > 0 && state.mode == commitAttributeTagPrefix {
		batch := state.batch
		a.beginRepositoryActionMessage(trf("Tagged %d commits", len(batch)), "", func(ctx context.Context, session repository.Session) error {
			for _, commit := range batch {
				if err := session.CreateTag(ctx, value+commit.ShortHash, commit.Hash, "", false); err != nil {
					return err
				}
			}
			return nil
		}, func() {
			a.commitSelection = nil
			a.closeCommitAttributeForm()
		})
		return
	}
	if len(state.batch) > 0 {
		attribute, message := repository.AttributeAuthor, trf("Changed the author of %d commits", len(state.batch))
		if state.mode == commitAttributeCoAuthor {
			attribute, message = repository.AttributeCoAuthor, trf("Added a co-author to %d commits", len(state.batch))
		}
		batch := state.batch
		a.beginRepositoryActionMessage(message, "", func(ctx context.Context, session repository.Session) error {
			return requireHistorySession(session).AmendCommitRange(ctx, batch, attribute, value)
		}, func() {
			a.commitSelection = nil
			a.closeCommitAttributeForm()
		})
		return
	}
	message := trf("Changed the author of %s", commit.ShortHash)
	run := func(ctx context.Context, session repository.Session) error {
		return requireHistorySession(session).SetCommitAuthor(ctx, commit, value)
	}
	if state.mode == commitAttributeCoAuthor {
		message = trf("Added a co-author to %s", commit.ShortHash)
		run = func(ctx context.Context, session repository.Session) error {
			return requireHistorySession(session).AddCommitCoAuthor(ctx, commit, value)
		}
	}
	a.beginRepositoryActionMessage(message, "", run, a.closeCommitAttributeForm)
}

// confirmResetCommitAuthor makes the configured Git user the author again.
func (a *app) confirmResetCommitAuthor(commit repository.Commit) {
	a.confirmCommitHistoryAction(commit, commitHistoryAction{
		title:        "Reset Author",
		message:      trf("Make you the author of %s?", commit.ShortHash),
		detail:       tr("The author becomes the name and email in your Git configuration. Rewriting an older commit gives it and every later commit new hashes."),
		confirmLabel: "Reset author",
		success:      trf("Reset the author of %s", commit.ShortHash),
		destructive:  true,
		run: func(ctx context.Context, session repository.Session) error {
			return requireHistorySession(session).ResetCommitAuthor(ctx, commit)
		},
	})
}

func (a *app) commitAttributeModal(c *ui.Context) {
	theme := c.Theme()
	state := &a.commitAttribute
	title, label, button, note := tr("Change Author"), tr("Author"), tr("Change author"),
		tr("Only the author changes; the files and message stay as they are. An older commit and every later one get new hashes.")
	if state.mode == commitAttributeTagPrefix {
		title, label, button, note = tr("Tag Selected Commits"), tr("Tag prefix"), tr("Create tags"),
			tr("Each selected commit gets a lightweight tag named like the prefix followed by its short hash.")
	}
	if state.mode == commitAttributeCoAuthor {
		title, label, button, note = tr("Add Co-author"), tr("Co-author"), tr("Add co-author"),
			tr("Adds a Co-authored-by line to the end of the message. An older commit and every later one get new hashes.")
	}
	ui.Overlay(c, func() {
		back := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Justify(ui.Center).AlignItems(ui.Center).
			Background(ui.RGBA(0, 0, 0, 0.35)).Modal()
		modalEnter(c, back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column(c).Width(480).MaxWidthPercent(92).
				Padding(20).Gap(12).Background(theme.Background).
				Border(1, theme.Border).Radius(theme.Radius + 4).
				Role(ui.RoleDialog).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Icon(c, editIcon).FontSize(18).TextColor(theme.Accent)
					ui.Column(c).Gap(1).Grow(1).Children(func() {
						ui.Text(c, title).FontSize(17).Bold()
						subtitle := state.commit.ShortHash + " · " + state.commit.Subject
						if len(state.batch) > 0 {
							subtitle = trf("%d selected commits", len(state.batch))
						}
						ui.Text(c, subtitle).
							TextColor(theme.TextMuted).FontSize(theme.FontSize - 1).SingleLine()
					})
					iconButton(c, "Close the form", "Escape", closeIcon, a.actionBusy, a.closeCommitAttributeForm)
				})
				field := recordedField(ui.TextInput(c, &state.value)).Label(label).
					Placeholder(map[bool]string{false: "Ada Lovelace <ada@example.com>", true: "release-"}[state.mode == commitAttributeTagPrefix]).AutoFocus().Disabled(a.actionBusy)
				if field.Submitted() {
					a.beginCommitAttribute()
				}
				problem := a.commitAttributeProblem()
				if problem != "" {
					ui.Text(c, problem).TextColor(theme.Danger)
				}
				ui.Text(c, note).TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if dialogSecondaryButton(c, tr("Cancel")).Disabled(a.actionBusy).Clicked() {
						a.closeCommitAttributeForm()
					}
					invalid := strings.TrimSpace(state.value) == "" || problem != ""
					if navPrimaryButton(c, button).Disabled(a.actionBusy || invalid).Clicked() {
						a.beginCommitAttribute()
					}
				})
			})
			if !a.actionBusy && (panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape)) {
				a.closeCommitAttributeForm()
			}
		})
	})
}

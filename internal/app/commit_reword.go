package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// openCommitRewordForm loads the full message in the background. History rows
// carry only subjects, and using one as the whole message would lose the body.
func (a *app) openCommitRewordForm(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.showCommitTagForm = false
	a.showCommitBranchForm = false
	a.showCommitRewordForm = true
	a.commitRewordCommit = commit
	a.commitRewordSummary = commit.Subject
	a.commitRewordBody = ""
	a.commitRewordError = ""
	a.commitRewordLoading = true
	a.commitRewordToken++
	token := a.commitRewordToken
	session := a.session
	ctx := a.repositoryWork.Context()
	go func() {
		message, err := requireHistorySession(session).CommitMessage(ctx, commit)
		a.update(func() {
			if token != a.commitRewordToken || !a.showCommitRewordForm {
				return
			}
			a.commitRewordLoading = false
			if err != nil {
				a.commitRewordError = safeError(err)
				return
			}
			a.commitRewordSummary = message.Summary
			a.commitRewordBody = message.Description
		})
	}()
}

func (a *app) closeCommitRewordForm() {
	a.showCommitRewordForm = false
	a.commitRewordLoading = false
	a.commitRewordError = ""
	a.commitRewordToken++
}

func (a *app) beginCommitReword() {
	if a.actionBusy || a.session == nil || a.commitRewordLoading || a.commitRewordError != "" {
		return
	}
	summary := strings.TrimSpace(a.commitRewordSummary)
	if summary == "" {
		return
	}
	commit := a.commitRewordCommit
	description := strings.TrimSpace(a.commitRewordBody)
	a.beginRepositoryActionMessage(trf("Reworded %s", commit.ShortHash), "",
		func(ctx context.Context, session repository.Session) error {
			return requireHistorySession(session).RewordCommit(ctx, commit, summary, description)
		}, a.closeCommitRewordForm)
}

func (a *app) rewordSelectedCommit() {
	if commit, ok := a.selectedVisibleCommit(); ok {
		a.openCommitRewordForm(commit)
	}
}

func (a *app) commitRewordModal() {
	c := ui.Current()
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(520), s.MaxWidth(s.Percent(92)), s.Padding(20), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Children(func() {
				commit := a.commitRewordCommit
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(editIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
						ui.Text(tr("Reword Commit")).Style(s.FontSize(17), s.FontWeight(s.Bold))
						ui.Textf(tr("%s · written by %s"), commit.ShortHash, commit.AuthorName).
							Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.SingleLine(true))
					})
					iconButton("Close the reword form", "Escape", closeIcon, a.actionBusy, a.closeCommitRewordForm)
				})
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.commitRewordSummary in a *ui.Signal and pass it
				summaryField := recordedField(ui.TextInput(&a.commitRewordSummary)).Label(tr("Summary")).Placeholder(tr("Describe the change")).
					Disabled(a.commitRewordLoading || a.actionBusy)
				summaryField.OnSubmit(func() {
					a.beginCommitReword()
				})
				// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.commitRewordBody in a *ui.Signal and pass it
				ui.TextArea(&a.commitRewordBody).Placeholder(tr("Optional details")).Label(tr("Description")).Style(s.Height(150)).
					Disabled(a.commitRewordLoading || a.actionBusy)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.commitRewordLoading {
					ui.Text(tr("Loading the full commit message…")).Style(s.TextColor(s.Palette.TextMuted))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.commitRewordError != "" {
					ui.Text(a.commitRewordError).Style(s.TextColor(s.Palette.Danger))
				}
				ui.Text(tr("File changes stay untouched. Rewording an older commit rewrites later commit hashes.")).
					Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
						a.closeCommitRewordForm()
					})
					invalid := strings.TrimSpace(a.commitRewordSummary) == "" || a.commitRewordLoading || a.commitRewordError != ""
					navPrimaryButton(tr("Reword commit")).Disabled(a.actionBusy || invalid).OnClick(func() {
						a.beginCommitReword()
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if !a.actionBusy && (panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape)) {
				a.closeCommitRewordForm()
			}
		})
	})
}

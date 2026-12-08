package app

import (
	"context"

	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// notifyRepositorySuccess attaches an immutable operation ID to immediate
// Undo. Later clicks resolve that ID in the latest snapshot and revalidate the
// repository in UndoOperation, never replaying an arbitrary reflog entry.
func (a *app) notifyRepositorySuccess(message string, previous map[string]bool) {
	if message == "" {
		return
	}
	for _, record := range a.snapshot.Operations {
		if previous[record.ID] || !record.CanUndo() {
			continue
		}
		id := record.ID
		a.pendingToasts = append(a.pendingToasts, appToast{
			kind: "success", title: tr(message), action: tr("Undo"), timeout: 8 * time.Second,
			onAction: func() { a.confirmUndoOperationID(id) },
		})
		return
	}
	a.notify("success", message, "")
}

// notifyUndoable confirms a change the journal records and puts Undo on the
// notice. The button asks for the latest change when pressed, not for a record
// found now: the list on screen does not hold the new record yet. Changes-page
// actions are recorded whether or not the journal switch is on.
func (a *app) notifyUndoable(title string) {
	a.pendingToasts = append(a.pendingToasts, appToast{
		kind: "success", title: title, action: tr("Undo") + " (Ctrl+Z)", timeout: 6 * time.Second,
		onAction: a.confirmUndo,
	})
}

func (a *app) confirmUndoOperationID(id string) {
	for _, record := range a.snapshot.Operations {
		if record.ID == id {
			a.confirmUndoOperation(record)
			return
		}
	}
	a.notify("", tr("Undo is unavailable"), tr("The safety journal entry is no longer available in this repository."))
}

func (a *app) confirmUndoOperation(record repository.OperationRecord) {
	if a.actionBusy || a.session == nil || !record.CanUndo() {
		return
	}
	detail := tr("lazygitGo will first verify that HEAD, the branch and the working tree still match the operation. Newer work stops Undo before anything is overwritten.")
	switch record.UndoKind {
	case repository.UndoRestoreIndex:
		detail = tr("Only the staging is reverted; your files are not changed. Undo stops if the index or HEAD changed since.")
	case repository.UndoRestoreFile, repository.UndoRestoreRef:
		detail = tr("Only this one change is reverted. Undo stops if it was changed again since.")
	}
	a.askConfirm(confirmRequest{
		title:        "Undo Repository Operation",
		message:      trf("Undo %s?", record.Summary),
		detail:       detail,
		confirmLabel: "Undo",
		run: func() {
			id := record.ID
			a.beginRepositoryActionMessage(trf("Undid %s", record.Summary), "", func(ctx context.Context, session repository.Session) error {
				return session.UndoOperation(ctx, id)
			}, func() {
				// The journal marks it undone; show that now rather than when the
				// details next load, so an immediate second Ctrl+Z moves on to the
				// change before it instead of offering this one again.
				operations := slices.Clone(a.snapshot.Operations)
				for i := range operations {
					if operations[i].ID == id && operations[i].UndoneAt == 0 {
						operations[i].UndoneAt = time.Now().Unix()
					}
				}
				a.snapshot.Operations = operations
			})
		},
	})
}

func (a *app) confirmDeleteOperation(record repository.OperationRecord) {
	if a.actionBusy || a.session == nil || !record.CanDelete() {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Safety Journal Entry",
		message:      trf("Delete %s?", record.Summary),
		detail:       "This removes the journal entry and its Undo action. Saved recovery points remain available in Recovery.",
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted %s", record.Summary), "", func(ctx context.Context, session repository.Session) error {
				return session.DeleteOperation(ctx, record.ID)
			}, func() {
				a.snapshot.Operations = slices.DeleteFunc(slices.Clone(a.snapshot.Operations), func(entry repository.OperationRecord) bool {
					return entry.ID == record.ID
				})
			})
		},
	})
}

func operationStatusLabel(record repository.OperationRecord) string {
	if record.UndoneAt != 0 {
		return tr("Undone")
	}
	if record.Status == repository.OperationUndoing {
		return tr("Undoing")
	}
	if record.UndoStartedAt != 0 {
		return tr("Undo interrupted")
	}
	if record.ActiveOperation != repository.OperationTypeNone || record.RebasePaused {
		return tr("In progress")
	}
	switch record.Status {
	case repository.OperationSucceeded:
		if record.CanUndo() {
			return tr("Recoverable")
		}
		return tr("Completed")
	case repository.OperationInterrupted, repository.OperationPending:
		return tr("Interrupted")
	case repository.OperationFailed:
		return tr("Failed")
	default:
		return record.Status
	}
}

func operationHeadDetail(record repository.OperationRecord) string {
	const short = 7
	before, after := record.HeadBefore, record.HeadAfter
	if len(before) > short {
		before = before[:short]
	}
	if len(after) > short {
		after = after[:short]
	}
	if before == "" && after == "" {
		return ""
	}
	if before == "" {
		return "→ " + after
	}
	if after == "" || before == after {
		return before
	}
	return before + " → " + after
}

// operationScopeDetail keeps journal provenance visible when several tabs or
// linked worktrees share a journal. Older records without a branch still show
// whichever immutable scope they captured.
func operationScopeDetail(record repository.OperationRecord) string {
	branch := record.Branch
	if record.BranchAfter != "" && record.BranchAfter != branch {
		if branch == "" {
			branch = record.BranchAfter
		} else {
			branch += " → " + record.BranchAfter
		}
	}
	if branch != "" && record.Worktree != "" {
		return branch + " · " + record.Worktree
	}
	if branch != "" {
		return branch
	}
	return record.Worktree
}

// emptyJournalState is the centered note of a list with nothing in it.
func emptyJournalState(theme *ui.Theme, title, hint string) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(34, 20)).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(softResetIcon).Style(s.FontSize(26), s.TextColor(theme.TextMuted))
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
		if hint != "" {
			// TODO(mygo 1.0): .TextColor(theme.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tr(hint)).Style(s.TextColor(theme.TextMuted), s.FontSize(theme.FontSize-1), s.TextAlign(s.Center), s.MaxWidth(440))
		}
	})
}

// safetyJournalBody lists what the journal recorded as cards: a dot for what
// the entry means, the action and when it ran, and an Undo where one is safe.
func (a *app) safetyJournalBody() {
	c := ui.Current()
	theme := c.Theme()
	reveal := a.journalReveal
	a.journalReveal = ""
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.journalNotice != "" {
		ui.Text(a.journalNotice).Style(s.TextColor(s.Palette.Warning)).Selectable()
	}
	if len(a.snapshot.Operations) == 0 {
		if !a.safetyJournalEnabled() {
			emptyJournalState(theme, "Nothing recorded yet", "Commit, stash, checkout, merge and similar actions are not recorded while the safety journal is off. Staging and discarding selected lines still are.")
			return
		}
		emptyJournalState(theme, "Nothing recorded yet",
			"Discards, resets, rebases, branch deletions, dropped stashes and patch applications appear here. Safe recovery is revalidated before every Undo.")
		return
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, item := range a.snapshot.Operations {
		record := item
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("journal-entry:" + record.ID)
		targeted := reveal != "" && record.ID == reveal
		row := ui.Row().Style(s.Width(s.Fill), s.MinHeight(58), s.Align(s.Center), s.Gap(12), s.Padding(9, 12), s.Background(s.Palette.
			Surface), s.Radius(theme.Radius))
		if targeted {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			row = row.Border(2, s.Palette.Accent).
				ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
		}
		row.Children(func() {
			// TODO(mygo 1.0): .Background(journalStatusColor(theme, record)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(journalStatusColor(theme, record)))
			ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(record.Summary).Style(s.SingleLine(true), s.Ellipsis("…")).Tooltip(record.Summary)
				detail := time.Unix(record.CreatedAt, 0).Format("2006-01-02 15:04")
				if scope := a.journalScopeDetail(record); scope != "" {
					detail += " · " + scope
				}
				if heads := operationHeadDetail(record); heads != "" {
					detail += " · " + heads
				}
				ui.Text(detail).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.SingleLine(true), s.Ellipsis("…")).Tooltip(detail)
				if record.Error != "" {
					ui.Text(record.Error).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-2), s.SingleLine(true), s.Ellipsis("…")).Tooltip(record.Error)
				}
			})
			tooltip := tr("A recovery copy is also listed under Recovery & checkpoints.")
			if record.Snapshot == nil {
				tooltip = operationStatusLabel(record)
			} else if record.UndoStartedAt != 0 && record.AfterSnapshot != nil {
				tooltip = tr("Both before and after recovery points remain available for review.")
			}
			ui.Badge(operationStatusLabel(record)).Tooltip(tooltip)
			if record.CanUndo() {
				iconButton(tr("Undo")+" "+record.ID, "Recheck the repository, then undo this exact operation", undoIcon, a.actionBusy, func() {
					a.confirmUndoOperation(record)
				})
			}
			iconButton(tr("Delete")+" "+record.ID, "Delete this safety journal entry", trashIcon,
				a.actionBusy || !record.CanDelete(), func() { a.confirmDeleteOperation(record) })
		})
	}
	ui.Textf(tr("%d journal entries"), len(a.snapshot.Operations)).
		Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2))
}

// journalScopeDetail is where an entry ran. The checkout's path is shown only
// when it is not the repository on screen, since it repeats on every row of
// the usual single-repository list.
func (a *app) journalScopeDetail(record repository.OperationRecord) string {
	if record.Worktree == a.snapshot.Root {
		record.Worktree = ""
	}
	return operationScopeDetail(record)
}

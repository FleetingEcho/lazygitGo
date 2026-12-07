package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// openActivityRecovery exposes the operation journal through its own status
// entry. Other recovery links keep the tab they selected.
func (a *app) openActivityRecovery() {
	a.savedWorkPanel = 1
	a.showRecoveryModal = true
	a.journalReveal = ""
	a.journalNotice = ""
}

func (a *app) recoveryModal() {
	c := ui.Current()
	if !a.showRecoveryModal || a.confirm != nil || a.showSafetyJournalWarning {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(680), s.Height(580), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(88)), s.Padding(20), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Recovery & checkpoints"))
			panel.Children(func() {
				a.recoveryHeader()
				// TODO(mygo 1.0): ui.Tabs takes a signal in 1.0, not a pointer: keep a.savedWorkPanel in a *ui.Signal and pass it
				recordedInput(ui.Tabs(&a.savedWorkPanel, tr("Recovery"), tr("Safety Journal"))).Label(tr("Recovery sections"))
				if !a.safetyJournalEnabled() {
					a.safetyJournalOffNotice()
				}
				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0)).TrackScroll(&a.journalScroll).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 6, 4, 0)).
						Role(ui.RoleRegion).Label(tr("Recovery & checkpoints")).Children(func() {
						if a.savedWorkPanel == 1 {
							a.safetyJournalBody()
						} else {
							a.recoveryBody()
						}
					})
				})
				// The bottom bar: the journal switch on the left, Done on the right.
				ui.Divider()
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					a.safetyJournalToggle()
					ui.Spacer().Style(s.Grow(1))
					// TODO(mygo 1.0): this handler changes a.showRecoveryModal, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					navPrimaryButton(tr("Done")).OnClick(func() {
						a.showRecoveryModal = false
					})
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.showRecoveryModal = false
			}
		})
	})
}

// recoveryHeader names the dialog and carries its safety journal switch and
// close button.
func (a *app) recoveryHeader() {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(36), s.Height(36), s.Radius(theme.Radius+2), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
			Accent.Alpha(0.14))).Children(func() {
			ui.Icon(softResetIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Recovery & checkpoints")).Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text(tr("Recovery points and undo for your actions")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		})
		iconButton("Close", "Escape", closeIcon, false, func() { a.showRecoveryModal = false })
	})
}

// recoveryBody owns automatic discard recovery and named checkpoints.
// These refs are separate from ordinary stashes.
func (a *app) recoveryBody() {
	c := ui.Current()
	theme := c.Theme()
	ui.Text(tr("Conflict recovery restores the original unresolved file and Git stages. Discard copies and named checkpoints stay separate.")).
		Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12), s.Background(s.Palette.Surface), s.Radius(theme.Radius)).Children(func() {
		ui.Text(tr("Save all current work without changing it")).Style(s.FontWeight(s.Bold), s.FontSize(theme.FontSize-1))
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.checkpointName in a *ui.Signal and pass it
			input := recordedField(ui.TextInput(&a.checkpointName)).Label(tr("Checkpoint name")).
				Placeholder(tr("Name a checkpoint")).Style(s.Grow(1))
			create := func() {
				name := strings.TrimSpace(a.checkpointName)
				if a.actionBusy || name == "" || a.session == nil {
					return
				}
				a.beginRepositoryActionMessage(trf("Created checkpoint %s", name), "",
					func(ctx context.Context, session repository.Session) error {
						_, err := session.CreateCheckpoint(ctx, name)
						return err
					}, func() { a.checkpointName = "" })
			}
			input.OnSubmit(func() {
				create()
			})
			compactTextButton(navPrimaryButton(tr("Create checkpoint"))).Label(tr("Create checkpoint")).
				Tooltip(tr("Save all current work without changing it")).
				Disabled(a.actionBusy || strings.TrimSpace(a.checkpointName) == "").OnClick(func() {
				create()
			})
		})
	})
	a.fileRecoveryList()
	if len(a.snapshot.WorkSnapshots) == 0 {
		if len(a.snapshot.FileRecoveries) == 0 {
			emptyJournalState(theme, "Recovery points appear here", "")
		}
		return
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for index, snapshot := range a.snapshot.WorkSnapshots {
		snapshot := snapshot
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("recovery-entry:" + snapshot.ID)
		_ = index
		label := tr("Recovery")
		if snapshot.Kind == repository.CheckpointSnapshotKind {
			label = tr("Checkpoint")
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(9, 12), s.Background(s.Palette.
			Surface), s.Radius(theme.Radius)).Children(func() {
			ui.Badge(label)
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(snapshot.Name).Style(s.SingleLine(true), s.Ellipsis("…")).Tooltip(snapshot.Name)
				ui.Text(time.Unix(snapshot.CreatedAt, 0).Format("2006-01-02 15:04")).
					Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2))
			})
			iconButton(tr("Restore")+" "+snapshot.ID, "Restore saved work while keeping this entry", revertIcon, a.actionBusy, func() {
				a.confirmRestoreWorkSnapshot(snapshot)
			})
			iconButton("Delete "+snapshot.ID, "Delete this recovery entry", trashIcon, a.actionBusy, func() {
				a.confirmDeleteWorkSnapshot(snapshot)
			})
		})
	}
}

func fileRecoveryStageSummary(record repository.FileRecoveryRecord) string {
	stages := make([]string, 0, 3)
	for stage, entry := range []repository.FileRecoveryIndexEntry{
		record.Initial.Index.Stage1, record.Initial.Index.Stage2, record.Initial.Index.Stage3,
	} {
		if entry.Present {
			stages = append(stages, fmt.Sprint(stage+1))
		}
	}
	if len(stages) == 0 {
		return tr("Saved file and ordinary index entry")
	}
	return trf("Original index stages %s", strings.Join(stages, "/"))
}

func fileRecoveryStatus(record repository.FileRecoveryRecord) (string, string) {
	switch record.Status {
	case repository.FileRecoveryRestored:
		return tr("Restored"), tr("Original unresolved state restored")
	case repository.FileRecoveryInterrupted:
		if record.Progress == repository.FileRecoveryWorktreeRestored {
			return tr("Interrupted · index pending"), tr("The file step finished; retry verifies and resumes the index step")
		}
		return tr("Interrupted"), tr("Retry verifies the after-state before resuming")
	default:
		return tr("Ready"), tr("Ready to restore")
	}
}

// fileRecoveryList renders V2 conflict records above the independent V1
// discard/checkpoint list. Every row comes from a durable manifest discovered
// again on repository open, including interrupted two-phase restores.
func (a *app) fileRecoveryList() {
	c := ui.Current()
	records := a.snapshot.FileRecoveries
	if len(records) == 0 {
		return
	}
	if a.fileRecoveryFocus != "" {
		ordered := make([]repository.FileRecoveryRecord, 0, len(records))
		for _, record := range records {
			if record.OperationID == a.fileRecoveryFocus {
				ordered = append(ordered, record)
			}
		}
		for _, record := range records {
			if record.OperationID != a.fileRecoveryFocus {
				ordered = append(ordered, record)
			}
		}
		records = ordered
	}
	theme := c.Theme()
	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Icon(conflictIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Warning))
			ui.Text(tr("Conflict recovery")).Style(s.FontWeight(s.Bold), s.Grow(1))
			ui.Badge(fmt.Sprintf("%d", len(records)))
		})
		ui.Text(tr("Restores saved marker bytes, deletions, executable modes, and exact unmerged index stages.")).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		height := float32(min(len(records), 3)) * 84
		// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		list := a.keyboardList(&a.fileRecoveryRows, len(records)).Style(s.Height(height))
		// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
		list.Rows(func(row ui.ListRow) {
			record := records[row.Index]
			status, statusTip := fileRecoveryStatus(record)
			statusColor := s.Palette.Accent
			if record.Status == repository.FileRecoveryInterrupted {
				statusColor = s.Palette.Danger
			} else if record.Status == repository.FileRecoveryRestored {
				statusColor = s.Palette.Success
			}
			// The outer column is the gap between cards; the card is the bordered one.
			ui.Column(row.Context).Style(s.Width(s.Fill), s.Padding(3, 0)).Children(func() {
				// TODO(mygo 1.0): .Border(s.Palette.Border.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column(row.Context).Style(s.Width(s.Fill), s.Gap(3), s.Padding(5, 7), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border.Alpha(0.65)), s.Radius(theme.Radius)).Children(func() {
					ui.Row(row.Context).Style(s.Align(s.Center), s.Gap(7)).Children(func() {
						ui.Icon(row.Context, softResetIcon).Style(s.FontSize(14), s.TextColor(statusColor))
						ui.Text(row.Context, record.Path).Style(s.SingleLine(true), s.Grow(1)).Tooltip(record.Path)
						// TODO(mygo 1.0): .Background(statusColor.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Badge(row.Context, status).Style(s.Background(statusColor.Alpha(0.14)), s.TextColor(statusColor)).
							Tooltip(tr(statusTip))
					})
					ui.Row(row.Context).Style(s.Align(s.Center), s.Gap(7)).Children(func() {
						ui.Column(row.Context).Style(s.Gap(1), s.Grow(1)).Children(func() {
							ui.Text(row.Context, fileRecoveryStageSummary(record)).Style(s.SingleLine(true), s.TextColor(secondaryRowColor(theme, row)), s.FontSize(theme.FontSize-1))
							ui.Text(row.Context, time.Unix(record.UpdatedAt, 0).Format("2006-01-02 15:04")).
								Style(s.TextColor(secondaryRowColor(theme, row)), s.FontSize(theme.FontSize-2))
						})
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if fileRecoveryCanRestore(record) {
							label := tr("Restore unresolved")
							if record.Status == repository.FileRecoveryInterrupted {
								label = tr("Retry")
							}
							button := compactTextButton(ui.Button(row.Context, label)).
								Label(label).Tooltip(tr("Restore this saved state; newer changes to the same file stop the compare-and-swap")).
								Disabled(a.actionBusy)
							button.OnClick(func() {
								a.confirmRestoreFileRecovery(record)
							})
						}
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if record.Error != "" && record.Status == repository.FileRecoveryInterrupted {
						ui.Text(row.Context, record.Error).Style(s.SingleLine(true), s.TextColor(s.Palette.
							Danger), s.FontSize(theme.FontSize-2)).Tooltip(record.Error)

					}
				})
			})
		})
	})
}

func (a *app) confirmRestoreWorkSnapshot(snapshot repository.WorkSnapshot) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Restore Saved Work",
		message:      trf("Restore %s?", snapshot.Name),
		detail:       "New changes to the same paths stop the restore before anything is overwritten. The recovery entry is kept.",
		confirmLabel: "Restore",
		run: func() {
			a.beginRepositoryActionMessage(trf("Restored %s", snapshot.Name), "", func(ctx context.Context, session repository.Session) error {
				return session.RestoreWorkSnapshot(ctx, snapshot)
			}, nil)
		},
	})
}

func (a *app) confirmDeleteWorkSnapshot(snapshot repository.WorkSnapshot) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Saved Work",
		message:      trf("Delete %s?", snapshot.Name),
		detail:       "The entry will no longer be discoverable in lazygitGo. This cannot be undone from the app.",
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted %s", snapshot.Name), "", func(ctx context.Context, session repository.Session) error {
				return session.DeleteWorkSnapshot(ctx, snapshot)
			}, nil)
		},
	})
}

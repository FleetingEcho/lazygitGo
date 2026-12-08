package app

import (
	"context"
	"fmt"
	"strings"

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
	// uiport: stub. Original: git show 6290ff7:internal/app/recovery.go
}

// recoveryHeader names the dialog and carries its safety journal switch and
// close button.
func (a *app) recoveryHeader() {
	// uiport: stub. Original: git show 6290ff7:internal/app/recovery.go
}

// recoveryBody owns automatic discard recovery and named checkpoints.
// These refs are separate from ordinary stashes.
func (a *app) recoveryBody() {
	// uiport: stub. Original: git show 6290ff7:internal/app/recovery.go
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
	// uiport: stub. Original: git show 6290ff7:internal/app/recovery.go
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

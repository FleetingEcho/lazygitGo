package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// setSafetyJournal asks to turn the recovery point that precedes most actions on
// or off. Turning it off is immediate. Turning it on first says what it costs and
// waits for the answer: it stays off unless the user confirms. With it off,
// actions run without being backed up or listed for Undo.
func (a *app) setSafetyJournal(enabled bool) {
	if enabled && !a.settings.EnableSafetyJournal {
		// Whoever flips the switch, wherever it is, is told what it costs first.
		a.showSafetyJournalWarning = true
		return
	}
	a.applySafetyJournal(enabled)
}

// applySafetyJournal puts the choice in force and saves it.
func (a *app) applySafetyJournal(enabled bool) {
	a.settings.EnableSafetyJournal = enabled
	a.applySettingsChange()
}

// safetyJournalWarningModal asks before the journal is turned on, and says it can
// make some actions very slow. Dismissing it leaves the journal off.
func (a *app) safetyJournalWarningModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/safety_journal_switch.go
}

// safetyJournalEnabled is the window's current choice.
func (a *app) safetyJournalEnabled() bool {
	return a.settings.EnableSafetyJournal
}

// safetyJournalSetting is the Behavior page's switch for the journal.
func (a *app) safetyJournalSetting() {
	// uiport: stub. Original: git show 6290ff7:internal/app/safety_journal_switch.go
}

// safetyJournalToggle is the switch on the Recovery & checkpoints bottom bar,
// switch first and label after, as the Settings switches read. It turns the
// journal off or on from the place that shows it.
func (a *app) safetyJournalToggle() {
	// uiport: stub. Original: git show 6290ff7:internal/app/safety_journal_switch.go
}

// safetyJournalHeaderButton is the Changes header's switch for the journal. It
// shows the state at a glance (filled while on) and, on hover, says what the
// journal does and what it costs, so the choice is an informed one.
func (a *app) safetyJournalHeaderButton() {
	// uiport: stub. Original: git show 6290ff7:internal/app/safety_journal_switch.go
}

// safetyJournalOffNotice says plainly that nothing is being backed up, with a
// button to turn the journal back on.
func (a *app) safetyJournalOffNotice() {
	// uiport: stub. Original: git show 6290ff7:internal/app/safety_journal_switch.go
}

// journalStatusColor is the dot that leads a journal card: what the entry
// means at a glance.
func journalStatusColor(theme *ui.Theme, record repository.OperationRecord) s.Color {
	switch {
	case record.CanUndo():
		return theme.Success
	case record.Status == repository.OperationFailed:
		return theme.Danger
	case record.Status == repository.OperationInterrupted || record.Status == repository.OperationPending ||
		record.UndoStartedAt != 0:
		return theme.Warning
	}
	return theme.TextMuted
}

package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commandLogTimestampLayout is the full local timestamp in copied text and
// row tooltips. Compact rows show the clock, matching the rest of the log UI.
const commandLogTimestampLayout = "2006-01-02 15:04:05"

// commandLogModal is a read-only projection of one repository's canonical
// session logger. Its page size never controls command recording or output.
func (a *app) commandLogModal() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_command_log.go
}

// commandLogEntries copies the mutex-protected record before the frame walks
// it. Git and custom-command goroutines may continue recording concurrently.
func (a *app) commandLogEntries() []repository.CommandEntry {
	if a.commandLog == nil {
		return nil
	}
	return a.commandLog.Entries()
}

func (a *app) commandLogHeader(count int, entries []repository.CommandEntry) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_command_log.go
}

// commandLogBody virtualizes visible rows and reveals one exact command ID.
// EndReached is supplied by MyGo only after user scrolling, not initial layout
// or programmatic failure navigation. Expanding a page is in-memory UI work.
func (a *app) commandLogBody(entries []repository.CommandEntry) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_command_log.go
}

func commandLogEntryStatusStyle(entry repository.CommandEntry) (string, s.Color, *ui.SVG) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_command_log.go
	return *new(string), *new(s.Color), *new(*ui.SVG)
}

func (a *app) commandLogEntrySourceText(entry repository.CommandEntry) string {
	repositoryName := repoName(a.location.String())
	if repositoryName == "" {
		repositoryName = repoName(a.snapshot.Root)
	}
	if repositoryName == "" {
		repositoryName = tr("Current repository")
	}
	if entry.Shortcut != nil && entry.Shortcut.ID != "" {
		// A key press names the action it ran, so the log of keys can be traced
		// back to the action and not only the chord.
		return tr("Key press") + " · " + entry.Shortcut.ID + " · " + repositoryName
	}
	return commandLogSourceLabel(commandLogEntrySource(entry)) + " · " + tr("Session") + " · " + repositoryName
}

func (a *app) commandLogEntry(entry repository.CommandEntry, reveal ...bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_command_log.go
}

func (a *app) commandLogOutputExpanded(entry repository.CommandEntry) bool {
	if a.commandLogCollapsed[entry.ID()] {
		return false
	}
	if entry.Failed || a.commandLogExpanded[entry.ID()] {
		return true
	}
	// Any nonempty search makes matching output available too, including a
	// command whose output matched but whose command text did not.
	return strings.TrimSpace(a.commandLogQuery) != ""
}

func (a *app) commandLogEntryMenu(entry repository.CommandEntry) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_command_log.go
}

func (a *app) commandLogFooter(entries []repository.CommandEntry) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_command_log.go
}

func commandCount(count int) string {
	if count == 1 {
		return tr("1 command")
	}
	return trf("%d commands", count)
}

// formatCommandLog includes full local timestamps as well as the complete
// output even when that output is collapsed in a compact row.
func formatCommandLog(entries []repository.CommandEntry) string {
	var text strings.Builder
	for _, entry := range entries {
		if !entry.At.IsZero() {
			fmt.Fprintf(&text, "[%s] ", entry.At.Format(commandLogTimestampLayout))
		}
		fmt.Fprintf(&text, "%s", commandLogEntryText(entry))
		if entry.Duration >= time.Second {
			fmt.Fprintf(&text, " (%s)", commandLogDuration(entry.Duration))
		}
		text.WriteString("\n")
		if output := strings.TrimRight(entry.Output, "\n"); output != "" {
			text.WriteString(output)
			text.WriteString("\n")
		}
	}
	return text.String()
}

// commandLogDuration writes a duration the way the log shows it: seconds with
// one decimal under a minute, minutes and seconds beyond.
func commandLogDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

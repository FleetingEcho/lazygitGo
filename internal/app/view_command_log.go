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
	c := ui.Current()
	if !a.commandLogOpen {
		return
	}
	theme := c.Theme()
	entries := a.commandLogVisibleEntries()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(940), s.MaxWidth(s.Percent(94)), s.Height(s.Percent(92)), s.MaxHeight(s.Percent(92)), s.Padding(20), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Command log")).
				Children(func() {
					a.commandLogHeader(len(entries), entries)
					ui.Divider()
					a.commandLogTools()
					a.commandLogBody(entries)
					ui.Divider()
					a.commandLogFooter(entries)
				})
			// A question asked from here (Clear) sits above the log: its clicks
			// and its Escape are the question's, not a way out of the log.
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if a.confirm == nil && (panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape)) {
				a.closeCommandLog()
			}
		})
	})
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
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Icon(logIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Accent))
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Command log")).Style(s.FontSize(19), s.FontWeight(s.Bold))
			ui.Text(tr("Git, hosting and custom commands run in this workspace, with what they printed.")).
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		})
		ui.Badge(fmt.Sprintf("%d", count)).Label(tr("Matching commands"))
		iconButton("Copy log", "Copy every command and its output", copyIcon, len(entries) == 0, func() {
			// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
			c.Services().WriteClipboard(formatCommandLog(entries))
			a.notify("success", "Copied command log", trf("%d commands", len(entries)))
		})
		iconButton("Clear log", "Clear the command log", trashIcon, len(entries) == 0, func() {
			a.confirmClearCommandLog(len(entries))
		})
		iconButton("Close command log", "Escape", closeIcon, false, a.closeCommandLog)
	})
}

// commandLogBody virtualizes visible rows and reveals one exact command ID.
// EndReached is supplied by MyGo only after user scrolling, not initial layout
// or programmatic failure navigation. Expanding a page is in-memory UI work.
func (a *app) commandLogBody(entries []repository.CommandEntry) {
	c := ui.Current()
	reveal := a.commandLogReveal
	a.commandLogReveal = nil
	if len(entries) == 0 {
		message := tr("No commands in this section yet.")
		hint := tr("Your configured and one-off commands appear in Your commands.")
		if !a.commandLogUser {
			hint = tr("Git actions from lazygitGo appear in Background Git commands.")
		}
		if a.commandLogKeys {
			hint = tr("Every key you press that runs an action is recorded here, with the action it ran.")
		}
		hasSectionEntries := false
		origin := repository.CommandOriginGit
		if a.commandLogUser {
			origin = repository.CommandOriginUser
		}
		for _, entry := range a.commandLogEntries() {
			if entry.Origin == origin && (!a.commandLogKeys || commandLogEntrySource(entry) == "keyboard") {
				hasSectionEntries = true
				break
			}
		}
		filteredEmpty := hasSectionEntries && a.commandLogFiltersActive()
		if filteredEmpty {
			message = tr("No commands match your search.")
			hint = tr("Try a different search, status, source or time range.")
		}
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(30)).Children(func() {
			ui.Icon(logIcon).Style(s.FontSize(26), s.TextColor(s.Palette.TextMuted))
			ui.Text(message).Style(s.FontWeight(s.Bold))
			ui.Text(hint).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(360))
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if filteredEmpty && navButton(tr("Clear filters")).Clicked() {
				a.clearCommandLogFilters()
			}
		})
		return
	}

	limit := a.commandLogLimit
	if limit < commandLogPageSize {
		limit = commandLogPageSize
	}
	var revealRow int
	if reveal != nil {
		for index := len(entries) - 1; index >= 0; index-- {
			if entries[index].ID() == reveal.id && (reveal.log == nil || reveal.log == a.commandLog) {
				revealRow = len(entries) - 1 - index
				if limit < revealRow+1 {
					limit = revealRow + 1
				}
				break
			}
		}
	}
	if limit > len(entries) {
		limit = len(entries)
	}
	a.commandLogLimit = limit
	a.commandLogList.Key = func(row int) any {
		if id := entries[len(entries)-1-row].ID(); id != 0 {
			return id
		}
		// Directly constructed presentation fixtures have no logger identity.
		// Real records always have a nonzero monotonically increasing ID.
		return fmt.Sprintf("untracked-row-%d", row)
	}
	a.commandLogList.KeepOffset = false // anchor to command ID when newer entries arrive
	a.commandLogList.Label = func(row int) string {
		// The virtual row and its nested failure-highlight region need distinct
		// names for assistive technology and exact-region geometry tests.
		return commandLogEntryText(entries[len(entries)-1-row])
	}
	a.commandLogList.NearEnd = 0
	a.commandLogList.EndReached = func(last int) {
		if a.commandLogLimit >= len(entries) {
			return
		}
		a.commandLogLimit = min(a.commandLogLimit+commandLogPageSize, len(entries))
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	list := ui.List(&a.commandLogList, limit).
		Style(s.Grow(1), s.Width(s.Fill)).KeepScrollbars(true).TrackScroll(&a.commandLogScroll).
		Label(tr("Command history"))
	// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
	list.Rows(func(row ui.ListRow) {
		index := len(entries) - 1 - row.Index
		entry := entries[index]
		ui.Column(row.Context).Style(s.Width(s.Fill)).Children(func() {
			a.commandLogEntry(row.Context, entry, reveal != nil && entry.ID() == reveal.id)
			ui.Divider(row.Context)
		})
	})
	if reveal != nil && revealRow > 0 {
		// Count is already installed by List, so this is a same-layout request.
		a.commandLogList.ScrollIntoView(revealRow)
	}
}

func commandLogEntryStatusStyle(entry repository.CommandEntry) (string, s.Color, *ui.SVG) {
	switch commandLogEntryStatus(entry) {
	case commandLogStatusFailed:
		return tr("Failed"), s.Palette.Danger, conflictIcon
	case commandLogStatusRunning:
		return tr("Running"), s.Palette.Warning, refreshIcon
	default:
		return tr("Succeeded"), s.Palette.Success, commandSuccessIcon
	}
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
	c := ui.Current()
	theme := c.Theme()
	status, statusColor, statusIcon := commandLogEntryStatusStyle(entry)
	container := ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(8, 6)).Selectable().
		Role(ui.RoleRegion).Label(commandLogEntryText(entry))
	if entry.Failed {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		container = container.Background(s.Palette.Danger.Alpha(0.14)).
			Border(1, s.Palette.Danger.Alpha(0.55)).Radius(theme.Radius - 1)
	}
	if len(reveal) > 0 && reveal[0] {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		container = container.Border(2, s.Palette.Accent)
	}
	container.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinWidth(0)).Children(func() {
			// The adjacent badge owns the accessible status name; announcing
			// the same status again for this decorative icon would be redundant.
			// TODO(mygo 1.0): .TextColor(statusColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(statusIcon).Style(s.FontSize(16), s.TextColor(statusColor)).Tooltip(status)
			ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
				// A long command wraps onto more lines rather than being cut off,
				// so all of it can be read and selected.
				commandLogHighlighted(commandLogEntryText(entry), a.commandLogQuery, s.Palette.Text).
					Style(s.MinWidth(0))
			})
			// TODO(mygo 1.0): .Background(statusColor.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(statusColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Badge(status).Style(s.Background(statusColor.Alpha(0.14)), s.TextColor(statusColor), s.FontSize(theme.FontSize-2)).Tooltip(tr("Command status"))
			// Only a command that took a noticeable time shows how long: it is
			// what tells a slow repository from a slow command.
			if entry.Duration >= time.Second {
				ui.Text(commandLogDuration(entry.Duration)).Style(s.TextColor(s.Palette.Warning), s.FontSize(theme.FontSize-1)).Tooltip(tr("How long the command ran"))
			}
			if !entry.At.IsZero() {
				absolute := entry.At.Local().Format(commandLogTimestampLayout)
				ui.Text(entry.At.Local().Format("15:04")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1)).Tooltip(absolute).Label(absolute)
			}
			a.commandLogEntryMenu(entry)
		})
		ui.Row().Style(s.Padding(0, 26), s.Width(s.Fill)).Children(func() {
			ui.Text(a.commandLogEntrySourceText(entry)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-2), s.SingleLine(true), s.Ellipsis("…")).
				Tooltip(commandLogSourceLabel(commandLogEntrySource(entry)) + " · " + tr("Session"))
		})
		expanded := a.commandLogOutputExpanded(entry)
		output := strings.TrimRight(entry.Output, "\n")
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if output != "" && expanded {
			// The indent is padding of a row, not a margin of the box: a full-width
			// box with a left margin ran past the dialog's right edge.
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(4, 0, 0, 26)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(7, 9), s.Radius(theme.Radius-1), s.Background(s.Palette.
					Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border)).Children(func() {
					for line := range strings.SplitSeq(output, "\n") {
						commandLogHighlighted(line, a.commandLogQuery, s.Palette.TextMuted).Style(s.MinWidth(0))
					}
				})
			})
		}
	})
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
	c := ui.Current()
	hasOutput := strings.TrimSpace(entry.Output) != ""
	// TODO(mygo 1.0): .Radius(c.Theme().Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	button := navButtonBase().Style(s.Padding(4), s.Radius(c.Theme().Radius)).
		Label(tr("Command actions")).Tooltip(tr("Copy or inspect this command"))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.PopoverMenuButton(func(menu *ui.Menu) {
		if hasOutput {
			label := tr("Show output")
			if a.commandLogOutputExpanded(entry) {
				label = tr("Hide output")
			}
			// TODO(mygo 1.0): this handler changes a.commandLogCollapsed, a.commandLogCollapsed[entry.ID()], a.commandLogExpanded, a.commandLogExpanded[entry.ID()], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			menu.Item(label).OnClick(func() {
				if a.commandLogCollapsed == nil {
					a.commandLogCollapsed = make(map[uint64]bool)
				}
				if a.commandLogOutputExpanded(entry) {
					a.commandLogCollapsed[entry.ID()] = true
				} else {
					delete(a.commandLogCollapsed, entry.ID())
					if a.commandLogExpanded == nil {
						a.commandLogExpanded = make(map[uint64]bool)
					}
					a.commandLogExpanded[entry.ID()] = true
				}
			})
		}
		menu.Item(tr("Copy command")).OnClick(func() {
			// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
			c.Services().WriteClipboard(commandLogEntryText(entry))
		})
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if hasOutput && menu.Item(tr("Copy output")).Chosen() {
			c.Services().WriteClipboard(entry.Output)
		}
	})
	button.Children(func() {
		ui.Icon(moreIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *app) commandLogFooter(entries []repository.CommandEntry) {
	c := ui.Current()
	theme := c.Theme()
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		shown := min(a.commandLogLimit, len(entries))
		count := commandCount(len(entries))
		if shown < len(entries) {
			count = trf("Showing %d of %d commands", shown, len(entries))
		}
		ui.Text(count).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if shown < len(entries) {
			ui.Text(tr("Scroll down to load more")).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1), s.Grow(1))
		} else {
			ui.Box().Style(s.Grow(1))
		}
		dialogSecondaryButton(tr("Cancel")).OnClick(func() {
			a.closeCommandLog()
		})
		navPrimaryButton(tr("Done")).OnClick(func() {
			a.closeCommandLog()
		})
	})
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

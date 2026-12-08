package app

import (
	"fmt"

	"github.com/egoist/mygo/legacy/ui"
)

// resourceUsageText is what the status bar says: the app's processor share of
// the whole machine and its memory, averaged over the last few seconds.
func resourceUsageText(s resourceSnapshot) string {
	memory := formatBytes(int64(s.RSSBytes))
	if !s.HaveCPU {
		return tr("RAM") + " " + memory
	}
	return fmt.Sprintf("%s %.0f%% · %s %s", tr("CPU"), s.CPUPercent, tr("RAM"), memory)
}

// resourceUsageView is the readout at the left of the status bar's buttons. A
// right click on it offers to hide it; the bar's own menu brings it back.
func (a *app) resourceUsageView(c *ui.Context) {
	snapshot := resourceUsage.Load()
	if snapshot == nil || !a.statusActionVisible("resource-usage") {
		return
	}
	theme := c.Theme()
	color := theme.TextMuted
	// Past half of what the app lets itself use, the numbers turn to a warning.
	if snapshot.HaveCPU && snapshot.CPUPercent >= 100*resourceCPUShare ||
		snapshot.TotalBytes > 0 && float64(snapshot.RSSBytes) >= resourceMemoryShare*float64(snapshot.TotalBytes) {
		color = theme.Warning
	}
	text := resourceUsageText(*snapshot)
	item := navButtonBase(c).AlignItems(ui.Center).Padding(2, 6).Radius(theme.Radius).Label(text)
	if item.Hovered() {
		item.Background(theme.SurfaceHover)
	}
	// Only a click opens the memory details; hovering the readout, like a tooltip,
	// does nothing.
	if item.Clicked() {
		if a.memoryDetails.open {
			a.memoryDetails.open = false
		} else {
			a.openMemoryDetails()
		}
	}
	item.HasPopup(ui.PopupDialog).Expanded(a.memoryDetails.open)
	item.PopoverMenu(func(m *ui.Menu) {
		if m.Item(tr("Hide CPU and memory usage")).Chosen() {
			a.settings.HiddenStatusActions = setToolbarActionVisible(a.settings.HiddenStatusActions, statusToolbarActions, "resource-usage", false)
			a.memoryDetails.open = false
			a.settingsChanged(nil)
		}
	})
	item.Children(func() {
		ui.Text(c, text).FontSize(theme.FontSize - 1).TextColor(color).SingleLine()
	})
	ui.Popover(c, item, &a.memoryDetails.open, func() { a.memoryDetailsPanel(c) })
}

// memoryDetailsPanel says where the memory is: the system's figure for the app
// against what the Go heap, the stacks and the rest account for, the biggest
// allocations still in use, and what this tab holds.
func (a *app) memoryDetailsPanel(c *ui.Context) {
	theme := c.Theme()
	state := &a.memoryDetails
	row := func(label string, value uint64, tip string) {
		line := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16)
		if tip != "" {
			line.Tooltip(tip)
		}
		line.Children(func() {
			ui.Text(c, label).Grow(1).Shrink(1).MinWidth(0).TextColor(theme.TextMuted)
			ui.Text(c, formatBytes(int64(value))).Bold()
		})
	}
	ui.Column(c).Width(420).Gap(8).Padding(12).Role(ui.RoleDialog).Label(tr("Memory details")).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tr("Memory details")).Bold().FontSize(theme.FontSize + 1).Grow(1)
			// Only the first measurement shows a spinner. Later ones run every
			// second under the figures already on screen, which just change.
			if state.loading && state.data == nil {
				ui.Spinner(c).Label(tr("Measuring…"))
			}
			iconButton(c, "Close", "Escape", closeIcon, false, func() { a.memoryDetails.open = false })
		})
		ui.Text(c, tr("What the app holds right now. The Go heap is its own data; the rest is the runtime and the graphics stack.")).
			TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
		data := state.data
		if data == nil {
			ui.Text(c, tr("Measuring…")).TextColor(theme.TextMuted)
			return
		}
		ui.Divider(c)
		row(tr("Held by the app"), data.Held, tr("What the system counts for this process, without shared libraries."))
		row("  "+tr("Go heap, live data"), data.HeapLive, tr("Data the app can still reach: its files, commits, diffs, caches and pictures."))
		row("  "+tr("Go heap, freed but not yet returned"), data.HeapIdle, tr("Memory the app is done with but has not given back to the system. \"Return idle memory\" gives it back."))
		row("  "+tr("Thread stacks"), data.Stacks, "")
		row("  "+tr("Everything else (graphics, runtime)"), data.Other(), tr("Drawing buffers, the runtime's tables and libraries the app uses."))
		if data.LanguageServers > 0 {
			line := navButtonBase(c).FillWidth().AlignItems(ui.Center).Gap(16).Padding(2, 0).
				Label(tr("Language servers (not counted above)")).
				Tooltip(tr("Memory held by the language servers the app started. It belongs to them, not to the app, and is left out of the status bar. Click to stop them."))
			line.Children(func() {
				ui.Row(c).Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Center).Gap(5).Children(func() {
					ui.Icon(c, languageServerOnlineIcon).FontSize(14).TextColor(theme.TextMuted)
					ui.Text(c, tr("Language servers (not counted above)")).Shrink(1).MinWidth(0).TextColor(theme.TextMuted).Underline()
				})
				ui.Text(c, formatBytes(int64(data.LanguageServers))).Bold()
			})
			if line.Clicked() {
				a.memoryDetails.open = false
				a.confirmStopLanguageServers()
			}
		}
		if progress := a.code.searchIndex.progress; progress.building() {
			ui.Divider(c)
			ui.Text(c, tr("Search index build (temporary)")).Bold()
			row(tr("Held by the build"), data.IndexBuild, tr("What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap."))
			ui.Row(c).FillWidth().Gap(16).Children(func() {
				ui.Text(c, tr("Files processed")).Grow(1).TextColor(theme.TextMuted)
				ui.Text(c, fmt.Sprintf("%d / %d", progress.done.Load(), progress.total.Load())).Bold()
			})
			ui.Text(c, tr("Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.")).
				TextColor(theme.TextMuted).FontSize(theme.FontSize - 1)
		}
		ui.Divider(c)
		ui.Text(c, tr("This tab")).Bold()
		count := func(label string, n int) {
			ui.Row(c).FillWidth().Gap(16).Children(func() {
				ui.Text(c, label).Grow(1).TextColor(theme.TextMuted)
				ui.Text(c, fmt.Sprint(n)).Bold()
			})
		}
		count(tr("Code files open"), len(a.code.documents))
		count(tr("Commits loaded"), len(a.snapshot.Commits))
		count(tr("Changed files listed"), len(a.snapshot.Files))
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			iconTextButtonState(c, "Return idle memory", "Give the memory the app is done with back to the system", clearHistoryIcon, true, false, a.returnIdleMemory)
		})
	})
}

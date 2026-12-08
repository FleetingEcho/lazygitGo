package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
func (a *app) resourceUsageView() {
	c := ui.Current()
	snapshot := resourceUsage.Load()
	if snapshot == nil || !a.statusActionVisible("resource-usage") {
		return
	}
	theme := c.Theme()
	color := style.Palette.TextMuted
	// Past half of what the app lets itself use, the numbers turn to a warning.
	if snapshot.HaveCPU && snapshot.CPUPercent >= 100*resourceCPUShare ||
		snapshot.TotalBytes > 0 && float64(snapshot.RSSBytes) >= resourceMemoryShare*float64(snapshot.TotalBytes) {
		color = style.Palette.Warning
	}
	text := resourceUsageText(*snapshot)
	item := navButtonBase().Style(style.Align(style.Center), style.Padding(2, 6), style.Radius(theme.Radius)).Label(text)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if item.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		item.Background(style.Palette.SurfaceHover)
	}
	// Only a click opens the memory details; hovering the readout, like a tooltip,
	// does nothing.
	// TODO(mygo 1.0): this handler changes a.memoryDetails.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	item.OnClick(func() {
		if a.memoryDetails.open {
			a.memoryDetails.open = false
		} else {
			a.openMemoryDetails()
		}
	})
	item.HasPopup(ui.PopupDialog).Expanded(a.memoryDetails.open)
	item.PopoverMenu(func(m *ui.Menu) {
		// TODO(mygo 1.0): this handler changes a.settings.HiddenStatusActions, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(tr("Hide CPU and memory usage")).OnClick(func() {
			a.settings.HiddenStatusActions = setToolbarActionVisible(a.settings.HiddenStatusActions, statusToolbarActions, "resource-usage", false)
			a.memoryDetails.open = false
			a.settingsChanged(nil)
		})
	})
	item.Children(func() {
		ui.Text(text).Style(style.FontSize(theme.FontSize-1), style.TextColor(color), style.SingleLine(true))
	})
	// TODO(mygo 1.0): ui.Popover takes a signal in 1.0, not a pointer: keep a.memoryDetails.open in a *ui.Signal and pass it
	ui.Popover(item, &a.memoryDetails.open, func() { a.memoryDetailsPanel() })
}

// memoryDetailsPanel says where the memory is: the system's figure for the app
// against what the Go heap, the stacks and the rest account for, the biggest
// allocations still in use, and what this tab holds.
func (a *app) memoryDetailsPanel() {
	c := ui.Current()
	theme := c.Theme()
	state := &a.memoryDetails
	row := func(label string, value uint64, tip string) {
		line := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(16))
		if tip != "" {
			line.Tooltip(tip)
		}
		line.Children(func() {
			ui.Text(label).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.TextColor(style.Palette.TextMuted))
			ui.Text(formatBytes(int64(value))).Style(style.FontWeight(style.Bold))
		})
	}
	ui.Column().Style(style.Width(420), style.Gap(8), style.Padding(12)).Role(ui.RoleDialog).Label(tr("Memory details")).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Text(tr("Memory details")).Style(style.FontWeight(style.Bold), style.FontSize(theme.FontSize+1), style.Grow(1))
			// Only the first measurement shows a spinner. Later ones run every
			// second under the figures already on screen, which just change.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.loading && state.data == nil {
				ui.Spinner().Label(tr("Measuring…"))
			}
			iconButton("Close", "Escape", closeIcon, false, func() { a.memoryDetails.open = false })
		})
		ui.Text(tr("What the app holds right now. The Go heap is its own data; the rest is the runtime and the graphics stack.")).
			Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
		data := state.data
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if data == nil {
			ui.Text(tr("Measuring…")).Style(style.TextColor(style.Palette.TextMuted))
			return
		}
		ui.Divider()
		row(tr("Held by the app"), data.Held, tr("What the system counts for this process, without shared libraries."))
		row("  "+tr("Go heap, live data"), data.HeapLive, tr("Data the app can still reach: its files, commits, diffs, caches and pictures."))
		row("  "+tr("Go heap, freed but not yet returned"), data.HeapIdle, tr("Memory the app is done with but has not given back to the system. \"Return idle memory\" gives it back."))
		row("  "+tr("Thread stacks"), data.Stacks, "")
		row("  "+tr("Everything else (graphics, runtime)"), data.Other(), tr("Drawing buffers, the runtime's tables and libraries the app uses."))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if data.LanguageServers > 0 {
			line := navButtonBase().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(16), style.Padding(2, 0)).
				Label(tr("Language servers (not counted above)")).
				Tooltip(tr("Memory held by the language servers the app started. It belongs to them, not to the app, and is left out of the status bar. Click to stop them."))
			line.Children(func() {
				ui.Row().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Align(style.Center), style.Gap(5)).Children(func() {
					ui.Icon(languageServerOnlineIcon).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
					ui.Text(tr("Language servers (not counted above)")).Style(style.Shrink(1), style.MinWidth(0), style.TextColor(style.Palette.TextMuted), style.Underline(true))
				})
				ui.Text(formatBytes(int64(data.LanguageServers))).Style(style.FontWeight(style.Bold))
			})
			// TODO(mygo 1.0): this handler changes a.memoryDetails.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			line.OnClick(func() {
				a.memoryDetails.open = false
				a.confirmStopLanguageServers()
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if progress := a.code.searchIndex.progress; progress.building() {
			ui.Divider()
			ui.Text(tr("Search index build (temporary)")).Style(style.FontWeight(style.Bold))
			row(tr("Held by the build"), data.IndexBuild, tr("What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap."))
			ui.Row().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
				ui.Text(tr("Files processed")).Style(style.Grow(1), style.TextColor(style.Palette.TextMuted))
				ui.Textf("%d / %d", progress.done.Load(), progress.total.Load()).Style(style.FontWeight(style.Bold))
			})
			ui.Text(tr("Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.")).
				Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
		}
		ui.Divider()
		ui.Text(tr("This tab")).Style(style.FontWeight(style.Bold))
		count := func(label string, n int) {
			ui.Row().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
				ui.Text(label).Style(style.Grow(1), style.TextColor(style.Palette.TextMuted))
				ui.Text(fmt.Sprint(n)).Style(style.FontWeight(style.Bold))
			})
		}
		count(tr("Code files open"), len(a.code.documents))
		count(tr("Commits loaded"), len(a.snapshot.Commits))
		count(tr("Changed files listed"), len(a.snapshot.Files))
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(8)).Children(func() {
			iconTextButtonState("Return idle memory", "Give the memory the app is done with back to the system", clearHistoryIcon, true, false, a.returnIdleMemory)
		})
	})
}

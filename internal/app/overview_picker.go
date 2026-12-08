package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	overviewPickerHeaderHeight = 76
	overviewPickerFooterHeight = 64
	overviewPickerListPadding  = 24
	overviewPickerRowHeight    = 56
	overviewPickerRowGap       = 8
)

// overviewPickerState is the home page's list of saved Overviews, opened by its
// Overview entry. The set is read from disk each time it opens, so it is never
// older than the file.
type overviewPickerState struct {
	open   bool
	config overviewConfig
}

// openOverviewPicker is what the home page's Overview entry does. With saved
// Overviews it lists them; with none there is nothing to choose from, so it goes
// straight to making the first one.
func (a *app) openOverviewPicker() {
	config := loadOverviewConfig(a.dataDir())
	if len(config.Overviews) == 0 {
		a.newOverviewFromPicker()
		return
	}
	a.overviewPicker = overviewPickerState{open: true, config: config}
}

func (a *app) closeOverviewPicker() { a.overviewPicker = overviewPickerState{} }

// chooseOverview opens the Overview tab on one of the saved Overviews.
func (a *app) chooseOverview(id string, intent overviewIntent) {
	a.closeOverviewPicker()
	if a.openOverviewTab != nil {
		a.openOverviewTab(id, intent)
	}
}

// confirmDeleteOverviewByID asks before dropping a saved Overview. Only the saved
// list of repositories goes; the repositories themselves are never touched.
func (a *app) confirmDeleteOverviewByID(id string) {
	def := a.overviewPicker.config.byID(id)
	if def == nil {
		return
	}
	name := def.Name
	a.askConfirm(confirmRequest{
		title:        "Delete Overview",
		message:      trf("Delete the Overview %s?", name),
		detail:       "Only this list of repositories is removed. The repositories themselves are not touched.",
		confirmLabel: "Delete",
		destructive:  true,
		run:          func() { a.deleteOverviewByID(id) },
	})
}

// deleteOverviewByID removes the Overview from the saved file and from the list
// on screen. The Overview tab, if open, reads the file again the next time it is
// shown, so it never keeps a deleted one.
func (a *app) deleteOverviewByID(id string) {
	config := loadOverviewConfig(a.dataDir())
	kept := config.Overviews[:0:0]
	for _, def := range config.Overviews {
		if def.ID != id {
			kept = append(kept, def)
		}
	}
	config.Overviews = kept
	if config.Active == id {
		config.Active = ""
	}
	_ = saveOverviewConfig(a.dataDir(), config)
	if !a.overviewPicker.open {
		return
	}
	a.overviewPicker.config = config
	if len(config.Overviews) == 0 {
		a.closeOverviewPicker()
	}
}

// overviewSummary lists the first few repositories and the total.
func overviewSummary(def overviewDef) string {
	if len(def.Repos) == 0 {
		return tr("No repositories")
	}
	const shown = 3
	names := make([]string, 0, shown)
	for i, repo := range def.Repos {
		if i >= shown {
			break
		}
		names = append(names, repo.displayName())
	}
	summary := strings.Join(names, ", ")
	if extra := len(def.Repos) - shown; extra > 0 {
		summary += " " + trf("+%d more", extra)
	}
	count := trf("%d repositories", len(def.Repos))
	if len(def.Repos) == 1 {
		count = tr("1 repository")
	}
	return summary + " · " + count
}

func (a *app) overviewPickerModal() {
	c := ui.Current()
	picker := &a.overviewPicker
	if !picker.open {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.45))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			rows := len(picker.config.Overviews)
			listHeight := 2*overviewPickerListPadding + rows*overviewPickerRowHeight +
				max(0, rows-1)*overviewPickerRowGap
			// Give the scroll viewport a bounded height while keeping short lists compact.
			const chromeHeight = overviewPickerHeaderHeight + overviewPickerFooterHeight + 4 // border and dividers
			height := float32(chromeHeight + min(listHeight, 376))
			// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			panel := ui.Column().Style(s.Width(560), s.Height(height), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(90)), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+8), s.Shadow(s.BoxShadow{X: 0, Y: 18, Blur: 48, Spread: 0, Color: s.RGBA(0, 0, 0, 0.32)}), s.Overflow(s.Clip)).
				Role(ui.RoleDialog).Label(tr("Overviews")).
				Children(func() {
					ui.Row().Style(s.Height(overviewPickerHeaderHeight), s.NoShrink(true), s.Padding(0, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.15)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(theme.Radius+3), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.15))).Children(func() {
							ui.Icon(overviewIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						})
						ui.Text(tr("Overviews")).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(18), s.FontWeight(s.Bold))
						iconButton("Close overviews", "Close (Esc)", closeIcon, a.confirm != nil,
							a.closeOverviewPicker)
					})
					ui.Divider()
					ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Label(tr("Saved Overviews")).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(overviewPickerListPadding, 18), s.Gap(overviewPickerRowGap)).Children(func() {
							for _, def := range picker.config.Overviews {
								a.overviewPickerRow(def)
							}
						})
					})
					ui.Divider()
					ui.Row().Style(s.Height(overviewPickerFooterHeight), s.NoShrink(true), s.Padding(0, 18), s.Align(s.Center), s.Justify(s.End)).Children(func() {
						navPrimaryButton("").Label(tr("New overview")).Style(s.Height(36), s.Padding(0, 14), s.Gap(8), s.Radius(theme.Radius+2)).
							OnClick(a.newOverviewFromPicker).Children(func() {
							ui.Icon(plusIcon).Style(s.FontSize(15))
							ui.Text(tr("New overview")).Style(s.FontSize(12), s.SingleLine(true))
						})
					})
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if a.confirm == nil && a.pickerEdit == nil && (panel.PressedOutside() || a.onOverlayShortcut(back, 0, ui.KeyEscape,
				shortcut("overview/picker-close", "Escape", tr("Close")), nil)) {
				a.closeOverviewPicker()
			}
		})
	})
}

// overviewPickerRow keeps opening, editing and deleting in one card with
// separate controls for each action.
func (a *app) overviewPickerRow(def overviewDef) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	c.Key("overview-pick:" + def.ID)
	summary := overviewSummary(def)
	item := ui.Row().Style(s.Width(s.Fill), s.Height(overviewPickerRowHeight), s.NoShrink(true), s.Align(s.Center), s.Gap(4), s.Padding(5, 8), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Radius(theme.Radius+3))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if item.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		item.Background(s.Palette.SurfaceHover)
	}
	item.Children(func() {
		open := navButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(10), s.Padding(0, 8), s.Radius(theme.Radius)).
			Label(trf("Open %s", def.Name)).Tooltip(def.Name + " · " + summary).
			OnClick(func() { a.chooseOverview(def.ID, overviewShow) })
		open.Children(func() {
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(theme.Radius), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
				Accent.Alpha(0.1))).Children(func() {
				ui.Icon(folderIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
			})
			ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(def.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
				ui.Text(summary).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
			})
		})
		flatIconButton("Edit "+def.Name, "Rename this Overview or change its repositories", editIcon, 14, 6, a.confirm != nil,
			func() { a.editOverviewFromPicker(def.ID) })
		flatIconButton("Delete "+def.Name, "Delete this Overview", trashIcon, 14, 6, a.confirm != nil,
			func() { a.confirmDeleteOverviewByID(def.ID) })
		// Open is the last control on the row, at its right edge.
		flatIconButton(trf("Open %s", def.Name), "Open this Overview", chevronRightIcon, 14, 6, a.confirm != nil,
			func() { a.chooseOverview(def.ID, overviewShow) })
	})
}

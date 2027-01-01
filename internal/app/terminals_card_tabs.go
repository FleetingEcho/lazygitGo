package app

import (
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The parts of a tab in the card's bar, which its width is told from.
const (
	cardTabGap      float32 = 4
	cardTabPadding  float32 = 9
	cardTabInnerGap float32 = 6
	cardTabDotW     float32 = 7
	// cardTabsBeforeName is how many tabs come before the chosen one's name: a
	// bar without room for as many says it with the icon alone.
	cardTabsBeforeName = 3
)

// cardTabFit is what the card's bar has room for: the tabs in it, those of them
// with their names, and the ones behind the More button.
type cardTabFit struct{ shown, named, more []int }

// fitCardTabs is what fits in a bar room wide.
func (a *app) fitCardTabs(room float32) cardTabFit {
	tabs := a.cardTabsInBar()
	if room <= 0 { // not measured yet
		return cardTabFit{shown: tabs}
	}
	return fitTabs(room, tabs, cardTabOf(a.workspaceTab), len(a.cardTabsInMore()) > 0, a.cardTabWidth)
}

// fitTabs fits tabs in a bar room wide. They go behind the More button one at a
// time from the last, but for the chosen one. With room to spare, the first tabs
// have their names, after the chosen one. button says the More button is there in
// any case.
func fitTabs(room float32, tabs []int, chosen int, button bool, width func(tab int) (icon, name float32)) cardTabFit {
	fit := cardTabFit{shown: slices.Clone(tabs)}
	used := -cardTabGap
	for _, tab := range tabs {
		icon, _ := width(tab)
		used += icon + cardTabGap
	}
	if button {
		used += iconButtonWidth + cardTabGap
	}
	drop := func(most float32, least int) {
		for used > most && len(fit.shown) > least {
			at := len(fit.shown) - 1
			if fit.shown[at] == chosen {
				at--
			}
			if at < 0 {
				return
			}
			if len(fit.more) == 0 && !button {
				used += iconButtonWidth + cardTabGap
			}
			icon, _ := width(fit.shown[at])
			used -= icon + cardTabGap
			fit.more = slices.Insert(fit.more, 0, fit.shown[at])
			fit.shown = slices.Delete(fit.shown, at, at+1)
		}
	}
	drop(room, 1)
	name := func(tab int) bool {
		_, long := width(tab)
		if used+long > room {
			return false
		}
		used += long
		fit.named = append(fit.named, tab)
		return true
	}
	if slices.Contains(fit.shown, chosen) && !name(chosen) {
		_, long := width(chosen)
		before := cardTabFit{shown: slices.Clone(fit.shown), more: slices.Clone(fit.more)}
		was := used
		if drop(room-long, min(cardTabsBeforeName, len(fit.shown))); !name(chosen) {
			fit, used = before, was
		}
	}
	for _, tab := range fit.shown {
		if tab != chosen && !name(tab) {
			break
		}
	}
	return fit
}

// cardTabWidth is how wide a tab is with its icon alone, and what its name adds.
func (a *app) cardTabWidth(section int) (icon, name float32) {
	icon = 2*cardTabPadding + terminalsCardIconSize
	switch section {
	case sectionChanges:
		if count := a.sectionCount(sectionChanges); count > 0 {
			icon += cardTabInnerGap + textWidth(strconvCount(count), -1)
		}
	case sectionCode:
		if a.codeUnsaved() {
			icon += cardTabInnerGap + cardTabDotW
		}
	}
	return icon, cardTabInnerGap + textWidth(tr(a.sectionLabel(section)), 0)
}

// textWidth is how wide a line of text is in the window's font, larger by delta.
// It is a whole number, as what is laid out has.
func textWidth(text string, delta float32) float32 {
	theme := ui.Current().Theme()
	look := []s.Attr{s.FontSize(theme.FontSize + delta)}
	if theme.Font != "" {
		look = append(look, s.Font(theme.Font))
	}
	return float32(math.Ceil(float64(ui.ShapeText(text, s.Of(look...), 0).Width)))
}

// cardMoreTabs is the button for the tabs behind it: those the user keeps there
// and those the bar has no room for. They are listed to choose from, and to drag
// into another order or out to the bar. A tab dropped on the button joins them.
func (a *app) cardMoreTabs(c *terminalsCard, tabs func() []int) {
	open := ui.NewSignal(false)
	c.more = open
	ui.OnCleanup(func() {
		if c.more == open {
			c.more = nil
		}
	})
	button := quietButton(5).Style(s.NoShrink(true)).Label(tr("More tabs")).Tooltip(tr("More tabs") + "\n" + tr("Drop a tab here to put it away."))
	button.HasPopup(ui.PopupDialog).Expanded(open).OnClick(handler(func() { open.Set(!open.Peek()) }))
	a.cardTabDrop(button, -1, true)
	button.Children(func() {
		ui.Icon(moreIcon).Style(s.FontSize(terminalsCardIconSize), s.TextColor(s.Palette.Text))
	})
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Role(ui.RoleDialog).Label(tr("More tabs")).Style(s.MinWidth(210), s.Gap(2), s.Padding(6)).Children(func() {
			ui.For(live(tabs), func(section int) string { return workspaceSectionIDs[section] }, func(section int) {
				a.cardMoreTab(c, section, func() { open.Set(false) })
			})
			ui.Text(tr("Drag to reorder, or out to the bar.")).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(4, 8, 2), s.SingleLine(true))
		})
	})
}

// cardMoreTab is a tab in the list behind the More button.
func (a *app) cardMoreTab(c *terminalsCard, section int, closeList func()) {
	chosen := func() bool { trackUI(); return cardTabOf(a.workspaceTab) == section }
	row := navButtonBase().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Justify(s.Start), s.Align(s.Center), s.Gap(9), s.Padding(6, 8), cornerRadius(5), s.Dynamic(func() s.Attr {
		if chosen() {
			return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
		}
		return s.Hover(s.Background(s.Palette.SurfaceHover))
	})).Label(live(func() string { return tr(a.sectionLabel(section)) })).OnClick(handler(func() {
		closeList()
		c.show(section)
	}))
	a.cardTabDragged(row, section, a.settings.cardTabBehind(section))
	row.Children(func() {
		ui.Icon(sectionIcons[section]).Style(s.FontSize(terminalsCardIconSize))
		ui.Text(live(func() string { return tr(a.sectionLabel(section)) })).Style(s.SingleLine(true), s.Grow(1))
		a.cardTabMark(section)
	})
}

// cardTabDrag is a tab of the card on its way to another place in the bar, or
// behind its More button.
type cardTabDrag struct{ section int }

// cardTabDragged lets a tab be dragged onto another, to take its place. behind is
// the side of the More button it is on. Its menu moves it to the other.
func (a *app) cardTabDragged(tab ui.Element, section int, behind bool) {
	tab.Drag(cardTabDrag{section}).PopoverMenu(safeEvent(func(m *ui.Menu) {
		label, icon, away := "Move to More", moreIcon, true
		if a.settings.cardTabBehind(section) {
			label, icon, away = "Move to the bar", pinIcon, false
		}
		if !a.editorOnlyWorkspace() {
			toolbarMenuItem(m, label, icon, func() { a.putCardTab(section, -1, away) })
			m.Separator()
		}
		toolbarMenuItem(m, "Arrange the tabs", settingsIcon, a.arrangeCardTabs)
	}))
	a.cardTabDrop(tab, section, behind)
}

// cardTabDrop has a tab that is dropped on an element take the place of target,
// or go to the end on its side of the More button, for -1.
func (a *app) cardTabDrop(on ui.Element, target int, behind bool) {
	over := ui.NewSignal(false)
	on.Style(dropFace(over)).
		OnDragOver(safeEvent2(func(dragged cardTabDrag, in bool) { over.Set(in && dragged.section != target) })).
		OnDrop(safeEvent2(func(dragged cardTabDrag, _ ui.Point) {
			over.Set(false)
			if dragged.section != target {
				a.putCardTab(dragged.section, target, behind)
			}
		}))
}

func (a *app) putCardTab(section, target int, behind bool) {
	before := ""
	if target >= 0 {
		before = workspaceSectionIDs[target]
	}
	a.settings.placeCardTab(workspaceSectionIDs[section], before, behind)
	a.settingsChanged()
	redraw()
}

// arrangeCardTabs opens the setting with all of the card's tabs.
func (a *app) arrangeCardTabs() {
	page := a
	if a.onCard != nil {
		page = a.onCard.shell.activeApp()
	}
	page.trySetting(settingsPageTerminal, "Tabs of the folder panel")
}

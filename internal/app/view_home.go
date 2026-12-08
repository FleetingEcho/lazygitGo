package app

import (
	"cmp"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	pickerHeaderHeight   float32 = 60
	pickerFooterHeight   float32 = 32
	pickerContentWidth   float32 = 1200
	pickerSplitMinWidth  float32 = 780
	recentSearchHeight   float32 = 42
	recentHeaderHeight   float32 = 39
	recentFooterHeight   float32 = 36
	recentRowHeight      float32 = 74
	recentSplitRowHeight float32 = 86
	recentRowGap         float32 = 8
	recentListPadding    float32 = 10
	recentScrollbarGap   float32 = 8
)

func (a *app) welcomeView(topInset float32) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

func (a *app) moveRecentSelection(delta int) { a.moveRecentSelectionFrom(delta, false) }

// moveRecentSelectionFrom chooses another repository. With fromRow, Up from the
// first one leaves the list for the filter and the sort buttons above it; from a
// field the keys only walk the list.
func (a *app) moveRecentSelectionFrom(delta int, fromRow bool) {
	current := slices.Index(a.visibleRecent, a.selectedRecent)
	if fromRow && current <= 0 && delta < 0 && a.homeRowStop >= 0 && a.homeRowStop < len(a.buttons) {
		// Up from the first repository goes on to the filter and the sort buttons.
		a.buttonVertical(a.homeRowStop, -1)
		return
	}
	next := min(max(current+delta, 0), len(a.visibleRecent)-1)
	a.selectedRecent = a.visibleRecent[next]
	a.revealRecent = true
}

func (a *app) pickerHeaderView(anyHistory, hasHistory, wide, split bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

// recentToggleButton shows or hides the recent list, so a Home image can be
// seen whole. The choice is a saved setting, also offered in Appearance.
func (a *app) recentToggleButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

func (a *app) pickerLayoutButton(label string, icon *ui.SVG, stacked, enabled, selected bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

func (a *app) pickerFooterView() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

// terminalCardGrace is how long the terminal card stays after the pointer
// leaves its hint and the card, for the way across between them.
const terminalCardGrace = 300 * time.Millisecond

// terminalLaunchTooltip explains opening a path from the terminal. The commands
// sit in monospace badges so they read as something to type, apart from the
// sentences around them. On macOS, where the app installs the command itself,
// its title row carries a button that installs it in one click, so the card
// is a hover popover the pointer can enter rather than a tooltip.
func (a *app) terminalLaunchTooltip(anchor ui.Element) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

// terminalInstallButton installs the terminal command in one click. Once it
// is installed for this app, it shows so with a check, and a click installs
// it again, as after the link was changed by hand.
func (a *app) terminalInstallButton() {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

// bobbingDownloadIcon draws downloadIcon's arrow moving gently up and down
// over its still tray, once every 1.2 seconds. Where the system asks for less
// motion, the arrow keeps still.
func bobbingDownloadIcon(size float32, color s.Color) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
	return *new(ui.Element)
}

func pickerKeyHint(key string) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

func (a *app) pickerLauncher(split, empty bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

func (a *app) pickerPathView(split bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

func (a *app) pickerActionsView(split bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

func pickerAction(label, description string, icon *ui.SVG, split bool, run func()) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

func (a *app) recentSectionView(total int, split bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

func (a *app) recentRowView(i int, height float32, showTime bool, services uiServices) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

func (a *app) recentRowActions(repo recentRepository, services uiServices) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

// recentRowMenu is shared by the More button and the row’s context menu.
func (a *app) recentRowMenu(m *ui.Menu, repo recentRepository, services uiServices) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

// sortVisibleRecent orders the filtered list by the clicked column. The default,
// last opened with the newest first, is the history's own order and is left
// alone; the sort is stable, so ties keep that order.
func (a *app) sortVisibleRecent() {
	repos := a.recentRepositories
	// Pinned cards stay on top in every order; the sort only orders each group.
	defer slices.SortStableFunc(a.visibleRecent, func(left, right int) int {
		switch {
		case repos[left].Pinned == repos[right].Pinned:
			return 0
		case repos[left].Pinned:
			return -1
		}
		return 1
	})
	if !a.recentSortByName && !a.recentSortReversed {
		return
	}
	slices.SortStableFunc(a.visibleRecent, func(left, right int) int {
		var order int
		if a.recentSortByName {
			order = strings.Compare(strings.ToLower(repos[left].displayName()), strings.ToLower(repos[right].displayName()))
		} else {
			// Newest first.
			order = cmp.Compare(repos[right].LastOpened, repos[left].LastOpened)
		}
		if a.recentSortReversed {
			order = -order
		}
		return order
	})
}

// recentSortHeader is one column title that sorts by itself when clicked: a
// first click picks the column, the next ones flip its direction. The active
// column shows its direction with a sort icon; the other shows one on hover.
// Each column starts in the direction people expect: names from A to Z, and
// times with the newest first.
func (a *app) recentSortHeader(label string, byName bool, width float32) {
	// uiport: stub. Original: git show a64f6cf:internal/app/view_home.go
}

// openRecentInEditor opens the repository in a tab and lands on the Code page,
// where its files and the editor are, instead of on the page the settings pick.
func (a *app) openRecentInEditor(path string) {
	if !a.sectionVisible(sectionCode) {
		a.setSectionVisible(sectionCode, true)
		a.saveSettings()
	}
	a.startSectionOnce = sectionCode + 1
	a.openRecent(path)
}

// recentTimeWidth is the last-opened column's width, in the header and in every
// row, wide enough for its title and the sort icon beside it.
const recentTimeWidth = float32(112)

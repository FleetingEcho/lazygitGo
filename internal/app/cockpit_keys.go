package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// cockpitCardSection is the page a card leads to when the user presses Enter on
// it; a card with no page of its own stays out.
var cockpitCardSection = map[string]int{
	"contributors": sectionHistory, "heatmap": sectionHistory, "commit-history": sectionHistory,
	"recent": sectionHistory, "branch-health": sectionBranches, "working-tree": sectionChanges,
	"collaboration": sectionPullRequests,
}

// cockpitCardKeys makes an Overview card a stop of its own for the keyboard: the
// arrows move between the cards by where they sit on the page, Left from the
// leftmost card returns to the sidebar, and Enter opens the page the card is
// about. The card draws the same focus ring the other panes do.
func (a *app) cockpitCardKeys(c *ui.Context, id string, card ui.Element) ui.Element {
	pane := "overview-" + id
	e := a.keyboardPanelTabs(pane, a.keyboardPane(c, pane, card.Focusable()))
	for _, move := range []struct {
		key  ui.Key
		name string
		dx   float32
		dy   float32
	}{{ui.KeyRight, "Right", 1, 0}, {ui.KeyLeft, "Left", -1, 0}, {ui.KeyDown, "Down", 0, 1}, {ui.KeyUp, "Up", 0, -1}} {
		move := move
		a.onElementShortcut(e, 0, move.key, shortcut("overview/card-"+strings.ToLower(move.name), move.name, tr("Move between Overview cards")), func() {
			if next := a.keyboardNeighbour(pane, move.dx, move.dy, false, a.keyboardRects); next != "" && strings.HasPrefix(next, "overview-") {
				a.keyboardGo("", next)
			} else if move.dx < 0 && !a.navPaneCollapsed {
				a.keyboardGo("", "sidebar")
			}
		})
	}
	if section, ok := cockpitCardSection[id]; ok && !a.settings.DisableShortcuts {
		a.onElementSubmit(e, shortcut("overview/open-"+id, "Enter", tr("Open the page this card is about")), func() {
			a.setWorkspaceTab(section)
			a.keyboardGo("", a.primaryKeyboardPane())
		})
	}
	return e
}

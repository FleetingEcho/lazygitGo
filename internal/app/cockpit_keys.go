package app

import (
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
func (a *app) cockpitCardKeys(id string, card ui.Element) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/cockpit_keys.go
	return *new(ui.Element)
}

package app

import (
	"github.com/egoist/mygo/ui"
	// terminalLayoutNode is either a shell leaf or a local split. Splitting turns
	// only the active leaf into a node, retaining every other leaf and boundary.
)

type terminalLayoutNode struct {
	sessionID uint64
	below     bool
	percent   float32
	first     *terminalLayoutNode
	second    *terminalLayoutNode
}

// split replaces sessionID's leaf with two shells in the requested direction.
func (n *terminalLayoutNode) split(sessionID, newID uint64, below bool) bool {
	if n == nil {
		return false
	}
	if n.sessionID != 0 {
		if n.sessionID != sessionID {
			return false
		}
		n.first = &terminalLayoutNode{sessionID: sessionID}
		n.second = &terminalLayoutNode{sessionID: newID}
		n.sessionID = 0
		n.below = below
		n.percent = 50
		return true
	}
	return n.first.split(sessionID, newID, below) || n.second.split(sessionID, newID, below)
}

// removeTerminalLayout collapses a split when one of its shells closes.
func removeTerminalLayout(n *terminalLayoutNode, sessionID uint64) *terminalLayoutNode {
	if n == nil {
		return nil
	}
	if n.sessionID != 0 {
		if n.sessionID == sessionID {
			return nil
		}
		return n
	}
	n.first = removeTerminalLayout(n.first, sessionID)
	n.second = removeTerminalLayout(n.second, sessionID)
	if n.first == nil {
		return n.second
	}
	if n.second == nil {
		return n.first
	}
	return n
}

// orderTerminalLayoutLeaves applies a drag's insertion to the active tab's
// leaves without disturbing another tab or any existing split ratio.
func (a *app) orderTerminalLayoutLeaves() {
	group := a.activeTerminalGroup()
	var leaves []*terminalLayoutNode
	var collect func(*terminalLayoutNode)
	collect = func(n *terminalLayoutNode) {
		if n == nil {
			return
		}
		if n.sessionID != 0 {
			leaves = append(leaves, n)
			return
		}
		collect(n.first)
		collect(n.second)
	}
	collect(a.term.layout)
	ids := make([]uint64, 0, len(leaves))
	for _, session := range a.term.sessions {
		if session.groupID == group {
			ids = append(ids, session.id)
		}
	}
	if len(leaves) != len(ids) {
		return
	}
	for i, leaf := range leaves {
		leaf.sessionID = ids[i]
	}
	a.storeTerminalLayout()
}

// terminalSessionsView renders the persistent local split tree. Each new
// horizontal or vertical split subdivides the active card and nothing else.
func (a *app) terminalSessionsView() {
	// uiport: stub. Original: git show a64f6cf:internal/app/terminal_layout.go
}

func (a *app) terminalLayoutNodeView(layout *terminalLayoutNode, node int) {
	// uiport: stub. Original: git show a64f6cf:internal/app/terminal_layout.go
}

// terminalSplitWithGrip keeps MyGo's accessible splitter and percentages, but
// gives the seam the terminal's quiet presentation: its line stops short of
// the island corners and appears with an ellipsis only over the central grip.
// The transparent grip retains its pointer area while nothing is painted.
func terminalSplitWithGrip(value *float32, vertical bool, reset float32,
	node int, first, second func()) ui.Element {
	// uiport: stub. Original: git show a64f6cf:internal/app/terminal_layout.go
	return *new(ui.Element)
}

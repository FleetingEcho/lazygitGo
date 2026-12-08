package app

import (
	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/legacy/ui/editor"
)

// A side-by-side diff needs room for two code columns. Below this width each
// column wraps to a few characters, so the diff reads as one word per line.
// The hysteresis keeps the layout from flipping when a pane sits at the edge.
const (
	diffSplitMinWidth   = float32(520)
	diffSplitRegainWith = float32(580)
)

// fitDiffLayoutToWidth shows a diff unified while its pane is too narrow for
// two columns, and goes back to the user's layout once the pane is wide again.
// Width is read from the previous frame, as the commit details do.
func (a *app) fitDiffLayoutToWidth(state *editor.DiffState) {
	if state == nil {
		return
	}
	want := a.diffLayout()
	if want == editor.DiffSplit && a.narrowDiffs[state] {
		want = editor.DiffUnified
	}
	if state.Layout != want {
		state.Layout = want
	}
}

// noteDiffWidth records whether the pane a diff was just drawn in is narrow.
func (a *app) noteDiffWidth(state *editor.DiffState, view ui.Element) {
	if state == nil {
		return
	}
	width := view.Bounds().W
	if width <= 0 {
		return
	}
	if a.narrowDiffs == nil {
		a.narrowDiffs = map[*editor.DiffState]bool{}
	}
	switch {
	case width < diffSplitMinWidth:
		a.narrowDiffs[state] = true
	case width > diffSplitRegainWith:
		delete(a.narrowDiffs, state)
	}
}

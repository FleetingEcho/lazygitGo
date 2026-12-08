package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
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

// noteDiffWidth records whether the pane a diff is shown in is narrow, as it
// is laid out and resized.
func (a *app) noteDiffWidth(state *editor.DiffState, view ui.Element) {
	if state == nil {
		return
	}
	size := view.Size()
	ui.Watch(func() int {
		switch width := size.Get().Width; {
		case width <= 0:
			return 0
		case width < diffSplitMinWidth:
			return -1
		case width > diffSplitRegainWith:
			return 1
		}
		return 0
	}, func(width, _ int) {
		switch {
		case width < 0 && !a.narrowDiffs[state]:
			if a.narrowDiffs == nil {
				a.narrowDiffs = map[*editor.DiffState]bool{}
			}
			a.narrowDiffs[state] = true
		case width > 0 && a.narrowDiffs[state]:
			delete(a.narrowDiffs, state)
		default:
			return
		}
		redraw()
	})
}

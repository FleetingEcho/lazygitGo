package app

import "github.com/egoist/mygo/ui"

// tabScroller is the sideways scroll of a strip of tabs, which keeps its place
// in state while the strip is made again. A mouse wheel, which turns only up and
// down, scrolls it too.
func tabScroller(state **ui.ScrollState) ui.Element {
	scroll := lazyScroll(state)
	// A thin bar, which does not cover the tabs it lies over.
	view := ui.ScrollView().TrackScroll(scroll).ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 5, ThumbWidth: 3, Flush: true})
	view.OnScroll(func(event ui.ScrollEvent) bool {
		if event.DX != 0 {
			return false
		}
		from := scroll.X()
		to := min(max(from+event.DY, 0), scroll.MaxX())
		if to == from {
			return false
		}
		scroll.ScrollTo(to, 0)
		return true
	})
	return view
}

// revealChosenTab keeps the chosen tab of a strip in sight.
func revealChosenTab(selected *ui.Signal[int], tabs []ui.Element) {
	reveal := func(index int) {
		if index >= 0 && index < len(tabs) {
			tabs[index].ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
		}
	}
	ui.Watch(selected.Get, func(index, _ int) { reveal(index) })
	reveal(ui.Untrack(selected.Get))
}

package app

import "github.com/egoist/mygo/style"

// listState is the app's side of one virtualized list: the chosen row and the
// row identities the logic works with, and the way to reach the list element
// once a view has made it. It stands in for the ListState of before 1.0.
type listState struct {
	// Selected is the app's chosen row, -1 for none.
	Selected *int
	// Key returns the identity of the item a row shows: comparable and unique.
	Key func(row int) any
	// KeepOffset keeps the list where it is scrolled as its rows move.
	KeepOffset bool
	// RowHighlighted overrides which rows show as chosen.
	RowHighlighted func(row int) bool
	// Label is a row's text, for type-ahead and assistive technology.
	Label func(row int) string

	// EndReached loads more rows as the user nears the end, NearEnd rows
	// before the last.
	EndReached func(last int)
	NearEnd    int

	// Filled in by the view that makes the list.
	visible func() (first, last int)
	scroll  func(row int, align style.Alignment)
	focus   func()

	// A scroll asked for before the list was made.
	pending      bool
	pendingRow   int
	pendingAlign style.Alignment
}

// Choose chooses a row, as a click on it does. The list follows after changed.
func (l *listState) Choose(row int) {
	if l.Selected != nil {
		*l.Selected = row
	}
}

// ScrollTo scrolls the row to where align says.
func (l *listState) ScrollTo(row int, align style.Alignment) {
	if l.scroll == nil {
		l.pending, l.pendingRow, l.pendingAlign = true, row, align
		return
	}
	l.scroll(row, align)
}

// ScrollIntoView scrolls as little as shows the row.
func (l *listState) ScrollIntoView(row int) { l.ScrollTo(row, 0) }

// Visible are the rows the list showed last, 0, 0 before it is made.
func (l *listState) Visible() (first, last int) {
	if l.visible == nil {
		return 0, 0
	}
	return l.visible()
}

// Focus gives the list the keyboard.
func (l *listState) Focus() {
	if l.focus != nil {
		l.focus()
	}
}

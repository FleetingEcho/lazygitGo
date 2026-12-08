package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// filteredSourceRows returns snapshot indices for visible rows. Lists bind
// their selection to a separate visible-row index; repository actions always
// use the source index, even after a search hides earlier rows.
// filteredCache memoizes one filteredSourceRows call per filter state; idle
// frames hit it instead of rejoining and re-lowering every row.
type filteredCache struct {
	set      bool
	snapshot uint64
	query    string
	length   int
	rows     []int
}

// filteredCached computes the visible rows for one filter, reusing the last
// result while the query, the snapshot seat and the entry count are unchanged.
func filteredCached(cache *filteredCache, snapshot uint64, length int, query string, text func(int) string) []int {
	q := strings.ToLower(strings.TrimSpace(query))
	if cache.set && cache.snapshot == snapshot && cache.query == q && cache.length == length {
		return cache.rows
	}
	rows := filteredSourceRows(length, query, text)
	*cache = filteredCache{set: true, snapshot: snapshot, query: q, length: length, rows: rows}
	return rows
}

func filteredSourceRows(length int, query string, text func(int) string) []int {
	query = strings.ToLower(strings.TrimSpace(query))
	rows := make([]int, 0, length)
	for source := range length {
		if query == "" || strings.Contains(strings.ToLower(text(source)), query) {
			rows = append(rows, source)
		}
	}
	return rows
}

func sourceRow[T any](rows []int, items []T, row int) (T, bool) {
	var zero T
	if row < 0 || row >= len(rows) {
		return zero, false
	}
	source := rows[row]
	if source < 0 || source >= len(items) {
		return zero, false
	}
	return items[source], true
}

// selectFilteredRow moves both indices together. An empty result has no
// source or row selection, so detail panes and actions cannot act on a hidden
// item from before the search.
func selectFilteredRow(rows []int, row int, selectedRow, selectedSource *int) {
	*selectedRow, *selectedSource = -1, -1
	if row >= 0 && row < len(rows) {
		*selectedRow, *selectedSource = row, rows[row]
	}
}

// syncFilteredRow follows snapshot selection restoration by source identity.
// If that item is hidden, the first visible match becomes active instead.
func syncFilteredRow(rows []int, selectedRow, selectedSource *int) {
	for row, source := range rows {
		if source == *selectedSource {
			*selectedRow = row
			return
		}
	}
	selectFilteredRow(rows, 0, selectedRow, selectedSource)
}

// normalizeFilteredRow repairs MyGo's temporary -1 selection after a list's
// keys changed. Non-empty results always have a visible keyboard selection.
func normalizeFilteredRow(rows []int, selectedRow, selectedSource *int) {
	if len(rows) > 0 && (*selectedRow < 0 || *selectedRow >= len(rows)) {
		selectFilteredRow(rows, 0, selectedRow, selectedSource)
	}
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// listSearchField is the common quick-search row: a slash-focusable native
// search field and a visible/total count. SearchField keeps its magnifier and
// clear action inside the input; onChange starts the list at its first match
// and closes any inline action whose subject may have moved.
func listSearchField(handle *ui.Handle, query *string,
	label, placeholder string, matches, total int, onChange func(),
) {
	listSearchFieldTip(handle, query, label, placeholder, "", matches, total, onChange)
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// listSearchFieldTip is listSearchField with a tooltip on the count, for a list
// whose number is how far it has loaded and not how many entries there are: the
// tooltip says how to reach the rest.
func listSearchFieldTip(handle *ui.Handle, query *string,
	label, placeholder, countTip string, matches, total int, onChange func(),
) {
	badge := func(text string) {
		element := ui.Badge(text)
		if countTip != "" {
			element.Tooltip(countTip)
		}
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		input := recordedField(ui.SearchField(query)).Bind(handle).
			Label(tr(label)).Placeholder(tr(placeholder)).Style(s.Grow(1))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if input.Changed() {
			onChange()
		}
		if strings.TrimSpace(*query) == "" {
			badge(fmt.Sprintf("%d", total))
			return
		}
		badge(fmt.Sprintf("%d / %d", matches, total))
	})
}

func listSearchEmpty(message string) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
		ui.Icon(searchIcon).Style(s.FontSize(22), s.TextColor(s.Palette.TextMuted))
		ui.Text(tr(message)).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
	})
}

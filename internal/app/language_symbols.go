package app

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	languageSymbolFilterAll = iota
	languageSymbolFilterTypes
	languageSymbolFilterFunctions
	languageSymbolFilterVariables
	languageSymbolFilterConstants
)

const (
	languageSymbolSortKind = iota
	languageSymbolSortName
	languageSymbolSortPosition

	languageSymbolRowHeight float32 = 38
	languageSymbolMaxRows           = 10
)

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// languageSymbolsViewState is view state only. The document owns the parsed
// LSP symbols; opening the modal resets every search and presentation choice.
type languageSymbolsViewState struct {
	query       string
	filter      int
	sort        int
	collapsed   map[int]bool
	selected    int
	reveal      bool
	searchFocus ui.Handle
	list        ui.ListState
}

type languageSymbolRow struct {
	source      int
	depth       int
	matches     bool
	hasChildren bool
}

type languageSymbolNode struct {
	source   int
	children []int
}

// languageSymbolTree recovers the parent/child relation from the depth-first
// LSP flattening. Clamping malformed depths also prevents an orphan from
// creating arbitrary indentation or losing its siblings when a parent folds.
func languageSymbolTree(symbols []languageServerDocumentSymbol) ([]languageSymbolNode, []int) {
	nodes := make([]languageSymbolNode, len(symbols))
	roots := make([]int, 0, len(symbols))
	stack := make([]int, 0, len(symbols))
	for index, symbol := range symbols {
		nodes[index].source = index
		depth := max(symbol.Depth, 0)
		if len(stack) == 0 {
			depth = 0
		} else {
			depth = min(depth, len(stack))
		}
		stack = stack[:depth]
		if depth == 0 {
			roots = append(roots, index)
		} else {
			parent := stack[depth-1]
			nodes[parent].children = append(nodes[parent].children, index)
		}
		stack = append(stack, index)
	}
	return nodes, roots
}

func languageSymbolFilterMatches(symbol languageServerDocumentSymbol, filter int) bool {
	switch filter {
	case languageSymbolFilterTypes:
		switch symbol.Kind {
		case 2, 3, 4, 5, 10, 11, 23, 26:
			return true
		}
	case languageSymbolFilterFunctions:
		switch symbol.Kind {
		case 6, 9, 12:
			return true
		}
	case languageSymbolFilterVariables:
		switch symbol.Kind {
		case 7, 8, 13:
			return true
		}
	case languageSymbolFilterConstants:
		switch symbol.Kind {
		case 14, 15, 16, 17, 22:
			return true
		}
	case languageSymbolFilterAll:
		return true
	}
	return false
}

func languageSymbolMatches(symbol languageServerDocumentSymbol, query string, filter int) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	return languageSymbolFilterMatches(symbol, filter) &&
		(query == "" || strings.Contains(strings.ToLower(symbol.Name+" "+symbol.Detail), query))
}

func languageSymbolGroupRank(symbol languageServerDocumentSymbol) int {
	switch {
	case languageSymbolFilterMatches(symbol, languageSymbolFilterFunctions):
		return 0
	case languageSymbolFilterMatches(symbol, languageSymbolFilterTypes):
		return 1
	case languageSymbolFilterMatches(symbol, languageSymbolFilterVariables):
		return 2
	case languageSymbolFilterMatches(symbol, languageSymbolFilterConstants):
		return 3
	default:
		return 4
	}
}

func sortLanguageSymbolIndices(indices []int, symbols []languageServerDocumentSymbol, order int) {
	if order == languageSymbolSortPosition {
		return
	}
	sort.SliceStable(indices, func(i, j int) bool {
		left, right := symbols[indices[i]], symbols[indices[j]]
		if order == languageSymbolSortKind {
			leftKind, rightKind := languageSymbolGroupRank(left), languageSymbolGroupRank(right)
			if leftKind != rightKind {
				return leftKind < rightKind
			}
			return false
		}
		return strings.ToLower(left.Name) < strings.ToLower(right.Name)
	})
}

// languageSymbolVisibleRows includes the ancestors of search/filter matches,
// not only the matching leaves. Searching still expands the outline so a match
// inside a folded declaration cannot disappear without explanation.
func languageSymbolVisibleRows(symbols []languageServerDocumentSymbol, query string, filter, order int, collapsed map[int]bool) []languageSymbolRow {
	if len(symbols) == 0 {
		return nil
	}
	nodes, roots := languageSymbolTree(symbols)
	matches := make([]bool, len(symbols))
	memo := make(map[int]bool, len(symbols))
	var subtreeMatches func(int) bool
	subtreeMatches = func(index int) bool {
		if cached, ok := memo[index]; ok {
			return cached
		}
		matched := languageSymbolMatches(symbols[index], query, filter)
		matches[index] = matched
		for _, child := range nodes[index].children {
			matched = subtreeMatches(child) || matched
		}
		memo[index] = matched
		return matched
	}
	for _, root := range roots {
		subtreeMatches(root)
	}
	rows := make([]languageSymbolRow, 0, len(symbols))
	filtered := strings.TrimSpace(query) != "" || filter != languageSymbolFilterAll
	var appendRows func([]int, int)
	appendRows = func(indices []int, depth int) {
		sortLanguageSymbolIndices(indices, symbols, order)
		for _, index := range indices {
			if !subtreeMatches(index) {
				continue
			}
			rows = append(rows, languageSymbolRow{source: index, depth: depth, matches: matches[index], hasChildren: len(nodes[index].children) > 0})
			if len(nodes[index].children) > 0 && (filtered || !collapsed[index]) {
				appendRows(nodes[index].children, depth+1)
			}
		}
	}
	appendRows(roots, 0)
	return rows
}

func languageSymbolFilterCounts(symbols []languageServerDocumentSymbol) [5]int {
	var counts [5]int
	for _, symbol := range symbols {
		for filter := languageSymbolFilterTypes; filter <= languageSymbolFilterConstants; filter++ {
			if languageSymbolFilterMatches(symbol, filter) {
				counts[filter]++
			}
		}
	}
	return counts
}

func languageSymbolActiveSource(document *codeDocument) int {
	offset, ok := codeLanguageOffset(document)
	if !ok {
		return -1
	}
	position := languageServerPositionAt(document.state.Buffer.String(), offset)
	selected, depth := -1, -1
	for index, symbol := range document.symbols {
		if symbol.Depth >= depth && languageServerPositionWithin(position, symbol.Range) {
			selected, depth = index, symbol.Depth
		}
	}
	return selected
}

func languageSymbolKindName(symbol languageServerDocumentSymbol) string {
	switch symbol.Kind {
	case 2:
		return "module"
	case 3:
		return "namespace"
	case 4:
		return "package"
	case 5:
		return "class"
	case 6, 9, 12:
		return "func"
	case 7:
		return "property"
	case 8:
		return "field"
	case 10:
		return "enum"
	case 11:
		return "interface"
	case 14:
		return "const"
	case 15:
		return "string"
	case 16:
		return "number"
	case 17:
		return "bool"
	case 18:
		return "array"
	case 20:
		return "key"
	case 22:
		return "const"
	case 23:
		return "struct"
	case 26:
		return "type"
	default:
		return "var"
	}
}

func languageSymbolBadge(symbol languageServerDocumentSymbol) string {
	detail := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(symbol.Detail), ":"))
	if len(detail) <= 22 && !strings.ContainsAny(detail, "(){};,=\n\r\t") &&
		!strings.ContainsFunc(detail, unicode.IsSpace) && detail != "" {
		return detail
	}
	return languageSymbolKindName(symbol)
}

func languageSymbolGlyph(symbol languageServerDocumentSymbol) string {
	switch symbol.Kind {
	case 5:
		return "C"
	case 6, 9, 12:
		return "ƒ"
	case 7, 8:
		return "F"
	case 10, 22:
		return "E"
	case 11:
		return "I"
	case 14, 15, 16, 17:
		return "C"
	case 23:
		return "S"
	case 26:
		return "T"
	default:
		return "V"
	}
}

func languageSymbolColor(symbol languageServerDocumentSymbol) style.Color {
	switch {
	case languageSymbolFilterMatches(symbol, languageSymbolFilterFunctions):
		return style.Hex("#b18ae8")
	case languageSymbolFilterMatches(symbol, languageSymbolFilterTypes):
		return style.Hex("#bb91e8")
	case languageSymbolFilterMatches(symbol, languageSymbolFilterConstants):
		return style.Hex("#32b995")
	default:
		return style.Hex("#8baee8")
	}
}

func (a *app) languageSymbolDialogView() {
	c := ui.Current()
	document := a.code.languageDocument
	state := &a.code.languageSymbols
	theme := c.Theme()
	ui.Overlay(func() {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		c.Key("code-language-symbols-dialog")
		back := ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center), style.Background(style.RGBA(0, 0, 0, 0.28))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(style.Width(576), style.MaxWidth(style.Percent(92)), style.MaxHeight(style.Percent(88)), style.Padding(18), style.Gap(12), style.Background(style.Palette.
				Background), style.Overflow(style.Clip), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border), style.Radius(theme.Radius+5)).
				Role(ui.RoleDialog).Label(tr("Outline"))
			panel.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Box().Style(style.Width(32), style.Height(32), style.Radius(7), style.Align(style.Center), style.Justify(style.Center), style.Background(style.Palette.Surface)).Children(func() {
						ui.Icon(fileBracesIcon).Style(style.FontSize(17), style.TextColor(style.Palette.TextMuted))
					})
					ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
						ui.Text(tr("Outline")).Style(style.FontSize(18), style.FontWeight(style.Bold))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if document != nil {
							ui.Textf(tr("Symbols in %s"), document.path).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.SingleLine(true), style.Ellipsis("…")).Tooltip(document.path)
						}
					})
					iconButton("Close outline", "Escape", closeIcon, false, a.closeCodeLanguageDialog)
				})

				var search ui.Element
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(7), style.Padding(4, 8), style.Background(style.Palette.
					Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
					Border), style.Radius(theme.Radius)).Children(func() {
					ui.Icon(searchIcon).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep state.query in a *ui.Signal and pass it
					// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
					search = recordedField(ui.TextInputBase(&state.query)).Style(style.Grow(1), style.MinWidth(0)).Bind(&state.searchFocus).
						AutoFocus().Label(tr("Search document symbols")).Placeholder(tr("Search document symbols"))
					if state.query != "" {
						flatIconButton("Clear symbol search", "Clear symbol search", closeIcon, 11, 3, false, func() {
							state.query = ""
							state.searchFocus.Focus()
						})
					}
				})
				search.OnTextKey(func(key ui.TextKey) bool {
					if document == nil || (key.Key != ui.KeyDown && (key.Key != ui.KeyEnter || key.Mods != 0)) {
						return false
					}
					rows := languageSymbolVisibleRows(document.symbols, state.query, state.filter, state.sort, state.collapsed)
					if len(rows) == 0 {
						return false
					}
					selected := state.selected
					if selected < 0 || selected >= len(rows) || key.Key == ui.KeyDown {
						selected = 0
					}
					if key.Key == ui.KeyEnter {
						a.openLanguageSymbol(document, document.symbols[rows[selected].source])
						key.SetText("")
						return true
					}
					state.selected = selected
					state.list.Choose(selected)
					state.list.Focus()
					return true
				})
				a.languageSymbolsFilterButtons()
				a.languageSymbolsToolbar()

				var symbols []languageServerDocumentSymbol
				if document != nil {
					symbols = document.symbols
				}
				rows := languageSymbolVisibleRows(symbols, state.query, state.filter, state.sort, state.collapsed)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(rows) == 0 {
					ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(24)).Children(func() {
						if a.code.languageError != "" {
							ui.Icon(conflictIcon).Style(style.FontSize(20), style.TextColor(style.Palette.Danger))
							ui.Text(a.code.languageError).Style(style.TextColor(style.Palette.Danger), style.TextAlign(style.Center))
						} else if document != nil && document.symbolsLoading {
							ui.Spinner().Label(tr("Loading document symbols"))
							ui.Text(tr("Loading document symbols…")).Style(style.TextColor(style.Palette.TextMuted))
						} else {
							title, detail := tr("No document symbols found"), tr("This document has no navigable symbols")
							if strings.TrimSpace(state.query) != "" || state.filter != languageSymbolFilterAll {
								title, detail = tr("No matching symbols"), tr("Try another search or symbol type")
							}
							ui.Icon(searchIcon).Style(style.FontSize(20), style.TextColor(style.Palette.TextMuted))
							ui.Text(title).Style(style.FontWeight(style.Bold))
							ui.Text(detail).Style(style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
						}
					})
				} else {
					active := languageSymbolActiveSource(document)
					if state.reveal {
						state.selected = -1
						for index, row := range rows {
							if row.source == active {
								state.selected = index
								break
							}
						}
						if state.selected < 0 {
							state.selected = 0
						}
						state.list.ScrollIntoView(state.selected)
						state.reveal = false
					}
					state.list.Selected = &state.selected
					state.list.Key = func(index int) any { return rows[index].source }
					state.list.Label = func(index int) string {
						return languageSymbolAccessibleLabel(document, symbols[rows[index].source])
					}
					state.list.RowHighlighted = func(index int) bool { return rows[index].source == active }
					height := float32(min(len(rows), languageSymbolMaxRows)) * languageSymbolRowHeight
					if available := back.Bounds().H; available > 0 {
						height = min(height, max(languageSymbolRowHeight*2, available-310))
					}
					// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
					// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					list := ui.List(&state.list, len(rows)).Style(style.Width(style.Fill), style.Height(height)).Label(tr("Document symbols"))
					// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
					list.Rows(func(row ui.ListRow) {
						a.languageSymbolRow(row, document, symbols, rows[row.Index])
					})
					// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
					if list.Submitted() && state.selected >= 0 && state.selected < len(rows) {
						a.openLanguageSymbol(document, symbols[rows[state.selected].source])
					}
				}

				ui.Box().Style(style.Height(1), style.Background(style.Palette.Border))
				ui.Row().Style(style.Align(style.Center), style.Gap(5)).Children(func() {
					ui.Icon(fileBracesIcon).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					ui.Textf(tr("%d symbols"), len(symbols)).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1), style.Grow(1))
					ui.Text(tr("Enter to open")).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(theme.FontSize-1))
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeCodeLanguageDialog()
			}
		})
	})
}

func (a *app) languageSymbolsFilterButtons() {
	c := ui.Current()
	state := &a.code.languageSymbols
	theme := c.Theme()
	counts := [5]int{}
	if document := a.code.languageDocument; document != nil {
		counts = languageSymbolFilterCounts(document.symbols)
	}
	ui.Row().Style(style.Align(style.Center), style.Gap(5)).Children(func() {
		for filter, label := range []string{"", "Types", "Functions", "Variables", "Constants"} {
			if filter == languageSymbolFilterAll {
				continue
			}
			filter, label := filter, label
			active := state.filter == filter
			button := navButtonBase().Style(style.Height(30), style.Gap(5), style.Padding(3, 9), style.Radius(5), style.Background(style.Palette.
				Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border)).
				Label(trf("%s symbols (%d)", tr(label), counts[filter])).Checked(active)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if active {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				button.Border(1, style.Palette.Accent).Background(style.Palette.Accent.Alpha(0.09))
			} else if button.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				button.Background(style.Palette.SurfaceHover)
			}
			button.Children(func() {
				color := style.Palette.Text
				if active {
					color = style.Palette.Accent
				}
				ui.Text(tr(label)).Style(style.FontSize(theme.FontSize-1), style.TextColor(color))
				// TODO(mygo 1.0): .Background(style.Palette.TextMuted.Alpha(0.10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d", counts[filter]).Style(style.FontSize(theme.FontSize-2), style.TextColor(style.Palette.
					TextMuted), style.Padding(1, 4), style.Radius(3), style.Background(style.Palette.
					TextMuted.Alpha(0.10)))
			})
			// TODO(mygo 1.0): this handler changes state.filter, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			button.OnClick(func() {
				if active {
					state.filter = languageSymbolFilterAll
				} else {
					state.filter = filter
				}
				state.onFilterChanged()
			})
		}
	})
}

func (a *app) languageSymbolsToolbar() {
	state := &a.code.languageSymbols
	ui.Row().Style(style.Align(style.Center), style.Gap(7)).Children(func() {
		orders := []string{tr("By kind"), tr("By name"), tr("By position")}
		order := min(max(state.sort, 0), len(orders)-1)
		chosen := orders[order]
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
		recordedInput(ui.Select(&chosen, orders)).Label(tr("Sort document symbols")).Tooltip(tr("Sort document symbols"))
		if chosen != orders[order] {
			for index, name := range orders {
				if name == chosen {
					state.sort = index
				}
			}
		}
		ui.Spacer()
		flatIconButton("Expand all symbols", "Expand all symbols", expandIcon, 13, 4, false, func() {
			state.collapsed = nil
		})
		flatIconButton("Collapse all symbols", "Collapse all symbols", shrinkIcon, 13, 4, false, func() {
			var symbols []languageServerDocumentSymbol
			if document := a.code.languageDocument; document != nil {
				symbols = document.symbols
			}
			state.collapseAll(symbols)
		})
	})
}

func languageSymbolAccessibleLabel(document *codeDocument, symbol languageServerDocumentSymbol) string {
	path := ""
	if document != nil {
		path = document.path
	}
	return trf("Go to %s, %s:%d", symbol.Name, path, symbol.SelectionRange.Start.Line+1)
}

func (a *app) languageSymbolRow(row ui.ListRow, document *codeDocument, symbols []languageServerDocumentSymbol, visible languageSymbolRow) {
	theme := row.Context.Theme()
	c := row.Context
	symbol := symbols[visible.source]
	hasChildren := visible.hasChildren
	color := theme.TextMuted
	if row.Selected() {
		color = theme.AccentText
	}
	// TODO(mygo 1.0): .Padding(float32(5 + visible.depth*15)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row(c).Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(1), style.Padding(0, 5, 0, float32(5+visible.depth*15))).Children(func() {
		if hasChildren {
			icon, action := chevronDownIcon, "Collapse %s"
			if a.code.languageSymbols.collapsed[visible.source] && strings.TrimSpace(a.code.languageSymbols.query) == "" && a.code.languageSymbols.filter == languageSymbolFilterAll {
				icon, action = chevronRightIcon, "Expand %s"
			}
			button := navButtonBase(c).Style(style.Width(18), style.Height(languageSymbolRowHeight-2)).
				Label(trf(action, symbol.Name)).Tooltip(trf(action, symbol.Name))
			button.Children(func() {
				// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(c, icon).Style(style.FontSize(12), style.TextColor(color))
			})
			// TODO(mygo 1.0): this handler changes a.code.languageSymbols.collapsed, a.code.languageSymbols.collapsed[visible.source], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			button.OnClick(func() {
				if a.code.languageSymbols.collapsed == nil {
					a.code.languageSymbols.collapsed = make(map[int]bool)
				}
				a.code.languageSymbols.collapsed[visible.source] = !a.code.languageSymbols.collapsed[visible.source]
			})
		} else {
			ui.Box(c).Style(style.Width(18), style.Height(languageSymbolRowHeight-2))
		}
		button := navButtonBase(c).Style(style.Grow(1), style.MinWidth(0), style.Height(languageSymbolRowHeight-2), style.Gap(7), style.Padding(0, 5)).
			Label(languageSymbolAccessibleLabel(document, symbol)).Tooltip(fmt.Sprintf("%s:%d", document.path, symbol.SelectionRange.Start.Line+1))
		button.Children(func() {
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(languageSymbolColor(symbol)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(c, languageSymbolGlyph(symbol)).Style(style.Width(16), style.TextAlign(style.Center), style.FontSize(theme.FontSize-1), style.FontWeight(style.Bold), style.TextColor(languageSymbolColor(symbol)))
			nameColor := theme.Text
			if (strings.TrimSpace(a.code.languageSymbols.query) != "" || a.code.languageSymbols.filter != languageSymbolFilterAll) && !visible.matches {
				nameColor = theme.TextMuted
			}
			if row.Selected() {
				nameColor = theme.AccentText
			}
			// TODO(mygo 1.0): .TextColor(nameColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(c, symbol.Name).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"), style.TextColor(nameColor)).
				Tooltip(symbol.Name)
			badgeColor := languageSymbolColor(symbol)
			if row.Selected() {
				badgeColor = theme.AccentText
			}
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(badgeColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(badgeColor.Alpha(0.11)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(c, languageSymbolBadge(symbol)).Style(style.MaxWidth(82), style.Padding(1, 4), style.Radius(3), style.FontSize(theme.FontSize-2), style.SingleLine(true), style.Ellipsis("…"), style.TextColor(badgeColor), style.Background(badgeColor.Alpha(0.11)))
			// TODO(mygo 1.0): .FontSize(theme.FontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(c, "%d", symbol.SelectionRange.Start.Line+1).Style(style.Width(32), style.TextAlign(style.End), style.FontSize(theme.FontSize-1), style.TextColor(color))
		})
		button.OnClick(func() {
			a.openLanguageSymbol(document, symbol)
		})
	})
}

func (s *languageSymbolsViewState) onFilterChanged() {
	s.selected = -1
	s.reveal = true
}

func (s *languageSymbolsViewState) collapseAll(symbols []languageServerDocumentSymbol) {
	nodes, roots := languageSymbolTree(symbols)
	s.collapsed = make(map[int]bool)
	var collapse func([]int)
	collapse = func(indices []int) {
		for _, index := range indices {
			if len(nodes[index].children) > 0 {
				s.collapsed[index] = true
				collapse(nodes[index].children)
			}
		}
	}
	collapse(roots)
	s.selected = -1
}

func (a *app) openLanguageSymbol(document *codeDocument, symbol languageServerDocumentSymbol) {
	if document == nil {
		return
	}
	position := symbol.SelectionRange.Start
	a.closeCodeLanguageDialog()
	a.openCodeLanguageServerLocation(document.path, position)
}

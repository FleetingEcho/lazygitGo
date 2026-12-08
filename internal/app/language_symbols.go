package app

import (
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

// languageSymbolsViewState is view state only. The document owns the parsed
// LSP symbols; opening the modal resets every search and presentation choice.
type languageSymbolsViewState struct {
	query       string
	filter      int
	sort        int
	collapsed   map[int]bool
	selected    int
	reveal      bool
	searchFocus ui.Element
	list        listState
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
	// uiport: stub. Original: git show a64f6cf:internal/app/language_symbols.go
}

func (a *app) languageSymbolsFilterButtons() {
	// uiport: stub. Original: git show a64f6cf:internal/app/language_symbols.go
}

func (a *app) languageSymbolsToolbar() {
	// uiport: stub. Original: git show a64f6cf:internal/app/language_symbols.go
}

func languageSymbolAccessibleLabel(document *codeDocument, symbol languageServerDocumentSymbol) string {
	path := ""
	if document != nil {
		path = document.path
	}
	return trf("Go to %s, %s:%d", symbol.Name, path, symbol.SelectionRange.Start.Line+1)
}

func (a *app) languageSymbolRow(row ui.ListRow, document *codeDocument, symbols []languageServerDocumentSymbol, visible languageSymbolRow) {
	// uiport: stub. Original: git show a64f6cf:internal/app/language_symbols.go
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

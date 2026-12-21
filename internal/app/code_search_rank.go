package app

import (
	"cmp"
	"maps"
	"math/bits"
	"path"
	"slices"
	"strings"
)

type searchOrder uint8

const (
	byRelevance searchOrder = iota
	byFilename
	byPath
	byMatches
	byModified
)

// Inputs captured on the UI thread. The search worker owns the preview
// callback and the streaming flag. Neither is kept in submitted options.
type searchRanking struct {
	order          searchOrder
	active, folder string
	boost          map[string]int
	preview        func([]workspaceSearchMatch)
	streaming      bool
	largeTruncated bool
	largeExcluded  bool
}

func (a *app) searchRanking() *searchRanking {
	s := &a.code
	r := &searchRanking{order: s.searchOrder, active: s.active, boost: make(map[string]int)}
	if r.order == byModified && s.searchIndex.live == nil {
		r.order = byPath
	}
	if r.order != byRelevance {
		return r
	}
	if s.active != "" {
		r.folder = path.Dir(s.active)
	}
	for i := range s.columnCount() {
		for _, p := range s.columnAt(i).tabs {
			r.boost[p] = 5
		}
	}
	for _, loc := range s.back[max(0, len(s.back)-12):] {
		r.boost[loc.path] = 8
	}
	for _, p := range s.searchSaved {
		r.boost[p] = 8
	}
	for _, f := range a.snapshot.Files {
		r.boost[f.Path] = min(15, r.boost[f.Path]+6)
	}
	r.boost[s.active] = 15
	return r
}

// Prioritize a few high-confidence candidates before opening files. This is
// a linear partition, not a sort of the repository. Never discard a path.
func (r *searchRanking) prioritize(paths []string, o workspaceSearchOptions) {
	if r.order != byRelevance || len(paths) < 32 {
		return
	}
	query := strings.ToLower(o.Query)
	exact, near := 0, 0
	for i, p := range paths {
		if p == r.active || (!o.RegularExpr && strings.Contains(strings.ToLower(path.Base(p)), query)) {
			paths[near], paths[i] = paths[i], paths[near]
			paths[exact], paths[near] = paths[near], paths[exact]
			exact++
			near++
		} else if r.boost[p] > 0 || r.folder != "" && path.Dir(p) == r.folder {
			paths[near], paths[i] = paths[i], paths[near]
			near++
		}
	}
}

type rankedFile struct {
	path, key                string
	first, end, score, depth int
	modified                 int64
}

func rankWorkspaceSearchMatches(matches []workspaceSearchMatch, o workspaceSearchOptions) []workspaceSearchMatch {
	if len(matches) < 2 {
		return matches
	}
	r := o.rank
	if r == nil {
		r = &searchRanking{}
	}
	query := strings.ToLower(o.Query)
	if o.RegularExpr {
		query = ""
	}
	files := make([]rankedFile, 0, min(128, len(matches)))
	for i := 0; i < len(matches); {
		end := i + 1
		for end < len(matches) && matches[end].Path == matches[i].Path {
			end++
		}
		name := matches[i].Path
		group := matches[i:end]
		f := rankedFile{path: name, first: i, end: end}
		switch r.order {
		case byFilename:
			f.key = strings.ToLower(path.Base(name))
		case byMatches:
			f.score = len(group)
		case byModified:
			if o.live != nil {
				o.live.mu.RLock()
				f.modified = o.live.entry(name).ModTime
				o.live.mu.RUnlock()
			}
		case byRelevance:
			f.depth = strings.Count(name, "/")
			f.score = r.fileScore(name, query, group, o)
		}
		files = append(files, f)
		i = end
	}
	slices.SortFunc(files, func(a, b rankedFile) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		if c := cmp.Compare(b.modified, a.modified); c != 0 {
			return c
		}
		if c := strings.Compare(a.key, b.key); c != 0 {
			return c
		}
		if c := cmp.Compare(a.depth, b.depth); c != 0 {
			return c
		}
		return strings.Compare(a.path, b.path)
	})
	out := make([]workspaceSearchMatch, 0, len(matches))
	for _, f := range files {
		start := len(out)
		out = append(out, matches[f.first:f.end]...)
		group := out[start:]
		if group[0].diff == nil && !slices.IsSortedFunc(group, compareSearchLocation) {
			slices.SortStableFunc(group, compareSearchLocation)
		}
	}
	return out
}

func compareSearchLocation(a, b workspaceSearchMatch) int {
	if a.Line != b.Line {
		return cmp.Compare(a.Line, b.Line)
	}
	return cmp.Compare(a.Column, b.Column)
}

func (r *searchRanking) fileScore(name, query string, group []workspaceSearchMatch, o workspaceSearchOptions) int {
	lower := strings.ToLower(name)
	base := path.Base(lower)
	dir := path.Dir(name)
	score := r.boost[name]
	if r.folder != "" && dir == r.folder {
		score = min(15, score+10)
	} else if r.folder != "" && r.folder != "." && strings.HasPrefix(dir, r.folder+"/") {
		score = min(15, score+4)
	}
	kind := 10
	switch path.Ext(base) {
	case ".md", ".rst", ".txt", ".adoc", ".svg", ".po", ".csv":
		kind = 1
	case ".json", ".yaml", ".yml", ".toml":
		kind = 6
	case ".lock", ".sum":
		kind = -6
	}
	if strings.Contains(base, "_test.") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") {
		kind = 3
	}
	for segment := range strings.SplitSeq(lower, "/") {
		switch segment {
		case "documentation", "docs", "doc", "examples", "example", "samples", "sample":
			kind = min(kind, 1)
		case "test", "tests", "testing", "testdata", "selftests", "fixtures":
			kind = min(kind, 3)
		case "vendor", "third_party", "node_modules", "generated", "dist", "build":
			kind = -6
		}
	}
	score += kind
	if query != "" {
		switch {
		case base == query || strings.TrimSuffix(base, path.Ext(base)) == query:
			score += 15
		case strings.Contains(base, query):
			score += 6
		case strings.Contains(lower, query):
			score += 4
		}
	}
	// Reward repeated hits with diminishing returns. A dense generated file
	// cannot outweigh a declaration based only on the number of occurrences.
	score += min(5, bits.Len(uint(len(group)))-1)
	best := 0
	for i := range group {
		best = max(best, searchLineScore(&group[i], o))
		if best >= 55 {
			break
		}
	}
	return score + best
}

func searchIdentByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 128
}

// Use the exact match column from the scanner. Never run a regex or a
// language server again for ranking. Clipped snippets get a neutral score.
func searchLineScore(m *workspaceSearchMatch, o workspaceSearchOptions) int {
	text := m.Text
	start := m.Column - 1
	if start < 0 {
		start = 0
	}
	if start >= len(text) || strings.HasPrefix(text, "…") {
		return 10
	}
	end := start + len(o.Query)
	if o.RegularExpr {
		end = start
		for end < len(text) && searchIdentByte(text[end]) {
			end++
		}
	}
	if end > len(text) {
		return 10
	}
	left, right := text[:start], text[end:]
	points := 0
	if start == 0 || !searchIdentByte(text[start-1]) {
		points += 11
	}
	if end == len(text) || !searchIdentByte(text[end]) {
		points += 11
	}
	if !o.RegularExpr && text[start:end] == o.Query {
		points += 3
	}
	prefix := strings.TrimSpace(left)
	if strings.HasPrefix(prefix, "//") || strings.HasPrefix(prefix, "/*") || strings.HasPrefix(prefix, "# ") {
		return min(points, 22)
	}
	if points < 22 {
		return points + 5
	}
	suffix := strings.TrimSpace(right)
	word := prefix[strings.LastIndexAny(prefix, " \t")+1:]
	switch word {
	case "func", "fn", "def", "function", "type", "class", "struct", "enum", "interface", "trait", "const", "var", "let", "mod", "union", "#define":
		return points + 30
	}
	if strings.HasPrefix(suffix, "(") {
		if strings.HasPrefix(prefix, "func (") || strings.Contains(suffix, "{") && prefix != "" && !strings.HasSuffix(prefix, ".") && !strings.ContainsAny(prefix, "=()") {
			return points + 30
		}
		return points + 16
	}
	if strings.HasPrefix(suffix, ":=") || strings.HasPrefix(suffix, "=") && !strings.HasPrefix(suffix, "==") {
		return points + 20
	}
	return points + 9
}

// Sorting a finished search only needs its immutable result slice. Keep the
// current list visible until the worker has built the new rows.
func (a *app) setSearchOrder(order searchOrder) {
	s := &a.code
	if order == s.searchOrder {
		return
	}
	s.searchOrder = order
	if s.searchRunning || s.searchHasMore {
		a.beginCodeSearch()
		return
	}
	if len(s.searchResults) < 2 {
		return
	}
	o := s.searchSubmittedOptions
	o.live = s.searchIndex.live
	o.rank = a.searchRanking()
	token, revision := s.searchToken, s.searchCollapsedSeq
	results, collapsed := s.searchResults, maps.Clone(s.searchCollapsed)
	go func() {
		defer a.recoverBackground()
		matches := rankWorkspaceSearchMatches(results, o)
		rows := buildCodeSearchRows(matches, collapsed)
		a.updateChanged(func() bool {
			if token != s.searchToken || order != s.searchOrder {
				return false
			}
			if revision != s.searchCollapsedSeq {
				rows = buildCodeSearchRows(matches, s.searchCollapsed)
			}
			s.searchResults, s.searchRows = matches, rows
			s.searchSelected = 0
			a.syncCodeSearchSelection("")
			s.searchList.ScrollIntoView(0)
			return a.workspaceTab == sectionCode
		})
	}()
}

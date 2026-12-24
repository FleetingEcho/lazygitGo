package flit

import (
	"cmp"
	"math/bits"
	"path"
	"slices"
	"strings"
)

// Order is how a finished search is sorted.
type Order uint8

const (
	ByRelevance Order = iota
	ByFilename
	ByPath
	ByMatches
	ByModified
)

// Ranking is what orders the results, captured on the UI thread. The search worker owns the preview
// callback and the streaming flag. Neither is kept in submitted options.
type Ranking struct {
	Order          Order
	Active, Folder string
	Boost          map[string]int
	Preview        func([]Match)
	Streaming      bool
	LargeTruncated bool
	LargeExcluded  bool
}

// Prioritize a few high-confidence candidates before opening files. This is
// a linear partition, not a sort of the repository. Never discard a path.
func (r *Ranking) prioritize(paths []string, o Options) {
	if r.Order != ByRelevance || len(paths) < 32 {
		return
	}
	query := strings.ToLower(o.Query)
	exact, near := 0, 0
	for i, p := range paths {
		if p == r.Active || (!o.RegularExpr && strings.Contains(strings.ToLower(path.Base(p)), query)) {
			paths[near], paths[i] = paths[i], paths[near]
			paths[exact], paths[near] = paths[near], paths[exact]
			exact++
			near++
		} else if r.Boost[p] > 0 || r.Folder != "" && path.Dir(p) == r.Folder {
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

// Rank puts the matches of a finished search in o.Rank.Order, keeping each
// file's together.
func Rank(matches []Match, o Options) []Match {
	if len(matches) < 2 {
		return matches
	}
	r := o.Rank
	if r == nil {
		r = &Ranking{}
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
		switch r.Order {
		case ByFilename:
			f.key = strings.ToLower(path.Base(name))
		case ByMatches:
			f.score = len(group)
		case ByModified:
			if o.Live != nil {
				o.Live.mu.RLock()
				f.modified = o.Live.entry(name).ModTime
				o.Live.mu.RUnlock()
			}
		case ByRelevance:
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
	out := make([]Match, 0, len(matches))
	for _, f := range files {
		start := len(out)
		out = append(out, matches[f.first:f.end]...)
		group := out[start:]
		if group[0].Attached == nil && !slices.IsSortedFunc(group, compareSearchLocation) {
			slices.SortStableFunc(group, compareSearchLocation)
		}
	}
	return out
}

func compareSearchLocation(a, b Match) int {
	if a.Line != b.Line {
		return cmp.Compare(a.Line, b.Line)
	}
	return cmp.Compare(a.Column, b.Column)
}

func (r *Ranking) fileScore(name, query string, group []Match, o Options) int {
	lower := strings.ToLower(name)
	base := path.Base(lower)
	dir := path.Dir(name)
	score := r.Boost[name]
	if r.Folder != "" && dir == r.Folder {
		score = min(15, score+10)
	} else if r.Folder != "" && r.Folder != "." && strings.HasPrefix(dir, r.Folder+"/") {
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
func searchLineScore(m *Match, o Options) int {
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

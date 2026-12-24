package flitindex

import (
	"regexp/syntax"
	"slices"
	"unicode"
	"unicode/utf8"
)

const (
	opAll uint8 = iota
	opLit
	opAnd
	opOr
)

// node is a boolean condition on a file that every matching file satisfies.
type node struct {
	op   uint8
	lit  string
	kids []*node
}

// Query is a necessary condition for a file to contain a match.
type Query struct{ root *node }

var all = &node{op: opAll}

func lit(s string) *node {
	if len(s) < 3 {
		return all
	}
	return &node{op: opLit, lit: s}
}

func and(kids ...*node) *node {
	var out []*node
	for _, k := range kids {
		switch k.op {
		case opAll:
		case opAnd:
			out = append(out, k.kids...)
		default:
			out = append(out, k)
		}
	}
	switch len(out) {
	case 0:
		return all
	case 1:
		return out[0]
	}
	return &node{op: opAnd, kids: out}
}

func or(kids ...*node) *node {
	var out []*node
	for _, k := range kids {
		switch k.op {
		case opAll:
			return all
		case opOr:
			out = append(out, k.kids...)
		default:
			out = append(out, k)
		}
	}
	switch len(out) {
	case 0:
		return all
	case 1:
		return out[0]
	}
	return &node{op: opOr, kids: out}
}

// Literal returns the query for files containing s, ignoring ASCII case.
func Literal(s string) Query { return Query{lit(string(foldBytes(s)))} }

// FoldedLiteral returns the query for files containing s under Unicode simple
// case folding. Characters with no other case, such as Chinese, are looked up
// as they are; one that has another case, such as é, only splits the text.
func FoldedLiteral(s string) Query {
	var kids []*node
	for _, piece := range CaselessPieces(s) {
		kids = append(kids, lit(string(foldBytes(piece))))
	}
	return Query{and(kids...)}
}

// CaselessPieces splits s at every character whose other cases the index does
// not fold, and at bytes that are not UTF-8.
func CaselessPieces(s string) (pieces []string) {
	start := 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError || r >= utf8.RuneSelf && unicode.SimpleFold(r) != r {
			pieces = append(pieces, s[start:i])
			start = i + n
		}
		i += n
	}
	return append(pieces, s[start:])
}

// Selective reports whether the query can narrow the candidates at all.
func (q Query) Selective() bool { return q.root != nil && q.root.op != opAll }

const (
	maxExact   = 16
	maxLiteral = 128
)

// Regexp returns the query for a Go regular expression. Patterns that need
// no particular literal yield a query that selects every file.
func Regexp(pattern string) (Query, error) {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return Query{}, err
	}
	r := analyze(re.Simplify())
	return Query{asNode(r)}, nil
}

type analysis struct {
	// exact, when ok, lists every string the expression can match.
	exact []string
	ok    bool
	q     *node
}

func asNode(r analysis) *node {
	if !r.ok {
		return r.q
	}
	kids := make([]*node, 0, len(r.exact))
	for _, s := range r.exact {
		kids = append(kids, lit(s))
	}
	return or(kids...)
}

func unknown(q *node) analysis { return analysis{q: q} }

func analyze(re *syntax.Regexp) analysis {
	switch re.Op {
	case syntax.OpLiteral:
		var b []byte
		var pieces []*node
		cut := func() {
			pieces = append(pieces, lit(string(b)))
			b = nil
		}
		for _, c := range re.Rune {
			switch {
			case c < utf8.RuneSelf:
				b = append(b, fold(byte(c)))
			case c == utf8.RuneError:
				// Go regexps also match invalid UTF-8 bytes as RuneError.
				cut()
			case c == 'K' || c == 'ſ':
				// Mixed exact and folded groups must use the same variant.
				if c == 'K' {
					b = append(b, 'k')
				} else {
					b = append(b, 's')
				}
			case re.Flags&syntax.FoldCase != 0 && unicode.SimpleFold(c) != c:
				// The index does not fold this character, only what is around it.
				cut()
			default:
				b = utf8.AppendRune(b, c)
			}
		}
		if pieces != nil {
			cut()
			return unknown(and(pieces...))
		}
		return analysis{exact: []string{string(b)}, ok: true}
	case syntax.OpCharClass:
		var set []string
		for i := 0; i+1 < len(re.Rune); i += 2 {
			lo, hi := re.Rune[i], re.Rune[i+1]
			if hi >= utf8.RuneSelf || hi-lo >= 6 || len(set)+int(hi-lo)+1 > 6 {
				return unknown(all)
			}
			for c := lo; c <= hi; c++ {
				set = append(set, string(fold(byte(c))))
			}
		}
		if len(set) == 0 {
			return unknown(all)
		}
		slices.Sort(set)
		return analysis{exact: slices.Compact(set), ok: true}
	case syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText, syntax.OpEndText,
		syntax.OpWordBoundary, syntax.OpNoWordBoundary, syntax.OpEmptyMatch:
		return analysis{exact: []string{""}, ok: true}
	case syntax.OpCapture:
		return analyze(re.Sub[0])
	case syntax.OpPlus:
		return unknown(asNode(analyze(re.Sub[0])))
	case syntax.OpQuest:
		r := analyze(re.Sub[0])
		if r.ok && len(r.exact) < maxExact {
			return analysis{exact: append(slices.Clone(r.exact), ""), ok: true}
		}
		return unknown(all)
	case syntax.OpAlternate:
		var union []string
		exact := true
		kids := make([]*node, 0, len(re.Sub))
		for _, sub := range re.Sub {
			r := analyze(sub)
			if r.ok {
				union = append(union, r.exact...)
			} else {
				exact = false
			}
			kids = append(kids, asNode(r))
		}
		if exact && len(union) <= maxExact {
			slices.Sort(union)
			return analysis{exact: slices.Compact(union), ok: true}
		}
		return unknown(or(kids...))
	case syntax.OpConcat:
		return concat(re.Sub)
	}
	// Star, any character, repeats with no required text, no match.
	return unknown(all)
}

func concat(subs []*syntax.Regexp) analysis {
	cur := []string{""}
	var acc []*node
	for _, sub := range subs {
		r := analyze(sub)
		if r.ok {
			if next, fits := cross(cur, r.exact); fits {
				cur = next
				continue
			}
		}
		acc = append(acc, asNode(analysis{exact: cur, ok: true}), asNode(r))
		cur = []string{""}
	}
	if len(acc) == 0 {
		return analysis{exact: cur, ok: true}
	}
	acc = append(acc, asNode(analysis{exact: cur, ok: true}))
	return unknown(and(acc...))
}

func cross(a, b []string) ([]string, bool) {
	if len(a)*len(b) > maxExact {
		return nil, false
	}
	out := make([]string, 0, len(a)*len(b))
	for _, x := range a {
		for _, y := range b {
			if len(x)+len(y) > maxLiteral {
				return nil, false
			}
			out = append(out, x+y)
		}
	}
	return out, true
}

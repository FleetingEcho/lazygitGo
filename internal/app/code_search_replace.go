package app

import (
	"context"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
)

type workspaceSearchReplacement struct {
	text  string
	edits []editor.Edit
	count int
}

// workspaceSearchLineAllRanges uses the canonical search matcher to return
// every non-overlapping match on a line. Search results and replacement use the
// same occurrence granularity, matching VS Code's result counts.
func workspaceSearchLineAllRanges(line string, options workspaceSearchOptions, expression *regexp.Regexp) [][]int {
	var matches [][]int
	visitWorkspaceMatches(context.Background(), line, options, expression, codeSearchAllResults, func(start, end int, groups []int) {
		if groups == nil {
			groups = []int{start, end}
		}
		matches = append(matches, groups)
	})
	return matches
}

// visitWorkspaceMatches folds a line once and stops at the requested page.
// The callback receives original byte positions, including for width-changing folds.
func visitWorkspaceMatches(ctx context.Context, line string, o workspaceSearchOptions, re *regexp.Regexp, limit int, visit func(int, int, []int)) {
	if limit <= 0 || o.Query == "" || ctx.Err() != nil {
		return
	}
	if o.RegularExpr {
		if re == nil {
			return
		}
		// Filtering may discard arbitrarily many earlier matches. Keep the full
		// line for anchors and word boundaries, including zero-width expressions.
		n := limit
		if o.WholeWord {
			n = -1
		}
		var longest [][]int
		last := 0
		for _, m := range re.FindAllStringSubmatchIndex(line, n) {
			if ctx.Err() != nil {
				return
			}
			if m[0] < last {
				continue
			}
			if o.WholeWord && !workspaceSearchWordBoundary(line, m[0], m[1], true) {
				if m[0] > 0 && workspaceSearchWordRuneBefore(line, m[0]) {
					continue
				}
				// A shorter alternative (foo|foobar) can end inside a word. Retry
				// only rejected matches, preserving ordinary branch and capture priority.
				if longest == nil {
					alt := re.Copy()
					alt.Longest()
					longest = alt.FindAllStringSubmatchIndex(line, -1)
				}
				for len(longest) > 0 && longest[0][0] < m[0] {
					longest = longest[1:]
				}
				if len(longest) == 0 || longest[0][0] != m[0] || !workspaceSearchWordBoundary(line, m[0], longest[0][1], true) {
					continue
				}
				m = longest[0]
			}
			visit(m[0], m[1], m)
			last = m[1]
			limit--
			if limit == 0 {
				return
			}
		}
		return
	}
	text, query := line, o.Query
	mapped := false
	if !o.CaseSensitive {
		switch {
		case workspaceSearchASCII(line) && workspaceSearchASCII(query):
			text, query = strings.ToLower(line), strings.ToLower(query)
		case !utf8.ValidString(line) || !utf8.ValidString(query):
			text, query = lowerWorkspaceSearchASCII(line), lowerWorkspaceSearchASCII(query)
		default:
			text, query = foldWorkspaceSearchText(line), foldWorkspaceSearchText(query)
			mapped = true
		}
	}
	// Translate offsets monotonically. Even a line with millions of matches
	// needs at most one additional pass over its original UTF-8 bytes.
	foldedPos, sourcePos := 0, 0
	source := func(pos int) int {
		if !mapped {
			return pos
		}
		for foldedPos < pos {
			_, n := utf8.DecodeRuneInString(text[foldedPos:])
			foldedPos += n
			_, n = utf8.DecodeRuneInString(line[sourcePos:])
			sourcePos += n
		}
		return sourcePos
	}
	for base := 0; base < len(text) && ctx.Err() == nil; {
		at := strings.Index(text[base:], query)
		if at < 0 {
			return
		}
		at += base
		start := source(at)
		// A rejected whole word can overlap the next occurrence.
		savedFold, savedSource := foldedPos, sourcePos
		end := source(at + len(query))
		if workspaceSearchWordBoundary(line, start, end, o.WholeWord) {
			visit(start, end, nil)
			limit--
			if limit == 0 {
				return
			}
			base = at + len(query)
		} else {
			foldedPos, sourcePos = savedFold, savedSource
			_, size := utf8.DecodeRuneInString(text[at:])
			base = at + size
		}
	}
}

// planWorkspaceSearchReplacement constructs all edits against the original
// byte offsets. The same plan can update an editor buffer in one undo step or
// be serialized directly for a closed file.
func planWorkspaceSearchReplacement(content string, options workspaceSearchOptions, replacement string, preserveCase bool) (workspaceSearchReplacement, error) {
	expression, err := options.regularExpression()
	if err != nil {
		return workspaceSearchReplacement{}, err
	}
	if content == "" || options.Query == "" {
		return workspaceSearchReplacement{text: content}, nil
	}
	var output strings.Builder
	output.Grow(len(content))
	var edits []editor.Edit
	count := 0
	for lineStart := 0; lineStart < len(content); {
		lineEnd := strings.IndexByte(content[lineStart:], '\n')
		next := len(content)
		if lineEnd < 0 {
			lineEnd = len(content)
		} else {
			lineEnd += lineStart
			next = lineEnd + 1
		}
		textEnd := lineEnd
		if textEnd > lineStart && content[textEnd-1] == '\r' {
			textEnd--
		}
		line := content[lineStart:textEnd]
		previous := 0
		visitWorkspaceMatches(context.Background(), line, options, expression, codeSearchAllResults, func(start, end int, match []int) {
			value := replacement
			if options.RegularExpr {
				value = string(expression.ExpandString(nil, replacement, line, match))
			}
			if preserveCase && !options.CaseSensitive {
				value = preserveWorkspaceSearchCase(line[start:end], value)
			}
			output.WriteString(line[previous:start])
			output.WriteString(value)
			edits = append(edits, editor.Edit{Start: lineStart + start, End: lineStart + end, Text: value})
			previous = end
			count++
		})
		output.WriteString(line[previous:])
		output.WriteString(content[textEnd:next])
		lineStart = next
	}
	if count == 0 {
		return workspaceSearchReplacement{text: content}, nil
	}
	return workspaceSearchReplacement{text: output.String(), edits: edits, count: count}, nil
}

// preserveWorkspaceSearchCase follows VS Code's useful common cases: lower,
// UPPER, and Capitalized matches carry their shape to the replacement. Mixed
// casing remains exactly what the user typed, including capture expansion.
func preserveWorkspaceSearchCase(matched, replacement string) string {
	first, firstSize := utf8.DecodeRuneInString(matched)
	letters := false
	upper, lower := true, true
	for _, r := range matched {
		if !unicode.IsLetter(r) {
			continue
		}
		letters = true
		upper = upper && unicode.IsUpper(r)
		lower = lower && unicode.IsLower(r)
	}
	if !letters {
		return replacement
	}
	if upper {
		return strings.ToUpper(replacement)
	}
	if lower {
		return strings.ToLower(replacement)
	}
	restLower := true
	for _, r := range matched[firstSize:] {
		if unicode.IsLetter(r) {
			restLower = restLower && unicode.IsLower(r)
		}
	}
	if unicode.IsUpper(first) && restLower {
		replacement = strings.ToLower(replacement)
		r, size := utf8.DecodeRuneInString(replacement)
		return string(unicode.ToUpper(r)) + replacement[size:]
	}
	return replacement
}

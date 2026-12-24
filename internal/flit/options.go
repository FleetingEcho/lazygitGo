package flit

import (
	"context"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Options is captured when a search starts, so editing another
// field cannot change the meaning or highlighting of results already shown.
type Options struct {
	Query         string
	CaseSensitive bool
	WholeWord     bool
	RegularExpr   bool
	// PreferNative bypasses indexed search even when available. The
	// zero value keeps the automatic indexed/built-in behavior.
	PreferNative bool
	// IndexDirectory is an explicitly built local Flit index. Empty keeps the
	// ordinary on-demand backends; remote searches never populate this field.
	IndexDirectory string
	// Live is the open index in IndexDirectory, if there is one.
	Live *Live
	// Rank, if set, puts likely files first and can show the first page early.
	Rank    *Ranking
	Include string
	Exclude string
	// Folder and File are literal repository-relative scopes chosen by the
	// context menu. Include remains editable glob text in the search panel.
	Folder string
	File   string
	// ExcludedDirectories is an immutable, normalized snapshot of the user's
	// configured folder names, excluded before either backend scans any file.
	ExcludedDirectories []string
}

func (options Options) RegularExpression() (*regexp.Regexp, error) {
	if !options.RegularExpr {
		return nil, nil
	}
	return regexp.Compile(options.regularPattern())
}

func (options Options) regularPattern() string {
	if options.CaseSensitive {
		return "(?m)" + options.Query
	}
	return "(?m)(?i)" + options.Query
}

// lineRange returns the first match on one line. Literal
// matching keeps the repository search's Unicode-aware byte columns.
func lineRange(line string, options Options, expression *regexp.Regexp) (start, end int, found bool) {
	VisitMatches(context.Background(), line, options, expression, 1, func(i, j int, _ []int) { start, end, found = i, j, true })
	return
}

func wordBoundary(text string, start, end int, required bool) bool {
	if !required {
		return true
	}
	return (start == 0 || !wordRuneBefore(text, start)) &&
		(end == len(text) || !wordRuneAt(text, end))
}

func wordRuneBefore(text string, offset int) bool {
	r, _ := utf8.DecodeLastRuneInString(text[:offset])
	return wordRune(r)
}

func wordRuneAt(text string, offset int) bool {
	r, _ := utf8.DecodeRuneInString(text[offset:])
	return wordRune(r)
}

func wordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// These are dependency mirrors and generated output, not repository source.
// Git tracks some of them in large repositories, so gitignore-aware discovery
// alone does not keep their contents out of the expensive file scan.
var defaultExcludedDirectories = []string{
	".git", ".jj", ".hg", ".svn",
	"node_modules", "bower_components",
	"dist", "build", ".build", "target", "coverage",
	".next", ".nuxt", ".nx", ".turbo",
	".cache", ".parcel-cache", ".gradle",
}

func DefaultExcludedDirectories() []string {
	return NormalizeExcludedDirectories(defaultExcludedDirectories)
}

// NormalizeExcludedDirectories accepts folder names, which match
// at any depth, and slash-separated paths from the repository root, which match
// one folder; it returns a sorted, duplicate-free, non-nil slice. In particular,
// an empty configured list stays empty instead of silently restoring the
// defaults.
func NormalizeExcludedDirectories(directories []string) []string {
	normalized := make([]string, 0, len(directories))
	seen := make(map[string]bool, len(directories))
	for _, directory := range directories {
		directory = strings.TrimSpace(directory)
		if strings.Contains(directory, `\`) {
			continue
		}
		if strings.Contains(directory, "/") {
			directory = strings.Trim(path.Clean(directory), "/")
		}
		if directory == "" || directory == "." || directory == ".." || strings.HasPrefix(directory, "../") || seen[directory] {
			continue
		}
		seen[directory] = true
		normalized = append(normalized, directory)
	}
	sort.Strings(normalized)
	return normalized
}

func DirectoryExcluded(name string, directories []string) bool {
	segments := strings.Split(name, "/")
	// The final segment is a file name, not one of its parent folders.
	for _, segment := range segments[:len(segments)-1] {
		if strings.EqualFold(segment, ".jj") {
			return true
		}
		index := sort.SearchStrings(directories, segment)
		if index < len(directories) && directories[index] == segment {
			return true
		}
	}
	// An entry with a slash is a folder path from the repository root.
	for _, directory := range directories {
		if strings.Contains(directory, "/") && strings.HasPrefix(name, directory+"/") {
			return true
		}
	}
	return false
}

func FilterPaths(paths []string, options Options) []string {
	filtered := make([]string, 0, len(paths))
	for _, candidate := range paths {
		if options.PathIncluded(candidate) {
			filtered = append(filtered, candidate)
		}
	}
	return filtered
}

func (options Options) PathIncluded(name string) bool {
	name = path.Clean(filepathToSlash(name))
	if DirectoryExcluded(name, options.ExcludedDirectories) {
		return false
	}
	if file := path.Clean(filepathToSlash(strings.TrimSpace(options.File))); file != "." && file != "" {
		return name == file && pathIncluded(name, "", options.Exclude)
	}
	folder := path.Clean(filepathToSlash(strings.TrimSpace(options.Folder)))
	if folder != "." && folder != "" && !strings.HasPrefix(name, folder+"/") {
		return false
	}
	include := options.Include
	if folder != "." && folder != "" && path.Clean(filepathToSlash(strings.TrimSpace(include))) == folder {
		include = ""
	}
	return pathIncluded(name, include, options.Exclude)
}

func pathIncluded(name, include, exclude string) bool {
	name = path.Clean(filepathToSlash(name))
	if patterns := Globs(include); len(patterns) > 0 && !anyGlob(patterns, name) {
		return false
	}
	patterns := Globs(exclude)
	return len(patterns) == 0 || !anyGlob(patterns, name)
}

func filepathToSlash(name string) string {
	return strings.ReplaceAll(name, "\\", "/")
}

func Globs(value string) []string {
	var patterns []string
	for _, pattern := range strings.Split(value, ",") {
		pattern = strings.TrimSpace(filepathToSlash(pattern))
		pattern = strings.TrimPrefix(pattern, "./")
		pattern = strings.TrimSuffix(pattern, "/")
		if pattern != "" {
			patterns = append(patterns, pattern)
		}
	}
	return patterns
}

func anyGlob(patterns []string, name string) bool {
	for _, pattern := range patterns {
		if globMatches(pattern, name) {
			return true
		}
	}
	return false
}

// globMatches covers the search panel's path, folder, *, ?, **, and
// character-class patterns. A pattern without a slash can match any segment,
// as VS Code's files-to-include field does for names such as *.go.
func globMatches(pattern, name string) bool {
	if !strings.ContainsAny(pattern, "*?[") {
		if path.Base(name) == pattern && !strings.Contains(pattern, "/") {
			return true
		}
		return name == pattern || strings.HasPrefix(name, strings.TrimSuffix(pattern, "/")+"/")
	}
	if !strings.Contains(pattern, "/") && !strings.Contains(pattern, "**") {
		for _, segment := range strings.Split(name, "/") {
			if matched, err := path.Match(pattern, segment); err == nil && matched {
				return true
			}
		}
		return false
	}
	if !strings.Contains(pattern, "**") {
		matched, err := path.Match(pattern, name)
		return err == nil && matched
	}
	expression := globExpression(pattern)
	matched, err := regexp.MatchString(expression, name)
	return err == nil && matched
}

func globExpression(pattern string) string {
	var result strings.Builder
	result.WriteString("^")
	for index := 0; index < len(pattern); {
		switch pattern[index] {
		case '*':
			if index+1 < len(pattern) && pattern[index+1] == '*' {
				for index+1 < len(pattern) && pattern[index+1] == '*' {
					index++
				}
				if index+1 < len(pattern) && pattern[index+1] == '/' {
					result.WriteString("(?:.*/)?")
					index += 2
					continue
				}
				result.WriteString(".*")
				index++
				continue
			}
			result.WriteString("[^/]*")
			index++
		case '?':
			result.WriteString("[^/]")
			index++
		case '[':
			end := strings.IndexByte(pattern[index+1:], ']')
			if end < 0 {
				result.WriteString("\\[")
				index++
				continue
			}
			end += index + 1
			class := pattern[index+1 : end]
			if strings.HasPrefix(class, "!") {
				class = "^" + class[1:]
			}
			result.WriteString("[" + class + "]")
			index = end + 1
		default:
			result.WriteString(regexp.QuoteMeta(pattern[index : index+1]))
			index++
		}
	}
	result.WriteString("$")
	return result.String()
}

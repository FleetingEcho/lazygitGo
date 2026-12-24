package flit

import (
	"bytes"
	"context"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/flitindex"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/textencoding"
)

const (
	// MaxFileSize is the largest file read whole. A larger one is searched in
	// blocks, up to OpenOptions.LargeLimit.
	MaxFileSize = 8 << 20
	// MaxArgumentSize bounds a query for a large file, and the file names given
	// to one remote command.
	MaxArgumentSize = 16 << 10
	maxText         = 240
)

const (
	// PageSize is how many matches one page of results holds.
	PageSize = 500
	// AllResults as a limit asks for every match.
	AllResults = int(^uint(0) >> 1)
)

// Match is one occurrence: its line and byte column, both from 1, and the
// line's text, shortened to what a result list shows.
type Match struct {
	Path   string
	Line   int
	Column int
	Text   string
	// large says where the match is in a file too big to open.
	large *largeLocation
	// Attached is the caller's own. Ranking keeps the order of such matches
	// within their file.
	Attached any
}

// InLargeFile says the match is in a file too big to open whole, which
// ReadLargePreview can show a part of.
func (m Match) InLargeFile() bool { return m.large != nil }

// Backend is what answered a search.
type Backend uint8

const (
	BackendNone Backend = iota
	BackendScan
	BackendRipgrep
	BackendFlit
)

// ReadFile reads a file for an index or a search. Only tests replace it.
var ReadFile = readFile

// Search searches paths in their supplied order. With an index directory only
// the files the index picks are read; without one every path is.
func Search(ctx context.Context, root string, paths []string, options Options, limit int) ([]Match, Backend, error) {
	if options.Query == "" || limit <= 0 || ctx.Err() != nil {
		return nil, BackendNone, nil
	}
	if _, err := options.RegularExpression(); err != nil {
		return nil, BackendNone, err
	}
	if options.IndexDirectory != "" {
		matches, err := searchIndexed(ctx, root, paths, options, limit)
		return matches, BackendFlit, err
	}
	// No index directory means the caller named the exact files to read: a
	// comparison against main or a scope the index does not cover.
	matches, err := scanFiles(ctx, root, paths, options, limit)
	return matches, BackendScan, err
}

func scanFiles(ctx context.Context, root string, paths []string, options Options, limit int) ([]Match, error) {
	if options.Query == "" || limit <= 0 || ctx.Err() != nil {
		return nil, nil
	}
	expression, err := options.RegularExpression()
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, nil
	}
	resolvedRoot, err = filepath.EvalSymlinks(resolvedRoot)
	if err != nil {
		return nil, nil
	}
	scanner := newFileScanner(resolvedRoot, options, expression)

	// Files are scanned in parallel batches whose results are joined in path
	// order, so the first matches are the same as a sequential scan finds and
	// the scan stops soon after the limit is reached.
	workers := min(runtime.GOMAXPROCS(0), 8)
	batchSize := workers * 4
	inWSL := IsWSL(resolvedRoot)
	if inWSL {
		// Each batch is one command there; make it worth starting.
		batchSize = 256
	}
	pending := make([]string, 0, batchSize)
	var matches []Match
	var preview func([]Match)
	if options.Rank != nil && options.Rank.Streaming {
		preview = options.Rank.Preview
	}
	var failed error
	flush := func() bool {
		// Bound time to first paint even for a file with millions of hits.
		scanLimit := limit - len(matches)
		if preview != nil {
			scanLimit = PageSize + 1
		}
		if inWSL {
			// On failure each file is still read through the share.
			scanner.prefetched, _ = wslSearchRead(ctx, resolvedRoot, pending)
		}
		results := make([][]Match, len(pending))
		var wg safego.Group
		for worker := range min(workers, len(pending)) {
			wg.Go(func() {
				for i := worker; i < len(pending) && ctx.Err() == nil; i += workers {
					results[i] = scanner.scan(ctx, pending[i], scanLimit)
				}
			})
		}
		if failed = wg.Wait(); failed != nil {
			return true
		}
		if preview != nil && ctx.Err() == nil {
			total := len(matches)
			for _, found := range results {
				total += len(found)
			}
			if total > PageSize {
				page := make([]Match, 0, PageSize)
				page = append(page, matches...)
				for _, found := range results {
					page = append(page, found[:min(len(found), PageSize-len(page))]...)
				}
				preview(page)
				preview = nil
				// Only an individually truncated file needs another read.
				for i, found := range results {
					if len(found) == scanLimit {
						results[i] = scanner.scan(ctx, pending[i], limit)
					}
				}
			}
		}
		pending = pending[:0]
		for _, found := range results {
			matches = append(matches, found...)
			if len(matches) >= limit {
				matches = matches[:limit]
				return true
			}
		}
		return ctx.Err() != nil
	}
	for _, candidate := range paths {
		if ctx.Err() != nil {
			return matches, nil
		}
		// Filter lazily so cancellation does not have to wait for a complete
		// repository-sized allocation before the first context check.
		if !options.PathIncluded(candidate) {
			continue
		}
		cleaned, ok := CleanPath(candidate)
		if !ok {
			continue
		}
		if pending = append(pending, cleaned); len(pending) == batchSize && flush() {
			return matches, failed
		}
	}
	if len(pending) > 0 {
		flush()
	}
	return matches, failed
}

// fileScanner finds the matches in single files for the built-in
// search. It is safe for concurrent use.
type fileScanner struct {
	root       string
	resolver   *pathResolver // one search's, so it never goes stale
	options    Options
	expression *regexp.Regexp
	// needles is text of which every matching line contains at least one. It is
	// folded, and compared with folded text, unless exact is set.
	needles []string
	exact   bool
	pool    sync.Pool
	// prefetched holds the current batch of a workspace inside WSL.
	prefetched map[string][]byte
}

func newFileScanner(root string, options Options, expression *regexp.Regexp) *fileScanner {
	scanner := &fileScanner{root: root, resolver: newPathResolver(root), options: options, expression: expression}
	scanner.needles, scanner.exact = searchLineNeedles(options)
	return scanner
}

// searchLineNeedles returns text of which every line that matches contains at
// least one, or nil when a line could match without any.
func searchLineNeedles(options Options) (needles []string, exact bool) {
	if options.RegularExpr {
		query, err := flitindex.Regexp(options.regularPattern())
		if err != nil {
			return nil, false
		}
		return query.LineNeedles(), false
	}
	if options.CaseSensitive {
		return []string{options.Query}, true
	}
	longest := ""
	for _, piece := range flitindex.FoldedPieces(options.Query) {
		if len(piece) > len(longest) {
			longest = piece
		}
	}
	if longest == "" {
		return nil, false
	}
	return []string{longest}, false
}

// foldSearchText returns data as folded needles are to be looked for in it,
// using buffer if it is large enough. aligned says every byte is still in its
// place; the lines are the same in any case.
func foldSearchText(data []byte, needles []string, buffer []byte) (text []byte, aligned bool) {
	folded := data
	for _, needle := range needles {
		// Only the Kelvin sign and the long s fold onto ASCII, so other ASCII
		// text is found without folding the rest.
		if !isASCII(needle) ||
			strings.Contains(needle, "k") && bytes.Contains(data, []byte("\u212a")) ||
			strings.Contains(needle, "s") && bytes.Contains(data, []byte("\u017f")) {
			folded = flitindex.FoldText(data)
			break
		}
	}
	aligned = len(folded) == len(data) && (len(data) == 0 || &folded[0] == &data[0])
	text = append(buffer[:0], folded...)
	for i, c := range text {
		if c-'A' < 26 {
			text[i] = c + 32
		}
	}
	return text, aligned
}

// needleFinder finds the needles of one text in order, looking for each only
// once it is behind.
type needleFinder struct {
	needles []string
	next    []int
}

func (f *needleFinder) find(text []byte, from int) int {
	if f.next == nil {
		f.next = make([]int, len(f.needles))
		for i := range f.next {
			f.next[i] = -1
		}
	}
	first := len(text)
	for i, needle := range f.needles {
		if f.next[i] < from {
			if at := bytes.Index(text[from:], []byte(needle)); at >= 0 {
				f.next[i] = from + at
			} else {
				f.next[i] = len(text)
			}
		}
		first = min(first, f.next[i])
	}
	return first
}

// scan returns at most limit matches of one file, or none if it cannot be read.
func (s *fileScanner) scan(ctx context.Context, cleaned string, limit int) []Match {
	if limit <= 0 || BinaryExtension(cleaned) {
		return nil
	}
	data, ok := s.prefetched[cleaned]
	if s.prefetched == nil {
		var filename string
		if filename, _, ok = s.resolver.resolve(cleaned); ok {
			data, ok = ReadFile(ctx, filename)
		}
	}
	if !ok || ctx.Err() != nil || len(data) == 0 {
		return nil
	}
	text, aligned := data, true
	if len(s.needles) > 0 && !s.exact {
		buffer, _ := s.pool.Get().(*[]byte)
		if buffer == nil {
			buffer = new([]byte)
		}
		text, aligned = foldSearchText(data, s.needles, *buffer)
		if len(data) <= 256<<10 {
			defer func() { *buffer = text; s.pool.Put(buffer) }()
		}
	}
	finder := needleFinder{needles: s.needles}
	var matches []Match
	// pos is a line in data and at the same line in text.
	for lineIndex, pos, at := 1, 0, 0; pos < len(data); lineIndex++ {
		if ctx.Err() != nil {
			break
		}
		if len(s.needles) > 0 {
			// Go straight to the next line that holds a needle.
			found := finder.find(text, at)
			if found == len(text) {
				break
			}
			passed := text[at:found]
			lines := bytes.Count(passed, []byte{'\n'})
			lineIndex += lines
			at += bytes.LastIndexByte(passed, '\n') + 1
			if aligned {
				pos = at
			} else {
				for ; lines > 0; lines-- {
					pos += bytes.IndexByte(data[pos:], '\n') + 1
				}
			}
			if end := bytes.IndexByte(text[at:], '\n'); end >= 0 {
				at += end + 1
			} else {
				at = len(text)
			}
		}
		raw, _, _ := bytes.Cut(data[pos:], []byte{'\n'})
		pos += len(raw) + 1
		line := strings.TrimSuffix(string(raw), "\r")
		VisitMatches(ctx, line, s.options, s.expression, limit-len(matches), func(column, end int, groups []int) {
			matches = append(matches, Match{Path: cleaned, Line: lineIndex, Column: column + 1, Text: Snippet(line, column)})
		})
		if len(matches) == limit {
			break
		}
	}
	return matches
}

func CleanPath(name string) (string, bool) {
	if name == "" || strings.ContainsRune(name, '\x00') || path.IsAbs(name) || filepath.IsAbs(name) {
		return "", false
	}
	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || path.IsAbs(cleaned) {
		return "", false
	}
	return cleaned, true
}

func ResolvePath(root, name string) (string, bool) {
	filename, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return "", false
	}
	relative, err := filepath.Rel(root, filename)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", false
	}
	return filename, true
}

// contextReader stops a large file read between chunks after
// its search is cancelled. Regular-file reads remain synchronous and cheap.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p[:min(len(p), 256<<10)])
}

// SearchableText returns a file's contents as the UTF-8 text the editor shows.
// ok is false for a binary file.
func SearchableText(data []byte) (text []byte, ok bool) {
	text, _ = textencoding.Decode(data)
	return text, bytes.IndexByte(text, 0) < 0
}

func readFile(ctx context.Context, filename string) ([]byte, bool) {
	if ctx.Err() != nil {
		return nil, false
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, false
	}
	defer file.Close()

	const limit int64 = MaxFileSize
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, false
	}
	reader := contextReader{ctx: ctx, r: file}
	var buf bytes.Buffer
	buf.Grow(int(info.Size()) + bytes.MinRead)
	_, err = buf.ReadFrom(io.LimitReader(reader, limit+1))
	data := buf.Bytes()
	if err != nil || int64(len(data)) > limit {
		return nil, false
	}
	return SearchableText(data)
}

// BinaryExtension names files that hold no text to find, so
// they are neither indexed nor read by a search.
func BinaryExtension(name string) bool {
	return binaryExtensions[strings.ToLower(filepath.Ext(name))]
}

var binaryExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".ico": true, ".webp": true, ".bmp": true,
	".tif": true, ".tiff": true, ".psd": true, ".heic": true, ".mp3": true, ".mp4": true, ".mov": true,
	".avi": true, ".mkv": true, ".wav": true, ".flac": true, ".ogg": true, ".zip": true, ".gz": true,
	".tgz": true, ".bz2": true, ".xz": true, ".7z": true, ".rar": true, ".jar": true, ".war": true,
	".class": true, ".o": true, ".a": true, ".so": true, ".dylib": true, ".dll": true, ".exe": true,
	".bin": true, ".pdf": true, ".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".eot": true,
	".wasm": true, ".pyc": true, ".sqlite": true, ".sqlite3": true, ".db": true, ".db3": true,
	".avif": true, ".jxl": true, ".jpe": true, ".svgz": true, ".m4a": true, ".m4v": true, ".webm": true,
	".aac": true, ".wma": true, ".wmv": true, ".flv": true, ".mpg": true, ".mpeg": true, ".iso": true,
	".dmg": true, ".img": true, ".tar": true, ".zst": true, ".lz": true, ".lzma": true, ".z": true,
	".cab": true, ".deb": true, ".rpm": true, ".apk": true, ".ipa": true, ".msi": true, ".lib": true,
	".obj": true, ".pdb": true, ".nupkg": true, ".ko": true, ".elf": true, ".dex": true, ".docx": true,
	".xlsx": true, ".pptx": true, ".odt": true, ".ods": true, ".epub": true, ".mdb": true, ".parquet": true,
	".npy": true, ".npz": true, ".pkl": true, ".pickle": true, ".h5": true, ".onnx": true, ".pt": true,
	".safetensors": true, ".ckpt": true, ".xcf": true, ".ai": true, ".sketch": true, ".fig": true,
}

// FirstRange returns the byte offsets of the first match on a line, or -1, -1. Unicode case folding can change UTF-8 byte lengths (for example,
// long s and s), so the legacy literal helper retains its source-rune mapping.
func FirstRange(line string, options Options) (int, int) {
	expression, err := options.RegularExpression()
	if err != nil {
		return -1, -1
	}
	start, end, ok := lineRange(line, options, expression)
	if !ok {
		return -1, -1
	}
	return start, end
}

func isASCII(value string) bool {
	for index := 0; index < len(value); index++ {
		if value[index] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func lowerASCII(value string) string {
	lowered := []byte(value)
	for index, char := range lowered {
		if char >= 'A' && char <= 'Z' {
			lowered[index] = char + ('a' - 'A')
		}
	}
	return string(lowered)
}

// foldText uses the same simple Unicode folding classes as
// strings.EqualFold without retaining a per-rune offset table.
func foldText(value string) string {
	var folded strings.Builder
	folded.Grow(len(value))
	for _, char := range value {
		folded.WriteRune(flitindex.FoldRune(char))
	}
	return folded.String()
}

func Snippet(line string, matchByte int) string {
	if len(line) <= maxText {
		return line
	}
	// Walk only the visible window, even on multi-megabyte minified lines.
	start, end := matchByte, matchByte
	count := 0
	back := func(n int) {
		for start > 0 && count < n {
			_, size := utf8.DecodeLastRuneInString(line[:start])
			start -= size
			count++
		}
	}
	back(maxText / 2)
	for end < len(line) && count < maxText {
		_, size := utf8.DecodeRuneInString(line[end:])
		end += size
		count++
	}
	back(maxText)
	snippet := line[start:end]
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(line) {
		snippet += "…"
	}
	return snippet
}

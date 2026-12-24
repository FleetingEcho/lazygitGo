package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/flitindex"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/textencoding"
	"github.com/egoist/mygo/ui/editor"
)

const (
	workspaceSearchMaxFileSize     = 8 << 20
	workspaceSearchMaxText         = 240
	workspaceSearchMaxArgumentSize = 16 << 10
)

type workspaceSearchMatch struct {
	diff   *editorPatchMatch
	large  *largeLocation
	Path   string
	Line   int
	Column int
	Text   string
}

type workspaceSearchBackend uint8

const (
	workspaceSearchBackendNone workspaceSearchBackend = iota
	workspaceSearchBackendGo
	workspaceSearchBackendRipgrep
	workspaceSearchBackendFlit
)

var workspaceSearchReadFile = readWorkspaceSearchFile

// Scoped searches can opt into generated files by naming a path or glob.
// Discover those files separately from the Git-filtered Explorer and index.
func scopedCodeSearchPaths(ctx context.Context, root string, paths []string, options workspaceSearchOptions, client remoteWorkspaceClient) []string {
	if options.File == "" && options.Folder == "" && len(workspaceSearchGlobs(options.Include)) == 0 {
		return paths
	}
	args := []string{"ls-files", "-z", "--others", "--ignored", "--exclude-standard"}
	var output []byte
	var err error
	if client == nil {
		command := repository.GitCommand(ctx, root, args...)
		output, err = command.Output()
	} else {
		result, runErr := client.Run(ctx, root, "git", args...)
		output, err = result.Output, runErr
	}
	if err != nil {
		return paths
	}
	seen := make(map[string]bool, len(paths))
	for _, name := range paths {
		seen[name] = true
	}
	for name := range strings.SplitSeq(string(output), "\x00") {
		if ctx.Err() != nil {
			return paths
		}
		if validCodeRelativePath(name) && !seen[name] && options.pathIncluded(name) {
			paths = append(paths, name)
			seen[name] = true
		}
	}
	return paths
}

// searchWorkspaceFiles searches paths in their supplied order. An explicitly
// built Flit index supplies fresh candidate files when available; ripgrep and
// the Go scanner retain cold-search and no-index behavior.
// codeSearchRequiresIndex is false only in editor tests, which read files directly.
var codeSearchRequiresIndex = true

func searchWorkspaceFiles(ctx context.Context, root string, paths []string, query string, caseSensitive bool, limit int) []workspaceSearchMatch {
	matches, _, _ := searchWorkspaceFilesWithOptions(ctx, root, paths, workspaceSearchOptions{
		Query: query, CaseSensitive: caseSensitive,
	}, limit)
	return matches
}

func searchWorkspaceFilesWithOptions(ctx context.Context, root string, paths []string, options workspaceSearchOptions, limit int) ([]workspaceSearchMatch, workspaceSearchBackend, error) {
	if options.Query == "" || limit <= 0 || ctx.Err() != nil {
		return nil, workspaceSearchBackendNone, nil
	}
	if _, err := options.regularExpression(); err != nil {
		return nil, workspaceSearchBackendNone, err
	}
	if options.IndexDirectory != "" {
		matches, err := searchWorkspaceFilesIndexed(ctx, root, paths, options, limit)
		return matches, workspaceSearchBackendFlit, err
	}
	// No index directory means the caller named the exact files to read: a
	// comparison against main or a scope the index does not cover.
	matches, err := searchWorkspaceFilesGoWithOptions(ctx, root, paths, options, limit)
	return matches, workspaceSearchBackendGo, err
}

func searchWorkspaceFilesGo(ctx context.Context, root string, paths []string, query string, caseSensitive bool, limit int) []workspaceSearchMatch {
	matches, _ := searchWorkspaceFilesGoWithOptions(ctx, root, paths, workspaceSearchOptions{
		Query: query, CaseSensitive: caseSensitive,
	}, limit)
	return matches
}

func searchWorkspaceFilesGoWithOptions(ctx context.Context, root string, paths []string, options workspaceSearchOptions, limit int) ([]workspaceSearchMatch, error) {
	if options.Query == "" || limit <= 0 || ctx.Err() != nil {
		return nil, nil
	}
	expression, err := options.regularExpression()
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
	scanner := newWorkspaceFileScanner(resolvedRoot, options, expression)

	// Files are scanned in parallel batches whose results are joined in path
	// order, so the first matches are the same as a sequential scan finds and
	// the scan stops soon after the limit is reached.
	workers := min(runtime.GOMAXPROCS(0), 8)
	batchSize := workers * 4
	inWSL := isWSLSearchRoot(resolvedRoot)
	if inWSL {
		// Each batch is one command there; make it worth starting.
		batchSize = 256
	}
	pending := make([]string, 0, batchSize)
	var matches []workspaceSearchMatch
	var preview func([]workspaceSearchMatch)
	if options.rank != nil && options.rank.streaming {
		preview = options.rank.preview
	}
	var failed error
	flush := func() bool {
		// Bound time to first paint even for a file with millions of hits.
		scanLimit := limit - len(matches)
		if preview != nil {
			scanLimit = codeSearchPageSize + 1
		}
		if inWSL {
			// On failure each file is still read through the share.
			scanner.prefetched, _ = wslSearchRead(ctx, resolvedRoot, pending)
		}
		results := make([][]workspaceSearchMatch, len(pending))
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
			if total > codeSearchPageSize {
				page := make([]workspaceSearchMatch, 0, codeSearchPageSize)
				page = append(page, matches...)
				for _, found := range results {
					page = append(page, found[:min(len(found), codeSearchPageSize-len(page))]...)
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
		if !options.pathIncluded(candidate) {
			continue
		}
		cleaned, ok := cleanWorkspaceSearchPath(candidate)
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

// workspaceFileScanner finds the matches in single files for the built-in
// search. It is safe for concurrent use.
type workspaceFileScanner struct {
	root       string
	resolver   *searchPathResolver // one search's, so it never goes stale
	options    workspaceSearchOptions
	expression *regexp.Regexp
	// needles is text of which every matching line contains at least one. It is
	// folded, and compared with folded text, unless exact is set.
	needles []string
	exact   bool
	pool    sync.Pool
	// prefetched holds the current batch of a workspace inside WSL.
	prefetched map[string][]byte
}

func newWorkspaceFileScanner(root string, options workspaceSearchOptions, expression *regexp.Regexp) *workspaceFileScanner {
	scanner := &workspaceFileScanner{root: root, resolver: newSearchPathResolver(root), options: options, expression: expression}
	scanner.needles, scanner.exact = searchLineNeedles(options)
	return scanner
}

// searchLineNeedles returns text of which every line that matches contains at
// least one, or nil when a line could match without any.
func searchLineNeedles(options workspaceSearchOptions) (needles []string, exact bool) {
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
		if !workspaceSearchASCII(needle) ||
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
func (s *workspaceFileScanner) scan(ctx context.Context, cleaned string, limit int) []workspaceSearchMatch {
	if limit <= 0 || workspaceSearchBinaryExtension(cleaned) {
		return nil
	}
	data, ok := s.prefetched[cleaned]
	if s.prefetched == nil {
		var filename string
		if filename, _, ok = s.resolver.resolve(cleaned); ok {
			data, ok = workspaceSearchReadFile(ctx, filename)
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
	var matches []workspaceSearchMatch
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
		visitWorkspaceMatches(ctx, line, s.options, s.expression, limit-len(matches), func(column, end int, groups []int) {
			matches = append(matches, workspaceSearchMatch{Path: cleaned, Line: lineIndex, Column: column + 1, Text: workspaceSearchSnippet(line, column)})
		})
		if len(matches) == limit {
			break
		}
	}
	return matches
}

// Ripgrep encodes valid UTF-8 as text and arbitrary file names or contents as
// base64. Decoding into []byte handles the latter without a custom parser.
type workspaceSearchEncodedText struct {
	Text  string `json:"text"`
	Bytes []byte `json:"bytes"`
}

func (t workspaceSearchEncodedText) String() string {
	if t.Text != "" {
		return t.Text
	}
	return string(t.Bytes)
}

type workspaceSearchRipgrepMessage struct {
	Type string `json:"type"`
	Data struct {
		Path         workspaceSearchEncodedText `json:"path"`
		Lines        workspaceSearchEncodedText `json:"lines"`
		LineNumber   int                        `json:"line_number"`
		BinaryOffset *int64                     `json:"binary_offset"`
		Submatches   []struct {
			Start int `json:"start"`
		} `json:"submatches"`
	} `json:"data"`
}

func workspaceSearchRipgrepArguments(options workspaceSearchOptions, limit int, filenames []string) []string {
	caseOption := "--ignore-case"
	if options.CaseSensitive {
		caseOption = "--case-sensitive"
	}
	arguments := []string{"--no-config", "--json", "--threads", "1", caseOption}
	if options.WholeWord {
		arguments = append(arguments, "--word-regexp")
	}
	if !options.RegularExpr {
		arguments = append(arguments, "--fixed-strings")
	}
	arguments = append(arguments,
		"--max-count", strconv.Itoa(limit), "--max-filesize", strconv.Itoa(workspaceSearchMaxFileSize),
		"--encoding", "none", "--no-messages", "--regexp", options.Query, "--",
	)
	return append(arguments, filenames...)
}

func workspaceSearchArgumentSize(arguments []string) int {
	size := 0
	for _, argument := range arguments {
		size += len(argument) + 1
	}
	return size
}

func cleanWorkspaceSearchPath(name string) (string, bool) {
	if name == "" || strings.ContainsRune(name, '\x00') || path.IsAbs(name) || filepath.IsAbs(name) {
		return "", false
	}
	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || path.IsAbs(cleaned) {
		return "", false
	}
	return cleaned, true
}

func resolveWorkspaceSearchPath(root, name string) (string, bool) {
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

// workspaceSearchContextReader stops a large file read between chunks after
// its search is cancelled. Regular-file reads remain synchronous and cheap.
type workspaceSearchContextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r workspaceSearchContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p[:min(len(p), 256<<10)])
}

// searchableText returns a file's contents as the UTF-8 text the editor shows.
// ok is false for a binary file.
func searchableText(data []byte) (text []byte, ok bool) {
	text, _ = textencoding.Decode(data)
	return text, bytes.IndexByte(text, 0) < 0
}

func readWorkspaceSearchFile(ctx context.Context, filename string) ([]byte, bool) {
	if ctx.Err() != nil {
		return nil, false
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, false
	}
	defer file.Close()

	const limit int64 = workspaceSearchMaxFileSize
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, false
	}
	reader := workspaceSearchContextReader{ctx: ctx, r: file}
	var buf bytes.Buffer
	buf.Grow(int(info.Size()) + bytes.MinRead)
	_, err = buf.ReadFrom(io.LimitReader(reader, limit+1))
	data := buf.Bytes()
	if err != nil || int64(len(data)) > limit {
		return nil, false
	}
	return searchableText(data)
}

// workspaceSearchBinaryExtension names files that hold no text to find, so
// they are neither indexed nor read by a search.
func workspaceSearchBinaryExtension(name string) bool {
	return workspaceSearchBinaryExtensions[strings.ToLower(filepath.Ext(name))]
}

var workspaceSearchBinaryExtensions = map[string]bool{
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

// workspaceSearchRange returns byte offsets for the source text that produced
// the match. Unicode case folding can change UTF-8 byte lengths (for example,
// long s and s), so the legacy literal helper retains its source-rune mapping.
func workspaceSearchRange(line, query string, caseSensitive bool) (int, int) {
	return workspaceSearchRangeWithOptions(line, workspaceSearchOptions{Query: query, CaseSensitive: caseSensitive})
}

func workspaceSearchRangeWithOptions(line string, options workspaceSearchOptions) (int, int) {
	expression, err := options.regularExpression()
	if err != nil {
		return -1, -1
	}
	start, end, ok := workspaceSearchLineRange(line, options, expression)
	if !ok {
		return -1, -1
	}
	return start, end
}

func workspaceSearchASCII(value string) bool {
	for index := 0; index < len(value); index++ {
		if value[index] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func lowerWorkspaceSearchASCII(value string) string {
	lowered := []byte(value)
	for index, char := range lowered {
		if char >= 'A' && char <= 'Z' {
			lowered[index] = char + ('a' - 'A')
		}
	}
	return string(lowered)
}

// foldWorkspaceSearchText uses the same simple Unicode folding classes as
// strings.EqualFold without retaining a per-rune offset table.
func foldWorkspaceSearchText(value string) string {
	var folded strings.Builder
	folded.Grow(len(value))
	for _, char := range value {
		folded.WriteRune(flitindex.FoldRune(char))
	}
	return folded.String()
}

func workspaceSearchSnippet(line string, matchByte int) string {
	if len(line) <= workspaceSearchMaxText {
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
	back(workspaceSearchMaxText / 2)
	for end < len(line) && count < workspaceSearchMaxText {
		_, size := utf8.DecodeRuneInString(line[end:])
		end += size
		count++
	}
	back(workspaceSearchMaxText)
	snippet := line[start:end]
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(line) {
		snippet += "…"
	}
	return snippet
}

// codeSearchRow is either a collapsible file heading (match == -1) or one
// match within that file, so the virtualized list can retain keyboard support.
type codeSearchRow struct {
	path    string
	match   int
	matches int
}

func (r codeSearchRow) isFile() bool { return r.match < 0 }

// buildCodeSearchRows is the allocation-heavy search projection. It is pure
// so a completed search worker can build even a very large result set before
// publishing one immutable slice to the UI thread.
func buildCodeSearchRows(matches []workspaceSearchMatch, collapsed map[string]bool) []codeSearchRow {
	var rows []codeSearchRow
	for first := 0; first < len(matches); {
		path := matches[first].Path
		end := first + 1
		for end < len(matches) && matches[end].Path == path {
			end++
		}
		rows = append(rows, codeSearchRow{path: path, match: -1, matches: end - first})
		if !collapsed[path] {
			for match := first; match < end; match++ {
				rows = append(rows, codeSearchRow{path: path, match: match})
			}
		}
		first = end
	}
	return rows
}

// rebuildCodeSearchRows groups consecutive results from the same sorted file.
// The selected match is kept where possible; collapsing its file selects the
// file heading rather than leaving the list pointing at a hidden result.
func (a *app) rebuildCodeSearchRows() {
	selectedFile := ""
	if a.code.searchSelectedRow >= 0 && a.code.searchSelectedRow < len(a.code.searchRows) {
		row := a.code.searchRows[a.code.searchSelectedRow]
		if row.isFile() {
			selectedFile = row.path
		}
	}
	a.code.searchRows = buildCodeSearchRows(a.code.searchResults, a.code.searchCollapsed)
	a.syncCodeSearchSelection(selectedFile)
}

func (a *app) syncCodeSearchSelection(selectedFile string) {
	if len(a.code.searchRows) == 0 {
		a.code.searchSelected, a.code.searchSelectedRow = -1, -1
		return
	}
	if a.code.searchSelected < 0 || a.code.searchSelected >= len(a.code.searchResults) {
		a.code.searchSelected = 0
	}
	a.code.searchSelectedRow = -1
	for row, item := range a.code.searchRows {
		if selectedFile != "" && item.isFile() && item.path == selectedFile {
			a.code.searchSelectedRow = row
			break
		}
		if selectedFile == "" && item.match == a.code.searchSelected {
			a.code.searchSelectedRow = row
			break
		}
	}
	if a.code.searchSelectedRow < 0 {
		path := a.code.searchResults[a.code.searchSelected].Path
		for row, item := range a.code.searchRows {
			if item.isFile() && item.path == path {
				a.code.searchSelectedRow = row
				break
			}
		}
	}
}

func (a *app) selectCodeSearchRow(row int) {
	if row < 0 || row >= len(a.code.searchRows) {
		return
	}
	a.code.searchInteracted = true
	a.code.searchSelectedRow = row
	if match := a.code.searchRows[row].match; match >= 0 {
		a.code.searchSelected = match
	}
}

func (a *app) toggleCodeSearchFile(path string) {
	a.code.searchInteracted = true
	if a.code.searchCollapsed == nil {
		a.code.searchCollapsed = make(map[string]bool)
	}
	a.code.searchCollapsed[path] = !a.code.searchCollapsed[path]
	a.code.searchCollapsedSeq++
	a.rebuildCodeSearchRows()
}

func (a *app) revealCodeSearchMatch(match int) {
	a.code.searchInteracted = true
	if match < 0 || match >= len(a.code.searchResults) {
		return
	}
	if a.code.searchCollapsed[a.code.searchResults[match].Path] {
		a.code.searchCollapsedSeq++
	}
	delete(a.code.searchCollapsed, a.code.searchResults[match].Path)
	a.code.searchSelected = match
	a.code.searchSelectedRow = -1
	a.rebuildCodeSearchRows()
	for row, item := range a.code.searchRows {
		if item.match == match {
			a.code.searchSelectedRow = row
			a.code.searchList.ScrollIntoView(row)
			return
		}
	}
}

// codeSearchQueryChanged debounces reactive searches. Clearing the field is
// immediate: it cancels stale work, old results, and option highlights at once.
func (a *app) codeSearchQueryChanged() {
	if strings.TrimSpace(a.code.searchQuery) == "" {
		a.beginCodeSearch()
		return
	}
	// Every edit retires the previous search immediately. Only the replacement
	// search is debounced; an old spinner or result callback must not survive
	// while the user is typing a different query.
	if a.code.searchCancel != nil {
		a.code.searchCancel()
		a.code.searchCancel = nil
	}
	a.code.searchToken++
	a.code.searchRunning = false
	a.code.searchLoadingMore = false
	a.code.searchHasMore = false
	a.code.searchAfterFiles = false
	a.code.searchDebounceSeq++
	sequence := a.code.searchDebounceSeq
	scheduleCodeSearch(codeSearchDebounceDelay, func() {
		a.updateChanged(func() bool {
			if sequence != a.code.searchDebounceSeq {
				return false
			}
			a.beginCodeSearch()
			return a.workspaceTab == sectionCode
		})
	})
}

func (a *app) beginCodeSearch() {
	a.code.searchIndexWanted = true
	// A live index includes pending writes in its candidate snapshot.
	a.ensureCodeSearchIndex()
	a.code.searchHasMore = false
	a.code.searchLoadingMore = false
	a.startCodeSearch(codeSearchPageSize, false)
}

func (a *app) startCodeSearch(limit int, loadingMore bool) {
	a.code.searchDebounceSeq++
	rechecked := a.code.searchRechecking
	a.code.searchRechecking = false
	query := strings.TrimSpace(a.code.searchQuery)
	tagging := a.code.scope == scopeTags
	if a.code.filesLoading && (query != "" || tagging) {
		a.code.searchAfterFiles = true
		return
	}
	a.code.searchAfterFiles = false
	if a.code.searchCancel != nil {
		a.code.searchCancel()
		a.code.searchCancel = nil
	}
	a.code.searchToken++
	token := a.code.searchToken
	a.code.searchSubmitted = query
	folder, validFolder := normalizedCodeSearchFolder(a.code.searchFolder)
	if !validFolder {
		a.code.searchError = tr("Search folder must stay inside the repository")
		a.code.searchSubmittedOptions = workspaceSearchOptions{}
		a.code.searchResults, a.code.searchRows = nil, nil
		a.code.searchBackend = workspaceSearchBackendNone
		a.code.searchRunning = false
		a.code.searchLoadingMore = false
		a.code.searchHasMore = false
		return
	}
	a.code.searchFolder = folder
	a.code.searchFolderDraft = folder
	if a.code.searchScopeFolder != "" && a.code.searchInclude != a.code.searchScopeFolder {
		a.code.searchScopeFolder = ""
	}
	if a.code.searchScopeFile != "" && a.code.searchInclude != a.code.searchScopeFile {
		a.code.searchScopeFile = ""
	}
	searchScopeFolder := a.code.searchScopeFolder
	if searchScopeFolder == "" {
		searchScopeFolder = folder
	}
	a.code.searchSubmittedOptions = workspaceSearchOptions{
		Query:               query,
		CaseSensitive:       a.code.searchCaseSensitive,
		WholeWord:           a.code.searchWholeWord,
		RegularExpr:         a.code.searchRegularExpr,
		IndexDirectory:      a.codeSearchIndexDirectory(),
		Include:             a.code.searchInclude,
		Exclude:             a.code.searchExclude,
		Folder:              searchScopeFolder,
		File:                a.code.searchScopeFile,
		ExcludedDirectories: a.searchExclusions(),
	}
	if tagging {
		a.code.searchSubmittedOptions = codeTagSearchOptions(a.code.searchSubmittedOptions, a.code.searchTag)
	}
	a.code.searchError = ""
	a.code.searchNotice = ""
	if !loadingMore {
		a.code.searchResults, a.code.searchRows = nil, nil
		a.code.searchBackend = workspaceSearchBackendNone
		if a.code.searchCollapsed != nil {
			a.code.searchCollapsedSeq++
		}
		a.code.searchCollapsed = nil
		a.code.searchSelected, a.code.searchSelectedRow = -1, -1
	}
	a.code.searchVersions = nil
	a.code.searchBuffersOnly = false
	if query == "" && !tagging {
		if query == "" {
			a.code.searchCaseSensitive = false
			a.code.searchWholeWord = false
			a.code.searchRegularExpr = false
			a.code.searchInclude, a.code.searchExclude = "", ""
			a.code.searchScopeFolder, a.code.searchScopeFile = "", ""
			a.code.searchFiltersOpen = false
			// The already captured empty options remain the single source of
			// truth for highlighting; no cleared option can leak into a later run.
			a.code.searchSubmittedOptions = workspaceSearchOptions{}
		}
		a.code.searchRunning = false
		a.code.searchLoadingMore = false
		a.code.searchHasMore = false
		return
	}
	root := a.snapshot.Root
	var paths []string
	options := a.code.searchSubmittedOptions
	options.live = a.code.searchIndex.live
	options.rank = a.searchRanking()
	buffers := a.captureSearchBuffers(options)
	var bufferMatches []workspaceSearchMatch
	if !loadingMore {
		a.code.searchInteracted = false
	}
	scope := a.code.scope
	var files []repository.File
	reader, _ := a.session.(editorDiffReader)
	compare, _ := a.session.(editorCompareReader)
	if scope == scopeWorkspace || scope == scopeTags {
		paths = append(paths, a.code.files...)
	} else if scope == scopeMain {
		options.IndexDirectory = ""
	} else {
		files = a.scopedEditorFiles(scope)
		for _, f := range files {
			paths = append(paths, f.Path)
		}
		options.IndexDirectory = ""
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.code.searchCancel = cancel
	a.code.searchRunning = true
	a.code.searchLoadingMore = loadingMore
	remote := a.location.IsRemote()
	var remoteClient remoteWorkspaceClient
	var remoteErr error
	if remote {
		remoteClient, remoteErr = a.remoteWorkspaceClient()
	}
	indexReady := a.codeSearchIndexDirectory() != ""
	var remoteIndex *remoteSearchIndex
	if remote && a.code.searchIndex.status == codeSearchIndexReady && (scope == scopeWorkspace || scope == scopeTags) {
		remoteIndex = a.code.searchIndex.remote
	}
	// An SSH workspace waits for its index like a local one: without it a
	// search would read every file over the connection.
	if remote {
		indexReady = !codeSearchIndexingSupported() || a.code.searchIndex.status == codeSearchIndexReady
	}
	buffersOnly := root == "" || (codeSearchRequiresIndex && !indexReady && (scope == scopeWorkspace || scope == scopeTags))
	a.code.searchBuffersOnly = buffersOnly
	collapsed := maps.Clone(a.code.searchCollapsed)
	collapsedRevision := a.code.searchCollapsedSeq
	if !loadingMore && options.live != nil && options.IndexDirectory != "" {
		options.rank.preview = func(page []workspaceSearchMatch) {
			if len(bufferMatches) > 0 {
				n := min(len(bufferMatches), codeSearchPageSize)
				page = append(append([]workspaceSearchMatch(nil), bufferMatches[:n]...), page[:min(len(page), codeSearchPageSize-n)]...)
			}
			page = rankWorkspaceSearchMatches(page, options)
			rows := buildCodeSearchRows(page, collapsed)
			a.updateChanged(func() bool {
				if token != a.code.searchToken || !a.code.searchRunning || ctx.Err() != nil {
					return false
				}
				a.code.searchResults = page
				a.code.searchRows = rows
				a.code.searchBackend = workspaceSearchBackendFlit
				a.code.searchLoadingMore = true
				a.code.searchHasMore = true
				a.code.searchSelected = 0
				a.syncCodeSearchSelection("")
				return a.workspaceTab == sectionCode
			})
		}
	}
	go func() {
		defer a.recoverBackground()
		var matches []workspaceSearchMatch
		var backend workspaceSearchBackend
		var err error
		rebuildRemote := false
		if scope == scopeMain && !buffersOnly {
			paths, err = editorMainPaths(ctx, compare)
		}
		buffers.selectScope(paths, scope)
		if err == nil {
			bufferMatches, err = buffers.search(ctx, options)
		}
		if err == nil && buffersOnly && len(buffers) == 0 && root != "" {
			err = errCodeSearchIndexRequired
		}
		if err == nil && !buffersOnly {
			if scope >= scopeAdded {
				matches, err = searchEditorDiff(ctx, reader, files, scope, options, limit)
			} else if remote {
				err = remoteErr
				if err == nil {
					if scope == scopeWorkspace || scope == scopeTags {
						paths = scopedCodeSearchPaths(ctx, root, paths, options, remoteClient)
					}
					disk, narrowed := buffers.diskPaths(paths), false
					if remoteIndex != nil && !options.PreferNative {
						disk, narrowed, rebuildRemote = remoteIndex.narrow(ctx, remoteClient, root, disk, options)
					}
					if rebuildRemote {
						// Too much changed, as after switching branches: wait for
						// the new index instead of reading every file.
						buffersOnly, err = true, errCodeSearchIndexRequired
					} else {
						// The host's own search reads only UTF-8.
						var encoded []string
						if remoteIndex != nil {
							disk, encoded = remoteIndex.splitEncoded(disk)
						}
						matches, backend, err = searchRemoteWorkspaceFiles(ctx, remoteClient, root, disk, options, limit)
						if err == nil && len(encoded) > 0 && len(matches) < limit {
							var more []workspaceSearchMatch
							more, err = searchRemoteWorkspaceFilesystem(ctx, remoteClient, root, encoded, options, limit-len(matches))
							matches = append(matches, more...)
						}
					}
					if narrowed {
						backend = workspaceSearchBackendFlit
					}
				}
			} else {
				listed := len(paths)
				if scope == scopeWorkspace || scope == scopeTags {
					paths = scopedCodeSearchPaths(ctx, root, paths, options, nil)
				}
				if len(paths) != listed && options.live == nil {
					// A live index also handles explicitly scoped, ignored files.
					options.IndexDirectory = ""
				}
				if err == nil {
					matches, backend, err = runCodeSearch(ctx, root, buffers.diskPaths(paths), options, limit)
				}
			}
		}
		more := !options.rank.streaming && err == nil && len(matches) == limit
		if errors.Is(err, errCodeSearchIndexRequired) && len(buffers) > 0 {
			buffersOnly = true
			err = nil
			matches = nil
		}
		matches = append(matches, bufferMatches...)
		var rows []codeSearchRow
		if ctx.Err() == nil {
			matches = rankWorkspaceSearchMatches(matches, options)
			rows = buildCodeSearchRows(matches, collapsed)
		}
		a.updateChanged(func() bool {
			if token != a.code.searchToken || ctx.Err() != nil {
				return false
			}
			a.code.searchRunning = false
			a.code.searchLoadingMore = false
			a.code.searchCancel = nil
			if rebuildRemote {
				a.rebuildRemoteSearchIndex()
			}
			if options.live != nil && options.IndexDirectory != "" && err == nil && !rechecked {
				options.live.requestVerify()
			}
			a.code.searchError = safeError(err)
			a.code.searchNotice = ""
			a.code.searchBuffersOnly = buffersOnly
			if options.rank.largeTruncated {
				a.code.searchNotice = tr("Showing the first 10,000 large-file matches. Narrow the search to see others.")
			} else if slices.ContainsFunc(matches, func(m workspaceSearchMatch) bool { return m.large != nil }) {
				a.code.searchNotice = tr("Large files are read-only. Replace All skips them.")
			} else if buffersOnly && err == nil {
				a.code.searchNotice = tr("Searching unsaved tabs only. Workspace search is unavailable.")
			} else if errors.Is(err, errCodeSearchIndexRequired) {
				a.code.searchError = ""
				a.code.searchNotice = a.codeSearchIndexNotice()
			}
			if options.rank.largeExcluded {
				a.code.searchNotice = strings.TrimSpace(a.code.searchNotice + " " + tr("Some large files exceed the search limits. Check Settings → Cache."))
			}
			if a.code.searchInteracted && a.code.searchSelected >= 0 && a.code.searchSelected < len(a.code.searchResults) {
				// Global ranking may move a file between the first paint and completion.
				selected := a.code.searchResults[a.code.searchSelected]
				for i := range matches {
					m := &matches[i]
					if m.Path == selected.Path && m.Line == selected.Line && m.Column == selected.Column {
						a.code.searchSelected = i
						break
					}
				}
			} else if !loadingMore {
				a.code.searchSelected = 0
			}
			a.code.searchResults = matches
			a.code.searchBackend = backend
			a.code.searchHasMore = more
			selectedFile := ""
			if a.code.searchSelectedRow >= 0 && a.code.searchSelectedRow < len(a.code.searchRows) &&
				a.code.searchRows[a.code.searchSelectedRow].isFile() {
				selectedFile = a.code.searchRows[a.code.searchSelectedRow].path
			}
			if collapsedRevision != a.code.searchCollapsedSeq {
				// The user folded a file while this read was running. Preserve
				// that newer UI action rather than repainting the worker's stale
				// snapshot with the opposite expansion state.
				rows = buildCodeSearchRows(matches, a.code.searchCollapsed)
			}
			a.code.searchRows = rows
			a.syncCodeSearchSelection(selectedFile)
			if !loadingMore && a.code.searchHasMore {
				// Backends without streaming complete the query in one
				// second scan. Repeatedly enlarging a cap would rescan every
				// earlier match once per page and leave the count incomplete
				// until the user reached the end of the result list.
				a.startCodeSearch(codeSearchAllResults, true)
			}
			return a.workspaceTab == sectionCode
		})
	}()
}

func (a *app) openCodeSearchMatch(match workspaceSearchMatch) {
	a.openCodeSearchMatchMode(match, false)
}

func (a *app) openCodeSearchMatchMode(match workspaceSearchMatch, pinned bool) {
	a.code.largePreviewToken++
	if match.large != nil {
		a.previewLargeSearchMatch(match)
		return
	}
	if hit := match.diff; hit != nil {
		state := &editor.DiffState{}
		state.SetPatch(*hit.patch)
		state.GoToHunk(hit.hunk)
		a.code.comparison = &editorComparison{title: hit.kind + " · " + match.Path + " " + hit.sign + fmt.Sprint(match.Line), state: state}
		return
	}
	if v, ok := a.code.searchVersions[match.Path]; ok && !v.current(a.code.documents[match.Path]) {
		a.beginCodeSearch()
		return
	}
	if isScratchCodePath(match.Path) && a.code.documents[match.Path] == nil {
		return
	}
	if !pinned && a.previewCodeSearchReplacement(match.Path) {
		return
	}
	if isScratchCodePath(match.Path) {
		d := a.code.documents[match.Path]
		a.openCodeDocumentLocation(match.Path, d.diskPath, d.readOnly, match.Line, match.Column-1, true)
	} else {
		a.openCodeLocationMode(match.Path, match.Line, match.Column-1, pinned)
	}
	document := a.code.documents[match.Path]
	if document == nil {
		return
	}
	// Keep the submitted options with the pending location: asynchronous file
	// loading must select this result even if another search starts meanwhile.
	document.pendingLine = match.Line
	document.pendingColumn = max(0, match.Column-1)
	document.pendingUTF16 = false
	document.pendingSelection = true
	document.pendingSearchOptions = a.code.searchSubmittedOptions
	a.revealCodeLine(document)
}

func (a *app) navigateCodeSearch(direction int) {
	match, ok := wrappedSearchRow(a.code.searchSelected, len(a.code.searchResults), direction)
	if !ok {
		return
	}
	a.revealCodeSearchMatch(match)
	a.openCodeSearchMatch(a.code.searchResults[match])
}

// codeSearchReplacePreviewMaxBytes keeps a click from planning a replacement
// across a huge file on the interface thread.
const codeSearchReplacePreviewMaxBytes = 4 << 20

// previewCodeSearchReplacement opens a diff of one file as Replace All would
// leave it, while the replace field is open. A double click still opens the
// file. It reports false when there is nothing to preview, so the click opens
// the file as usual.
func (a *app) previewCodeSearchReplacement(name string) bool {
	if !a.code.searchReplaceOpen || a.code.scope.readOnlySearch() || (a.location.IsRemote() || a.snapshot.Root == "") && !codeDocumentModified(a.code.documents[name]) {
		return false
	}
	options := a.code.searchSubmittedOptions
	if options.Query == "" {
		return false
	}
	var content string
	if document := a.code.documents[name]; document != nil && document.state != nil && document.state.Buffer != nil {
		content = document.state.Buffer.String()
	} else {
		data, err := readWorkingFile(a.workingFilePath(name))
		if err != nil {
			return false
		}
		text, _ := textencoding.Decode(data)
		content = string(text)
	}
	if len(content) > codeSearchReplacePreviewMaxBytes || strings.IndexByte(content, 0) >= 0 {
		return false
	}
	plan, err := planWorkspaceSearchReplacement(content, options, a.code.searchReplaceQuery, a.code.searchPreserveCase)
	if err != nil || plan.count == 0 {
		return false
	}
	a.compareEditorText(codePathLabel(name)+" ("+tr("Replace Preview")+")", content, plan.text)
	return true
}

// codeSearchIndexNotice says why search cannot run yet and what happens next.
func (a *app) codeSearchIndexNotice() string {
	state := a.code.searchIndex
	switch {
	case a.codeSearchIndexStopped():
		return tr("Indexing is stopped, so search is unavailable. Click the index button to start it.")
	case state.status == codeSearchIndexUnavailable:
		return tr("This repository is over the index size limit, so it cannot be searched. You can raise the limit in Settings → Cache.")
	case state.busy || state.status == codeSearchIndexChecking || state.status == codeSearchIndexStale || state.requested:
		return tr("Building the code search index. Your search will run as soon as it is ready.")
	}
	return tr("This repository is not indexed yet. Click the index button to build it; your search will then run.")
}

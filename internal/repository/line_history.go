package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// LineHistoryLimit bounds how many commits a line history reads.
const LineHistoryLimit = 100

// ErrLinesNotCommitted says every chosen line is new in the working tree, so
// no commit has touched it yet.
var ErrLinesNotCommitted = errors.New("these lines are not committed yet")

// ErrLinesGone says the chosen lines have no counterpart on the branch searched:
// the branch removed them, or the file.
var ErrLinesGone = errors.New("these lines no longer exist on that branch")

// ErrLinesAddedLocally says the chosen lines were added after the branch
// searched split from this one, so that branch cannot have changed them.
var ErrLinesAddedLocally = errors.New("these lines were added after the branches split")

// ErrNoCommonBase says the branch searched shares no history with HEAD.
var ErrNoCommonBase = errors.New("that branch shares no history with this one")

// LineChange is one commit that changed a range of lines, with its change to
// those lines alone.
type LineChange struct {
	Commit Commit
	// Patch is the diff Git reports for the range in this commit.
	Patch string
	// Body is the commit message after its subject.
	Body string
}

// LineHistorySession follows a range of lines back through the history.
type LineHistorySession interface {
	// LineHistory takes the first and last line, counted from 1, as they are in
	// the file in the working tree. publish, when set, gets the changes found so
	// far while Git is still walking older history.
	LineHistory(ctx context.Context, path string, first, last int, publish func([]LineChange)) ([]LineChange, error)
}

// LineHistoryPagedSession reads the history a page at a time: skip is how many
// of the newest commits a first read already gave, and a read returns the next
// LineHistoryLimit after them. ref is as for LineHistoryOn, empty for HEAD.
// For another branch, sinceSplit keeps to what it did after it split from HEAD;
// without it the branch's whole history of the lines is read.
type LineHistoryPagedSession interface {
	LineHistoryFrom(ctx context.Context, path string, first, last int, ref string, skip int, sinceSplit bool, publish func([]LineChange)) ([]LineChange, error)
}

// LineHistoryOnSession follows a range of lines onto another branch: the
// commits there that changed them since it split from HEAD.
type LineHistoryOnSession interface {
	// LineHistoryOn is LineHistory for ref. The lines are carried back to the
	// commit where HEAD and ref split, and on to ref's copy of the file. It
	// changes no ref, HEAD, index or file. An empty ref or HEAD reads HEAD's own
	// history.
	LineHistoryOn(ctx context.Context, path string, first, last int, ref string, publish func([]LineChange)) ([]LineChange, error)
}

// LineHistoryOn implements LineHistoryOnSession.
func (s *gitSession) LineHistoryOn(ctx context.Context, path string, first, last int, ref string, publish func([]LineChange)) ([]LineChange, error) {
	return s.LineHistoryFrom(ctx, path, first, last, ref, 0, true, publish)
}

// LineHistoryFrom implements LineHistoryPagedSession.
func (s *gitSession) LineHistoryFrom(ctx context.Context, path string, first, last int, ref string, skip int, sinceSplit bool, publish func([]LineChange)) ([]LineChange, error) {
	ref = strings.TrimSpace(ref)
	head := "HEAD"
	if s.jj.enabled() {
		// HEAD in a colocated repo normally points at @'s first parent.
		// Resolve both ends against the operation that supplied the range.
		if ref == "" || ref == "HEAD" {
			ref = "@"
		}
		from, to, native, err := s.jjCompareRevisions(ctx, "@", ref)
		if err != nil {
			return nil, err
		}
		if native {
			return nil, ErrJJLineConflict
		}
		head = from
		if ref == "@" {
			ref = ""
		} else {
			ref = to
		}
	}
	changes, err := s.lineHistoryFromAt(ctx, path, first, last, head, ref, skip, sinceSplit, publish)
	if err != nil || !s.jj.enabled() || len(changes) == 0 {
		return changes, err
	}
	ids := make([]string, 0, len(changes))
	for _, change := range changes {
		ids = append(ids, jjIDRevset(change.Commit.Hash))
	}
	entries, err := s.jjLog(ctx, strings.Join(ids, " | "), len(ids))
	if err != nil {
		return nil, err
	}
	commits := make(map[string]Commit, len(entries))
	for _, entry := range entries {
		commits[entry.Commit.CommitID] = entry.commit()
	}
	for i, change := range changes {
		if commit, ok := commits[change.Commit.Hash]; ok {
			changes[i].Commit = commit
		}
	}
	return changes, nil
}

var ErrJJLineConflict = errors.New("line history requires revisions without jj conflicts")

func (s *gitSession) lineHistoryFromAt(ctx context.Context, path string, first, last int, head, ref string, skip int, sinceSplit bool, publish func([]LineChange)) ([]LineChange, error) {
	if ref == "" || ref == "HEAD" {
		return s.lineHistory(ctx, path, first, last, head, skip, publish)
	}
	if path == "" || strings.ContainsRune(path, 0) || first < 1 || last < first {
		return nil, fmt.Errorf("line history: choose lines of a file")
	}
	if strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, "\x00\n") {
		return nil, fmt.Errorf("invalid revision %q", ref)
	}
	read := func(args ...string) (string, error) {
		out, err := s.historyChangeGit(ctx, "", args...)
		return strings.TrimSpace(out), err
	}
	tip, err := read("rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	if !sinceSplit {
		return s.lineHistoryOfBranch(ctx, path, first, last, head, tip, skip, publish)
	}
	base, err := read("merge-base", head, tip)
	if err != nil || base == "" {
		return nil, ErrNoCommonBase
	}
	if base == tip {
		// The branch has nothing HEAD lacks.
		return nil, nil
	}
	// Working tree to HEAD, HEAD to the split, then the split to the branch.
	headPath, from, to, ok, err := s.carryLines(ctx, head, "", path, first, last)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrLinesNotCommitted
	}
	basePath, from, to, ok, err := s.carryLines(ctx, base, head, headPath, from, to)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrLinesAddedLocally
	}
	// The split is the newer side here, so the lines come out as the branch's
	// copy of the file has them.
	tipPath, from, to, ok, err := s.carryLines(ctx, tip, base, basePath, from, to)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrLinesGone
	}
	return s.logLines(ctx, tipPath, from, to, base+".."+tip, skip, publish)
}

// LineHistory reads the commits reachable from HEAD that changed the lines,
// newest first, following them as they moved within the file.
func (s *gitSession) LineHistory(ctx context.Context, path string, first, last int, publish func([]LineChange)) ([]LineChange, error) {
	return s.LineHistoryFrom(ctx, path, first, last, "", 0, false, publish)
}

func (s *gitSession) lineHistory(ctx context.Context, path string, first, last int, head string, skip int, publish func([]LineChange)) ([]LineChange, error) {
	if path == "" || strings.ContainsRune(path, 0) || first < 1 || last < first {
		return nil, fmt.Errorf("line history: choose lines of a file")
	}
	// Git reads the range in HEAD's copy of the file, so lines are carried
	// back over what has not been committed.
	headPath, first, last, ok, err := s.carryLines(ctx, head, "", path, first, last)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrLinesNotCommitted
	}
	return s.logLines(ctx, headPath, first, last, head, skip, publish)
}

// The settings of a user that would change what a line history finds are
// overridden by these: renames are followed however many a commit holds.
var lineHistoryRenames = []string{"-M", "-l0"}

// logLines reads the commits of revisions that changed lines first to last of
// the file at path, as its newest revision has them.
func (s *gitSession) logLines(ctx context.Context, path string, first, last int, revisions string, skip int, publish func([]LineChange)) ([]LineChange, error) {
	stream := &lineHistoryStream{publish: publish}
	args := append([]string{"log", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature"}, lineHistoryRenames...)
	args = append(args,
		"--max-count="+strconv.Itoa(LineHistoryLimit), "--skip="+strconv.Itoa(max(skip, 0)),
		"--format=%x01%x01%H%x02%h%x02%an%x02%ae%x02%at%x02%s%x02%b%x02",
		fmt.Sprintf("-L%d,%d:%s", first, last, path), revisions, "--")
	if err := s.historyChangeGitTo(ctx, "", stream, args...); err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	return parseLineHistory(stream.output.String()), nil
}

// carryLines carries lines first to last of the file at path back from the
// revision newer, the working tree when empty, to older. It gives the name the
// file had there, which a rename in between changes, and reports false when the
// file or all of the lines are not in older.
func (s *gitSession) carryLines(ctx context.Context, older, newer, path string, first, last int) (string, int, int, bool, error) {
	diff := func(options []string, paths ...string) (string, error) {
		args := append([]string{"--literal-pathspecs", "diff", "--no-color", "--no-ext-diff", "--no-textconv"}, lineHistoryRenames...)
		args = append(append(args, options...), older)
		if newer != "" {
			args = append(args, newer)
		}
		out, err := s.historyChangeGit(ctx, "", append(append(args, "--"), paths...)...)
		if err != nil {
			err = fmt.Errorf("line history: %w", err)
		}
		return out, err
	}
	listed, err := s.historyChangeGit(ctx, "", "--literal-pathspecs", "ls-tree", "--name-only", "-z", older, "--", path)
	if err != nil {
		return "", 0, 0, false, fmt.Errorf("line history: %w", err)
	}
	paths, before := []string{path}, path
	if listed == "" {
		// Not there under this name: renamed since, or new.
		renames, err := diff([]string{"--name-status", "-z", "--diff-filter=R"})
		if err != nil {
			return "", 0, 0, false, err
		}
		// Each rename is its score, the old name and the new one.
		fields := strings.Split(renames, "\x00")
		before = ""
		for i := 0; i+2 < len(fields); i += 3 {
			if fields[i+2] == path {
				before = fields[i+1]
				break
			}
		}
		if before == "" {
			return "", 0, 0, false, nil
		}
		paths = []string{before, path}
	}
	// Hunks must hold what changed and no more, and a file Git was told not to
	// diff still has lines to count.
	out, err := diff([]string{"-U0", "--inter-hunk-context=0", "--text"}, paths...)
	if err != nil {
		return "", 0, 0, false, err
	}
	first, last, ok := committedLines(out, first, last)
	return before, first, last, ok, nil
}

// lineHistoryPublishEvery spaces out partial results, so a history that comes
// quickly does not redraw the window for every commit.
const lineHistoryPublishEvery = 200 * time.Millisecond

// lineHistoryStream collects Git's output and publishes the commits that are
// complete: all those before the last one that has started.
type lineHistoryStream struct {
	output  bytes.Buffer
	publish func([]LineChange)
	sent    int
	last    time.Time
}

func (w *lineHistoryStream) Write(data []byte) (int, error) {
	w.output.Write(data)
	if w.publish == nil || time.Since(w.last) < lineHistoryPublishEvery {
		return len(data), nil
	}
	if end := bytes.LastIndex(w.output.Bytes(), []byte("\x01\x01")); end > 0 {
		if changes := parseLineHistory(string(w.output.Bytes()[:end])); len(changes) > w.sent {
			w.sent, w.last = len(changes), time.Now()
			w.publish(changes)
		}
	}
	return len(data), nil
}

func parseLineHistory(output string) []LineChange {
	var changes []LineChange
	for record := range strings.SplitSeq(output, "\x01\x01") {
		fields := strings.SplitN(record, "\x02", 8)
		if len(fields) != 8 {
			continue
		}
		when, _ := strconv.ParseInt(fields[4], 10, 64)
		changes = append(changes, LineChange{
			Commit: Commit{Hash: fields[0], ShortHash: fields[1], AuthorName: fields[2], AuthorEmail: fields[3], UnixTimestamp: when, Subject: fields[5]},
			Body:   strings.TrimSpace(fields[6]),
			Patch:  strings.Trim(fields[7], "\n"),
		})
	}
	return changes
}

// committedLines carries a range of working-tree lines back to HEAD, given the
// diff from HEAD to the working tree with no context. Lines that were changed
// widen to the lines they replaced. It reports false when the range holds only
// added lines.
func committedLines(diff string, first, last int) (int, int, bool) {
	type hunk struct{ oldStart, oldCount, newStart, newCount int }
	var hunks []hunk
	span := func(text string) (int, int) {
		start, count, found := strings.Cut(text[1:], ",")
		from, _ := strconv.Atoi(start)
		length := 1
		if found {
			length, _ = strconv.Atoi(count)
		}
		return from, length
	}
	for line := range strings.SplitSeq(diff, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "@@" {
			continue
		}
		var h hunk
		h.oldStart, h.oldCount = span(fields[1])
		h.newStart, h.newCount = span(fields[2])
		hunks = append(hunks, h)
	}
	// carry maps one new line to HEAD. A line inside a hunk goes to the near or
	// the far end of what the hunk replaced.
	carry := func(line int, end bool) int {
		shift := 0
		for _, h := range hunks {
			// A hunk that only deletes names the line it follows.
			newEnd := h.newStart + max(h.newCount, 1) - 1
			if newEnd < line {
				shift += h.oldCount - h.newCount
				continue
			}
			if h.newCount > 0 && line >= h.newStart {
				if h.oldCount == 0 {
					// Added lines sit after oldStart.
					if end {
						return h.oldStart
					}
					return h.oldStart + 1
				}
				if end {
					return h.oldStart + h.oldCount - 1
				}
				return h.oldStart
			}
			break
		}
		return line + shift
	}
	from, to := carry(first, false), carry(last, true)
	return from, to, from >= 1 && to >= from
}

// lineHistoryOfBranch reads the whole history of the lines on the branch whose
// tip is given: they are carried from the working tree to HEAD, then to the
// tip's copy of the file, and followed back from there.
func (s *gitSession) lineHistoryOfBranch(ctx context.Context, path string, first, last int, head, tip string, skip int, publish func([]LineChange)) ([]LineChange, error) {
	headPath, from, to, ok, err := s.carryLines(ctx, head, "", path, first, last)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrLinesNotCommitted
	}
	// HEAD is the newer side here, so the lines come out as the tip has them.
	tipPath, from, to, ok, err := s.carryLines(ctx, tip, head, headPath, from, to)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrLinesGone
	}
	return s.logLines(ctx, tipPath, from, to, tip, skip, publish)
}

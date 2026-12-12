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
	diffArgs := func(from, to string) []string {
		return []string{"--literal-pathspecs", "diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", from, to, "--", path}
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
	diff, err := s.historyChangeGit(ctx, "", "--literal-pathspecs", "diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", head, "--", path)
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	from, to, ok := committedLines(diff, first, last)
	if !ok {
		return nil, ErrLinesNotCommitted
	}
	diff, err = s.historyChangeGit(ctx, "", diffArgs(base, head)...)
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	if from, to, ok = committedLines(diff, from, to); !ok {
		return nil, ErrLinesAddedLocally
	}
	// The split to the branch: the diff from the branch to the split names the
	// split's lines on its new side and the branch's on its old side.
	diff, err = s.historyChangeGit(ctx, "", diffArgs(tip, base)...)
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	if from, to, ok = committedLines(diff, from, to); !ok {
		return nil, ErrLinesGone
	}
	stream := &lineHistoryStream{publish: publish}
	err = s.historyChangeGitTo(ctx, "", stream, "log", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature",
		"--max-count="+strconv.Itoa(LineHistoryLimit), "--skip="+strconv.Itoa(max(skip, 0)),
		"--format=%x01%x01%H%x02%h%x02%an%x02%ae%x02%at%x02%s%x02",
		fmt.Sprintf("-L%d,%d:%s", from, to, path), base+".."+tip, "--")
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	return parseLineHistory(stream.output.String()), nil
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
	diff, err := s.historyChangeGit(ctx, "", "--literal-pathspecs", "diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", head, "--", path)
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	first, last, ok := committedLines(diff, first, last)
	if !ok {
		return nil, ErrLinesNotCommitted
	}
	stream := &lineHistoryStream{publish: publish}
	err = s.historyChangeGitTo(ctx, "", stream, "log", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature",
		"--max-count="+strconv.Itoa(LineHistoryLimit), "--skip="+strconv.Itoa(max(skip, 0)),
		"--format=%x01%x01%H%x02%h%x02%an%x02%ae%x02%at%x02%s%x02",
		fmt.Sprintf("-L%d,%d:%s", first, last, path), head, "--")
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	return parseLineHistory(stream.output.String()), nil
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
		fields := strings.SplitN(record, "\x02", 7)
		if len(fields) != 7 {
			continue
		}
		when, _ := strconv.ParseInt(fields[4], 10, 64)
		changes = append(changes, LineChange{
			Commit: Commit{Hash: fields[0], ShortHash: fields[1], AuthorName: fields[2], AuthorEmail: fields[3], UnixTimestamp: when, Subject: fields[5]},
			Patch:  strings.Trim(fields[6], "\n"),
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
	diff, err := s.historyChangeGit(ctx, "", "--literal-pathspecs", "diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", head, "--", path)
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	from, to, ok := committedLines(diff, first, last)
	if !ok {
		return nil, ErrLinesNotCommitted
	}
	// The diff from the tip to HEAD names HEAD's lines on its new side and the
	// tip's on its old side.
	diff, err = s.historyChangeGit(ctx, "", "--literal-pathspecs", "diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", tip, head, "--", path)
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	if from, to, ok = committedLines(diff, from, to); !ok {
		return nil, ErrLinesGone
	}
	stream := &lineHistoryStream{publish: publish}
	err = s.historyChangeGitTo(ctx, "", stream, "log", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature",
		"--max-count="+strconv.Itoa(LineHistoryLimit), "--skip="+strconv.Itoa(max(skip, 0)),
		"--format=%x01%x01%H%x02%h%x02%an%x02%ae%x02%at%x02%s%x02",
		fmt.Sprintf("-L%d,%d:%s", from, to, path), tip, "--")
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	return parseLineHistory(stream.output.String()), nil
}

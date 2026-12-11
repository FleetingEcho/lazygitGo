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

// LineHistory reads the commits reachable from HEAD that changed the lines,
// newest first, following them as they moved within the file.
func (s *gitSession) LineHistory(ctx context.Context, path string, first, last int, publish func([]LineChange)) ([]LineChange, error) {
	if path == "" || strings.ContainsRune(path, 0) || first < 1 || last < first {
		return nil, fmt.Errorf("line history: choose lines of a file")
	}
	// Git reads the range in HEAD's copy of the file, so lines are carried
	// back over what has not been committed.
	diff, err := s.historyChangeGit(ctx, "", "--literal-pathspecs", "diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", "HEAD", "--", path)
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	first, last, ok := committedLines(diff, first, last)
	if !ok {
		return nil, ErrLinesNotCommitted
	}
	stream := &lineHistoryStream{publish: publish}
	err = s.historyChangeGitTo(ctx, "", stream, "log", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature",
		"--max-count="+strconv.Itoa(LineHistoryLimit),
		"--format=%x01%x01%H%x02%h%x02%an%x02%ae%x02%at%x02%s%x02",
		fmt.Sprintf("-L%d,%d:%s", first, last, path), "HEAD", "--")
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

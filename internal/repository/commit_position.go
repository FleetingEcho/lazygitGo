package repository

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

// CommitPosition tells how many commits stand above hash in the list
// SearchCommits reads for filter, or -1 where the list does not have it. Only
// the hashes are walked, and only down to that commit, so that a list can go
// to a commit far below without reading everything above it.
//
// It answers for a branch or for every branch. A filter that searches (by
// words, author, path or date) and jj's own order are refused.
func (s *gitSession) CommitPosition(ctx context.Context, filter CommitFilter, hash string) (int, error) {
	if s.jj.enabled() || hash == "" || strings.TrimSpace(filter.Query+filter.Author+filter.Path) != "" {
		return -1, fmt.Errorf("find commit: not possible with this filter")
	}
	since, until, err := commitFilterBounds(filter)
	if err != nil {
		return -1, err
	}
	flags, revs, err := s.commitFilterScope(filter)
	if err != nil {
		return -1, fmt.Errorf("find commit: %w", err)
	}
	args := append([]string{"rev-list"}, commitWalkFlags(filter, flags, since, until)...)
	args = append(append(args, revs...), "--")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	scan := &hashScan{want: []byte(hash), found: cancel, at: -1}
	if err := s.streamGitOutput(ctx, "find commit", nil, "", scan, args...); err != nil && scan.at < 0 {
		return -1, err
	}
	return scan.at, nil
}

// hashScan counts the lines written to it until the one it wants.
type hashScan struct {
	want  []byte
	line  []byte
	lines int
	at    int
	found func()
}

func (h *hashScan) Write(data []byte) (int, error) {
	size := len(data)
	for h.at < 0 {
		line, rest, whole := bytes.Cut(data, []byte{'\n'})
		h.line = append(h.line, line...)
		if !whole {
			break
		}
		if bytes.Equal(h.line, h.want) {
			// Git is not to walk the rest.
			h.at = h.lines
			h.found()
		}
		h.lines++
		h.line, data = h.line[:0], rest
	}
	return size, nil
}

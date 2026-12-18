package repository

import (
	"context"
	"errors"
)

// CommitPrefetchSession is an optional extension of Session for opening: the
// first page of history is read while the working tree's status still is.
type CommitPrefetchSession interface {
	// PrefetchCommits starts the read and returns at once. The next details
	// read takes its result.
	PrefetchCommits(context.Context)
}

type commitPrefetch struct {
	done    chan struct{}
	commits []Commit
	err     error
}

func (s *gitSession) PrefetchCommits(ctx context.Context) {
	if ctx.Err() != nil || s.jj.enabled() {
		return
	}
	read := &commitPrefetch{done: make(chan struct{}), err: errors.New("the history was not read")}
	s.prefetched.Store(read)
	go func() {
		defer close(read.done)
		// A fault leaves err set, and the details read tries again itself.
		defer func() { _ = recover() }()
		read.commits, read.err = s.snapshotCommits(ctx, SnapshotCommitLimit, 0)
	}()
}

// openingCommits is the first page of history, from the read made ahead when
// there is one. That one is used once: a later read must see what changed.
func (s *gitSession) openingCommits(ctx context.Context) ([]Commit, error) {
	if read := s.prefetched.Swap(nil); read != nil {
		select {
		case <-read.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if read.err == nil {
			// Details may annotate these records while the preview is visible.
			return append([]Commit(nil), read.commits...), nil
		}
	}
	return s.snapshotCommits(ctx, SnapshotCommitLimit, 0)
}

// OpeningPreview exposes only immutable display data while status is pending.
// The details reader retains ownership of the prefetched page.
func (s *gitSession) OpeningPreview() (string, func(context.Context) []Commit) {
	read := s.prefetched.Load()
	if read == nil || s.remote != nil || s.sshClient != nil || s.jj.enabled() {
		return "", nil
	}
	return s.git.RepoPaths.WorktreePath(), func(ctx context.Context) []Commit {
		select {
		case <-ctx.Done():
			return nil
		case <-read.done:
			if read.err != nil {
				return nil
			}
			return read.commits
		}
	}
}

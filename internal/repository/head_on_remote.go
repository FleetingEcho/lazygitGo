package repository

import (
	"context"
	"strings"
)

// HeadRemoteSession tells whether the commit checked out was pushed.
type HeadRemoteSession interface {
	// HeadOnRemote reports whether a remote has the commit checked out, as far
	// as the last fetch or push knows.
	HeadOnRemote(context.Context) (bool, error)
}

func (s *gitSession) HeadOnRemote(ctx context.Context) (bool, error) {
	// With HEAD on a remote, so is all below it, and nothing is listed.
	output, err := s.quietGit(ctx, nil, "rev-list", "--max-count=1", "HEAD", "--not", "--remotes", "--")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(output)) == "", nil
}

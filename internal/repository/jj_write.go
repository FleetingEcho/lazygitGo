package repository

import (
	"context"
	"errors"
	"strings"
)

// JJWriteSession changes a jj repository with jj itself. The Git actions that
// would do the same are refused in a jj repository, because Git's commit and
// index are not what jj's working-copy commit is made of.
type JJWriteSession interface {
	// JJDescribe sets the description of the working-copy commit.
	JJDescribe(ctx context.Context, message string) error
	// JJCommit gives the working-copy commit this description and starts a
	// new, empty one on top of it.
	JJCommit(ctx context.Context, message string) error
}

var errJJOnly = errors.New("this action needs a jj repository read with jj")

func (s *gitSession) JJDescribe(ctx context.Context, message string) error {
	return s.jjWrite(ctx, message, "describe", "-r", "@", "-m")
}

func (s *gitSession) JJCommit(ctx context.Context, message string) error {
	return s.jjWrite(ctx, message, "commit", "-m")
}

// jjWrite runs one jj command that takes the message as its last argument.
// jj records the working tree in the working-copy commit before it acts, so
// the edits the user made are part of what is described or finished.
func (s *gitSession) jjWrite(ctx context.Context, message string, args ...string) error {
	if !s.jj.enabled() {
		return errJJOnly
	}
	message = strings.TrimSpace(message)
	if message == "" || strings.ContainsRune(message, 0) {
		return errors.New("enter a description")
	}
	_, err := s.jjOutput(ctx, append(args, message)...)
	return err
}

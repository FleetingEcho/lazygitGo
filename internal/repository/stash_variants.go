package repository

import (
	"context"
	"fmt"
	"strings"
)

// StashKeepingIndex saves every tracked change to a stash but leaves the staged
// changes in the index and the working tree, as git stash push --keep-index
// does. It is how a staged set is tested on its own.
func (s *gitSession) StashKeepingIndex(ctx context.Context, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = stashMessageOrDefault(message)
	return s.withWorkspaceMutation(ctx, OperationStashSave, "Stash "+message, false, func() error {
		staged, err := s.gitText("diff", "--cached", "--name-only")
		if err != nil {
			return fmt.Errorf("stash and keep staged changes: %w", err)
		}
		if staged == "" {
			return fmt.Errorf("stash and keep staged changes: nothing is staged")
		}
		if err := s.git.Stash.StashAndKeepIndex(message); err != nil {
			return fmt.Errorf("stash and keep staged changes: %w", err)
		}
		return nil
	}, s.changesCapture("Stash "+message, true))
}

// StashUnstagedChanges saves only the unstaged changes of tracked files and
// leaves the staged ones where they are. Git has no switch for it, so the
// staged changes are held in a commit for the moment the stash is taken and
// the commit is taken back with a soft reset. The commit is undone even when
// the stash fails, so a failure leaves HEAD where it was.
func (s *gitSession) StashUnstagedChanges(ctx context.Context, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = stashMessageOrDefault(message)
	return s.withWorkspaceMutation(ctx, OperationStashSave, "Stash unstaged "+message, true, func() error {
		if state := s.workingTreeState(); state.Any() {
			return fmt.Errorf("finish or abort the %s in progress first", state.Effective().CommandName())
		}
		staged, err := s.gitText("diff", "--cached", "--name-only")
		if err != nil {
			return fmt.Errorf("stash unstaged changes: %w", err)
		}
		unstaged, err := s.gitText("diff", "--name-only")
		if err != nil {
			return fmt.Errorf("stash unstaged changes: %w", err)
		}
		switch {
		case unstaged == "":
			return fmt.Errorf("stash unstaged changes: no tracked file has unstaged changes")
		case staged == "":
			return fmt.Errorf("stash unstaged changes: nothing is staged, so every change is unstaged; stash all changes instead")
		}
		if !s.headHasCommit() {
			return fmt.Errorf("stash unstaged changes: the repository has no commits yet")
		}
		if output, err := s.cmd.New([]string{"git", "commit", "--no-verify", "-m", "[lazygitGo] holding staged changes while stashing"}).RunWithOutput(); err != nil {
			return fmt.Errorf("stash unstaged changes: hold the staged changes: %w: %s", err, strings.TrimSpace(output))
		}
		stashErr := s.git.Stash.Push(message)
		if err := s.cmd.New([]string{"git", "reset", "--soft", "HEAD^"}).Run(); err != nil {
			return fmt.Errorf("stash unstaged changes: the staged changes are held in the latest commit; undo it with a soft reset: %w", err)
		}
		if stashErr != nil {
			return fmt.Errorf("stash unstaged changes: %w", stashErr)
		}
		return nil
	}, s.changesCapture("Stash unstaged "+message, true))
}

func stashMessageOrDefault(message string) string {
	if message = strings.TrimSpace(message); message != "" {
		return message
	}
	return "Desktop stash"
}

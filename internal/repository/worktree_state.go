package repository

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WorktreeStateCommit returns a commit holding everything a worktree has right
// now: its HEAD plus the staged, modified and untracked files (ignored files
// stay out). The worktree's own index and files are never touched: the files
// are read into a throwaway index, and only the new objects are written. A
// worktree with nothing uncommitted is its HEAD itself.
func (s *gitSession) WorktreeStateCommit(ctx context.Context, worktreePath string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	worktreePath = strings.TrimSpace(worktreePath)
	if worktreePath == "" {
		return "", fmt.Errorf("worktree path is required")
	}
	if s.sshClient != nil {
		return "", fmt.Errorf("the state of a worktree on an SSH host cannot be captured here")
	}
	git := func(env []string, args ...string) (string, error) {
		argv := append([]string{"git", "-C", worktreePath}, args...)
		command := s.cmd.New(argv)
		if len(env) > 0 {
			command = command.AddEnvVars(env...)
		}
		output, err := command.RunWithOutput()
		return strings.TrimSpace(output), err
	}
	head, err := git(nil, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", fmt.Errorf("read the worktree's HEAD: %w", err)
	}
	dir, err := os.MkdirTemp("", "lazygitgo-worktree-state-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
	if _, err := git(env, "read-tree", "HEAD"); err != nil {
		return "", fmt.Errorf("read the worktree's tree: %w", err)
	}
	if _, err := git(env, "add", "-A"); err != nil {
		return "", fmt.Errorf("read the worktree's files: %w", err)
	}
	tree, err := git(env, "write-tree")
	if err != nil {
		return "", fmt.Errorf("write the worktree's tree: %w", err)
	}
	headTree, err := git(nil, "rev-parse", "--verify", "HEAD^{tree}")
	if err != nil {
		return "", err
	}
	if tree == headTree {
		return head, nil
	}
	identity := []string{
		"GIT_AUTHOR_NAME=lazygitGo", "GIT_AUTHOR_EMAIL=lazygitgo@localhost",
		"GIT_COMMITTER_NAME=lazygitGo", "GIT_COMMITTER_EMAIL=lazygitgo@localhost",
	}
	commit, err := git(identity, "commit-tree", tree, "-p", head, "-m", "Uncommitted state of a worktree")
	if err != nil {
		return "", fmt.Errorf("record the worktree's state: %w", err)
	}
	return commit, nil
}

package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const (
	agentSnapshotKeep     = 10
	agentSnapshotLifetime = 30 * 24 * time.Hour
)

// AgentSession is what a repository offers a coding agent beyond the rest.
type AgentSession interface {
	CreateAgentCheckpoint(ctx context.Context, name string) (snapshot WorkSnapshot, fresh bool, err error)
	StagedID(ctx context.Context) (string, error)
	// WorkingFile reads a file of the working tree, no link and nothing large.
	WorkingFile(ctx context.Context, name string) ([]byte, error)
}

// CreateAgentCheckpoint is CreateCheckpoint for a coding agent: work that has not
// changed since its last one is not kept twice, and old ones go.
func (s *gitSession) CreateAgentCheckpoint(ctx context.Context, name string) (WorkSnapshot, bool, error) {
	made, err := s.captureWorkSnapshot(ctx, AgentSnapshotKind, strings.TrimSpace(name))
	if err != nil {
		return made, false, err
	}
	all, err := s.WorkSnapshots(ctx)
	if err != nil {
		return made, true, nil
	}
	content, err := s.snapshotContent(made.Hash)
	kept := 1
	for _, old := range all {
		if old.Kind != AgentSnapshotKind || old.ID == made.ID {
			continue
		}
		if kept == 1 && err == nil {
			if before, err := s.snapshotContent(old.Hash); err == nil && before == content {
				// The one there already is told of, and the new one was for nothing.
				if s.DeleteWorkSnapshot(ctx, made) == nil {
					return old, false, nil
				}
			}
		}
		if kept++; kept > agentSnapshotKeep || time.Since(time.Unix(old.CreatedAt, 0)) > agentSnapshotLifetime {
			_ = s.DeleteWorkSnapshot(ctx, old)
		}
	}
	return made, true, nil
}

// snapshotContent names what a snapshot holds, whenever it was made: the commit it
// was made on, the files, the index and the untracked files.
func (s *gitSession) snapshotContent(hash string) (string, error) {
	base, err := s.gitText("rev-parse", hash+"^1", hash+"^{tree}", hash+"^2^{tree}")
	if err != nil {
		return "", err
	}
	untracked, err := s.snapshotUntrackedCommit(hash)
	if err != nil || untracked == "" {
		return base, err
	}
	tree, err := s.gitText("rev-parse", untracked+"^{tree}")
	return base + "\n" + tree, err
}

// StagedID names what is staged on top of HEAD, to tell later whether it changed.
func (s *gitSession) StagedID(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	base, err := s.gitText("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		base = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	}
	output, err := s.cmd.New([]string{"git", "diff-index", "--cached", "--raw", "--no-abbrev", "--no-renames", "-z", base, "--"}).RunWithOutput()
	if err != nil {
		return "", fmt.Errorf("read the index: %w: %s", err, strings.TrimSpace(output))
	}
	sum := sha256.Sum256([]byte(base + "\x00" + output))
	return hex.EncodeToString(sum[:8]), nil
}

func (s *gitSession) WorkingFile(ctx context.Context, name string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateFileRecoveryPath(name); err != nil {
		return nil, err
	}
	files := s.fileService()
	// No folder on the way may lead out of the repository either.
	parts := strings.Split(name, "/")
	for i := range parts {
		info, err := files.Lstat(s.fileRecoveryWorktreePath(strings.Join(parts[:i+1], "/")))
		if err != nil {
			return nil, fmt.Errorf("there is no file %s", name)
		}
		last := i == len(parts)-1
		if last && !info.Mode().IsRegular() || !last && !info.IsDir() {
			return nil, fmt.Errorf("%s is no regular file of this repository", name)
		}
		if last && info.Size() > commitTreeFileLimit {
			return nil, fmt.Errorf("%s is too large", name)
		}
	}
	return files.ReadFile(s.fileRecoveryWorktreePath(name))
}

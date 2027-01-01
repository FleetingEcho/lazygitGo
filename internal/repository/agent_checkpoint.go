package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
)

const (
	agentSnapshotKeep     = 10
	agentSnapshotLifetime = 30 * 24 * time.Hour
)

// AgentSession is what a repository offers a coding agent beyond the rest.
type AgentSession interface {
	CreateAgentCheckpoint(ctx context.Context, name string) (snapshot WorkSnapshot, fresh bool, err error)
	StagedID(ctx context.Context) (string, error)
	// ReviewedVersion names what a review is of: the uncommitted changes where
	// working is set, and what tip, "" for HEAD, has on top of base, if given.
	ReviewedVersion(ctx context.Context, base, tip string, working bool) (ReviewedVersion, error)
	// WorkingFile reads a file of the working tree, no link and nothing large.
	WorkingFile(ctx context.Context, name string) ([]byte, error)
	Standing(ctx context.Context) (Standing, error)
	// MovedSince tells how the branch of now came from before.
	MovedSince(ctx context.Context, before, now Standing) (Moved, error)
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

// ReviewedVersion is the state that a review was of. Two are equal when nothing
// that was looked at changed. Staging changes nothing: the files stay the same.
type ReviewedVersion struct {
	Base    string `json:"base,omitempty"`
	Head    string `json:"head,omitempty"`
	Changes string `json:"changes_id,omitempty"`
}

func (s *gitSession) ReviewedVersion(ctx context.Context, base, tip string, working bool) (ReviewedVersion, error) {
	var version ReviewedVersion
	if err := ctx.Err(); err != nil {
		return version, err
	}
	name := tip
	if name == "" {
		name = "HEAD"
	}
	var err error
	if version.Head, err = s.gitText("rev-parse", "--verify", "--end-of-options", name+"^{commit}"); err != nil && (tip != "" || base != "") {
		return version, err
	} else if err != nil {
		version.Head = "" // no commit yet
	}
	if base != "" {
		// Where the two part, so that a fetch that moves base changes nothing.
		if version.Base, err = s.gitText("merge-base", "--end-of-options", base, version.Head); err != nil {
			if version.Base, err = s.gitText("rev-parse", "--verify", "--end-of-options", base+"^{commit}"); err != nil {
				return version, err
			}
		}
	}
	if working {
		version.Changes, err = s.changesID(ctx)
	}
	return version, err
}

// changesID names the content of every changed file, staged or not.
func (s *gitSession) changesID(ctx context.Context) (string, error) {
	status, _, err := s.readStatus(ctx, git_commands.GetStatusFileOptions{NoRenames: true, Background: true}, false)
	if err != nil {
		return "", err
	}
	var paths []string
	for _, file := range status.files {
		for _, name := range []string{file.Path, file.PreviousPath} {
			if strings.ContainsAny(name, "\n\"") {
				return "", fmt.Errorf("the content of %q cannot be named", name)
			}
			if name != "" {
				paths = append(paths, name)
			}
		}
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)
	objects, err := s.worktreeObjects(ctx, paths)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	for _, name := range paths {
		object := objects[name]
		if object == "directory" { // a submodule, or a repository inside this one
			object, _ = s.gitText("-C", strings.TrimSuffix(name, "/"), "rev-parse", "HEAD")
		}
		fmt.Fprintf(sum, "%s\x00%s\x00", name, object)
	}
	return hex.EncodeToString(sum.Sum(nil)[:8]), nil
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

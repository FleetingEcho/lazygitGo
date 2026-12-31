package repository

import (
	"context"
	"fmt"
	"strings"
)

// AllHooksSkipper commits with none of the hooks on this computer.
type AllHooksSkipper interface {
	// CommitWithoutAnyHooks commits the staged changes and runs no hook at
	// all: --no-verify leaves out only the pre-commit and commit-msg ones.
	CommitWithoutAnyHooks(ctx context.Context, summary, description string) error
}

func (s *gitSession) CommitWithoutAnyHooks(ctx context.Context, summary, description string) error {
	return s.commit(ctx, CommitRequest{Summary: summary, Description: description, Skip: SkipAllHooks})
}

// HookSkip is which hooks a commit leaves out.
type HookSkip int

const (
	SkipNoHooks HookSkip = iota
	// SkipCheckHooks leaves out pre-commit and commit-msg, as --no-verify does.
	SkipCheckHooks
	SkipAllHooks
)

// hooksOffVariable holds the value that turns a hook of the configuration off.
const hooksOffVariable = "LAZYGITGO_HOOKS_OFF"

// noHooksConfig are the options before a Git command that keep it from running
// any hook. No folder has hooks then, but Git 2.54 and later also run those that
// the configuration names, which are turned off one by one.
func (s *gitSession) noHooksConfig() ([]string, error) {
	options := []string{"-c", "core.hooksPath=/dev/null"}
	keys, err := s.gitText("config", "--null", "--name-only", "--list")
	if err != nil {
		return nil, fmt.Errorf("read the hooks in Git's configuration: %w", err)
	}
	seen := map[string]bool{}
	for key := range strings.SplitSeq(keys, "\x00") {
		end := strings.LastIndexByte(key, '.')
		if !strings.HasPrefix(key, "hook.") || end <= len("hook.") || seen[key[:end]] {
			continue
		}
		seen[key[:end]] = true
		// Not -c, which would end a name with "=" in it too early.
		options = append(options, "--config-env="+key[:end]+".enabled="+hooksOffVariable)
	}
	return options, nil
}

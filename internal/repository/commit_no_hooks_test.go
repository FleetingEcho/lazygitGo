package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommitWithoutAnyHooksRunsNone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "config", "user.name", "Desktop")
	runGit(t, dir, "commit", "--allow-empty", "-m", "base")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(dir, ".git", "hook-calls")
	// Hooks of a folder the repository names, as husky does, and of the
	// configuration, which only a newer Git runs.
	runGit(t, dir, "config", "core.hooksPath", ".git/own-hooks")
	if err := os.MkdirAll(filepath.Join(dir, ".git", "own-hooks"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pre-commit", "prepare-commit-msg", "commit-msg", "post-commit"} {
		script := "#!/bin/sh\necho " + name + " >> \"" + filepath.ToSlash(calls) + "\"\n"
		if err := os.WriteFile(filepath.Join(dir, ".git", "own-hooks", name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"plain", "with=sign", "Two.Parts"} {
		runGit(t, dir, "config", "hook."+name+".event", "post-commit")
		runGit(t, dir, "config", "hook."+name+".command", "echo config-"+name+" >> \""+filepath.ToSlash(calls)+"\"")
	}
	ran := func(name string, commit func() error) string {
		t.Helper()
		_ = os.Remove(calls)
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "a.txt")
		_ = os.Remove(calls)
		if err := commit(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := strings.TrimSpace(gitOutput(t, dir, "log", "-1", "--format=%B")); got != name+"\n\nbody" {
			t.Errorf("%s: message %q", name, got)
		}
		text, _ := os.ReadFile(calls)
		return string(text)
	}
	ctx := context.Background()
	if got := ran("checks", func() error { return session.CommitWithoutHooks(ctx, "checks", "body") }); strings.Contains(got, "pre-commit") ||
		strings.Contains(got, "\ncommit-msg") || !strings.Contains(got, "prepare-commit-msg") || !strings.Contains(got, "post-commit") {
		t.Errorf("without the checks ran %q", got)
	}
	if got := ran("none", func() error { return session.(AllHooksSkipper).CommitWithoutAnyHooks(ctx, "none", "body") }); got != "" {
		t.Errorf("without any hooks ran %q", got)
	}
	if got := ran("after", func() error { return session.Commit(ctx, "after", "body", false) }); !strings.Contains(got, "pre-commit") {
		t.Errorf("the next commit ran only %q", got)
	}
}

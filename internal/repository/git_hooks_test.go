package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitHooksInstallStatusAndRemove(t *testing.T) {
	t.Parallel()
	root, s := newHistoryEditingSession(t)
	writeHistoryCommit(t, root, "a.txt", "a\n", "initial")
	ctx := context.Background()
	bin := "/apps/it's here/lazygitGo"

	st, err := s.(GitHookSession).GitHooksStatus(ctx, bin)
	if err != nil || st.Installed() || st.Any() || len(st.Files) != 2 {
		t.Fatalf("fresh status = %+v, %v", st, err)
	}
	if err := s.(GitHookSession).InstallGitHooks(ctx, bin); err != nil {
		t.Fatal(err)
	}
	for _, name := range GitHookNames {
		data, err := os.ReadFile(filepath.Join(root, ".git", "hooks", name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if !strings.Contains(text, `bin='/apps/it'\''s here/lazygitGo'`) || !strings.Contains(text, "hook run "+name+` "$@"`) {
			t.Fatalf("%s script:\n%s", name, text)
		}
		if info, _ := os.Stat(filepath.Join(root, ".git", "hooks", name)); info.Mode()&0o111 == 0 {
			t.Fatalf("%s is not runnable", name)
		}
	}
	if st, _ = s.(GitHookSession).GitHooksStatus(ctx, bin); !st.Installed() {
		t.Fatalf("status after install = %+v", st)
	}
	// The app moved: the files are still ours, but stale, and an install rewrites them.
	if st, _ = s.(GitHookSession).GitHooksStatus(ctx, "/elsewhere/lazygitGo"); st.Installed() || !st.Any() || st.Files[0].State != GitHookStale {
		t.Fatalf("moved app status = %+v", st)
	}
	if err := s.(GitHookSession).RemoveGitHooks(ctx); err != nil {
		t.Fatal(err)
	}
	if st, _ = s.(GitHookSession).GitHooksStatus(ctx, bin); st.Any() {
		t.Fatalf("status after remove = %+v", st)
	}
}

func TestGitHooksNeverTouchAnotherToolsFiles(t *testing.T) {
	t.Parallel()
	root, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, root, "a.txt", "a\n", "initial")
	s := session.(GitHookSession)
	ctx := context.Background()
	hooksDir := filepath.Join(root, ".git", "hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(hooksDir, "commit-msg")
	if err := os.WriteFile(foreign, []byte("#!/bin/sh\necho mine\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.InstallGitHooks(ctx, "/bin/app"); err == nil || !strings.Contains(err.Error(), "commit-msg") {
		t.Fatalf("install over a foreign hook = %v", err)
	}
	// Nothing was half written: the other file is not there either.
	if _, err := os.Stat(filepath.Join(hooksDir, "pre-push")); err == nil {
		t.Fatal("pre-push was written although commit-msg is someone else's")
	}
	if err := s.RemoveGitHooks(ctx); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(foreign); !strings.Contains(string(data), "echo mine") {
		t.Fatal("remove deleted a hook lazygitGo did not write")
	}
}

func TestGitHooksRefuseAManagedHooksPath(t *testing.T) {
	t.Parallel()
	root, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, root, "a.txt", "a\n", "initial")
	runGit(t, root, "config", "core.hooksPath", ".husky")
	s := session.(GitHookSession)
	err := s.InstallGitHooks(context.Background(), "/bin/app")
	if err == nil || !strings.Contains(err.Error(), "core.hooksPath") {
		t.Fatalf("install under core.hooksPath = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, ".husky")); statErr == nil {
		t.Fatal("a folder another tool owns was written to")
	}
}

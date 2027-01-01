package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestChatReadsOnlyWhatGitKnows(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com", "GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("needle outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("init", "-q", "-b", "main")
	write(".gitignore", "secret.txt\n")
	write("src/a.go", "package a\n// needle one\n")
	git("add", ".")
	git("commit", "-q", "-m", "first commit")
	git("checkout", "-q", "-b", "side")
	write("src/a.go", "package a\n// needle two\n")
	git("commit", "-qam", "second commit")
	write("secret.txt", "needle in what is ignored")
	write("new.txt", "a needle not added yet")
	// A program the repository names for its diffs must not run.
	ran := filepath.Join(t.TempDir(), "ran")
	git("config", "diff.external", "touch "+ran+";")
	write("src/a.go", "package a\n// needle three\n")
	if err := os.Symlink(outside, filepath.Join(dir, "link.txt")); err != nil {
		t.Skip(err)
	}

	opened, err := Opener{}.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	s := opened.(ChatReader)
	ctx := context.Background()
	has := func(what, text string, err error, words ...string) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		for _, word := range words {
			if !strings.Contains(text, word) {
				t.Errorf("%s has no %q:\n%s", what, word, text)
			}
		}
	}
	text, err := s.ChatStatus(ctx)
	has("the status", text, err, "## side", " M src/a.go", "?? new.txt")
	text, err = s.ChatDiff(ctx, ChatDiff{})
	has("the changes", text, err, "-// needle two", "+// needle three")
	text, err = s.ChatDiff(ctx, ChatDiff{Base: "main", Head: "side"})
	has("the comparison", text, err, "-// needle one", "+// needle two")
	text, err = s.ChatDiff(ctx, ChatDiff{Commit: "side", Names: true})
	has("the files of a commit", text, err, "src/a.go")
	if text, err = s.ChatDiff(ctx, ChatDiff{Staged: true}); err != nil || text != "" {
		t.Errorf("nothing is staged: %q %v", text, err)
	}
	text, err = s.ChatLog(ctx, ChatLog{Most: 10, File: "src/a.go"})
	has("the log", text, err, "first commit", "second commit", "Ada")
	if text, err = s.ChatLog(ctx, ChatLog{Most: 10, Words: "FIRST"}); err != nil || strings.Contains(text, "second") || !strings.Contains(text, "first") {
		t.Errorf("the log by words: %q %v", text, err)
	}
	text, err = s.ChatCommit(ctx, "main")
	has("the commit", text, err, "first commit", "src/a.go")
	text, err = s.ChatBranches(ctx)
	has("the branches", text, err, "* side", "main")
	text, err = s.ChatFile(ctx, "src/a.go", "main")
	has("an old file", text, err, "needle one")
	text, err = s.ChatFile(ctx, "./src/a.go", "")
	has("a file", text, err, "needle three")
	files, err := s.ChatFiles(ctx, "")
	if err != nil || !slices.Contains(files, "new.txt") || slices.Contains(files, "secret.txt") {
		t.Errorf("the files: %q %v", files, err)
	}
	text, err = s.ChatSearch(ctx, ChatSearch{Text: "NEEDLE"})
	has("the search", text, err, "src/a.go:2:", "new.txt:1:")
	if strings.Contains(text, "secret.txt") || strings.Contains(text, "outside") {
		t.Errorf("the search leaves the repository's files: %s", text)
	}
	if text, err = s.ChatSearch(ctx, ChatSearch{Text: "not there at all"}); err != nil || text != "" {
		t.Errorf("a search for nothing: %q %v", text, err)
	}
	for _, name := range []string{"secret.txt", "link.txt", "../outside", outside, ".git/config", "src", ""} {
		if text, err := s.ChatFile(ctx, name, ""); err == nil {
			t.Errorf("%q was read: %q", name, text)
		}
	}
	for _, ref := range []string{"--output=" + ran, "nowhere", "-n", "main\n"} {
		if ref == "main\n" {
			continue // Trimmed to a name that is there.
		}
		if _, err := s.ChatDiff(ctx, ChatDiff{Commit: ref}); err == nil {
			t.Errorf("%q passed for a commit", ref)
		}
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("a program of the repository's ran")
	}
}

func TestChatSearchAndBranchesAsModelsUseThem(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Ada", "-c", "user.email=ada@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("Needle\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "first")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	opened, err := Opener{}.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	s := opened.(ChatReader)
	if text, err := s.ChatSearch(t.Context(), ChatSearch{Text: "(?i)nEEdle|pin", Regexp: true, Case: true}); err != nil || !strings.Contains(text, "a.txt:1:") {
		t.Errorf("%q %v", text, err)
	}
	if _, err := s.ChatSearch(t.Context(), ChatSearch{Text: "a(", Regexp: true}); err == nil || strings.Count(err.Error(), "fatal:") != 1 {
		t.Errorf("the reason is told once: %v", err)
	}
	// origin/HEAD is no branch, and its short name is that of the remote.
	text, err := s.ChatBranches(t.Context())
	if lines := strings.Split(text, "\n"); err != nil || len(lines) != 2 || !strings.Contains(text, "* main ") || !strings.Contains(text, "origin/main ") {
		t.Errorf("%q %v", text, err)
	}
}

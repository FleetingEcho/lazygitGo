package repository

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func readWork(dir, name string) string {
	content, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "gone"
	}
	return string(content)
}

func TestPatchKeepsAnIgnoredFile(t *testing.T) {
	dir, session, topic := withLocalConfig(t)
	s := session.(*gitSession)
	patch := []byte(gitOutput(t, dir, "format-patch", "-1", "--stdout", topic.Hash))
	kept(t, dir, "local.cfg", gitOutput(t, dir, "rev-parse", "HEAD"), s.AmPatch(t.Context(), "a.patch", patch))
	if err := os.Remove(filepath.Join(dir, "local.cfg")); err != nil {
		t.Fatal(err)
	}
	if err := s.AmPatch(t.Context(), "a.patch", patch); err != nil || readWork(dir, "local.cfg") != "theirs\n" {
		t.Fatalf("the patch: %v, %q", err, readWork(dir, "local.cfg"))
	}
}

func TestStashKeepsAnIgnoredFile(t *testing.T) {
	for _, pop := range []bool{false, true} {
		dir, session := newHistoryEditingSession(t)
		writeHistoryCommit(t, dir, "base.txt", "base\n", "base")
		s := session.(*gitSession)
		writeWork(t, dir, "local.cfg", "stashed\n")
		runGit(t, dir, "add", "local.cfg")
		runGit(t, dir, "stash")
		ignoredMine(t, dir, "local.cfg")
		kept(t, dir, "local.cfg", gitOutput(t, dir, "rev-parse", "HEAD"), s.applyStashKeepingStaged(0, pop))
		if gitOutput(t, dir, "stash", "list") == "" {
			t.Fatal("the stash is gone")
		}
		if err := os.Remove(filepath.Join(dir, "local.cfg")); err != nil {
			t.Fatal(err)
		}
		if err := s.applyStashKeepingStaged(0, pop); err != nil || readWork(dir, "local.cfg") != "stashed\n" {
			t.Fatalf("the stash: %v, %q", err, readWork(dir, "local.cfg"))
		}
	}
}

func TestBisectKeepsAnIgnoredFile(t *testing.T) {
	dir, session := newHistoryEditingSession(t)
	s := session.(*gitSession)
	writeHistoryCommit(t, dir, "base.txt", "base\n", "base")
	good := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	writeHistoryCommit(t, dir, "local.cfg", "shared\n", "config")
	for _, name := range []string{"1", "2", "3"} {
		writeHistoryCommit(t, dir, name, name, name)
	}
	runGit(t, dir, "rm", "-q", "local.cfg")
	runGit(t, dir, "commit", "-qm", "stop tracking")
	ignoredMine(t, dir, "local.cfg")
	head := gitOutput(t, dir, "rev-parse", "HEAD")
	kept(t, dir, "local.cfg", head, s.BisectStart(t.Context(), "HEAD", good))
	if state, _ := s.BisectState(t.Context()); state.Active {
		t.Fatal("a bisect was left running")
	}
	// Marked one after the other, the second mark is what checks a commit out.
	if err := s.BisectStart(t.Context(), "HEAD", ""); err != nil {
		t.Fatal(err)
	}
	_, err := s.BisectMark(t.Context(), "good", good)
	kept(t, dir, "local.cfg", head, err)
	if err := s.BisectReset(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Among commits that never have the file, a bisect runs.
	for _, name := range []string{"4", "5", "6"} {
		writeHistoryCommit(t, dir, name, name, name)
	}
	if err := s.BisectStart(t.Context(), "HEAD", "HEAD~3"); err != nil {
		t.Fatal(err)
	}
	if err := s.BisectReset(t.Context()); err != nil {
		t.Fatal(err)
	}
	if readWork(dir, "local.cfg") != "mine\n" {
		t.Errorf("local.cfg = %q", readWork(dir, "local.cfg"))
	}
}

// What was written while a rebase or a pick was stopped is kept as well.
func TestStoppedOperationKeepsAnIgnoredFile(t *testing.T) {
	setup := func(t *testing.T, pick bool) (string, *gitSession) {
		dir, session := newHistoryEditingSession(t)
		writeHistoryCommit(t, dir, "a.txt", "base\n", "base")
		home := strings.TrimSpace(gitOutput(t, dir, "branch", "--show-current"))
		runGit(t, dir, "checkout", "-q", "-b", "topic")
		writeHistoryCommit(t, dir, "a.txt", "topic\n", "conflict")
		writeHistoryCommit(t, dir, "local.cfg", "theirs\n", "config")
		runGit(t, dir, "checkout", "-q", home)
		writeHistoryCommit(t, dir, "a.txt", "home\n", "own")
		s := session.(*gitSession)
		if pick {
			_ = s.cmd.New([]string{"git", "cherry-pick", "topic~1", "topic"}).Run()
		} else {
			runGit(t, dir, "checkout", "-q", "topic")
			_ = s.cmd.New([]string{"git", "rebase", home}).Run()
		}
		if !s.workingTreeState().Any() {
			t.Fatal("nothing stopped")
		}
		ignoredMine(t, dir, "local.cfg")
		return dir, s
	}
	for _, pick := range []bool{false, true} {
		command := map[bool]string{false: "rebase", true: "cherry-pick"}[pick]
		steps := []string{"--continue", "--skip"}
		if !pick {
			steps = append(steps, "--abort") // home never had the file
		}
		for _, step := range steps {
			t.Run(command+step, func(t *testing.T) {
				dir, s := setup(t, pick)
				if step == "--continue" {
					writeWork(t, dir, "a.txt", "both\n")
					runGit(t, dir, "add", "a.txt")
				}
				run := func() error {
					return s.cmd.New([]string{"git", command, step}).AddEnvVars("GIT_EDITOR=:").Run()
				}
				err := run()
				if blocked := pullBlockedIn(err); blocked == nil || !slices.Equal(blocked.Untracked, []string{"local.cfg"}) {
					t.Fatalf("the step was not refused: %v", err)
				}
				if readWork(dir, "local.cfg") != "mine\n" || !s.workingTreeState().Any() {
					t.Fatalf("local.cfg = %q", readWork(dir, "local.cfg"))
				}
				if err := os.Remove(filepath.Join(dir, "local.cfg")); err != nil {
					t.Fatal(err)
				}
				if err := run(); err != nil || readWork(dir, "local.cfg") != "theirs\n" {
					t.Fatalf("afterwards: %v, %q", err, readWork(dir, "local.cfg"))
				}
			})
		}
	}
}

// A first commit may bring the .gitignore that makes a file fair game for Git.
func TestPicksKeepAFileThatBecomesIgnored(t *testing.T) {
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "base.txt", "base\n", "base")
	runGit(t, dir, "checkout", "-q", "-b", "topic")
	writeHistoryCommit(t, dir, ".gitignore", "*.cfg\n", "ignore")
	writeWork(t, dir, "local.cfg", "theirs\n")
	runGit(t, dir, "add", "-f", "local.cfg")
	runGit(t, dir, "commit", "-qm", "config")
	picks := []Commit{commitAt(t, dir, "topic"), commitAt(t, dir, "topic^")}
	runGit(t, dir, "checkout", "-q", "-")
	writeWork(t, dir, "local.cfg", "mine\n")
	if err := session.(*gitSession).CherryPickCommits(t.Context(), picks); err == nil {
		t.Error("the picks were not refused")
	}
	if readWork(dir, "local.cfg") != "mine\n" {
		t.Errorf("local.cfg = %q", readWork(dir, "local.cfg"))
	}
}

func TestIgnoredFileOfAnotherCaseAndInAnIgnoredFolder(t *testing.T) {
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "base.txt", "base\n", "base")
	runGit(t, dir, "checkout", "-q", "-b", "topic")
	if err := os.MkdirAll(filepath.Join(dir, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeHistoryCommit(t, dir, "build/out.cfg", "theirs\n", "add")
	pick := commitAt(t, dir, "topic")
	runGit(t, dir, "checkout", "-q", "-")
	if err := os.MkdirAll(filepath.Join(dir, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := session.(*gitSession)
	ignoredMine(t, dir, "build/out.cfg")
	writeWork(t, dir, ".git/info/exclude", "build/\n")
	kept(t, dir, "build/out.cfg", gitOutput(t, dir, "rev-parse", "HEAD"), s.CherryPickCommit(t.Context(), pick))
	if strings.TrimSpace(gitOutput(t, dir, "config", "--default", "false", "core.ignorecase")) != "true" {
		return
	}
	if err := os.Rename(filepath.Join(dir, "build", "out.cfg"), filepath.Join(dir, "build", "OUT.cfg")); err != nil {
		t.Fatal(err)
	}
	kept(t, dir, "build/OUT.cfg", gitOutput(t, dir, "rev-parse", "HEAD"), s.CherryPickCommit(t.Context(), pick))
}

// Tracking stopped in the index only: a hard reset brings the file back over
// the local one, which its undo has to return.
func TestHardResetSavesAFileJustUntracked(t *testing.T) {
	before := CurrentSafetyLevel()
	t.Cleanup(func() { SetSafetyLevel(before) })
	for _, level := range []SafetyLevel{SafetyFull, SafetyEssential, SafetyOff} {
		SetSafetyLevel(level)
		dir, session := newHistoryEditingSession(t)
		writeHistoryCommit(t, dir, "local.cfg", "shared\n", "config")
		runGit(t, dir, "rm", "--cached", "-q", "local.cfg")
		ignoredMine(t, dir, "local.cfg")
		s := session.(*gitSession)
		err := s.ResetToCommit(t.Context(), commitAt(t, dir, "HEAD"), ResetHard)
		if level == SafetyOff {
			if err == nil || readWork(dir, "local.cfg") != "mine\n" {
				t.Errorf("without a journal: %v, %q", err, readWork(dir, "local.cfg"))
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		operations, err := s.Operations(t.Context())
		if err != nil || len(operations) == 0 {
			t.Fatal(operations, err)
		}
		if err := s.UndoOperation(t.Context(), operations[0].ID); err != nil {
			t.Fatal(err)
		}
		if got := readWork(dir, "local.cfg"); got != "mine\n" {
			t.Errorf("level %v: after undo local.cfg = %q", level, got)
		}
	}
}

func TestSubmoduleUpdateKeepsAnIgnoredFile(t *testing.T) {
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "protocol.file.allow")
	t.Setenv("GIT_CONFIG_VALUE_0", "always")
	library, _ := newHistoryEditingSession(t)
	writeHistoryCommit(t, library, "lib.txt", "1\n", "one")
	dir, session := newHistoryEditingSession(t)
	runGit(t, dir, "submodule", "add", "-q", library, "lib")
	runGit(t, dir, "commit", "-qm", "add the library")
	writeHistoryCommit(t, library, "local.cfg", "theirs\n", "config")
	target := strings.TrimSpace(gitOutput(t, library, "rev-parse", "HEAD"))
	sub := filepath.Join(dir, "lib")
	exclude := strings.TrimSpace(gitOutput(t, sub, "rev-parse", "--git-path", "info/exclude"))
	if !filepath.IsAbs(exclude) {
		exclude = filepath.Join(sub, exclude)
	}
	if err := errors.Join(os.MkdirAll(filepath.Dir(exclude), 0o755), os.WriteFile(exclude, []byte("local.cfg\n"), 0o644),
		os.WriteFile(filepath.Join(sub, "local.cfg"), []byte("mine\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	s := session.(*gitSession)
	check := func(name string, err error) {
		t.Helper()
		if blocked := pullBlockedIn(err); blocked == nil || !slices.Equal(blocked.Untracked, []string{"lib/local.cfg"}) {
			t.Errorf("%s: %v", name, err)
		}
		if got := readWork(sub, "local.cfg"); got != "mine\n" {
			t.Fatalf("%s: local.cfg = %q", name, got)
		}
	}
	check("remote", s.UpdateSubmodules(t.Context(), nil, true, true))
	// The commit recorded is one that was not fetched yet.
	runGit(t, dir, "update-index", "--cacheinfo", "160000,"+target+",lib")
	check("recorded", s.UpdateSubmodules(t.Context(), []string{"lib"}, false, false))
	check("one", s.UpdateSubmodule(t.Context(), "lib"))
	if err := os.Remove(filepath.Join(sub, "local.cfg")); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSubmodules(t.Context(), nil, true, false); err != nil || readWork(sub, "local.cfg") != "theirs\n" {
		t.Fatalf("afterwards: %v, %q", err, readWork(sub, "local.cfg"))
	}
	if err := s.UpdateSubmodules(t.Context(), nil, true, true); err != nil {
		t.Fatal(err)
	}
}

func TestIgnoredFilesAreNamedBeforeAFolderGoes(t *testing.T) {
	dir, session := newHistoryEditingSession(t)
	for _, name := range []string{"kept/a", "gone/b"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		writeHistoryCommit(t, dir, name, "x\n", name)
	}
	s := session.(*gitSession)
	tree := filepath.Join(t.TempDir(), "tree")
	runGit(t, dir, "worktree", "add", "-q", "-b", "side", tree)
	writeWork(t, dir, ".git/info/exclude", "*.env\nmodules/\n.DS_Store\n")
	if err := os.MkdirAll(filepath.Join(tree, "modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"top.env", "kept/k.env", "gone/g.env", "modules/m", ".DS_Store"} {
		writeWork(t, tree, name, "mine\n")
	}
	var lost *IgnoredLostError
	err := s.SetSparseCheckout(t.Context(), tree, []string{"kept"})
	if !errors.As(err, &lost) || !slices.Equal(lost.Files, []string{"gone/g.env"}) || readWork(tree, "gone/g.env") != "mine\n" {
		t.Fatalf("sparse checkout: %v", err)
	}
	if err := s.SetSparseCheckout(LoseIgnored(t.Context()), tree, []string{"kept"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"top.env", "kept/k.env", "modules/m"} {
		if readWork(tree, name) != "mine\n" {
			t.Errorf("%s was not named, and is gone", name)
		}
	}
	for _, force := range []bool{false, true} {
		err = s.DeleteWorktree(t.Context(), tree, force)
		if lost = nil; !errors.As(err, &lost) || !slices.Contains(lost.Files, "top.env") || !slices.Contains(lost.Files, "modules/") || slices.Contains(lost.Files, ".DS_Store") {
			t.Fatalf("remove the worktree, force %v: %v", force, err)
		}
	}
	if err := s.DeleteWorktree(LoseIgnored(t.Context()), tree, false); err != nil {
		t.Fatal(err)
	}
}

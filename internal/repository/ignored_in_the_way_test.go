package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ignoredMine writes a file that this repository ignores.
func ignoredMine(t *testing.T, dir, name string) {
	t.Helper()
	exclude := filepath.Join(dir, ".git", "info", "exclude")
	if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
		t.Fatal(err)
	}
	writeWork(t, dir, ".git/info/exclude", name+"\n")
	writeWork(t, dir, name, "mine\n")
}

// kept checks that a refusal names the file and that nothing was changed.
func kept(t *testing.T, dir, name, head string, err error) {
	t.Helper()
	blocked := pullBlockedIn(err)
	if blocked == nil || !slices.Equal(blocked.Untracked, []string{name}) {
		t.Errorf("the refusal is %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != "mine\n" {
		t.Errorf("%s holds %q", name, got)
	}
	if now := gitOutput(t, dir, "rev-parse", "HEAD"); now != head {
		t.Errorf("HEAD moved from %s to %s", head, now)
	}
	if status := gitOutput(t, dir, "status", "--porcelain"); status != "" {
		t.Errorf("the tree is left with %q", status)
	}
}

func pullBlockedIn(err error) *PullBlockedError {
	if err == nil {
		return nil
	}
	return pullBlocked(err, pullConfigured)
}

func TestPullKeepsAnIgnoredFileInItsWay(t *testing.T) {
	pulls := map[string]func(FullSession) error{
		"as configured": func(s FullSession) error { return s.Pull(t.Context()) },
		"merge":         func(s FullSession) error { return s.PullWithStrategy(t.Context(), PullMerge) },
		"rebase":        func(s FullSession) error { return s.PullWithStrategy(t.Context(), PullRebase) },
		"autostash": func(s FullSession) error {
			_, err := s.(PullAutostashSession).PullWithAutostash(t.Context(), PullMerge)
			return err
		},
	}
	for name, pull := range pulls {
		for _, diverged := range []bool{false, true} {
			t.Run(name+map[bool]string{false: " ahead", true: " diverged"}[diverged], func(t *testing.T) {
				dir, session := remoteAhead(t)
				if diverged {
					writeHistoryCommit(t, dir, "own.txt", "own\n", "own commit")
					runGit(t, dir, "config", "pull.rebase", "false")
				}
				ignoredMine(t, dir, "new.txt")
				head := gitOutput(t, dir, "rev-parse", "HEAD")
				err := pull(session)
				if _, ok := AsPullBlocked(err); !ok {
					t.Errorf("not offered as a pull that was blocked: %v", err)
				}
				kept(t, dir, "new.txt", head, err)

				// Out of the way, the same pull goes through.
				if err := os.Remove(filepath.Join(dir, "new.txt")); err != nil {
					t.Fatal(err)
				}
				if err := pull(session); err != nil {
					t.Fatal(err)
				}
				if got, _ := os.ReadFile(filepath.Join(dir, "new.txt")); string(got) != "remote\n" {
					t.Errorf("new.txt = %q", got)
				}
				if reflog := gitOutput(t, dir, "reflog", "-1", "--format=%gs"); !strings.HasPrefix(reflog, "pull") {
					t.Errorf("the reflog says %q", reflog)
				}
			})
		}
	}
}

// A pull that only moves ahead asks the remote once.
func TestPullThatMovesAheadFetchesOnce(t *testing.T) {
	dir, session := remoteAhead(t)
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE2_EVENT", trace)
	err := session.Pull(context.Background())
	t.Setenv("GIT_TRACE2_EVENT", "")
	if err != nil {
		t.Fatal(err)
	}
	commands, _ := os.ReadFile(trace)
	if count := strings.Count(string(commands), "upload-pack"); count == 0 || strings.Contains(string(commands), `"git","pull"`) {
		t.Errorf("the pull ran git pull too, or no fetch (%d)", count)
	}
	if behind := gitOutput(t, dir, "rev-list", "--count", "HEAD..origin/main"); strings.TrimSpace(behind) != "0" {
		t.Errorf("still %s behind", behind)
	}
	if err := session.Pull(context.Background()); err != nil {
		t.Fatalf("with nothing to pull: %v", err)
	}
}

func TestMergeKeepsAnIgnoredFileInItsWay(t *testing.T) {
	for _, diverged := range []bool{false, true} {
		for method := MergeDefault; method <= MergeNoCommit; method++ {
			if diverged && method == MergeFastForwardOnly {
				continue
			}
			dir, session := remoteAhead(t)
			runGit(t, dir, "fetch", "origin")
			if diverged {
				writeHistoryCommit(t, dir, "own.txt", "own\n", "own commit")
			}
			ignoredMine(t, dir, "new.txt")
			head := gitOutput(t, dir, "rev-parse", "HEAD")
			kept(t, dir, "new.txt", head, session.(MergeMethodSession).MergeBranchWith(t.Context(), "origin/main", method))

			// Moved aside, as the merge window offers, it is kept there.
			backup, err := session.(interface {
				MergeBranchWithOptions(context.Context, string, MergeMethod, MergeOptions) (string, error)
			}).MergeBranchWithOptions(t.Context(), "origin/main", method, MergeOptions{MoveAside: []string{"new.txt"}})
			if err != nil {
				t.Fatalf("method %d: %v", method, err)
			}
			if got, _ := os.ReadFile(filepath.Join(backup, "new.txt")); string(got) != "mine\n" {
				t.Errorf("method %d: the file set aside holds %q", method, got)
			}
		}
	}
}

// A file this branch stopped tracking stays out of a merge that leaves it so.
func TestMergeAllowsAFileNoLongerTracked(t *testing.T) {
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "local.cfg", "shared\n", "config")
	runGit(t, dir, "branch", "topic")
	runGit(t, dir, "rm", "--cached", "-q", "local.cfg")
	runGit(t, dir, "commit", "-qm", "stop tracking the config")
	ignoredMine(t, dir, "local.cfg")
	runGit(t, dir, "worktree", "add", "-q", filepath.Join(t.TempDir(), "topic"), "topic")
	other := strings.TrimPrefix(strings.Split(gitOutput(t, dir, "worktree", "list", "--porcelain"), "\n\n")[1], "worktree ")
	other, _, _ = strings.Cut(other, "\n")
	writeHistoryCommit(t, other, "topic.txt", "topic\n", "topic work")
	if err := session.MergeBranch(t.Context(), "topic"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "local.cfg")); string(got) != "mine\n" {
		t.Errorf("local.cfg = %q", got)
	}
	// Changed there, it would come back over the local one.
	writeHistoryCommit(t, other, "local.cfg", "changed\n", "change the config")
	kept(t, dir, "local.cfg", gitOutput(t, dir, "rev-parse", "HEAD"), session.MergeBranch(t.Context(), "topic"))
}

// Files and folders stand in each other's way too.
func TestMergeKeepsIgnoredFilesWhereAFolderComes(t *testing.T) {
	for _, mine := range []string{"cache", "cache/deep/settings"} {
		dir, session := newHistoryEditingSession(t)
		writeHistoryCommit(t, dir, "base.txt", "base\n", "base")
		runGit(t, dir, "checkout", "-q", "-b", "topic")
		theirs := "cache"
		if mine == "cache" {
			theirs = "cache/settings"
			if err := os.Mkdir(filepath.Join(dir, "cache"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeHistoryCommit(t, dir, theirs, "theirs\n", "theirs")
		runGit(t, dir, "checkout", "-q", "-")
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, mine)), 0o755); err != nil {
			t.Fatal(err)
		}
		ignoredMine(t, dir, mine)
		kept(t, dir, mine, gitOutput(t, dir, "rev-parse", "HEAD"), session.(MergeMethodSession).MergeBranchWith(t.Context(), "topic", MergeCommit))
	}
}

func TestWorktreePullKeepsAnIgnoredFileInItsWay(t *testing.T) {
	dir, session := remoteAhead(t)
	ignoredMine(t, dir, "new.txt")
	head := gitOutput(t, dir, "rev-parse", "HEAD")
	kept(t, dir, "new.txt", head, session.(interface {
		PullWorktree(context.Context, string) error
	}).PullWorktree(t.Context(), dir))
	if err := os.Remove(filepath.Join(dir, "new.txt")); err != nil {
		t.Fatal(err)
	}
	if err := session.(interface {
		PullWorktree(context.Context, string) error
	}).PullWorktree(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	if now := gitOutput(t, dir, "rev-parse", "HEAD"); now == head {
		t.Error("the worktree was not pulled")
	}
}

// withLocalConfig has a branch topic whose first commit adds local.cfg, and
// ignores a local.cfg of its own on the branch checked out.
func withLocalConfig(t *testing.T) (dir string, session FullSession, topic Commit) {
	t.Helper()
	dir, session = newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "base.txt", "base\n", "base")
	runGit(t, dir, "checkout", "-q", "-b", "topic")
	writeHistoryCommit(t, dir, "local.cfg", "theirs\n", "add the config")
	topic = commitAt(t, dir, "topic")
	runGit(t, dir, "checkout", "-q", "-")
	writeHistoryCommit(t, dir, "own.txt", "own\n", "own work")
	ignoredMine(t, dir, "local.cfg")
	return dir, session, topic
}

func commitAt(t *testing.T, dir, revision string) Commit {
	t.Helper()
	hash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", revision))
	return Commit{Hash: hash, ShortHash: hash[:7], Parents: strings.Fields(gitOutput(t, dir, "log", "-1", "--format=%P", revision))}
}

// Every way to another commit stops before an ignored file, and goes on once it
// is out of the way.
func TestMovingAwayKeepsAnIgnoredFile(t *testing.T) {
	type move = func(*testing.T, string, FullSession, Commit) error
	moves := map[string]move{
		"checkout": func(t *testing.T, _ string, s FullSession, _ Commit) error {
			return s.CheckoutBranch(t.Context(), "topic")
		},
		"checkout a commit": func(t *testing.T, _ string, s FullSession, c Commit) error {
			return s.(*gitSession).CheckoutCommit(t.Context(), c)
		},
		"create a branch": func(t *testing.T, _ string, s FullSession, _ Commit) error {
			return s.CreateBranch(t.Context(), "new", "topic")
		},
		"rebase": func(t *testing.T, _ string, s FullSession, _ Commit) error {
			return s.(*gitSession).cmd.New([]string{"git", "rebase", "--autostash", "topic"}).Run()
		},
		"rebase onto": func(t *testing.T, _ string, s FullSession, _ Commit) error {
			return s.(*gitSession).cmd.New([]string{"git", "rebase", "--interactive", "--onto", "topic", "HEAD^"}).AddEnvVars("GIT_SEQUENCE_EDITOR=:").Run()
		},
		"cherry-pick": func(t *testing.T, _ string, s FullSession, c Commit) error {
			return s.(*gitSession).CherryPickCommit(t.Context(), c)
		},
		"cherry-pick without a commit": func(t *testing.T, dir string, s FullSession, c Commit) error {
			err := s.(*gitSession).CherryPickWith(t.Context(), []Commit{c}, PickOptions{NoCommit: true})
			if err == nil {
				runGit(t, dir, "commit", "-qm", "picked")
			}
			return err
		},
		"keep reset": func(t *testing.T, _ string, s FullSession, c Commit) error {
			return s.(*gitSession).resetKeepingWork(c.Hash)
		},
	}
	for name, move := range moves {
		t.Run(name, func(t *testing.T) {
			dir, session, topic := withLocalConfig(t)
			head := gitOutput(t, dir, "rev-parse", "HEAD")
			kept(t, dir, "local.cfg", head, move(t, dir, session, topic))
			if branches := gitOutput(t, dir, "branch", "--list", "new"); branches != "" {
				t.Errorf("a branch was left: %q", branches)
			}
			if err := os.Remove(filepath.Join(dir, "local.cfg")); err != nil {
				t.Fatal(err)
			}
			if err := move(t, dir, session, topic); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(filepath.Join(dir, "local.cfg")); string(got) != "theirs\n" {
				t.Errorf("local.cfg = %q", got)
			}
		})
	}
}

// A commit that stops tracking a file brings it back when it is reverted, and
// so does a rewrite of anything before it, only to delete it again.
func TestRewritingKeepsAFileNoLongerTracked(t *testing.T) {
	setup := func(t *testing.T) (string, *gitSession) {
		dir, session := newHistoryEditingSession(t)
		writeHistoryCommit(t, dir, "base.txt", "base\n", "base")
		writeHistoryCommit(t, dir, "early.txt", "early\n", "early work")
		writeHistoryCommit(t, dir, "local.cfg", "shared\n", "config")
		runGit(t, dir, "rm", "--cached", "-q", "local.cfg")
		runGit(t, dir, "commit", "-qm", "stop tracking the config")
		writeHistoryCommit(t, dir, "late.txt", "late\n", "late work")
		ignoredMine(t, dir, "local.cfg")
		return dir, session.(*gitSession)
	}
	t.Run("revert", func(t *testing.T) {
		dir, s := setup(t)
		head := gitOutput(t, dir, "rev-parse", "HEAD")
		kept(t, dir, "local.cfg", head, s.RevertCommit(t.Context(), commitAt(t, dir, "HEAD^")))
		kept(t, dir, "local.cfg", head, s.RevertCommits(t.Context(), []Commit{commitAt(t, dir, "HEAD"), commitAt(t, dir, "HEAD^")}))
		// Another commit is free to be reverted.
		if err := s.RevertCommit(t.Context(), commitAt(t, dir, "HEAD")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("rewrite", func(t *testing.T) {
		dir, s := setup(t)
		head := gitOutput(t, dir, "rev-parse", "HEAD")
		rebase := func(args ...string) error {
			return s.cmd.New(append([]string{"git", "rebase", "--interactive", "--no-ff"}, args...)).AddEnvVars("GIT_SEQUENCE_EDITOR=:").Run()
		}
		kept(t, dir, "local.cfg", head, rebase("HEAD~3"))
		kept(t, dir, "local.cfg", head, rebase("HEAD~4"))
		kept(t, dir, "local.cfg", head, rebase("--root"))
		// After it, history is free to change.
		if err := rebase("HEAD^"); err != nil {
			t.Fatal(err)
		}
		// And a rebase with nothing to do is no reason to refuse.
		if err := s.cmd.New([]string{"git", "rebase", "HEAD~4"}).Run(); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(filepath.Join(dir, "local.cfg")); string(got) != "mine\n" {
			t.Errorf("local.cfg = %q", got)
		}
	})
}

// Picking a merge compares it with the parent chosen, and with no other.
func TestPickingAMergeKeepsAnIgnoredFile(t *testing.T) {
	dir, session, _ := withLocalConfig(t)
	home := strings.TrimSpace(gitOutput(t, dir, "branch", "--show-current"))
	runGit(t, dir, "worktree", "add", "-q", "-b", "joined", filepath.Join(t.TempDir(), "joined"), home)
	other, _, _ := strings.Cut(strings.Split(gitOutput(t, dir, "worktree", "list", "--porcelain"), "\n\n")[1], "\n")
	other = strings.TrimPrefix(other, "worktree ")
	runGit(t, other, "merge", "-q", "--no-ff", "--no-edit", "topic")
	merge := commitAt(t, dir, "joined")
	s := session.(*gitSession)
	head := gitOutput(t, dir, "rev-parse", "HEAD")
	kept(t, dir, "local.cfg", head, s.CherryPickWith(t.Context(), []Commit{merge}, PickOptions{NoCommit: true, Mainline: 1}))
	// Against the other parent it brings only own.txt.
	if err := s.CherryPickWith(t.Context(), []Commit{merge}, PickOptions{Mainline: 2}); err != nil {
		t.Fatal(err)
	}
}

// A hard reset and a forced checkout go ahead when the file can be had back,
// and stop when nothing is saved.
func TestHardResetNeverLosesAnIgnoredFile(t *testing.T) {
	before := CurrentSafetyLevel()
	t.Cleanup(func() { SetSafetyLevel(before) })
	for _, level := range []SafetyLevel{SafetyFull, SafetyEssential, SafetyOff} {
		for _, force := range []bool{false, true} {
			SetSafetyLevel(level)
			dir, session, topic := withLocalConfig(t)
			s := session.(*gitSession)
			head := gitOutput(t, dir, "rev-parse", "HEAD")
			var err error
			if force {
				err = s.ForceCheckoutCommit(t.Context(), topic)
			} else {
				err = s.ResetToCommit(t.Context(), topic, ResetHard)
			}
			if level == SafetyOff {
				kept(t, dir, "local.cfg", head, err)
				continue
			}
			if err != nil {
				t.Fatalf("level %v, force %v: %v", level, force, err)
			}
			operations, err := s.Operations(t.Context())
			if err != nil || len(operations) == 0 {
				t.Fatalf("level %v, force %v: operations %v, %v", level, force, operations, err)
			}
			if err := s.UndoOperation(t.Context(), operations[0].ID); err != nil {
				t.Fatalf("level %v, force %v: undo: %v", level, force, err)
			}
			if got, _ := os.ReadFile(filepath.Join(dir, "local.cfg")); string(got) != "mine\n" {
				t.Errorf("level %v, force %v: after undo local.cfg = %q", level, force, got)
			}
		}
	}
}

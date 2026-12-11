package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGitCommandAllowedInJJ(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"git", "status", "--porcelain=v2"}, true},
		{[]string{"git", "-c", "core.quotepath=false", "log", "--all"}, true},
		{[]string{"git", "--no-optional-locks", "diff", "HEAD"}, true},
		{[]string{"git", "fetch", "origin"}, true},
		{[]string{"git", "push", "origin", "main"}, true},
		{[]string{"git", "tag", "-a", "v1", "-m", "v1"}, true},
		{[]string{"git", "config", "--local", "--get-regexp", "^remote"}, true},
		{[]string{"git", "config", "user.name", "x"}, false},
		{[]string{"git", "branch", "--list"}, true},
		{[]string{"git", "branch", "--contains", "abc"}, true},
		{[]string{"git", "branch", "feature"}, false},
		{[]string{"git", "branch", "-D", "feature"}, false},
		{[]string{"git", "stash", "list"}, true},
		{[]string{"git", "stash", "push"}, false},
		{[]string{"git", "worktree", "list", "--porcelain"}, true},
		{[]string{"git", "worktree", "add", "x"}, false},
		{[]string{"git", "apply", "--check", "p.patch"}, true},
		{[]string{"git", "apply", "--cached", "p.patch"}, false},
		{[]string{"git", "hash-object", "-w", "--stdin"}, false},
		{[]string{"git", "symbolic-ref", "HEAD"}, true},
		{[]string{"git", "symbolic-ref", "HEAD", "refs/heads/x"}, false},
		{[]string{"git", "commit", "-m", "x"}, false},
		{[]string{"git", "add", "a.txt"}, false},
		{[]string{"git", "checkout", "main"}, false},
		{[]string{"git", "rebase", "main"}, false},
		{[]string{"git", "update-ref", "refs/x", "abc"}, false},
		{[]string{"git", "--version"}, true},
		{[]string{"jj", "log"}, true},
	}
	for _, c := range cases {
		if got := gitCommandAllowedInJJ(c.args); got != c.want {
			t.Errorf("gitCommandAllowedInJJ(%q) = %v, want %v", c.args, got, c.want)
		}
	}
}

// newJJRepository makes a colocated jj repository with one described commit
// under the bookmark main and an uncommitted new file in the working copy.
func newJJRepository(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("jj"); err != nil {
		if os.Getenv("LAZYGITGO_TEST_REQUIRE_JJ") == "1" {
			t.Fatalf("jj is required: %v", err)
		}
		t.Skip("jj is not installed")
	}
	config := filepath.Join(t.TempDir(), "jj.toml")
	if err := os.WriteFile(config, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JJ_CONFIG", config)
	t.Setenv("JJ_USER", "Test User")
	t.Setenv("JJ_EMAIL", "test@example.com")
	dir := t.TempDir()
	runJJ(t, dir, "git", "init", "--colocate")
	writeFile(t, filepath.Join(dir, "a.txt"), "a\n")
	runJJ(t, dir, "commit", "-m", "first")
	runJJ(t, dir, "bookmark", "create", "main", "-r", "@-")
	writeFile(t, filepath.Join(dir, "new.txt"), "n\n")
	return dir
}

func runJJ(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.Command("jj", append([]string{"--quiet"}, args...)...)
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("jj %v: %v\n%s", args, err, output)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func openJJ(t *testing.T, dir string, enabled bool) FullSession {
	t.Helper()
	SetJJEnabled(enabled)
	t.Cleanup(func() { SetJJEnabled(false) })
	session, err := Opener{}.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return session.(FullSession)
}

func TestJJSessionReadsHistoryWithJJ(t *testing.T) {
	dir := newJJRepository(t)
	session := openJJ(t, dir, true)
	ctx := context.Background()

	if !session.(*gitSession).JJ() {
		t.Fatal("JJ() = false in a colocated jj repository")
	}
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Branch != "main" {
		t.Errorf("Branch = %q, want main, the bookmark of the working copy's parent", snapshot.Branch)
	}
	if !slices.ContainsFunc(snapshot.Files, func(f File) bool { return f.Path == "new.txt" }) {
		t.Errorf("Files = %+v, want new.txt from the working-copy commit", snapshot.Files)
	}
	if len(snapshot.Commits) != 2 {
		t.Fatalf("Commits = %+v, want the working-copy commit and its parent", snapshot.Commits)
	}
	wc, first := snapshot.Commits[0], snapshot.Commits[1]
	if !wc.WorkingCopy || wc.ChangeID == "" || wc.Empty || !slices.Contains(wc.Parents, first.Hash) {
		t.Errorf("working-copy commit = %+v", wc)
	}
	if first.Subject != "first" || !slices.Contains(first.Refs, CommitRef{Name: "main", Kind: CommitRefBranch}) {
		t.Errorf("first commit = %+v", first)
	}
	if len(snapshot.Reflog) == 0 || snapshot.Reflog[0].Subject == "" {
		t.Errorf("Reflog = %+v, want jj's operation log", snapshot.Reflog)
	}

	page, err := session.RecentCommits(ctx, 1, 1)
	if err != nil || len(page) != 1 || page[0].Hash != first.Hash {
		t.Errorf("RecentCommits(1, 1) = %+v, %v; want the parent commit", page, err)
	}
	if len(snapshot.Reflog) > 0 {
		if snapshot.Reflog[0].OperationID == "" || snapshot.Reflog[0].Hash != "" {
			t.Errorf("Reflog[0] = %+v, want an operation entry", snapshot.Reflog[0])
		}
		// The ID of an operation names no Git object: no files, and no Git error.
		operation := snapshot.Reflog[0]
		if files, err := session.CommitFiles(ctx, operation); err != nil || files == nil || len(files) != 0 {
			t.Errorf("CommitFiles(operation) = %+v, %v; want none", files, err)
		}
		if files, err := session.(AllCommitFilesSession).CommitFilesAll(ctx, operation); err != nil || len(files) != 0 {
			t.Errorf("CommitFilesAll(operation) = %+v, %v; want none", files, err)
		}
		if files, large, err := session.(CappedCommitFilesSession).CommitFilesCapped(ctx, operation); err != nil || large || len(files) != 0 {
			t.Errorf("CommitFilesCapped(operation) = %+v, %v, %v; want none", files, large, err)
		}
		if count, err := session.(CommitFileCountSession).CommitFileCount(ctx, operation); err != nil || count != 0 {
			t.Errorf("CommitFileCount(operation) = %d, %v; want 0", count, err)
		}
	}
	files, err := session.CommitFiles(ctx, wc)
	if err != nil || !slices.ContainsFunc(files, func(f CommitFile) bool { return f.Path == "new.txt" }) {
		t.Errorf("CommitFiles(@) = %+v, %v; Git reads the jj commit by its hash", files, err)
	}
}

func TestJJSessionRefusesGitMutations(t *testing.T) {
	dir := newJJRepository(t)
	session := openJJ(t, dir, true)
	ctx := context.Background()
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.StageAll(ctx); !errors.Is(err, ErrJJReadOnly) {
		t.Errorf("StageAll = %v, want ErrJJReadOnly", err)
	}
	if err := session.CreateBranch(ctx, "feature", snapshot.Commits[0].Hash); !errors.Is(err, ErrJJReadOnly) {
		t.Errorf("CreateBranch = %v, want ErrJJReadOnly", err)
	}
	if err := session.CreateTag(ctx, "v1", "", "", false); err != nil {
		t.Errorf("CreateTag = %v, want tags to stay allowed", err)
	}
}

func TestJJSessionOffReadsWithGit(t *testing.T) {
	dir := newJJRepository(t)
	session := openJJ(t, dir, false)
	if session.(*gitSession).JJ() {
		t.Fatal("JJ() = true with jj turned off")
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, commit := range snapshot.Commits {
		if commit.ChangeID != "" {
			t.Fatalf("commit %+v has a change ID with jj turned off", commit)
		}
	}
	if err := session.StageAll(context.Background()); err != nil {
		t.Errorf("StageAll = %v, want Git to stage with jj turned off", err)
	}
}

// An app started from Finder or the Dock gets a short PATH without the
// package manager folders; jj must still be found there.
func TestJJSessionFindsJJOutsidePATH(t *testing.T) {
	dir := newJJRepository(t)
	found, err := findHostingProgram("jj", jjDirectories())
	if err != nil {
		t.Skip("jj is not in a fallback folder")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(found) == filepath.Dir(git) {
		// macOS ships its own git in /usr/bin.
		git, _ = exec.LookPath("/usr/bin/git")
	}
	if git == "" || filepath.Dir(found) == filepath.Dir(git) {
		t.Skip("jj and git share a folder, so PATH cannot leave jj out")
	}
	t.Setenv("PATH", filepath.Dir(git))
	session := openJJ(t, dir, true)
	if !session.(*gitSession).JJ() {
		t.Fatalf("jj at %s was not found with PATH=%s", found, filepath.Dir(git))
	}
}

func TestJJViewKeepsHistoryAndReflogOnOneOperation(t *testing.T) {
	dir := newJJRepository(t)
	session := openJJ(t, dir, true)
	ctx := context.Background()
	before, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	old := before.Commits[1]
	runJJ(t, dir, "describe", "-r", "main", "-m", "rewritten & kept")
	after, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after.Commits[1].Hash == old.Hash || after.Commits[1].ChangeID != old.ChangeID {
		t.Fatalf("rewrite did not retain the change ID: before %v, after %v", old, after.Commits[1])
	}

	filters := []CommitFilter{
		{Query: "first", Limit: 10},
		{Query: old.Hash, Limit: 10, Topological: true},
		{Query: "rewritten & kept", Author: "test user", Path: "a.txt", Limit: 10},
		{Branch: "refs/heads/main", Limit: 10},
		{Branch: "@", Limit: 10, Topological: true},
	}
	want := []int{0, 0, 1, 1, 2}
	search := session
	for i, filter := range filters {
		commits, err := search.SearchCommits(after.ReadContext(ctx), filter)
		if err != nil || len(commits) != want[i] {
			t.Errorf("search %+v: %v, %v, want %d results", filter, commits, err, want[i])
		}
		if slices.ContainsFunc(commits, func(commit Commit) bool { return commit.Hash == old.Hash }) {
			t.Errorf("search %+v leaked a hidden commit", filter)
		}
	}
	explicit, err := search.SearchCommits(after.ReadContext(ctx), CommitFilter{Query: old.Hash, OnlyCommit: true, Limit: 10})
	if err != nil || len(explicit) != 1 || explicit[0].Hash != old.Hash {
		t.Errorf("explicit old version: %v, %v", explicit, err)
	}
	page, err := session.RecentCommits(before.ReadContext(ctx), 1, 1)
	if err != nil || len(page) != 1 || page[0].Hash != old.Hash {
		t.Errorf("older page moved after rewrite: %v, %v", page, err)
	}
	reflog, err := session.(ReflogSession).Reflog(before.ReadContext(ctx), 1, 0)
	if err != nil || len(reflog) != 1 || reflog[0].OperationID != before.Reflog[0].OperationID {
		t.Fatalf("operation page moved after rewrite: %v, %v", reflog, err)
	}
	detail, err := session.(OperationDetailsSession).OperationDetails(after.ReadContext(ctx), reflog[0].OperationID)
	if err != nil || !strings.Contains(detail, reflog[0].Subject) {
		t.Errorf("operation detail: %q, %v", detail, err)
	}
}

func TestJJChangesUsesMergedParentsAndNativeConflicts(t *testing.T) {
	dir := newJJRepository(t)
	runJJ(t, dir, "new", "main")
	writeFile(t, filepath.Join(dir, "a.txt"), "left\n")
	writeFile(t, filepath.Join(dir, "left.txt"), "left only\n")
	runJJ(t, dir, "commit", "-m", "left")
	runJJ(t, dir, "bookmark", "create", "left", "-r", "@-")
	runJJ(t, dir, "new", "main")
	writeFile(t, filepath.Join(dir, "a.txt"), "right\n")
	writeFile(t, filepath.Join(dir, "right.txt"), "right only\n")
	runJJ(t, dir, "commit", "-m", "right")
	runJJ(t, dir, "bookmark", "create", "right", "-r", "@-")
	runJJ(t, dir, "new", "left", "right")
	writeFile(t, filepath.Join(dir, "both: & parents.txt"), "merge edit\n")

	session := openJJ(t, dir, true)
	ctx := context.Background()
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Files) != 2 {
		t.Fatalf("got %+v, want only the merge edit and conflict", snapshot.Files)
	}
	for _, file := range snapshot.Files {
		diff, err := session.Diff(ctx, file, DiffOptions{ContextLines: 3})
		if err != nil {
			t.Fatal(err)
		}
		switch file.Path {
		case "a.txt":
			if !file.JJConflict || !strings.Contains(diff.NewText+diff.Patch, "left") || !strings.Contains(diff.NewText+diff.Patch, "right") {
				t.Errorf("conflict file: %+v, diff: %+v", file, diff)
			}
		case "both: & parents.txt":
			if file.Staged || file.LinesAdded != 1 || !strings.Contains(diff.Patch, "+merge edit") {
				t.Errorf("merge edit: %+v, diff: %+v", file, diff)
			}
		default:
			t.Errorf("unexpected parent-only file: %+v", file)
		}
	}
	if len(snapshot.Commits) == 0 || !snapshot.Commits[0].WorkingCopy || len(snapshot.Commits[0].Parents) != 2 {
		t.Fatalf("missing merge working-copy commit: %+v", snapshot.Commits)
	}
	files, err := session.CommitFiles(ctx, snapshot.Commits[0])
	if err != nil || !slices.ContainsFunc(files, func(file CommitFile) bool { return file.Path == "both: & parents.txt" }) {
		t.Errorf("commit files: %+v, %v", files, err)
	}
}

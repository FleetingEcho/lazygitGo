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
	if lines := strings.Split(text, "\n"); err != nil || len(lines) != 3 || !strings.HasPrefix(lines[0], "(No remote is configured") || !strings.Contains(text, "* main ") || !strings.Contains(text, "origin/main ") {
		t.Errorf("%q %v", text, err)
	}
}

// A branch that another worktree has is told as such, and one without an upstream
// is not taken for one that was never pushed where nothing is known of a server.
func TestChatBranchesTellWorktreesAndRemotes(t *testing.T) {
	dir, beside := t.TempDir(), filepath.Join(t.TempDir(), "coupon test")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Ada", "-c", "user.email=ada@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	opened, err := Opener{}.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	s := opened.(ChatReader)
	if text, err := s.ChatBranches(t.Context()); err != nil || text != "" {
		t.Errorf("no branch yet: %q %v", text, err)
	}
	git("commit", "-q", "--allow-empty", "-m", "first\twith a tab")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	for _, name := range []string{"coupon", "pushed", "tracked", "stacked", "free"} {
		git("branch", name)
	}
	git("branch", "-q", "--set-upstream-to=main", "stacked")
	git("worktree", "add", "-q", beside, "coupon")
	read := func(r ChatReader) (note string, about map[string]string) {
		t.Helper()
		text, err := r.ChatBranches(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(text, "\n")
		about = map[string]string{}
		for _, line := range lines[1:] {
			name, rest, _ := strings.Cut(strings.TrimPrefix(line, "* "), " ")
			about[name] = rest
		}
		return lines[0], about
	}
	note, about := read(s)
	if !strings.Contains(note, "No remote is configured") || strings.Contains(about["free"], "upstream") {
		t.Errorf("without a remote: %q %q", note, about["free"])
	}
	for name, line := range about {
		if held := strings.Contains(line, "checked out in the worktree "); held != (name == "coupon") {
			t.Errorf("%s: %q", name, line)
		}
	}
	if !strings.Contains(about["coupon"], "coupon test: Git does not delete it") || !strings.Contains(about["coupon"], "[merged into main]") || !strings.Contains(about["main"], "first\twith a tab") {
		t.Errorf("%q", about)
	}
	// Seen from the other worktree, it is main that is taken.
	if opened, err = (Opener{}).Open(t.Context(), beside); err != nil {
		t.Fatal(err)
	}
	if _, about := read(opened.(ChatReader)); !strings.Contains(about["main"], "checked out in the worktree ") || strings.Contains(about["coupon"], "checked out") {
		t.Errorf("from the worktree: %q", about)
	}

	git("remote", "add", "origin", "https://example.com/shop.git")
	git("update-ref", "refs/remotes/origin/pushed", "HEAD")
	git("update-ref", "refs/remotes/origin/tracked", "HEAD")
	git("branch", "-q", "--set-upstream-to=origin/tracked", "tracked")
	note, about = read(s)
	if !strings.Contains(note, "Remotes: origin.") || !strings.Contains(note, "as last fetched") {
		t.Errorf("with a remote: %q", note)
	}
	for name, want := range map[string]string{
		"free": "[no upstream, and no branch of this name on a remote", "pushed": "[no upstream, but there is origin/pushed]",
		"stacked": "[its upstream is a local branch", "tracked": "origin/tracked", "origin/pushed": "",
	} {
		if line := about[name]; line == "" || !strings.Contains(line, want) || strings.Contains(line, "upstream") != strings.Contains(want, "upstream") {
			t.Errorf("%s: %q, not %q", name, line, want)
		}
	}
}

func TestChatTracesLinesRenamesAndMerges(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Ada", "-c", "user.email=ada@example.com"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("old.go", "one\ntwo\nthree\nfour\nfive\n")
	git("add", ".")
	git("commit", "-q", "-m", "begin")
	git("branch", "done")
	write("old.go", "one\ntwo\nretry(5)\nfour\nfive\n")
	git("commit", "-qam", "try again")
	git("mv", "old.go", "new.go")
	git("commit", "-q", "-m", "rename it")
	write("new.go", "one\ntwo\nretry(5)\nfour\nsix\n")
	git("commit", "-qam", "last line")
	git("checkout", "-q", "-b", "open")
	git("commit", "-q", "--allow-empty", "-m", "not merged")
	write("new.go", "ONE\ntwo\nretry(5)\nfour\nsix\n")
	opened, err := Opener{}.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	s := opened.(ChatReader)
	ctx := t.Context()
	want := func(text string, err error, has []string, not ...string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		for _, word := range has {
			if !strings.Contains(text, word) {
				t.Errorf("no %q in:\n%s", word, text)
			}
		}
		for _, word := range not {
			if strings.Contains(text, word) {
				t.Errorf("%q in:\n%s", word, text)
			}
		}
	}
	text, err := s.ChatBlame(ctx, ChatBlame{File: "new.go", First: 1, Last: 3})
	want(text, err, []string{"not committed yet\n  1\tONE", "Ada: begin (then in old.go)\n  2\ttwo", "Ada: try again (then in old.go)\n  3\tretry(5)"}, "four")
	text, err = s.ChatBlame(ctx, ChatBlame{File: "new.go", Ref: "main", First: 5})
	want(text, err, []string{"last line\n  5\tsix"}, "committed yet")
	if _, err := s.ChatBlame(ctx, ChatBlame{File: "../x"}); err == nil {
		t.Error("it leaves the repository")
	}

	text, err = s.ChatPickaxe(ctx, ChatPickaxe{Text: "retry(5)", Oldest: true, Most: 5})
	want(text, err, []string{"try again\n    in old.go"}, "rename it", "begin", "more")
	text, err = s.ChatPickaxe(ctx, ChatPickaxe{Text: "one|retry", Regexp: true, Oldest: true, Most: 1})
	want(text, err, []string{"begin", "There are more"}, "try again")
	text, err = s.ChatPickaxe(ctx, ChatPickaxe{Text: "^s[ix]+$", Regexp: true, Most: 5})
	want(text, err, []string{"last line", "in new.go"}, "begin", "more")
	text, err = s.ChatPickaxe(ctx, ChatPickaxe{Text: "never there", Most: 5})
	if want(text, err, nil); text != "" {
		t.Errorf("%q", text)
	}

	text, err = s.ChatLog(ctx, ChatLog{File: "new.go", Most: 10})
	want(text, err, []string{"begin", "try again", "rename it\n    renamed here from old.go to new.go", "last line"}, "M\t", "not merged")
	text, err = s.ChatLog(ctx, ChatLog{File: "new.go", Words: "BEGIN", Most: 10})
	want(text, err, []string{"begin"}, "rename it")

	text, err = s.ChatBranches(ctx)
	want(text, err, []string{"[merged into main]"}, "refs/")
	for _, line := range strings.Split(text, "\n") {
		if merged := strings.Contains(line, "[merged"); merged != strings.HasPrefix(line, "done ") {
			t.Errorf("%q", line)
		}
	}
	plan, err := s.(interface {
		PreviewRebasePlan(ctx context.Context, target, branch string) (RebasePlan, error)
	}).PreviewRebasePlan(ctx, "done", "main")
	if err != nil || len(plan.Steps) != 3 || plan.Steps[0].Subject != "try again" || plan.HeadSHA != git("rev-parse", "main") {
		t.Errorf("%+v %v", plan, err)
	}
}

// One look has all that is uncommitted, and a branch merged here alone is not told
// as merged on the server.
func TestChatTellsAllThatIsUncommittedAndWhereABranchIsMerged(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Ada", "-c", "user.email=ada@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write(".gitignore", "secret.txt\n")
	write("a.txt", "one\n")
	git("add", ".")
	git("commit", "-q", "-m", "first")
	git("branch", "both")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	write("a.txt", "two\n")
	git("commit", "-qam", "second")
	git("branch", "here")
	git("checkout", "-q", "-b", "ahead")
	git("commit", "-q", "--allow-empty", "-m", "third")
	git("branch", "open")
	git("checkout", "-q", "main")
	opened, err := Opener{}.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	s := opened.(ChatReader)
	if text, err := s.ChatDiff(t.Context(), ChatDiff{All: true}); err != nil || text != "" {
		t.Errorf("nothing is changed: %q %v", text, err)
	}
	merged := func(name string) string {
		t.Helper()
		text, err := s.ChatBranches(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, name+" ") {
				_, where, _ := strings.Cut(line, "[merged into ")
				return strings.TrimSuffix(where, "]")
			}
		}
		t.Fatalf("no %s in %s", name, text)
		return ""
	}
	for name, want := range map[string]string{"both": "main", "here": "the local main, but not into origin/main", "open": "", "origin/main": ""} {
		if got := merged(name); got != want {
			t.Errorf("%s is merged into %q, not %q", name, got, want)
		}
	}
	git("update-ref", "refs/remotes/origin/main", "ahead")
	if got := merged("open"); got != "origin/main, but not into the local main" {
		t.Errorf("merged on the server alone: %q", got)
	}

	write("a.txt", "staged\n")
	git("add", "a.txt")
	write("a.txt", "not staged\n")
	write("new.txt", "brand new\n")
	write("big.txt", strings.Repeat("long line\n", 2000))
	write("bin.dat", "a\x00b")
	write("secret.txt", "hidden\n")
	all, err := s.ChatDiff(t.Context(), ChatDiff{All: true})
	for _, want := range []string{"New files, not added", "Staged, for the next commit", "+staged", "Changed, but not staged", "+not staged", "--- new.txt\nbrand new", "a binary file of 3 bytes", "(Cut here, at 8000 of 20000 bytes"} {
		if err != nil || !strings.Contains(all, want) {
			t.Errorf("no %q (%v) in %.2000s", want, err, all)
		}
	}
	if strings.Contains(all, "secret") || strings.Contains(all, "hidden") {
		t.Error("an ignored file is told")
	}
	if text, err := s.ChatDiff(t.Context(), ChatDiff{All: true, Names: true}); err != nil || !strings.Contains(text, "new.txt") || strings.Contains(text, "brand new") {
		t.Errorf("by name: %q %v", text, err)
	}
	if text, err := s.ChatDiff(t.Context(), ChatDiff{All: true, File: "new.txt"}); err != nil || !strings.Contains(text, "brand new") || strings.Contains(text, "a.txt") {
		t.Errorf("one file: %q %v", text, err)
	}
	if text, err := s.ChatDiff(t.Context(), ChatDiff{}); err != nil || !strings.Contains(text, "+not staged") || strings.Contains(text, "new.txt") {
		t.Errorf("what is not staged: %q %v", text, err)
	}
}

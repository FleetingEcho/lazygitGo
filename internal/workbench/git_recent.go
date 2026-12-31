package workbench

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
)

// Recent is which commits of a repository's branches ReadRecent looks for.
type Recent struct {
	// Author keeps the commits whose author holds this text, and Message those
	// whose message does; both ignore case and read as plain text.
	Author, Message string
	// Since and Until are dates as Git reads them.
	Since, Until string
	// Heads are more commits to begin from: those of detached worktrees.
	Heads []string
	Most  int
}

// RecentCommit is a commit with a branch that holds it.
type RecentCommit struct {
	Commit
	// Branch is one of the local branches that have the commit, "" for one that
	// only a detached worktree has.
	Branch string
}

// ReadRecent lists the latest commits of all local branches, by when they were
// committed, and those that only a detached worktree has.
func (g Git) ReadRecent(ctx context.Context, dir string, want Recent) ([]RecentCommit, error) {
	commits, err := g.readRecent(ctx, dir, want, "--branches")
	if err != nil || len(want.Heads) == 0 {
		return commits, err
	}
	// Read together, a commit of a branch could be told by such a head instead.
	// A worktree may have moved on since its head was read.
	loose, err := g.readRecent(ctx, dir, want, append(append([]string{"--ignore-missing"}, want.Heads...), "--not", "--branches")...)
	if err != nil {
		return nil, err
	}
	for i := range loose {
		loose[i].Branch = ""
	}
	commits = append(commits, loose...)
	slices.SortStableFunc(commits, func(a, b RecentCommit) int { return cmp.Compare(b.At, a.At) })
	return commits[:min(len(commits), want.Most)], nil
}

func (g Git) readRecent(ctx context.Context, dir string, want Recent, from ...string) ([]RecentCommit, error) {
	args := []string{"log", "--date-order", "-n", strconv.Itoa(want.Most), "--no-color", "--no-show-signature",
		"--format=%H%x00%h%x00%ct%x00%an%x00%ae%x00%S%x00%s", "--regexp-ignore-case", "--fixed-strings"}
	for _, option := range [][2]string{{"--author=", want.Author}, {"--grep=", want.Message}, {"--since=", want.Since}, {"--until=", want.Until}} {
		if option[1] != "" {
			args = append(args, option[0]+option[1])
		}
	}
	out, err := g.output(ctx, dir, append(append(args, from...), "--")...)
	if err != nil {
		return nil, err
	}
	var commits []RecentCommit
	for line := range strings.Lines(string(out)) {
		f := strings.SplitN(strings.TrimSuffix(line, "\n"), "\x00", 7)
		if len(f) < 7 {
			continue
		}
		at, _ := strconv.ParseInt(f[2], 10, 64)
		commits = append(commits, RecentCommit{Commit{Hash: f[0], Short: f[1], At: at, Author: f[3], Email: f[4], Subject: f[6]}, strings.TrimPrefix(f[5], "refs/heads/")})
	}
	return commits, nil
}

// UserEmail is the address new commits get in a folder, "" where none is set.
func (g Git) UserEmail(ctx context.Context, dir string) string {
	out, err := g.output(ctx, dir, "config", "user.email")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

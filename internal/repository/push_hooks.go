package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/models"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
)

// PushHookRequest says which facts the enabled hooks need beyond the commits.
type PushHookRequest struct {
	// Branch is the local branch to check, "" for the one checked out.
	Branch            string
	Force, FollowTags bool
	Behind, Diff      bool
}

// PushHookSession reads the facts a push is judged by, for the app's own
// pre-push hooks. It is lighter than PushReview: one log of the outgoing
// commits and nothing per file, and the rest only when a hook asks.
type PushHookSession interface {
	PushHookFacts(context.Context, PushHookRequest) (hooks.Facts, error)
}

var (
	// PushHookCommitLimit is the most outgoing commits a hook reads; the push's
	// whole count is still known.
	PushHookCommitLimit = 2000
	// PushHookDiffBytes is the most of the changes a secrets check reads. The
	// read stops there, so a huge push costs no more than a small one.
	PushHookDiffBytes = 4 << 20
)

const pushHookFormat = "--format=%x01%H%x00%P%x00%an%x00%ae%x00%cn%x00%ce%x00%s%x00" +
	"%(trailers:key=Co-authored-by,valueonly,unfold,separator=%x1f)%x00"

func (s *gitSession) PushHookFacts(ctx context.Context, req PushHookRequest) (hooks.Facts, error) {
	var f hooks.Facts
	if err := ctx.Err(); err != nil {
		return f, err
	}
	branch, err := s.hookBranch(req.Branch)
	if err != nil {
		return f, err
	}
	to, err := s.pushDestinationOf(branch.Name, branch.PushRemote, branch.PushBranch, branch.UpstreamRemote)
	if err != nil {
		return f, err
	}
	f.Branch, f.Remote, f.Target = branch.Name, to.remote, to.target
	f.Force, f.FollowTags = req.Force, req.FollowTags
	if f.Head, err = s.gitText("rev-parse", "--verify", "refs/heads/"+branch.Name); err != nil {
		return f, errors.New("the branch has no commits yet")
	}
	f.RemoteHead, _ = s.gitText("rev-parse", "--verify", "--quiet", "refs/remotes/"+f.Remote+"/"+f.Target)
	f.NewBranch = f.RemoteHead == ""
	outgoing := []string{f.Head, "^" + f.RemoteHead}
	if f.NewBranch {
		outgoing = []string{f.Head, "--not", "--remotes=" + f.Remote}
	}
	// Who Git would commit as. A missing identity leaves it empty, which the
	// checks that compare against it take as nothing to compare.
	if ident, err := s.gitText("var", "GIT_AUTHOR_IDENT"); err == nil {
		f.User = parseIdent(ident)
	}

	args := append([]string{"git", "log", "--max-count=" + strconv.Itoa(PushHookCommitLimit), "--no-show-signature",
		"--topo-order", pushHookFormat}, outgoing...)
	command, err := s.commandContext(ctx, append(args, "--"))
	if err != nil {
		return f, err
	}
	output, err := s.runWithOutputContext(ctx, command.DontLog())
	if err != nil {
		return f, fmt.Errorf("read the outgoing commits: %w", err)
	}
	var parents []string
	f.Commits, parents = parsePushHookLog(output)
	f.Total = len(f.Commits)
	if f.Total >= PushHookCommitLimit {
		count, err := s.gitText(append(append([]string{"rev-list", "--count"}, outgoing...), "--")...)
		if err == nil {
			f.Total, _ = strconv.Atoi(count)
		}
	}
	if err := ctx.Err(); err != nil {
		return f, err
	}
	if req.Behind && !f.NewBranch {
		if count, err := s.gitText("rev-list", "--count", f.Head+".."+f.RemoteHead, "--"); err == nil {
			f.Behind, _ = strconv.Atoi(count)
		}
	}
	if req.Diff && f.Total > 0 {
		base := emptyTreeHash
		if f.RemoteHead != "" {
			if mb, err := s.gitText("merge-base", f.RemoteHead, f.Head); err == nil && mb != "" {
				base = mb
			}
		} else if n := len(parents); n > 0 && parents[n-1] != "" {
			base = parents[n-1]
		}
		f.Added, f.AddedTruncated = s.addedLines(ctx, base, f.Head)
	}
	return f, ctx.Err()
}

// hookBranch is the branch named, or the one checked out.
func (s *gitSession) hookBranch(name string) (*models.Branch, error) {
	if name == "" {
		branch, err := s.currentBranch()
		if err != nil {
			return nil, err
		}
		if branch.DetachedHead {
			return nil, errors.New("no branch is checked out")
		}
		return branch, nil
	}
	branches, err := s.localBranches()
	if err != nil {
		return nil, err
	}
	for _, branch := range branches {
		if branch.Name == name && !branch.DetachedHead {
			return branch, nil
		}
	}
	return nil, fmt.Errorf("no branch named %s", name)
}

// parsePushHookLog reads the log of pushHookFormat. It also returns the first
// parent of each commit, which the diff base is taken from.
func parsePushHookLog(output string) ([]hooks.Commit, []string) {
	var commits []hooks.Commit
	var parents []string
	for record := range strings.SplitSeq(output, "\x01") {
		fields := strings.Split(record, "\x00")
		if len(fields) < 8 || strings.TrimSpace(fields[0]) == "" {
			continue
		}
		hash := strings.TrimSpace(fields[0])
		first, _, _ := strings.Cut(strings.TrimSpace(fields[1]), " ")
		commit := hooks.Commit{
			Hash: hash, Parents: len(strings.Fields(fields[1])), Subject: fields[6],
			Author:    hooks.Person{Name: fields[2], Email: fields[3]},
			Committer: hooks.Person{Name: fields[4], Email: fields[5]},
		}
		for co := range strings.SplitSeq(fields[7], "\x1f") {
			if person, ok := parsePerson(co); ok {
				commit.CoAuthors = append(commit.CoAuthors, person)
			}
		}
		commits = append(commits, commit)
		parents = append(parents, first)
	}
	return commits, parents
}

// parsePerson reads "Name <email>", the form of a Co-authored-by trailer.
func parsePerson(text string) (hooks.Person, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return hooks.Person{}, false
	}
	open := strings.LastIndex(text, "<")
	close := strings.LastIndex(text, ">")
	if open < 0 || close < open {
		return hooks.Person{Name: text}, true
	}
	return hooks.Person{Name: strings.TrimSpace(text[:open]), Email: strings.TrimSpace(text[open+1 : close])}, true
}

// parseIdent reads the output of git var GIT_AUTHOR_IDENT: Name <email> time zone.
func parseIdent(text string) hooks.Person {
	end := strings.LastIndex(text, ">")
	if end < 0 {
		return hooks.Person{}
	}
	person, _ := parsePerson(text[:end+1])
	return person
}

// addedLines reads the lines the push adds, as "+++ b/path" headers and "+"
// lines, and stops once PushHookDiffBytes have been read, which truncated
// reports. Nothing else of the diff is kept.
func (s *gitSession) addedLines(ctx context.Context, base, head string) (string, bool) {
	args := []string{"git", "diff", "--unified=0", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames",
		"--diff-filter=AMT", "--no-show-signature", base, head, "--"}
	command, err := s.commandContext(ctx, args)
	if err != nil {
		return "", false
	}
	var out strings.Builder
	truncated := false
	keep := func(line string) bool {
		switch {
		case strings.HasPrefix(line, "+++ b/"):
			return true
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			return true
		}
		return false
	}
	if s.remote != nil {
		text, err := s.runWithOutputContext(ctx, command.DontLog())
		if err != nil {
			return "", false
		}
		for line := range strings.SplitSeq(text, "\n") {
			if keep(line) {
				if out.Len()+len(line) > PushHookDiffBytes {
					return out.String(), true
				}
				out.WriteString(line + "\n")
			}
		}
		return out.String(), false
	}
	_ = command.DontLog().RunAndProcessLines(func(line string) (bool, error) {
		if ctx.Err() != nil {
			return true, nil
		}
		if keep(line) {
			if out.Len()+len(line) > PushHookDiffBytes {
				truncated = true
				return true, nil
			}
			out.WriteString(line)
			out.WriteByte('\n')
		}
		return false, nil
	})
	return out.String(), truncated
}

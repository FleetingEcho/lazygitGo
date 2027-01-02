package repository

import (
	"context"
	"strconv"
	"strings"
)

// Standing is how a repository stands, read anew from Git.
type Standing struct {
	// Head is "" before the first commit, and Branch for a detached HEAD.
	Head, Branch, Upstream string
	// UpstreamHead is the commit Upstream is at, as this repository knows it.
	UpstreamHead string
	// upstreamRef is the whole name of Upstream.
	upstreamRef string
	// Ahead is how many commits Upstream does not have, -1 where that is unknown.
	Ahead     int
	Conflicts []string
	// Operation is the merge, rebase or the like under way, "" for none, and
	// Origin the commit it began at, if Git says so.
	Operation, Origin string
}

// Standing leaves out everything that takes long in a large repository.
func (s *gitSession) Standing(ctx context.Context) (Standing, error) {
	// The operation comes first: one that ends in between has moved HEAD by then.
	operation, err := s.OperationState(ctx)
	if err != nil {
		return Standing{}, err
	}
	output, err := s.chatGit(ctx, "status", "--porcelain=v2", "--branch", "--untracked-files=no", "--ignore-submodules=all", "-z")
	if err != nil {
		return Standing{}, err
	}
	standing := parseStanding(output)
	// Without a count the upstream is gone, and has no commit to read.
	if standing.Upstream != "" && standing.Ahead >= 0 {
		hash, err := s.chatGit(ctx, "rev-parse", "--verify", "@{upstream}^{commit}")
		if err != nil {
			return Standing{}, err
		}
		name, err := s.chatGit(ctx, "rev-parse", "--symbolic-full-name", "@{upstream}")
		if err != nil {
			return Standing{}, err
		}
		standing.UpstreamHead, standing.upstreamRef = strings.TrimSpace(hash), strings.TrimSpace(name)
	}
	if standing.Ahead != 0 && standing.Branch != "" && standing.Head != "" {
		if err := s.standAtNamesake(ctx, &standing); err != nil {
			return Standing{}, err
		}
	}
	standing.Operation, standing.Origin = string(operation.Type), operation.OrigSHA
	return standing, nil
}

// standAtNamesake takes the branch of the same name at a remote for the upstream
// where the branch has none, or where that one lacks its commits: a push such as
// "git push origin HEAD" sets no upstream, and one begun from origin/main has that.
func (s *gitSession) standAtNamesake(ctx context.Context, standing *Standing) error {
	output, err := s.chatGit(ctx, "for-each-ref", "--format=%(objectname) %(refname)", "refs/remotes/*/"+standing.Branch)
	if err != nil {
		return err
	}
	for line := range strings.Lines(output) {
		hash, name, _ := strings.Cut(strings.TrimSpace(line), " ")
		has, err := s.commitWithin(ctx, standing.Head, hash)
		if err != nil {
			return err
		}
		if has || standing.Upstream == "" {
			standing.Upstream, standing.upstreamRef, standing.UpstreamHead = strings.TrimPrefix(name, "refs/remotes/"), name, hash
		}
		if has {
			standing.Ahead = 0
			return nil
		}
	}
	return nil
}

func parseStanding(output string) Standing {
	standing := Standing{Ahead: -1}
	records := strings.Split(output, "\x00")
	for i := 0; i < len(records); i++ {
		kind, rest, _ := strings.Cut(records[i], " ")
		switch kind {
		case "2":
			i++ // the name it had before
		case "u":
			// Ten fields, and the path, which may have spaces.
			if fields := strings.SplitN(rest, " ", 10); len(fields) == 10 {
				standing.Conflicts = append(standing.Conflicts, fields[9])
			}
		case "#":
			name, value, _ := strings.Cut(rest, " ")
			switch name {
			case "branch.oid":
				if value != "(initial)" {
					standing.Head = value
				}
			case "branch.head":
				if value != "(detached)" {
					standing.Branch = value
				}
			case "branch.upstream":
				standing.Upstream = value
			case "branch.ab":
				ahead, _, _ := strings.Cut(value, " ")
				if count, err := strconv.Atoi(strings.TrimPrefix(ahead, "+")); err == nil {
					standing.Ahead = count
				}
			}
		}
	}
	return standing
}

// Moved is what became of a branch between two readings of it.
type Moved struct {
	// Rewound says that it only lost commits.
	Rewound bool
	// Committed says that a commit was made or amended here, and not reset since.
	// A pull, a rebase and the like are none.
	Committed bool
	// Delivered says that the upstream has the commits the branch had before.
	Delivered bool
	// Pushed says that a push from here moved the upstream.
	Pushed bool
}

// movesRead is how many of a reference's last moves are looked through.
const movesRead = "500"

func (s *gitSession) MovedSince(ctx context.Context, before, now Standing) (Moved, error) {
	var moved Moved
	var err error
	if before.Head != "" && before.Head != now.Head {
		if moved.Rewound, err = s.commitWithin(ctx, now.Head, before.Head); err != nil {
			return Moved{}, err
		}
	}
	if now.UpstreamHead != "" {
		if moved.Delivered, err = s.commitWithin(ctx, before.Head, now.UpstreamHead); err != nil {
			return Moved{}, err
		}
	}
	if before.Head != now.Head {
		moves, kept, err := s.movesSince(ctx, "HEAD", before.Head)
		if err != nil {
			return Moved{}, err
		}
		for _, move := range moves {
			if strings.HasPrefix(move, "reset:") {
				break
			}
			if strings.HasPrefix(move, "commit:") || strings.HasPrefix(move, "commit (") {
				moved.Committed = true
				break
			}
		}
		if !kept {
			// Git keeps no record here. New commits that the upstream lacks were
			// most likely made here.
			grown, err := s.commitWithin(ctx, before.Head, now.Head)
			if err != nil {
				return Moved{}, err
			}
			moved.Committed = grown && now.Ahead != 0
		}
	}
	if now.UpstreamHead != "" && now.UpstreamHead != before.UpstreamHead {
		moves, _, err := s.movesSince(ctx, now.upstreamRef, before.UpstreamHead)
		if err != nil {
			return Moved{}, err
		}
		for _, move := range moves {
			moved.Pushed = moved.Pushed || move == "update by push"
		}
	}
	return moved, nil
}

// commitWithin says that whole has the commit part, as "" is in everything.
func (s *gitSession) commitWithin(ctx context.Context, part, whole string) (bool, error) {
	if part == "" || part == whole {
		return true, nil
	}
	if whole == "" {
		return false, nil
	}
	missing, err := s.chatGit(ctx, "rev-list", "--max-count=1", part, "^"+whole, "--")
	return err == nil && strings.TrimSpace(missing) == "", err
}

// movesSince are the reasons of a reference's moves since it was last at commit,
// the newest first. kept is false where Git has no record of any.
func (s *gitSession) movesSince(ctx context.Context, name, commit string) (moves []string, kept bool, err error) {
	output, err := s.chatGit(ctx, "reflog", "show", "--max-count="+movesRead, "--format=%H %gs", name, "--")
	if err != nil {
		return nil, false, err
	}
	for line := range strings.Lines(output) {
		hash, reason, _ := strings.Cut(strings.TrimSpace(line), " ")
		kept = true
		if hash == commit {
			break
		}
		moves = append(moves, reason)
	}
	return moves, kept, nil
}

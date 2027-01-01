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
	standing.Operation, standing.Origin = string(operation.Type), operation.OrigSHA
	return standing, nil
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

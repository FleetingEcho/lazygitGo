package repository

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
)

// BranchApartSession counts what lies between two branches.
type BranchApartSession interface {
	// BranchApart counts the commits branch has and base does not, and those
	// base has and branch does not. Both are full ref names.
	BranchApart(ctx context.Context, branch, base string) (ahead, behind int, err error)
}

func (s *gitSession) BranchApart(ctx context.Context, branch, base string) (ahead, behind int, err error) {
	if s.jj.enabled() || !strings.HasPrefix(branch, "refs/") || !strings.HasPrefix(base, "refs/") {
		return 0, 0, fmt.Errorf("compare %q with %q: not possible here", branch, base)
	}
	var out bytes.Buffer
	if err := s.streamGitOutput(ctx, "compare branches", nil, "", &out,
		"rev-list", "--left-right", "--count", branch+"..."+base, "--"); err != nil {
		return 0, 0, err
	}
	fields := strings.Fields(out.String())
	if len(fields) != 2 {
		return 0, 0, fmt.Errorf("compare %q with %q: Git answered %q", branch, base, out.String())
	}
	if ahead, err = strconv.Atoi(fields[0]); err != nil {
		return 0, 0, err
	}
	behind, err = strconv.Atoi(fields[1])
	return ahead, behind, err
}

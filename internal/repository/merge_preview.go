package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// MergePreview is what merging a branch into the current one would do.
type MergePreview struct {
	// Incoming counts the commits the branch has that HEAD does not. Zero
	// means there is nothing to merge.
	Incoming int
	// FastForward says HEAD has no commits of its own, so it can simply move.
	FastForward bool
	// Conflicts are the paths a merge could not settle by itself.
	Conflicts []string
}

// MergePreviewSession foretells a merge without touching the repository.
type MergePreviewSession interface {
	PreviewMerge(context.Context, string) (MergePreview, error)
}

// PreviewMerge reports how merging name into HEAD would go. Nothing in the
// working tree, the index or any ref changes.
func (s *gitSession) PreviewMerge(ctx context.Context, name string) (MergePreview, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.HasPrefix(name, "-") {
		return MergePreview{}, fmt.Errorf("preview merge: invalid revision %q", name)
	}
	command, err := s.commandContext(ctx, []string{"git", "rev-list", "--left-right", "--count", "HEAD..." + name, "--"})
	if err != nil {
		return MergePreview{}, err
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return MergePreview{}, fmt.Errorf("preview merge: %w", err)
	}
	counts := strings.Fields(output)
	if len(counts) != 2 {
		return MergePreview{}, fmt.Errorf("preview merge: unexpected count %q", output)
	}
	ours, err := strconv.Atoi(counts[0])
	if err != nil {
		return MergePreview{}, fmt.Errorf("preview merge: %w", err)
	}
	incoming, err := strconv.Atoi(counts[1])
	if err != nil {
		return MergePreview{}, fmt.Errorf("preview merge: %w", err)
	}
	preview := MergePreview{Incoming: incoming, FastForward: ours == 0}
	if incoming == 0 || preview.FastForward {
		return preview, nil
	}
	check, err := s.CheckMerge(ctx, "HEAD", name)
	if err != nil {
		return MergePreview{}, err
	}
	for _, conflict := range check.Conflicts {
		preview.Conflicts = append(preview.Conflicts, conflict.Path)
	}
	return preview, nil
}

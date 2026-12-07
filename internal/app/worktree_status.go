package app

import (
	"context"
	"slices"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Linked worktree status belongs to the view that requested it. Keeping the
// result separate lets quiet refresh compare repository snapshots without
// mistaking an on-demand read for a change to the repository.
type worktreeStatusRead struct {
	source *repository.Worktree
	path   string // empty for the Worktrees list, or the selected agent task's path
	rows   []repository.Worktree
	cancel context.CancelFunc
	err    string
}

func (a *app) clearWorktreeStatuses() {
	if read := a.worktreeStatuses; read != nil && read.cancel != nil {
		read.cancel()
	}
	a.worktreeStatuses = nil
}

func (a *app) displayedWorktrees() []repository.Worktree {
	rows := a.snapshot.Worktrees
	if read := a.worktreeStatuses; read != nil && len(rows) != 0 && read.source == &rows[0] && read.rows != nil {
		return read.rows
	}
	return rows
}

func (a *app) requestWorktreeStatuses(path string, refresh bool) {
	rows := a.snapshot.Worktrees
	if len(rows) == 0 {
		a.clearWorktreeStatuses()
		return
	}
	previous := a.worktreeStatuses
	same := previous != nil && previous.source == &rows[0] && previous.path == path
	if same && (!refresh || previous.cancel != nil) {
		return
	}
	a.clearWorktreeStatuses()
	read := &worktreeStatusRead{source: &rows[0], path: path}
	if same {
		read.rows, read.err = previous.rows, previous.err
	}
	a.worktreeStatuses = read
	requested, offset := rows, 0
	if path != "" {
		offset = slices.IndexFunc(rows, func(w repository.Worktree) bool { return w.Path == path })
		if offset < 0 {
			return
		}
		requested = rows[offset : offset+1]
	}
	reader, ok := a.session.(repository.WorktreeStatusSession)
	if !ok || !slices.ContainsFunc(requested, func(w repository.Worktree) bool { return w.StatusDeferred }) {
		return
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	read.cancel = cancel
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		filled, err := reader.LoadWorktreeStatuses(ctx, requested)
		a.updateChanged(func() bool {
			defer cancel()
			if ctx.Err() != nil || generation != a.generation || read != a.worktreeStatuses ||
				len(a.snapshot.Worktrees) == 0 || read.source != &a.snapshot.Worktrees[0] {
				return false
			}
			result := rows
			if err == nil && len(filled) == len(requested) {
				if path == "" {
					result = filled
				} else {
					result = slices.Clone(rows)
					copy(result[offset:], filled)
				}
			}
			message := ""
			if err != nil {
				message = safeError(err)
			}
			changed := !slices.Equal(result, read.rows) || message != read.err
			read.cancel, read.rows, read.err = nil, result, message
			if changed && a.workspaceTab == sectionWorktrees {
				a.syncWorktreeRow()
			}
			return changed
		})
	}()
}

func (a *app) refreshVisibleWorktreeStatuses() {
	switch a.workspaceTab {
	case sectionWorktrees:
		a.requestWorktreeStatuses("", true)
	case sectionAgents:
		if task, ok := a.selectedAgentTask(); ok && task.WorktreePath != "" && !a.agents.review.open {
			a.requestWorktreeStatuses(task.WorktreePath, true)
		}
	}
}

func (a *app) deferredWorktreeStatusLabel() string {
	read := a.worktreeStatuses
	if read != nil && read.cancel != nil && read.rows == nil {
		return tr("Loading…")
	}
	return tr("Status unavailable")
}

package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/agentwork"
)

func (a *app) agentTaskFormModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_agents.go
}

func (a *app) agentsView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_agents.go
}

// Archiving only hides the durable task from the active workflow. It never
// removes the agent's worktree, branch, commits, or uncommitted output.
func (a *app) confirmArchiveAgentTask(task agentwork.Task) {
	if task.Status == agentwork.StatusArchived || task.Status == agentwork.StatusRunning {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Archive agent task",
		message:      trf("Archive %s?", task.Title),
		detail:       tr("The worktree, branch, commits, and uncommitted changes are preserved. Remove them separately only after reviewing the result."),
		confirmLabel: "Archive task",
		run: func() {
			a.setAgentTaskStatus(task, agentwork.StatusArchived)
		},
	})
}

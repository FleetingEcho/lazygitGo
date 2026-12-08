package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/agentwork"
)

func (a *app) agentReviewView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_agent_review.go
}

func (a *app) agentReviewExecution() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_agent_review.go
}

func agentTestStatusLabel(status agentwork.TestStatus) string {
	switch status {
	case agentwork.TestStatusRunning:
		return "Running"
	case agentwork.TestStatusPassed:
		return "Passed"
	case agentwork.TestStatusFailed:
		return "Failed"
	default:
		return string(status)
	}
}

func (a *app) agentCheckpointControls() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_agent_review.go
}

func (a *app) confirmRestoreAgentCheckpoint(task agentwork.Task, checkpointID string) {
	checkpoint, ok := a.selectedAgentCheckpoint(task)
	if !ok || checkpoint.ID != checkpointID || a.agents.checkpointBusy[task.ID] {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Restore agent checkpoint",
		message:      trf("Restore %s?", checkpoint.Reason),
		detail:       tr("lazygitGo saves the current WIP first, then restores the checkpoint's staged, unstaged, and untracked files. Newer commits prevent restoration."),
		confirmLabel: "Restore checkpoint",
		run: func() {
			a.restoreAgentCheckpoint(task.ID, checkpoint.ID)
		},
	})
}

func (a *app) agentReviewList() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_agent_review.go
}

func (a *app) agentReviewDiff() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_agent_review.go
}

package app

import ()

func agentBatchStatusLabel(status agentBatchResultStatus) string {
	switch status {
	case agentBatchQueued:
		return "Queued"
	case agentBatchRunning:
		return "Running"
	case agentBatchPassed:
		return "Passed"
	case agentBatchFailed:
		return "Failed"
	case agentBatchSkipped:
		return "Skipped"
	case agentBatchCurrent:
		return "Open"
	case agentBatchVisited:
		return "Visited"
	case agentBatchExcluded:
		return "Unavailable"
	default:
		return "Pending"
	}
}

func (a *app) agentBatchModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_agent_batch.go
}

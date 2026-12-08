package app

import ()

func (a *app) agentUpdateSelectionCount() int {
	count := 0
	for _, task := range a.agents.updates.ordered {
		choice := a.agents.updates.selected[task.ID]
		if choice != nil && *choice {
			count++
		}
	}
	return count
}

func (a *app) agentUpdateRebaseReadyCount() int {
	count := 0
	for _, result := range a.agents.updates.results {
		choice := a.agents.updates.selected[result.TaskID]
		if choice != nil && *choice && result.Checked && result.Status == agentUpdatePending && result.HeadSHA != "" {
			count++
		}
	}
	return count
}

func agentUpdateResultLabel(status agentUpdateResultStatus) string {
	switch status {
	case agentUpdateRunning:
		return "Running"
	case agentUpdateSucceeded:
		return "Succeeded"
	case agentUpdateConflicted:
		return "Conflicted"
	case agentUpdateFailed:
		return "Failed"
	default:
		return "Pending"
	}
}

func (a *app) agentUpdateModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_agent_updates.go
}

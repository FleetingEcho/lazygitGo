package app

import ()

func (a *app) agentIntegrationSelectionCount() int {
	count := 0
	for _, task := range a.agentIntegration.ordered {
		if selected := a.agentIntegration.selected[task.ID]; selected != nil && *selected {
			count++
		}
	}
	return count
}

func (a *app) agentIntegrationModal() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_agent_integration.go
}

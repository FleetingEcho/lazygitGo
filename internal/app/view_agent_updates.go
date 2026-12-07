package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
	c := ui.Current()
	a.repositoryFormModal(&a.agents.updates.open, 920, "Coordinated agent updates",
		"Fetch once, check exact task worktrees, then explicitly rebase selected tasks.", worktreesIcon, func() {
			theme := c.Theme()
			state := &a.agents.updates
			busy := state.checking || state.running
			ui.Text(tr("No push, readiness inference, task lifecycle change, or durable BaseCommit rewrite. Ahead/behind describes commits only. A durable safety checkpoint is required before every rebase.")).Style(s.TextColor(s.Palette.Warning)).Selectable()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if busy {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner()
					message := tr("Fetching once and checking explicit task targets…")
					if state.running {
						message = tr("Processing explicit task targets sequentially…")
					}
					ui.Text(message).Style(s.TextColor(s.Palette.TextMuted))
				})
			}

			ui.ScrollView().Style(s.MaxHeight(440), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Gap(10)).Children(func() {
					ui.Text(tr("Explicit task selection · nothing is selected by default")).Style(s.FontWeight(s.Bold))
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, task := range state.ordered {
						choice := state.selected[task.ID]
						if choice == nil {
							continue
						}
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						c.Key("agent-update-selection:" + task.ID)
						ui.Column().Style(s.Gap(2)).Children(func() {
							recordedInput(ui.Checkbox(choice, task.Title+" · "+agentShortHash(task.ID))).Disabled(busy)
							ui.Text(tr("BaseRef: ")+task.BaseRef).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.Accent)).Selectable()
							ui.Text(tr("Fixed BaseCommit: ")+task.BaseCommit).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted)).Selectable()
							ui.Text(tr("Worktree: ")+task.WorktreePath).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted)).Selectable()
						})
					}

					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(state.results) > 0 {
						ui.Text(tr("Per-task status captures and update results")).Style(s.FontWeight(s.Bold), s.Padding(6, 0, 0, 0))
						for _, result := range state.results {
							color := s.Palette.TextMuted
							switch result.Status {
							case agentUpdateSucceeded:
								color = s.Palette.Success
							case agentUpdateFailed:
								color = s.Palette.Danger
							case agentUpdateConflicted:
								color = s.Palette.Warning
							case agentUpdateRunning:
								color = s.Palette.Accent
							}
							c.Key("agent-update-result:" + result.TaskID)
							ui.Column().Style(s.Gap(3), s.Padding(6, 0)).Children(func() {
								ui.Text(result.Title+" · "+tr(agentUpdateResultLabel(result.Status))).Style(s.TextColor(color), s.FontWeight(s.Bold)).Selectable()
								ui.Textf("BaseRef %s · ahead %d · behind %d", result.BaseRef, result.Ahead, result.Behind).Style(s.TextColor(color)).Selectable()
								if result.HeadSHA != "" {
									ui.Text("CAPTURED_HEAD " + result.HeadSHA).Style(s.TextColor(color)).Selectable()
								}
								if result.BaseSHA != "" {
									ui.Text("RESOLVED_BASE " + result.BaseSHA).Style(s.TextColor(color)).Selectable()
								}
								ui.Text("FIXED_BASE_COMMIT " + result.BaseCommit).Style(s.TextColor(s.Palette.TextMuted)).Selectable()
								if result.Error != "" {
									ui.Text(result.Error).Style(s.TextColor(s.Palette.Danger)).Selectable()
								}
								if result.Detail != "" {
									ui.Text(result.Detail).Style(s.TextColor(color)).Selectable()
								}
								if result.Status == agentUpdateConflicted {
									ui.Row().Style(s.Gap(8)).Children(func() {
										navPrimaryButton(tr("Continue rebase")).Disabled(busy).OnClick(func() {
											a.confirmAgentUpdateRecovery(result.TaskID, false)
										})
										dialogSecondaryButton(tr("Abort rebase")).Disabled(busy).OnClick(func() {
											a.confirmAgentUpdateRecovery(result.TaskID, true)
										})
									})
								}
							})
						}
					}
				})
			})

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.err != "" {
				ui.Text(state.err).Style(s.TextColor(s.Palette.Warning)).Selectable()
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.cancelRequested && busy {
				ui.Text(tr("No new task will be scheduled. The current Git operation still reports its actual outcome.")).Style(s.TextColor(s.Palette.TextMuted))
			}
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				if busy {
					dialogSecondaryButton(tr("Stop after current task")).Disabled(state.cancelRequested).OnClick(func() {
						a.stopAgentUpdateScheduling()
					})
				}
				navButton(tr("Fetch and check")).Disabled(busy || a.session == nil || a.agentUpdateSelectionCount() == 0).OnClick(func() {
					a.beginAgentUpdateFetchAndCheck()
				})
				navPrimaryButton(tr("Rebase selected")).Disabled(busy || a.agentUpdateRebaseReadyCount() == 0).OnClick(func() {
					a.beginAgentUpdateRebase()
				})
			})
		})
}

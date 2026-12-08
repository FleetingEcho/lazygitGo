package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
	c := ui.Current()
	a.repositoryFormModal(&a.agents.batch.open, 860, "Coordinated tests and reviews",
		"Select explicit tasks. Test results and review visits remain independent and never imply readiness.", commandIcon, func() {
			theme := c.Theme()
			state := &a.agents.batch
			pending := agentBatchHasPendingTests(state.tests)
			ui.Text(tr("Nothing is selected by default. Queued tests use available terminal capacity; stopping the queue never kills a running process. Review queue visits are inspection only.")).Style(s.TextColor(s.Palette.TextMuted)).Selectable()
			ui.ScrollView().Style(s.MaxHeight(460), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Gap(10)).Children(func() {
					ui.Text(tr("Explicit task selection")).Style(s.FontWeight(s.Bold))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(state.ordered) == 0 {
						ui.Text(tr("No active agent tasks are available.")).Style(s.TextColor(s.Palette.TextMuted))
					}
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, task := range state.ordered {
						choice := state.selected[task.ID]
						if choice == nil {
							continue
						}
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						c.Key("agent-batch-selection:" + task.ID)
						ui.Column().Style(s.Gap(2)).Children(func() {
							recordedInput(ui.Checkbox(choice, task.Title+" · "+agentShortHash(task.ID))).Disabled(pending)
							if task.Profile.TestCommand == "" {
								ui.Text(tr("No test command configured")).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.Warning))
							} else {
								ui.Text(task.Profile.TestCommand).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(task.Profile.TestCommand)
							}
						})
					}

					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(state.tests) > 0 {
						ui.Text(tr("Independent test queue results")).Style(s.FontWeight(s.Bold), s.Padding(6, 0, 0, 0))
						for _, result := range state.tests {
							color := s.Palette.TextMuted
							switch result.Status {
							case agentBatchRunning:
								color = s.Palette.Accent
							case agentBatchPassed:
								color = s.Palette.Success
							case agentBatchFailed:
								color = s.Palette.Danger
							case agentBatchSkipped:
								color = s.Palette.Warning
							}
							c.Key("agent-batch-test:" + result.TaskID)
							ui.Column().Style(s.Gap(2)).Children(func() {
								ui.Text(result.Title+" · "+tr(agentBatchStatusLabel(result.Status))).Style(s.TextColor(color), s.FontWeight(s.Bold))
								if result.Detail != "" {
									ui.Text(result.Detail).Style(s.TextColor(color)).Selectable()
								}
							})
						}
					}

					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(state.reviews) > 0 {
						ui.Text(tr("Review queue · visits are not approvals")).Style(s.FontWeight(s.Bold), s.Padding(6, 0, 0, 0))
						for _, result := range state.reviews {
							color := s.Palette.TextMuted
							if result.Status == agentBatchCurrent {
								color = s.Palette.Accent
							} else if result.Status == agentBatchExcluded {
								color = s.Palette.Warning
							}
							c.Key("agent-batch-review:" + result.TaskID)
							ui.Column().Style(s.Gap(2)).Children(func() {
								ui.Text(result.Title+" · "+tr(agentBatchStatusLabel(result.Status))).Style(s.TextColor(color), s.FontWeight(s.Bold))
								if result.Detail != "" {
									ui.Text(result.Detail).Style(s.TextColor(color)).Selectable()
								}
							})
						}
					}
				})
			})
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				if pending {
					navButton(tr("Stop queued tests")).OnClick(func() {
						a.stopQueuedAgentTests()
					})
					navButton(tr("Try waiting tests")).OnClick(func() {
						a.pumpAgentTestBatch()
					})
				}
				navButton(tr("Start review queue")).Disabled(pending || len(state.ordered) == 0).OnClick(func() {
					a.startSelectedAgentReviews()
				})
				navPrimaryButton(tr("Queue selected tests")).Disabled(pending || len(state.ordered) == 0).OnClick(func() {
					a.queueSelectedAgentTests()
				})
			})
		})
}

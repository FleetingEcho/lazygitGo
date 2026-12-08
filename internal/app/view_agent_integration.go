package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
	c := ui.Current()
	a.repositoryFormModal(&a.agentIntegration.open, 900, "Agent integration dry run",
		"Explicit captured-SHA merges in a detached worktree. Integration success never means task readiness.", worktreesIcon, func() {
			theme := c.Theme()
			state := &a.agentIntegration
			ui.Text(tr("DRY RUN · No push, foreground checkout, task worktree, task status, or durable BaseCommit is changed. Dependencies must be selected explicitly; archived tasks are not offered.")).Style(s.TextColor(s.Palette.Warning)).Selectable()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.running {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner()
					ui.Text(tr("Capturing exact task HEADs and merging only those immutable SHAs…")).Style(s.TextColor(s.Palette.TextMuted))
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.cleaning {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner()
					ui.Text(tr("Removing only the confirmed isolated worktree…")).Style(s.TextColor(s.Palette.TextMuted))
				})
			}

			ui.ScrollView().Style(s.MaxHeight(480), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Gap(10)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if !state.completed {
						ui.Text(tr("Selected active tasks · dependency-first order")).Style(s.FontWeight(s.Bold))
						for index, task := range state.ordered {
							selected := state.selected[task.ID]
							if selected == nil {
								continue
							}
							ui.Column().Style(s.Gap(2)).Children(func() {
								recordedInput(ui.Checkbox(selected, fmt.Sprintf("%d. %s · %s", index+1, task.Title, agentShortHash(task.ID)))).Disabled(state.running || state.cleaning)
								ui.Text(tr("Worktree: ")+task.WorktreePath).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted)).Selectable()
								ui.Text(tr("Recorded BaseCommit: ")+task.BaseCommit).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted)).Selectable()
							})
						}
					}

					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if state.baseCommit != "" {
						ui.Text(tr("Immutable integration BASE SHA: ") + state.baseCommit).Style(s.FontWeight(s.Bold)).Selectable()
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(state.captured) > 0 {
						ui.Text(tr("Exact task captures · branch names are never merged")).Style(s.FontWeight(s.Bold))
						for _, captured := range state.captured {
							color := s.Palette.TextMuted
							if captured.DirtySummary != "" {
								color = s.Palette.Warning
							}
							ui.Column().Style(s.Gap(2)).Children(func() {
								ui.Text(captured.Task.Title + " · " + agentShortHash(captured.Task.ID)).Style(s.FontWeight(s.Bold)).Selectable()
								ui.Text("CAPTURED_HEAD " + captured.CapturedHead).Style(s.TextColor(s.Palette.Accent)).Selectable()
								ui.Text("BaseCommit " + captured.Task.BaseCommit).Style(s.TextColor(color)).Selectable()
								ui.Text(tr("Worktree: ") + captured.Task.WorktreePath).Style(s.TextColor(color)).Selectable()
								if captured.DirtySummary != "" {
									ui.Text(tr("EXCLUDED · ") + captured.DirtySummary).Style(s.TextColor(s.Palette.Warning)).Selectable()
								}
							})
						}
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(state.exclusions) > 0 {
						ui.Text(tr("NON-CLEAN SELECTION · excluded or unavailable tasks")).Style(s.TextColor(s.Palette.Warning), s.FontWeight(s.Bold))
						for _, exclusion := range state.exclusions {
							ui.Text(exclusion.Title + " · " + exclusion.Reason).Style(s.TextColor(s.Palette.Warning)).Selectable()
						}
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(state.steps) > 0 {
						ui.Text(tr("Per-step integration results")).Style(s.FontWeight(s.Bold))
						for index, step := range state.steps {
							label := tr("Merged")
							color := s.Palette.Success
							switch step.Status {
							case agentIntegrationStopped:
								label, color = tr("STOPPED · conflict or error"), s.Palette.Danger
							case agentIntegrationNotRun:
								label, color = tr("Not run"), s.Palette.TextMuted
							}
							ui.Column().Style(s.Gap(2)).Children(func() {
								ui.Textf("%d. %s · %s", index+1, step.Title, label).Style(s.TextColor(color), s.FontWeight(s.Bold)).Selectable()
								ui.Text("CAPTURED_HEAD " + step.CapturedHead).Style(s.TextColor(color)).Selectable()
								if step.Detail != "" {
									ui.Text(step.Detail).Style(s.TextColor(color)).Selectable()
								}
							})
						}
					}
				})
			})

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.err != "" {
				color := s.Palette.Warning
				if state.stopped {
					color = s.Palette.Danger
				}
				ui.Text(state.err).Style(s.TextColor(color)).Selectable()
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.completed && state.succeeded {
				color := s.Palette.Success
				message := tr("Dry-run integration completed. This is only an integration result; tasks are not marked ready or done.")
				if len(state.exclusions) > 0 {
					color = s.Palette.Warning
					message = tr("Dry-run integration completed with NON-CLEAN exclusions. Review them; task readiness is unchanged.")
				}
				ui.Text(message).Style(s.TextColor(color)).Selectable()
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.completed && state.stopped {
				ui.Text(tr("Dry run stopped at the first merge conflict/error. Later tasks were not attempted; the isolated worktree is retained for inspection.")).Style(s.TextColor(s.Palette.Danger)).Selectable()
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.worktreePath != "" {
				if state.worktreeCreated {
					ui.Text(tr("Detached integration worktree · KEPT FOR INSPECTION")).Style(s.FontWeight(s.Bold))
				} else if state.cleanupDone {
					ui.Text(tr("Detached integration worktree · explicitly removed")).Style(s.TextColor(s.Palette.TextMuted))
				} else {
					ui.Text(tr("Requested detached integration worktree path")).Style(s.TextColor(s.Palette.TextMuted))
				}
				ui.Text(state.worktreePath).Style(s.TextColor(s.Palette.Accent)).Selectable()
			}
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				if !state.completed {
					selected := a.agentIntegrationSelectionCount()
					navPrimaryButton(tr("Review dry-run confirmation")).Disabled(state.running || state.cleaning || selected == 0).OnClick(func() {
						a.beginAgentIntegrationDryRun()
					})
				}
				if state.worktreeCreated {
					navButton(tr("Force remove isolated worktree")).Disabled(state.running || state.cleaning).OnClick(func() {
						a.confirmAgentIntegrationCleanup()
					})
				}
			})
		})
}

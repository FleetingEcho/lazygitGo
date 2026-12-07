package app

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/agentwork"
)

func (a *app) agentTaskFormModal() {
	a.repositoryFormModal(&a.agents.formOpen, 760, "New Agent Task",
		"Create a durable task and an isolated worktree for a coding agent.", fileBracesIcon, func() {
			ui.ScrollView().Style(s.MaxHeight(620), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Gap(10)).Children(func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.title in a *ui.Signal and pass it
					recordedField(ui.TextInput(&a.agents.title)).Label(tr("Task title")).Placeholder(tr("Add repository search")).AutoFocus()
					// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.agents.request in a *ui.Signal and pass it
					ui.TextArea(&a.agents.request).Lines(4, 7).
						Placeholder(tr("Describe the desired result and its acceptance criteria")).Label(tr("Agent request"))

					// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep a.agents.base in a *ui.Signal and pass it
					recordedInput(ui.Select(&a.agents.base, a.worktreeRefOptions())).Label(tr("Base ref"))
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.branch in a *ui.Signal and pass it
					recordedField(ui.TextInput(&a.agents.branch)).Label(tr("New branch")).Placeholder(tr("agent/repository-search"))
					ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.path in a *ui.Signal and pass it
						recordedField(ui.TextInput(&a.agents.path)).Label(tr("Worktree path")).Placeholder(tr("/path/to/agent-worktree")).Style(s.Grow(1))
						// TODO(mygo 1.0): this handler changes a.agents.path, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						navButton(tr("Use suggested path")).OnClick(func() {
							a.agents.path = a.suggestedAgentTaskPath()
						})
					})
					ui.Text(tr("Workspace template")).Style(s.FontWeight(s.Bold))
					ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
						// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep a.agents.templateChoice in a *ui.Signal and pass it
						recordedInput(ui.Select(&a.agents.templateChoice, agentTemplateOptions(a.agents.templates))).Label(tr("Reusable profile")).Style(s.Grow(1))
						navButton(tr("Apply")).Disabled(a.agents.templateChoice == agentManualProfile).OnClick(func() {
							a.applySelectedAgentTemplate()
						})
						flatIconButton("Delete selected workspace template", "Delete the reusable profile without changing existing tasks", trashIcon, 14, 4,
							a.agents.templateChoice == agentManualProfile || a.agents.templatesBusy, a.confirmDeleteAgentTemplate)
					})
					ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.templateName in a *ui.Signal and pass it
						recordedField(ui.TextInput(&a.agents.templateName)).Label(tr("Template name")).Placeholder(tr("Go service with isolated database")).Style(s.Grow(1))
						navPrimaryButton(tr("Save profile as template")).Disabled(a.agents.templatesBusy || strings.TrimSpace(a.agents.templateName) == "").OnClick(func() {
							a.saveAgentTemplate()
						})
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(a.agents.dependencies) > 0 {
						ui.Text(tr("Prerequisite tasks (optional)")).Style(s.FontWeight(s.Bold))
						ui.ScrollView().Style(s.MaxHeight(90), s.Width(s.Fill)).Children(func() {
							ui.Column().Style(s.Gap(4)).Children(func() {
								for _, task := range a.agents.tasks {
									if selected := a.agents.dependencies[task.ID]; selected != nil {
										recordedInput(ui.Checkbox(selected, task.Title+" · "+agentShortHash(task.ID)))
									}
								}
							})
						})
					}
					ui.Text(tr("Agent command templates may use {worktree}, {task}, {request}, {promptFile}, {base}, {branch}, {sessionId}, {port}, {database}, and {cacheDir}. Values are shell-quoted.")).Style(s.TextColor(s.Palette.TextMuted))
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.launchCommand in a *ui.Signal and pass it
					recordedField(ui.TextInput(&a.agents.launchCommand)).Label(tr("Launch command")).Placeholder(tr("agent --prompt-file {promptFile}"))
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.resumeCommand in a *ui.Signal and pass it
					recordedField(ui.TextInput(&a.agents.resumeCommand)).Label(tr("Resume command (optional)")).Placeholder(tr("agent resume {sessionId}"))
					ui.Row().Style(s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.setupCommand in a *ui.Signal and pass it
						recordedField(ui.TextInput(&a.agents.setupCommand)).Label(tr("Setup command (optional)")).Style(s.Grow(1))
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.testCommand in a *ui.Signal and pass it
						recordedField(ui.TextInput(&a.agents.testCommand)).Label(tr("Test command (optional)")).Style(s.Grow(1))
					})
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.runCommand in a *ui.Signal and pass it
					recordedField(ui.TextInput(&a.agents.runCommand)).Label(tr("Development/run command (optional)")).Placeholder(tr("go run ./cmd/server --port {port}"))
					ui.Row().Style(s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.agents.environment in a *ui.Signal and pass it
						ui.TextArea(&a.agents.environment).Lines(2, 4).Label(tr("Nonsecret environment (KEY=value per line)")).Style(s.Grow(1))
						// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.agents.sparsePaths in a *ui.Signal and pass it
						ui.TextArea(&a.agents.sparsePaths).Lines(2, 4).Label(tr("Sparse checkout paths (optional)")).Style(s.Grow(1))
					})
					// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.agents.ignoredFiles in a *ui.Signal and pass it
					ui.TextArea(&a.agents.ignoredFiles).Lines(2, 3).
						Placeholder(tr("One repository-relative file per line; never discovers or implicitly copies .env files")).Label(tr("Ignored files to copy explicitly (optional)"))

					ui.Row().Style(s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.developmentPort in a *ui.Signal and pass it
						recordedField(ui.TextInput(&a.agents.developmentPort)).Label(tr("Development port")).Placeholder(tr("0 or 1–65535"))
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.databaseName in a *ui.Signal and pass it
						recordedField(ui.TextInput(&a.agents.databaseName)).Label(tr("Database name")).Placeholder(tr("task_search")).Style(s.Grow(1))
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.agents.cacheDirectory in a *ui.Signal and pass it
						recordedField(ui.TextInput(&a.agents.cacheDirectory)).Label(tr("Cache directory")).Placeholder(tr(".cache/agent")).Style(s.Grow(1))
					})
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.agents.launchAfterAdd in a *ui.Signal and pass it
					recordedInput(ui.Checkbox(&a.agents.launchAfterAdd, tr("Launch after creating the worktree")))
					ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
						// TODO(mygo 1.0): this handler changes a.agents.formOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						dialogSecondaryButton(tr("Cancel")).Disabled(a.actionBusy).OnClick(func() {
							a.agents.formOpen = false
						})
						_, profileErr := a.agentFormProfile()
						invalid := profileErr != nil || strings.TrimSpace(a.agents.title) == "" ||
							strings.TrimSpace(a.agents.base) == "" ||
							strings.TrimSpace(a.agents.branch) == "" || strings.TrimSpace(a.agents.branch) == "agent/" ||
							strings.TrimSpace(a.agents.path) == "" ||
							(a.agents.launchAfterAdd && strings.TrimSpace(a.agents.launchCommand) == "")
						navPrimaryButton(tr("Create agent task")).Disabled(a.actionBusy || invalid).OnClick(func() {
							a.beginCreateAgentTask()
						})
					})
				})
			})
		})
}

func (a *app) agentsView() {
	c := ui.Current()
	a.agentOverlapModal()
	a.agentIntegrationModal()
	a.agentUpdateModal()
	a.agentBatchModal()
	if a.agents.review.open {
		a.agentReviewView()
		return
	}
	theme := c.Theme()
	ui.Column().Style(s.Grow(1)).Children(func() {
		a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionAgents],
			"Expand task list", func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
					paneTitleAction(fileBracesIcon, "Agent tasks", listRefresh{}, "New Agent Task",
						"Isolated coding-agent work with a durable task identity", a.actionBusy, a.beginNewAgentTask, func() {
							paneCollapseButton(&a.workspacePaneCollapsed[sectionAgents], "Collapse list pane")
						})
					ui.Row().Style(s.Gap(6)).Children(func() {
						flatIconButton("Refresh tasks", "Reload durable Agent tasks", refreshIcon, 14, 4, a.agents.loading, a.refreshAgentTasks)
						flatIconButton("Analyze overlaps", "Compare committed and dirty results across active tasks", compareIcon, 14, 4, a.agents.loading || a.agents.overlap.loading, a.beginAgentOverlapAnalysis)
						flatIconButton("Integration dry run", "Merge explicitly selected captured commits in an isolated worktree", commitIcon, 14, 4, a.agents.loading || a.agentIntegration.running, a.beginAgentIntegrationDryRun)
						flatIconButton("Coordinated updates", "Fetch once, inspect target divergence, and rebase explicit tasks with checkpoints", refreshIcon, 14, 4, a.agents.loading || a.agents.updates.checking || a.agents.updates.running, a.beginAgentUpdateCenter)
						flatIconButton("Batch tests and reviews", "Queue explicit task tests and inspect selected results in a review queue", commandIcon, 14, 4, a.agents.loading, a.beginAgentBatchCenter)
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if a.agents.loading {
							ui.Text(tr("Loading…")).Style(s.TextColor(s.Palette.TextMuted))
						}
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.agents.err != "" {
						ui.Text(a.agents.err).Style(s.TextColor(s.Palette.Danger)).Selectable()
						return
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(a.agents.tasks) == 0 {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Text(tr("No agent tasks in this repository")).Style(s.TextColor(s.Palette.TextMuted))
							ui.Text(tr("Create a task to give an agent its own worktree.")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					a.agents.list.Selected = &a.agents.selectedRow
					a.agents.list.Key = func(index int) any { return a.agents.tasks[index].ID }
					// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
					list := a.keyboardList(&a.agents.list, len(a.agents.tasks)).Style(s.Grow(1)).Rows(func(row ui.ListRow) {
						task := a.agents.tasks[row.Index]
						ui.Row(row.Context).Style(s.Gap(8), s.Padding(7, 8)).Children(func() {
							ui.Text(row.Context, task.Title).Style(s.Grow(1))
							ui.Badge(row.Context, tr(agentTaskStatusLabel(task.Status)))
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if task.Status == agentwork.StatusRunning {
								ui.Text(row.Context, tr("●")).Style(s.TextColor(s.Palette.Success))
							}
						}).OnClick(func() {
							a.agents.selectedTaskID = task.ID
						})
					})
					if a.keyboardListChanged(&a.agents.list, list) {
						index := min(max(0, a.agents.selectedRow), len(a.agents.tasks)-1)
						if index >= 0 && index < len(a.agents.tasks) {
							a.agents.selectedTaskID = a.agents.tasks[index].ID
						}
					}
				})
			}, func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(10), s.Padding(16))).Children(func() {
					task, ok := a.selectedAgentTask()
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if !ok {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Text(tr("Select an agent task")).Style(s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(task.Title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
						ui.Badge(tr(agentTaskStatusLabel(task.Status)))
					})
					ui.Text(task.WorktreePath).Style(s.TextColor(s.Palette.TextMuted)).Selectable()
					ui.Textf(tr("Branch: %s"), task.Branch).Selectable()
					ui.Textf(tr("Base: %s (%s)"), task.BaseRef, agentShortHash(task.BaseCommit)).Selectable()
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(task.DependsOn) > 0 {
						titles := make([]string, 0, len(task.DependsOn))
						for _, dependencyID := range task.DependsOn {
							title := agentShortHash(dependencyID)
							for _, dependency := range a.agents.tasks {
								if dependency.ID == dependencyID {
									title = dependency.Title
									break
								}
							}
							titles = append(titles, title)
						}
						ui.Text(tr("Depends on: ") + strings.Join(titles, ", ")).Style(s.TextColor(s.Palette.TextMuted)).Selectable()
					}
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, worktree := range a.snapshot.Worktrees {
						if worktree.Path != task.WorktreePath {
							continue
						}
						ui.Textf(tr("Worktree changes: %d staged, %d modified, %d untracked"), worktree.Staged, worktree.Modified, worktree.Untracked).Selectable()
						ui.Textf(tr("Branch divergence: %d ahead, %d behind"), worktree.Ahead, worktree.Behind).Selectable()
						break
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if task.LastTest != nil {
						ui.Textf(tr("Last test: %s"), tr(agentTestStatusLabel(task.LastTest.Status))).Selectable()
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.agents.activityNotice != "" {
						ui.Text(a.agents.activityNotice).Style(s.TextColor(s.Palette.Warning)).Selectable()
					}
					revealActivity := a.agents.activityReveal
					a.agents.activityReveal = ""
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(task.Activity) > 0 {
						ui.Text(tr("Recent activity")).Style(s.FontWeight(s.Bold))
						firstActivity := max(0, len(task.Activity)-3)
						if revealActivity != "" {
							firstActivity = 0
						}
						for index := firstActivity; index < len(task.Activity); index++ {
							activity := task.Activity[index]
							activityKey := activity.ID
							if activityKey == "" {
								// Legacy/synthetic records may lack the durable ID. Their
								// append-sequence fallback prevents a crash without replacing
								// source identity for every records that has one.
								activityKey = "legacy:" + agentActivityTimestamp(activity) + ":" + strconv.Itoa(index)
							}
							// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
							c.Key("agent-activity:" + task.ID + ":" + activityKey)
							row := ui.Row().Style(s.Gap(8), s.Align(s.Center))
							if tooltip := agentActivityTooltip(activity); tooltip != "" {
								row.Tooltip(tooltip)
							}
							if revealActivity != "" && activity.ID == revealActivity {
								// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
								// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
								row = row.Border(1, s.Palette.Accent).Padding(3).
									ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
							}
							row.Children(func() {
								ui.Text(agentActivityTimestamp(activity)).Style(s.FontSize(theme.FontSize-2), s.TextColor(s.Palette.TextMuted))
								ui.Text(agentActivitySummary(activity)).Style(s.FontSize(theme.FontSize-1), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
							})
						}
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if task.Request != "" {
						ui.Text(tr("Request")).Style(s.FontWeight(s.Bold))
						ui.Text(task.Request).Selectable()
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if task.Summary != "" {
						ui.Text(tr("Latest summary")).Style(s.FontWeight(s.Bold))
						ui.Text(task.Summary).Selectable()
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if task.ExitCode != nil {
						ui.Textf(tr("Last process exit code: %d"), *task.ExitCode).Style(s.TextColor(s.Palette.TextMuted))
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if task.UpdatedAt.IsZero() == false {
						ui.Text(tr("Updated: ") + agentTaskUpdated(task)).Style(s.TextColor(s.Palette.TextMuted))
					}
					busy := a.agents.mutating[task.ID] || a.actionBusy
					ui.Row().Style(s.Gap(6)).Children(func() {
						launchLabel, launchTooltip := "Launch agent", "Launch this task in its explicit worktree"
						if task.Status != agentwork.StatusReady {
							launchLabel, launchTooltip = "Resume agent", "Resume this task in its explicit worktree"
						}
						canLaunch := task.Status != agentwork.StatusRunning && task.Status != agentwork.StatusArchived && task.Profile.LaunchCommand != ""
						primaryIconButton(launchLabel, launchTooltip, continueIcon, busy || !canLaunch, func() {
							a.launchAgentTask(task.ID, task.Status != agentwork.StatusReady)
						})
						flatIconButton("Open worktree", "Open this task's worktree", folderOpenIcon, 14, 4, a.actionBusy, a.openSelectedAgentWorktree)
						flatIconButton("Review changes", "Review the fixed-Base final result", markReviewedIcon, 14, 4, a.actionBusy || task.Status == agentwork.StatusArchived, func() {
							a.openAgentReview(task)
						})
						testRunning := task.LastTest != nil && task.LastTest.Status == agentwork.TestStatusRunning
						flatIconButton("Run tests", "Run the profile's tests without changing review readiness", commandIcon, 14, 4,
							busy || testRunning || task.Profile.TestCommand == "", func() { a.runAgentTests(task.ID) })
						flatIconButton("Run profile", "Run the development command with this task's resources", terminalIcon, 14, 4,
							task.Status == agentwork.StatusArchived || task.Profile.RunCommand == "", func() { a.runAgentProfile(task.ID) })
					})
					ui.Row().Style(s.Gap(6)).Children(func() {
						canReview := task.Status == agentwork.StatusExited || task.Status == agentwork.StatusFailed
						flatIconButton("Mark ready for review", "Explicitly mark this task ready; process exits and test results never do this automatically", markReviewedIcon, 14, 4,
							busy || !canReview, func() { a.setAgentTaskStatus(task, agentwork.StatusReadyForReview) })
						flatIconButton("Mark done", "Mark a reviewed task done", commitIcon, 14, 4,
							busy || task.Status != agentwork.StatusReadyForReview, func() { a.setAgentTaskStatus(task, agentwork.StatusDone) })
						flatIconButton("Archive task", "Archive only the task; preserve its worktree and changes", stashIcon, 14, 4,
							busy || task.Status == agentwork.StatusArchived || task.Status == agentwork.StatusRunning, func() { a.confirmArchiveAgentTask(task) })
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if task.Profile.LaunchCommand == "" {
						ui.Text(tr("This task has no launch command. Create future tasks with launch, setup, and test commands to run agents directly.")).Style(s.TextColor(s.Palette.Warning))
					}
				})
			})
	})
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

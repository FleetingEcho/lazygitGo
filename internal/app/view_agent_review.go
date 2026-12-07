package app

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/agentwork"
)

func (a *app) agentReviewView() {
	review := &a.agents.review
	ui.Column().Style(s.Grow(1), s.Gap(10), s.Padding(12)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
			if navButton(tr("Back to tasks")).Clicked() {
				a.closeAgentReview()
				return
			}
			ui.Text(review.title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true)).Tooltip(review.title)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if current, total := agentBatchReviewCounts(a.agents.batch, review.taskID); current > 0 {
				ui.Badge(trf("Review %d of %d", current, total))
				flatIconButton("Next review", "Finish inspecting this task and open the next selected review; no readiness is inferred", continueIcon, 14, 4, false, a.advanceAgentBatchReview)
			}
			_, canAccept := a.agentAcceptEligibility()
			navButton(tr("Accept commits")).Disabled(!canAccept).OnClick(func() {
				a.confirmAcceptAgentCommits()
			})
			navButton(tr("Merge branch")).Disabled(!canAccept).OnClick(func() {
				a.confirmMergeAgentTask()
			})
			navButton(tr("Refresh review")).Disabled(review.loading).OnClick(func() {
				a.reloadAgentReview()
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Textf(tr("Base: %s"), agentShortHash(review.base)).Style(s.TextColor(s.Palette.TextMuted)).Selectable()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if review.head != "" {
				ui.Textf(tr("Captured HEAD: %s"), agentShortHash(review.head)).Style(s.TextColor(s.Palette.TextMuted)).Selectable()
			}
			ui.Text(review.worktree).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1)).Tooltip(review.worktree)
		})
		ui.Row().Style(s.Gap(6)).Children(func() {
			for _, choice := range []struct {
				mode  agentReviewMode
				label string
			}{
				{agentReviewFinal, "Final files"},
				{agentReviewCommits, "Commit range"},
				{agentReviewDirty, "Dirty only"},
			} {
				button := navButton(tr(choice.label))
				if review.mode == choice.mode {
					button = navPrimaryButton(tr(choice.label))
				}
				button.Disabled(review.loading).OnClick(func() {
					a.setAgentReviewMode(choice.mode)
				})
			}
		})
		ui.Text(tr("Final files compares the fixed base directly with commits, staged and unstaged edits, and untracked files as one net result.")).Style(s.TextColor(s.Palette.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(review.dirtyFiles) > 0 {
			ui.Text(tr("Accept is available after the agent commits its remaining staged, unstaged, and untracked output.")).Style(s.TextColor(s.Palette.Warning))
		}
		a.agentReviewExecution()
		a.agentCheckpointControls()
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case review.loading:
			loadingPane("Loading agent review", "Loading agent review…")
			return
		case review.err != "":
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text(review.err).Style(s.TextColor(s.Palette.Danger)).Selectable()
				navButton(tr("Try again")).OnClick(func() {
					a.reloadAgentReview()
				})
			})
			return
		}
		a.collapsibleContentPaneSplit(&review.listWidth, &a.workspacePaneCollapsed[sectionAgents],
			"Expand review list", func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(7), s.Padding(10))).Children(func() {
					a.agentReviewList()
				})
			}, func() {
				islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(12))).Children(func() {
					a.agentReviewDiff()
				})
			})
	})
}

func (a *app) agentReviewExecution() {
	review := &a.agents.review
	task, ok := a.agentReviewTask()
	if !ok {
		return
	}
	busy := a.agents.mutating[task.ID]
	testRunning := task.LastTest != nil && task.LastTest.Status == agentwork.TestStatusRunning
	ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep review.feedback in a *ui.Signal and pass it
		ui.TextArea(&review.feedback).Lines(2, 3).
			Placeholder(tr("Describe what the agent should change")).Label(tr("Reviewer feedback")).
			Style(s.Grow(1))
		ui.Column().Style(s.Gap(8)).Children(func() {
			navButton(tr("Run tests")).Disabled(busy || testRunning || task.Profile.TestCommand == "").OnClick(func() {
				a.runAgentTests(task.ID)
			})
			canRevise := task.Status == agentwork.StatusReadyForReview && strings.TrimSpace(review.feedback) != "" && task.Profile.ResumeCommand != ""
			navButton(tr("Request changes")).Disabled(busy || !canRevise).OnClick(func() {
				a.requestAgentChanges(review.feedback)
			})
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if task.LastTest != nil {
		result := task.LastTest
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Textf(tr("Last test: %s"), tr(agentTestStatusLabel(result.Status))).Style(s.FontWeight(s.Bold))
			if result.ExitCode != nil {
				ui.Textf(tr("Exit code: %d"), *result.ExitCode).Style(s.TextColor(s.Palette.TextMuted))
			}
			ui.Text(result.Command).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1)).Tooltip(result.Command)
		})
	}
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
	review := &a.agents.review
	task, ok := a.agentReviewTask()
	if !ok {
		return
	}
	busy := a.agents.checkpointBusy[task.ID]
	ids := make([]string, len(task.Checkpoints))
	for index, checkpoint := range task.Checkpoints {
		ids[index] = checkpoint.ID
	}
	if _, selected := a.selectedAgentCheckpoint(task); !selected && len(ids) > 0 {
		review.checkpointID = ids[len(ids)-1]
	}
	ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(ids) > 0 {
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep review.checkpointID in a *ui.Signal and pass it
			recordedInput(ui.Select(&review.checkpointID, ids)).Label(tr("Task checkpoint")).Style(s.Grow(1))
		} else {
			ui.Text(tr("No task checkpoints yet.")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
		}
		navButton(tr("Create checkpoint")).Disabled(busy).OnClick(func() {
			a.createAgentCheckpoint(task.ID, "Manual review checkpoint", func(err error) {
				if err != nil || !review.open || review.taskID != task.ID {
					return
				}
				if current, found := a.agentReviewTask(); found && len(current.Checkpoints) > 0 {
					review.checkpointID = current.Checkpoints[len(current.Checkpoints)-1].ID
				}
			})
		})
		_, canRestore := a.selectedAgentCheckpoint(task)
		navButton(tr("Restore checkpoint")).Disabled(busy || !canRestore).OnClick(func() {
			a.confirmRestoreAgentCheckpoint(task, review.checkpointID)
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if checkpoint, found := a.selectedAgentCheckpoint(task); found {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(checkpoint.Reason).Style(s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true)).Tooltip(checkpoint.Reason)
			ui.Textf(tr("Captured HEAD: %s"), agentShortHash(checkpoint.HeadCommit)).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(checkpoint.CreatedAt.Local().Format("2006-01-02 15:04")).Style(s.TextColor(s.Palette.TextMuted))
		})
	}
	ui.Text(tr("Checkpoints preserve staged, unstaged, and untracked WIP. Restore requires the captured HEAD and saves the current WIP first.")).Style(s.TextColor(s.Palette.TextMuted))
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
	c := ui.Current()
	theme := c.Theme()
	review := &a.agents.review
	title := tr("Final files")
	count := len(review.finalFiles)
	if review.mode == agentReviewCommits {
		title = tr("Agent commits")
		count = len(review.commits)
	} else if review.mode == agentReviewDirty {
		title = tr("Uncommitted files")
		count = len(review.dirtyFiles)
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
		ui.Text(title).Style(s.FontWeight(s.Bold), s.Grow(1))
		ui.Badge(strconv.Itoa(count))
		paneCollapseButton(&a.workspacePaneCollapsed[sectionAgents], "Collapse review list")
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if count == 0 {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(tr("Nothing to show in this view")).Style(s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	review.list.Selected = &review.selectedRow
	review.list.Key = func(index int) any {
		if review.mode == agentReviewCommits {
			return review.commits[index].Hash
		}
		if review.mode == agentReviewDirty {
			file := review.dirtyFiles[index]
			return fmt.Sprintf("%s:%t:%t", file.Path, file.Staged, file.Unstaged)
		}
		file := review.finalFiles[index]
		return file.Path + "\x00" + file.PreviousPath
	}
	// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
	list := a.keyboardList(&review.list, count).Style(s.Grow(1)).Rows(func(row ui.ListRow) {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if review.mode == agentReviewCommits {
			commit := review.commits[row.Index]
			ui.Row(row.Context).Style(s.Gap(8), s.Align(s.Center), s.Padding(7, 8)).Children(func() {
				ui.Text(row.Context, commit.Subject).Style(s.Grow(1), s.SingleLine(true)).Tooltip(commit.Subject)
				ui.Text(row.Context, commit.ShortHash).Style(s.TextColor(secondaryRowColor(theme, row)))
			}).OnClick(func() { a.selectAgentReviewRow(row.Index) })
			return
		}
		var path, status string
		var added, deleted int
		if review.mode == agentReviewDirty {
			file := review.dirtyFiles[row.Index]
			path, status = file.Path, file.Status
			added, deleted = file.LinesAdded, file.LinesDeleted
		} else {
			file := review.finalFiles[row.Index]
			path, status = file.Path, file.Status
			added, deleted = file.LinesAdded, file.LinesDeleted
		}
		ui.Row(row.Context).Style(s.Gap(8), s.Align(s.Center), s.Padding(7, 8)).Children(func() {
			fileTypeMark(row.Context, path, 13, row.Selected())
			ui.Text(row.Context, path).Style(s.Grow(1), s.SingleLine(true)).Tooltip(path)
			fileDiffStatCounts(row.Context, path, added, deleted, row.Selected())
			statusSlot(row.Context, statusLetter(status), rowStatusColor(theme, row, s.Palette.Warning))
		}).OnClick(func() { a.selectAgentReviewRow(row.Index) })
	})
	if a.keyboardListChanged(&review.list, list) {
		a.selectAgentReviewRow(review.selectedRow)
	}
}

func (a *app) agentReviewDiff() {
	review := &a.agents.review
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if review.mode == agentReviewCommits {
		commit, ok := a.selectedAgentReviewCommit()
		if !ok {
			a.emptyRegion("empty-agent-commit", tr("Select a commit to inspect its files"), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
				ui.Text(tr("Select a commit to inspect its files")).Style(s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		ui.Text(commit.Subject).Style(s.FontWeight(s.Bold)).Selectable()
		ui.Text(commit.Hash).Style(s.TextColor(s.Palette.TextMuted)).Selectable()
		if review.commitFiles == nil {
			a.requestAgentReviewCommitFiles()
			loadingPane("Loading commit files", "Loading commit files…")
			return
		}
		if len(review.commitFiles) == 0 {
			ui.Text(tr("This commit has no changed files")).Style(s.TextColor(s.Palette.TextMuted))
			return
		}
		paths := make([]string, len(review.commitFiles))
		for index, file := range review.commitFiles {
			paths[index] = file.Path
		}
		before := review.selectedCommitFile
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep review.selectedCommitFile in a *ui.Signal and pass it
		recordedInput(ui.Select(&review.selectedCommitFile, paths)).Label(tr("Commit file"))
		if before != review.selectedCommitFile {
			a.clearAgentReviewDiff()
		}
	}
	path := a.agentReviewFileLabel()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if path == "" {
			ui.Text(tr("Select a file to see its diff.")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
		} else {
			ui.Text(path).Style(s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true)).Tooltip(path)
		}
		navButton(tr("Send file to worktree")).Disabled(review.diffPatch == "" || review.diffLoading || a.actionBusy).OnClick(func() {
			a.sendAgentReviewFile()
		})
		a.diffViewOptions()
	})
	if path == "" {
		return
	}
	a.requestAgentReviewDiff()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case review.diffLoading:
		loadingPane("Loading diff", "Loading diff…")
	case review.diffError != "":
		ui.Text(review.diffError).Style(s.TextColor(s.Palette.Danger)).Selectable()
	case review.diffState != nil:
		a.keyboardDiffViewer(review.diffState)
	default:
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(tr("No textual diff")).Style(s.TextColor(s.Palette.TextMuted))
		})
	}
}

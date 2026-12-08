package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func shortOperationSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func operationProgress(state repository.OperationState) string {
	if state.Step > 0 && state.Total > 0 {
		return trf("Step %d of %d", state.Step, state.Total)
	}
	return ""
}

func operationTooltip(state repository.OperationState) string {
	var lines []string
	if len(state.FullRefs) > 0 {
		lines = append(lines, strings.Join(state.FullRefs, "\n"))
	}
	for _, item := range []struct {
		label string
		sha   string
	}{{"onto", state.OntoSHA}, {"orig", state.OrigSHA}, {"incoming", state.IncomingSHA}, {"stopped", state.StoppedSHA}} {
		if item.sha != "" {
			lines = append(lines, item.label+": "+item.sha)
		}
	}
	if state.HistoryPatch != nil {
		lines = append(lines,
			"history kind: "+string(state.HistoryPatch.Kind),
			"history step: "+string(state.HistoryPatch.Step),
			"source: "+state.HistoryPatch.SourceSHA,
			"destination: "+state.HistoryPatch.DestinationSHA,
			"patch digest: "+state.HistoryPatch.PatchDigest,
			"compensation digest: "+state.HistoryPatch.CompensationSHA)
	}
	return strings.Join(lines, "\n")
}

// operationControls keeps recovery actions with the operation context in the
// Changes pane. Continue and Abort retain the same preflight, fingerprint and
// confirmation paths they used in the repository header.
func (a *app) operationControls() {
	conflicts := conflictedFileCount(a.snapshot.Files)
	continueTooltip := tr("Continue the interrupted operation")
	if conflicts > 0 {
		continueTooltip = trf("Resolve conflicts before continuing (%d remaining)", conflicts)
	}
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Justify(s.End), s.Align(s.Center), s.Gap(6), s.Wrap(true), s.Padding(0, 10, 8, 10)).Label(tr("Operation context")).Children(func() {
		if a.operationCan(repository.OperationActionContinue) && !a.mergeInProgress() {
			iconTextButtonState("Continue", continueTooltip, continueIcon, false,
				a.actionBusy || conflicts > 0, func() {
					if a.actionBusy || hasConflictedFiles(a.snapshot.Files) {
						return
					}
					a.confirmContinueOperation()
				})
		}
		if a.operationCan(repository.OperationActionSkip) {
			iconTextButtonState("Skip", "Skip the stopped step and continue the remaining operation", skipIcon, false,
				a.actionBusy, a.confirmSkipOperation)
		}
		if a.operationCan(repository.OperationActionAbort) {
			iconTextButton("Abort", "Abort the interrupted operation", abortIcon, a.actionBusy,
				a.confirmAbortOperation)
		}
	})
}

// operationContextView is the compact recovery card above Changes. Every ref,
// SHA and count comes from Git's live operation metadata; no commit list or
// short branch name is used to fill in missing facts.
func (a *app) operationContextView() {
	c := ui.Current()
	state := a.snapshot.OperationState
	if state == nil {
		return
	}
	theme := c.Theme()
	tooltip := operationTooltip(*state)
	card := ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Label(tr("Operation context"))
	card.Children(func() {
		// Adjust on the Changes pane's own width rather than the window's.
		// Compact space is spent on the operation and its resolution.
		paneWidth := a.measuredPaneWidth(card)
		compact := paneWidth <= 0 || paneWidth < 360
		guidedDetail := normalizeConflictActionStyle(a.settings.ConflictActionStyle) == conflictActionStyleGuided &&
			!a.guidedOperationGuideHidden
		// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.09)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(s.Palette.Accent.Alpha(0.28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		panel := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(s.Palette.
			Accent.Alpha(0.09)), s.BorderWidth(1), s.BorderColor(s.Palette.
			Accent.Alpha(0.28)), s.Radius(theme.Radius)).
			Tooltip(tooltip)
		panel.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(10), s.Padding(8, 10)).Children(func() {
				ui.Icon(branchIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
				context := strings.Join(state.FullRefs, " · ")
				if compact {
					context = strings.TrimPrefix(context, "refs/heads/")
					context = strings.TrimPrefix(context, "refs/remotes/")
				}
				if context == "" {
					context = shortOperationSHA(state.StoppedSHA)
					if context == "" {
						context = shortOperationSHA(state.OntoSHA)
					}
				}
				ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Wrap(true)).Children(func() {
						ui.Text(strings.ToUpper(string(state.Type))).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if progress := operationProgress(*state); progress != "" && !guidedDetail {
							ui.Badge(progress)
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if state.HistoryPatch != nil {
							ui.Badge(tr("Custom Patch") + " · " + string(state.HistoryPatch.Step))
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if state.Done > 0 && !compact {
							ui.Text(trf("%d completed", state.Done)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
						}
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if context != "" {
						contextLine := ui.Text(context).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1)).Tooltip(tooltip)
						if guidedDetail {
							// TODO(mygo 1.0): .MaxWidthPercent is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
							contextLine.MinWidth(0).MaxWidthPercent(100)
						} else {
							// TODO(mygo 1.0): .SingleLine is an attribute now: put s.SingleLine(true) in the element's Style, given a signal or a function of the state
							contextLine.SingleLine()
						}
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if conflicts := conflictedFileCount(a.snapshot.Files); conflicts > 0 && !guidedDetail {
						ui.Textf(tr("%d file%s with conflicts"), conflicts, plural(conflicts)).
							Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
						// Keep the guidance on its own line instead of squeezing it
						// into the conflict count when space is tight.
						ui.Text(a.operationGuidance()).
							Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
					}
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if state.Type == repository.OperationTypeRebase || state.Type == repository.OperationTypePullRebase {
					after := navButtonBase().Style(s.Width(30), s.Height(26), s.Align(s.Center), s.Justify(s.Center)).Label(tr("Back to Rebase TODO")).
						Tooltip(tr("Return to the real rebase steps after resolving conflicts"))
					after.Children(func() { ui.Icon(rebaseIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent)) })
					after.OnClick(func() {
						a.openRebaseWorkspace()
					})
				}
				if a.hasRestorableFileRecovery() {
					rowIconButton(tr("Conflict recovery"), tr("Restore an original unresolved file and its index stages"), softResetIcon, func() {
						a.savedWorkPanel = 0
						a.showRecoveryModal = true
					})
				}
			})
			a.operationControls()
		})
		if normalizeConflictActionStyle(a.settings.ConflictActionStyle) == conflictActionStyleGuided {
			a.guidedOperationGuide()
		}
	})
}

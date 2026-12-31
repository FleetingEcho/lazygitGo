package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// deleteHookRun removes one run from the history. Runs of Git hooks are read from
// a file, so one of those is removed there too, or it would come back.
func (a *app) deleteHookRun(run *hookLogEntry) {
	if strings.HasPrefix(run.source, "Git ") {
		if err := removeGitHookRun(a.dataDir(), run.when, run.source, run.branch); err != nil {
			a.notify("error", "Could not delete the hook history", safeError(err))
			return
		}
	}
	a.hooksRun.log = slices.DeleteFunc(a.hooksRun.log, func(kept *hookLogEntry) bool { return kept == run })
}

func (a *app) confirmClearHookHistory() {
	a.askConfirm(confirmRequest{
		title:        "Clear hook history",
		message:      "Clear the hook history?",
		detail:       "Every recorded run of the hooks is removed, in all repositories. This cannot be undone.",
		confirmLabel: "Clear",
		destructive:  true,
		run: func() {
			if err := clearGitHookRuns(a.dataDir()); err != nil {
				a.notify("error", "Could not delete the hook history", safeError(err))
				return
			}
			a.hooksRun.log = nil
		},
	})
}

// hookHistory is the Hooks tab of the command log: every run of the push
// hooks, newest first, from a push and from a test.
func (a *app) hookHistory() {
	a.syncGitHookRuns()
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.DynamicOn(live(func() string {
			if len(a.hooksRun.log) == 0 {
				return "0"
			}
			return fmt.Sprintf("%d|%s|%s", len(a.hooksRun.log), a.hooksRun.log[0].when, a.hooksRun.log[0].outcome)
		}), func(string) {
			if len(a.hooksRun.log) == 0 {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(28)).Children(func() {
					ui.Text(tr("No hook has run yet.")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for _, run := range a.hooksRun.log {
					run := run
					ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Padding(9, 6)).Selectable().Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinWidth(0)).Children(func() {
							ui.Text(run.when.Format(commandLogTimestampLayout)).
								Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
							hookChip(tr(run.source), s.Palette.Accent)
							hookChip(hookOutcomeName(run.outcome), hookTestColor(run.outcome))
							ui.Text(run.branch).Style(smallText(1), s.SingleLine(true), s.NoShrink(true))
							ui.Text(strings.Join(run.hooks, ", ")).
								Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
							flatIconButton("Delete hook run", "Delete this run from the history", trashIcon, 14, 4, nil, func() {
								a.deleteHookRun(run)
							})
						})
						for _, line := range run.lines {
							ui.Text(line).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(0, 0, 0, 8))
						}
					})
					ui.Divider()
				}
			})
		})
	})
	ui.Divider()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		a.downloadLogButton()
		ui.Text(live(func() string {
			if n := len(a.hooksRun.log); n != 1 {
				return trf("%d runs", n)
			}
			return tr("1 run")
		})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
		navPrimaryButton(tr("Done")).OnClick(handler(a.closeCommandLog))
	})
}

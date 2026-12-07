package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const agentOverlapVisibleFindingLimit = 100

func (a *app) agentOverlapModal() {
	c := ui.Current()
	a.repositoryFormModal(&a.agents.overlap.open, 860, "Parallel change risks",
		"Base-to-final results, including committed and dirty output. Findings are review hints, not predicted merge conflicts.", fileBracesIcon, func() {
			theme := c.Theme()
			state := &a.agents.overlap
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.loading {
				ui.Text(tr("Analyzing explicit task worktrees…")).Style(s.TextColor(s.Palette.TextMuted))
				return
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(state.errors) > 0 {
				ui.Text(tr("Some tasks could not be analyzed; findings below are partial.")).Style(s.TextColor(s.Palette.Warning))
				ui.ScrollView().Style(s.MaxHeight(90), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Gap(4)).Children(func() {
						for _, failure := range state.errors {
							ui.Text(failure).Style(s.TextColor(s.Palette.Warning)).Selectable()
						}
					})
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(state.report.Findings) == 0 {
				ui.Text(tr("No shared-path risks found in the analyzed results.")).Style(s.TextColor(s.Palette.Success))
			} else {
				ui.Textf(tr("%d review findings"), len(state.report.Findings)).Style(s.FontWeight(s.Bold))
				ui.ScrollView().Style(s.MaxHeight(360), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Gap(12)).Children(func() {
						for index, finding := range state.report.Findings {
							if index == agentOverlapVisibleFindingLimit {
								ui.Textf(tr("Showing the first %d findings; narrow the task set for a smaller report."), agentOverlapVisibleFindingLimit).Style(s.TextColor(s.Palette.TextMuted))
								break
							}
							ui.Column().Style(s.Gap(3)).Children(func() {
								ui.Text(agentOverlapFindingTitle(finding)).Style(s.FontWeight(s.Bold)).Selectable()
								ui.Text(finding.Path).Style(s.TextColor(s.Palette.Accent)).Selectable()
								if detail := agentOverlapFindingDetail(finding); detail != "" {
									ui.Text(detail).Style(s.FontSize(theme.FontSize-1), s.TextColor(s.Palette.TextMuted)).Selectable()
								}
							})
						}
					})
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(state.report.Diagnostics) > 0 {
				ui.Text(tr("Some patch details could not be interpreted.")).Style(s.TextColor(s.Palette.Warning))
				ui.ScrollView().Style(s.MaxHeight(80), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Gap(3)).Children(func() {
						for _, diagnostic := range state.report.Diagnostics {
							ui.Text(agentOverlapDiagnostic(diagnostic)).Style(s.TextColor(s.Palette.TextMuted)).Selectable()
						}
					})
				})
			}
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				navPrimaryButton(tr("Analyze again")).OnClick(a.beginAgentOverlapAnalysis)
			})
		})
}

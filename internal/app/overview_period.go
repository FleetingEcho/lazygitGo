package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const overviewPeriodLayout = "2006-01-02 15:04"

func overviewPresetLabel(days int) string {
	switch days {
	case 1:
		return tr("1 day")
	case 7:
		return tr("1 week")
	case 14:
		return tr("2 weeks")
	case 30:
		return tr("1 month")
	default:
		return trf("%d days", days)
	}
}

func (o *overviewState) overviewReadPeriod(now time.Time) overviewPeriod {
	if o.period != nil {
		return overviewPeriod{From: o.period.From, To: o.period.To.Add(time.Minute - time.Second)}
	}
	days := overviewRanges[o.rangeIdx]
	from := now.AddDate(0, 0, -days)
	if days == 30 {
		lastDay := time.Date(now.Year(), now.Month(), 0, 0, 0, 0, 0, now.Location()).Day()
		from = time.Date(now.Year(), now.Month()-1, min(now.Day(), lastDay),
			now.Hour(), now.Minute(), now.Second(), now.Nanosecond(), now.Location())
	}
	return overviewPeriod{From: from, To: now}
}

func (a *app) selectOverviewPreset(o *overviewState, index int) {
	o.rangeIdx, o.period = index, nil
	a.saveOverviewRange()
	a.reloadOverview()
}

func (a *app) openOverviewPeriod(o *overviewState) {
	period := o.overviewReadPeriod(time.Now())
	if o.period != nil {
		period = *o.period
	}
	period.From = period.From.Local().Truncate(time.Minute)
	period.To = period.To.Local().Truncate(time.Minute)
	o.periodDraft = &period
}

func (a *app) overviewRangeControl(o *overviewState) {
	c := ui.Current()
	theme := c.Theme()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if o.searching() {
		ui.Text(tr("All time")).Style(s.Padding(4, 8), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
		return
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if period := o.period; period != nil {
			label := period.From.Local().Format(overviewPeriodLayout) + " – " + period.To.Local().Format(overviewPeriodLayout)
			button := compactTextButton(navButton("")).Label(label).Tooltip(tr("Custom period")).
				OnClick(func() { a.openOverviewPeriod(o) })
			button.Children(func() { ui.Text(label).Style(s.SingleLine(true), s.FontSize(theme.FontSize-1)) })
			// Back to the preset range the custom period replaced.
			iconButton("Reset period", "Clear the custom period and use the time range again", closeIcon, false,
				func() { a.selectOverviewPreset(o, o.rangeIdx) })
		}
		dropdown := compactTextButton(navButton("")).Label(tr("Time range")).Style(s.Gap(6))
		if o.period != nil {
			dropdown = compactIconButton(dropdown)
		}
		dropdown.PopoverMenuButton(func(menu *ui.Menu) {
			for index, days := range overviewRanges {
				menu.Item(overviewPresetLabel(days)).Checked(o.period == nil && index == o.rangeIdx).OnClick(func() {
					a.selectOverviewPreset(o, index)
				})
			}
			menu.Separator()
			menu.Item(tr("Custom period")).OnClick(func() {
				a.openOverviewPeriod(o)
			})
		}, ui.PopoverMenuButtonOptions{At: s.AnchorBottomEnd, Self: s.AnchorTopEnd})
		dropdown.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if o.period == nil {
				ui.Text(overviewPresetLabel(overviewRanges[o.rangeIdx])).Style(s.SingleLine(true))
			}
			ui.Icon(chevronDownIcon).Style(s.FontSize(13))
		})
	})
}

func (a *app) overviewPeriodModal(o *overviewState) {
	c := ui.Current()
	draft := o.periodDraft
	if draft == nil {
		return
	}
	theme := c.Theme()
	closeModal := func() { o.periodDraft = nil }
	apply := func() {
		if !draft.valid() {
			return
		}
		period := *draft
		o.period = &period
		closeModal()
		a.saveOverviewRange()
		a.reloadOverview()
	}
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center), s.Background(s.RGBA(0, 0, 0, 0.45))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.Children(func() {
			panel := ui.Column().Style(s.Width(460), s.MaxWidth(s.Percent(94)), s.Padding(18), s.Gap(12), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr("Custom period"))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr("Custom period")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1))
					iconButton("Close", "Close (Esc)", closeIcon, false, closeModal)
				})
				overviewPeriodField("From", &draft.From)
				overviewPeriodField("To", &draft.To)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !draft.valid() {
					ui.Text(tr("From must be on or before To.")).Style(s.TextColor(s.Palette.Danger))
				}
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Cancel")).OnClick(closeModal)
					navPrimaryButton(tr("Apply")).Disabled(!draft.valid()).OnClick(apply)
				})
			})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				closeModal()
			}
		})
	})
}

func overviewPeriodField(caption string, value *time.Time) {
	label := tr(caption)
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		ui.Text(label).Style(s.FontWeight(s.Bold))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			recordedInput(ui.DateInput(value)).Style(s.Grow(3)).Label(trf("%s date", label))
			recordedInput(ui.TimeInput(value)).Style(s.Grow(2)).Label(trf("%s time", label))
		})
	})
}

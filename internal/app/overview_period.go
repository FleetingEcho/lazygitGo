package app

import (
	"time"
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
	// uiport: stub. Original: git show 6290ff7:internal/app/overview_period.go
}

func (a *app) overviewPeriodModal(o *overviewState) {
	// uiport: stub. Original: git show 6290ff7:internal/app/overview_period.go
}

func overviewPeriodField(caption string, value *time.Time) {
	// uiport: stub. Original: git show 6290ff7:internal/app/overview_period.go
}

package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// compactTimeRoom is how wide a list of one-line commits is before its rows say
// when each was made. A narrower one leaves the room to the subjects.
const compactTimeRoom float32 = 720

// commitClock is when a commit was made, by this computer's clock.
func commitClock(unix int64) string {
	return time.Unix(unix, 0).Format("2006-01-02 15:04")
}

// commitWhen is when a commit was made as the lists say it: how long ago, or
// the date and time if the user chose that.
func (a *app) commitWhen(unix int64) string {
	if a.settings.CommitDatesExact && unix > 0 {
		return commitClock(unix)
	}
	return relTime(unix)
}

// commitTimeText is when a listed commit was made. Its tooltip has the whole
// date and how long ago that is, whichever of them the list shows.
func (a *app) commitTimeText(commit repository.Commit, style ...s.Attr) {
	unix := commit.UnixTimestamp
	if unix <= 0 {
		return
	}
	ui.Text(live(func() string { return a.commitWhen(unix) })).Style(s.SingleLine(true)).Style(style...).
		Tooltip(live(func() string {
			return time.Unix(unix, 0).Format("2006-01-02 15:04:05 -07:00") + " · " + relTime(unix)
		}))
}

// compactCommitTime ends a one-line row with when its commit was made, if the
// list, which is as large as pane, has the room.
func (a *app) compactCommitTime(commit repository.Commit, row ui.ListRow, pane ui.Reader[ui.Size]) {
	if pane == nil {
		return
	}
	ui.Show(func() bool { return pane.Get().Width >= compactTimeRoom }, func() {
		// The times end at one line, and the authors before them start at one.
		a.commitTimeText(commit, commitMetaStyle(row), s.NoShrink(true), s.TextAlign(s.End), restyled(func(t *ui.Theme) s.Attr {
			ems := float32(8)
			if a.settings.CommitDatesExact {
				ems = 9
			}
			return s.MinWidth(ems * t.FontSize)
		}))
	})
}

func (a *app) setCommitDatesExact(on bool) {
	if a.settings.CommitDatesExact == on {
		return
	}
	a.settings.CommitDatesExact = on
	a.saveSettings()
}

// commitTimeMenu chooses how the lists say when a commit was made. Its two
// choices are this commit's own time, written either way.
func (a *app) commitTimeMenu(m *ui.Menu, commit repository.Commit) {
	unix := commit.UnixTimestamp
	if unix <= 0 {
		return
	}
	m.Submenu(tr("Show time as"), func(sub *ui.Menu) {
		exact := a.settings.CommitDatesExact
		sub.Item(relTime(unix)).Radio(!exact).OnClick(handler(func() { a.setCommitDatesExact(false) }))
		sub.Item(commitClock(unix)).Radio(exact).OnClick(handler(func() { a.setCommitDatesExact(true) }))
	})
}

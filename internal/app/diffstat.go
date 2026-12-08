package app

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitDiffStatBlocks keeps a fixed six-square footprint for every commit.
// Mixed changes always show both colors, even for a very small minority.
func (a *app) commitDiffStatBlocks(commit repository.Commit) {
	c := ui.Current()
	if commit.IsInternalRecovery() {
		// These are topology/archival nodes, not ordinary user commits. In
		// particular, workspace metadata can contain the full index, worktree and
		// pinned objects; asking Git for its line totals can take seconds and
		// hundreds of megabytes. Keep the row explicit without entering the
		// progressive statistics queue.
		ui.Badge(tr("Recovery"))
		return
	}
	size := max(float32(6), c.Theme().FontSize/2)
	added, deleted, ready := a.commitLineCounts(commit)
	if !ready {
		pendingDiffStatBlocks(commit.ShortHash, size)
		return
	}
	if a.commitStatsSkipped(commit) {
		skippedDiffStatBlocks(commit.ShortHash, size)
		return
	}
	commitDiffStatBlocksSized(commit.ShortHash, added, deleted, size)
}

// skippedDiffStatBlocks is the six squares of a commit whose lines were not
// counted: all neutral, with a tooltip that says why, never a count of zero.
func skippedDiffStatBlocks(hash string, size float32) {
	label := trf("The lines of %s are not counted", hash)
	row := ui.Row().Style(s.Gap(2), s.NoShrink(true), s.Align(s.Center)).Label(label).Description(label)
	row.Children(func() {
		for i := 0; i < 6; i++ {
			// TODO(mygo 1.0): .Background(s.Palette.TextMuted.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(1), s.Background(s.Palette.TextMuted.Alpha(0.35)))
		}
	})
	skippedLinesTooltip(row)
}

// skippedLinesTooltip says why a commit shows no line counts.
func skippedLinesTooltip(anchor ui.Element) {
	richTooltip(anchor, richTip{
		Title: tr("Lines not counted"),
		Body:  trf("This commit changes more than %d files, so its added and deleted lines are not counted.", repository.LargeCommitFileLimit),
	})
}

// commitFileDiffStat is the figure at the end of a commit's changed-file row:
// the lines it added and deleted, or, when the commit has too many files to
// count them, a dash that explains itself. A selected row is highlighted, so
// its count text is drawn strong.
func commitFileDiffStat(file repository.CommitFile, strong bool) {
	c := ui.Current()
	if !file.LinesSkipped {
		fileDiffStatCounts(file.Path, file.LinesAdded, file.LinesDeleted, strong)
		return
	}
	theme := c.Theme()
	label := trf("The lines of %s are not counted", file.Path)
	dash := ui.Row().Style(s.NoShrink(true), s.Align(s.Center)).Label(label)
	dash.Children(func() {
		ui.Text("—").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
	})
	skippedLinesTooltip(dash)
}

// commitDiffStatBlocksSized is commitDiffStatBlocks with squares of the given
// size, for places where they are the main figure.
func commitDiffStatBlocksSized(hash string, added, deleted int, size float32) {
	green := 0
	switch {
	case added > 0 && deleted > 0:
		green = min(5, max(1, int(math.Round(6*float64(added)/(float64(added)+float64(deleted))))))
	case added > 0:
		green = 6
	}
	label := trf("Diff statistics for %s: %d additions, %d deletions", hash, added, deleted)
	row := ui.Row().Style(s.Gap(2), s.NoShrink(true), s.Align(s.Center)).Label(label).Description(label)
	row.Children(func() {
		for i := 0; i < 6; i++ {
			color := s.Palette.Danger
			if added == 0 && deleted == 0 {
				color = s.Palette.TextMuted.Alpha(0.35)
			} else if i < green {
				color = s.Palette.Success
			}
			block := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(1), s.Background(color)).Description(label)
			commitDiffStatTooltip(block, added, deleted)
		}
	})
	commitDiffStatTooltip(row, added, deleted)
}

func commitDiffStatTooltip(anchor ui.Element, added, deleted int) {
	// TODO(mygo 1.0): ui.TooltipBase takes the tip's text in 1.0, which also names the anchor for assistive technology: ui.TooltipBase(anchor, text, fn)
	ui.TooltipBase(anchor, func(tip ui.Element) {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		tip.Padding(6, 9).Radius(5).Background(s.Palette.Surface).Border(1, s.Palette.Border).
			Shadow(0, 2, 8, 0, s.RGBA(0, 0, 0, 0.2)).Margin(0, 0, 6, 0).
			Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text("+"+groupedNumber(added)).Style(s.TextColor(s.Palette.Success), s.SingleLine(true))
					ui.Text("−"+groupedNumber(deleted)).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true))
				})
			})
	})
}

// fileDiffStatCounts shows the exact number of added and deleted lines on a
// changed-file row as pure colored text. Zero counts stay visible so every row
// reports both sides of its change, including untracked and binary files whose
// loader has no textual line count. A selected row carries a highlight
// background, so its text is drawn strong (bold) and stays clear over it.
func fileDiffStatCounts(path string, added, deleted int, strong bool) {
	c := ui.Current()
	theme := c.Theme()
	label := trf("Diff statistics for %s: %d additions, %d deletions", path, added, deleted)
	ui.Row().Style(s.Gap(6), s.NoShrink(true), s.Align(s.Center)).Label(label).Tooltip(label).Children(func() {
		additions := ui.Textf("+%d", added).Style(s.TextColor(s.Palette.Success), s.FontSize(theme.FontSize-1))
		deletions := ui.Textf("−%d", deleted).Style(s.TextColor(s.Palette.Danger), s.FontSize(theme.FontSize-1))
		if strong {
			// TODO(mygo 1.0): .Bold is an attribute now: put s.FontWeight(s.Bold) in the element's Style, given a signal or a function of the state
			additions = additions.Bold()
			// TODO(mygo 1.0): .Bold is an attribute now: put s.FontWeight(s.Bold) in the element's Style, given a signal or a function of the state
			deletions = deletions.Bold()
		}
	})
}

// pendingDiffStatBlocks is the diff statistic's six squares while the counts are
// still being read: the same squares, lit one after another, so the row says
// they are loading instead of showing a commit that changed nothing. Each frame
// schedules the next while it is drawn, so the animation stops by itself once
// the row is no longer shown.
func pendingDiffStatBlocks(hash string, size float32) {
	c := ui.Current()
	const count = 6
	const step = 130 * time.Millisecond
	phase := int(time.Now().UnixMilli()/step.Milliseconds()) % (count + 2)
	label := trf("Reading the diff statistics of %s", hash)
	ui.Row().Style(s.Gap(2), s.NoShrink(true), s.Align(s.Center)).Label(label).Description(label).Children(func() {
		for i := 0; i < count; i++ {
			alpha := float32(0.25)
			switch phase - i {
			case 0:
				alpha = 1
			case 1:
				alpha = 0.6
			}
			// TODO(mygo 1.0): .Background(s.Palette.TextMuted.Alpha(0.2 + 0.6*alpha)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(1), s.Background(s.Palette.TextMuted.Alpha(0.2+0.6*alpha)))
		}
	})
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	time.AfterFunc(step, c.Services().Invalidate)
}

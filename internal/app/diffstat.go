package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitDiffStatBlocks keeps a fixed six-square footprint for every commit.
// Mixed changes always show both colors, even for a very small minority.
func (a *app) commitDiffStatBlocks(commit repository.Commit) {
	// uiport: stub. Original: git show a64f6cf:internal/app/diffstat.go
}

// skippedDiffStatBlocks is the six squares of a commit whose lines were not
// counted: all neutral, with a tooltip that says why, never a count of zero.
func skippedDiffStatBlocks(hash string, size float32) {
	// uiport: stub. Original: git show a64f6cf:internal/app/diffstat.go
}

// skippedLinesTooltip says why a commit shows no line counts.
func skippedLinesTooltip(anchor ui.Element) {
	// uiport: stub. Original: git show a64f6cf:internal/app/diffstat.go
}

// commitFileDiffStat is the figure at the end of a commit's changed-file row:
// the lines it added and deleted, or, when the commit has too many files to
// count them, a dash that explains itself. A selected row is highlighted, so
// its count text is drawn strong.
func commitFileDiffStat(file repository.CommitFile, strong bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/diffstat.go
}

// commitDiffStatBlocksSized is commitDiffStatBlocks with squares of the given
// size, for places where they are the main figure.
func commitDiffStatBlocksSized(hash string, added, deleted int, size float32) {
	// uiport: stub. Original: git show a64f6cf:internal/app/diffstat.go
}

func commitDiffStatTooltip(anchor ui.Element, added, deleted int) {
	// uiport: stub. Original: git show a64f6cf:internal/app/diffstat.go
}

// fileDiffStatCounts shows the exact number of added and deleted lines on a
// changed-file row as pure colored text. Zero counts stay visible so every row
// reports both sides of its change, including untracked and binary files whose
// loader has no textual line count. A selected row carries a highlight
// background, so its text is drawn strong (bold) and stays clear over it.
func fileDiffStatCounts(path string, added, deleted int, strong bool) {
	// uiport: stub. Original: git show a64f6cf:internal/app/diffstat.go
}

// pendingDiffStatBlocks is the diff statistic's six squares while the counts are
// still being read: the same squares, lit one after another, so the row says
// they are loading instead of showing a commit that changed nothing. Each frame
// schedules the next while it is drawn, so the animation stops by itself once
// the row is no longer shown.
func pendingDiffStatBlocks(hash string, size float32) {
	// uiport: stub. Original: git show a64f6cf:internal/app/diffstat.go
}

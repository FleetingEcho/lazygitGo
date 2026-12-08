package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// timeNow is a seam so relative-time formatting is testable.
var timeNow = func() int64 { return time.Now().Unix() }

// hasStagedFiles reports whether the index holds a change that can be
// committed or stashed. A conflicted file is staged while Git records the
// merge, but it is resolved first, so it does not count as a staged change.
func hasStagedFiles(files []repository.File) bool {
	for _, file := range files {
		if file.Staged && !file.HasMergeConflicts {
			return true
		}
	}
	return false
}

// hasUnstagedFiles reports whether a file can be staged as a whole. A
// conflicted file is resolved in its own section instead.
func hasUnstagedFiles(files []repository.File) bool {
	for _, file := range files {
		if file.Unstaged && !file.HasMergeConflicts {
			return true
		}
	}
	return false
}

func conflictedFileCount(files []repository.File) int {
	count := 0
	for _, file := range files {
		if file.HasMergeConflicts {
			count++
		}
	}
	return count
}

func hasConflictedFiles(files []repository.File) bool {
	return conflictedFileCount(files) > 0
}

func statusColor(theme *ui.Theme, file repository.File) s.Color {
	if file.HasMergeConflicts {
		return theme.Danger
	}
	if file.Added {
		return theme.Success
	}
	if file.Deleted {
		return theme.Danger
	}
	return theme.Warning
}

// aheadBehind returns the counts of a branch when Git could determine them.
// Git hands lazygit the placeholder "?" instead of a count when the
// remote-tracking ref is not local yet or the upstream is gone, and that
// placeholder must never appear as a number beside "ahead" or "behind".
func aheadBehind(branch repository.Branch) (ahead string, behind string, known bool) {
	ahead, behind, known = branch.Ahead, branch.Behind, false
	if ahead == "" || ahead == "?" || behind == "" || behind == "?" {
		return "", "", false
	}
	return ahead, behind, true
}

// upstreamName is a branch's upstream as Git writes it, "origin/main", or ""
// when the branch tracks none.
func upstreamName(branch repository.Branch) string {
	if branch.UpstreamRemote == "" {
		return ""
	}
	if branch.UpstreamBranch != "" {
		return branch.UpstreamRemote + "/" + branch.UpstreamBranch
	}
	return branch.UpstreamRemote
}

// upstreamUnknown explains a missing count for the detail pane: why Git has
// no ahead/behind for a branch that does track a remote.
func upstreamUnknown(branch repository.Branch) string {
	upstream := upstreamName(branch)
	if upstream == "" {
		return ""
	}
	if branch.UpstreamGone {
		return trf("Upstream %s no longer exists.", upstream)
	}
	return trf("Git cannot tell ahead or behind until %s is fetched.", upstream)
}

// aheadTooltip explains the up arrow beside a branch: the commits are on
// this branch and not on the branch it tracks, until a push publishes them.
func aheadTooltip(branch repository.Branch) string {
	if upstream := upstreamName(branch); upstream != "" {
		return trf("Commits here are not on %s yet. Push to publish them.", upstream)
	}
	return tr("Commits here are not on the upstream yet. Push to publish them.")
}

// behindTooltip explains the down arrow beside a branch: the tracked branch
// has commits this one does not, until a pull brings them in.
func behindTooltip(branch repository.Branch) string {
	if upstream := upstreamName(branch); upstream != "" {
		return trf("%s has commits this branch does not. Pull to bring them in.", upstream)
	}
	return tr("The upstream has commits this branch does not. Pull to bring them in.")
}

// aheadCountView draws a count ahead of the tracked branch: an up arrow, the
// commits it stands for, and the tooltip that explains them.
func aheadCountView(n string, branch repository.Branch, color s.Color, size float32) {
	countView(arrowUpIcon, n, aheadTooltip(branch), color, size)
}

// behindCountView draws a count behind the tracked branch: a down arrow, the
// commits it stands for, and the tooltip that explains them.
func behindCountView(n string, branch repository.Branch, color s.Color, size float32) {
	countView(arrowDownIcon, n, behindTooltip(branch), color, size)
}

// countView is one ahead or behind count, the arrow before the number so the
// pair reads as one mark.
func countView(icon *ui.SVG, n, tooltip string, color s.Color, size float32) {
	ui.Row().Style(s.Align(s.Center), s.Gap(2)).Tooltip(tooltip).Children(func() {
		ui.Icon(icon).Style(s.FontSize(size-1), s.TextColor(color))
		ui.Text(n).Style(s.FontSize(size), s.TextColor(color))
	})
}

// statusLetter is the one letter a changed file wears at the end of its row:
// the first letter of Git's status, with an untracked file's "?" read as U.
// A name-status entry that carries a score, "R100", reads as its R.
func statusLetter(status string) string {
	if status == "" {
		return ""
	}
	if status[0] == '?' {
		return "U"
	}
	return status[:1]
}

// rowStatusColor keeps a status letter's own color at rest, and takes the
// selection's text color on a chosen row, where the accent fill would leave
// the letter hard to read, as the path does.
func rowStatusColor(theme *ui.Theme, row ui.ListRow, color s.Color) s.Color {
	if row.Selected() {
		return theme.AccentText
	}
	return color
}

// statusSlot draws a status letter at the end of a list row, right-aligned so
// the letters of a list keep one edge however wide their glyphs are.
func statusSlot(letter string, color s.Color) {
	c := ui.Current()
	// TODO(mygo 1.0): .Width(c.Theme().FontSize + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(letter).Style(s.TextColor(color), s.FontWeight(s.Bold), s.Width(c.Theme().FontSize+2), s.TextAlign(s.End))
}

// scrollbarGutter is the room a scrollable row keeps at its end for the
// list's scroll bar: the bar floats over the rows at the list's right edge
// while the pointer is on them, and without the room it covers the status
// letter at the row's end.
func scrollbarGutter(theme *ui.Theme) float32 {
	width := theme.ScrollbarWidth
	if width <= 0 {
		width = 6
	}
	// The thumb sits three DIPs in from the edge, and dragging widens it.
	return width + 5
}

// count is one branch count for a row: the value and whether it is worth
// showing, that is known and not zero.
func count(value string) (string, bool) {
	if value == "" || value == "?" || value == "0" {
		return "", false
	}
	return value, true
}

// toolbarSeparator groups related icon actions without adding another face.
func toolbarSeparator() {
	ui.Box().Style(s.Width(1), s.Height(16), s.Margin(0, 2), s.Background(s.Palette.Border))
}

// primaryIconButton is iconButton with the theme's primary look, for the
// action a pane leads with.
func primaryIconButton(label, tooltip string, icon *ui.SVG, disabled bool, run func()) {
	button := compactIconButton(navPrimaryButton(""))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr(label)).Tooltip(tr(tooltip)).Disabled(disabled).Clicked()
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14))
	})
	if clicked {
		run()
	}
}

// compactIconButton gives toolbar glyphs a smaller, consistent frame without
// changing their labels, tooltips, keyboard behavior or button semantics.
func compactIconButton(button ui.Element) ui.Element {
	barMember(button)
	// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
	return button.Size(34, 26).Padding(0).Center()
}

// compactTextButton gives labeled actions the same height and vertical rhythm
// as compactIconButton while letting their translated text choose the width.
func compactTextButton(button ui.Element) ui.Element {
	// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	return button.Height(26).Padding(2, 8).Center()
}

// smallIconButton and smallTextButton are one size below the compact pair, for
// a dense strip such as the conflict toolbar.
func smallIconButton(button ui.Element) ui.Element {
	// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
	return button.Size(28, 24).Padding(0).Center()
}

func smallTextButton(button ui.Element) ui.Element {
	// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	return button.Height(24).Padding(1, 6).Center()
}

// flatToggleIconButton keeps a view mode's active state visible and exposes
// it as a pressed toggle to assistive technology.
func flatToggleIconButton(label, tooltip string, icon *ui.SVG, size, pad float32, active bool, run func()) ui.Element {
	c := ui.Current()
	theme := c.Theme()
	button := navButtonBase().Style(s.Padding(pad), s.Radius(theme.Radius))
	barMember(button)
	button.Label(tr(label)).Tooltip(tr(tooltip)).Checked(active)
	color := s.Palette.TextMuted
	if active {
		color = s.Palette.Accent
	}
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(size), s.TextColor(color))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if active {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.Accent.Alpha(0.14))
	} else if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.OnClick(func() {
		run()
	})
	return button
}

// flatIconButton is a borderless icon button for a pane's header and its
// section bars: it takes no face until hovered, and stays out of the way
// while its action cannot run.
func flatIconButton(label, tooltip string, icon *ui.SVG, size, pad float32, disabled bool, run func()) {
	c := ui.Current()
	theme := c.Theme()
	button := navButtonBase().Style(s.Padding(pad), s.Radius(theme.Radius))
	barMember(button)
	button.Label(tr(label)).Tooltip(tr(tooltip)).Disabled(disabled)
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(size), s.TextColor(s.Palette.TextMuted))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() && !disabled {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	button.OnClick(func() {
		run()
	})
}

const (
	paneToggleSize     float32 = 24
	paneToggleHeight   float32 = 20
	paneToggleTopInset float32 = 16
)

// collapsiblePaneSplit is a draggable horizontal split with an always-visible
// pane-state button at its top-right. Hiding the first pane leaves a slim rail
// for its restore button, so the control never covers the remaining content.
func collapsiblePaneSplit(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	collapsiblePaneSplitLane(size, collapsed, expandLabel, first, second)
}

// collapsibleContentPaneSplit is collapsiblePaneSplit for a workspace page,
// whose panes are island cards: its rail spans what those cards do.
func (a *app) collapsibleContentPaneSplit(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	collapsiblePaneSplitWithInset(collapsed, expandLabel, islandGap/2, first, second,
		pixelSplitter(size, func(size *float32) { paneSplit(size, first, second).Style(s.Width(s.Fill), s.Height(s.Fill)) }))
}

func collapsiblePaneSplitLane(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	collapsiblePaneSplitWith(collapsed, expandLabel, first, second,
		pixelSplitter(size, func(size *float32) { paneSplit(size, first, second).Style(s.Width(s.Fill), s.Height(s.Fill)) }))
}

// collapsiblePaneSplitNested is collapsiblePaneSplit for a split inside an
// island card: its divider's masked ends take the card's color, not the
// darker backdrop that shows between cards.
func collapsiblePaneSplitNested(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	collapsiblePaneSplitWith(collapsed, expandLabel, first, second,
		pixelSplitter(size, func(size *float32) {
			paneSplitInCard(size, first, second).Style(s.Width(s.Fill), s.Height(s.Fill))
		}))
}

// paneSplitter draws a collapsible split. extent is the first pane's full width
// for a host of the given width (nil when the split does not animate); draw
// builds the split, with the first pane at width, or at its own size when width
// is negative, so that a drag still changes it.
type paneSplitter struct {
	extent func(hostWidth float32) float32
	draw   func(width, hostWidth float32)
}

// pixelSplitter is a split whose first pane has a size in DIPs.
func pixelSplitter(size *float32, build func(size *float32)) paneSplitter {
	return paneSplitter{
		extent: func(float32) float32 { return *size },
		draw: func(width, _ float32) {
			if width < 0 {
				build(size)
				return
			}
			build(&width)
		},
	}
}

// percentSplitter is a split whose first pane has a share of the host.
func percentSplitter(percent *float32, build func(percent *float32)) paneSplitter {
	return paneSplitter{
		extent: func(hostWidth float32) float32 { return *percent / 100 * hostWidth },
		draw: func(width, hostWidth float32) {
			if width < 0 || hostWidth <= 0 {
				build(percent)
				return
			}
			share := width / hostWidth * 100
			build(&share)
		},
	}
}

// collapsiblePaneSplitPercent keeps a responsive percentage split while using
// the same slim restore rail as pixel-sized workspace panes.
func collapsiblePaneSplitPercent(percent *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	collapsiblePaneSplitPercentLane(percent, collapsed, expandLabel, first, second)
}

func (a *app) collapsibleContentPaneSplitPercent(percent *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	collapsiblePaneSplitWithInset(collapsed, expandLabel, islandGap/2, first, second,
		percentSplitter(percent, func(percent *float32) {
			paneSplitPercent(percent, first, second).Style(s.Width(s.Fill), s.Height(s.Fill))
		}))
}

func collapsiblePaneSplitPercentLane(percent *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	collapsiblePaneSplitWith(collapsed, expandLabel, first, second,
		percentSplitter(percent, func(percent *float32) {
			paneSplitPercent(percent, first, second).Style(s.Width(s.Fill), s.Height(s.Fill))
		}))
}

const (
	// paneRailWidth is a collapsed pane's rail: its toggle and its gap.
	paneRailWidth = paneToggleSize + islandGap
	// paneRailShowsBelow is how far open a sliding pane is when it turns into its
	// rail: the part of the slide in which its content is too squeezed to read.
	paneRailShowsBelow float32 = 0.4
)

// paneCollapseDuration is how long a pane takes to slide shut or open. It is a
// variable so tests, which assert the settled layout, can turn the motion off.
var paneCollapseDuration = 200 * time.Millisecond

func b2f(on bool) float32 {
	if on {
		return 1
	}
	return 0
}

const (
	paneResizeGripWidth  float32 = 12
	paneResizeGripLength float32 = 32
	paneResizeLineInset  float32 = 12
)

// paneSplit keeps MyGo's accessible split control and adds the small,
// centered sash grip used throughout the island workspace. The grip owns the
// pointer over its visible area, so it mirrors the split's drag into size.
func paneSplit(size *float32, first, second func()) ui.Element {
	return paneSplitWithGrip(size, false, false, first, second)
}

func paneSplitPercent(percent *float32, first, second func()) ui.Element {
	return paneSplitWithGrip(percent, false, true, first, second)
}

func paneSplitVertical(size *float32, first, second func()) ui.Element {
	return paneSplitWithGrip(size, true, false, first, second)
}

// paneSplitVerticalReserve keeps a structural minimum height for the second
// pane while the user drags, independently of either pane's content.
func paneSplitVerticalReserve(size *float32, secondMin, inset float32, first, second func()) ui.Element {
	withSpace := func(before bool, content func()) func() {
		return func() {
			pane := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
			if before {
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				pane.Padding(0, 0, inset, 0)
			} else {
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				pane.Padding(inset, 0, 0, 0)
			}
			pane.Children(content)
		}
	}
	// The requested minimum belongs to the second pane's content, not to
	// the breathing room above its divider.
	return paneSplitCore(size, true, false, secondMin+inset, true,
		withSpace(true, first), withSpace(false, second))
}

func paneSplitVerticalPercent(percent *float32, first, second func()) ui.Element {
	return paneSplitWithGrip(percent, true, true, first, second)
}

func paneSplitWithGrip(value *float32, vertical, percent bool,
	first, second func()) ui.Element {
	return paneSplitWithGripReserve(value, vertical, percent, 0, first, second)
}

// paneSecondMinWidth is the room a side-by-side split always leaves its second
// pane when the window can spare it, so a wide first pane cannot squeeze the
// details beside it into an unusable strip on a narrow window.
const paneSecondMinWidth float32 = 200

func paneSplitWithGripReserve(value *float32, vertical, percent bool, secondMin float32,
	first, second func()) ui.Element {
	return paneSplitCore(value, vertical, percent, secondMin, false, first, second)
}

// paneSplitInCard is paneSplit for a split inside an island card, where the
// divider's masked ends take the card's color.
func paneSplitInCard(size *float32, first, second func()) ui.Element {
	return paneSplitCore(size, false, false, 0, true, first, second)
}

// paneSplitVerticalInCard is paneSplitVertical for a split inside an island
// card, where the divider's ends are masked in the card's own color rather than
// the darker backdrop that shows between cards.
func paneSplitVerticalInCard(size *float32, first, second func()) ui.Element {
	return paneSplitCore(size, true, false, 0, true, first, second)
}

// paneSplitCore is the split every paneSplit* builds; inCard says the split
// sits inside a card, so its divider's masked ends take the card's color.
func paneSplitCore(value *float32, vertical, percent bool, secondMin float32,
	inCard bool, first, second func()) ui.Element {
	c := ui.Current()
	theme := c.Theme()
	mask := islandBackdrop(theme)
	if inCard {
		mask = s.Palette.Background
	}
	if !vertical && !percent && secondMin == 0 {
		secondMin = paneSecondMinWidth
	}
	host := ui.Box().Style(s.Grow(1))
	if vertical {
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
		host.FillWidth()
	} else {
		// TODO(mygo 1.0): .FillHeight is an attribute now: put s.Height(s.Fill) in the element's Style, given a signal or a function of the state
		host.FillHeight()
	}
	host.Children(func() {
		bounds := host.Bounds()
		total := bounds.W
		if vertical {
			total = bounds.H
		}
		capFirst := func(v float32) float32 {
			if secondMin > 0 && total > 0 {
				maximum := max(total-1-secondMin, theme.Space(10))
				return min(v, maximum)
			}
			return v
		}
		controlled := capFirst(*value)
		size := value
		if secondMin > 0 && !percent {
			size = &controlled
		}
		splitter := ui.Element{}
		switch {
		case vertical && percent:
			splitter = ui.SplitVerticalPercent(value, first, second).Style(s.Width(s.Fill), s.Height(s.Fill))
		case vertical:
			splitter = ui.SplitVertical(size, first, second).Style(s.Width(s.Fill), s.Height(s.Fill))
		case percent:
			splitter = ui.SplitPercent(value, first, second).Style(s.Width(s.Fill), s.Height(s.Fill))
		default:
			splitter = ui.Split(size, first, second).Style(s.Width(s.Fill), s.Height(s.Fill))
		}
		if secondMin > 0 && !percent && splitter.Changed() {
			*value = capFirst(controlled)
		}

		shown := capFirst(*value)
		if percent && total > 1 {
			shown = min(max(*value, 0), 100) * (total - 1) / 100
		}
		if total > 0 {
			minPane := theme.Space(10)
			shown = min(max(shown, minPane), max(total-1-minPane, minPane))
		}
		// MyGo's splitter reaches the host's full cross-axis, past the rounded
		// card borders. Mask only that overshoot, one DIP thick: a horizontal
		// divider starts after the corner radius at each side, just as a vertical
		// one starts below it. Repainting the whole seam with the opaque backdrop
		// also covered the cards' shadows and made a conspicuous dark stripe in
		// dark themes. The native divider stays visible between these masks,
		// including its accent hover feedback.
		if vertical {
			// TODO(mygo 1.0): .Top(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Top(shown), s.Left(0), s.Width(paneResizeLineInset), s.Height(1), s.Background(mask)).PassThrough(true)
			// TODO(mygo 1.0): .Top(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Top(shown), s.Right(0), s.Width(paneResizeLineInset), s.Height(1), s.Background(mask)).PassThrough(true)
		} else {
			// TODO(mygo 1.0): .Left(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(shown), s.Top(0), s.Height(paneResizeLineInset), s.Width(1), s.Background(mask)).PassThrough(true)
			// TODO(mygo 1.0): .Left(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(shown), s.Bottom(0), s.Height(paneResizeLineInset), s.Width(1), s.Background(mask)).PassThrough(true)
		}

		grip := ui.Box().Style(s.Position(s.Absolute), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.Radius)).
			Label(tr("Drag to resize")).Tooltip(tr("Drag to resize"))
		if vertical {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .LeftPercent is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			grip.LeftPercent(50).Top(shown-paneResizeGripWidth/2).
				Size(paneResizeGripLength, paneResizeGripWidth).
				Translate(-paneResizeGripLength/2, 0).Cursor(s.CursorResizeNS)
		} else {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .TopPercent is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			grip.Left(shown-paneResizeGripWidth/2).TopPercent(50).
				Size(paneResizeGripWidth, paneResizeGripLength).
				Translate(0, -paneResizeGripLength/2).Cursor(s.CursorResizeEW)
		}
		// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
		dx, dy, held := grip.Dragged()
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if grip.Hovered() || held {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			grip.Background(s.Palette.SurfaceHover)
		}
		grip.Children(func() {
			// A glyph's line box is taller than this grip and its baseline can
			// push the visual center down. The native icon has the same fixed
			// bounds as the grip and remains centered in either orientation.
			icon := ui.Icon(moreIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Align(s.Center), s.Justify(s.Center))
			if !vertical {
				icon.Rotate(90)
			}
		})

		delta := dx
		if vertical {
			delta = dy
		}
		if held && delta != 0 {
			next := shown + delta
			if total > 0 {
				minPane := theme.Space(10)
				next = min(max(next, minPane), max(total-1-minPane, minPane))
			}
			if percent {
				if total > 1 {
					*value = next * 100 / (total - 1)
				}
			} else {
				*value = capFirst(next)
			}
		}
	})
	return host
}

func collapsiblePaneSplitWith(collapsed *bool,
	expandLabel string, first, second func(), split paneSplitter) {
	collapsiblePaneSplitWithInset(collapsed, expandLabel, 0, first, second, split)
}

// collapsiblePaneSplitWithInset leaves inset of room above and below the
// collapsed rail: a workspace page's cards carry that margin, so their rail
// matches them, while the panes nested inside a card are plain content that
// the rail should span fully.
func collapsiblePaneSplitWithInset(collapsed *bool,
	expandLabel string, inset float32, first, second func(), split paneSplitter) {
	collapsiblePaneSplitWithAxis(collapsed, expandLabel, false,
		railInset{side: inset, top: inset, bottom: inset}, first, second, split)
}

// railInset places a collapsed pane's rail against its host: side is the room
// at the rail's outer edge, top and bottom the room above and below. A negative
// top lets the rail climb into the gap above the host.
type railInset struct{ side, top, bottom float32 }

const (
	// cardRailGap is the room a rail inside a card keeps from the card's border
	// and from the divider above it, enough for its rounded corners to show.
	cardRailGap float32 = 6
	// cardPanePadding is the card's own padding, which such a pane now carries
	// itself so that its rail can run out to the card's edge.
	cardPanePadding float32 = 16
)

// collapsiblePaneSplitInCard is collapsiblePaneSplit for panes that fill the
// bottom of an island card whose padding stops at its bottom edge. The panes
// carry that padding themselves, so the rail beside them runs the card's whole
// remaining height, leaving cardRailGap above and below, instead of stopping at
// the padding.
func collapsiblePaneSplitInCard(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	padded := func(content func()) func() {
		return func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 0, cardPanePadding, 0)).Children(content)
		}
	}
	first, second = padded(first), padded(second)
	// The rail climbs 4 DIPs into the 10 DIP gap over the split, which leaves
	// cardRailGap clear of the divider above it.
	collapsiblePaneSplitWithAxis(collapsed, expandLabel, false,
		railInset{top: -(10 - cardRailGap), bottom: cardRailGap}, first, second,
		pixelSplitter(size, func(size *float32) {
			paneSplitInCard(size, first, second).Style(s.Width(s.Fill), s.Height(s.Fill))
		}))
}

func collapsiblePaneSplitVertical(size *float32, collapsed *bool,
	expandLabel string, first, second func()) {
	collapsiblePaneSplitWithAxis(collapsed, expandLabel, true, railInset{}, first, second,
		pixelSplitter(size, func(size *float32) {
			paneSplitVerticalInCard(size, first, second).Style(s.Width(s.Fill), s.Height(s.Fill))
		}))
}

func collapsiblePaneSplitWithAxis(collapsed *bool,
	expandLabel string, vertical bool, inset railInset, first, second func(), split paneSplitter) {
	c := ui.Current()
	theme := c.Theme()
	host := ui.Box().Style(s.Grow(1))
	// open eases between 0 (collapsed) and 1 (expanded) when a side-by-side pane
	// is toggled. It starts at its target, so a pane that is built collapsed or
	// open does not animate, and it moves at once where the desktop asks for less
	// motion. Stacked panes switch without it.
	open := b2f(!*collapsed)
	if paneCollapseDuration > 0 && !vertical {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		open = host.Animate("pane-open", open, paneCollapseDuration)
	}
	if vertical {
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.Width(s.Fill) in the element's Style, given a signal or a function of the state
		host.FillWidth()
	} else {
		// TODO(mygo 1.0): .FillHeight is an attribute now: put s.Height(s.Fill) in the element's Style, given a signal or a function of the state
		host.FillHeight()
	}
	host.Children(func() {
		if vertical {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if *collapsed {
				const restoreHeight = paneToggleHeight + islandGap
				// TODO(mygo 1.0): .Left(inset.side) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Right(inset.side) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Top(inset.top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Height(restoreHeight - inset.top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(collapsedRailBackground(theme)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Position(s.Absolute), s.Left(inset.side), s.Right(inset.side), s.Top(inset.top), s.Height(restoreHeight-inset.top), s.Background(collapsedRailBackground(theme)), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border), s.Radius(theme.Radius+4)).PassThrough(true)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(restoreHeight, 0, 0, 0)).Children(second)
				button := paneToggle(navButtonBase().Style(s.Position(s.Absolute))).
					Style(s.Left(islandGap/2), s.Top(islandGap/2)).
					Label(tr(expandLabel)).Tooltip(tr(expandLabel))
				button.Children(func() {
					ui.Icon(paneCollapsedIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
				})
				// TODO(mygo 1.0): this handler changes *collapsed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				button.OnClick(func() {
					*collapsed = false
				})
				return
			}
			split.draw(-1, 0)
			return
		}

		// drawRail is the slim rail a collapsed pane leaves, width DIPs wide, with
		// the second pane beside it. Each host already begins after its parent's
		// restore rail, so every collapsed pane owns exactly one identical rail of
		// its own. The rail leaves the same room above and below as the cards
		// beside it, or none when the panes beside it are plain content.
		drawRail := func(width float32) {
			// TODO(mygo 1.0): .Left(inset.side) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(inset.top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Bottom(inset.bottom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(width - inset.side) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(collapsedRailBackground(theme)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(inset.side), s.Top(inset.top), s.Bottom(inset.bottom), s.Width(width-inset.side), s.Background(collapsedRailBackground(theme)), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).PassThrough(true)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 0, 0, width)).Children(second)
			// A collapsed pane has no width. Anchor its restore button to this
			// host's zero edge instead of the remembered expanded width.
			button := paneToggle(navButtonBase().Style(s.Position(s.Absolute))).
				Style(s.Left(islandGap/2), s.Top(paneToggleTopInset)).
				Label(tr(expandLabel)).Tooltip(tr(expandLabel))
			button.Children(func() {
				ui.Icon(paneCollapsedIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
			})
			button.OnClick(func() {
				*collapsed = false
			})
		}
		if *collapsed && open <= 0 {
			drawRail(paneRailWidth)
			return
		}
		hostWidth := host.Bounds().W
		if open < 1 && hostWidth > 0 && split.extent != nil {
			// Mid-slide the pane is as wide as its rail plus what is left of it.
			// Once it is narrow the rail is drawn at that width instead, over the
			// pane's squeezed content, so the pane turns into the rail as it
			// shrinks and the rail never pops in at its end.
			width := paneRailWidth + max(split.extent(hostWidth)-paneRailWidth, 0)*open
			if open < paneRailShowsBelow {
				drawRail(width)
				return
			}
			split.draw(width, hostWidth)
			return
		}
		split.draw(-1, hostWidth)
	})
}

// paneCollapseButton is part of the pane's own header action row, not an
// overlay: it cannot cover the filter, create, or overflow actions beside it.
func paneCollapseButton(collapsed *bool, label string) ui.Element {
	button := paneToggle(navButtonBase()).Label(tr(label)).Tooltip(tr(label))
	button.Children(func() {
		ui.Icon(paneExpandedIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
	})
	// TODO(mygo 1.0): this handler changes *collapsed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	button.OnClick(func() {
		*collapsed = true
	})
	return button
}

// paneToggle is a quiet header action that lives inside the island card. Its
// rectangular hit target appears only on hover, like the neighbouring icons.
func paneToggle(button ui.Element) ui.Element {
	c := ui.Current()
	theme := c.Theme()
	barMember(button)
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
	button.Size(paneToggleSize, paneToggleHeight).Center().Radius(min(theme.Radius, 4))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	return button
}

// iconTextButton is a button with an icon and its label, for the picker,
// where the action deserves a word beside its glyph.
func iconTextButton(label, tooltip string, icon *ui.SVG, primary bool, run func()) {
	iconTextButtonState(label, tooltip, icon, primary, false, run)
}

func iconTextButtonState(label, tooltip string, icon *ui.SVG, primary, disabled bool, run func()) {
	var button ui.Element
	if primary {
		button = navPrimaryButton("")
	} else {
		button = navButton("")
	}
	button = compactTextButton(button)
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	clicked := button.Label(tr(label)).Tooltip(tr(tooltip)).Gap(6).Disabled(disabled).Clicked()
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14))
		ui.Text(tr(label))
	})
	if clicked {
		run()
	}
}

// closeAllForms drops every text-entry form the sections open, so leaving a
// repository never leaves one behind for the next.
func (a *app) closeAllForms() {
	a.ssh.reset()
	a.respondSSHHostKey(false)
	a.showCommitForm = false
	a.showCommitPattern = false
	a.showBranchForm = false
	a.showRenameForm = false
	a.showBackupForm = false
	a.backupStashed = backupStashNotice{}
	a.showSafetyJournalWarning = false
	a.showRemoteForm = false
	a.showForkRemote = false
	a.showRemoteWebURLForm = false
	a.showRemoteCheckoutForm = false
	a.showRecoveryModal = false
	a.showStashForm = false
	a.showStashRenameForm = false
	a.showTagForm = false
	a.showTagPushForm = false
	a.showWorktreeForm = false
	a.showWorktreeMoveForm = false
	a.showWorktreeLockForm = false
	a.showWorktreeRepairForm = false
	a.showWorktreePruneForm = false
	a.worktreePruneToken++
	a.agents.formOpen = false
	a.showSubmoduleForm = false
	a.showSubmoduleEdit = false
	a.showCommitTagForm = false
	a.showCommitBranchForm = false
	a.closeCommitRewordForm()
	a.showRenameRecent = false
	a.closeHomeWorktrees()
	a.closeCodeFileForm()
	a.closeCodeWorkspaceFolderForm()
	a.closeTerminalRename()
	a.cancelCloneOperation()
	a.closeCloneForm()
	a.closePatchPreview()
	a.closeCustomPatchBuilder()
	a.resetChangeCourier()
	a.closeCodeBlameDetails()
	a.filterOpen = false
	a.closeHistoryChanges()
	a.closeCompare()
	a.showTagRemoteDeleteForm = false
	a.showMoveCommitsForm = false
	a.showBisectForm = false
	a.bisectFormError = ""
	a.showExportPatchForm = false
	a.exportPatchCommits = nil
	a.commandPromptOpen = false
	a.settingsUI.closeCustomCommandForm()
}

// anyFormOpen reports whether a text-entry form is showing. Plain-letter
// shortcuts are registered only while it returns false, so they can never
// swallow keystrokes meant for a text input.
func (a *app) anyFormOpen() bool { return a.formOpen(false) }

// formOpen is anyFormOpen; with inline true it leaves out the surfaces that sit
// in a page rather than over it: the commit message box and the list filter.
func (a *app) formOpen(inline bool) bool { return a.openFormName(inline) != "" }

// openFormName names the form that is open, "" when none is: the field it is
// kept in, so a form that stays open by mistake can be found.
func (a *app) openFormName(inline bool) string {
	for _, form := range []struct {
		on   bool
		name string
	}{
		{!inline && a.filterOpen, "filterOpen"},
		{a.historyChanges.open, "historyChanges"},
		{!inline && a.showCommitForm, "showCommitForm"},
		{a.showCommitPattern, "showCommitPattern"},
		{a.showBranchForm, "showBranchForm"},
		{a.showRenameForm, "showRenameForm"},
		{a.showBackupForm, "showBackupForm"},
		{a.backupStashed.open, "backupStashed"},
		{a.showSafetyJournalWarning, "safetyJournalWarning"},
		{a.showRemoteForm, "showRemoteForm"},
		{a.showForkRemote, "showForkRemote"},
		{a.showRemoteWebURLForm, "showRemoteWebURLForm"},
		{a.showRemoteCheckoutForm, "showRemoteCheckoutForm"},
		{a.showRecoveryModal, "showRecoveryModal"},
		{a.showStashForm, "showStashForm"},
		{a.reflogFilterOpen, "reflogFilterOpen"},
		{a.listFilterOpen(), "listFilterOpen"},
		{a.showStashRenameForm, "showStashRenameForm"},
		{a.showTagForm, "showTagForm"},
		{a.showTagPushForm, "showTagPushForm"},
		{a.showTagRemoteDeleteForm, "showTagRemoteDeleteForm"},
		{a.showWorktreeForm, "showWorktreeForm"},
		{a.showWorktreeMoveForm, "showWorktreeMoveForm"},
		{a.showWorktreeLockForm, "showWorktreeLockForm"},
		{a.showWorktreeRepairForm, "showWorktreeRepairForm"},
		{a.showWorktreePruneForm, "showWorktreePruneForm"},
		{a.agents.formOpen, "agent task form"},
		{a.showSubmoduleForm, "showSubmoduleForm"},
		{a.showSubmoduleEdit, "showSubmoduleEdit"},
		{a.showCommitTagForm, "showCommitTagForm"},
		{a.showCommitBranchForm, "showCommitBranchForm"},
		{a.showCommitRewordForm, "showCommitRewordForm"},
		{a.commitAttribute.open, "commitAttribute"},
		{a.rebasePlanEditorOpen || a.rebaseModalOpen, "rebase modal"},
		{a.showRenameRecent, "showRenameRecent"},
		{a.homeWorktrees.open && !a.homeWorktrees.dropdown, "homeWorktrees"},
		{a.ssh.profileFormOpen, "ssh profile form"},
		{a.cloneOpen, "cloneOpen"},
		{a.code.fileForm != codeFileFormNone, "code file form"},
		{a.code.workspaceFormOpen, "code workspace form"},
		{a.code.languageDialog != codeLanguageDialogNone, "language dialog"},
		{a.term.renameID != 0 || a.term.renameGroup != 0, "terminal rename"},
		{a.settingsUI.open && a.settingsUI.customCommandFormOpen, "custom command form"},
		{a.commandPromptOpen, "commandPromptOpen"},
		{a.showBisectForm, "showBisectForm"},
		{a.showExportPatchForm, "showExportPatchForm"},
	} {
		if form.on {
			return form.name
		}
	}
	return ""
}

// modalOpen reports whether a dialog or a full-window view owns the keyboard,
// so the window's tab shortcuts stand aside while it does.
func (a *app) modalOpen() bool {
	return a.modalOpenIncludingDiffFullscreen(true)
}

// modalOpenExceptDiffFullscreen lets a read-only maximized diff follow new
// commits while preserving the refresh protection every actual dialog has.
func (a *app) modalOpenExceptDiffFullscreen() bool {
	return a.modalOpenIncludingDiffFullscreen(false)
}

func (a *app) modalOpenIncludingDiffFullscreen(includeDiffFullscreen bool) bool {
	return a.dialogOpen(includeDiffFullscreen, false)
}

// paletteBlocked reports whether something that owns the whole window is open,
// so the Command Palette must not open over it. The commit message box, the
// list filter, a line selection and a maximized diff or branch view are part of
// a page, and the palette opens over them.
func (a *app) paletteBlocked() bool { return a.dialogOpen(false, true) }

// paletteBlockReason names what stops the Command Palette opening, for the
// message that says so.
func (a *app) paletteBlockReason() string {
	for _, item := range []struct {
		on   bool
		name string
	}{
		{a.confirm != nil, tr("a confirmation")},
		{a.settingsUI.open, tr("Settings")},
		{a.keybindingsOpen, tr("the keyboard shortcuts")},
		{a.commandLogOpen, tr("the command log")},
		{a.commandPromptOpen, tr("the command line")},
		{a.patchPreviewOpen, tr("the patch preview")},
		{a.stackSync.open, tr("the stack sync")},
		{a.performance.open, tr("Repository performance")},
		{a.customPatch.open, tr("the custom patch")},
		{a.courier.open, tr("the change courier")},
		{a.ssh.workspaceOpen || a.ssh.hostKeyPrompt != nil, tr("the SSH dialog")},
		{a.state == stateCloning, tr("the clone in progress")},
		{a.crash != "", tr("an error report")},
		{a.formOpen(true), tr("a form") + " (" + a.openFormName(true) + ")"},
	} {
		if item.on {
			return item.name
		}
	}
	return ""
}

func (a *app) dialogOpen(includeDiffFullscreen, inline bool) bool {
	return a.confirm != nil ||
		a.settingsUI.open ||
		a.keybindingsOpen ||
		a.commandLogOpen ||
		a.commandPromptOpen ||
		a.patchPreviewOpen ||
		a.stackSync.open ||
		a.performance.open ||
		a.customPatch.open ||
		a.courier.open ||
		a.ssh.workspaceOpen ||
		a.ssh.hostKeyPrompt != nil ||
		a.state == stateCloning ||
		(includeDiffFullscreen && a.diffFullscreen) ||
		(!inline && a.branchFullscreen) ||
		a.formOpen(inline) ||
		(!inline && a.lineSelectMode) ||
		a.crash != ""
}

// commitHeaderButton is a compact icon-only button in a commit list header.
// Its small padding and glyph keep it within the title's line, and only the
// icon shows, so the label and tooltip carry its meaning.
func commitHeaderButton(label, tooltip string, icon *ui.SVG, run func()) {
	button := navButton("").Style(s.Padding(2, 3))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr(label)).Tooltip(tr(tooltip)).Clicked()
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(13))
	})
	if clicked {
		run()
	}
}

// commitHeaderRoomyWidth is the width a commit list's title row needs to carry
// every button; narrower, the buttons that only tune the view are left out and
// the refresh, filter and collapse buttons stay.
const commitHeaderRoomyWidth = float32(330)

// headerHasRoom reports whether row, once laid out, is at least need wide. Until
// it has been measured it says yes, and the next frame corrects it.
func (a *app) headerHasRoom(row ui.Element, need float32) bool {
	width := a.measuredPaneWidth(row)
	return width <= 0 || width >= need
}

// commitFilterButton opens a commit list's filter. While a filter narrows the
// list it is filled with the accent, so a short list says why it is short at a
// glance, without the filter having to be opened first.
func commitFilterButton(tooltip string, active bool, run func()) {
	button := navButton("").Style(s.Padding(3, 5))
	// The applied state is exposed as a pressed toggle, so assistive
	// technology reports it too, while the name stays "Filter commits".
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := button.Label(tr("Filter commits")).Tooltip(tr(tooltip)).Checked(active).Clicked()
	button.Children(func() {
		if active {
			ui.Icon(filterIcon).Style(s.FontSize(14), s.TextColor(s.Palette.AccentText))
		} else {
			ui.Icon(filterIcon).Style(s.FontSize(13))
		}
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if active {
		fill := s.Palette.Accent
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if button.Hovered() {
			fill = s.Palette.AccentHover
		}
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(fill).Border(1, s.Palette.Accent)
	} else if button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(s.Palette.SurfaceHover)
	}
	if clicked {
		run()
	}
}

// commitCountBadge shows how many commits a list holds. When another page is
// waiting below, its tooltip says so, since the number is how far the list has
// loaded, not how many commits there are.
func commitCountBadge(count int, more bool) {
	tooltip := trf("%d commits shown.", count)
	if more {
		tooltip = trf("%d commits loaded so far. Scroll down to load more, or use the filter to search the commit history.", count)
	}
	ui.Badge(fmt.Sprintf("%d", count)).Tooltip(tooltip)
}

// clearFilterButton clears every field of a commit list's filter. A list shows
// it beside the filter button only while a filter narrows it.
func clearFilterButton(tooltip string, run func()) {
	commitHeaderButton("Clear all filters", tooltip, closeIcon, run)
}

// listRefresh describes the refresh button of a list header. The zero value
// draws none.
type listRefresh struct {
	label   string
	tooltip string
	busy    bool
	run     func()
}

// listRefreshButton is the one refresh control every list page carries. It is an
// icon only, the same size everywhere, and the first button of the header's
// action cluster, so it is where the eye expects it on every page.
func listRefreshButton(r listRefresh) {
	if r.run == nil {
		return
	}
	flatIconButton(r.label, r.tooltip, refreshIcon, 14, 4, r.busy, r.run)
}

// repositoryRefresh is the refresh of a list read from the repository
// snapshot: it re-reads the repository and rests while that read runs.
func (a *app) repositoryRefresh(label, tooltip string) listRefresh {
	return listRefresh{label: label, tooltip: tooltip, busy: a.actionBusy, run: a.beginRefresh}
}

// commitRefreshButton puts the repository refresh the header offers where the
// commits are, so a list that looks stale can be re-read in place. It rests
// while that refresh runs, like the header button.
func (a *app) commitRefreshButton() {
	listRefreshButton(a.repositoryRefresh("Refresh commits", "Reload the commit list"))
}

// loadingPane centers one spinner and its message in the pane's remaining
// space. Inline progress in toolbars, forms, and footers deliberately stays
// compact instead of using this full-pane placeholder.
func loadingPane(label, message string) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
		ui.Spinner().Label(tr(label))
		ui.Text(tr(message)).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.AlignSelf(s.Center))
	})
}

// paneTitle is a section column's heading: its icon and its name.
func paneTitle(icon *ui.SVG, title string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
	})
}

// paneTitleAction adds a compact create action to a list pane's own heading.
// Its wordy label stays in accessibility and the tooltip; the pane only shows
// the plus glyph so the action does not consume a separate toolbar row. Extra
// actions, such as the pane's collapse control, follow it in the same row.
func paneTitleAction(icon *ui.SVG, title string, refresh listRefresh, actionLabel, tooltip string,
	disabled bool, run func(), extra ...func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.Grow(1))
		listRefreshButton(refresh)
		flatIconButton(actionLabel, tooltip, plusIcon, 14, 3, disabled, run)
		for _, action := range extra {
			action()
		}
	})
}

// dialogSecondaryButton keeps dismissal and alternative actions quiet while
// keeping their button border, hit target, and keyboard focus ring.
func dialogSecondaryButton(label string) ui.Element {
	button := navButton(label)

	background := s.Transparent
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case button.Pressed():
		background = s.Palette.SurfacePressed
	case button.Hovered():
		background = s.Palette.SurfaceHover
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return button.Background(background)
}

// repositoryFormModal gives repository-creation forms one shared dialog
// frame: a recognizable action header, background input blocking, and
// Escape/outside-click dismissal. The caller builds only its specific body.
func (a *app) repositoryFormModal(open *bool, width float32, title, subtitle string,
	icon *ui.SVG, body func()) {
	a.repositoryFormModalWith(open, width, title, subtitle, icon, body, nil)
}

// repositoryFormModalWith is repositoryFormModal with a hook that sees the
// modal's backdrop, for a shortcut the form needs while it is open.
func (a *app) repositoryFormModalWith(open *bool, width float32, title, subtitle string,
	icon *ui.SVG, body func(), onBackdrop func(back ui.Element)) {
	c := ui.Current()
	if !*open {
		return
	}
	theme := c.Theme()
	ui.Overlay(func() {
		back := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35))).Modal()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		if onBackdrop != nil {
			onBackdrop(back)
		}
		back.Children(func() {
			panel := ui.Column().Style(s.Width(width), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.Radius(theme.Radius+4)).
				Role(ui.RoleDialog).Label(tr(title)).
				Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
							Accent.Alpha(0.14))).Children(func() {
							ui.Icon(icon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold))
							if subtitle != "" {
								ui.Text(tr(subtitle)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(theme.FontSize-1))
							}
						})
						iconButton("Close "+title, "Escape", closeIcon, false,
							func() { *open = false })
					})
					body()
				})
			// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
			if panel.PressedOutside() || back.OverlayShortcut(0, ui.KeyEscape) {
				*open = false
			}
		})
	})
}

// repoName is the last element of a repository path, which the picker's cards
// show as their title.
func repoName(path string) string {
	if location, err := workspace.Parse(path); err == nil && location.IsRemote() {
		return location.Base()
	}
	clean := strings.TrimRight(path, string(filepath.Separator))
	name := filepath.Base(clean)
	if name == "." || name == string(filepath.Separator) || name == "" {
		return clean
	}
	return name
}

// relTime renders a Unix timestamp as a compact age like "3h ago".
func relTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	age := int64(0)
	if now := timeNow(); now > unix {
		age = now - unix
	}
	switch {
	case age < 60:
		return tr("just now")
	case age < 3600:
		return humanizeCount(age/60, "min")
	case age < 86400:
		return humanizeCount(age/3600, "h")
	case age < 7*86400:
		return humanizeCount(age/86400, "d")
	case age < 30*86400:
		return humanizeCount(age/(7*86400), "w")
	case age < 365*86400:
		return humanizeCount(age/(30*86400), "mo")
	default:
		return humanizeCount(age/(365*86400), "y")
	}
}

func humanizeCount(value int64, unit string) string {
	// Keep the compact English abbreviations used in dense repository lists.
	// Other languages need complete units and, for Spanish and French, real
	// singular/plural agreement instead of an English-style suffix.
	if currentLanguage == defaultLanguage {
		return trf("%d%s ago", value, tr(unit))
	}
	singular := value == 1
	switch unit {
	case "min":
		if singular {
			return trf("%d minute ago", value)
		}
		return trf("%d minutes ago", value)
	case "h":
		if singular {
			return trf("%d hour ago", value)
		}
		return trf("%d hours ago", value)
	case "d":
		if singular {
			return trf("%d day ago", value)
		}
		return trf("%d days ago", value)
	case "w":
		if singular {
			return trf("%d week ago", value)
		}
		return trf("%d weeks ago", value)
	case "mo":
		if singular {
			return trf("%d month ago", value)
		}
		return trf("%d months ago", value)
	case "y":
		if singular {
			return trf("%d year ago", value)
		}
		return trf("%d years ago", value)
	default:
		return trf("%d%s ago", value, tr(unit))
	}
}

// secondaryRowColor picks the secondary-text color for a list row: dimmed
// normally, and opaque against the accent fill when the row is selected.
func secondaryRowColor(theme *ui.Theme, row ui.ListRow) s.Color {
	if row.Selected() {
		return theme.AccentText
	}
	return theme.TextMuted
}

// rowActionIconSize sizes a row's action glyphs to fit within a line of text.
// The glyphs appear on hover, so one taller than the line would grow the row
// the moment the pointer landed on it, and shrink it again on the way out.
// Scaling with the font keeps every row the same height at any font size the
// settings offer.
func rowActionIconSize(theme *ui.Theme) float32 {
	return min(max(theme.FontSize-1, 8), 13)
}

// rowActionIconSizeCompact is rowActionIconSize for the commit rows, whose
// action bar is denser and sits on the subject's line.
func rowActionIconSizeCompact(theme *ui.Theme) float32 {
	return min(max(theme.FontSize-2, 7), 12)
}

// collapsedRailBackground is the face of the slim rail a collapsed pane leaves
// behind. In a dark theme the islands' backdrop is half black, which made the
// rail read as a hole in the window; here it stays nearer the theme's own color.
func collapsedRailBackground(theme *ui.Theme) s.Color {
	if theme.Dark {
		return theme.Background.Mix(black, 0.15)
	}
	return islandBackdrop(theme)
}

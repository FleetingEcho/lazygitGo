package app

import (
	"math"
	"path/filepath"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type openingWorkspace struct {
	root, restore string
	choice        int
}

// Follow the same precedence as installOpenedRepository. A click during
// loading takes priority over both the saved position and the default.
func (a *app) openingSection(p *openingWorkspace) int {
	if p.choice != 0 {
		return p.choice - 1
	}
	if a.overviewCommitTarget.Hash != "" {
		return sectionHistory
	}
	if section := slices.Index(workspaceSectionIDs, p.restore); section >= 0 && a.sectionVisible(section) {
		return section
	}
	return a.repositoryStartSection()
}

func (a *app) openingHeader(preview *openingWorkspace) {
	islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(6, 14))).Children(func() {
		ui.Text(filepath.Base(preview.root)).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
		ui.Box().Style(s.Grow(1), s.Height(16), s.MinWidth(0)).Draw(func(p *ui.Painter, r ui.Rect) {
			c := p.Theme().TextMuted.Alpha(.16)
			p.Fill(ui.Rect{X: r.X, Y: r.Y + 2, W: min(96, r.W/3), H: 12}, c, 6)
			for i := float32(1); i <= 5 && r.W > 150+i*30; i++ {
				p.Fill(ui.Rect{X: r.X + r.W - i*30, Y: r.Y, W: 16, H: 16}, c, 4)
			}
		})
		iconButton("Cancel", "Cancel (Escape) — stop opening and go back to the picker", closeIcon, nil, a.cancelLoading)
	})
}

func (a *app) openingWorkspaceView(preview *openingWorkspace) {
	ui.DynamicOn(func() int { trackUI(); return a.openingSection(preview) }, func(section int) {
		if section == sectionOverview {
			a.openingOverview()
			return
		}
		islandCard(ui.Box().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0))).Label(tr("Opening repository")).Draw(func(p *ui.Painter, r ui.Rect) {
			drawOpeningSkeleton(p, r, section)
		})
	})
}

func (a *app) openingOverview() {
	scroll := ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Label(tr("Opening repository"))
	size := scroll.Size()
	scroll.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Padding(0, 2)).Children(func() {
			ui.DynamicOn(func() cockpitPageKey { return a.cockpitPageKey(size.Get().Width) }, func(key cockpitPageKey) {
				card := func(kind overviewSkeleton, height, grow float32) {
					box := ui.Box().Style(s.MinWidth(0), s.NoShrink(true))
					if grow > 0 {
						box.Style(s.Width(0), s.Grow(grow))
					} else {
						box.Style(s.Width(s.Fill), s.Height(height))
					}
					islandCard(box).Draw(func(p *ui.Painter, r ui.Rect) { drawOverviewSkeleton(p, r, kind) })
				}
				pair := func(sideBySide bool, height, ratio float32, left, right overviewSkeleton) {
					if !sideBySide {
						card(left, height, 0)
						card(right, height, 0)
						return
					}
					ui.Row().Style(s.Width(s.Fill), s.Height(height), s.NoShrink(true), s.Align(s.Stretch)).Children(func() {
						card(left, 0, ratio)
						card(right, 0, 1)
					})
				}
				card(skelContributors, cockpitContributorsMinHeight, 0)
				pair(key.wider, cockpitActivityRowMinHeight, 2, skelHeatmap, skelLanguages)
				pair(key.wide, 148, 1, skelWorkingTree, skelCommits)
				pair(key.wide, 148, 1, skelBranches, skelCollaboration)
				card(skelRecent, 160, 0)
			})
		})
	})
}

type overviewSkeleton int

// One per Overview card, in the order the real page shows them.
const (
	skelContributors overviewSkeleton = iota
	skelHeatmap
	skelLanguages
	skelWorkingTree
	skelCommits
	skelBranches
	skelCollaboration
	skelRecent
)

// drawOverviewSkeleton paints the shape of one Overview card's real content:
// the icon and title row, then bars, a heatmap grid or list rows to match.
func drawOverviewSkeleton(p *ui.Painter, r ui.Rect, kind overviewSkeleton) {
	w, h := r.W-24, r.H-20
	if w < 60 || h < 24 {
		return
	}
	motion := !p.Preferences().ReduceMotion
	phase := float64(p.Now().UnixMilli()%1800) * 2 * math.Pi / 1800
	if motion {
		p.AnimationFrameRate(24)
	}
	muted := p.Theme().TextMuted
	fill := func(x, y, width, height, radius float32, c s.Color) {
		width = min(width, w-x)
		if width <= 0 || y+height > h {
			return
		}
		p.Fill(ui.Rect{X: r.X + 12 + x, Y: r.Y + 10 + y, W: width, H: height}, c, radius)
	}
	block := func(x, y, width, height float32) {
		alpha := float32(.16)
		if motion {
			alpha += .045 * float32(math.Sin(phase-float64(x+y)*.006))
		}
		fill(x, y, width, height, min(4, height/2), muted.Alpha(alpha))
	}
	fill(0, 0, 20, 20, 6, p.Theme().Accent.Alpha(.14))
	block(28, 4, min(110, w*.3), 12)

	fractions := [...]float32{.82, .64, .5, .38, .3, .22}
	// A list row: a leading dot or avatar, a name, then a bar sized to a value.
	row := func(y, avatar float32, name, bar float32) {
		x := float32(0)
		if avatar > 0 {
			fill(0, y, avatar, avatar, avatar/2, muted.Alpha(.16))
			x = avatar + 10
		}
		block(x, y+(max(avatar, 10)-10)/2, min(name, w*.25), 10)
		if bar > 0 {
			bx := x + min(name, w*.25) + 14
			block(bx, y+(max(avatar, 10)-10)/2, (w-bx)*bar, 10)
		}
	}
	switch kind {
	case skelContributors:
		for i, f := range fractions {
			if y := 40 + float32(i)*34; y+24 <= h {
				row(y, 24, 110, f)
			}
		}
	case skelHeatmap:
		// Weeks as columns, seven days each, like the real grid.
		const cell, gap = 11, 3
		for col := float32(0); col*(cell+gap)+cell <= w; col++ {
			for day := float32(0); day < 7; day++ {
				a := float32(.07) + .1*float32((int(col)*7+int(day)*3)%5)/4
				fill(col*(cell+gap), 40+day*(cell+gap), cell, cell, 2, muted.Alpha(a))
			}
		}
	case skelLanguages:
		fill(0, 40, w, 10, 5, muted.Alpha(.12))
		x := float32(0)
		for _, f := range [...]float32{.4, .25, .15, .1} {
			block(x, 40, w*f-2, 10)
			x += w * f
		}
		for i := range 5 {
			y := 66 + float32(i)*24
			fill(0, y, 10, 10, 5, muted.Alpha(.2))
			block(20, y, min(90, w*.4), 10)
			block(w-34, y, 34, 10)
		}
	case skelWorkingTree:
		// Counts of staged, unstaged and untracked files.
		for i := range 3 {
			row(38+float32(i)*26, 0, 80, 0)
			block(w-30, 38+float32(i)*26, 30, 10)
		}
	case skelCommits:
		for i, f := range [...]float32{.8, .6, .7} {
			y := 38 + float32(i)*26
			fill(0, y, 10, 10, 5, muted.Alpha(.2))
			block(20, y, (w-20)*f*.8, 10)
		}
	case skelBranches:
		for i, f := range [...]float32{.7, .45, .3} {
			row(38+float32(i)*26, 0, 120, f)
		}
	case skelCollaboration:
		for i := range 4 {
			fill(float32(i)*18, 38, 24, 24, 12, muted.Alpha(.2))
		}
		block(0, 76, w*.6, 10)
		block(0, 98, w*.4, 10)
	case skelRecent:
		for i := range 3 {
			y := 38 + float32(i)*34
			fill(0, y, 22, 22, 6, muted.Alpha(.16))
			block(34, y+1, min(200, w*.3), 10)
			block(34, y+15, min(320, w*.5), 8)
		}
	}
}

// Paint the placeholders in one pass, without building a list of fake rows.
func drawOpeningSkeleton(p *ui.Painter, r ui.Rect, section int) {
	w, h := r.W-36, r.H-36
	if w < 60 || h < 24 {
		return
	}
	motion := !p.Preferences().ReduceMotion
	phase := float64(p.Now().UnixMilli()%1800) * 2 * math.Pi / 1800
	if motion {
		p.AnimationFrameRate(24)
	}
	block := func(x, y, width, height float32) {
		width = min(width, w-x)
		if width <= 0 || y+height > h {
			return
		}
		alpha := float32(.16)
		if motion {
			alpha += .045 * float32(math.Sin(phase-float64(x+y)*.006))
		}
		p.Fill(ui.Rect{X: r.X + 18 + x, Y: r.Y + 18 + y, W: width, H: height}, p.Theme().TextMuted.Alpha(alpha), min(4, height/2))
	}
	rows := func(x, width, step float32, tree bool) {
		for i, fraction := range [...]float32{.56, .38, .62, .45} {
			y := 42 + float32(i)*step
			indent := float32(0)
			if tree {
				indent = float32((i+1)/2) * 12
				block(x+indent, y, 12, 12)
				indent += 21
			}
			block(x+indent, y+1, (width-indent)*fraction, 10)
		}
	}
	block(0, 0, min(120, w*.34), 14)
	switch section {
	case sectionOverview:
		block(0, 42, min(225, w*.55), 10)
		block(0, 66, min(145, w*.38), 10)
	case sectionTerminal:
		block(0, 40, w*.33, 12)
		block(0, 66, 9, 16)
	case sectionGraph, sectionHistory, sectionReflog:
		rows(0, min(w, 820), 32, false)
	default:
		left := min(265, w*.32)
		rows(0, left, 29, true)
		if w > 260 {
			block(left+12, 0, 1, h)
			switch section {
			case sectionCode, sectionChanges, sectionStash, sectionCompare, sectionPullRequests:
				// These panes show code or a diff: a gutter with line numbers
				// and, for a diff, rows tinted as added or removed.
				diff := section != sectionCode
				x, width := left+24, w-left-24
				tint := func(y float32, c s.Color) {
					p.Fill(ui.Rect{X: r.X + 18 + x, Y: r.Y + 18 + y - 4, W: width, H: 18}, c, 0)
				}
				fractions := [...]float32{.46, .72, .33, .58, .64, .27, .5, .78, .4, .61, .35, .55, .69, .3}
				kinds := [...]int{0, 0, 1, 1, 0, 2, 2, 2, 0, 0, 1, 0, 2, 0}
				th := p.Theme()
				if diff {
					block(x, 0, min(width*.4, 260), 12)
				}
				for i := 0; ; i++ {
					y := float32(40+i*22) + 6
					if y+12 > h {
						break
					}
					if diff {
						switch kinds[i%len(kinds)] {
						case 1:
							tint(y, th.Success.Alpha(.16))
						case 2:
							tint(y, th.Danger.Alpha(.16))
						}
					}
					block(x+8, y, 18, 10)
					if diff && kinds[i%len(kinds)] != 0 {
						block(x+34, y, 8, 10)
					}
					indent := float32(i%4) * 14
					block(x+54+indent, y, max(24, (width-54-indent)*fractions[i%len(fractions)]*.8), 10)
				}
			default:
				rows(left+32, min(w-left-32, 680), 24, false)
			}
		}
	}
}

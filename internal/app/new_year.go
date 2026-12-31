package app

import (
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A wish for the new year: ten seconds of fireworks over the whole window, once,
// the first time the app is open in the first days of it. Four sparklers write the
// year, whose lines rise into the night as dust while the wish appears. It is
// painted over the page and changes no setting, so that quitting in the middle
// of it leaves everything as it was. It can go in the next release.

const (
	newYear = 2027
	// newYearNews is its id in What's new.
	newYearNews = "new-year-2027"

	newYearLength = 10.0
	// newYearBurst is when the greatest shell opens. The sparklers begin to write at
	// newYearWrites and take newYearHand for a figure. The year goes up at
	// newYearRises, and the words appear at newYearWish.
	newYearBurst  = 3.7
	newYearWrites = 4.35
	newYearHand   = 1.35
	newYearRises  = 6.9
	newYearWish   = 7.55
	// newYearStill is how many seconds the wish stands where the system asks for
	// less motion.
	newYearStill = 6
)

// newYearDays reports whether now is a day to wish a happy new year on, where
// the user is.
func newYearDays(now time.Time) bool {
	from := time.Date(newYear-1, time.December, 31, 0, 0, 0, 0, now.Location())
	return !now.Before(from) && now.Before(time.Date(newYear, time.January, 8, 0, 0, 0, 0, now.Location()))
}

// newYearShow is the show while it is open.
type newYearShow struct {
	open bool
	// began is when it was first painted.
	began time.Time
	// left is the seconds until it closes, and turn tells its clock from that of
	// one that was closed before.
	left, turn int
	sparks     []fireworkSpark
}

// greetNewYear opens the show once the user looks at a window whose page is
// there, unless they have seen it.
func (s *shell) greetNewYear(now time.Time) {
	if newYearDays(now) && s.settings.NewYearSeen < newYear {
		s.awaitNewYear(200)
	}
}

// awaitNewYear looks a few times a second whether it can begin. The app may have
// been started hidden, and then it waits for the next start.
func (s *shell) awaitNewYear(tries int) {
	if tries == 0 {
		return
	}
	safeAfterFunc(300*time.Millisecond, func() {
		s.postMain(func() {
			a := s.activeApp()
			if s.windowActivity != windowForeground || a == nil || a.state == stateLoading || !a.settingsLoaded {
				s.awaitNewYear(tries - 1)
				return
			}
			s.openNewYear(a)
		})
	})
}

func (s *shell) openNewYear(a *app) {
	if a.settings.NewYearSeen >= newYear || s.newYear.open {
		return
	}
	// It counts as seen from its beginning, also when the user quits in it.
	a.settings.NewYearSeen = newYear
	a.saveSettings()
	s.playNewYear()
}

// tryNewYear plays the show again, from What's new.
func (a *app) tryNewYear() {
	a.closeWhatsNew()
	a.featureSeen(newYearNews)
	if a.playNewYear != nil {
		a.playNewYear()
	}
}

func (s *shell) playNewYear() {
	s.newYear = newYearShow{open: true, left: newYearLength, turn: s.newYear.turn + 1}
	s.countNewYear(s.newYear.turn)
	redraw()
}

// countNewYear counts the seconds down, and closes the show after the last.
func (s *shell) countNewYear(turn int) {
	safeAfterFunc(time.Second, func() {
		s.postMain(func() {
			if !s.newYear.open || s.newYear.turn != turn {
				return
			}
			if s.newYear.left--; s.newYear.left <= 0 {
				// Who has seen all of it need not be told of it.
				if a := s.activeApp(); a != nil {
					a.featureSeen(newYearNews)
				}
				s.closeNewYear()
				return
			}
			redraw()
			s.countNewYear(turn)
		})
	})
}

func (s *shell) closeNewYear() {
	s.newYear = newYearShow{turn: s.newYear.turn}
	redraw()
}

// keepFireworks makes the fireworks the background effect.
func (s *shell) keepFireworks(dark bool) {
	a := s.activeApp()
	s.closeNewYear()
	if a == nil {
		return
	}
	a.settings.BackdropEffect = "fireworks"
	if !dark {
		// There would be nothing to see of them otherwise.
		a.settings.BackdropInLight = true
	}
	a.settingsChanged()
	a.notifyTranslated("success", "Fireworks are now your background effect", "You can change it in Settings, under Appearance.")
}

func (s *shell) newYearView() {
	ui.Show(live(func() bool { return s.newYear.open }), func() {
		ui.Overlay(func() {
			window := ui.Current()
			if ui.Untrack(func() bool { return window.Preferences().ReduceMotion }) {
				s.newYear.left = newYearStill
			}
			sky := ui.Column().Modal().Role(ui.RoleDialog).Label(tr("Happy New Year!")).
				Style(st.Position(st.Absolute), st.Left(0), st.Top(0), st.Right(0), st.Bottom(0), s.surfaceRadius(), st.Overflow(st.Clip),
					st.Justify(st.End), st.Align(st.End), st.Padding(18)).
				Draw(safeDraw(s.paintNewYear)).
				OnClick(handler(s.closeNewYear))
			sky.OverlayShortcut(0, ui.KeyEscape, handler(s.closeNewYear))
			glass := func(button ui.Element) {
				button.Style(st.Height(30), st.Padding(0, 12), st.Radius(chromeRadius(8)), st.BorderWidth(1), st.BorderColor(st.RGBA(255, 255, 255, 0.22)),
					st.Background(st.RGBA(255, 255, 255, 0.1)), st.TextColor(st.RGBA(255, 255, 255, 0.86)), st.Hover(st.Background(st.RGBA(255, 255, 255, 0.2))))
			}
			sky.Children(func() {
				ui.Row().Style(st.Gap(8)).Children(func() {
					if s.currentSettings().BackdropEffect != "fireworks" {
						glass(ui.Button(tr("Keep the fireworks")).OnClick(handler(func() { s.keepFireworks(window.Theme().Dark) })))
					}
					glass(ui.Button(live(func() string { return trf("Skip (%d)", s.newYear.left) })).OnClick(handler(s.closeNewYear)))
				})
			})
		})
	})
}

func (s *shell) paintNewYear(p *ui.Painter, r ui.Rect) {
	if p.ReduceMotion() {
		paintNewYearNight(p, r, 1)
		paintNewYearWish(p, r, 1)
		return
	}
	if s.newYear.began.IsZero() {
		s.newYear.began = p.Now()
	}
	at := p.Now().Sub(s.newYear.began).Seconds()
	if at < newYearLength {
		p.AnimationFrame()
	}
	s.newYear.sparks = paintNewYearAt(p, r, at, s.newYear.sparks)
}

// paintNewYearAt paints the show at seconds from its beginning. sparks is what it
// may use again.
func paintNewYearAt(p *ui.Painter, r ui.Rect, at float64, sparks []fireworkSpark) []fireworkSpark {
	leaves := 1 - easeIn((at-newYearLength+0.8)/0.7)
	paintNewYearNight(p, r, float32(easeIn(at/0.9)*leaves))
	sparks = newYearSparks(sparks[:0], r, at)
	fast := shadersRun(p)
	if !fast {
		// Without a GPU a wide glow would show as rings.
		sparks = slices.DeleteFunc(sparks, func(m fireworkSpark) bool { return m.glow })
	}
	paintFireworkSparks(p, r, sparks, fast, 1, float32(leaves))
	paintNewYearWish(p, r, float32(easeIn((at-newYearWish)/0.8)*leaves))
	return sparks
}

func paintNewYearNight(p *ui.Painter, r ui.Rect, strength float32) {
	if strength > 0 {
		p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: st.Hex("#04060f").Alpha(strength)}, {Color: st.Hex("#111732").Alpha(strength), At: 1}}}, 0)
	}
}

// newYearWords is the wish. Below it, it stands in English too for those who
// read the app in another language.
const newYearWords = "May creating always be a joy."

func paintNewYearWish(p *ui.Painter, r ui.Rect, strength float32) {
	if strength <= 0 {
		return
	}
	type line struct {
		text   *ui.TextLayout
		color  st.Color
		gap, y float32
	}
	big := min(max(min(r.H*0.075, r.W*0.045), 24), 60)
	small := max(big*0.42, 14)
	words, wish := tr(newYearWords), st.Of(st.FontSize(big), st.FontWeight(600))
	if wide := p.ShapeText(words, wish, 0).Width; wide > r.W*0.88 {
		wish = st.Of(st.FontSize(big*r.W*0.88/wide), st.FontWeight(600))
	}
	quiet := st.Hex("#b4c0d6")
	lines := []line{
		{text: p.ShapeText(fmt.Sprintf("%s · Happy New Year %d", appName, newYear), st.FontSize(small), 0), color: quiet},
		{text: p.ShapeText(words, wish, 0), color: st.Hex("#ffe9c7"), gap: big * 0.42},
	}
	if words != newYearWords {
		lines = append(lines, line{text: p.ShapeText(newYearWords, st.FontSize(small*1.1), 0), color: quiet, gap: big * 0.42})
	}
	tall := float32(0)
	for i := range lines {
		tall += lines[i].gap
		lines[i].y = tall
		tall += lines[i].text.Height
	}
	for _, l := range lines {
		p.Text(l.text, r.X+(r.W-l.text.Width)/2, r.Y+r.H*0.5-tall/2+l.y, l.color.Alpha(strength))
	}
}

// newYearSparks adds the light of the show at a moment to sparks.
func newYearSparks(sparks []fireworkSpark, sheet ui.Rect, at float64) []fireworkSpark {
	now := sceneMoment{sheet: sheet, seconds: at, choice: sceneChoice{speed: 1, amount: 1, seed: 20}}
	for i, cue := range [...]struct {
		opens            float64
		kind             fireworkKind
		across, up, size float64
	}{
		// One shell alone, then others to its left and right, ever closer.
		{1.3, fireworkChrysanthemum, 0.5, 0.36, 0.34},
		{2.1, fireworkPeony, 0.22, 0.3, 0.19},
		{2.5, fireworkRing, 0.79, 0.27, 0.17},
		{2.85, fireworkChrysanthemum, 0.36, 0.22, 0.18},
		{3.1, fireworkPalm, 0.65, 0.36, 0.18},
		{3.3, fireworkPeony, 0.1, 0.42, 0.15},
		{3.45, fireworkThousand, 0.9, 0.4, 0.17},
		{newYearBurst, fireworkGreatShell, 0.5, 0.46, 0.36},
		// Golden willows to either side of the wish.
		{7.3, fireworkWillow, 0.13, 0.21, 0.18},
		{7.55, fireworkWillow, 0.87, 0.19, 0.18},
	} {
		shell, _ := now.fireworkShell(i+1, cue.kind, cue.across, cue.up, cue.size, fireworkNight)
		shell.climbs = 1.25
		since := at - cue.opens + shell.climbs
		if since <= 0 || since >= fireworkLongest {
			continue
		}
		from := len(sparks)
		sparks = shell.light(sparks, since)
		if cue.opens <= newYearBurst {
			// They make way for the year.
			dim := float32(1 - 0.95*easeIn((at-newYearBurst-0.35)/1.1))
			for k := range sparks[from:] {
				sparks[from+k].tail *= dim
				sparks[from+k].head *= dim
			}
		}
	}
	return newYearFigures(sparks, now, at)
}

// newYearFigures adds the year, which four sparklers write into the night once
// the greatest shell has opened. Its lines go up as fine dust.
func newYearFigures(sparks []fireworkSpark, now sceneMoment, at float64) []fireworkSpark {
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	cx, cy := float64(now.sheet.X)+w/2, float64(now.sheet.Y)+h*0.5
	tall := min(0.34*h, 0.8*w/3.1)
	fine := min(max(tall/250, 0.7), 1.7)
	gold, white := [3]float32{1, 0.76, 0.4}, [3]float32{1, 0.95, 0.84}
	for f, figure := range newYearFigureLines() {
		writes := newYearWrites + 0.14*float64(f)
		// The hand is quick in the middle of a figure and slow at its ends.
		written := func(on float64) float64 { return writes + newYearHand*(0.5-math.Asin(1-2*on)/math.Pi) }
		for i := 1; i < len(figure); i++ {
			on := float64(i) / float64(len(figure)-1)
			age := at - written(on)
			if age <= 0 {
				break
			}
			noise := func(k int) float64 { return rainNoise(9100+1000*f+i, 600+k) }
			ax, ay := cx+figure[i-1][0]*tall, cy+figure[i-1][1]*tall
			bx, by := cx+figure[i][0]*tall, cy+figure[i][1]*tall
			// It goes from the top down.
			gone := at - newYearRises - 0.55*(figure[i][1]+0.5) - 0.12*noise(0)
			if lit := 1 - easeIn(gone/0.4); lit > fireworkFaint {
				heat := math.Exp(-3 * age)
				lit *= 0.9 + 0.1*math.Sin(3*at+0.09*float64(i)+float64(f))
				line := fireworkSpark{ax: float32(ax), ay: float32(ay), bx: float32(bx), by: float32(by)}
				if i%3 == 1 {
					// Its light on the air about it.
					sparks = append(sparks, fireworkSpark{bx: float32(bx), by: float32(by), width: float32(tall * (0.085 + 0.04*heat)), head: float32(lit * (0.085 + 0.1*heat)), color: gold, glow: true})
				}
				line.width, line.color, line.hot, line.tail = float32(fine*(1.8+0.7*heat)), mixParts(gold, white, 0.25+0.75*heat), float32(0.6+0.4*heat), float32(lit)
				line.head = line.tail
				sparks = append(sparks, line)
				if i == 1 || i == len(figure)-1 || newYearTurns(figure, i) {
					// Its ends and corners are round.
					if i == 1 {
						line.bx, line.by = line.ax, line.ay
					}
					line.ax, line.ay, line.tip = line.bx, line.by-0.1, true
					sparks = append(sparks, line)
				}
			}
			// What the sparkler threw off here.
			for k := range 3 {
				life := 0.25 + 0.75*noise(30+k)*noise(30+k)
				if age >= life {
					continue
				}
				sin, cos := math.Sincos(2 * math.Pi * noise(40+k))
				speed := tall * (0.25 + 1.1*noise(50+k))
				fly := func(age float64) (x, y float64) {
					age = max(age, 0)
					out := (1 - math.Exp(-5*age)) / 5
					return bx + cos*speed*out, by + sin*speed*out + 0.32*tall*age*age
				}
				x, y := fly(age)
				fx, fy := fly(age - 0.045)
				lit := float32((1 - age/life) * 0.9)
				sparks = append(sparks, fireworkSpark{ax: float32(fx), ay: float32(fy), bx: float32(x), by: float32(y), width: float32(0.8 * fine), tail: 0.1 * lit, head: lit, color: gold, hot: 0.8, tip: true})
			}
			// Its dust hangs a moment, and is off.
			for k := range 2 {
				own := func(n int) float64 { return noise(10 + 10*k + n) }
				up, life := gone-0.12*own(0), 1.1+1.1*own(1)
				if up <= 0 || up >= life {
					continue
				}
				left := 1 - up/life
				lit := min(up/0.15, 1) * math.Sqrt(left) * (0.68 + 0.32*math.Sin(at*(9+8*own(2))+2*math.Pi*own(3)))
				if lit <= fireworkFaint {
					continue
				}
				x := bx + tall*((own(4)-0.5)*(0.03+0.2*up)+0.03*math.Sin(2.6*up+2*math.Pi*own(5))*up)
				y := by - tall*up*(0.1+(0.16+0.3*own(6))*up)
				sparks = append(sparks, fireworkSpark{ax: float32(x), ay: float32(y), bx: float32(x), by: float32(y) + 0.3, width: float32(fine * (0.8 + 0.9*own(7)*own(7))),
					tail: float32(lit), head: float32(lit), color: gold, hot: 0.7, tip: true})
			}
		}
		// The sparkler itself.
		on := (at - writes) / newYearHand
		if on <= 0 || on >= 1.12 {
			continue
		}
		burns := min(on/0.06, 1) * min((1.12-on)/0.12, 1)
		place := figure[int((0.5-0.5*math.Cos(math.Pi*min(on, 1)))*float64(len(figure)-1))]
		x, y := cx+place[0]*tall, cy+place[1]*tall
		sparks = append(sparks,
			fireworkSpark{bx: float32(x), by: float32(y), width: float32(0.34 * tall), head: float32(0.3 * burns), color: gold, glow: true},
			fireworkSpark{bx: float32(x), by: float32(y), width: float32(0.07 * tall), head: float32(burns), color: white, glow: true})
		// Its rays are others thirty times a second.
		beat := int(at * 30)
		for k := range 30 {
			own := func(n int) float64 { return rainNoise(beat*37+k, 700+10*f+n) }
			sin, cos := math.Sincos(2 * math.Pi * (float64(k) + own(0)) / 30)
			from, to := tall*0.015, tall*(0.035+0.12*own(1)*own(1))
			sparks = append(sparks, fireworkSpark{ax: float32(x + cos*from), ay: float32(y + sin*from), bx: float32(x + cos*to), by: float32(y + sin*to), width: float32(0.6 * fine),
				tail: float32(burns), head: float32(0.25 * burns), color: mixParts(gold, white, own(2)), hot: 0.8})
		}
	}
	return sparks
}

// newYearTurns reports whether the line turns a corner at i, more than it does along
// a curve.
func newYearTurns(line [][2]float64, i int) bool {
	ax, ay := line[i][0]-line[i-1][0], line[i][1]-line[i-1][1]
	bx, by := line[i+1][0]-line[i][0], line[i+1][1]-line[i][1]
	return ax*bx+ay*by < 0.9*math.Hypot(ax, ay)*math.Hypot(bx, by)
}

// newYearFigureLines are the ways the sparklers go to write the year, about its
// middle as shares of its height, in steps of one length.
var newYearFigureLines = sync.OnceValue(func() (lines [][][2]float64) {
	arc := func(cx, cy, rx, ry, from, to float64) (points [][2]float64) {
		const steps = 90
		for i := range steps + 1 {
			sin, cos := math.Sincos((from + (to-from)*float64(i)/steps) * math.Pi / 180)
			points = append(points, [2]float64{cx + rx*cos, cy + ry*sin})
		}
		return points
	}
	two := append(arc(0.3, 0.29, 0.28, 0.29, 188, 398), [2]float64{0.03, 1}, [2]float64{0.61, 1})
	zero := arc(0.31, 0.5, 0.29, 0.5, -90, -450)
	seven := [][2]float64{{0.02, 0}, {0.6, 0}, {0.2, 1}}
	const step, spacing = 0.86, 0.0125
	for i, corners := range [][][2]float64{two, zero, two, seven} {
		left, carry := float64(i)*step-(3*step+0.62)/2, 0.0
		var line [][2]float64
		for k := 1; k < len(corners); k++ {
			a, b := corners[k-1], corners[k]
			long := math.Hypot(b[0]-a[0], b[1]-a[1])
			for ; carry < long; carry += spacing {
				on := carry / long
				line = append(line, [2]float64{left + a[0] + (b[0]-a[0])*on, a[1] + (b[1]-a[1])*on - 0.5})
			}
			carry -= long
		}
		end := corners[len(corners)-1]
		lines = append(lines, append(line, [2]float64{left + end[0], end[1] - 0.5}))
	}
	return lines
})

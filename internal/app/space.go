package app

import (
	"math"
	"math/rand/v2"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// A sky behind the page: stars that twinkle and drift over a flat ground. The
// workspace's panels carry the same stars, dimmed. It is one of two background
// effects, with rain.go's, either of which the user can choose for any theme. It rests when the desktop asks for less motion.

// backdropStars and backdropRain are the user's choice, set when the settings
// are loaded or changed.
var backdropStars, backdropRain atomic.Bool

// setBackdrop takes the background's choices from the settings.
func setBackdrop(settings appSettings) {
	backdropStars.Store(settings.BackdropEffect == "stars")
	backdropRain.Store(settings.BackdropEffect == "rain")
	way := starDirectionFor(settings.StarDirection)
	starWay.Store(&way)
	starPaceBits.Store(math.Float64bits(normalizeStarSpeed(settings.StarSpeed)))
	rainSpeedBits.Store(math.Float64bits(normalizeRain(settings.RainSpeed, minRainSpeed, maxRainSpeed)))
	rainAmountBits.Store(math.Float64bits(normalizeRainAmount(settings.RainAmount)))
	rainBounceBits.Store(math.Float64bits(normalizeRainBounce(settings.RainBounce)))
	rainAngleChoice.Store(settings.RainAngle)
	look := rippleLookFor(settings)
	rippleChoice.Store(&look)
}

var starPaceBits atomic.Uint64

// starPace is the user's speed, the default until the settings are loaded.
func starPace() float64 {
	if bits := starPaceBits.Load(); bits != 0 {
		return math.Float64frombits(bits)
	}
	return defaultStarSpeed
}

// starDirection is a way for the sky to drift: x and y are the share of a
// star's speed along the window. Random has no way of its own: every star takes
// one and bends as it goes.
type starDirection struct {
	id, arrow, name string
	x, y            float64
	random          bool
}

// starDirections are in the order Settings lists them, round the compass.
var starDirections = []starDirection{
	{"up", "↑", "Drift up", 0, -1, false},
	{"up-right", "↗", "Drift up and right", 0.9, -0.45, false},
	{"right", "→", "Drift right", 1, 0, false},
	{"down-right", "↘", "Drift down and right", 0.9, 0.45, false},
	{"down", "↓", "Drift down", 0, 1, false},
	{"down-left", "↙", "Drift down and left", -0.9, 0.45, false},
	{"left", "←", "Drift left", -1, 0, false},
	{"up-left", "↖", "Drift up and left", -0.9, -0.45, false},
	{"random", "", "Random", 0, 0, true},
}

var defaultStarDirection = starDirections[5]

func starDirectionFor(id string) starDirection {
	for _, way := range starDirections {
		if way.id == id {
			return way
		}
	}
	return defaultStarDirection
}

var starWay atomic.Pointer[starDirection]

func currentStarDirection() starDirection {
	if way := starWay.Load(); way != nil {
		return *way
	}
	return defaultStarDirection
}

const minStarSpeed, defaultStarSpeed, maxStarSpeed = 0.25, 3.0, 5.0

func normalizeStarSpeed(speed float64) float64 {
	if speed <= 0 || math.IsNaN(speed) {
		return defaultStarSpeed
	}
	return min(max(speed, minStarSpeed), maxStarSpeed)
}

var (
	spaceDark  = themeProfiles["Grok Dark"].build()
	spaceLight = themeProfiles["Grok Light"].build()
)

// spaceTheme reports whether t is one of the Grok palettes, whatever accent the
// user laid over it.
func spaceTheme(t *ui.Theme) bool {
	own := spaceLight
	if t.Dark {
		own = spaceDark
	}
	return t.Background == own.Background && t.Surface == own.Surface && t.Border == own.Border && t.Text == own.Text
}

// spaceSelection is what fills the chosen rows of a list in a Grok theme: a
// neutral gray at night, never the solid accent. Both carry the accent's white ink, which rows draw
// on a chosen one.
func spaceSelection(t *ui.Theme) s.Color {
	if t.Dark {
		return s.Hex("#2a2a2a")
	}
	// By day the chosen row keeps a soft wash of the accent.
	return t.Accent.Alpha(0.24).Over(t.Surface)
}

// spaceInk is what rows draw on spaceSelection, in place of the ink an accent
// would take.
func spaceInk(t *ui.Theme) s.Color {
	if t.Dark {
		return s.Hex("#e1e1e1")
	}
	return s.Hex("#262626")
}

// spaceButtonInk is what a Grok theme writes on a solid accent.
func spaceButtonInk(t *ui.Theme) s.Color {
	if t.Dark {
		return t.Background
	}
	return s.Hex("#ffffff")
}

// spaceButton is a Grok theme's main button: filled with the accent.
func spaceButton(t *ui.Theme) s.Attr {
	return s.Of(s.Background(t.Accent), s.BorderColor(t.Accent), s.TextColor(spaceButtonInk(t)),
		s.Hover(s.Background(t.Accent.Mix(t.Background, 0.12))))
}

// onColor fills whatever is chosen or switched on: a row, a toggle, a segment
// or a filter badge. It is the accent, except in a Grok theme, where all of
// them share the one quiet fill of a chosen row.
func onColor(t *ui.Theme) s.Color {
	if spaceTheme(t) {
		return spaceSelection(t)
	}
	return t.Accent
}

// onHover is onColor under the pointer.
func onHover(t *ui.Theme) s.Color {
	if spaceTheme(t) {
		return spaceSelection(t)
	}
	return t.AccentHover
}

// onFill is onColor for a style written with the Palette, inside a binding
// (s.Dynamic). Elsewhere use onBackground.
func onFill() s.Color {
	trackUI()
	if t := ui.Current().Theme(); spaceTheme(t) {
		return spaceSelection(t)
	}
	return s.Palette.Accent
}

// onFillHover is onFill under the pointer.
func onFillHover() s.Color {
	trackUI()
	if t := ui.Current().Theme(); spaceTheme(t) {
		return spaceSelection(t)
	}
	return s.Palette.AccentHover
}

// onBackground is onColor as an element's face, following the theme.
func onBackground() s.Attr {
	return themed(func(t *ui.Theme) s.Attr { return s.Background(onColor(t)) })
}

// spaceStar is one star of the sky.
type spaceStar struct {
	// x and y are its place in the field, size the radius of its heart.
	x, y, size, alpha float32
	// halo is how far its glow reaches, and cross its rays; most have neither.
	halo, cross float32
	tint        int
	// speed is the drift in DIPs a second: nearer, larger stars pass faster.
	speed float32
	// pulse is the twinkle in radians a second, starting at phase, and depth
	// how much of its light comes and goes.
	pulse, phase, depth float32
}

// spaceDrift is how much faster than a star's own speed it travels at 1.
const spaceDrift = 3

// The field the stars are laid out on, larger than common windows.
const spaceWidth, spaceHeight = 3840, 2400

// spaceStarArea is the window area, in DIPs, that holds one star on average.
const spaceStarArea = 2200

// spaceStars are laid out once over the field. A window shows the part that
// falls inside it, so resizing does not reshuffle the sky. As in a real one,
// most are faint and a very few bright, and they gather along a band.
var spaceStars = func() []spaceStar {
	r := rand.New(rand.NewPCG(0x58, 0x2023))
	stars := make([]spaceStar, spaceWidth*spaceHeight/spaceStarArea)
	for i := range stars {
		star := spaceStar{x: r.Float32() * spaceWidth, y: r.Float32() * spaceHeight,
			pulse: 0.5 + 1.3*r.Float32(), phase: 2 * math.Pi * r.Float32()}
		switch roll := r.IntN(1000); {
		case roll < 12:
			star.size, star.alpha, star.speed, star.depth = 1.35, 1, 6, 0.35
			star.halo, star.cross = 5, 9+5*r.Float32()
		case roll < 60:
			star.size, star.alpha, star.speed, star.depth = 1.15, 0.85, 5, 0.4
			star.halo = 3.6
		case roll < 250:
			star.size, star.alpha, star.speed, star.depth = 0.95, 0.6+0.3*r.Float32(), 3.5, 0.5
		default:
			// The faintest make the band, which meets itself at the field's
			// edges, where the sky comes round.
			star.size, star.alpha, star.speed, star.depth = 0.75, 0.28+0.37*r.Float32(), 2, 0.55
			if r.IntN(5) < 2 {
				y := float64(star.x)*spaceHeight/spaceWidth + 700 + 190*r.NormFloat64()
				star.y = wrapSpace(y, spaceHeight)
			}
		}
		// Most are white; some burn blue, some gold, a few orange.
		switch roll := r.IntN(20); {
		case roll < 6:
			star.tint = 1
		case roll < 9:
			star.tint = 2
		case roll < 10:
			star.tint = 3
		}
		stars[i] = star
	}
	return stars
}()

// spaceTints are the colors of the stars, for night and for day.
var spaceTints = map[bool][4]s.Color{
	true:  {s.Hex("#ffffff"), s.Hex("#bcd2ff"), s.Hex("#ffe9c4"), s.Hex("#ffcfa3")},
	false: {s.Hex("#4a5160"), s.Hex("#41598c"), s.Hex("#7d6a45"), s.Hex("#8a6148")},
}

// wrapSpace brings a place back into a field size wide.
func wrapSpace(v, size float64) float32 {
	return min(float32(v-size*math.Floor(v/size)), float32(size))
}

// wander is how far, in DIPs, a random star swings off its heading.
const wander = 18.0

// at is where the star is t seconds into the drift, which runs the way given
// and comes round at the field's edges.
func (star *spaceStar) at(t float64, way starDirection) (x, y float32) {
	travel := t * float64(star.speed)
	dx, dy := travel*way.x, travel*way.y
	if way.random {
		// A heading of the star's own, and two slow swings that bend its path.
		phase := float64(star.phase)
		sin, cos := math.Sincos(phase * 7.13)
		dx = travel*cos + wander*(math.Sin(t*0.21+phase)-math.Sin(phase))
		dy = travel*sin + wander*(math.Sin(t*0.17+phase*3)-math.Sin(phase*3))
	}
	return wrapSpace(float64(star.x)+dx, spaceWidth), wrapSpace(float64(star.y)+dy, spaceHeight)
}

// shine is how bright the star is t seconds into the twinkle. Two waves out of
// step never settle into a beat, as air does not.
func (star *spaceStar) shine(t float64) float32 {
	wave := math.Sin(t*float64(star.pulse)+float64(star.phase)) * math.Sin(t*float64(star.pulse)*0.37+float64(star.phase)*2.3)
	return star.alpha * (1 - star.depth*float32(0.5+0.5*wave))
}

// backdropSheet is the window the effect fills, as it last found it. It is
// painted before the panels over it, so each window's panels read their own.
var backdropSheet ui.Rect

// backdropSheetOr is the window, or r before any has been painted.
func backdropSheetOr(r ui.Rect) ui.Rect {
	if backdropSheet.W <= 0 || backdropSheet.H <= 0 {
		return r
	}
	return backdropSheet
}

// drawSpaceBackdrop paints the background effect over r.
func drawSpaceBackdrop(p *ui.Painter, r ui.Rect) {
	backdropSheet = r
	drawBackdrop(p, r, 1, 0.55)
}

// drawSpaceCard lets the effect show on a panel's own face, faint enough to sit
// under text.
func drawSpaceCard(p *ui.Painter, r ui.Rect) { drawBackdrop(p, r, 0.6, 0.3) }

// drawBackdrop paints the chosen effect, at the strength for night or day.
func drawBackdrop(p *ui.Painter, r ui.Rect, night, day float32) {
	if !backdropStars.Load() && !backdropRain.Load() {
		return
	}
	dark := p.Theme().Dark
	strength := night
	if !dark {
		strength = day
	}
	if backdropRain.Load() {
		// Rain keeps more of its strength by day, being thin.
		drawRain(p, dark, r, max(strength, 0.8))
		return
	}
	drawSpaceStars(p, dark, r, strength)
}

// backdropRate is how many pictures of an effect show in a second. It is kept
// in step with the display's own refreshes: a timer that falls between two of
// them would crowd out the frames of whatever the user is doing.
const backdropRate = 30

// backdropClock is the moment every panel shows, and when the clock started.
var backdropClock struct{ start, now time.Time }

// backdropSeconds is the effect's clock, and asks for the next picture. It
// moves once for each picture, so that a panel painted alone in between still
// agrees with its neighbors. It stands at zero when the desktop asks for less
// motion.
func backdropSeconds(p *ui.Painter) float64 {
	if p.ReduceMotion() {
		return 0
	}
	p.AnimationFrameRate(backdropRate)
	clock, now := &backdropClock, p.Now()
	if clock.start.IsZero() || now.Before(clock.now) {
		clock.start, clock.now = now, now
	}
	if now.Sub(clock.now) >= time.Second/backdropRate*3/4 {
		clock.now = now
	}
	return clock.now.Sub(clock.start).Seconds()
}

// spaceMoment is all that the look of the sky depends on.
type spaceMoment struct {
	sheet         ui.Rect
	seconds, pace float64
	way           starDirection
}

// spaceSeen is a star of the moment: which, where and how bright.
type spaceSeen struct {
	star        *spaceStar
	x, y, alpha float32
}

// spaceSky is the moment last drawn, which every panel shows a part of.
var spaceSky struct {
	of     spaceMoment
	stars  []spaceSeen
	meteor []backdropMark
}

// drawSpaceStars paints the stars that fall inside r. They are placed from the
// window's corner, so every panel shows its own part of one sky, and timed by
// the clock in whole steps, so the panels agree on where each star is.
func drawSpaceStars(p *ui.Painter, dark bool, r ui.Rect, strength float32) {
	now := spaceMoment{sheet: backdropSheetOr(r), seconds: backdropSeconds(p), pace: starPace(), way: currentStarDirection()}
	if spaceSky.of != now {
		spaceSky.of = now
		spaceSky.stars = now.layOut(spaceSky.stars[:0])
		spaceSky.meteor = now.meteor(spaceSky.meteor[:0])
	}
	tints := spaceTints[dark]
	fast := p.Accelerated()
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	p.Clip(r, 0, func() {
		for _, seen := range spaceSky.stars {
			star := seen.star
			reach := max(2.5*star.size, 2.2*star.halo, star.cross)
			if seen.x+reach < r.X || seen.y+reach < r.Y || seen.x-reach > r.X+r.W || seen.y-reach > r.Y+r.H {
				continue
			}
			if !fast {
				star.draw(p, seen, tints[star.tint].Alpha(seen.alpha*strength))
				continue
			}
			x, y := batchQuad(p.Scale(), seen.x-reach, seen.y-reach, seen.x+reach, seen.y+reach)
			markBatch.data = append(markBatch.data, seen.x-x, seen.y-y, star.size, star.halo, star.cross, seen.alpha, float32(star.tint))
		}
		if len(markBatch.rects) > 0 {
			var colors [16]float32
			for i, c := range tints {
				colors[4*i], colors[4*i+1], colors[4*i+2], colors[4*i+3] = float32(c.R)/255, float32(c.G)/255, float32(c.B)/255, 1
			}
			starShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 7},
				shader.Options{Uniforms: map[string]any{"Tints": colors[:], "Strength": strength}})
		}
	})
	if len(spaceSky.meteor) > 0 {
		drawMarks(p, r, spaceSky.meteor, tints[0].Alpha(strength))
	}
}

// draw paints a star where there is no GPU to run starShader: its heart and its
// rays.
func (star *spaceStar) draw(p *ui.Painter, seen spaceSeen, ink s.Color) {
	size := 2 * star.size * 0.85
	p.Fill(ui.Rect{X: seen.x - size/2, Y: seen.y - size/2, W: size, H: size}, ink, size/2)
	if star.cross > 0 {
		ray, thin := star.cross*0.6, ink.Alpha(0.35)
		p.StrokePolyline([][2]float32{{seen.x - ray, seen.y}, {seen.x + ray, seen.y}}, 0.5, thin)
		p.StrokePolyline([][2]float32{{seen.x, seen.y - ray}, {seen.x, seen.y + ray}}, 0.5, thin)
	}
}

// layOut adds the stars that show in the window at the moment to seen.
func (now spaceMoment) layOut(seen []spaceSeen) []spaceSeen {
	drift := now.seconds * now.pace * spaceDrift
	// The twinkle follows the speed only in part: at the drift's own rate it
	// would flicker.
	twinkle := now.seconds * math.Sqrt(now.pace)
	const margin = 16
	for i := range spaceStars {
		star := &spaceStars[i]
		x, y := star.at(drift, now.way)
		// The far edge comes round to show before the near one.
		if x > spaceWidth-margin {
			x -= spaceWidth
		}
		if y > spaceHeight-margin {
			y -= spaceHeight
		}
		if x > now.sheet.X+now.sheet.W+margin || y > now.sheet.Y+now.sheet.H+margin {
			continue
		}
		seen = append(seen, spaceSeen{star, x, y, star.shine(twinkle)})
	}
	return seen
}

// A shooting star crosses the sky now and then: at most one in each
// meteorEvery seconds, for meteorTime.
const meteorEvery, meteorTime = 14.0, 0.9

// meteor adds the shooting star of the moment, if there is one, to marks.
func (now spaceMoment) meteor(marks []backdropMark) []backdropMark {
	turn := int(now.seconds / meteorEvery)
	noise := func(k int) float64 { return rainNoise(turn, 100+k) }
	gone := (now.seconds - float64(turn)*meteorEvery - noise(0)*(meteorEvery-meteorTime)) / meteorTime
	// None at rest, nor in every turn.
	if now.seconds == 0 || gone <= 0 || gone >= 1 || noise(1) > 0.7 {
		return marks
	}
	sin, cos := math.Sincos((18 + 20*noise(2)) * math.Pi / 180)
	if noise(3) < 0.5 {
		cos = -cos
	}
	path := 300 + 220*noise(4)
	head := path * gone
	tail := max(head-130*math.Sin(math.Pi*min(gone+0.2, 1)), 0)
	x := float64(now.sheet.X) + float64(now.sheet.W)*(0.5-0.35*math.Copysign(1, cos)+0.3*(noise(5)-0.5))
	y := float64(now.sheet.Y) + float64(now.sheet.H)*0.45*noise(6)
	return append(marks, backdropMark{kind: markTrail, ax: float32(x + tail*cos), ay: float32(y + tail*sin),
		bx: float32(x + head*cos), by: float32(y + head*sin), width: 1.2, alpha: float32(0.9 * math.Sin(math.Pi*gone))})
}

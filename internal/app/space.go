package app

import (
	"math"
	"math/rand/v2"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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

type spaceStar struct {
	x, y, size, alpha float32
	tint              int
	// speed is the drift in DIPs a second: nearer, larger stars pass faster.
	speed float32
	// pulse is the twinkle in radians a second, starting at phase.
	pulse, phase float32
}

// spaceStep is the time between two pictures of the sky: often enough for the
// drift to read as smooth, and less work than the display's own rate.
const spaceStep = time.Second / 24

// spaceDrift is how much faster than a star's own speed it travels at 1.
const spaceDrift = 3

// The field the stars are laid out on, larger than common windows.
const spaceWidth, spaceHeight = 3840, 2400

// spaceStarArea is the window area, in DIPs, that holds one star on average.
const spaceStarArea = 4200

// spaceStars are laid out once over the field. A window shows the part that falls inside it, so resizing does not reshuffle
// the sky.
var spaceStars = func() []spaceStar {
	r := rand.New(rand.NewPCG(0x58, 0x2023))
	stars := make([]spaceStar, spaceWidth*spaceHeight/spaceStarArea)
	for i := range stars {
		star := spaceStar{x: r.Float32() * spaceWidth, y: r.Float32() * spaceHeight, size: 1, alpha: 0.18 + 0.42*r.Float32(),
			speed: 2, pulse: 0.6 + 2.4*r.Float32(), phase: 2 * math.Pi * r.Float32()}
		switch roll := r.IntN(100); {
		case roll < 3:
			star.size, star.alpha, star.speed = 2.4, 0.95, 7
		case roll < 18:
			star.size, star.alpha, star.speed = 1.6, 0.45+0.4*r.Float32(), 4
		}
		if roll := r.IntN(10); roll < 2 {
			star.tint = 1 + roll
		}
		stars[i] = star
	}
	return stars
}()

// wander is how far, in DIPs, a random star swings off its heading.
const wander = 18.0

// at is where the star is and how bright it shines t seconds into the drift,
// which runs the way given and comes round at the field's edges.
func (star spaceStar) at(t float64, way starDirection) (x, y, alpha float32) {
	wrap := func(v, size float64) float32 {
		if v = math.Mod(v, size); v < 0 {
			v += size
		}
		return float32(v)
	}
	travel := t * float64(star.speed)
	dx, dy := travel*way.x, travel*way.y
	if way.random {
		// A heading of the star's own, and two slow swings that bend its path.
		phase := float64(star.phase)
		sin, cos := math.Sincos(phase * 7.13)
		dx = travel*cos + wander*(math.Sin(t*0.21+phase)-math.Sin(phase))
		dy = travel*sin + wander*(math.Sin(t*0.17+phase*3)-math.Sin(phase*3))
	}
	x = wrap(float64(star.x)+dx, spaceWidth)
	y = wrap(float64(star.y)+dy, spaceHeight)
	wave := math.Sin(t*float64(star.pulse) + float64(star.phase))
	return x, y, star.alpha * float32(0.6+0.4*wave)
}

// drawSpaceBackdrop paints the background effect over r.
func drawSpaceBackdrop(p *ui.Painter, r ui.Rect) {
	rainSheet = r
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

// backdropSeconds is the effect's clock, moving in whole steps so every panel
// agrees on the moment, and asks for the next picture. It stands at zero when
// the desktop asks for less motion.
func backdropSeconds(p *ui.Painter, every time.Duration) float64 {
	if p.ReduceMotion() {
		return 0
	}
	now := p.Now()
	step := now.Truncate(every)
	p.RepaintAfter(step.Add(every).Sub(now))
	// Kept within an hour, where float32 positions stay exact.
	return float64(step.UnixMilli()%time.Hour.Milliseconds()) / 1000
}

// drawSpaceStars paints the stars that fall inside r. They are placed from the
// window's corner, so every panel shows its own part of one sky, and timed by
// the clock in whole steps, so the panels agree on where each star is.
func drawSpaceStars(p *ui.Painter, dark bool, r ui.Rect, strength float32) {
	seconds := backdropSeconds(p, spaceStep)
	// White and gray stars at night; gray inks by day.
	tints := [3]s.Color{s.Hex("#ffffff"), s.Hex("#d4d4d4"), s.Hex("#a3a3a3")}
	if !dark {
		tints = [3]s.Color{s.Hex("#404040"), s.Hex("#666666"), s.Hex("#8a8a8a")}
	}
	pace, way := starPace(), currentStarDirection()
	for _, star := range spaceStars {
		// The drift runs ahead of the twinkle, which would flicker at its rate.
		x, y, _ := star.at(seconds*pace*spaceDrift, way)
		_, _, alpha := star.at(seconds*pace, way)
		if x < r.X || y < r.Y || x+star.size > r.X+r.W || y+star.size > r.Y+r.H {
			continue
		}
		p.Fill(ui.Rect{X: x, Y: y, W: star.size, H: star.size}, tints[star.tint].Alpha(alpha*strength), star.size/2)
	}
}

package app

import (
	"math"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Rain is the other background effect: thin slanting streaks falling to the foot of the
// window, where they break into droplets that hop up and fall apart, over
// ripples on the wet floor. Like the sky it rests when the desktop asks for less motion.

// rainStep is the time between two pictures of the rain, which moves too fast
// for the sky's pace.
const rainStep = time.Second / 30

const (
	// rainSpacing is the width, in DIPs, that holds one drop at amount 1.
	rainSpacing = 24.0
	// rainFall is how fast a drop falls at speed 1, in DIPs a second.
	rainFall = 760.0
	// rainSlant is how far the wind carries a drop sideways for each DIP it
	// falls.
	rainSlant = 0.12
	// rainSplash is how long the droplets of a landed drop last, in seconds.
	rainSplash = 0.45
	// rainReach is more than a splash spreads or rises.
	rainReach = 30
	// rainGravity pulls the droplets back down, in DIPs a second squared.
	rainGravity = 800.0
	// rippleReach is how far a ripple spreads at size 1, in DIPs, and
	// rippleFlat how tall it looks for its width.
	rippleReach = 13.0
	rippleFlat  = 0.2
)

const minRainSpeed, maxRainSpeed = 0.5, 2.0

const minRainAmount, maxRainAmount = 0.25, 5.0

// minRainBounce and maxRainBounce bound how high the droplets of a landed drop
// are thrown.
const minRainBounce, maxRainBounce = 0.25, 6.0

// defaultRainAmount and defaultRainBounce are those until the user chooses;
// speed starts at 1.
const defaultRainAmount, defaultRainBounce = 2.0, 2.0

// evenRainBounce is the bounce at which a splash has a force of 1 and lasts
// rainSplash. It is apart from the default, which may change without changing
// what each bounce looks like.
const evenRainBounce = 3.0

// normalizeRainBounce is normalizeRain for the bounce.
func normalizeRainBounce(v float64) float64 {
	if v <= 0 || math.IsNaN(v) {
		v = defaultRainBounce
	}
	return normalizeRain(v, minRainBounce, maxRainBounce)
}

// normalizeRainAmount is normalizeRain for the amount.
func normalizeRainAmount(v float64) float64 {
	if v <= 0 || math.IsNaN(v) {
		v = defaultRainAmount
	}
	return normalizeRain(v, minRainAmount, maxRainAmount)
}

// normalizeRain keeps a speed, an amount or a bounce within its range; unset is 1.
func normalizeRain(v, lo, hi float64) float64 {
	if v <= 0 || math.IsNaN(v) {
		return 1
	}
	return min(max(v, lo), hi)
}

var rainSpeedBits, rainAmountBits, rainBounceBits atomic.Uint64

// rainChoice is the user's speed, amount and bounce, the defaults until the
// settings are loaded.
func rainChoice() (speed, amount, bounce float64) {
	choice := func(bits *atomic.Uint64, unset float64) float64 {
		if v := bits.Load(); v != 0 {
			return math.Float64frombits(v)
		}
		return unset
	}
	return choice(&rainSpeedBits, 1), choice(&rainAmountBits, defaultRainAmount), choice(&rainBounceBits, defaultRainBounce)
}

// rainCount is how many drops fall down a sheet w wide. It grows faster than
// the amount, so that the top of the range is a downpour.
func rainCount(w float32, amount float64) int {
	return int(float64(w) / rainSpacing * amount * math.Sqrt(amount))
}

// splashBounce is how hard the drops bounce: the user's choice, and harder as
// the rain grows heavy, as a downpour's drops strike.
func splashBounce(bounce, amount float64) float64 {
	return min(bounce*(1+0.08*max(amount-defaultRainAmount, 0)), maxRainBounce)
}

// splashTime is how long a splash lasts, ripple and all: a little longer when
// thrown harder, but never so long that it reads as balls bouncing.
func splashTime(bounce float64) float64 {
	return rainSplash * math.Pow(bounce/evenRainBounce, 0.25)
}

// rainNoise is a fixed number in [0,1) for each pair, so the rain needs no
// state between pictures.
func rainNoise(a, b int) float64 {
	v := uint64(a)*0x9e3779b97f4a7c15 ^ uint64(b)*0xbf58476d1ce4e5b9
	v ^= v >> 31
	v *= 0x94d049bb133111eb
	v ^= v >> 29
	return float64(v>>11) / (1 << 53)
}

// rainDrop is one drop of an area at a moment: falling, landed and splashing,
// or waiting for its next turn.
type rainDrop struct {
	// x and y are the head of a falling drop, from the window's corner, and
	// where a landed one struck.
	x, y, length float32
	// splash is how long ago the drop landed, in seconds, negative before.
	splash float64
	// turn counts the drop's falls, which each take a new place.
	turn int
}

// rainDropAt is drop i of an area w by h, t seconds into the rain.
func rainDropAt(i int, w, h float32, t, speed, splash float64) rainDrop {
	length := 18 + 20*rainNoise(i, 1)
	fall := (float64(h) + length) / (rainFall * (0.8 + 0.4*rainNoise(i, 2)) * speed)
	cycle := fall + splash + 0.6*rainNoise(i, 3)
	at := t + cycle*rainNoise(i, 4)
	turn := int(at / cycle)
	at -= float64(turn) * cycle
	drop := rainDrop{x: float32(rainNoise(i, 5+turn)) * w, length: float32(length), splash: at - fall, turn: turn}
	drop.y = h
	if at < fall {
		drop.y = float32(at / fall * (float64(h) + length))
	}
	return drop
}

// rainSheet is the window the rain falls down, as its backdrop last found it.
// The backdrop is painted before the panels over it, so each window's panels
// read their own.
var rainSheet ui.Rect

// The step is the top of the bar along the window's foot: some drops land on
// it, the rest fall by to the window's edge.
var rainStepTop struct {
	y, left, right float32
	at             time.Time
}

// noteRainStep records where the bar it is drawn for begins.
func noteRainStep(p *ui.Painter, r ui.Rect) {
	// Its round corners have no edge to land on.
	const corner = 8
	rainStepTop.y, rainStepTop.left, rainStepTop.right, rainStepTop.at = r.Y, r.X+corner, r.X+r.W-corner, p.Now()
	// A bar that does not change is not painted again unless it asks, and the
	// step it noted would lapse.
	if backdropRain.Load() {
		backdropSeconds(p, rainStep)
	}
}

// rainFloorFor is where drop i lands on a sheet: every other one on the step,
// while a page has drawn one.
func rainFloorFor(i int, sheet ui.Rect, now time.Time) (floor float32, step bool) {
	floor = sheet.Y + sheet.H
	if y := rainStepTop.y; i%2 == 0 && y > sheet.Y && y < floor && now.Sub(rainStepTop.at) < time.Second {
		return y, true
	}
	return floor, false
}

// drawRain paints the part of the window's rain that falls in r. It is one
// sheet: drops pass the panels by and land at its foot, on the window's edge or
// the step above it.
func drawRain(p *ui.Painter, dark bool, r ui.Rect, strength float32) {
	seconds := backdropSeconds(p, rainStep)
	ink := s.Hex("#a9bfe0").Alpha(0.55 * strength)
	if !dark {
		ink = s.Hex("#3f5f92").Alpha(0.6 * strength)
	}
	speed, amount, bounce := rainChoice()
	bounce = splashBounce(bounce, amount)
	splash := splashTime(bounce)
	look := currentRippleLook()
	// How far a splash spreads or rises.
	reach := float32(max(rainReach*max(bounce, 1), rippleWidth(splashForce(bounce), look)))
	sheet := rainSheet
	if sheet.W <= 0 || sheet.H <= 0 {
		sheet = r
	}
	now := p.Now()
	p.Clip(r, 0, func() {
		count := rainCount(sheet.W, amount)
		ripples := rippleShare(count)
		for i := range count {
			floor, step := rainFloorFor(i, sheet, now)
			drop := rainDropAt(i, sheet.W, floor-sheet.Y, seconds, speed, splash)
			// The wind carries every drop to the right as it falls, so they start
			// as far to the left as that takes to cover the whole foot.
			drift := (floor - sheet.Y) * rainSlant
			start := sheet.X + drop.x*(sheet.W+drift)/sheet.W - drift
			y := sheet.Y + drop.y
			x := start + drop.y*rainSlant
			// Too far to the side for any of it, splash and all, to show.
			if x < r.X-reach || x > r.X+r.W+reach {
				continue
			}
			switch {
			case drop.splash < 0:
				top := y - drop.length
				if y < r.Y || top > r.Y+r.H {
					continue
				}
				// One thin, even streak, as a falling drop looks to the eye. A
				// bright head with a fading tail reads as a shooting star.
				p.StrokePolyline([][2]float32{{x - drop.length*rainSlant, top}, {x, y}}, 0.8,
					ink.Alpha(float32(0.75+0.35*rainNoise(i, 6))))
			case step && (x < rainStepTop.left || x > rainStepTop.right):
				// Past the ends of the step there is nothing to strike.
			case drop.splash < splash && floor-reach < r.Y+r.H && floor+reach > r.Y:
				at := splashAt{x: x, y: floor + 0.5, age: drop.splash, gone: drop.splash / splash,
					force: splashForce(bounce), size: 1 - 0.35*rainNoise(i, 7), seed: i + drop.turn*7}
				if !step {
					// Nothing shows below the window's edge, so the ripple lies
					// just within it.
					at.y = floor - 1 - float32(rippleWidth(at.force, look)*rippleFlat*look.height)
				}
				drawSplash(p, at, look, ripples, ink)
			}
		}
	})
}

// rippleLook is how ripples are drawn: size, height (how open the ring looks),
// brightness and depth (how low on the floor's edge it lies) multiply the
// defaults, and rings is how many set out, one after another.
type rippleLook struct {
	size, height, brightness, depth float64
	rings                           int
}

const minRipple, maxRipple = 0.25, 3.0

// maxRippleDepth keeps the rings touching the floor's edge.
const maxRippleDepth = 2.5

const defaultRippleRings, maxRippleRings = 2, 4

// normalizeRipple keeps a multiplier of the look within its range; unset is 1.
func normalizeRipple(v float64) float64 { return normalizeRain(v, minRipple, maxRipple) }

func normalizeRippleDepth(v float64) float64 { return normalizeRain(v, minRipple, maxRippleDepth) }

func normalizeRippleRings(n int) int {
	if n <= 0 {
		return defaultRippleRings
	}
	return min(n, maxRippleRings)
}

func rippleLookFor(settings appSettings) rippleLook {
	return rippleLook{
		size:       normalizeRipple(settings.RippleSize),
		height:     normalizeRipple(settings.RippleHeight),
		brightness: normalizeRipple(settings.RippleBrightness),
		depth:      normalizeRippleDepth(settings.RippleDepth),
		rings:      normalizeRippleRings(settings.RippleRings),
	}
}

var rippleChoice atomic.Pointer[rippleLook]

func currentRippleLook() rippleLook {
	if look := rippleChoice.Load(); look != nil {
		return *look
	}
	return rippleLookFor(appSettings{})
}

// rippleShare is the part of the drops that leave a ripple: all of them in
// ordinary rain, fewer in heavy rain, where the rings would run together.
func rippleShare(count int) float64 { return min(1, 150/float64(max(count, 1))) }

// splashForce is how hard a drop is thrown back up, 1 at evenRainBounce.
// Height goes with the square of the throw, so it follows the bounce.
func splashForce(bounce float64) float64 { return math.Sqrt(bounce / evenRainBounce) }

// rippleWidth is how far a ripple spreads to each side in the end.
func rippleWidth(force float64, look rippleLook) float64 {
	return rippleReach * look.size * math.Sqrt(force)
}

// splashAt is one landed drop at a moment.
type splashAt struct {
	// x and y are where it struck.
	x, y float32
	// age is the time since, in seconds, and gone the same as a share of the
	// splash's life.
	age, gone float64
	force     float64
	// size is the drop's own, 1 for the largest.
	size float64
	seed int
}

// drawSplash is what a drop breaks into: droplets thrown up and to the sides,
// which fall back and fade, a finer spray low over the floor, and a ripple.
func drawSplash(p *ui.Painter, at splashAt, look rippleLook, ripples float64, ink s.Color) {
	if rainNoise(at.seed, 32) < ripples {
		drawRipples(p, at, look, ink)
	}
	// The water jumps where the drop strikes, for a moment.
	if flash := 1 - at.age/0.07; flash > 0 {
		half := float32((1 + 25*at.age) * at.size)
		p.StrokePolyline([][2]float32{{at.x - half, at.y}, {at.x + half, at.y}}, 0.7, ink.Alpha(float32(flash*at.size)))
	}
	for k := range 4 {
		vx := (rainNoise(at.seed, k) - 0.5) * 120 * at.force
		vy := (110 + 80*rainNoise(at.seed, k+8)) * at.force
		drawDroplet(p, at, vx, vy, 1+0.7*rainNoise(at.seed, k+16), (1-at.gone*at.gone)*1.2, ink)
	}
	for k := range 3 {
		vx := (rainNoise(at.seed, k+40) - 0.5) * 150
		vy := 45 + 45*rainNoise(at.seed, k+44)
		drawDroplet(p, at, vx, vy, 0.7, 0.8, ink)
	}
}

// drawDroplet paints a droplet thrown at vx and vy, drawn out along the way it
// moves while it is fast, until it is back on the floor.
func drawDroplet(p *ui.Painter, at splashAt, vx, vy, size, alpha float64, ink s.Color) {
	rise := vy*at.age - rainGravity*at.age*at.age/2
	if rise < 0 {
		return
	}
	size *= math.Sqrt(at.size)
	// Where it was a moment ago: the shutter's share of its flight.
	const trail = 0.006
	x, y := at.x+float32(vx*at.age*at.size), at.y-float32(rise*at.size)
	dx, dy := float32(vx*trail*at.size), float32((vy-rainGravity*at.age)*trail*at.size)
	p.StrokePolyline([][2]float32{{x - dx, y + dy}, {x, y}}, float32(size), ink.Alpha(float32(alpha*at.size)))
}

// drawRipples paints the rings that set out from a drop one after another, each
// smaller and fainter than the one before.
func drawRipples(p *ui.Painter, at splashAt, look rippleLook, ink s.Color) {
	for n := range look.rings {
		later := float64(n) / float64(look.rings)
		start := 0.5 * later
		spread := (at.gone - start) / (1 - start)
		if spread <= 0 {
			continue
		}
		// Quick at first and slowing, and losing its height as it widens.
		grown := 1 - (1-spread)*(1-spread)
		rx := 1.5 + rippleWidth(at.force, look)*(1-0.5*later)*grown
		alpha := (1 - spread) * math.Sqrt(1-spread) * (1.9 - 0.9*later) * look.brightness * at.size
		drawRipple(p, at, look, float32(rx*at.size), float32(rx*at.size*rippleFlat*look.height), n, ink, float32(alpha))
	}
}

// rippleRing is the points of a circle, round which a ripple is drawn.
var rippleRing = func() (points [21][2]float32) {
	for i := range points {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(len(points)-1))
		points[i] = [2]float32{float32(cos), float32(sin)}
	}
	return points
}()

// drawRipple paints a ring lying on the floor. Water shows only where its slope
// catches the light: along the near side, less along the far one, and not at
// the ends, where the slope faces neither way. An even outline reads as a hoop.
func drawRipple(p *ui.Painter, at splashAt, look rippleLook, rx, ry float32, n int, ink s.Color, alpha float32) {
	phase := 2 * math.Pi * rainNoise(at.seed, 48+n)
	// The ring lies round where the drop struck, unless the user moved it.
	y := at.y + ry*float32(0.6*(look.depth-1))
	for i := 1; i < len(rippleRing); i++ {
		a, b := rippleRing[i-1], rippleRing[i]
		facing := (a[1] + b[1]) / 2
		light := facing * facing
		if facing < 0 {
			light *= 0.55
		}
		// No ripple is even all the way round.
		light *= 0.75 + 0.25*float32(math.Sin(2*math.Pi*float64(i)/float64(len(rippleRing)-1)*3+phase))
		if light *= alpha; light < 0.03 {
			continue
		}
		// A segment at a time: the GPU draws each smoothly without a mask. They
		// stop short of each other by their round ends, which would show as
		// beads where they overlap.
		width := 0.6 + 0.4*max(facing, 0)
		x0, y0, x1, y1 := at.x+rx*a[0], y+ry*a[1], at.x+rx*b[0], y+ry*b[1]
		length := float32(math.Hypot(float64(x1-x0), float64(y1-y0)))
		short := min(0.4*width/max(length, 0.01), 0.4)
		dx, dy := (x1-x0)*short, (y1-y0)*short
		p.StrokePolyline([][2]float32{{x0 + dx, y0 + dy}, {x1 - dx, y1 - dy}}, width, ink.Alpha(light))
	}
}

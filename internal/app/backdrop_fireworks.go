package app

import (
	"math"
	"math/rand/v2"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The fireworks are those of a summer night's festival in Japan, seen from
// across the river, and like one they follow a program: single shells with time
// to look at each, a quick run of small ones over fans of comets, two great
// shells alone in the sky, and a finale of golden willows from one side to the
// other. Then it is dark for a moment, and the next show begins. Every star is
// where its shell, its number and the time put it, so nothing is kept between
// pictures.

//
// The user can have them at random instead: shells of any kind, anywhere and at
// any time, that never come round to where they began.

// fireworkSeed has each run of the app show other fireworks.
var fireworkSeed = rand.IntN(1 << 30)

// The program, in seconds from the start of a show.
const (
	fireworkOpening = 2.6
	fireworkRun     = 46.0
	fireworkGreat   = 63.0
	fireworkFinale  = 77.0
	fireworkLast    = 90.0
	fireworkShowEnd = 96.5
)

const (
	// fireworkLongest is longer than any shell is to be seen.
	fireworkLongest = 9.0
	// fireworkStill is the moment of the show that is seen when the effect
	// stands still: with the first great shell open.
	fireworkStill = fireworkGreat + 1.3
	// fireworkSink is how fast a burnt-out star falls, in DIPs a second.
	fireworkSink = 34.0
	// fireworkFaint is the least light worth drawing.
	fireworkFaint = 0.02
)

// fireworkKind is what a shell opens into.
type fireworkKind uint8

const (
	// fireworkChrysanthemum has stars that draw their petals behind them, and
	// change color on the way.
	fireworkChrysanthemum fireworkKind = iota
	// fireworkPeony has round stars and a heart of another color.
	fireworkPeony
	// fireworkWillow has golden stars that hang long and trail down.
	fireworkWillow
	// fireworkThousand opens into many small flowers a moment later.
	fireworkThousand
	// fireworkGreatShell is a chrysanthemum with two hearts, one in the other.
	fireworkGreatShell
	// fireworkComet does not open: it is a thick golden tail that climbs.
	fireworkComet
)

// fireworkSpark is a piece of light from a, its tail, to b, in the window's
// DIPs. A glow is a round light about b instead, width in radius.
type fireworkSpark struct {
	ax, ay, bx, by, width float32
	// tail and head are how bright it is at a and at b.
	tail, head float32
	color      [3]float32
	// tip is set for the last piece of a trail, which ends round, and glow for
	// a glow.
	tip, glow bool
}

// bounds is the box the spark shows in.
func (m fireworkSpark) bounds() (x0, y0, x1, y1 float32) {
	if m.glow {
		return m.bx - m.width, m.by - m.width, m.bx + m.width, m.by + m.width
	}
	pad := 2.5*m.width + 1
	return min(m.ax, m.bx) - pad, min(m.ay, m.by) - pad, max(m.ax, m.bx) + pad, max(m.ay, m.by) + pad
}

var fireworkShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float

func Fragment(dst vec4, pos vec2) vec4 {
	a := vec2(instanceData(0), instanceData(1))
	b := vec2(instanceData(2), instanceData(3))
	width := instanceData(4)
	form := instanceData(7)
	color := vec3(instanceData(8), instanceData(9), instanceData(10))
	v := 0.0
	if form > 1.5 {
		d := min(length(pos-b)/width, 1)
		v = instanceData(6) * (1 - d*d) * (1 - d*d) * (1 - d*d)
	} else {
		along := b - a
		t := dot(pos-a, along) / max(dot(along, along), 0.0001)
		on := clamp(t, 0, 1)
		d := length(pos - a - along*on)
		v = exp(-d*d/(width*width)) * mix(instanceData(5), instanceData(6), on)
		// The pieces of a trail meet without lying on one another, which would
		// show as beads.
		if t < 0 || t >= 1 && form < 0.5 {
			v = 0
		}
	}
	return vec4(color, 1) * min(v*Strength, 1)
}
`)
})

// fireworkShow is the moment last drawn, which every panel shows a part of.
var fireworkShow struct {
	of     sceneMoment
	tints  [4]s.Color
	sparks []fireworkSpark
}

func paintFireworks(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	show := &fireworkShow
	if show.of != now || show.tints != tints {
		show.of, show.tints, show.sparks = now, tints, now.layOutFireworks(show.sparks[:0], tints)
	}
	fast := p.Accelerated()
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
		for _, m := range show.sparks {
			x0, y0, x1, y1 := m.bounds()
			if x1 < r.X || y1 < r.Y || x0 > r.X+r.W || y0 > r.Y+r.H {
				continue
			}
			if !fast {
				m.draw(p, strength)
				continue
			}
			x, y := batchQuad(p.Scale(), x0, y0, x1, y1)
			form := float32(0)
			if m.glow {
				form = 2
			} else if m.tip {
				form = 1
			}
			markBatch.data = append(markBatch.data, m.ax-x, m.ay-y, m.bx-x, m.by-y, m.width, m.tail, m.head, form, m.color[0], m.color[1], m.color[2])
		}
		if len(markBatch.rects) > 0 {
			fireworkShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 11},
				shader.Options{Uniforms: map[string]any{"Strength": strength}})
		}
	})
}

// draw paints the spark simply, where there is no GPU to run fireworkShader.
func (m fireworkSpark) draw(p *ui.Painter, strength float32) {
	ink := s.RGB(uint8(m.color[0]*255), uint8(m.color[1]*255), uint8(m.color[2]*255))
	if m.glow {
		const rings = 6
		for i := range rings {
			size := m.width * 0.8 * float32(i+1) / rings
			p.Fill(ui.Rect{X: m.bx - size, Y: m.by - size, W: 2 * size, H: 2 * size}, ink.Alpha(min(m.head*strength/rings, 1)), size)
		}
		return
	}
	p.StrokePolyline([][2]float32{{m.ax, m.ay}, {m.bx, m.by}}, 1.5*m.width, ink.Alpha(min((m.tail+m.head)/2*strength, 1)))
}

// fireworkDark is how long the sky stays dark at first, at any speed.
const fireworkDark = 0.9

// fireworkTime is how far the show is. The first shell leaves the ground at
// fireworkDark.
func (now sceneMoment) fireworkTime() float64 {
	if now.seconds == 0 {
		return 0
	}
	return fireworkDark + (now.seconds-fireworkDark)*now.choice.speed + now.ahead
}

// layOutFireworks adds the light of every shell in the sky to sparks.
func (now sceneMoment) layOutFireworks(sparks []fireworkSpark, tints [4]s.Color) []fireworkSpark {
	if now.choice.random {
		at := now.fireworkTime()
		now.fireworksAtRandom(at, tints, func(opens float64, shell fireworkShell) {
			if since := at - opens + shell.climbs; since > 0 && since < fireworkLongest {
				sparks = shell.light(sparks, since)
			}
		})
		return sparks
	}
	// The show opens as the user chooses it.
	seconds := now.fireworkTime()
	if now.seconds == 0 {
		seconds = fireworkStill
	}
	show := int(seconds / fireworkShowEnd)
	at := seconds - float64(show)*fireworkShowEnd
	now.fireworkProgram(show, tints, func(opens float64, shell fireworkShell) {
		if since := at - opens + shell.climbs; since > 0 && since < fireworkLongest {
			sparks = shell.light(sparks, since)
		}
	})
	return sparks
}

// fireworksAtRandom calls fire with each shell that may be in the sky at a
// moment and when it opens. Time is cut into turns, and what each brings follows
// from its number alone, so there is no end to them and nothing to remember.
func (now sceneMoment) fireworksAtRandom(at float64, tints [4]s.Color, fire func(opens float64, shell fireworkShell)) {
	every := 2.3 / now.choice.amount
	h := float64(now.sheet.H)
	first := int(math.Floor((at - fireworkLongest) / every))
	if now.seconds > 0 {
		// Nothing was fired before the show began.
		first = max(first, 0)
	}
	for turn := first; float64(turn)*every < at+3; turn++ {
		// Eight shells at most in a turn, each with a number of its own.
		seed := turn * 8
		noise := func(k int) float64 { return rainNoise(now.choice.seed+seed, 400+k) }
		opens := (float64(turn) + noise(0)) * every
		chance := noise(1)
		if turn == 0 {
			// One shell opens the show. When the clock stands still, it is a flower
			// in the sky.
			opens, chance = fireworkOpening, 0
			if now.seconds == 0 {
				opens = -1.2
			}
		} else if now.seconds > 0 && opens < fireworkOpening+0.8 {
			// Great shells climb longer, and would leave the ground before it.
			continue
		}
		across := 0.07 + 0.86*noise(2)
		kind := fireworkKind(4 * noise(3))
		switch {
		case chance < 0.66:
			shell, _ := now.fireworkShell(seed, kind, across, 0.14+0.4*noise(4), 0.09+0.19*noise(5)*noise(6), tints)
			fire(opens, shell)
		case chance < 0.76:
			// A pair, one on each side.
			for i, x := range [...]float64{across, 1 - across} {
				shell, _ := now.fireworkShell(seed+i, kind, x, 0.18+0.25*noise(4), 0.12+0.08*noise(5), tints)
				shell.glow = 0.5
				fire(opens+0.25*float64(i), shell)
			}
		case chance < 0.86:
			// A handful of small ones close together.
			for i := range 6 {
				shell, own := now.fireworkShell(seed+i, fireworkPeony, across, 0, 0.07, tints)
				shell.x += (own(20) - 0.5) * 0.6 * h
				shell.y += own(21) * 0.25 * h
				shell.climbs, shell.glow = 1.1, 0.3
				fire(opens+0.28*float64(i), shell)
			}
		case chance < 0.94:
			now.fireworkFan(seed, 0.15+0.7*noise(2), noise(4) < 0.5, opens, tints, fire)
		default:
			kind = fireworkGreatShell
			if noise(3) < 0.4 {
				kind = fireworkWillow
			}
			shell, _ := now.fireworkShell(seed, kind, 0.25+0.5*noise(2), 0.34+0.08*noise(4), 0.33+0.06*noise(5), tints)
			shell.climbs = 2.4
			fire(opens, shell)
		}
	}
}

// fireworkFan fires seven comets that spread from one place, across the window
// as a share of it: from the left, or from the right when back is set.
func (now sceneMoment) fireworkFan(seed int, across float64, back bool, at float64, tints [4]s.Color, fire func(opens float64, shell fireworkShell)) {
	const comets = 7
	h := float64(now.sheet.H)
	for i := range comets {
		lean := float64(i)/(comets-1) - 0.5
		shell, _ := now.fireworkShell(seed+i, fireworkComet, across, 0, 0, tints)
		shell.from = float64(now.sheet.X) + float64(now.sheet.W)*across
		shell.x = shell.from + lean*0.42*h
		shell.y = shell.foot - h*(0.56-0.45*lean*lean)
		order := float64(i)
		if back {
			order = comets - 1 - order
		}
		fire(at+0.09*order, shell)
	}
}

// fireworkProgram calls fire with each shell of a show and when it opens. All
// have burnt out by the end of the show.
func (now sceneMoment) fireworkProgram(show int, tints [4]s.Color, fire func(opens float64, shell fireworkShell)) {
	cue := 0
	next := func(kind fireworkKind, across, up, size float64) (fireworkShell, func(k int) float64) {
		cue++
		return now.fireworkShell(show*1009+cue, kind, across, up, size, tints)
	}
	many := func(n float64) int { return max(int(math.Round(n*now.choice.amount)), 1) }
	// The opening: one after another, from side to side.
	kinds := [...]fireworkKind{fireworkChrysanthemum, fireworkPeony, fireworkWillow, fireworkChrysanthemum, fireworkThousand, fireworkPeony}
	n := many(17)
	for i := range n {
		_, across := math.Modf(0.2 + 0.618*float64(i) + 0.31*float64(show))
		shell, noise := next(kinds[(i+show)%len(kinds)], 0.1+0.8*across, 0, 0)
		late := 0.7 * noise(20)
		if i == 0 {
			// The first opens the show, however few there are.
			late = 0
		}
		fire(fireworkOpening+(fireworkRun-fireworkOpening-3)*(float64(i)+late)/float64(n), shell)
	}
	// The run: small shells in quick order sweep across the sky and back, over
	// fans of comets.
	const long = fireworkGreat - fireworkRun - 5
	n = many(26)
	for i := range n {
		on := (float64(i) + 0.5) / float64(n)
		sweep := 0.5 - 0.42*math.Cos(3*math.Pi*on)
		kind := fireworkPeony
		if i%3 == 1 {
			kind = fireworkChrysanthemum
		}
		shell, noise := next(kind, sweep, 0, 0.1)
		shell.y += float64(now.sheet.H) * (0.1 + 0.12*noise(21))
		shell.climbs, shell.glow = 1.1, 0.4
		fire(fireworkRun+long*on, shell)
	}
	for fan := range 5 {
		// They leave in order, now from the left and now from the right.
		now.fireworkFan(show*1009+500+10*fan, 0.5+0.26*float64(fan%3-1), fan%2 == 1, fireworkRun+0.5+2.4*float64(fan), tints, fire)
	}
	// The great shells, each alone.
	great, _ := next(fireworkGreatShell, 0.5, 0.4, 0.37)
	great.climbs = 2.4
	fire(fireworkGreat, great)
	great, _ = next(fireworkWillow, 0.5, 0.36, 0.4)
	great.climbs = 2.4
	fire(fireworkGreat+6, great)
	// The finale: willows ever closer on one another, with color among them, and
	// five at once to end with.
	n = many(11)
	for i := range n {
		on := float64(i) / float64(n)
		_, across := math.Modf(0.1 + 0.618*float64(i))
		shell, _ := next(fireworkWillow, 0.08+0.84*across, 0, 0.24)
		shell.glow = 0.4
		opens := fireworkFinale + (fireworkLast-fireworkFinale-1)*math.Sqrt(on)
		fire(opens, shell)
		shell, _ = next(fireworkPeony, 0.92-0.84*across, 0, 0.12)
		shell.y += 0.18 * float64(now.sheet.H)
		shell.glow = 0.4
		fire(opens+0.6, shell)
	}
	for i := range 5 {
		away := math.Abs(float64(i) - 2)
		shell, _ := next(fireworkWillow, 0.1+0.2*float64(i), 0.26+0.05*away, 0.32-0.02*away)
		shell.glow = 0.4
		fire(fireworkLast+0.12*away, shell)
	}
}

// fireworkShell is one shell: where it opens, how wide, and in what colors.
type fireworkShell struct {
	kind fireworkKind
	// x and y are where it opens, from is where it leaves the ground, foot.
	x, y, from, foot float64
	size             float64
	// climbs is how many seconds it climbs, and glow how much of its light the
	// sky takes on: less where many open together, for it not to flicker.
	climbs, glow float64
	outer, inner [3]float32
	seed         int
}

// fireworkShell makes shell seed, across the window and up from its top as
// shares of it and of a size as a share of its height, its own when 0. It also
// returns the shell's own noise.
func (now sceneMoment) fireworkShell(seed int, kind fireworkKind, across, up, size float64, tints [4]s.Color) (fireworkShell, func(k int) float64) {
	seed += now.choice.seed
	noise := func(k int) float64 { return rainNoise(seed, 320+k) }
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	if up == 0 {
		up = 0.18 + 0.24*noise(1)
	}
	if size == 0 {
		size = 0.16 + 0.1*noise(3)
	}
	shell := fireworkShell{kind: kind, seed: seed, foot: float64(now.sheet.Y) + h, climbs: 1.7, glow: 1}
	shell.x = float64(now.sheet.X) + w*across
	shell.y = float64(now.sheet.Y) + h*up
	shell.from = shell.x + (noise(2)-0.5)*w*0.08
	shell.size = size * min(h, w*0.8)
	pick := int(4 * noise(4))
	shell.outer = tintParts(tints[pick])
	shell.inner = tintParts(tints[(pick+1+int(3*noise(5)))%4])
	if kind == fireworkWillow || kind == fireworkComet {
		shell.outer, shell.inner = tintParts(tints[0]), tintParts(tints[0])
	}
	return shell, noise
}

func tintParts(c s.Color) [3]float32 {
	return [3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
}

func mixParts(a, b [3]float32, share float64) [3]float32 {
	t := float32(min(max(share, 0), 1))
	for i := range a {
		a[i] += (b[i] - a[i]) * t
	}
	return a
}

// light adds the shell's light, at seconds after it left the ground.
func (f fireworkShell) light(sparks []fireworkSpark, at float64) []fireworkSpark {
	if at < f.climbs {
		return f.climb(sparks, at/f.climbs)
	}
	if f.kind == fireworkComet {
		return sparks
	}
	at -= f.climbs
	// The sky about it lights up softly and dies down again.
	if glow := f.glow * math.Min(at/0.25, 1) * math.Exp(-1.1*at); glow > 0.02 {
		sparks = append(sparks, fireworkSpark{bx: float32(f.x), by: float32(f.y), width: float32(2.3 * f.size), head: float32(0.13 * glow), color: f.outer, glow: true})
	}
	switch f.kind {
	case fireworkChrysanthemum:
		sparks = f.flower(sparks, at, fireworkFlower{stars: 110, size: f.size, life: 3.1, trail: 0.42, width: 1.15, from: f.inner, to: f.outer})
		return f.flower(sparks, at, fireworkFlower{stars: 34, size: 0.45 * f.size, life: 2.4, trail: 0.3, width: 1, from: f.outer, to: f.outer, seed: 1})
	case fireworkPeony:
		sparks = f.flower(sparks, at, fireworkFlower{stars: 120, size: f.size, life: 2.7, trail: 0.07, width: 1.6, from: f.outer, to: f.outer})
		return f.flower(sparks, at, fireworkFlower{stars: 44, size: 0.5 * f.size, life: 2.4, trail: 0.07, width: 1.5, from: f.inner, to: f.inner, seed: 1})
	case fireworkGreatShell:
		sparks = f.flower(sparks, at, fireworkFlower{stars: 190, size: f.size, life: 4.6, trail: 0.6, width: 1.3, from: f.inner, to: f.outer})
		sparks = f.flower(sparks, at, fireworkFlower{stars: 80, size: 0.6 * f.size, life: 3.8, trail: 0.3, width: 1.3, from: f.outer, to: f.inner, seed: 1})
		return f.flower(sparks, at, fireworkFlower{stars: 36, size: 0.3 * f.size, life: 3.2, trail: 0.12, width: 1.5, from: f.outer, to: f.outer, seed: 2})
	case fireworkWillow:
		// The wider it is, the more it takes to fill it.
		stars := int(min(max(90, 0.42*f.size), 150))
		return f.flower(sparks, at, fireworkFlower{stars: stars, size: f.size, life: 5, trail: 1.25, width: 1, from: f.outer, to: f.outer})
	}
	const flowers = 15
	for i := range flowers {
		// They lie spread over the round of the shell, and open one by one.
		sin, cos := math.Sincos(float64(i) * 2.399963)
		away := f.size * math.Sqrt((float64(i)+0.5)/flowers)
		small := f
		small.x, small.y = f.x+away*cos, f.y+away*sin
		color := f.outer
		if i%2 == 1 {
			color = f.inner
		}
		sparks = small.flower(sparks, at-0.35-0.9*rainNoise(f.seed, 360+i),
			fireworkFlower{stars: 20, size: f.size * 0.3, life: 1.7, trail: 0.12, width: 1.15, from: color, to: color, seed: 2 + i})
	}
	return sparks
}

// climb adds the shell on its way up, gone of the way there.
func (f fireworkShell) climb(sparks []fireworkSpark, gone float64) []fireworkSpark {
	const pieces = 5
	tail, width := 0.2, float32(1.1)
	if f.kind == fireworkComet {
		tail, width = 0.5, 1.6
	}
	place := func(gone float64) (x, y float32) {
		gone = max(gone, 0)
		up := gone * (2 - gone)
		return float32(f.from + (f.x-f.from)*up + 1.6*math.Sin(9*gone+float64(f.seed))*(1-gone)), float32(f.foot + (f.y-f.foot)*up)
	}
	bright := 0.7 * min(1, 5*(1-gone))
	x, y := place(gone - tail)
	for i := range pieces {
		nx, ny := place(gone - tail*(1-float64(i+1)/pieces))
		sparks = append(sparks, fireworkSpark{ax: x, ay: y, bx: nx, by: ny, width: width, color: mixParts([3]float32{1, 0.82, 0.55}, f.outer, 0.3),
			tail: trailLight(bright, i, pieces), head: trailLight(bright, i+1, pieces), tip: i == pieces-1})
		x, y = nx, ny
	}
	return sparks
}

// trailLight is how bright a trail is after piece i of all of them.
func trailLight(bright float64, i, pieces int) float32 {
	on := float64(i) / float64(pieces)
	return float32(bright * on * on)
}

// fireworkFlower is one round of stars that fly apart.
type fireworkFlower struct {
	stars int
	// size is how far they get, and life how many seconds they burn.
	size, life float64
	// trail is how many seconds of a star's way still glow behind it.
	trail, width float64
	from, to     [3]float32
	seed         int
}

// flower adds the stars of one round, at seconds after it opened.
func (f fireworkShell) flower(sparks []fireworkSpark, at float64, round fireworkFlower) []fireworkSpark {
	if at <= 0 || at >= round.life*1.1 {
		return sparks
	}
	// The air soon stops a star, and it sinks from there.
	const drag = 2.4
	gone := func(at float64) (out, down float64) {
		out = 1 - math.Exp(-drag*at)
		return out, fireworkSink * (at - out/drag)
	}
	pieces := 1
	if round.trail > 0.2 {
		pieces = 3
	}
	if round.trail > 1 {
		pieces = 6
	}
	var outs, downs [7]float64
	began := max(at-round.trail, 0)
	for i := range pieces + 1 {
		outs[i], downs[i] = gone(began + (at-began)*float64(i)/float64(pieces))
	}
	seed := f.seed*31 + round.seed
	turned := 2 * math.Pi * rainNoise(seed, 340)
	lean := 0.9 * (rainNoise(seed, 341) - 0.5)
	leanSin, leanCos := math.Sincos(lean)
	for i := range round.stars {
		noise := func(k int) float64 { return rainNoise(seed*257+i, 342+k) }
		life := round.life * (0.85 + 0.25*noise(0))
		left := 1 - at/life
		if left <= 0 {
			continue
		}
		// Evenly over a ball, turned a little toward the eye.
		z := 1 - 2*(float64(i)+0.5)/float64(round.stars)
		sin, cos := math.Sincos(turned + 2.399963*float64(i) + 0.25*noise(1))
		flat := math.Sqrt(1 - z*z)
		dx, dy := flat*cos, z*leanCos+flat*sin*leanSin
		reach := round.size * (0.94 + 0.1*noise(2))
		bright := min(1, left*2.6) * min(1, at/0.08)
		if left < 0.45 {
			// It glimmers as it goes out.
			bright *= 0.72 + 0.28*math.Sin(at*(9+5*noise(3))+2*math.Pi*noise(4))
		}
		color := mixParts(round.from, round.to, (at/life-0.25)*4)
		color = mixParts(color, [3]float32{1, 1, 1}, 0.75*math.Exp(-4*at))
		x, y := float32(f.x+dx*reach*outs[0]), float32(f.y+dy*reach*outs[0]+downs[0])
		for k := range pieces {
			nx, ny := float32(f.x+dx*reach*outs[k+1]), float32(f.y+dy*reach*outs[k+1]+downs[k+1])
			if head := trailLight(bright, k+1, pieces); head > fireworkFaint {
				sparks = append(sparks, fireworkSpark{ax: x, ay: y, bx: nx, by: ny, width: float32(round.width), color: color,
					tail: trailLight(bright, k, pieces), head: head, tip: k == pieces-1})
			}
			x, y = nx, ny
		}
	}
	return sparks
}

package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The fireworks are those of a summer night's festival, seen from across the
// river: a shell climbs, opens slowly into a flower, and its stars sink and go
// out before the next few follow. There is time to look at each. Every star is
// where its shell, its number and the time put it, so nothing is kept between
// pictures.

const (
	// fireworkEvery is the least time between two shells of one series, which
	// is longer than any of them lasts.
	fireworkEvery = 9.0
	// fireworkClimb is how long a shell climbs.
	fireworkClimb = 1.7
	// fireworkSeries is how many series run side by side.
	fireworkSeries = 5
	// fireworkBegins is where in the show the effect's clock starts: with
	// flowers in the sky, for when it stands still.
	fireworkBegins = 361.6
	// fireworkSink is how fast a burnt-out star falls, in DIPs a second.
	fireworkSink = 34.0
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
	p.Clip(r, panelRadius(p, r, now.sheet), func() {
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

// layOutFireworks adds the light of every shell in the sky to sparks.
func (now sceneMoment) layOutFireworks(sparks []fireworkSpark, tints [4]s.Color) []fireworkSpark {
	seconds := fireworkBegins + now.seconds*now.choice.speed
	for series := range max(int(math.Round(fireworkSeries*now.choice.amount)), 1) {
		// Each series keeps a time of its own, so that shells come now alone
		// and now together.
		every := fireworkEvery + 5*rainNoise(series, 300)
		at := seconds + every*rainNoise(series, 301)
		turn := int(at / every)
		at -= float64(turn) * every
		shell := now.fireworkShell(series, turn, tints)
		if at -= rainNoise(series, 302+7*turn) * (every - fireworkEvery); at > 0 {
			sparks = shell.light(sparks, at)
		}
	}
	return sparks
}

// fireworkShell is one shell: where it opens, how wide, and in what colors.
type fireworkShell struct {
	kind fireworkKind
	// x and y are where it opens, from is where it leaves the ground, foot.
	x, y, from, foot float64
	size             float64
	outer, inner     [3]float32
	seed             int
}

func (now sceneMoment) fireworkShell(series, turn int, tints [4]s.Color) fireworkShell {
	seed := series*1009 + turn
	noise := func(k int) float64 { return rainNoise(seed, 320+k) }
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	shell := fireworkShell{seed: seed, foot: float64(now.sheet.Y) + h}
	// The series take the sky in turns from one side to the other.
	_, across := math.Modf(0.2 + 0.618*float64(series) + 0.382*float64(turn) + 0.2*noise(0))
	shell.x = float64(now.sheet.X) + w*(0.1+0.8*across)
	shell.y = float64(now.sheet.Y) + h*(0.18+0.27*noise(1))
	shell.from = shell.x + (noise(2)-0.5)*w*0.08
	shell.size = (0.16 + 0.1*noise(3)) * min(h, w*0.8)
	pick := int(4 * noise(4))
	shell.outer = tintParts(tints[pick])
	shell.inner = tintParts(tints[(pick+1+int(3*noise(5)))%4])
	switch chance := noise(6); {
	case chance < 0.36:
		shell.kind = fireworkChrysanthemum
	case chance < 0.62:
		shell.kind = fireworkPeony
	case chance < 0.84:
		shell.kind, shell.outer, shell.inner = fireworkWillow, tintParts(tints[0]), tintParts(tints[0])
		shell.size *= 1.15
	default:
		shell.kind = fireworkThousand
	}
	return shell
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
	if at < fireworkClimb {
		return f.climb(sparks, at/fireworkClimb)
	}
	at -= fireworkClimb
	// The sky about it lights up softly and dies down again.
	if glow := math.Min(at/0.25, 1) * math.Exp(-1.1*at); glow > 0.02 {
		sparks = append(sparks, fireworkSpark{bx: float32(f.x), by: float32(f.y), width: float32(2.3 * f.size), head: float32(0.13 * glow), color: f.outer, glow: true})
	}
	switch f.kind {
	case fireworkChrysanthemum:
		sparks = f.flower(sparks, at, fireworkFlower{stars: 110, size: f.size, life: 3.1, trail: 0.42, width: 1.15, from: f.inner, to: f.outer})
		return f.flower(sparks, at, fireworkFlower{stars: 34, size: 0.45 * f.size, life: 2.4, trail: 0.3, width: 1, from: f.outer, to: f.outer, seed: 1})
	case fireworkPeony:
		sparks = f.flower(sparks, at, fireworkFlower{stars: 120, size: f.size, life: 2.7, trail: 0.07, width: 1.6, from: f.outer, to: f.outer})
		return f.flower(sparks, at, fireworkFlower{stars: 44, size: 0.5 * f.size, life: 2.4, trail: 0.07, width: 1.5, from: f.inner, to: f.inner, seed: 1})
	case fireworkWillow:
		return f.flower(sparks, at, fireworkFlower{stars: 90, size: f.size, life: 5, trail: 1.25, width: 1, from: f.outer, to: f.outer})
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
	const pieces, tail = 5, 0.2
	place := func(gone float64) (x, y float32) {
		gone = max(gone, 0)
		up := gone * (2 - gone)
		return float32(f.from + (f.x-f.from)*up + 1.6*math.Sin(9*gone+float64(f.seed))*(1-gone)), float32(f.foot + (f.y-f.foot)*up)
	}
	bright := 0.7 * min(1, 5*(1-gone))
	x, y := place(gone - tail)
	for i := range pieces {
		nx, ny := place(gone - tail*(1-float64(i+1)/pieces))
		sparks = append(sparks, fireworkSpark{ax: x, ay: y, bx: nx, by: ny, width: 1.1, color: mixParts([3]float32{1, 0.82, 0.55}, f.outer, 0.3),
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
			sparks = append(sparks, fireworkSpark{ax: x, ay: y, bx: nx, by: ny, width: float32(round.width), color: color,
				tail: trailLight(bright, k, pieces), head: trailLight(bright, k+1, pieces), tip: k == pieces-1})
			x, y = nx, ny
		}
	}
	return sparks
}

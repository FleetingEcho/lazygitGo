package app

import (
	"math"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// What lives on the beach: a crab that now and then walks by, a hermit crab, and gulls over
// the sea. Each has its place in meters on the same sand and under the same sky as the picture,
// so it turns and shrinks with the view. Where it is follows from the moment alone. Each is
// painted over the picture in a rectangle just large enough, and costs nothing while it is away.

// beachPoint is a place: meters to the right, up from the sand and ahead of where one stands,
// for one who looks along a turn of 0.
type beachPoint struct{ x, y, z float64 }

// beachBeing is one of them at a moment.
type beachBeing struct {
	kind beachKind
	at   beachPoint
	// heading is which way it faces, as beachView.turn, and size is that of one of its units.
	heading, size float64
	// step is how far on its legs or wings are, and out how far it is out of its shell, or how
	// far the wings are raised, or for a crab the side it goes to, -1 to 1.
	step, out float64
	// shown is how much of it there is, less than 1 as water comes over it.
	shown float64
}

type beachKind int

const (
	beachGull beachKind = iota
	beachCrab
	beachHermit
)

// beachReaches is how far each kind reaches from its middle, in its own units, and how high
// over its feet that is.
var beachReaches = [...]struct{ round, middle float64 }{beachGull: {1.35, 0}, beachCrab: {2.9, 0.5}, beachHermit: {2.3, 0.75}}

func smoothly(from, to, v float64) float64 {
	t := min(max((v-from)/(to-from), 0), 1)
	return t * t * (3 - 2*t)
}

// beachChance is a number from 0 to 1 that stands for turn and salt.
func beachChance(turn, salt int) float64 {
	_, v := math.Modf(math.Abs(math.Sin(float64(turn)*12.9898+float64(salt)*78.233)) * 43758.5453)
	return v
}

// --- the sea, as far as the animals have to know it: see beachSea ---

// beachStrong is how large wave number id is, as the shader has it.
func beachStrong(id int, waves float64) float64 {
	_, part := math.Modf(float64(id) * beachGolden)
	return (0.75 + 0.5*part) * waves
}

// beachWave is when the last wave came to the shore there, in seconds ago, and its number.
func beachWave(seconds, along float64) (age float64, id int) {
	beat := seconds/beachPeriod + 0.10*math.Sin(along*0.19) + 0.05*math.Sin(along*0.47+1.7)
	turn := math.Floor(beat)
	return (beat - turn) * beachPeriod, int(turn)
}

// beachRun is how a wave of the number runs up the sand: for how many seconds up, how far at
// most and how many back.
func beachRun(id int, along, waves float64) (up, top, back float64) {
	const slows, pulls = 9.81*0.08 + 0.16, 9.81*0.08 - 0.16
	number := float64((id%997 + 997) % 997)
	here := 1 + 0.20*math.Sin(along*0.8+number*1.9) + 0.1*math.Sin(along*2.1+number) + 0.175
	v := 1.75 * math.Sqrt(beachStrong(int(number), waves)*here)
	up = v / slows
	top = 0.5 * v * up
	return up, top, math.Sqrt(2 * top / pulls)
}

// beachWater is how far up the sand water may stand at the moment, never less than it does.
func beachWater(seconds, along, waves float64) float64 {
	age, id := beachWave(seconds, along)
	far := 0.0
	for k := range 2 {
		since := age + float64(k)*beachPeriod
		up, top, back := beachRun(id-k, along, waves)
		switch {
		case since < up:
			far = max(far, top*(1-(1-since/up)*(1-since/up)))
		case since < up+back:
			far = max(far, top*(1-(since-up)*(since-up)/(back*back)))
		}
	}
	return far + 0.1
}

// beachDry is how far up the sand a crab keeps: near the water, and ahead of each wave.
// steps is how far its legs are on from going up and down with them, in whole rounds for
// each wave, so that one that is over can be left out.
func beachDry(seconds, along, waves float64) (dry, steps float64) {
	age, id := beachWave(seconds, along)
	far := 0.0
	for k := -1; k < 2; k++ {
		since := age + float64(k)*beachPeriod
		up, top, back := beachRun(id-k, along, waves)
		flees, returns := smoothly(-1.4, 0.4*up, since), smoothly(up+0.6, up+back+1.2, since)
		far = max(far, (top+0.45)*flees*(1-returns))
		steps += 2 * math.Pi * (8*flees + 8*returns)
	}
	return math.Hypot(far, 0.75), steps
}

// beachGround is the place so far up the sand and so far along the shore.
func beachGround(view beachView, up, along float64) beachPoint {
	const outX, outZ = 0.75, 0.661
	out := float64(view.away) - up - 0.45*math.Sin(along*0.22+0.6) - 0.16*math.Sin(along*0.7)
	return beachPoint{outX*out - outZ*along, 0, outZ*out + outX*along}
}

// seen is where on the picture a place is: to the right of its middle and up from the horizon,
// in heights of the picture, and how far ahead.
func (view beachView) seen(at beachPoint) (x, h, ahead float64) {
	sin, cos := math.Sincos(float64(view.turn))
	ahead = at.x*sin + at.z*cos
	if ahead < 0.1 {
		return 0, 0, ahead
	}
	return beachLens * (at.x*cos - at.z*sin) / ahead, beachLens * (at.y - float64(view.eye)) / ahead, ahead
}

const beachLens = 0.9

// beachGolden spreads the sizes of the waves. The shader counts on it too.
const beachGolden = 0.61803399

// beachStretch is the part of the line so far up the sand that the picture shows: from where
// one comes in, to where one goes out, or turns as it would become too small.
func (of beachMoment) beachStretch(up float64) (from, to float64, turns, ok bool) {
	half := 0.5*float64(of.w)/float64(max(of.h, 1)) + 0.04
	nearest := math.Inf(1)
	for a := -30.0; a <= 30; a += 0.15 {
		if x, h, ahead := of.view.seen(beachGround(of.view, up, a)); ahead > 0.1 && math.Abs(x) < half && h > -float64(of.view.horizon)-0.04 {
			nearest = min(nearest, ahead)
		}
	}
	farthest := max(8, nearest*1.7)
	shown := func(a float64) bool {
		x, h, ahead := of.view.seen(beachGround(of.view, up, a))
		return ahead > 0.1 && ahead < farthest && math.Abs(x) < half && h > -float64(of.view.horizon)-0.04
	}
	begin, length := 0.0, 0.0
	for a := -30.0; a <= 30; a += 0.15 {
		start := a
		for a <= 30 && shown(a) {
			a += 0.15
		}
		if a-start > length {
			begin, length = start, a-start
		}
	}
	if length < 0.6 {
		return 0, 0, false, false
	}
	from, to = begin, begin+length
	tooFar := func(a float64) bool {
		_, _, ahead := of.view.seen(beachGround(of.view, up, a))
		return ahead >= farthest-0.3
	}
	switch first, last := tooFar(from), tooFar(to); {
	case first && last:
		return 0, 0, false, false
	case first:
		return to, from, true, true
	case last:
		return from, to, true, true
	}
	return from, to, false, true
}

// walk is how far along the shore one is after so many seconds on its way through a stretch,
// at so many meters a second, and whether it is still on it.
func beachWalk(from, to, pace, after float64, turns bool) (along, way float64, on bool) {
	length := math.Abs(to - from)
	way = after * pace
	whole := length
	if turns {
		whole *= 2
	}
	if way < 0 || way > whole {
		return 0, 0, false
	}
	gone := way
	if gone > length {
		gone = 2*length - gone
	}
	return from + math.Copysign(gone, to-from), way, true
}

// goesAndStops is time that runs in fits: it stands still once every so many seconds.
func goesAndStops(after, every float64) float64 {
	return after - math.Sin(2*math.Pi*after/every)*every/(2*math.Pi)
}

// How far on the legs are for each meter, 2π being a round: half of one is a stride.
const beachCrabSteps, beachHermitSteps = 38.0, 62.0

// Every so many seconds one may come by.
const beachCrabEvery, beachHermitEvery, beachGullsEvery = 90.0, 240.0, 70.0

func (of beachMoment) crab() (beachBeing, bool) {
	turn := int(of.seconds / beachCrabEvery)
	after := of.seconds - float64(turn)*beachCrabEvery - 10 - 12*beachChance(turn, 1)
	if after < 0 {
		return beachBeing{}, false
	}
	from, to, turns, ok := of.beachStretch(1.6 * math.Sqrt(of.waves))
	if !ok {
		return beachBeing{}, false
	}
	if !turns && beachChance(turn, 2) < 0.5 {
		from, to = to, from
	}
	along, way, on := beachWalk(from, to, 0.34, goesAndStops(after, 5.5), turns)
	if !on {
		return beachBeing{}, false
	}
	up, steps := beachDry(of.seconds, along, of.waves)
	// It faces the sea, or the land, and walks to its side.
	heading, side := 48.6*math.Pi/180, -1.0
	if beachChance(turn, 3) < 0.35 {
		heading, side = heading+math.Pi, 1
	}
	// Its legs go on as far as it does, or it would seem to slide, and lift on the way to the
	// side it goes to, which changes where it turns back.
	side *= min(max((math.Abs(to-from)-way)/0.04, -1), 1)
	if to < from {
		side = -side
	}
	return beachBeing{kind: beachCrab, at: beachGround(of.view, up, along), heading: heading + 0.25*math.Sin(way*1.3), size: 0.066,
		step: way*beachCrabSteps + steps, out: side, shown: smoothly(-0.02, 0.1, up-beachWater(of.seconds, along, of.waves))}, true
}

func (of beachMoment) hermit() (beachBeing, bool) {
	turn := int(of.seconds / beachHermitEvery)
	after := of.seconds - float64(turn)*beachHermitEvery - 48 - 20*beachChance(turn, 4)
	if after < 0 {
		return beachBeing{}, false
	}
	// It is too slow to run from a wave, and keeps above them.
	dry := min(2.9*of.waves, float64(of.view.away)-1.1)
	from, to, turns, ok := of.beachStretch(dry)
	if !ok {
		return beachBeing{}, false
	}
	const stops = 17.0
	along, way, on := beachWalk(from, to, 0.11, goesAndStops(after, stops), turns)
	if !on {
		return beachBeing{}, false
	}
	// It hides while it stands, and looks out again before it goes on.
	_, part := math.Modf(after / stops)
	still := min(part, 1-part) * stops
	out := smoothly(0.9, 2.2, still)
	up := dry + 0.15*math.Sin(way*1.9)
	if water := beachWater(of.seconds, along, of.waves); water > up-0.5 {
		out *= smoothly(0, 0.5, up-water)
	}
	at, next := beachGround(of.view, up, along), beachGround(of.view, dry+0.15*math.Sin((way+0.05)*1.9), along+math.Copysign(0.05, to-from))
	heading := math.Atan2(next.x-at.x, next.z-at.z)
	if length := math.Abs(to - from); turns {
		// It takes its time to turn round.
		heading += math.Pi * smoothly(length-0.12, length+0.12, way)
	}
	return beachBeing{kind: beachHermit, at: at, heading: heading, size: 0.062, step: way * beachHermitSteps, out: out,
		shown: smoothly(-0.02, 0.1, up-beachWater(of.seconds, along, of.waves))}, true
}

// gulls are those of one flight, which passes along the shore far over the sea.
func (of beachMoment) gulls() []beachBeing {
	const lasts = 56.0
	turn := int(of.seconds / beachGullsEvery)
	after := of.seconds - float64(turn)*beachGullsEvery
	if after > lasts {
		return nil
	}
	way := 1.0
	if beachChance(turn, 5) < 0.5 {
		way = -1
	}
	out, up := 30+26*beachChance(turn, 6), 8+5*beachChance(turn, 7)
	var flight []beachBeing
	for i := range 3 + int(3*beachChance(turn, 8)) {
		own := func(salt int) float64 { return beachChance(turn*7+i, 10+salt) }
		t := after + 40*own(1)
		place := func(t float64) beachPoint {
			along := way * ((after-lasts/2)*6.5 - float64(i)*4.5 - 5*own(2) + 1.6*math.Sin(t*0.31))
			far := out + 9*own(3) + 2.5*math.Sin(t*0.23+6*own(4))
			return beachPoint{0.75*far - 0.661*along, up + 4*own(5) + 0.9*math.Sin(t*0.4+6*own(6)), 0.661*far + 0.75*along}
		}
		at := place(t)
		after += 0.05
		next := place(t + 0.05)
		after -= 0.05
		// A few beats, and then it glides.
		_, part := math.Modf(t / (7 + 4*own(7)))
		beats := smoothly(0.02, 0.10, part) * (1 - smoothly(0.30, 0.40, part))
		flight = append(flight, beachBeing{kind: beachGull, at: at, heading: math.Atan2(next.x-at.x, next.z-at.z), size: 1.15,
			step: 0, out: 0.16 + 0.05*math.Sin(t*0.9) + beats*0.55*math.Sin(t*2*math.Pi*2.1), shown: 1})
	}
	return flight
}

// beings are all that are about at the moment, the farthest first.
func (of beachMoment) beings() []beachBeing {
	found := of.gulls()
	if one, ok := of.hermit(); ok {
		found = append(found, one)
	}
	if one, ok := of.crab(); ok {
		found = append(found, one)
	}
	return found
}

// box is the part of the picture the being may show in, false where that is none.
func (one beachBeing) box(of beachMoment) (ui.Rect, bool) {
	reach := beachReaches[one.kind]
	middle := one.at
	middle.y += reach.middle * one.size
	x, h, ahead := of.view.seen(middle)
	round := reach.round * one.size
	if one.shown <= 0 || ahead < 2*round {
		return ui.Rect{}, false
	}
	tall, wide := float64(of.h), float64(of.w)
	half := (beachLens*round/(ahead-round)*1.15)*tall*math.Hypot(1, x/beachLens) + 2
	left, top := math.Floor(0.5*wide+x*tall-half), math.Floor((1-float64(of.view.horizon)-h)*tall-half)
	right, bottom := math.Ceil(left+2*half), math.Ceil(top+2*half)
	left, top, right, bottom = max(left, 0), max(top, 0), min(right, wide), min(bottom, tall)
	if right <= left || bottom <= top {
		return ui.Rect{}, false
	}
	return ui.Rect{X: float32(left), Y: float32(top), W: float32(right - left), H: float32(bottom - top)}, true
}

// paintBeachLife paints the animals over the picture.
func paintBeachLife(p *ui.Painter, of beachMoment) {
	for _, one := range of.beings() {
		box, ok := one.box(of)
		if !ok {
			continue
		}
		beachLife[one.kind]().Draw(p, box, shader.Options{Uniforms: map[string]any{
			"View": of.values()["View"], "Sheet": []float32{float32(of.w), float32(of.h)}, "Corner": []float32{box.X, box.Y},
			"At":      []float32{float32(one.at.x), float32(one.at.y), float32(one.at.z), float32(one.size)},
			"Heading": float32(one.heading), "Step": float32(math.Mod(one.step, 2*math.Pi*1000)), "Out": float32(one.out), "Shown": float32(one.shown),
		}})
	}
}

// beachFigure is a shader of a figure: shape is how far a place is from it, in units of its
// own, x to its right, y up and z ahead, and color is what it looks like there.
func beachFigure(round, middle, onSand string, shape string) func() *shader.Shader {
	return sync.OnceValue(func() *shader.Shader {
		return shader.MustCompile(`package main

var View vec4
var Sheet vec2
var Corner vec2
var At vec4
var Heading float
var Step float
var Out float
var Shown float

const Lens = 0.9
const Round = ` + round + `
const Middle = ` + middle + `
const OnSand = ` + onSand + `

func ball(p, r vec3) float {
	k := length(p / r)
	return k * (k - 1) / max(length(p/(r*r)), 0.0001)
}

func rod(p, a, b vec3, ra, rb float) float {
	ab := b - a
	h := clamp(dot(p-a, ab)/dot(ab, ab), 0, 1)
	return length(p-a-ab*h) - mix(ra, rb, h)
}

func join(a, b, k float) float {
	h := clamp(0.5+0.5*(b-a)/k, 0, 1)
	return mix(b, a, h) - k*h*(1-h)
}
` + shape + `
func own(v vec3) vec3 {
	c := cos(Heading)
	s := sin(Heading)
	return vec3(v.x*c-v.z*s, v.y, v.x*s+v.z*c)
}

func look(pos vec2) vec4 {
	x := (pos.x - 0.5*Sheet.x) / Sheet.y
	h := 1 - pos.y/Sheet.y - View.y
	cy := cos(View.x)
	sy := sin(View.x)
	rd := own(normalize(vec3(x/Lens*cy+sy, h/Lens, cy-x/Lens*sy)))
	ro := own(vec3(-At.x, View.z-At.y, -At.z)) / At.w
	sun := own(normalize(vec3(-0.45, 0.8, 0.35)))
	to := vec3(0, Middle, 0) - ro
	along := dot(to, rd)
	away := dot(to, to) - along*along
	if away > Round*Round {
		return vec4(0)
	}
	half := sqrt(Round*Round - away)
	t := along - half
	last := along + half
	ground := last + 1
	if OnSand > 0 && rd.y < 0 {
		ground = -ro.y / rd.y
	}
	end := min(last, ground)
	hit := false
	for i := 0; i < 44; i++ {
		if !hit && t < end {
			d := shape(ro + rd*t)
			if d < 0.006 {
				hit = true
			} else {
				t += d * 0.85
			}
		}
	}
	if hit {
		p := ro + rd*t
		e := 0.012
		n := normalize(vec3(shape(p+vec3(e, 0, 0))-shape(p-vec3(e, 0, 0)), shape(p+vec3(0, e, 0))-shape(p-vec3(0, e, 0)), shape(p+vec3(0, 0, e))-shape(p-vec3(0, 0, e))))
		lit := max(dot(n, sun), 0)
		// Less where it lies in its own shadow.
		lit *= smoothstep(-0.02, 0.10, shape(p+sun*0.22)) * 0.7 + 0.3
		glow := 0.5 + 0.5*n.y
		c := color(p, n) * (vec3(1.0, 0.95, 0.86)*lit*0.85 + mix(under(), vec3(0.50, 0.54, 0.60), glow)*0.9)
		c += vec3(1, 0.97, 0.9) * pow(max(dot(reflect(rd, n), sun), 0), 40) * Shine
		return vec4(clamp(c, 0, 1), 1)
	}
	if ground < last+Round*2 {
		// Its shadow on the sand.
		p := ro + rd*ground
		dark := 1.0
		s := 0.05
		for i := 0; i < 12; i++ {
			d := shape(p + sun*s)
			dark = min(dark, 0.5+5*d/(s+0.4))
			s += clamp(d, 0.06, 0.35)
		}
		rim := smoothstep(Round, Round*0.8, length(p-vec3(0, Middle, 0)))
		a := (1 - clamp(dark, 0, 1)) * 0.50 * rim
		return vec4(vec3(0.24, 0.16, 0.10)*a, a)
	}
	return vec4(0)
}

func Fragment(dst vec4, pos vec2) vec4 {
	sum := vec4(0)
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			sum += look(Corner + pos + (vec2(float(x), float(y))-0.5)*0.5)
		}
	}
	return sum * 0.25 * Shown
}
`)
	})
}

var beachLife = [...]func() *shader.Shader{
	beachGull: beachFigure("1.35", "0.0", "0.0", `
const Shine = 0.0

// under is the light from below, which the sea throws up at it.
func under() vec3 {
	return vec3(0.74, 0.78, 0.82)
}

func shape(p vec3) float {
	x := abs(p.x)
	d := ball(p-vec3(0, -0.01, 0), vec3(0.095, 0.085, 0.34))
	d = join(d, length(p-vec3(0, 0.03, 0.34))-0.066, 0.06)
	d = min(d, rod(p, vec3(0, 0.02, 0.39), vec3(0, 0.0, 0.49), 0.022, 0.008))
	d = join(d, ball(p-vec3(0, 0.0, -0.40), vec3(0.085+0.2*clamp(-p.z-0.36, 0, 0.2), 0.02, 0.17)), 0.05)
	// The arm goes up and a little ahead, and the hand is bent down and back from it.
	a := Out
	b := Out*0.55 - 0.16
	m := vec2(x, p.y-0.03)
	bend := vec2(0.06+0.46*cos(a), 0.46*sin(a))
	h := clamp(dot(m, vec2(cos(a), sin(a)))/0.5, 0, 1)
	q := m - vec2(cos(a), sin(a))*0.5*h
	mid := mix(0.05, 0.13, h)
	wide := mix(0.15, 0.115, h)
	arm := length(vec3(q.x, max(abs(q.y)-0.008, 0), max(abs(p.z-mid)-wide, 0))) - 0.010
	m -= bend
	dir := vec2(cos(b), sin(b))
	h = clamp(dot(m, dir)/0.66, 0, 1)
	q = m - dir*0.66*h
	mid = mix(0.13, -0.16, h*h*0.6+h*0.4)
	wide = mix(0.115, 0.012, h*h)
	hand := length(vec3(q.x, max(abs(q.y)-0.006, 0), max(abs(p.z-mid)-wide, 0))) - 0.009
	return min(d, min(arm, hand))
}

func color(p, n vec3) vec3 {
	c := vec3(0.98)
	x := abs(p.x)
	if x > 0.11 {
		c = mix(vec3(0.95), vec3(0.66, 0.70, 0.76), smoothstep(-0.2, 0.4, n.y))
		c = mix(c, vec3(0.13, 0.13, 0.15), smoothstep(0.90, 0.97, x))
	}
	return mix(c, vec3(0.95, 0.66, 0.16), smoothstep(0.40, 0.42, p.z)*(1-smoothstep(0.04, 0.06, x)))
}
`),
	beachCrab: beachFigure("2.9", "0.5", "1.0", `
const Shine = 0.35

// under is the light from the sand.
func under() vec3 {
	return vec3(0.48, 0.42, 0.34)
}

func limbs(p vec3) float {
	side := 1.0
	if p.x < 0 {
		side = -1
	}
	q := vec3(abs(p.x), p.y, p.z)
	d := 9.0
	for i := 0; i < 4; i++ {
		f := float(i)
		ph := Step*side + f*3.1416 + f*0.5
		if side < 0 {
			ph += 1.3
		}
		lift := max(cos(ph)*Out, 0) // Out is the side it goes to
		z := 0.38 - f*0.27
		foot := vec3(1.90-0.12*abs(f-1.3)+0.52*sin(ph), 0.02+0.46*lift, z*2.5-0.05)
		knee := vec3(1.34+0.26*sin(ph), 0.86+0.30*lift, z*1.8)
		hip := vec3(0.74, 0.50, z)
		d = min(d, rod(q, hip, knee, 0.115, 0.10))
		d = min(d, rod(q, knee, foot, 0.095, 0.025))
	}
	return d
}

func claws(p vec3) float {
	// The right one is the larger.
	big := 1.0
	if p.x < 0 {
		big = 0.78
	}
	q := vec3(abs(p.x), p.y, p.z)
	elbow := vec3(1.18, 0.52, 0.86)
	d := rod(q, vec3(0.66, 0.46, 0.46), elbow, 0.12, 0.15)
	hand := vec3(0.86, 0.50+0.05*sin(Step*0.15), 1.28)
	d = join(d, ball(q-hand, vec3(0.25, 0.21, 0.36)*big), 0.08)
	tip := hand + vec3(-0.22, 0.02, 0.56)*big
	d = min(d, rod(q, hand+vec3(0.10, 0.02, 0.22)*big, tip+vec3(0.10, 0, 0), 0.12*big, 0.03))
	return min(d, rod(q, hand+vec3(-0.14, 0.04, 0.18)*big, tip+vec3(-0.08, 0.03, -0.06), 0.09*big, 0.025))
}

func eyes(p vec3) float {
	return length(vec3(abs(p.x)-0.30, p.y-1.06, p.z-0.62)) - 0.105
}

func shape(p vec3) float {
	b := vec3(p.x*(1+0.16*(0.3-p.z)), p.y-0.56-0.05*sin(Step*2), p.z)
	d := ball(b, vec3(0.98, 0.36, 0.70))
	q := vec3(abs(p.x), p.y, p.z)
	d = min(d, rod(q, vec3(0.27, 0.72, 0.52), vec3(0.30, 1.02, 0.62), 0.06, 0.05))
	return min(min(d, eyes(p)), min(limbs(p), claws(p)))
}

func color(p, n vec3) vec3 {
	if eyes(p) < 0.02 {
		return vec3(0.05, 0.04, 0.05)
	}
	shell := vec3(0.93, 0.36, 0.17)
	pale := vec3(0.99, 0.70, 0.46)
	c := mix(pale, shell, smoothstep(0.30, 0.66, p.y))
	if abs(p.x) < 1 && p.z < 0.75 {
		// Marks on its back
		c *= 1 - 0.20*smoothstep(0.55, 0.9, sin(p.x*7)*sin(p.z*8+1)*0.5+0.5)
	}
	c = mix(c, pale, smoothstep(1.3, 1.9, abs(p.x)))
	return mix(c, vec3(1, 0.90, 0.78), smoothstep(1.50, 1.85, p.z))
}
`),
	beachHermit: beachFigure("2.3", "0.75", "1.0", `
const Shine = 0.25

func under() vec3 {
	return vec3(0.62, 0.55, 0.46)
}

// house is the shell, which leans back: whorls that grow smaller up to its tip.
func house(p vec3) float {
	q := p - vec3(0, 0.70+0.10*Out+0.04*Out*sin(Step*2), -0.15)
	q.x += 0.05 * sin(Step)*Out
	// along its axis, up and back to the side
	ax := normalize(vec3(0.34, 0.50, -0.80))
	h := dot(q, ax)
	r := length(q - ax*h)
	d := 9.0
	d = min(d, length(vec2(r*0.98, h*1.20))-0.72)
	d = join(d, length(vec2(r, (h-0.52)*1.5))-0.50, 0.04)
	d = join(d, length(vec2(r, (h-0.86)*1.6))-0.34, 0.03)
	d = join(d, length(vec2(r, (h-1.10)*1.6))-0.21, 0.03)
	d = join(d, length(vec2(r, (h-1.28)*1.3))-0.11, 0.03)
	return d * 0.8
}

func animal(p vec3) float {
	in := (1 - Out) * 0.95
	q := vec3(abs(p.x), p.y, p.z+in)
	side := 1.0
	if p.x < 0 {
		side = -1
	}
	d := ball(q-vec3(0, 0.40, 0.48), vec3(0.30, 0.24, 0.42))
	for i := 0; i < 2; i++ {
		f := float(i)
		ph := Step + f*3.1416
		if side < 0 {
			ph += 3.1416
		}
		knee := vec3(0.80+0.08*f, 0.62, 0.62-0.42*f+0.20*sin(ph))
		foot := vec3(1.08+0.12*f, 0.03+0.28*max(cos(ph), 0), 0.95-0.72*f+0.40*sin(ph))
		// Drawn in, they fold up beside the body.
		knee = mix(vec3(0.34, 0.42, 0.62), knee, Out)
		foot = mix(vec3(0.24, 0.30, 0.86), foot, Out)
		d = min(d, rod(q, vec3(0.22, 0.42, 0.52-0.15*f), knee, 0.10, 0.085))
		d = min(d, rod(q, knee, foot, 0.085, 0.025))
	}
	big := 1.0
	if p.x > 0 {
		big = 0.72
	}
	hand := vec3(0.36, 0.34, 1.06)
	d = min(d, rod(q, vec3(0.20, 0.38, 0.66), hand, 0.10, 0.12))
	d = min(d, ball(q-hand-vec3(0, 0, 0.10), vec3(0.19, 0.17, 0.27)*big))
	d = min(d, rod(q, hand+vec3(0.05, 0.03, 0.24)*big, hand+vec3(-0.06, 0.02, 0.50)*big, 0.085*big, 0.02))
	d = min(d, rod(q, vec3(0.11, 0.52, 0.80), vec3(0.16, 0.86, 1.00), 0.035, 0.03))
	d = min(d, length(q-vec3(0.16, 0.90, 1.02))-0.06)
	return min(d, rod(q, vec3(0.06, 0.52, 0.84), vec3(0.34, 0.92, 1.62), 0.022, 0.012)) + 0.10*(1-Out)
}

func shape(p vec3) float {
	return min(house(p), animal(p))
}

func color(p, n vec3) vec3 {
	if animal(p) < house(p) {
		q := vec3(abs(p.x), p.y, p.z+(1-Out)*0.95)
		if length(q-vec3(0.16, 0.90, 1.02)) < 0.09 {
			return vec3(0.05)
		}
		c := mix(vec3(0.88, 0.30, 0.16), vec3(0.98, 0.62, 0.40), smoothstep(0.75, 1.2, q.x))
		return mix(c, vec3(0.99, 0.84, 0.72), smoothstep(1.25, 1.5, q.z)*(1-smoothstep(0.5, 0.6, q.y)))
	}
	q := p - vec3(0, 0.80, -0.15)
	ax := normalize(vec3(0.34, 0.50, -0.80))
	h := dot(q, ax)
	u := normalize(cross(ax, vec3(0, 1, 0)))
	v := cross(u, ax)
	turn := atan2(dot(q, v), dot(q, u))
	// Bands that wind up to the tip, with stripes across them
	band := 0.5 + 0.5*sin(h*13+turn)
	c := mix(vec3(0.97, 0.89, 0.76), vec3(0.72, 0.43, 0.27), smoothstep(0.35, 0.8, band)*0.85)
	c = mix(c, vec3(0.50, 0.28, 0.18), 0.35*smoothstep(0.4, 0.9, sin(turn*9+h*5)))
	return c
}
`),
}

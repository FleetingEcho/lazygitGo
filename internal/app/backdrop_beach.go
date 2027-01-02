package app

import (
	"fmt"
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The beach is a shore of sand seen at eye height, with the sea rolling in under a blue sky.
// What the water does follows from the depth, in meters and seconds, see beachSea. The rest,
// foam, light and sand, is laid over that. It is a good deal of work for each pixel, so it is
// done once for a picture, on a canvas that the window and its panels then show.

// beachPixels is how many pixels the canvas has at most. Tests, which have no GPU, make do
// with fewer.
var beachPixels = 1600.0 * 1000

// beachPeriod is how many seconds lie between two waves.
const beachPeriod = 7.0

// beachStart is the moment a beach that stands still shows, and the first of one that moves.
const beachStart = 21.0

// beachView is where one looks from: so many radians to the right of along the shore, the
// horizon so high in the window, the eyes so many meters over the sand and the water so many away.
type beachView struct {
	id, name                 string
	turn, horizon, eye, away float32
}

// beachSeaward is the turn, in degrees, of one who looks straight out to sea.
const beachSeaward = 49.0

// maxBeachAngle is how far to either side of that the user may turn, in degrees.
const maxBeachAngle = 80.0

// How many meters over the sand the user may have the eyes.
const minBeachHeight, maxBeachHeight = 1.0, 10.0

// beachViews are those to choose from, the usual one first.
var beachViews = [...]beachView{
	{"", "Along the shore", 0, 0.53, 1.7, 4.15},
	{"sea", "Facing the sea", beachSeaward * math.Pi / 180, 0.58, 1.7, 5.8},
	{"above", "From higher up", 25 * math.Pi / 180, 0.66, 4, 9},
}

// beachViewOf is the view of the id, the usual one where there is none.
func beachViewOf(id string) beachView {
	for _, view := range beachViews {
		if view.id == id {
			return view
		}
	}
	return beachViews[0]
}

// angle is how many degrees to the right of straight out to sea the view looks.
func (view beachView) angle() float64 {
	return math.Round(float64(view.turn)*180/math.Pi - beachSeaward)
}

// beachView is the view of the user's choice, turned as they have it.
func (tune backdropTune) beachView() beachView {
	view := beachViewOf(tune.Shore)
	if tune.Turn != nil && !math.IsNaN(*tune.Turn) {
		view.turn = float32((beachSeaward + min(max(*tune.Turn, -maxBeachAngle), maxBeachAngle)) * math.Pi / 180)
	}
	if tune.Height != nil && !math.IsNaN(*tune.Height) {
		view = view.at(min(max(*tune.Height, minBeachHeight), maxBeachHeight))
	}
	return view
}

// at is the view from another height. From higher up one stands farther back and looks
// down more, or the shore would slip out at the foot of the picture.
func (view beachView) at(height float64) beachView {
	times := height / float64(view.eye)
	view.eye = float32(height)
	view.away *= float32(math.Pow(times, 0.7))
	view.horizon = float32(min(max(float64(view.horizon)+0.09*math.Log(times), 0.45), 0.78))
	return view
}

func beachHeightText(height float64) string { return fmt.Sprintf("%.1f m", height) }

func beachAngleText(angle float64) string {
	arrow := "↑"
	if angle < 0 {
		arrow = "←"
	} else if angle > 0 {
		arrow = "→"
	}
	return fmt.Sprintf("%s %.0f°", arrow, math.Abs(angle))
}

// The size of the waves the user may choose, as a share of the usual.
const minWaves, maxWaves = 0.5, 1.5

// waves is the user's choice of it, which is the amount of this scene.
func (tune backdropTune) waves() float64 { return normalizeRain(tune.Amount, minWaves, maxWaves) }

const maxShells = 2.5

// shells is the user's choice of how many lie on the sand, as a share of the usual.
func (tune backdropTune) shells() float64 {
	if tune.Shells == nil || math.IsNaN(*tune.Shells) {
		return 1
	}
	return min(max(*tune.Shells, 0), maxShells)
}

const beachNoise = `
func h21(p vec2) float {
	q := fract(vec3(p.x, p.y, p.x) * 0.1031)
	q += dot(q, q.yzx+33.33)
	return fract((q.x + q.y) * q.z)
}

func h22(p vec2) vec2 {
	q := fract(vec3(p.x, p.y, p.x) * vec3(0.1031, 0.1030, 0.0973))
	q += dot(q, q.yzx+33.33)
	return fract((q.xx + q.yz) * q.zy)
}

func noise(p vec2) float {
	i := floor(p)
	f := fract(p)
	f = f * f * f * (f*(f*6-15) + 10)
	return mix(mix(h21(i), h21(i+vec2(1, 0)), f.x), mix(h21(i+vec2(0, 1)), h21(i+vec2(1, 1)), f.x), f.y)
}

func octave(p vec2) vec2 {
	return vec2(1.6*p.x-1.2*p.y, 1.2*p.x+1.6*p.y) + 7.3
}

func fbm3(p vec2) float {
	sum := 0.5 * noise(p)
	p = octave(p)
	sum += 0.25 * noise(p)
	p = octave(p)
	return (sum + 0.125*noise(p)) / 0.875
}

func fbm4(p vec2) float {
	sum := 0.0
	a := 0.5
	for i := 0; i < 4; i++ {
		sum += a * noise(p)
		a *= 0.5
		p = octave(p)
	}
	return sum / 0.9375
}

func fbm5(p vec2) float {
	sum := 0.0
	a := 0.5
	for i := 0; i < 5; i++ {
		sum += a * noise(p)
		a *= 0.5
		p = octave(p)
	}
	return sum / 0.96875
}

func fbm6(p vec2) float {
	sum := 0.0
	a := 0.5
	for i := 0; i < 6; i++ {
		sum += a * noise(p)
		a *= 0.5
		p = octave(p)
	}
	return sum / 0.984375
}

// web is 0 on the lines between cells: the net that foam leaves, and light on a sea floor.
func web(p vec2, t float) float {
	i := floor(p)
	f := fract(p)
	a := 9.0
	b := 9.0
	for y := -1; y <= 1; y++ {
		for x := -1; x <= 1; x++ {
			g := vec2(float(x), float(y))
			o := 0.5 + 0.42*sin(t+6.283*h22(i+g))
			d := length(g + o - f)
			if d < a {
				b = a
				a = d
			} else if d < b {
				b = d
			}
		}
	}
	return b - a
}
`

// beachSea is how the water moves. off is how many meters a place is out from the line of
// still water, below 0 on the sand, and along is how far down the shore it is.
//
//   - A wave in shallow water goes at the root of gravity times depth. So it slows down as the
//     floor rises, and those behind close up on it.
//   - What it loses in speed it gains in height (Green's law: with the fourth root of the
//     depth), and it has the shape of a solitary wave, which is the steeper the higher it is
//     for the depth. It breaks once it is 0.78 times as high as the water is deep, and from
//     there on is no higher than that.
//   - On the sand the front of the water is thrown up at the speed the wave had left, and only
//     slows down: by its weight on the slope and by friction. On its way back its weight pulls
//     it and friction holds it, so it sets out slowly, gains speed and takes longer.
const beachSea = `
const Gravity = 9.81
const Slope = 0.08     // of the floor and of the sand
const Shore = 0.10     // the depth of a wave that arrives at the shore
const Deepest = 2.2    // the floor is level from there on
const Swell = 0.25     // the height of a usual wave there
const Breaks = 0.78
const Thrown = 1.75    // meters a second at which a usual wave goes up the sand
const Friction = 0.16  // what it slows by, in meters a second squared
const Period = 7.0

var Beat vec2 // how far the wave at the shore is on, 0 to 1, and its number
var Waves float

func depth(off float) float {
	return clamp(Shore+Slope*off, Shore, Deepest)
}

func pace(off float) float {
	return sqrt(Gravity * depth(off))
}

// travels is how many seconds a wave takes from there to the shore.
func travels(off float) float {
	return 2/(Gravity*Slope)*(pace(off)-sqrt(Gravity*Shore)) + max(off-(Deepest-Shore)/Slope, 0)/sqrt(Gravity*Deepest) + min(off, 0)/sqrt(Gravity*Shore)
}

// beat is how many waves have come in there, a little earlier here than there.
func beat(along float) float {
	return Beat.x + 0.10*sin(along*0.19) + 0.05*sin(along*0.47+1.7)
}

// strong is how large wave number id is.
func strong(id float) float {
	return (0.75 + 0.5*fract(id*0.61803399)) * Waves // beachStrong has it too
}

// wave returns how high the water stands, how far behind the nearest crest that is, how far
// that wave has broken and how near it is to it.
func wave(off, along float) (high, behind, broke, near float) {
	ph := travels(off)/Period + beat(along)
	id := floor(ph + 0.5)
	d := depth(off)
	x := (ph - id) * Period * sqrt(Gravity*d)
	id += Beat.y
	grown := Swell * strong(id) * pow(Deepest/d, 0.25)
	most := Breaks * d
	// The floor is not quite even, so that it breaks here before it does there.
	ratio := grown / most * (1 + 0.20*sin(along*0.33+id*2.4))
	broke = smoothstep(0.90, 1.22, ratio)
	near = smoothstep(0.62, 0.95, ratio)
	tall := grown * most / sqrt(sqrt(grown*grown*grown*grown+most*most*most*most))
	k := min(sqrt(0.75*tall/(d*d*d)), 2.6)
	if x < 0 {
		k *= 1 + 0.9*near
	} else {
		k *= mix(1, 0.45, broke)
	}
	e := exp(-2 * abs(x) * k)
	tall *= smoothstep(-0.6, 0.3, off)
	high = tall * 4 * e / ((1 + e) * (1 + e))
	if broke > 0.01 && abs(x) < 1.6 {
		// Broken water tumbles in lumps.
		high += broke * tall * 0.36 * exp(-x*x*1.3) * (noise(vec2(along*2.7, x*3.2-Seconds*1.3+id*5)) - 0.35)
	}
	return high, x, broke, near
}

// runUp is the sheet of water of wave number id, so many seconds after it came to the shore:
// how far up the sand it is, how much it still rushes, how fresh its foam is, and how far up it
// has wetted the sand.
func runUp(age, id, along float) (reach, rush, fresh, wet float) {
	if age < 0 {
		return 0, 0, 0, 0
	}
	here := 1 + 0.20*sin(along*0.8+id*1.9) + 0.1*sin(along*2.1+id) + 0.26*(noise(vec2(along*2.3, id*3))-0.5) + 0.09*(noise(vec2(along*6, id*5))-0.5)
	v := Thrown * sqrt(strong(id)*here)
	slows := Gravity*Slope + Friction
	pulls := Gravity*Slope - Friction
	up := v / slows
	top := 0.5 * v * up
	back := sqrt(2 * top / pulls)
	if age < up {
		reach = v*age - 0.5*slows*age*age
		wet = reach
	} else {
		// It runs out into the sea that stands there, without an edge.
		left := top - 0.5*pulls*(age-up)*(age-up)
		reach = 0.5 * (left + sqrt(left*left+0.03))
		wet = top * (1 - 0.017*(age-up)) * (1 - smoothstep(13, 21, age))
	}
	rush = smoothstep(1.25, 0.35, age/up)
	fresh = exp(-age/4.5) * smoothstep(up+back, 0.75*(up+back), age)
	return reach, rush, fresh, wet
}
`

var beachShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Seconds float
var View vec4 // see beachView
var Shells float // how many there are, as a share of the usual

const Lens = 0.9
const OutX = 0.75 // the way from the beach out to sea
const OutZ = 0.661
` + beachNoise + beachSea + `
func air(h float) vec3 {
	h = clamp(h, 0, 1)
	c := mix(vec3(0.60, 0.82, 0.95), vec3(0.17, 0.56, 0.90), smoothstep(0, 0.32, h))
	return mix(c, vec3(0.03, 0.33, 0.78), smoothstep(0.2, 1, h))
}

func sky(x, h float) vec3 {
	c := air(h / 0.47)
	t := Seconds * 0.006
	// High clouds, larger as they come overhead.
	cy := cos(View.x)
	sy := sin(View.x)
	q := vec2(x*1.5/(h+0.28), 1.5/(h+0.28)) * 1.15
	q = vec2(q.x*cy+q.y*sy, q.y*cy-q.x*sy) + vec2(t*2, 3.1)
	d := smoothstep(0.57, 0.85, fbm6(q)) * smoothstep(0.06, 0.22, h)
	if d > 0 {
		lit := clamp(0.62+2.2*(fbm4(q)-fbm4(q+vec2(-0.10, -0.16))), 0, 1)
		c = mix(c, mix(vec3(0.60, 0.70, 0.84), vec3(1), lit), d*0.93)
	}
	// Towers that stand on the horizon, flat below and round above.
	b := vec2((atan(x/Lens)+View.x)*Lens*4.2+t*3, h*7.5)
	top := fbm3(vec2(b.x*0.55+11, 2))*0.9 - 0.42
	puff := fbm5(b*1.5 + 4)
	m := smoothstep(0, 0.13, top-h*2.3+(puff-0.5)*0.75) * smoothstep(0.012, 0.05, h)
	if m > 0 {
		lit := clamp(0.58+2.4*(puff-fbm4(b*1.5+4+vec2(0.16, -0.22)))+h*1.2, 0, 1)
		c = mix(c, mix(vec3(0.58, 0.73, 0.88), vec3(1, 0.99, 0.97), lit), m*0.9)
	}
	return mix(c, vec3(0.72, 0.88, 0.96), exp(-h*26)*0.55)
}

func alongOf(w vec2) float {
	return -OutZ*w.x + OutX*w.y
}

func offOf(w vec2) float {
	a := alongOf(w)
	return OutX*w.x + OutZ*w.y - View.w + 0.45*sin(a*0.22+0.6) + 0.16*sin(a*0.7)
}

func height(w vec2) float {
	high, _, _, _ := wave(offOf(w), alongOf(w))
	return high
}

func lumps(b vec2) float {
	return noise(b)*0.65 + noise(b*2.3)*0.35
}

// outline is how far a place is out of a shell of the kind, both in units of its size.
func outline(u vec2, kind float) float {
	if kind < 0.45 {
		// A scallop, a fan from its hinge with a wavy edge
		q := u + vec2(0, 0.82)
		a := atan2(q.x, q.y)
		r := length(q)
		fan := r - 1.66*(1-0.16*a*a) - 0.035*cos(a*15)
		return max(max(fan, (abs(a)-1.02)*r), -q.y)
	}
	if kind < 0.78 {
		// A tall one that winds to its tip
		y := (u.y + 1) * 0.5
		return max(abs(u.x)-0.40*pow(clamp(1-y, 0, 1), 0.85)*(1+0.10*cos(y*y*9+y*24)), abs(u.y)-1)
	}
	// A starfish
	a := atan2(u.x, u.y)
	return length(u) - 0.36 - 0.62*pow(0.5+0.5*cos(a*5), 1.6)
}

func shellColor(u vec2, kind, own float, light vec2) vec3 {
	if kind < 0.45 {
		q := u + vec2(0, 0.82)
		a := atan2(q.x, q.y)
		r := length(q)
		c := mix(vec3(0.99, 0.93, 0.86), mix(vec3(0.93, 0.56, 0.47), vec3(0.80, 0.55, 0.66), own), 0.25+0.5*smoothstep(0.3, 0.8, 0.5+0.5*sin(r*9+own*6)))
		rib := sin(a*15) * light.x
		return c * (0.93 + 0.13*cos(a*15) + 0.10*rib + 0.16*dot(u, light))
	}
	if kind < 0.78 {
		y := (u.y + 1) * 0.5
		x := u.x / max(0.40*pow(clamp(1-y, 0, 1), 0.85), 0.02)
		turn := fract(y*y*1.5 + y*3.9 + x*0.10)
		c := mix(vec3(0.98, 0.90, 0.78), vec3(0.76, 0.50, 0.34), smoothstep(0.35, 0.6, turn)*(0.45+0.4*own))
		return c * (0.72 + 0.30*smoothstep(0, 0.3, turn) + 0.26*x*light.x - 0.12*x*x)
	}
	a := atan2(u.x, u.y)
	ridge := abs(sin(a*2.5)) * length(u)
	c := mix(vec3(0.97, 0.58, 0.30), vec3(0.86, 0.34, 0.24), own)
	return c * (1.10 - 0.55*ridge + 0.14*dot(u, light)) * (0.92 + 0.16*noise(u*9))
}

// shells lays what the sea has left here and there on the sand.
func shells(w vec2, foot float, sand vec3) vec3 {
	cell := floor(w * 0.95)
	if h21(cell+41) > 0.36*Shells || foot > 0.11 {
		return sand
	}
	where := h22(cell + 9)
	size := mix(0.045, 0.085, h21(cell+5))
	e := w - (cell+0.18+0.64*where)/0.95
	if dot(e, e) > size*size*3.2 {
		return sand
	}
	kind := h21(cell + 77)
	own := h21(cell + 23)
	turn := own*40 + where.x*9
	c := cos(turn)
	s := sin(turn)
	u := vec2(c*e.x+s*e.y, c*e.y-s*e.x) / size
	sun := vec2(-0.79, 0.61)
	light := vec2(c*sun.x+s*sun.y, c*sun.y-s*sun.x)
	soft := 0.06 + 0.5*foot/size
	near := smoothstep(0.11, 0.04, foot) // far off they would be mere specks
	// Its shadow falls away from the sun.
	sand *= 1 - 0.36*near*smoothstep(0.16+soft, -0.12, outline(u+light*0.20, kind))
	return mix(sand, shellColor(u, kind, own, light), near*smoothstep(soft*0.5, -soft*0.5, outline(u, kind)))
}

func shore(x, h, px float) vec3 {
	ry := h / Lens
	cy := cos(View.x)
	sy := sin(View.x)
	rx := x / Lens
	rd := vec3(rx*cy+sy, ry, cy-rx*sy)
	eye := View.z
	far := eye / -ry
	t := far
	if far < 60 {
		// Walk down through the layer that waves reach.
		t = (eye - 0.80) / -ry
		step := (far - t) / 26
		last := t
		found := false
		for i := 0; i < 27; i++ {
			if !found {
				if eye+ry*t < height(rd.xz*t) {
					found = true
				} else {
					last = t
					t += step
				}
			}
		}
		if found {
			lo := last
			hi := t
			for i := 0; i < 5; i++ {
				m := 0.5 * (lo + hi)
				if eye+ry*m < height(rd.xz*m) {
					hi = m
				} else {
					lo = m
				}
			}
			t = hi
		}
		t = min(t, far)
	}
	w := rd.xz * t
	off := offOf(w)
	a := alongOf(w)
	foot := t * t / (eye * Lens) * px // how much of the ground a pixel is, away from the eye
	high, behind, broke, near := wave(off, a)

	// The sheets of the last waves on the sand, of which two can lie there at once.
	came := beat(a)
	id := floor(came)
	age := (came - id) * Period
	id += Beat.y
	r0, rush0, fresh0, wet0 := runUp(age, id, a)
	r1, rush1, fresh1, wet1 := runUp(age+Period, id-1, a)
	_, _, _, wet2 := runUp(age+2*Period, id-2, a)
	reach := r0
	rush := rush0
	fresh := fresh0
	if r1 > r0 {
		reach = r1
		rush = rush1
		fresh = fresh1
	}
	wetTo := max(max(wet0, wet1), wet2)
	lobe := (noise(vec2(a*7, Seconds*0.25)) - 0.5) * 0.06 * min(reach, 1)
	d := off + reach - lobe // how far into the water
	aa := foot*0.8 + 0.012

	// Sand
	g1 := noise(w * 95)
	g2 := noise(w * 38)
	dune := fbm4(w * vec2(1.1, 2.1))
	fine := 1 / (1 + foot*60)
	sand := mix(vec3(0.93, 0.865, 0.755), vec3(0.99, 0.955, 0.885), dune)
	sand *= 1 + ((g1-0.5)*0.12+(g2-0.5)*0.06)*fine
	// Ripples that the wind leaves
	sand *= 1 + 0.035*sin(off*13+fbm3(w*1.3)*11)*fine*smoothstep(0.35, 0.7, noise(w*0.8+5))
	ci := floor(w * 3.2)
	co := h22(ci + 17)
	if co.x > 1-0.10*Shells && foot < 0.05 {
		// A few bits of shell
		e := fract(w*3.2) - 0.3 - 0.4*h22(ci)
		c6 := cos(co.y * 6)
		s6 := sin(co.y * 6)
		e = vec2(c6*e.x+s6*e.y, c6*e.y-s6*e.x)
		z := 0.05 + 0.06*co.y
		r := length(e*vec2(1, 1.7)) / z
		sand *= 1 - 0.13*smoothstep(1.5, 0.8, length((e+vec2(0.014, 0.008))*vec2(1, 1.6))/z)
		sand = mix(sand, mix(vec3(0.93, 0.80, 0.70), vec3(1, 0.98, 0.95), h21(ci+3))*(0.94+0.06*sin(r*9)), smoothstep(1.1, 0.85, r))
	}
	sand = shells(w, foot, sand)
	bed := sand * vec3(0.87, 0.82, 0.74)
	damp := off + wetTo
	wetSand := sand * vec3(0.80, 0.71, 0.60)
	look := normalize(rd)
	graze := pow(1-clamp(-look.y, 0, 1), 3)
	// A film of water mirrors the sky.
	wetSand = mix(wetSand, air(0.35), (0.04+0.30*graze)*smoothstep(0, 1.4, damp)*(0.5+dune))
	sand = mix(sand, wetSand, smoothstep(-0.10, 0.16, damp+(dune-0.5)*0.25))

	// Water
	e := 0.05 + foot*0.5
	grade := vec2(0)
	if t < 60 {
		grade = vec2(height(w+vec2(e, 0))-high, height(w+vec2(0, e))-high) / e
	}
	rip := vec2(0)
	fr := 1.3
	am := 0.085
	for i := 0; i < 4; i++ {
		keep := clamp(1.2-foot*fr*1.1, 0, 1)
		if keep > 0 {
			q := w*fr + vec2(OutX, OutZ)*Seconds*(0.55+0.25*float(i)) + float(i)*9.1
			q = vec2(0.8*q.x-0.6*q.y, 0.6*q.x+0.8*q.y)
			n0 := noise(q)
			rip += keep * am * vec2(noise(q+vec2(0.35, 0))-n0, noise(q+vec2(0, 0.35))-n0) / 0.35
		}
		fr *= 2.1
		am *= 0.72
	}
	calm := smoothstep(0, 1.6, d)
	lean := -grade - rip*mix(0.35, 1.5, calm)
	n := normalize(vec3(lean.x, 1, lean.y))
	fres := min(0.03+0.97*pow(1-max(dot(n, -look), 0), 5), 0.55)
	back := reflect(look, n)
	thick := max(d, 0)*0.02 + max(off, 0)*Slope + high*0.5
	body := mix(vec3(0.36, 0.88, 0.83), vec3(0.06, 0.70, 0.76), smoothstep(1, 13, off))
	body = mix(body, vec3(0.02, 0.42, 0.66), smoothstep(14, 85, off+9*(fbm3(w*0.07)-0.5)))
	if off < 9 && foot < 0.25 {
		// Sunlight on the floor
		bed *= 0.93 + 0.42*exp(-web(w*1.5+rip*3, Seconds*0.9)*9)*smoothstep(0.15, 1.3, d)*(1-foot*4)
	}
	water := mix(bed, body, 1-exp(-thick*3.0))
	// The steep front of a wave lets the light through.
	face := clamp(dot(grade, vec2(OutX, OutZ))*1.25, 0, 1)
	stria := noise(vec2(a*5.5, behind*1.6+Seconds*0.5))*0.6 + noise(vec2(a*13, behind*2.6+Seconds*0.9))*0.4
	up := clamp(high/0.33, 0, 1)
	water = mix(water, mix(vec3(0.02, 0.47, 0.54), vec3(0.28, 0.86, 0.78), up*up)*(0.86+0.28*stria), face*0.72)
	water += vec3(0.10, 0.22, 0.16) * smoothstep(0.14, 0.34, high) * (1 - broke)
	water = mix(water, air(clamp(back.y, 0, 1)), fres*mix(0.45, 1, calm))
	turned := x + View.x*Lens
	streak := noise(vec2(turned*16, h*330+Seconds*0.35))*0.6 + noise(vec2(turned*41, h*700-Seconds*0.5))*0.4
	water *= 1 + (streak-0.5)*0.24*smoothstep(10, 60, t)
	sun := normalize(vec3(-0.45, 0.8, 0.35))
	water += vec3(1, 0.97, 0.9) * pow(max(dot(back, sun), 0), 240) * 0.9 * calm * (1 - smoothstep(0.03, 0.25, length(grade)))
	glint := noise(w*vec2(11, 24)+Seconds*0.9) * noise(w*vec2(17, 31)-Seconds*1.1)
	water += smoothstep(0.50, 0.85, glint) * 0.22 * calm * clamp(1-foot*7, 0, 1)

	// Foam. It is made where a wave breaks, is left behind, and goes with the water until it
	// has dissolved.
	rolls := exp(-max(behind, 0) / 1.5)
	if behind < 0 {
		rolls = smoothstep(-0.34, -0.05, behind)
	}
	rolls *= broke
	dens := rolls * smoothstep(-1.4, -0.2, off) * 1.18
	since := fract(travels(off)/Period+came) * Period
	dd := depth(off)
	usually := smoothstep(0.90, 1.35, Swell*Waves*pow(Deepest/dd, 0.25)/(Breaks*dd))
	dens = max(dens, 0.52*exp(-since/3.2)*smoothstep(0, 1.2, off)*usually)
	lip := exp(-(behind+0.02)*(behind+0.02)/0.017) * near * smoothstep(0.1, 1, off)
	dens = max(dens, lip*0.9)
	front := 0.0
	for i := 0; i < 2; i++ {
		ri := r0
		ru := rush0
		li := fresh0
		if i == 1 {
			ri = r1
			ru = rush1
			li = fresh1
		}
		di := off + ri - lobe
		on := smoothstep(0, 0.06, di) * smoothstep(0, 0.3, ri)
		dens = max(dens, on*(0.36+0.74*ru)*exp(-max(di, 0)/mix(1.15, 0.42, ru))*sqrt(li))
		dens = max(dens, on*0.52*li*smoothstep(0, 0.3, di)*smoothstep(1.8, 0, off))
		front = max(front, on*ru*smoothstep(1.1, 0, di))
	}
	foam := 0.0
	shade := 1.0
	if dens > 0.02 {
		// On the sand its net is carried up and back with the sheet it lies on.
		q := vec2(a+0.03*Seconds, off+reach*smoothstep(4, -0.5, off))
		dens *= mix(0.62+0.76*fbm3(q*0.8+3), 1, clamp(dens-0.35, 0, 1))
		q += 0.42*vec2(noise(q*1.7), noise(q*1.7+8)) + 0.13*vec2(noise(q*5.3+2), noise(q*5.3+21))
		full := max(rolls*smoothstep(-1.2, 0, off), front)
		thickly := 0.55 + 0.9*noise(q*1.3+40)
		grain := mix(noise(q*23)*0.6+noise(q*47)*0.4, 0.5, clamp(foot*14, 0, 1))
		net := 0.60*exp(-web(q*2.1, Seconds*0.25)*mix(7.5, 3.6, full)/thickly) + 0.40*exp(-web(q*5.3+3, Seconds*0.3)*mix(5, 3, full))
		net = mix(net*0.80+0.24*grain, 0.5, smoothstep(0.08, 0.4, foot))
		least := (1 - dens) * 0.82
		foam = smoothstep(least, least+mix(0.34, 0.24, full), net) * smoothstep(0.06, 0.42, dens)
		// Light on the lumps of broken water, and blue in the hollows between them.
		b := vec2(a*3.4, behind*3.8-Seconds*1.1)
		l0 := lumps(b)
		lump := clamp(0.80+1.5*(l0-lumps(b+vec2(-0.16, 0.24)))+0.22*(l0-0.5)-0.24*smoothstep(0, -0.45, behind), 0, 1)
		shade = mix(0.90+0.14*(grain-0.5), lump+0.10*(grain-0.5), rolls*smoothstep(-0.6, 1, off))
	}
	rim := smoothstep(aa, 0, abs(d-0.018)-0.03*noise(vec2(a*4, rush*2))) * smoothstep(0, 0.2, reach) * sqrt(fresh)
	rim *= mix(0.45, 1, rush) * smoothstep(0.15, 0.6, noise(vec2(a*2.6+9, Seconds*0.12))+0.4*rush)
	foam = max(foam*smoothstep(0, 0.05, d), rim*0.88)

	in := smoothstep(-aa, aa, d)
	sand *= 1 - 0.16*smoothstep(-0.12, 0, d)*(1-in)*fresh
	c := mix(sand, water, in)
	c = mix(c, mix(vec3(0.60, 0.80, 0.86), vec3(1, 1, 0.99), clamp(shade, 0, 1)), foam*in*0.95)
	c = mix(c, vec3(0.42, 0.74, 0.88), 0.45*smoothstep(90, 900, t))
	return mix(c, vec3(0.05, 0.36, 0.60), 0.55*exp(h*190)*smoothstep(0, -0.0025, h)*smoothstep(0, 6, off))
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	x := (pos.x - 0.5*size.x) / size.y
	h := 1 - pos.y/size.y - View.y
	c := vec3(0)
	if h >= 0 {
		c = sky(x, h)
	} else {
		c = shore(x, h, 1/size.y)
	}
	c = clamp(c, 0, 1)
	return vec4(mix(c, c*c*(3-2*c), 0.22), 1)
}
`)
})

// beachShow shows the canvas, darker by Dim where text lies on it, and with a grain finer
// than a step of color, which keeps the sky from banding.
var beachShow = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var Dim float

func Fragment(dst vec4, pos vec2) vec4 {
	c := image0Sample(pos / rectSize() * image0Size()).rgb
	// Dimmed the colors would turn to mud, so they grow stronger as they darken.
	c = max(mix(vec3(dot(c, vec3(0.299, 0.587, 0.114))), c, 1+0.35*(1-Dim)), 0) * Dim
	c += (fract(sin(dot(dst.xy, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 200
	return vec4(clamp(c, 0, 1), 1) * Strength
}
`)
})

// beachMoment is all that a picture of the beach depends on.
type beachMoment struct {
	w, h    int
	seconds float64
	waves   float64
	view    beachView
	// shells is how many lie about, as a share of the usual.
	shells float64
	// bare has no animals about.
	bare bool
}

// beachPicture is the canvas, and what it shows.
var beachPicture struct {
	canvas *ui.Canvas
	of     beachMoment
}

func forgetBeach() {
	beachPicture.canvas, beachPicture.of = nil, beachMoment{}
}

// values are what the shader takes.
func (of beachMoment) values() map[string]any {
	turn, beat := math.Modf(of.seconds / beachPeriod)
	return map[string]any{
		"Seconds": float32(of.seconds), "Waves": float32(of.waves), "Shells": float32(of.shells),
		// Apart, as together they would be too large to tell close moments from each other.
		"Beat": []float32{float32(beat), float32(math.Mod(turn, 997))},
		"View": []float32{of.view.turn, of.view.horizon, of.view.eye, of.view.away},
	}
}

// beachSize is how many pixels the canvas has for a window of w by h of them.
func beachSize(w, h float64) (int, int) {
	w, h = max(w, 1), max(h, 1)
	less := min(1, math.Sqrt(beachPixels/(w*h)))
	return max(int(w*less), 1), max(int(h*less), 1)
}

// beachDimmed is how much of its light the beach keeps on the page of a dark theme, and
// beachPanel on a panel, where the text is pale.
const beachDimmed, beachPanel = 0.62, 0.40

func paintBeach(p *ui.Painter, r ui.Rect, now sceneMoment, _ [4]s.Color, strength float32) {
	sheet, dim := now.sheet, float32(1)
	if p.Theme().Dark {
		dim = beachDimmed
		if r != sheet {
			dim = beachPanel
		}
	}
	strength = min(strength, 1)
	clipPaint(p, r, panelRadius(p, r, sheet), func() {
		if !shadersRun(p) {
			paintBeachSimply(p, sheet, now.choice.shore, strength, dim)
			return
		}
		of := beachMoment{seconds: beachStart + math.Mod(now.run(), 36000), waves: now.choice.amount, view: now.choice.shore, shells: now.choice.shells, bare: now.choice.bare}
		of.w, of.h = beachSize(float64(sheet.W*p.Scale()), float64(sheet.H*p.Scale()))
		held := &beachPicture
		if held.canvas == nil || held.of.w != of.w || held.of.h != of.h {
			held.canvas, held.of = ui.NewCanvas(of.w, of.h), beachMoment{}
		}
		if held.of != of {
			held.of = of
			held.canvas.Draw(p, safeCanvas(func(cp *ui.Painter) {
				beachShader().Draw(cp, ui.Rect{W: float32(of.w), H: float32(of.h)}, shader.Options{Uniforms: of.values()})
				if !of.bare {
					paintBeachLife(cp, of)
				}
			}))
		}
		beachShow().Draw(p, sheet, shader.Options{Images: [4]*ui.Bitmap{held.canvas.Bitmap()}, Uniforms: map[string]any{"Strength": strength, "Dim": dim}})
	})
}

// paintBeachSimply paints the sky, the sea and the sand as plain bands, where there is no GPU.
func paintBeachSimply(p *ui.Painter, sheet ui.Rect, view beachView, strength, dim float32) {
	ink := func(hex string) s.Color { return s.RGB(0, 0, 0).Mix(s.Hex(hex), dim).Alpha(strength) }
	horizon := sheet.H * (1 - view.horizon)
	p.FillGradient(ui.Rect{X: sheet.X, Y: sheet.Y, W: sheet.W, H: horizon}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ink("#0b57cc"), At: 0}, {Color: ink("#2b8fe6"), At: 0.68}, {Color: ink("#a5daf4"), At: 1}}}, 0)
	p.FillGradient(ui.Rect{X: sheet.X, Y: sheet.Y + horizon, W: sheet.W, H: sheet.H - horizon}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ink("#2f7fb0"), At: 0}, {Color: ink("#2fb4d2"), At: 0.14}, {Color: ink("#5fc7c8"), At: 0.5}, {Color: ink("#c9bd9f"), At: 0.72}, {Color: ink("#f6ead2"), At: 0.8}, {Color: ink("#f6ead2"), At: 1}}}, 0)
}

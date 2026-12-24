package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The ink landscape is a wash painting: ridge behind ridge, each dark along its
// top and lost in the mist at its foot, and water in front.
// By night it is not that picture turned round, which would look like a negative:
// the moon is out, the sky holds a little of its light, and the hills stand before it as shadows, the
// nearer the darker, with pale mist at their feet.
//
// The hills never move, so they are painted once, on a canvas. Only the mist
// that drifts over them is worked out for each picture, with now and then a
// flight of birds, and a boat on the water.

// inkRate is how many pictures of it show in a second.
const inkRate = 15

const inkW, inkH = 1536, 768

const (
	// inkFlight is how often birds come by, and inkCrossing how long they take
	// to cross the window, in seconds.
	inkFlight, inkCrossing = 48.0, 34.0
)

var inkHills = sync.OnceValue(func() *ui.Canvas { return ui.NewCanvas(inkW, inkH) })

// inkAspect is the shape of the window that inkHills was painted for, and
// inkNight whether for a dark theme.
var (
	inkAspect float32
	inkNight  bool
)

const inkNoise = `
func hash(p vec2) float {
	q := fract(p * vec2(0.1031, 0.1130))
	q += dot(q, q.yx+33.33)
	return fract((q.x + q.y) * q.x)
}

func noise(p vec2) float {
	i := floor(p)
	f := fract(p)
	f = f * f * (3 - 2*f)
	return mix(mix(hash(i), hash(i+vec2(1, 0)), f.x), mix(hash(i+vec2(0, 1)), hash(i+vec2(1, 1)), f.x), f.y)
}

// turn leans p over, so that the squares noise is made of line up with nothing.
func turn(p vec2) vec2 {
	return vec2(p.x*0.8-p.y*0.6, p.x*0.6+p.y*0.8)
}

// fog is how thick the drifting mist is at q.
func fog(q vec2, aspect, near, seconds float) float {
	// The far ranges and the water share one mist, or it would show their edges.
	near = 0.8 * smoothstep(0.5, 0.66, near)
	drift := seconds * (0.018 + 0.014*near)
	p := vec2(q.x*aspect*1.3, q.y*4.6+near*5)
	p += 0.5 * vec2(noise(turn(p*0.9)+7), noise(turn(p*0.9)+19))
	a := turn(p + vec2(-drift, 0))
	b := turn(turn(p*2.1 + vec2(-drift*1.7, drift*0.4)))
	c := turn(turn(turn(p*4.3 + vec2(-drift*2.6, 3))))
	return smoothstep(0.34, 0.72, noise(a)*0.56+noise(b)*0.3+noise(c)*0.14)
}
`

// inkWaves is the water, which starts at the far shore. Its ripples run closer
// together and flatter the farther off they are.
const inkWaves = `
const shore = 0.7

// ripples is how the water stands at q, from 0 to 1, as it flows by.
func ripples(q vec2, aspect, seconds float) float {
	off := q.y - shore
	row := log(off+0.035) * 17
	x := (q.x - 0.5) * aspect / (off + 0.11)
	a := noise(vec2(x*1.5-seconds*0.16, row*1.4-seconds*0.22))
	b := noise(vec2(x*3.1+seconds*0.11+9, row*2.7-seconds*0.34+4))
	c := noise(vec2(x*0.7-seconds*0.05+21, row*0.6+seconds*0.05))
	return a*0.45 + b*0.35 + c*0.2
}
`

// inkRanges are the ranges of hills, the farthest first: where across the window
// each gathers, how far it spreads, how high it rises and where its foot is. They
// stand left and right by turns, about one great peak, and leave the water open.
var inkRanges = []float32{
	0.60, 0.30, 0.26, 0.70,
	0.24, 0.17, 0.29, 0.70,
	0.80, 0.20, 0.22, 0.70,
	0.45, 0.26, 0.12, 0.70,
	0.99, 0.22, 0.24, 0.745,
	0.00, 0.24, 0.27, 0.80,
	0.97, 0.17, 0.16, 0.825,
}

// inkHillShader paints how dark the ink is in red, or by night how light the
// place is, and where there is a hill in blue. Green is how near that hill is,
// and on the water how much of the hills it mirrors.
var inkHillShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Aspect float
var Night float
var Ranges [7]vec4
` + inkNoise + `
// crags is the height at x of peaks that stand one to each unit of the way.
func crags(x, seed float) float {
	best := 0.0
	for k := 0; k < 3; k++ {
		i := floor(x) + float(k) - 1
		at := i + 0.5 + 0.6*(hash(vec2(i, seed))-0.5)
		tall := 0.25 + 0.75*pow(hash(vec2(i, seed+7)), 1.4)
		d := (x - at) / (0.34 + 0.42*hash(vec2(i, seed+13)))
		// One side is steeper than the other.
		d *= 1 + (hash(vec2(i, seed+19))-0.5)*0.7*sign(d)
		best = max(best, tall*max(1.12-sqrt(d*d+0.0144), 0))
	}
	return best
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	x := q.x * Aspect
	soft := 0.7 / rectSize().y
	// By night there is light in the sky low down, and in the mist. The water,
	// from the far shore on, gives it back and darkens toward the viewer.
	level := (q.y - 0.68) / 0.36
	glow := exp(-level * level)
	shore := step(0.7, q.y)
	ink := Night * mix(0.72*glow, 0.14+0.5*exp((0.7-q.y)/0.1), shore)
	near := 0.0
	land := 0.0
	for l := 0; l < 7; l++ {
		n := float(l) / 6
		seed := float(l)*17 + 3
		place := Ranges[l]
		off := (q.x - place.x) / place.y
		gather := exp(-off * off)

		along := x*mix(3.2, 2, n) + float(l)*5.3
		bent := along + 0.1*(noise(vec2(along*3.1, seed+3))-0.5) + 0.035*(noise(vec2(along*11, seed+4))-0.5)
		shape := 0.6*crags(bent, seed) + 0.42*crags(bent*2.3+4, seed+40) + 0.16*noise(vec2(along*1.1, seed+60))
		broken := abs(noise(vec2(along*7, seed+70))-0.5)*0.11 + abs(noise(vec2(along*19, seed+71))-0.5)*0.05 + abs(noise(vec2(along*52, seed+72))-0.5)*0.022
		rise := (0.16 + 0.84*gather) * place.z
		body := shape*rise + 0.22*gather*place.z
		tall := body + broken*(0.35+shape)*rise
		// The near ranges end in the water; the far ones run on into the mist.
		by := step(0.6, n)
		body -= 0.045 * by
		tall -= 0.045 * by
		thin := mix(smoothstep(0.01, 0.07, tall), step(0, tall), by)
		if n > 0.75 {
			// Trees along the crest.
			tall += smoothstep(0.45, 0.7, noise(vec2(x*7, seed+80))) * (0.009*noise(vec2(x*70, seed+81)) + 0.004*noise(vec2(x*190, seed+82))) * smoothstep(0, 0.05, tall)
		}
		cover := smoothstep(-soft, soft, q.y-place.w+tall) * thin * smoothstep(place.w+soft, place.w-soft, q.y)

		// The wash pools along the crest and thins on its way down. It follows
		// the body of the hill, or each stone of the crest would draw a streak.
		deep := max(q.y-place.w+body+0.02*rise, 0)
		fall := (mix(0.05, 0.085, n) + 0.16*body) * (0.75 + 0.5*noise(vec2(x*2.3, seed+95)))
		wash := 0.6*exp(-deep/fall)*(0.72+0.56*noise(vec2(x*6+deep*7, q.y*8+seed)))
		wash += 0.2 * exp(-max(q.y-place.w+tall, 0)/0.006)
		// Dry strokes down the slopes, leaning one way and the other.
		lean := (noise(vec2(along*1.7, seed+97)) - 0.5) * 46
		fold := smoothstep(0.56, 0.84, noise(vec2(x*30+deep*lean, deep*11+seed)))
		wash += 0.17 * fold * exp(-deep/(fall*1.3)) * (1 - exp(-deep/0.02)) * mix(0.5, 1, n)
		wash *= mix(0.3, 1, pow(n, 1.2)) * mix(smoothstep(place.w+0.01, place.w-0.12, q.y), 1, 0.45*by)

		// A shadow, lost in the mist as it nears its foot.
		shade := mix(0.47, 0.05, pow(n, 0.7)) * (1 - 0.16*fold*exp(-deep/0.12))
		shade += 0.05 * exp(-max(q.y-place.w+tall, 0)/0.005)
		shade = mix(shade, 0.56*glow, exp(-max(place.w-q.y, 0)/0.05)*mix(0.6, 0.15, by))
		wash = mix(wash, shade, Night)

		ink = mix(ink, wash, cover)
		keep := near
		// The water under a hill mirrors it, a little drawn out.
		sunk := q.y - place.w
		mirror := step(0, sunk) * thin * smoothstep(tall+0.015, tall-0.03, sunk*1.25) * exp(-max(sunk, 0)/0.09) * mix(0.4, 0.9, n)
		near = mix(max(near*step(0.5, 1-land), mirror), n, cover)
		if land > 0.5 && cover < 0.5 {
			near = keep
		}
		land = max(land, cover)
	}
	return vec4(clamp(ink, 0, 1), near, land, 1)
}
`)
})

// inkShader shows the hills through the mist that drifts between them.
var inkShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Seconds float
var Aspect float
var Strength float
` + inkNoise + inkWaves + `
func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	hills := image0Sample(q * image0Size())
	near := hills.g
	water := step(shore, q.y) * (1 - hills.b)
	wave := 0.0
	if water > 0 {
		wave = ripples(q, Aspect, Seconds)
		sway := (wave - 0.5) * (0.012 + 0.09*(q.y-shore))
		seen := image0Sample((q + vec2(sway, 0)) * image0Size())
		near = mix(seen.g, 0.8, seen.b)
	}
	thick := fog(q, Aspect, near*hills.b+0.5*water, Seconds)
	ink := hills.r * (1 - 0.86*thick)
	// The far hills in it are pale, and the brush adds the ripples.
	lines := smoothstep(0.57, 0.66, wave) * smoothstep(0.78, 0.67, wave)
	fore := smoothstep(shore, shore+0.03, q.y)
	ink = mix(ink, 0.05*(1-fore*0.6)+near*0.3*(0.65+0.7*wave)+lines*0.15*fore, water)
	tint := mix(Tints[0].rgb, Tints[1].rgb, near)
	a := clamp(ink*0.74*Strength, 0, 1)
	// The mist catches a little light where the hills stand.
	veil := thick * 0.055 * (1 - 0.7*water) * Strength * smoothstep(0.2, 0.5, q.y) * smoothstep(1, 0.75, q.y)
	c := vec4(Tints[0].rgb, 1) * veil
	c = vec4(tint, 1)*a + c*(1-a)
	grain := (fract(sin(dot(dst.xy, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 200
	return clamp(c+grain*min(c.a*12, 1), 0, 1)
}
`)
})

// inkNightShader shows the same hills by moonlight.
var inkNightShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Seconds float
var Aspect float
var Strength float
` + inkNoise + inkWaves + `
func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	hills := image0Sample(q * image0Size())
	near := hills.g
	water := step(shore, q.y) * (1 - hills.b)
	thick := fog(q, Aspect, near*hills.b+0.5*water, Seconds)
	strength := min(Strength, 1.4)
	// The mist is light itself, and lies low.
	low := smoothstep(0.3, 0.6, q.y) * smoothstep(0.98, 0.72, q.y)
	light := (hills.r*(0.8+0.4*thick) + 0.2*thick*low*mix(0.5, 1, hills.b)) * 0.42 * strength
	glint := 0.0
	if water > 0 {
		wave := ripples(q, Aspect, Seconds)
		off := q.y - shore
		sway := (wave - 0.5) * (0.012 + 0.09*off)
		seen := image0Sample((q + vec2(sway, 0)) * image0Size())
		mirror := mix(seen.g, 0.85, seen.b)
		// The crests hold the light of the sky, but for where the hills are.
		crest := smoothstep(0.5, 0.74, wave)
		wet := (hills.r*(0.72+0.5*wave) + 0.26*crest*smoothstep(0, 0.05, off)) * (1 - 0.82*mirror) * 0.42 * strength
		light = mix(light, wet+thick*0.05*exp(-off/0.05), water)
		// The moon lies on it in pieces, below where it stands.
		path := (q.x - 0.735) * Aspect / (0.035 + 0.3*off)
		glint = exp(-path*path) * smoothstep(0.52, 0.68, wave) * (1 - 0.75*mirror) * 0.5 * water * smoothstep(-0.005, 0.02, off) * min(strength, 1)
	}
	away := length((q - vec2(0.735, 0.2)) * vec2(Aspect, 1))
	halo := (0.2*exp(-away/0.09) + 0.1*exp(-away/0.3)) * strength * mix(1, 0.3, hills.b)
	light = clamp(light, 0, 0.8)
	// What is near is darker than the window itself.
	dark := 0.5 * hills.b * near * (1 - hills.r) * min(strength, 1)
	c := vec4(Tints[0].rgb*light, light+(1-light)*dark)
	c = vec4(mix(Tints[0].rgb, Tints[2].rgb, 0.55), 1)*halo + c*(1-halo)
	c = vec4(mix(Tints[0].rgb, Tints[2].rgb, 0.7), 1)*glint + c*(1-glint)
	soft := 0.6 / (pixelScale() * rectSize().y)
	disc := (1 - smoothstep(0.036-soft, 0.036+soft, away)) * (1 - hills.b) * min(strength, 1)
	seas := smoothstep(0.42, 0.75, noise(turn(q*vec2(Aspect, 1)*46)))
	face := Tints[2].rgb * (1 - 0.13*seas) * (1 - 0.1*smoothstep(0.02, 0.036, away))
	disc *= 0.96 - 0.25*thick
	c = vec4(face, 1)*disc + c*(1-disc)
	grain := (fract(sin(dot(dst.xy, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 128
	return clamp(c+vec4(grain, grain, grain, 0)*min(c.a*12, 1), 0, 1)
}
`)
})

// The kinds of inkFigure.
const (
	inkBird = iota
	// inkFerry has an awning and a ferryman with a pole, inkSkiff a rower who
	// takes a passenger and jars across, and inkAngler a man who fishes.
	inkFerry
	inkSkiff
	inkAngler
)

// inkFigureShader draws the birds and the boats with a few strokes each.
var inkFigureShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Ink vec4
var Lamp vec4

func stroke(p, a, b vec2, from, to float) float {
	along := b - a
	t := clamp(dot(p-a, along)/dot(along, along), 0, 1)
	return length(p-a-along*t) - mix(from, to, t)
}

func box(p, at, half vec2) float {
	d := abs(p-at) - half
	return max(d.x, d.y)
}

// person is someone in a robe and a wide straw hat, from the feet to the
// shoulders.
func person(p, feet, neck vec2, wide float) float {
	d := stroke(p, feet, neck, wide, wide*0.62)
	head := neck + vec2(0.01, -0.075)
	d = min(d, length(p-head)-0.045)
	hat := p - head - vec2(0, -0.085)
	return min(d, max(abs(hat.x)*0.5-hat.y, hat.y-0.085)*0.9)
}

func Fragment(dst vec4, pos vec2) vec4 {
	kind := instanceData(0)
	size := instanceData(3)
	p := (pos - vec2(instanceData(1), instanceData(2))) / size
	face := instanceData(4)
	beat := instanceData(6)
	act := instanceData(7)
	d := 9.0
	pale := 9.0
	lamp := 0.0
	if kind < 0.5 {
		// Two wings, each bent once, that beat with the lift.
		q := vec2(abs(p.x), p.y)
		elbow := vec2(0.48, -0.3*face-0.06)
		d = min(stroke(q, vec2(0, 0), elbow, 0.1, 0.085), stroke(q, elbow, vec2(1, 0.12-0.42*face), 0.085, 0.02))
	} else {
		// It faces the way it goes, and is seen end on as it turns about.
		q := vec2(p.x/(sign(face)*max(abs(face), 0.22)), p.y)
		x2 := q.x * q.x
		// The hull is flat below and runs out thin at both ends, the bow higher.
		sheer := -0.17*x2 - 0.05*x2*q.x
		d = max(max(q.y-0.15+0.3*x2*x2, sheer-q.y), abs(q.x)-1)
		swing := sin(beat)
		if kind < 1.5 {
			// The awning, of mats over hoops, open at both ends.
			roof := length((q-vec2(0.08, 0.02))*vec2(0.72, 1)) - 0.31
			d = min(d, max(max(roof, q.y-0.02), abs(q.x-0.08)-0.38))
			lean := vec2(0.06*swing, 0) * (1 - act)
			neck := vec2(-0.66, -0.5) + lean
			d = min(d, person(q, vec2(-0.7, -0.1), neck, 0.075))
			// He leans on the pole, or holds it upright and lifts a hand.
			top := mix(vec2(-0.42+0.1*swing, -0.92), vec2(-0.82, -0.98), act)
			foot := mix(vec2(-0.98+0.12*swing, 0.28), vec2(-0.86, 0.22), act)
			d = min(d, stroke(q, top, foot, 0.013, 0.013))
			d = min(d, stroke(q, neck+vec2(0, 0.07), mix(mix(top, foot, 0.42), vec2(-0.46, -0.66+0.05*sin(beat*3)), act), 0.028, 0.02))
			lamp = 1
		} else if kind < 2.5 {
			neck := vec2(-0.6+0.07*swing*(1-act), -0.48)
			d = min(d, person(q, vec2(-0.66, -0.08), neck, 0.075))
			d = min(d, stroke(q, vec2(-0.4, -0.3+0.05*swing), vec2(-1.08, 0.24+0.04*cos(beat)), 0.012, 0.03))
			d = min(d, stroke(q, neck+vec2(0, 0.07), mix(vec2(-0.42, -0.28+0.05*swing), vec2(-0.38, -0.62+0.05*sin(beat*3+1)), act), 0.028, 0.02))
			// The passenger sits, and bows to the other boat.
			d = min(d, person(q, vec2(0.36, -0.03), vec2(0.36+0.07*act*(0.5+0.5*sin(beat*1.5)), -0.25), 0.095))
			d = min(d, min(length(q-vec2(-0.12, -0.08))-0.1, length(q-vec2(0.09, -0.07))-0.085))
			d = min(d, min(box(q, vec2(-0.12, -0.18), vec2(0.045, 0.03)), box(q, vec2(0.09, -0.155), vec2(0.04, 0.025))))
		} else {
			d = min(d, person(q, vec2(0.3, -0.02), vec2(0.32, -0.26), 0.095))
			// The basket, with the tails of what he caught.
			d = min(d, box(q, vec2(-0.3, -0.09), vec2(0.13-0.2*(q.y+0.09), 0.09)))
			caught := instanceData(8)
			for i := 0; i < 3; i++ {
				if float(i) < caught-0.5 {
					at := vec2(-0.39+0.09*float(i), -0.17)
					tail := at + vec2(0.02*float(i-1), -0.09)
					d = min(d, stroke(q, at, tail, 0.03, 0.012))
					d = min(d, min(stroke(q, tail, tail+vec2(-0.045, -0.05), 0.012, 0.012), stroke(q, tail, tail+vec2(0.045, -0.05), 0.012, 0.012)))
				}
			}
			hand := vec2(0.52, -0.2)
			d = min(d, stroke(q, vec2(0.33, -0.21), hand, 0.03, 0.022))
			if act < -0.5 {
				// On the way he sculls, with the rod laid up.
				d = min(d, stroke(q, vec2(-0.55, -0.22+0.04*swing), vec2(-1.12, 0.24+0.05*cos(beat)), 0.012, 0.028))
				d = min(d, stroke(q, hand, vec2(-0.75, -0.62), 0.011, 0.007))
			} else {
				tug := smoothstep(0, 0.06, act) * (1 - smoothstep(0.55, 0.7, act))
				tip := vec2(1.32-0.06*tug, -0.72+0.2*tug+0.03*tug*sin(beat*9))
				bend := vec2(0.98, -0.6+0.03*tug)
				d = min(d, min(stroke(q, hand, bend, 0.013, 0.01), stroke(q, bend, tip, 0.01, 0.006)))
				// The line's end: in the water, up with the fish, over the
				// basket, and out again.
				end := vec2(1.3, 0.2)
				end = mix(end, vec2(1.24, -0.22), smoothstep(0.25, 0.55, act))
				end = mix(end, vec2(-0.28, -0.3), smoothstep(0.55, 0.8, act))
				end = mix(end, vec2(1.3, 0.2), smoothstep(0.84, 1, act))
				pale = min(pale, stroke(q, tip, end, 0.008, 0.008))
				if act > 0.25 && act < 0.82 {
					wag := 0.35 * sin(beat*11)
					f := q - end - vec2(0, 0.1)
					f = vec2(f.x*cos(wag)-f.y*sin(wag), f.x*sin(wag)+f.y*cos(wag))
					d = min(d, (length(f*vec2(2.1, 1))-0.1)*0.6)
					d = min(d, max(abs(f.x)-(f.y-0.06)*0.7, max(0.06-f.y, f.y-0.17)))
				} else {
					// The float bobs in its rings.
					ring := length((q-vec2(1.3, 0.21))*vec2(1, 3.4))
					wide := fract(beat*0.16) * 0.34
					pale = min(pale, max(abs(ring-wide)-0.03, wide-0.3))
					d = min(d, length(q-vec2(1.3, 0.17+0.015*swing+0.05*tug))-0.026)
				}
			}
			lamp = 1
		}
		// Broken lines of it in the water.
		if p.y > 0.17 {
			row := (p.y - 0.17) * 9
			along := abs(q.x + 0.12*sin(floor(row)*2.4+beat*0.6))
			pale = min(pale, max(along-0.92+0.17*floor(row), abs(fract(row)-0.5)/9-0.022))
			if row > 4 {
				pale = max(pale, 0.1)
			}
		}
	}
	a := clamp(0.5-d*size*pixelScale(), 0, 1)
	a = max(a, 0.42*clamp(0.5-pale*size*pixelScale(), 0, 1))
	c := vec4(Ink.rgb, 1) * a * min(Ink.a*instanceData(5), 1)
	if lamp*Lamp.a > 0 {
		// By night a lantern hangs at the bow, and lies on the water.
		at := p - vec2(0.7*face, -0.3)
		light := 0.3*exp(-dot(at, at)*9) + 0.95*exp(-dot(at, at)*420)
		low := p - vec2(0.7*face, 0.33)
		light += 0.16 * exp(-dot(low*vec2(3.4, 5), low*vec2(3.4, 5)))
		light *= Lamp.a * instanceData(5)
		c = vec4(Lamp.rgb, 1)*light + c*(1-light)
	}
	return c
}
`)
})

// inkFigure is a bird, or a boat, about x and y in the window's DIPs. turn is
// how far a bird's wings are up, from -1 to 1, or the way a boat faces, which
// passes through 0 as it turns about.
type inkFigure struct {
	kind                    int
	x, y, size, turn, alpha float32
	// beat is where the oars are in their stroke. act is how far a ferryman is
	// into his greeting, or an angler through landing a fish, -1 on the way.
	beat, act float32
	// caught is how many fish lie in the angler's basket.
	caught int
}

// Each round of inkRound seconds the boats have their errands. Two cross from
// either side, meet in the middle, stay for a word and go on. A third goes out
// to fish, and turns home when it has caught two or three.
const (
	inkRound               = 176.0
	inkMeet, inkPart       = 40.0, 58.0
	inkCast, inkFishFor    = 38.0, 27.0
	inkLand, inkTurnsAbout = 6.0, 4.0
	inkAway                = 42.0
)

// inkBoats are the boats of the moment, the farthest first.
func (now sceneMoment) inkBoats() []inkFigure {
	t := now.seconds * now.choice.speed
	if now.seconds == 0 {
		// A picture that stands still has them met, and the angler at his rod.
		t = inkMeet + 6
	}
	round := int(t / inkRound)
	t -= float64(round) * inkRound
	noise := func(k int) float64 { return rainNoise(round, 320+k) }
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	size := min(max(h*0.04, 19), 44)
	// come and leave are how far a boat is from the window's edge to where it stops, which
	// it comes up to slowly and leaves as slowly.
	come := func(from, to float64) float64 {
		return 1 - math.Pow(1-min(max((t-from)/(to-from), 0), 1), 1.5)
	}
	leave := func(from, to float64) float64 { return math.Pow(min(max((t-from)/(to-from), 0), 1), 1.5) }
	out := 1.6 * size
	boat := func(kind int, x, y, big, turn, beat, act float64) inkFigure {
		return inkFigure{kind: kind, x: now.sheet.X + float32(x), y: now.sheet.Y + float32(h*y+0.03*size*math.Sin(t*0.9+float64(kind)*2)),
			size: float32(size * big), turn: float32(turn), alpha: 0.85, beat: float32(beat), act: float32(act)}
	}

	// The two that meet, bow to bow.
	middle := w * (0.46 + 0.1*noise(0))
	greet := easeIn((t-inkMeet)/2) * easeIn((inkPart-t)/2)
	cross := func(kind int, way, y, late float64) inkFigure {
		edge, far := -out, w+out
		if way < 0 {
			edge, far = far, edge
		}
		stop := middle - way*1.12*size
		x := edge + (stop-edge)*come(late, inkMeet-1+late/2)
		if t > inkPart {
			x = stop + (far-stop)*leave(inkPart, inkPart+inkAway+late)
		}
		return boat(kind, x, y, 1, way, t*1.7+late, greet)
	}
	way := 1.0
	if noise(1) < 0.5 {
		way = -1
	}
	boats := []inkFigure{cross(inkSkiff, -way, 0.838, 3), cross(inkFerry, way, 0.846, 0)}

	// The angler, who keeps to one side and nearer.
	side, spot := 1.0, w*(0.2+0.08*noise(2))
	if noise(3) < 0.5 {
		side, spot = -1, w-spot
	}
	edge := w/2 - side*(w/2+out)
	want := 2 + int(2*noise(4))
	done := inkCast + float64(want)*inkFishFor + 3
	x, turn, act, caught := edge+(spot-edge)*come(8, inkCast), side, -1.0, 0
	if fishing := t - inkCast; fishing > 0 && t < done {
		act = 0
		for k := range want {
			// A bite comes when it comes.
			bite := (float64(k) + 0.35 + 0.35*noise(5+k)) * inkFishFor
			if gone := (fishing - bite) / inkLand; gone > 0.8 {
				caught++
				if gone < 1 {
					act = gone
				}
			} else if gone > 0 {
				act = gone
			}
		}
	} else if t >= done {
		caught = want
		turn = side * math.Cos(math.Pi*easeIn((t-done)/inkTurnsAbout))
		x = spot + (edge-spot)*leave(done+inkTurnsAbout-1, done+inkTurnsAbout+36)
	}
	angler := boat(inkAngler, x, 0.905, 1.12, turn, t*1.9, act)
	angler.caught = caught
	return append(boats, angler)
}

// inkFigures are the boats and the birds of the moment.
func (now sceneMoment) inkFigures() []inkFigure {
	sheet, t := now.sheet, now.seconds*now.choice.speed
	w, h := float64(sheet.W), float64(sheet.H)
	figures := now.inkBoats()
	turn := int(t / inkFlight)
	flown := (t - float64(turn)*inkFlight) / inkCrossing
	if now.seconds == 0 {
		flown = 0.3
	}
	if flown >= 1 {
		return figures
	}
	heading := 1.0
	if rainNoise(turn, 301) < 0.5 {
		heading = -1
	}
	count := min(int((4+5*rainNoise(turn, 302))*math.Sqrt(now.choice.amount)+0.5), 16)
	lead := flown*(w+500) - 60
	if heading < 0 {
		lead = w - lead
	}
	high := h * (0.13 + 0.14*rainNoise(turn, 303))
	for i := range count {
		// They fly in a loose wedge, one side longer than the other.
		rank, side := float64((i+1)/2), 1.0
		if i%2 == 1 {
			side = -0.8
		}
		x := lead - heading*(rank*19+5*rainNoise(i, 304+turn)) + 3*math.Sin(t*0.5+float64(i))
		y := high + side*rank*8.5 + 4*rainNoise(i, 305+turn) - flown*h*0.05 + 5*math.Sin(t*0.23+0.4*float64(i))
		figures = append(figures, inkFigure{x: sheet.X + float32(x), y: sheet.Y + float32(y), size: float32(4.6 + 1.6*rainNoise(i, 306)),
			turn: float32(math.Sin(t*(4.2+0.8*rainNoise(i, 307)) + 6*rainNoise(i, 308))), alpha: 0.75})
	}
	return figures
}

func paintInk(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	sheet, fast, night := now.sheet, p.Accelerated(), p.Theme().Dark
	wash := strength * float32(math.Sqrt(now.choice.amount))
	clipPaint(p, r, panelRadius(p, r, sheet), func() {
		if fast {
			aspect := sheet.W / max(sheet.H, 1)
			// Painting them takes a while, too long for each step of a resize.
			if inkNight != night || math.Abs(float64(inkAspect-aspect)) > 0.02*float64(aspect) {
				inkAspect, inkNight = aspect, night
				dark := float32(0)
				if night {
					dark = 1
				}
				inkHills().Draw(p, safeCanvas(func(cp *ui.Painter) {
					inkHillShader().Draw(cp, ui.Rect{W: inkW, H: inkH}, shader.Options{Uniforms: map[string]any{"Aspect": aspect, "Night": dark, "Ranges": inkRanges}})
				}))
			}
			look := inkShader()
			if night {
				look = inkNightShader()
			}
			look.Draw(p, sheet, shader.Options{Images: [4]*ui.Bitmap{inkHills().Bitmap()}, Uniforms: map[string]any{
				"Tints": tintValues(tints), "Seconds": float32(math.Mod(now.seconds*now.choice.speed, 36000)), "Aspect": aspect, "Strength": wash}})
		} else {
			paintInkSimply(p, sheet, tints, wash, night)
		}
		ink, lamp := tints[3].Alpha(min(0.8*strength, 1)), s.Hex("#ffb45e").Alpha(0)
		if night {
			ink = tints[3].Alpha(min(0.6*strength, 1))
			lamp = s.Hex("#ffb45e").Alpha(min(strength, 1))
		}
		markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
		for _, f := range now.inkFigures() {
			reach := f.size*1.5 + 1
			if f.x+reach < r.X || f.y+reach < r.Y || f.x-reach > r.X+r.W || f.y-reach > r.Y+r.H {
				continue
			}
			if !fast {
				f.draw(p, ink.Alpha(f.alpha))
				continue
			}
			x, y := batchQuad(p.Scale(), f.x-reach, f.y-reach, f.x+reach, f.y+reach)
			markBatch.data = append(markBatch.data, float32(f.kind), f.x-x, f.y-y, f.size, f.turn, f.alpha, f.beat, f.act, float32(f.caught))
		}
		if len(markBatch.rects) > 0 {
			inkFigureShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 9},
				shader.Options{Uniforms: map[string]any{"Ink": ink, "Lamp": lamp}})
		}
	})
}

// draw paints the bird or the boat simply, where there is no GPU.
func (f inkFigure) draw(p *ui.Painter, ink s.Color) {
	at := func(x, y float32) [2]float32 { return [2]float32{f.x + x*f.size, f.y + y*f.size} }
	if f.kind != inkBird {
		p.StrokePolyline([][2]float32{at(-1, -0.12), at(-0.6, 0.06), at(0.6, 0.06), at(1, -0.12)}, f.size*0.16, ink)
		p.StrokePolyline([][2]float32{at(-0.6*f.turn, 0), at(-0.58*f.turn, -0.55)}, f.size*0.13, ink)
		return
	}
	p.StrokePolyline([][2]float32{at(-1, 0.12-0.42*f.turn), at(-0.48, -0.06-0.3*f.turn), at(0, 0), at(0.48, -0.06-0.3*f.turn), at(1, 0.12-0.42*f.turn)}, 1, ink)
}

// paintInkSimply washes three ridges in, in strips, where there is no GPU.
func paintInkSimply(p *ui.Painter, sheet ui.Rect, tints [4]s.Color, strength float32, night bool) {
	const wide = 6
	if size := sheet.H * 0.036; night {
		p.Fill(ui.Rect{X: sheet.X + sheet.W*0.735 - size, Y: sheet.Y + sheet.H*0.2 - size, W: 2 * size, H: 2 * size}, tints[2].Alpha(min(0.8*strength, 1)), size)
	}
	for layer := range 3 {
		n := float64(layer)
		for left := float32(0); left < sheet.W; left += wide {
			x := float64(left) / 260 * (1.4 - 0.25*n)
			tall := 0.5 + 0.3*math.Sin(x+n*2.1) + 0.16*math.Sin(x*2.3+n*4) + 0.04*math.Sin(x*7.1+n)
			top := sheet.H * float32(0.5+0.13*n-0.24*tall)
			p.FillGradient(ui.Rect{X: sheet.X + left, Y: sheet.Y + top, W: wide, H: sheet.H * 0.24},
				ui.LinearGradient{From: tints[min(layer, 1)].Alpha(min(float32(0.16+0.08*n)*strength, 1)), To: tints[0].Alpha(0), Angle: 180}, 0)
		}
	}
}

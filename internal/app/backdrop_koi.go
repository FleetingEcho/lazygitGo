package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The koi pond is seen from straight above: light plays on the water, koi go
// their rounds in it, and lotus leaves with a flower or two float over them in the
// corners. A koi follows its own way with its whole body, so it bends as it turns.
// Now and then one comes up, and leaves a ring on the water.

// koiThing is something in the pond, about x and y in the window's DIPs.
type koiThing struct {
	kind                     koiKind
	x, y, size, angle, alpha float32
	// curve is how far aside a koi's tail is, in lengths of the koi, and beat how
	// far it is in its stroke. On a ring, curve is how far it has spread.
	curve, beat float32
	// coat is which koi it is, and seed its markings or the shape of a leaf.
	coat int
	seed float32
}

type koiKind uint8

const (
	koiFish koiKind = iota
	// koiShade and koiPadShade are the shadows of a koi and a leaf in the water.
	koiShade
	koiPad
	koiPadShade
	koiFlower
	koiRing
)

const (
	// koiArea is the water for each koi, in square DIPs, and maxKoi bounds them.
	koiArea, maxKoi = 150000, 40
	// koiRingEvery is how often one comes up, and koiRingLasts how long its ring
	// is to be seen, in seconds.
	koiRingEvery, koiRingLasts = 5.0, 4.5
)

const koiWaterW, koiWaterH = 960, 540

// koiWater holds the water of the moment koiWatered. It is soft, so it is worked
// out once for all panels, on a small canvas.
var koiWater = sync.OnceValue(func() *ui.Canvas { return ui.NewCanvas(koiWaterW, koiWaterH) })

var koiWatered struct {
	seconds float64
	size    [2]float32
	tints   [4]s.Color
}

var koiWaterShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Seconds float
var Size vec2

func hash2(p vec2) vec2 {
	q := fract(vec3(p.x, p.y, p.x) * vec3(0.1031, 0.1030, 0.0973))
	q += dot(q, q.yzx+33.33)
	return fract((q.xx + q.yz) * q.zy)
}

// web is the net of light that waves throw on the ground of a pond: bright
// where it is far from all of the points that wander about, one to each unit.
func web(p vec2, t float) float {
	i := floor(p)
	f := p - i
	near := 1.0
	for y := -1; y <= 1; y++ {
		for x := -1; x <= 1; x++ {
			cell := vec2(float(x), float(y))
			at := cell + 0.5 + 0.42*sin(t+6.2831853*hash2(i+cell)) - f
			near = min(near, dot(at, at))
		}
	}
	return near * near
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	at := q * Size / 190
	// It lies askew, for the net to line up with nothing.
	at = vec2(at.x*0.88-at.y*0.47, at.x*0.47+at.y*0.88)
	at += 0.35 * vec2(sin(at.y*0.7+Seconds*0.11), cos(at.x*0.6-Seconds*0.09))
	net := web(at*1.35+40, Seconds*0.55)*0.75 + web(at*2.3+90, Seconds*0.7+3)*0.35
	slow := 0.5 + 0.5*sin(at.x*0.9+Seconds*0.07)*sin(at.y*1.1-Seconds*0.05)
	deep := 0.3 + 0.1*slow
	light := min(net, 1) * (0.16 + 0.26*slow)
	return vec4(Tints[0].rgb, 1)*deep*(1-light) + vec4(Tints[1].rgb, 1)*light
}
`)
})

// koiShader draws what is in the pond.
var koiShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Strength float
var Night float
` + inkNoise + `
// over lays b on a, both premultiplied.
func over(a, b vec4) vec4 {
	return b + a*(1-b.a)
}

// koi is the fish at u, back from its nose, and v, to its side, in its lengths.
func koi(u, v float, coat int, seed, px float) vec4 {
	side := abs(v)
	h := clamp(u/0.8, 0, 1)
	wide := 0.262*pow(h, 0.52)*pow(1-h, 0.78) + 0.016*smoothstep(0, 0.1, h)
	white := vec3(0.97, 0.95, 0.91)
	red := vec3(0.89, 0.27, 0.13)
	black := vec3(0.13, 0.14, 0.18)
	base := white
	mark := red
	if coat == 1 {
		base = vec3(0.96, 0.74, 0.3)
		mark = vec3(0.98, 0.84, 0.5)
	} else if coat == 3 {
		base = vec3(0.93, 0.42, 0.16)
		mark = vec3(0.97, 0.58, 0.26)
	} else if coat == 4 {
		mark = black
	}
	c := vec4(0)
	// The fins are thin, and rayed.
	fin := mix(mix(base, mark, 0.45), white, mix(0.05, 0.4, Night)) * mix(0.88, 1, Night)
	if u > 0.7 && u < 1.03 {
		g := clamp((u-0.72)/0.3, 0, 1)
		half := 0.014 + 0.135*pow(g, 1.25)
		// The end is forked.
		end := 0.86 + 0.16*min(side/0.12, 1)
		ray := 0.75 + 0.25*sin(v/max(half, 0.01)*11)
		a := (1 - smoothstep(-px, px, side-half)) * (1 - smoothstep(-0.02-px, px, u-end))
		c = vec4(fin, 1) * a * ray * mix(0.85, 0.45, g) * smoothstep(0.7, 0.74, u)
	}
	for k := 0; k < 2; k++ {
		// A pair by the head, and a small one behind it.
		root := vec2(0.225, 0.075)
		long := 0.165
		if k == 1 {
			root = vec2(0.5, 0.06)
			long = 0.085
		}
		p := vec2(u, side) - root
		q := vec2(p.x*0.72+p.y*0.69, p.y*0.72-p.x*0.69) / long
		g := clamp(q.x, 0, 1)
		half := (0.12 + 0.44*g) * sqrt(max(1-g*g*g*g, 0))
		a := (1 - smoothstep(-px/long, px/long, abs(q.y)-half)) * smoothstep(-0.05, 0.05, q.x) * (1 - smoothstep(0.94, 1, q.x))
		ray := 0.86 + 0.14*sin(atan2(q.y, q.x+0.25)*16)
		c = over(c, vec4(fin, 1)*a*ray*0.6)
	}
	body := 1 - smoothstep(-px, px, side-wide)
	body *= smoothstep(-px, px, u) * (1 - smoothstep(0.76, 0.81, u))
	if body > 0 {
		tint := base
		spot := noise(vec2(u*6.5+seed, v*7+seed*3.7)) + 0.22*(noise(vec2(u*19+seed, v*19+7))-0.5)
		tint = mix(tint, mark, smoothstep(0.47, 0.52, spot))
		if coat == 2 {
			dark := noise(vec2(u*11+seed*1.7+31, v*13+seed))
			tint = mix(tint, black, smoothstep(0.68, 0.73, dark)*smoothstep(0.12, 0.2, u))
		}
		// Round: darker to the sides, with a wet light along the back.
		r := side / max(wide, 0.002)
		tint *= 1 - 0.38*r*r*r
		scale := sin(u*150+3*cos(v*130)) * smoothstep(0.2, 0.3, u) * smoothstep(0.75, 0.6, u)
		tint *= 1 + 0.045*scale
		tint += 0.1 * exp(-(v+0.022)*(v+0.022)/0.0003) * smoothstep(0.1, 0.25, u) * smoothstep(0.7, 0.4, u)
		// The fin on its back lies down along it.
		back := smoothstep(0.3, 0.36, u) * (1 - smoothstep(0.52, 0.6, u))
		tint = mix(tint, fin*0.72, back*0.6*(1-smoothstep(0.005, 0.012+px, side)))
		eye := length(vec2(u-0.075, side-0.058))
		tint = mix(tint, black, 1-smoothstep(0.009, 0.013+px, eye))
		c = over(c, vec4(clamp(tint, 0, 1), 1)*body)
	}
	return c
}

// pad is how much of a lotus leaf is at p, in its radii, blurred by soft.
func pad(p vec2, seed, soft float) float {
	r := length(p)
	a := atan2(p.y, p.x)
	rim := 0.95 + 0.028*sin(5*a+seed) + 0.018*sin(9*a+seed*2.3)
	v := 1 - smoothstep(-soft, soft, r-rim)
	// It is slit from its rim to near the middle.
	slit := abs(p.y) - 0.13*max(p.x-0.1, 0)
	if p.x > 0.05 {
		v *= smoothstep(-soft, soft, slit)
	}
	return v
}

func leaf(p vec2, seed, px float) vec4 {
	r := length(p)
	a := atan2(p.y, p.x)
	tint := mix(Tints[3].rgb, Tints[2].rgb, smoothstep(0, 1, r)*0.75)
	tint *= 0.93 + 0.14*noise(p*4+seed)
	// The veins fork on their way to the rim.
	vein := abs(sin(a*7.5+seed)) * r
	tint = mix(tint, Tints[3].rgb*1.25, 0.5*(1-smoothstep(0.012, 0.035+px, vein))*smoothstep(1, 0.6, r))
	tint = mix(tint, Tints[3].rgb*1.2, 0.5*(1-smoothstep(0.03, 0.07+px, r)))
	tint *= 1 + 0.22*smoothstep(0.86, 0.95, r)
	// The light falls on it from the upper left, turned with the leaf.
	tint *= 1 + 0.1*sin(a*2+seed)*r
	return vec4(clamp(tint, 0, 1), 1) * pad(p, seed, px)
}

// flower is a lotus of p in its radii, seen from above.
func flower(p vec2, seed, px float) vec4 {
	c := vec4(0)
	for k := 0; k < 4; k++ {
		ring := float(k)
		long := 1 - 0.19*ring
		// A petal is a sector of its ring, which is turned from the one below.
		a := atan2(p.y, p.x) + ring*0.41 + seed
		a = mod(a+31.41592654, 0.78539816) - 0.39269908
		r := length(p)
		x := r * cos(a) / long
		y := abs(r * sin(a) / long)
		h := clamp(x, 0, 1)
		wide := 0.36 * pow(h, 0.7) * pow(max(1-h*h*h, 0), 0.6)
		v := (1 - smoothstep(-px, px, y-wide)) * smoothstep(0, 0.1, x) * (1 - smoothstep(0.96-px, 0.98, x))
		tint := mix(vec3(0.99, 0.93, 0.9), vec3(0.93, 0.46, 0.6), smoothstep(0.35, 1.05, h))
		tint *= 0.84 + 0.05*ring + 0.08*smoothstep(0.9, 0.2, y/max(wide, 0.01))
		c = over(c, vec4(tint, 1)*v)
	}
	r := length(p)
	stamen := 0.8 + 0.2*sin(atan2(p.y, p.x)*22)
	c = over(c, vec4(vec3(0.96, 0.76, 0.32)*stamen, 1)*(1-smoothstep(0.2, 0.24+px, r)))
	return over(c, vec4(0.72, 0.76, 0.36, 1)*(1-smoothstep(0.11, 0.12+px, r)))
}

func Fragment(dst vec4, pos vec2) vec4 {
	kind := int(instanceData(0) + 0.5)
	size := instanceData(3)
	alpha := instanceData(5) * Strength
	beat := instanceData(7)
	seed := instanceData(9)
	turn := instanceData(4)
	p := (pos - vec2(instanceData(1), instanceData(2))) / size
	px := 0.7 / (pixelScale() * size)
	facing := vec2(cos(turn), sin(turn))
	at := vec2(dot(p, facing), dot(p, vec2(-facing.y, facing.x)))
	// By night all is dimmer, and takes the color of the water.
	dim := mix(vec3(1), vec3(0.74, 0.8, 0.86), Night)
	if kind <= 1 {
		u := -at.x
		bend := instanceData(6)
		// The stroke runs down the body and is widest at the tail.
		sway := 0.012 + 0.075*u*u
		mid := bend*u*u + sway*sin(beat-4.6*u)
		slope := 2*bend*u - sway*4.6*cos(beat-4.6*u)
		v := (at.y - mid) / sqrt(1+slope*slope)
		if kind == 1 {
			c := koi(u, v, 0, 0, 0.035)
			return vec4(0, 0, 0, 1) * c.a * alpha * mix(0.6, 1, Night)
		}
		c := koi(u, v, int(instanceData(8)+0.5), seed, px)
		return vec4(c.rgb*dim, c.a) * min(alpha, 1)
	}
	if kind == 2 {
		return leaf(at, seed, px) * min(alpha, 1)
	}
	if kind == 3 {
		return vec4(0, 0, 0, 1) * pad(at, seed, 0.09) * alpha
	}
	if kind == 4 {
		c := flower(at, seed, px)
		return vec4(c.rgb*dim, c.a) * min(alpha, 1)
	}
	// Rings, one within the other, paler as they spread.
	r := length(p)
	spread := instanceData(6)
	v := 0.0
	for k := 0; k < 3; k++ {
		ring := spread - 0.2*float(k)
		if ring > 0 {
			off := (r - ring) * size
			v += exp(-off*off/2.5) * (1 - 0.3*float(k)) * smoothstep(0, 0.1, ring)
		}
	}
	lit := 0.65 + 0.35*sin(atan2(p.y, p.x)+2.4)
	return vec4(Tints[1].rgb, 1) * min(v*lit*alpha, 1)
}
`)
})

// koiMoment is what layOutKoi last laid out, which every panel shows a part of.
var koiMoment struct {
	of     sceneMoment
	things []koiThing
}

// koiLong is how long koi i is, in DIPs.
func koiLong(i int) float64 { return 88 + 58*rainNoise(i, 960) }

// koiWay is where koi i is at a moment, in DIPs from the window's corner. Each goes
// round and round, on a round that shifts and changes its shape all the time.
func (now sceneMoment) koiWay(i int, t float64) (x, y float64) {
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	noise := func(k int) float64 { return rainNoise(i, 970+k) }
	phase := func(k int) float64 { return 2 * math.Pi * noise(k) }
	rx, ry := w*(0.2+0.24*noise(1)), h*(0.26+0.17*noise(3))
	// They swim at the same pace on a wide round and a narrow one.
	pace := (24 + 16*noise(5)) / max(math.Sqrt((rx*rx+ry*ry)/2), 1)
	rx += 0.05 * w * math.Sin(0.023*t+phase(2))
	ry += 0.05 * h * math.Sin(0.029*t+phase(4))
	if i%3 == 1 {
		pace = -pace
	}
	round := pace*t + phase(6) + 0.25*math.Sin(0.05*t+phase(7))
	x = w*(0.5+0.11*math.Sin(0.019*t+phase(8))) + rx*math.Cos(round)
	y = h*(0.5+0.09*math.Sin(0.017*t+phase(9))) + ry*math.Sin(round) + 0.05*h*math.Sin(2*round+phase(10))
	return x, y
}

func (now sceneMoment) layOutKoi(things []koiThing) []koiThing {
	t := now.seconds * now.choice.speed
	left, top := float64(now.sheet.X), float64(now.sheet.Y)
	add := func(kind koiKind, x, y, size, angle, alpha float64) *koiThing {
		things = append(things, koiThing{kind: kind, x: float32(left + x), y: float32(top + y), size: float32(size), angle: float32(angle), alpha: float32(alpha)})
		return &things[len(things)-1]
	}
	count := min(max(now.perArea(koiArea), 1), maxKoi)
	for _, kind := range [2]koiKind{koiShade, koiFish} {
		for i := range count {
			long := koiLong(i)
			x, y := now.koiWay(i, t)
			bx, by := now.koiWay(i, t-0.2)
			heading := math.Atan2(y-by, x-bx)
			// Its tail is still about where its nose was a while ago.
			speed := max(math.Hypot(x-bx, y-by)/0.2, 1)
			tx, ty := now.koiWay(i, t-0.8*long/speed)
			sin, cos := math.Sincos(heading)
			curve := min(max(((ty-y)*cos-(tx-x)*sin)/long, -0.35), 0.35)
			// deep is how far down it is, from 0 to 1.
			deep := 0.5 + 0.5*math.Sin(0.07*t+2*math.Pi*rainNoise(i, 961))
			alpha, off := 0.96-0.42*deep, 1.0
			if kind == koiShade {
				alpha, off = 0.3, 0
				x, y = x+7+12*(1-deep), y+10+16*(1-deep)
			}
			fish := add(kind, x, y, long*(1-0.08*deep), heading, alpha)
			fish.curve, fish.coat, fish.seed = float32(curve), []int{0, 1, 2, 3, 0, 4}[i%6], float32(off*(3+40*rainNoise(i, 962)))
			fish.beat = float32(math.Mod((3.1+1.1*rainNoise(i, 963))*t+2*math.Pi*rainNoise(i, 964), 2*math.Pi))
		}
	}
	turn := int(t / koiRingEvery)
	for back := range 2 {
		if turn-back < 0 {
			break
		}
		began := float64(turn-back) * koiRingEvery
		gone := (t - began) / koiRingLasts
		if gone >= 1 {
			continue
		}
		x, y := now.koiWay(int(float64(count)*rainNoise(turn-back, 965)), began)
		add(koiRing, x, y, 46+26*rainNoise(turn-back, 966), 0, 0.5*(1-gone)*(1-gone)).curve = float32(math.Sqrt(gone))
	}
	return now.layOutLotus(things, t)
}

// koiPads are the leaves: where, in heights of the window from the corner of it
// that is named, and how large, in tenths of its height.
var koiPads = [...]struct {
	right, foot bool
	x, y, size  float64
	flower      bool
}{
	{true, true, 0.1, 0.13, 1.35, false},
	{false, false, 0.09, 0.07, 1.15, false},
	{true, true, 0.31, 0.05, 0.95, true},
	{true, true, 0.03, 0.36, 0.85, false},
	{false, false, 0.28, 0.03, 0.75, false},
	{false, true, 0.05, 0.08, 1.05, true},
	{true, true, 0.25, 0.23, 0.55, false},
	{false, false, 0.04, 0.27, 0.6, false},
	{true, false, 0.05, 0.05, 0.9, false},
	{false, true, 0.22, 0.03, 0.6, false},
	{true, false, 0.2, 0.02, 0.5, false},
}

// layOutLotus adds the leaves and flowers, which rock where they float.
func (now sceneMoment) layOutLotus(things []koiThing, t float64) []koiThing {
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	left, top := float64(now.sheet.X), float64(now.sheet.Y)
	unit := min(max(h, 480), 1300)
	count := min(max(int(math.Round(8*math.Sqrt(now.choice.amount))), 3), len(koiPads))
	for _, kind := range [3]koiKind{koiPadShade, koiPad, koiFlower} {
		for i, pad := range koiPads[:count] {
			if kind == koiFlower && !pad.flower {
				continue
			}
			noise := func(k int) float64 { return rainNoise(i, 990+k) }
			x, y, size := pad.x*unit, pad.y*unit, pad.size*unit*0.1
			if pad.right {
				x = w - x
			}
			if pad.foot {
				y = h - y
			}
			x += 5 * math.Sin(0.23*t+2*math.Pi*noise(1))
			y += 4 * math.Sin(0.19*t+2*math.Pi*noise(2))
			angle := 2*math.Pi*noise(3) + 0.06*math.Sin(0.15*t+2*math.Pi*noise(4))
			alpha := 0.94
			switch kind {
			case koiPadShade:
				x, y, alpha = x+0.12*size, y+0.17*size, 0.34
			case koiFlower:
				// It stands by its leaf, at the rim toward the middle.
				toward := 0.95
				if pad.right {
					toward = -toward
				}
				x, y, size = x+toward*size, y-0.95*size, size*0.6
				alpha = 1
			}
			things = append(things, koiThing{kind: kind, x: float32(left + x), y: float32(top + y), size: float32(size), angle: float32(angle), alpha: float32(alpha), seed: float32(6 * noise(5))})
		}
	}
	return things
}

// bounds is the box the thing shows in.
func (m koiThing) bounds() (x0, y0, x1, y1 float32) {
	x, y, reach := m.x, m.y, m.size*1.12+2
	if m.kind == koiFish || m.kind == koiShade {
		sin, cos := math.Sincos(float64(m.angle))
		x, y, reach = x-float32(cos)*m.size*0.5, y-float32(sin)*m.size*0.5, m.size*0.72+2
	}
	return x - reach, y - reach, x + reach, y + reach
}

func paintKoi(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	sheet, fast := now.sheet, shadersRun(p)
	if koiMoment.things == nil || koiMoment.of != now {
		koiMoment.of, koiMoment.things = now, now.layOutKoi(koiMoment.things[:0])
	}
	dark := float32(0)
	if p.Theme().Dark {
		dark = 1
	}
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	clipPaint(p, r, panelRadius(p, r, sheet), func() {
		if fast {
			water := koiWatered
			water.seconds, water.size, water.tints = math.Mod(now.seconds*now.choice.speed, 7200), [2]float32{sheet.W, sheet.H}, tints
			if water != koiWatered {
				koiWatered = water
				koiWater().Draw(p, safeCanvas(func(cp *ui.Painter) {
					koiWaterShader().Draw(cp, ui.Rect{W: koiWaterW, H: koiWaterH}, shader.Options{Uniforms: map[string]any{
						"Tints": tintValues(tints), "Seconds": float32(water.seconds), "Size": water.size}})
				}))
			}
			inkShow().Draw(p, sheet, shader.Options{Images: [4]*ui.Bitmap{koiWater().Bitmap()}, Uniforms: map[string]any{"Strength": min(strength, 1)}})
		} else {
			p.Fill(sheet, tints[0].Alpha(0.34*strength), 0)
		}
		for _, m := range koiMoment.things {
			x0, y0, x1, y1 := m.bounds()
			if x1 < r.X || y1 < r.Y || x0 > r.X+r.W || y0 > r.Y+r.H {
				continue
			}
			if !fast {
				m.draw(p, tints, strength)
				continue
			}
			x, y := batchQuad(p.Scale(), x0, y0, x1, y1)
			markBatch.data = append(markBatch.data, float32(m.kind), m.x-x, m.y-y, m.size, m.angle, m.alpha, m.curve, m.beat, float32(m.coat), m.seed)
		}
		if len(markBatch.rects) > 0 {
			koiShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 10},
				shader.Options{Uniforms: map[string]any{"Tints": tintValues(tints), "Strength": strength, "Night": dark}})
		}
	})
}

// koiCoats are the main colors of the koi, for where there is no GPU.
var koiCoats = [...]s.Color{s.Hex("#ee8a6a"), s.Hex("#efbd52"), s.Hex("#e7a48e"), s.Hex("#ea6c2c"), s.Hex("#c9c8c8")}

// draw paints the thing simply, where there is no GPU.
func (m koiThing) draw(p *ui.Painter, tints [4]s.Color, strength float32) {
	alpha := min(m.alpha*strength, 1)
	disc := func(size float32, ink s.Color) {
		p.Fill(ui.Rect{X: m.x - size, Y: m.y - size, W: 2 * size, H: 2 * size}, ink, size)
	}
	switch m.kind {
	case koiFish:
		sin, cos := math.Sincos(float64(m.angle))
		at := func(u, v float64) (x, y float32) {
			v += float64(m.curve)*u*u + (0.012+0.075*u*u)*math.Sin(float64(m.beat)-4.6*u)
			size := float64(m.size)
			return m.x + float32((-u*cos-v*sin)*size), m.y + float32((-u*sin+v*cos)*size)
		}
		var body ui.Path
		body.MoveTo(at(0, 0))
		for _, side := range [2][][2]float64{{{0.08, 0.07}, {0.3, 0.105}, {0.55, 0.07}, {0.76, 0.018}, {1, 0.12}}, {{0.88, 0}, {1, -0.12}, {0.76, -0.018}, {0.55, -0.07}, {0.3, -0.105}, {0.08, -0.07}}} {
			for _, point := range side {
				body.LineTo(at(point[0], point[1]))
			}
		}
		p.FillPath(body.Close(), koiCoats[m.coat].Alpha(alpha))
	case koiPad:
		disc(m.size*0.95, tints[2].Alpha(alpha))
	case koiFlower:
		disc(m.size*0.8, s.Hex("#ee9ab0").Alpha(alpha))
		disc(m.size*0.22, s.Hex("#f5c252").Alpha(alpha))
	case koiRing:
		var ring ui.Path
		p.StrokePath(ring.Circle(m.x, m.y, m.size*m.curve+1), 1, tints[1].Alpha(alpha))
	}
}

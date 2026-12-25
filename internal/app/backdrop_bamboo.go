package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The bamboo shadows are those that bamboo outside throws on a paper window:
// by night in the light of the moon, by day in that of a low sun. The stems stand
// to the left and the right and leave the middle clear. The farther one is from the
// paper, the paler and softer is its shadow. Wind goes through them all, and
// comes and goes; the stems give way slowly and each leaf trembles.

// bambooInk is one shadow from a to b, in the window's DIPs.
type bambooInk struct {
	kind                  bambooKind
	ax, ay, bx, by, width float32
	// soft is how blurred it is, and bend how far a leaf bows to its side.
	soft, bend, alpha float32
}

type bambooKind uint8

const (
	// bambooStem is a stem from one joint to the next, bambooTwig a thin branch.
	bambooStem bambooKind = iota
	bambooTwig
	bambooLeaf
)

// maxBambooStems bounds how many stems there are.
const maxBambooStems = 18

// bambooStands are where across the window the first stems stand. The rest stand
// by chance, near its sides too.
var bambooStands = [...]float64{0.93, 0.07, 0.8, 0.985, 0.19, 0.015}

// bambooShader draws shadows.
var bambooShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Ink vec4

func Fragment(dst vec4, pos vec2) vec4 {
	kind := instanceData(0)
	a := vec2(instanceData(1), instanceData(2))
	along := vec2(instanceData(3), instanceData(4)) - a
	width := instanceData(5)
	soft := instanceData(6) + 0.6/pixelScale()
	long := max(length(along), 0.001)
	dir := along / long
	p := pos - a
	x := dot(p, dir)
	y := dot(p, vec2(-dir.y, dir.x))
	h := clamp(x/long, 0, 1)
	wide := width
	if kind > 1.5 {
		// A leaf is widest near its foot and runs out in a long point.
		y -= instanceData(7) * 4 * h * (1 - h)
		wide = width * 2.2 * pow(h, 0.6) * pow(1-h, 1.1)
	} else if kind < 0.5 {
		// A stem swells at its joints, with a fine gap between two of them.
		end := min(x, long-x)
		wide = width * (1 + 0.2*exp(-max(end, 0)/(0.5*width)))
	}
	v := 1 - smoothstep(-soft, soft, abs(y)-wide)
	v *= smoothstep(-soft, soft, x) * smoothstep(-soft, soft, long-x)
	// What is thinner than its blur is pale.
	v *= clamp(1.6*wide/soft, 0, 1)
	return vec4(Ink.rgb, 1) * min(Ink.a*instanceData(8), 1) * v
}
`)
})

// bambooLight lights the paper, most round where the moon or the sun stands, with
// a grain finer than one step of color that keeps the dark from banding.
var bambooLight = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Strength float

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	away := length((pos/size-vec2(0.64, 0.2))*vec2(size.x/size.y, 1))
	v := 0.4 + 0.45*exp(-away*away/0.35) + 0.35*exp(-away*away/0.03)
	tint := mix(Tints[0].rgb, Tints[1].rgb, exp(-away*away/0.08))
	grain := (fract(sin(dot(dst.xy, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 128
	v = clamp(v*Tints[0].a*Strength+grain, 0, 1)
	return vec4(tint, 1) * v
}
`)
})

// bambooMoment is what layOutBamboo last laid out, which every panel shows a part of.
var bambooMoment struct {
	of   sceneMoment
	inks []bambooInk
}

// bambooWind is how hard the wind blows at x, about -0.4 to 1.4: it leans on the
// stems from one side, in gusts that travel across the window.
func bambooWind(t, x float64) float64 {
	t -= x * 0.0012
	gust := 0.5 + 0.5*math.Sin(0.19*t)*math.Sin(0.083*t+1)
	return 0.45*gust + (0.25+0.6*gust)*(0.6*math.Sin(0.72*t)+0.4*math.Sin(1.13*t+2))
}

func (now sceneMoment) layOutBamboo(inks []bambooInk) []bambooInk {
	count := min(max(int(math.Round(6*now.choice.amount)), 1), maxBambooStems)
	// The soft ones far off lie behind the clear ones.
	for _, far := range [2]bool{true, false} {
		for i := range count {
			if (i%3 == 2) == far {
				inks = now.bambooStem(inks, i, far)
			}
		}
	}
	return inks
}

// bambooStem adds the shadow of stem i with all that grows on it.
func (now sceneMoment) bambooStem(inks []bambooInk, i int, far bool) []bambooInk {
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	t := now.seconds * now.choice.speed
	noise := func(k int) float64 { return rainNoise(i+3, 900+k) }
	unit := min(max(h/800, 0.75), 1.8)
	stand := 0.26 * noise(1)
	if i < len(bambooStands) {
		stand = bambooStands[i]
	} else if i%2 == 0 {
		stand = 1 - stand
	}
	// They lean toward the middle.
	inward := 1.0
	if stand > 0.5 {
		inward = -1
	}
	foot, tall := h*1.06, h*(1.12+0.12*noise(2))
	if i%4 == 1 || i%4 == 3 {
		tall = h * (0.7 + 0.22*noise(2))
	}
	lean, arc := inward*h*0.05*noise(3), inward*h*(0.05+0.07*noise(4))
	wind := bambooWind(t, stand*w+300*noise(5))
	at := func(up float64) (x, y float64) {
		// The higher up, the farther it gives way.
		return stand*w + lean*up + arc*up*up + wind*24*unit*up*up, foot - up*tall
	}
	soft, alpha, width := 0.8+0.8*noise(6), 0.8, (4.2+2.2*noise(7))*unit
	if far {
		soft, alpha, width = 4.5+2.5*noise(6), 0.42, width*1.25
	}
	add := func(kind bambooKind, ax, ay, bx, by, width, bend, alpha float64) {
		x, y := float64(now.sheet.X), float64(now.sheet.Y)
		inks = append(inks, bambooInk{kind: kind, ax: float32(x + ax), ay: float32(y + ay), bx: float32(x + bx), by: float32(y + by),
			width: float32(width), soft: float32(soft), bend: float32(bend), alpha: float32(alpha)})
	}
	// spray is the leaves at the end of a twig, which hang in a fan.
	spray := func(x, y, side float64, seed, leaves int, size float64) {
		for leaf := range leaves {
			noise := func(k int) float64 { return rainNoise(seed*8+leaf, 940+k) }
			fan := (float64(leaf)+0.5)/float64(leaves)*2 - 1
			tremble := (0.03 + 0.07*math.Abs(wind)) * math.Sin((1.7+1.5*noise(1))*t+2*math.Pi*noise(2))
			// Straight down is a quarter turn; the wind lifts them.
			angle := math.Pi/2 - side*0.55 - 0.95*fan + 0.3*(noise(3)-0.5) - 0.16*wind + tremble
			long := size * (0.75 + 0.5*noise(4)) * (1 - 0.2*math.Abs(fan))
			sin, cos := math.Sincos(angle)
			add(bambooLeaf, x, y, x+cos*long, y+sin*long, long*(0.062+0.02*noise(5)), long*0.07*(noise(6)-0.5+0.5*fan), alpha*(0.72+0.28*noise(7)))
		}
	}
	up, joint := 0.0, 0
	for up < 1 {
		next := min(up+(0.085+0.05*math.Sin(math.Pi*min(up+0.1, 1)))*h/tall, 1)
		ax, ay := at(up)
		bx, by := at(next)
		add(bambooStem, ax, ay-0.8, bx, by+0.8, width*(1-0.55*up), 0, alpha)
		up = next
		joint++
		if joint < 3 || noise(100+joint) < 0.18 {
			continue
		}
		side := 1.0
		if joint%2 == 0 {
			side = -1
		}
		seed := i*64 + joint*2
		long := (62 + 74*rainNoise(seed, 930)) * unit * (1.1 - 0.4*up)
		rise := 0.55 + 0.4*rainNoise(seed, 931) - 0.07*wind*side
		sin, cos := math.Sincos(rise)
		mx, my := bx+side*cos*long*0.55, by-sin*long*0.55
		// The twig bows under its leaves.
		ex, ey := bx+side*cos*long*1.05, by-sin*long*0.82
		add(bambooTwig, bx, by, mx, my, 0.95*unit, 0, alpha*0.9)
		add(bambooTwig, mx, my, ex, ey, 0.7*unit, 0, alpha*0.9)
		size := (52 + 22*rainNoise(seed, 932)) * unit
		spray(mx, my, side, seed, 3, size*0.85)
		spray(ex, ey, side, seed+1, 4+joint%2, size)
	}
	x, y := at(1)
	spray(x, y, inward, i*64+63, 5, 60*unit)
	return inks
}

// bounds is the box the shadow shows in.
func (ink bambooInk) bounds() (x0, y0, x1, y1 float32) {
	pad := ink.width*1.3 + ink.soft + abs32(ink.bend) + 2
	return min(ink.ax, ink.bx) - pad, min(ink.ay, ink.by) - pad, max(ink.ax, ink.bx) + pad, max(ink.ay, ink.by) + pad
}

func paintBamboo(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	sheet, fast, night := now.sheet, shadersRun(p), p.Theme().Dark
	// The light is faint, for the text to stand out from it, and the shadows
	// take most of it away again.
	light, dark := float32(0.34), float32(0.62)
	if night {
		light, dark = 0.42, 0.95
	}
	ink := tints[2].Alpha(min(dark*strength, 1))
	if bambooMoment.inks == nil || bambooMoment.of != now {
		bambooMoment.of, bambooMoment.inks = now, now.layOutBamboo(bambooMoment.inks[:0])
	}
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	clipPaint(p, r, panelRadius(p, r, sheet), func() {
		if fast {
			bambooLight().Draw(p, sheet, shader.Options{Uniforms: map[string]any{"Tints": tintValues(tints), "Strength": light * strength}})
		} else {
			p.Fill(sheet, tints[0].Alpha(0.6*light*strength), 0)
		}
		for _, m := range bambooMoment.inks {
			x0, y0, x1, y1 := m.bounds()
			if x1 < r.X || y1 < r.Y || x0 > r.X+r.W || y0 > r.Y+r.H {
				continue
			}
			if !fast {
				m.draw(p, ink)
				continue
			}
			x, y := batchQuad(p.Scale(), x0, y0, x1, y1)
			markBatch.data = append(markBatch.data, float32(m.kind), m.ax-x, m.ay-y, m.bx-x, m.by-y, m.width, m.soft, m.bend, m.alpha)
		}
		if len(markBatch.rects) > 0 {
			bambooShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 9},
				shader.Options{Uniforms: map[string]any{"Ink": ink}})
		}
	})
}

// draw paints the shadow simply, where there is no GPU.
func (m bambooInk) draw(p *ui.Painter, ink s.Color) {
	ink = ink.Alpha(float32(ink.A) / 255 * m.alpha)
	if m.kind != bambooLeaf {
		p.StrokePolyline([][2]float32{{m.ax, m.ay}, {m.bx, m.by}}, 2*m.width, ink)
		return
	}
	dx, dy := m.bx-m.ax, m.by-m.ay
	long := max(float32(math.Hypot(float64(dx), float64(dy))), 0.001)
	nx, ny := -dy/long, dx/long
	side := func(off float32) (x, y float32) {
		return m.ax + 0.35*dx + nx*off, m.ay + 0.35*dy + ny*off
	}
	var leaf ui.Path
	leaf.MoveTo(m.ax, m.ay)
	x, y := side(1.9*m.width + m.bend)
	leaf.QuadTo(x, y, m.bx, m.by)
	x, y = side(-1.9*m.width + m.bend)
	leaf.QuadTo(x, y, m.ax, m.ay)
	p.FillPath(leaf.Close(), ink)
}

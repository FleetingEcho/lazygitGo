package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The aurora is the one effect that colors a whole part of the window and not
// small things in it. It is kept light: it covers only the upper part, each
// point of it is worked out at once from a few waves, and as it moves slowly it
// is drawn half as often as the rest.

// auroraRate is how many pictures of it show in a second.
const auroraRate = 15

// auroraTall is the share of the window's height it hangs down.
const auroraTall = 0.72

var auroraShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Phase vec4
var Strength float

func curtain(x, y, low, tall, ray float) float {
	up := low - y
	return smoothstep(-0.035, 0.03, up) * exp(-max(up, 0)/tall) * ray
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := vec2(instanceData(2), instanceData(3))
	q := (pos - vec2(instanceData(0), instanceData(1))) / size
	x := q.x * size.x / 1000
	bend := sin(x*3.1+Phase.x) + 0.45*sin(x*7.3-Phase.y)
	fine := 0.6*sin(x*43+5*bend+Phase.z) + 0.4*sin(x*97-7*bend-Phase.y)
	a := curtain(x, q.y, 0.66+0.09*bend, 0.22, 0.66+0.34*fine)
	b := curtain(x, q.y, 0.46-0.08*sin(x*2.9-Phase.z)+0.04*bend, 0.16, 0.66-0.34*fine)
	a *= 0.7 + 0.3*sin(x*1.9+Phase.w)
	b *= 0.6 + 0.4*sin(x*2.7-Phase.w+2)
	high := clamp((0.62-q.y)*1.9, 0, 1)
	light := mix(Tints[0].rgb, Tints[1].rgb, high)*a + mix(Tints[2].rgb, Tints[3].rgb, high)*b
	v := a + b
	// A grain finer than one step of color keeps the dark from banding.
	grain := (fract(sin(dot(pos, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 160
	alpha := clamp(v*0.72*Strength*smoothstep(0, 0.12, q.y+0.06)+grain*min(v*8, 1), 0, 0.7)
	return vec4(light/max(v, 0.001), 1) * alpha
}
`)
})

// auroraPhases are how far along its waves are.
func auroraPhases(t float64) [4]float64 {
	turn := func(pace float64) float64 { return math.Mod(pace*t, 2*math.Pi) }
	return [4]float64{turn(0.11), turn(0.17), turn(0.23), turn(0.07)}
}

func paintAurora(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	sky := now.sheet
	sky.H *= auroraTall
	if r.Y >= sky.Y+sky.H {
		return
	}
	phases := auroraPhases(now.seconds*now.choice.speed + 40)
	strength *= float32(math.Sqrt(now.choice.amount))
	p.Clip(r, panelRadius(p, r, now.sheet), func() {
		if !p.Accelerated() {
			paintAuroraSimply(p, sky, phases, tints, strength)
			return
		}
		markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
		x, y := batchQuad(p.Scale(), sky.X, sky.Y, sky.X+sky.W, sky.Y+sky.H)
		markBatch.data = append(markBatch.data, sky.X-x, sky.Y-y, sky.W, sky.H)
		phase := []float32{float32(phases[0]), float32(phases[1]), float32(phases[2]), float32(phases[3])}
		auroraShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 4},
			shader.Options{Uniforms: map[string]any{"Tints": tintValues(tints), "Phase": phase, "Strength": strength}})
	})
}

// paintAuroraSimply hangs it in broad strips, where there is no GPU.
func paintAuroraSimply(p *ui.Painter, sky ui.Rect, phases [4]float64, tints [4]s.Color, strength float32) {
	const wide = 16
	for left := float32(0); left < sky.W; left += wide {
		x := float64(left) / 1000
		bend := math.Sin(x*3.1+phases[0]) + 0.45*math.Sin(x*7.3-phases[1])
		low := float32(0.66+0.09*bend) * sky.H
		bright := float32(0.7+0.3*math.Sin(x*1.9+phases[3])) * 0.3 * strength
		p.FillGradient(ui.Rect{X: sky.X + left, Y: sky.Y, W: wide, H: low}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: tints[1].Alpha(0), At: 0}, {Color: tints[1].Alpha(bright * 0.4), At: 0.55}, {Color: tints[0].Alpha(bright), At: 0.95}, {Color: tints[0].Alpha(0), At: 1},
		}}, 0)
	}
}

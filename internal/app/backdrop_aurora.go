package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The aurora is curtains of light that stand on winding lines high over the
// ground, seen from below: each point of the sky gathers the light of many
// heights along the line of sight. That is a good deal of work for each point,
// so it is done on a canvas far smaller than the window, once for a picture,
// which the window and its panels then show enlarged. Nothing in it is sharp
// enough to miss the rest. As it moves slowly it is also drawn half as often as
// the other effects.

// auroraRate is how many pictures of it show in a second.
const auroraRate = 15

// auroraTall is the share of the window's height it takes up.
const auroraTall = 0.8

const auroraW, auroraH = 448, 160

var auroraSky = sync.OnceValue(func() *ui.Canvas { return ui.NewCanvas(auroraW, auroraH) })

// auroraShown is what the canvas holds.
var auroraShown struct {
	seconds float64
	aspect  float32
	tints   [4]s.Color
}

var auroraShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Seconds float
var Aspect float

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

// light is how bright a curtain burns over a point of the ground.
func light(p vec2) float {
	t := Seconds
	wind := vec2(noise(p*0.55+vec2(t*0.021, 3)), noise(p*0.55+vec2(9, -t*0.017))) - 0.5
	q := p + wind*2.6
	line := 1 - abs(2*noise(q*0.62+vec2(t*0.012, 40))-1)
	line *= line
	line *= line
	line *= line
	patchy := smoothstep(0.28, 0.75, noise(p*0.4+vec2(20-t*0.03, t*0.013)))
	rays := 0.45 + 0.55*noise(q*vec2(9, 5)+vec2(t*0.11, 0))
	return line * line * patchy * rays
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	look := normalize(vec3((q.x-0.5)*Aspect*1.15, 0.1+(1-q.y)*0.95, 1.15))
	sum := vec3(0)
	all := 0.0
	soft := 0.0
	start := hash(pos*7.3)
	for i := 0; i < 36; i++ {
		up := (float(i) + start) / 36
		high := 1.9 + 1.5*up*up
		p := look.xz / (look.y + 0.16) * high
		soft = mix(soft, light(p+vec2(3, 1)), 0.55)
		// It is brightest just over its foot, and reddens as it thins out.
		glow := soft * smoothstep(0, 0.06, up) * exp(-up*2.7)
		hue := mix(mix(Tints[0].rgb, Tints[1].rgb, smoothstep(0.08, 0.34, up)), mix(Tints[2].rgb, Tints[3].rgb, smoothstep(0.5, 0.9, up)), smoothstep(0.2, 0.5, up))
		sum += hue * glow
		all += glow
	}
	v := 1 - exp(-all*0.62)
	v *= smoothstep(0.86, 0.5, q.y)
	return vec4(sum/max(all, 0.0001), 1) * v
}
`)
})

// auroraShow enlarges the canvas, with a grain finer than one step of color
// that keeps the dark from banding.
var auroraShow = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float

func Fragment(dst vec4, pos vec2) vec4 {
	c := image0Sample(pos / rectSize() * image0Size())
	grain := (fract(sin(dot(dst.xy, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 200
	return clamp(c*Strength+grain*min(c.a*12, 1), 0, 1)
}
`)
})

func paintAurora(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	sky := now.sheet
	sky.H *= auroraTall
	if r.Y >= sky.Y+sky.H {
		return
	}
	strength *= float32(math.Sqrt(now.choice.amount))
	p.Clip(r, panelRadius(p, r, now.sheet), func() {
		if !p.Accelerated() {
			paintAuroraSimply(p, sky, now.seconds*now.choice.speed, tints, strength)
			return
		}
		shown := auroraShown
		shown.seconds, shown.aspect, shown.tints = 60+math.Mod(now.seconds*now.choice.speed*1.6, 7200), sky.W/sky.H, tints
		if auroraShown != shown {
			auroraShown = shown
			auroraSky().Draw(p, func(cp *ui.Painter) {
				auroraShader().Draw(cp, ui.Rect{W: auroraW, H: auroraH}, shader.Options{Uniforms: map[string]any{
					"Tints": tintValues(tints), "Seconds": float32(shown.seconds), "Aspect": shown.aspect}})
			})
		}
		auroraShow().Draw(p, sky, shader.Options{Images: [4]*ui.Bitmap{auroraSky().Bitmap()}, Uniforms: map[string]any{"Strength": strength}})
	})
}

// paintAuroraSimply hangs one curtain in broad strips, where there is no GPU.
func paintAuroraSimply(p *ui.Painter, sky ui.Rect, t float64, tints [4]s.Color, strength float32) {
	const wide = 16
	for left := float32(0); left < sky.W; left += wide {
		x := float64(left) / 1000
		bend := math.Sin(x*3.1+0.11*t) + 0.45*math.Sin(x*7.3-0.17*t)
		low := float32(0.66+0.09*bend) * sky.H
		bright := float32(0.7+0.3*math.Sin(x*1.9+0.07*t)) * 0.3 * strength
		p.FillGradient(ui.Rect{X: sky.X + left, Y: sky.Y, W: wide, H: low}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: tints[2].Alpha(0), At: 0}, {Color: tints[2].Alpha(bright * 0.4), At: 0.55}, {Color: tints[0].Alpha(bright), At: 0.95}, {Color: tints[0].Alpha(0), At: 1},
		}}, 0)
	}
}

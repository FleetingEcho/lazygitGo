package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

type spriteKind uint8

const (
	// spriteFlake is a soft round flake.
	spriteFlake spriteKind = iota
	// spriteGlow is a point of light and the glow round it.
	spriteGlow
	// spritePetal and spriteLeaf lie along angle and are seen from the side as
	// squash goes to 0.
	spritePetal
	spriteLeaf
	// spriteBubble is a clear ball, or only its skin with a squash of 0.
	spriteBubble
	// spriteBank is snow lying on a floor at y, from x for angle DIPs, up to
	// size deep.
	spriteBank
	// spriteTower stands on a floor at y, from x for angle DIPs, size high. Its
	// windows are lit unless squash, which tells it from others, is 0.
	spriteTower
	// spriteTube is a neon tube with its middle at x and y, size to each end
	// along angle and squash to each side; spriteComet is one that fades from
	// its head.
	spriteTube
	spriteComet
	// spriteHaze is light over a floor at y, from x for angle DIPs, size high.
	spriteHaze
)

// backdropSprite is one thing that floats in a scene, in the window's DIPs.
type backdropSprite struct {
	kind                             spriteKind
	x, y, size, angle, squash, alpha float32
	tint                             int
}

// bounds is the box the sprite shows in.
func (m backdropSprite) bounds() (x0, y0, x1, y1 float32) {
	reach := m.size + 1
	switch m.kind {
	case spriteBank, spriteTower, spriteHaze:
		return m.x, m.y - m.size - 1, m.x + m.angle, m.y
	case spriteGlow:
		reach = 6 * m.size
	case spriteTube, spriteComet:
		sin, cos := math.Sincos(float64(m.angle))
		glow := 6 * m.squash
		across, down := m.size*abs32(float32(cos))+glow, m.size*abs32(float32(sin))+glow
		return m.x - across, m.y - down, m.x + across, m.y + down
	case spritePetal, spriteLeaf:
		reach = 1.5*m.size + 1
	}
	return m.x - reach, m.y - reach, m.x + reach, m.y + reach
}

var spriteShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Strength float
var Seconds float

func edge(d float) float {
	return clamp(0.5-d*pixelScale(), 0, 1)
}

func Fragment(dst vec4, pos vec2) vec4 {
	kind := int(instanceData(0) + 0.5)
	size := instanceData(3)
	turn := instanceData(4)
	squash := instanceData(5)
	p := pos - vec2(instanceData(1), instanceData(2))
	d := length(p)
	shade := 1.0
	ink := int(instanceData(7) + 0.5)
	v := 0.0
	if kind == 0 {
		v = 1 - smoothstep(size*0.35, size, d)
	} else if kind == 1 {
		v = exp(-d*d/(size*size)) + 0.3*exp(-d*d/(size*size*6))
		v *= 1 - smoothstep(4.5*size, 6*size, d)
	} else if kind == 4 {
		rim := 1 - smoothstep(0.2, 1.1, abs(d-size+0.6))
		lit := 0.55 - 0.45*dot(p, vec2(0.6, 0.8))/max(d, 0.01)
		spot := length(p + vec2(0.36, 0.42)*size)
		v = rim*(0.35+0.65*lit) + squash*(0.08*edge(d-size)+0.9*exp(-spot*spot/(0.03*size*size+0.1)))
	} else if kind == 5 {
		deep := 0.55 + 0.25*sin(pos.x*0.021+1) + 0.2*sin(pos.x*0.057+2.1)
		deep *= smoothstep(0, 26, pos.x) * (1 - smoothstep(turn-26, turn, pos.x))
		v = edge(-p.y - size*deep) * smoothstep(0, 0.4, size*deep)
	} else if kind == 6 {
		at := vec2(p.x, p.y+size)
		inside := step(0, at.x) * step(at.x, turn) * step(0, at.y)
		rim := max(1-smoothstep(0, 1.2, at.y), 0.5*(1-smoothstep(0, 1, min(at.x, turn-at.x))))
		v = inside * (0.1 + 0.3*rim) * (0.5 + 0.5*smoothstep(size, 0, at.y))
		cell := floor((at - vec2(5, 8)) / vec2(6, 8))
		corner := vec2(5, 8) + cell*vec2(6, 8)
		in := at - corner
		if squash > 0 && corner.x > 4 && corner.x < turn-7 && corner.y > 7 && corner.y < size-8 && in.x < 2.6 && in.y < 3.6 {
			luck := fract(sin(dot(cell+squash, vec2(12.9898, 78.233))) * 43758.5453)
			// Now and then somebody turns a light on or off.
			lit := fract(luck*17 + Seconds*(0.004+0.01*luck))
			if lit < 0.42 {
				v = 0.75 * smoothstep(0, 0.01, lit) * smoothstep(0.42, 0.41, lit)
				ink = 3
				if luck > 0.8 {
					ink = 0
				} else if luck > 0.5 {
					ink = 1
				}
			}
		}
	} else if kind == 7 || kind == 8 {
		c := cos(turn)
		k := sin(turn)
		q := vec2(c*p.x+k*p.y, c*p.y-k*p.x)
		far := length(vec2(max(abs(q.x)-size, 0), q.y))
		v = 1 - smoothstep(squash-0.5, squash+0.5, far)
		v += 0.4 * exp(-far*far/(squash*squash*5)) * (1 - smoothstep(4*squash, 6*squash, far))
		if kind == 8 {
			head := clamp(q.x/size*0.5+0.5, 0, 1)
			v *= head * head
		} else {
			shade = 1 + 0.5*(1-smoothstep(0, squash, far))
		}
	} else if kind == 9 {
		up := clamp(-p.y/size, 0, 1)
		v = (1 - up) * (1 - up) * (0.7 + 0.3*sin(pos.x*0.006+1))
	} else {
		c := cos(turn)
		k := sin(turn)
		q := vec2(c*p.x+k*p.y, c*p.y-k*p.x)
		flat := max(squash, 0.12)
		u := vec2(q.x, q.y/flat) / size
		side := abs(u.y)
		if kind == 2 {
			wide := 0.62 * sqrt(max(1-u.x*u.x, 0)) * (0.8 + 0.3*u.x)
			tip := 1 - 0.3*(1-smoothstep(0, 0.28, side))
			v = edge((side-wide)*size*flat) * edge((u.x-tip)*size) * step(-1, u.x)
			shade = 0.86 + 0.14*smoothstep(-1, 0.6, u.x)
		} else {
			wide := 0.45 * max(1-u.x*u.x, 0) * (1 - 0.3*u.x)
			v = edge((side-wide)*size*flat) * step(abs(u.x), 1)
			stem := edge(abs(q.y)-0.35) * step(-1.4, u.x) * step(u.x, -0.85)
			v = max(v, stem)
			shade = 0.72 + 0.28*smoothstep(0, 0.12, side)
		}
	}
	tint := Tints[ink]
	return vec4(min(tint.rgb*shade, vec3(1)), 1) * min(v, 1) * min(instanceData(6)*Strength, 1)
}
`)
})

// drawSprites paints the sprites that show in r.
func drawSprites(p *ui.Painter, r ui.Rect, sprites []backdropSprite, tints [4]s.Color, strength float32, seconds float64) {
	fast := p.Accelerated()
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	p.Clip(r, panelRadius(p, r, backdropSheetOr(r)), func() {
		for _, m := range sprites {
			x0, y0, x1, y1 := m.bounds()
			if x1 < r.X || y1 < r.Y || x0 > r.X+r.W || y0 > r.Y+r.H {
				continue
			}
			if !fast {
				m.draw(p, tints[m.tint].Alpha(min(m.alpha*strength, 1)))
				continue
			}
			x, y := batchQuad(p.Scale(), x0, y0, x1, y1)
			markBatch.data = append(markBatch.data, float32(m.kind), m.x-x, m.y-y, m.size, m.angle, m.squash, m.alpha, float32(m.tint))
		}
		if len(markBatch.rects) > 0 {
			spriteShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 8},
				shader.Options{Uniforms: map[string]any{"Tints": tintValues(tints), "Strength": strength, "Seconds": float32(seconds)}})
		}
	})
}

// tintValues are colors as a shader takes an array of them.
func tintValues(tints [4]s.Color) []float32 {
	values := make([]float32, 0, 16)
	for _, c := range tints {
		values = append(values, float32(c.R)/255, float32(c.G)/255, float32(c.B)/255, 1)
	}
	return values
}

// draw paints the sprite simply, where there is no GPU to run spriteShader.
func (m backdropSprite) draw(p *ui.Painter, ink s.Color) {
	disc := func(size float32, ink s.Color) {
		p.Fill(ui.Rect{X: m.x - size, Y: m.y - size, W: 2 * size, H: 2 * size}, ink, size)
	}
	switch m.kind {
	case spriteFlake:
		disc(m.size*0.75, ink)
	case spriteGlow:
		disc(m.size*2.6, ink.Alpha(0.16))
		disc(m.size*0.9, ink)
	case spriteBubble:
		p.Border(ui.Rect{X: m.x - m.size, Y: m.y - m.size, W: 2 * m.size, H: 2 * m.size}, ink.Alpha(0.7), 1, m.size)
	case spriteBank:
		p.Fill(ui.Rect{X: m.x + 13, Y: m.y - m.size*0.55, W: m.angle - 26, H: m.size * 0.55}, ink, 1)
	case spriteTower:
		p.Fill(ui.Rect{X: m.x, Y: m.y - m.size, W: m.angle, H: m.size}, ink.Alpha(0.14), 0)
	case spriteTube, spriteComet:
		sin, cos := math.Sincos(float64(m.angle))
		dx, dy := float32(cos)*m.size, float32(sin)*m.size
		p.StrokePolyline([][2]float32{{m.x - dx, m.y - dy}, {m.x + dx, m.y + dy}}, 2*m.squash, ink.Alpha(0.6))
	case spriteHaze:
		p.FillGradient(ui.Rect{X: m.x, Y: m.y - m.size, W: m.angle, H: m.size}, ui.LinearGradient{From: ink.Alpha(0), To: ink.Alpha(0.6), Angle: 180}, 0)
	default:
		sin, cos := math.Sincos(float64(m.angle))
		dx, dy := float32(cos)*m.size*0.6, float32(sin)*m.size*0.6
		p.StrokePolyline([][2]float32{{m.x - dx, m.y - dy}, {m.x + dx, m.y + dy}}, max(m.size*0.8*m.squash, 1), ink)
	}
}

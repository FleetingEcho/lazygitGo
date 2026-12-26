package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// A blizzard, like a downpour (rain_pour.go), is more than many flakes: the wind drives
// them on, and behind those laid out on the CPU one shader draws a multitude in three
// depths, thicker and thinner as gusts pass, in a white veil, with snow blowing along
// the floor.

// Beyond maxTune, up to maxSnow, more snow is a blizzard.
const maxSnow = 6.0

// snowAmount is the amount of the user's, which goes further for snow.
func (tune backdropTune) snowAmount() float64 { return normalizeRain(tune.Amount, minTune, maxSnow) }

// snowStorm is how much of a blizzard an amount is, 0 to 1.
func snowStorm(amount float64) float64 { return min(max((amount-maxTune)/(maxSnow-maxTune), 0), 1) }

// storms makes a choice of snow one of so much snow.
func (choice *sceneChoice) storms(amount float64) {
	storm := snowStorm(amount)
	choice.storm = storm
	// The shader has so many flakes that fewer are laid out.
	choice.amount = min(amount, maxTune) * (1 - 0.4*storm)
	choice.speed *= 1 + 1.6*storm
	// The wind blows on the way it does already.
	choice.slant += math.Copysign(1.1*storm, choice.slant)
}

// stormScours is the most of the snow on the floor that a gust blows off.
const stormScours = 0.5

// snowScour is how much of a bank of snow is blown off at a place, in shares of its
// height, by a wind from -1 to the left to 1 to the right, with gusts that have come so
// far. As one has passed, new snow and drifts fill what it took.
func snowScour(at, wind, gusts float64) float64 {
	return stormScours * math.Abs(wind) * snowGust(at, wind, gusts)
}

// snowGust is how hard the wind blows at a place along the floor, 0 to 1.
func snowGust(at, wind, gusts float64) float64 {
	if wind < 0 {
		at = -at
	}
	blow := max(0.62*math.Sin(at*0.0047-gusts)+0.38*math.Sin(at*0.0113-2*gusts+1), 0)
	return blow * math.Sqrt(blow)
}

// snowScourSource is the same for a shader.
const snowScourSource = `
func snowGust(at, wind, gusts float) float {
	if wind < 0 {
		at = -at
	}
	blow := max(0.62*sin(at*0.0047-gusts)+0.38*sin(at*0.0113-2*gusts+1), 0)
	return blow * sqrt(blow)
}

func snowScour(at, wind, gusts float) float {
	return 0.5 * abs(wind) * snowGust(at, wind, gusts)
}
`

// stormWind is the wind of a blizzard for snowScour. It rises as the storm sets in.
func (now sceneMoment) stormWind() float32 {
	wind := now.choice.storm
	if now.seconds > 0 {
		wind *= easeIn(now.seconds / rainSetsIn)
	}
	return float32(math.Copysign(wind, now.choice.slant))
}

// stormGusts is how far its gusts have come, in radians of a turn.
func (now sceneMoment) stormGusts() float32 {
	return float32(math.Mod(now.run()*0.24, 2*math.Pi))
}

// stormWraps is after how many flakes the ways of the shader begin anew, for its numbers
// to stay exact.
const stormWraps = 1024

// stormDepths are the layers of the shader from far to near: how wide the place of a
// flake is, in DIPs, and how fast it falls, in DIPs a second. The shader has the first
// number too.
var stormDepths = [3][2]float64{{12, 95}, {21, 155}, {40, 250}}

var stormShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Ink vec4
var Storm float
var Slant float
var Falls vec3
var Gust float
var Floors [2]vec4
var Wind float
var Gusts float
` + skyNoise + snowScourSource + `
// flakes are those of a depth, each somewhere in a place wide of its own, drawn out along
// the way they fly.
func flakes(pos vec2, wide, fell, shift, big, share float) float {
	// Along the wind every flake falls straight down.
	p := vec2(pos.x-Slant*pos.y, pos.y)/wide + vec2(shift, -fell)
	cell := floor(p)
	cell.y -= floor(cell.y/1024) * 1024
	if hash(cell+shift) > share {
		return 0
	}
	much := hash(cell + 13)
	size := big * (0.55 + 0.6*much)
	at := vec2(0.3+0.4*hash(cell+3), 0.3+0.4*hash(cell+7))
	d := (fract(p) - at) * wide
	d.x += Slant * d.y
	way := normalize(vec2(Slant, 1))
	along := dot(d, way) / (1 + 0.9*Storm)
	across := d.x*way.y - d.y*way.x
	return smoothstep(size, size*0.35, sqrt(along*along+across*across)) * (0.6 + 0.4*much)
}

func Fragment(dst vec4, pos vec2) vec4 {
	x := pos.x - Slant*pos.y*0.6
	gust := noise(vec2(x*0.0030-Gust, pos.y*0.0040+Gust*0.4))*0.65 + noise(vec2(x*0.0085-Gust*2.3, pos.y*0.013+3))*0.35
	light := flakes(pos, 12, Falls.x, 0, 1.3, 0.35+0.50*Storm) * 0.50
	light += flakes(pos, 21, Falls.y, 40, 1.9, 0.30+0.50*Storm) * 0.70
	light += flakes(pos, 40, Falls.z, 80, 3.3, 0.25+0.45*Storm) * 0.80
	light *= 0.45 + 0.9*gust
	// The veil hides what is far, more as a gust passes.
	light += 0.05 + 0.26*smoothstep(0.30, 0.85, gust)
	for i := 0; i < 2; i++ {
		floor := Floors[i]
		up := floor.x - pos.y
		if up <= 0 || up >= 190 || pos.x < floor.y || pos.x > floor.z {
			continue
		}
		// The snow that lies there, whose top the gusts blow off: it streams away from
		// the crest, low and fast, and higher where they are strongest.
		at := pos.x - floor.y
		worn := 1 - snowScour(at, Wind, Gusts)
		up -= (0.74 + 0.10*sin(at*0.0071+0.6)) * floor.w * worn
		blow := snowGust(at-sign(Wind)*max(up, 0)*1.5, Wind, Gusts)
		along := pos.x*sign(Wind) - up*1.2
		powder := noise(vec2(along*0.011-Gust*9, up*0.055)) * (0.35 + 0.65*noise(vec2(along*0.05-Gust*30, up*0.16+5)))
		light += powder * (0.35+1.5*blow) * smoothstep(-3, 2, up) * exp(-max(up, 0)/(9+34*blow))
	}
	return vec4(Ink.rgb, 1) * min(Ink.a*light*Storm, 1)
}
`)
})

// drawStorm paints the snow behind the flakes that shows in r, in a blizzard and where
// there is a GPU. now is a moment of snow.
func (now sceneMoment) drawStorm(p *ui.Painter, r ui.Rect, tint s.Color, strength float32) {
	storm := now.choice.storm
	if storm == 0 || !shadersRun(p) {
		return
	}
	if now.seconds > 0 {
		storm *= easeIn(now.seconds / rainSetsIn)
	}
	if r != now.sheet {
		// There is text on a panel.
		strength *= 0.6
	}
	var falls [3]float32
	for i, depth := range stormDepths {
		falls[i] = float32(math.Mod(now.run()*depth[1]/depth[0], stormWraps))
	}
	// Under the bar at the foot lies only a little (layOutSnow).
	floors, foot := now.floor.shaderFloors(now.sheet), now.snowDeep(now.fallen[0])
	if now.floor.step {
		foot = min(foot, 4)
		floors[3] = float32(now.snowDeep(now.fallen[1]))
	}
	floors[7] = float32(foot)
	clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
		stormShader().Draw(p, now.sheet, shader.Options{Uniforms: map[string]any{
			"Ink": tint.Alpha(min(0.85*strength, 1)), "Storm": float32(storm), "Slant": float32(now.choice.slant), "Falls": falls[:],
			"Gust": float32(math.Mod(now.run()*0.16, 4096)), "Wind": now.stormWind(), "Gusts": now.stormGusts(), "Floors": floors}})
	})
}

// shaderFloors are the step and the window's foot for a shader: how far down each is, and
// from where to where it goes.
func (f backdropFloor) shaderFloors(sheet ui.Rect) []float32 {
	floors := []float32{0, 0, 0, 0, sheet.H, 0, sheet.W, 0}
	if f.step {
		floors[0], floors[1], floors[2] = f.y-sheet.Y, f.left-sheet.X, f.right-sheet.X
	}
	return floors
}

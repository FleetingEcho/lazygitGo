package app

import (
	"math"
	"sync"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The sky shows the hour of the day and the weather, and nothing that stands on the
// ground. The hour is the real one, by the sun of a place, or one the user has it stay
// at, and so is the weather (sky_sun.go, sky_weather.go). Where the user has a picture
// of their own, the two change the light on that picture instead, as nothing tells
// which part of it is sky.
//
// The air and the clouds are a good deal of work for each point, and hardly move. So
// they are worked out on a canvas twice a second, and a picture is a blend of the one
// before it and the one after, which the window and its panels show enlarged. What is
// sharp, the sun, the moon and the stars, is laid over it.

const (
	// skyRate is how many pictures of it show in a second, while it does not rain.
	skyRate = 15
	// skyCanvases is how many canvases are worked out for a second of it.
	skyCanvases = 2
	skyW, skyH  = 1152, 720
)

// The colors of an hour.
const (
	// skyAir are the clear sky from the top down.
	skyAir = 0
	// skyShade, skyLit and skyGlow are the clouds: away from the sun, toward it low
	// down, and toward it high up.
	skyShade = iota + 3
	skyLit
	skyGlow
	// skyCover are rain clouds where they are thick, where they are thin, and far off.
	skyCover
	_
	_
	// skyRay is the light round the sun.
	skyRay
	// skyDim, skyMid and skyBright are what the dark, middle and light parts of a
	// picture turn into, and skyOver falls on the top of it.
	skyDim
	skyMid
	skyBright
	skyOver
	skyColors
)

// The numbers of an hour.
const (
	// skySunX and skySunY are where the sun stands, in shares of the window, skySunWide
	// how far its light spreads, and skySunOn whether it is up.
	skySunX = iota
	skySunY
	skySunWide
	skySunOn
	skyMoonX
	skyMoonY
	skyMoonOn
	skyStars
	// skyGraded is how much the hour changes a picture, skyToned how far it takes on
	// the hour's colors, skyKeep how much of its own color stays, and skyLow is light
	// from low down.
	skyGraded
	skyToned
	skyKeep
	skyLow
	skyNumbers
)

// skyTone is the look of an hour, or of a moment between two.
type skyTone struct {
	colors  [skyColors][3]float32
	numbers [skyNumbers]float32
}

func (a skyTone) mix(b skyTone, on float64) skyTone {
	by := float32(on)
	for i := range a.colors {
		for k := range 3 {
			a.colors[i][k] += (b.colors[i][k] - a.colors[i][k]) * by
		}
	}
	for i := range a.numbers {
		a.numbers[i] += (b.numbers[i] - a.numbers[i]) * by
	}
	return a
}

func toneOf(numbers [skyNumbers]float32, hexes ...string) (tone skyTone) {
	for i, hex := range hexes {
		c := s.Hex(hex)
		tone.colors[i] = [3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
	}
	tone.numbers = numbers
	return tone
}

// skyTones are the hours. Their colors are in the order of the constants.
var skyTones = sync.OnceValue(func() [skyHours]skyTone {
	return [skyHours]skyTone{
		skyPredawn: toneOf([skyNumbers]float32{0.04, 1.2, 0.8, 0, 0.24, 0.36, 1, 1, 1, 0.66, 0.55, 0},
			"#040a1c", "#091735", "#122548", "#1c3154", "#070c18", "#1c2a45", "#182745", "#0a1019", "#1a2433", "#202c3d", "#8fa6cc",
			"#02040a", "#0c1a38", "#4c5b82", "#060f22"),
		skyDawn: toneOf([skyNumbers]float32{0.08, 1.06, 0.8, 0, 0.14, 0.56, 0.35, 0.25, 0.9, 0.5, 0.75, 0.1},
			"#10295c", "#305a92", "#8c98bb", "#dcb3a0", "#2c3d5c", "#d3a3a2", "#7388ae", "#18222f", "#3c4d62", "#4f6076", "#e0b0a0",
			"#0a1222", "#3d5478", "#c9a9a8", "#3f6498"),
		skySunrise: toneOf([skyNumbers]float32{0.13, 0.90, 0.80, 1, 0.08, 0.7, 0, 0, 0.8, 0.3, 1, 0.35},
			"#3a6ea8", "#7fa9cf", "#f0c9b0", "#ffb27a", "#66738e", "#ffb48a", "#ffe3d0", "#2e3742", "#7c7b80", "#a08a7c", "#ffe0b0",
			"#1a1c2c", "#9a6a5c", "#ffdcb4", "#7ba2c4"),
		skyMorning: toneOf([skyNumbers]float32{0.22, 0.56, 0.85, 1, 0.05, 0.8, 0, 0, 0.3, 0.15, 1, 0},
			"#4a8fd0", "#82b9e6", "#c4dfee", "#f6e8cf", "#8fa3b8", "#fff4e2", "#ffffff", "#4a5661", "#9dabb4", "#b4bfc5", "#fff0cf",
			"#1c2430", "#8a8370", "#fff2da", "#a8cbea"),
		skyNoon: toneOf([skyNumbers]float32{0.60, 0.15, 1, 1, 0.5, 0.9, 0, 0, 0, 0, 1, 0},
			"#1766bd", "#3f92de", "#86c2ee", "#c3e2f4", "#8199b0", "#ffffff", "#ffffff", "#4c5963", "#a2b0b9", "#b8c4ca", "#fffaf0",
			"#1c2430", "#8a8a84", "#fffaf0", "#a8cbea"),
		skyAfternoon: toneOf([skyNumbers]float32{0.82, 0.44, 0.95, 1, 0.9, 0.8, 0, 0, 0.4, 0.18, 1, 0.08},
			"#2a6fb6", "#5b9fd6", "#a9cfe2", "#f0dfbb", "#8792a2", "#fff0d2", "#fffaf0", "#47525c", "#98a3aa", "#b3b6b4", "#ffeabc",
			"#1c1e28", "#96805c", "#ffeec8", "#a6c4dc"),
		skySunset: toneOf([skyNumbers]float32{0.86, 0.92, 0.80, 1, 0.8, 0.5, 0, 0, 1, 0.40, 1.05, 0.5},
			"#0a4560", "#2f7288", "#e3a86c", "#ff8a35", "#2c475c", "#ff8b3d", "#f3d9b0", "#28313c", "#716e70", "#97806e", "#ffd08a",
			"#0d1524", "#a4553a", "#ffd394", "#3f7d92"),
		skyBlueHour: toneOf([skyNumbers]float32{0.90, 1.08, 0.80, 0, 0.78, 0.30, 0.55, 0.4, 1, 0.60, 0.80, 0},
			"#004a94", "#0a63b2", "#6f6399", "#3c4a80", "#28488a", "#8a719f", "#2f78bd", "#121d34", "#2b3d5e", "#33446a", "#c08090",
			"#030a1e", "#123f80", "#77789f", "#0a4f9c"),
		skyNight: toneOf([skyNumbers]float32{0.96, 1.2, 0.8, 0, 0.74, 0.20, 1, 0.85, 1, 0.66, 0.60, 0},
			"#061130", "#0c2150", "#183566", "#243c69", "#0a1222", "#2b3b5c", "#24375c", "#0c131e", "#1e2a3b", "#263346", "#8fa6cc",
			"#02050d", "#0e1f42", "#55658f", "#081226"),
	}
})

// skyHourIDs are the ids of the hours a user can have the sky stay at.
var skyHourIDs = [skyHours]string{"predawn", "dawn", "sunrise", "morning", "noon", "afternoon", "sunset", "blue", "night"}

// skyWish is what the user chose of the sky.
type skyWish struct {
	// hour and weather are ids, "" for those of the moment. place is one too, "" for
	// the one guessed.
	hour, weather, place string
	amount               float64
	// light is how much a picture takes on.
	light float32
}

func (tune backdropTune) sky() skyWish {
	light := float32(1)
	if tune.Light != nil && !math.IsNaN(*tune.Light) {
		light = float32(min(max(*tune.Light, 0), 1))
	}
	return skyWish{tune.Hour, tune.Weather, tune.Place, tune.amount(), light}
}

// skyNow is the time of day the sky follows.
var skyNow = time.Now

// toneAt is the look of a moment.
func (wish skyWish) toneAt(at time.Time) skyTone {
	tones := skyTones()
	for hour, id := range skyHourIDs {
		if id == wish.hour {
			return tones[hour]
		}
	}
	of := func(mix skyHourMix) skyTone { return tones[mix.from].mix(tones[mix.to], mix.on) }
	now, other, share := sunOver(skyPlaceFor(wish.place), at).hours()
	return of(now).mix(of(other), share)
}

// skyState is the look of the sky for a second, over which it does not change to see.
type skyState struct {
	wish   skyWish
	second int64
	tone   skyTone
	clouds skyClouds
	moon   float32
}

var skyLast atomic.Pointer[skyState]

// skyBegan is how far the clouds have come when the app starts, so that they are not
// the same each time.
var skyBegan = sync.OnceValue(func() float64 { return float64(skyNow().Unix() % 86400) })

func (wish skyWish) state() *skyState {
	at := skyNow()
	if last := skyLast.Load(); last != nil && last.wish == wish && last.second == at.Unix() {
		return last
	}
	next := &skyState{wish: wish, second: at.Unix(), tone: wish.toneAt(at), clouds: cloudsOf(weatherNow(wish.weather, at), wish.amount), moon: float32(moonAge(at))}
	skyLast.Store(next)
	return next
}

// skyRains reports whether the sky needs as many pictures as rain does.
func skyRains() bool {
	choice := currentScene.Load()
	return choice != nil && choice.name == skyEffect && choice.sky.state().clouds.wet > 0
}

const skyEffect = "sky"

// values are colors for a shader.
func (tone *skyTone) values(from, count int) []float32 {
	values := make([]float32, 0, 4*count)
	for _, c := range tone.colors[from : from+count] {
		values = append(values, c[0], c[1], c[2], 1)
	}
	return values
}

func (tone *skyTone) color(i int) s.Color {
	c := tone.colors[i]
	return s.RGB(uint8(c[0]*255+0.5), uint8(c[1]*255+0.5), uint8(c[2]*255+0.5))
}

const skyNoise = `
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

func turn(p vec2) vec2 {
	return vec2(p.x*0.8-p.y*0.6, p.x*0.6+p.y*0.8)
}

func fbm(p vec2) float {
	v := 0.0
	a := 0.5
	for i := 0; i < 6; i++ {
		v += a * noise(p)
		p = turn(p)*2.03 + 17
		a *= 0.5
	}
	return v / 0.984
}
`

// skyVeil is how much of the canvas's opacity tells that clouds are in the way of what
// shines behind them.
const skyVeil = `
const veiled = 0.25
`

var skyShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Seconds float
var Aspect float
var Air [4]vec4
var Inks [3]vec4
var Cover [3]vec4
var Ray vec4
var Sun vec4
var Low float
var High float
var Flat float
var Wet float
` + skyVeil + skyNoise + `
func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	t := Seconds
	x := (q.x - 0.5) * Aspect
	up := 1 - q.y
	// Low down the sky follows the curve of the earth.
	h := q.y + 0.05*x + 0.03*x*x
	c := mix(Air[0].rgb, Air[1].rgb, smoothstep(0, 0.46, h))
	c = mix(c, Air[2].rgb, smoothstep(0.42, 0.80, h))
	c = mix(c, Air[3].rgb, smoothstep(0.80, 1.06, h))

	// The air itself lights up round the sun, widely and without an edge.
	off := length(vec2(x, q.y) - vec2((Sun.x-0.5)*Aspect, Sun.y))
	c = mix(c, Ray.rgb, clamp(0.34*exp(-off/(0.40*Sun.z))+0.11*exp(-off/(0.10*Sun.z)), 0, 1)*Sun.w)

	// Clouds lie on two levels overhead, and crowd together toward the horizon.
	far := 1 / (up + 0.24)
	p := vec2(x*far, far*1.5)
	veil := 0.0
	if Flat < 1 {
		// The high ones are thin and drawn out by the wind.
		a := vec2(p.x*0.86+p.y*0.50, p.y*0.86-p.x*0.50)
		a = vec2(a.x*0.55+t*0.004, a.y*1.75)
		a += 0.9 * (vec2(noise(a*0.8+3), noise(a*0.8+31)) - 0.5)
		n := fbm(a*1.1 + 5)
		thin := smoothstep(1.02-High, 1.36-High, n+0.12*(noise(a*0.45+60)-0.5))
		edge := smoothstep(0.9, 0.35, up)
		sheen := mix(Inks[1].rgb, Inks[2].rgb, smoothstep(0.15, 0.62, up))
		streak := 0.78 + 0.44*fbm(vec2(a.x*2.2, a.y*6.0)+31)
		wisp := clamp(thin*(0.70+0.18*edge)*streak, 0, 1)
		c = mix(c, mix(sheen*min(streak, 1.08), Inks[0].rgb*1.35, smoothstep(0.55, 1, thin)*0.10), wisp)

		// The low ones are torn, dark where they are thick and burning at the rim that
		// looks to the sun.
		b := vec2(p.x*1.25+p.y*0.40+t*0.010, p.y*2.3-p.x*0.45)
		b += 0.8 * (vec2(noise(b*1.1+40), noise(b*1.1+77)) - 0.5)
		m := fbm(b*1.45 + 90)
		patchy := 0.24 * (noise(b*0.42+12) - 0.5)
		cut := 1.0 - Low
		thick := smoothstep(cut-0.015, cut+0.13, m+patchy)
		toward := fbm(b*1.45 + 90 + vec2(0.03, 0.16))
		face := clamp(0.5+(m-toward)*3.2, 0, 1)
		rim := clamp(face*(1-smoothstep(0.3, 1.0, thick)*0.55)+(1-thick)*0.55, 0, 1)
		burn := mix(Inks[1].rgb, Inks[2].rgb, smoothstep(0.30, 0.75, up))
		body := mix(Inks[0].rgb*(0.86+0.30*face), burn, rim*0.80)
		body = mix(body, Air[2].rgb, 0.30*smoothstep(0.34, 0.02, up))
		c = mix(c, body, thick*0.93)
		veil = 1 - (1-wisp*0.7)*(1-thick)
	}
	if Flat > 0 {
		// Rain clouds are one cover without a hole, only thicker here and thinner
		// there, with their ragged undersides hanging in rows.
		r := vec2(p.x*0.8+t*0.012, p.y*1.25)
		r += 0.9 * (vec2(fbm(r*0.9+40), fbm(r*0.9+77)) - 0.5)
		deep := fbm(r*1.15 + 90)
		under := fbm(r*1.15 + 90 + vec2(0.05, 0.22))
		cover := mix(Cover[1].rgb, Cover[0].rgb, smoothstep(0.28, 0.66, deep))
		cover *= 1 + (deep-under)*1.1
		cover = mix(cover, Cover[2].rgb, smoothstep(0.42, 0.0, up)*0.75)
		// It is darker once it rains.
		cover *= 1 - 0.20*Wet
		// It draws in from where it is thickest.
		drawn := smoothstep(1-deep*1.25-0.35, 1-deep*1.25+0.25, Flat*1.6-0.35)
		c = mix(c, cover, drawn)
		veil = max(veil, drawn)
	}
	return vec4(clamp(c, 0, 1), 1) * (1 - veiled*clamp(veil, 0, 1))
}
`)
})

// skyShow enlarges the canvases, blended by On, and lays over them what is sharp. Its
// grain is finer than one step of color, and keeps the sky from banding.
var skyShow = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var On float
var Dim float
var Aspect float
var Seconds float
var Bodies float
var Ray vec4
var Sun vec4
var Moon vec4
var Stars float
` + skyVeil + `
func hash(p vec2) float {
	q := fract(p * vec2(0.1031, 0.1130))
	q += dot(q, q.yx+33.33)
	return fract((q.x + q.y) * q.x)
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	k := mix(image0Sample(q*image0Size()), image1Sample(q*image1Size()), On)
	// What shines keeps its light where the sky is dimmed for text.
	c := k.rgb / max(k.a, 0.01) * Dim
	open := clamp(1-(1-k.a)/veiled, 0, 1)
	u := vec2((q.x-0.5)*Aspect, q.y)
	if Stars > 0 {
		g := u * 30
		at := floor(g)
		// None shines through the dark side of the moon.
		if hash(at+51) > 0.86 && length(u-vec2((Moon.x-0.5)*Aspect, Moon.y)) > 0.022*Bodies*Moon.w {
			spot := (fract(g) - vec2(0.25+0.5*hash(at+3), 0.25+0.5*hash(at+8))) / 30 * rectSize().y
			big := hash(at + 17)
			blink := 0.8 + 0.2*sin(Seconds*(0.6+1.4*hash(at+5))+40*hash(at+9))
			c += vec3(0.82, 0.88, 1) * exp(-dot(spot, spot)/(0.45+0.9*big*big)) * (0.15+0.85*big*big) * blink * Stars * mix(0.7, 1.0, Bodies) * smoothstep(0.85, 0.25, q.y) * open
		}
	}
	if Bodies > 0 {
		if Sun.w > 0 {
			// It is too bright to have a rim.
			d := length(u - vec2((Sun.x-0.5)*Aspect, Sun.y))
			glare := clamp((exp(-d*d/0.0011)+0.55*exp(-d/0.032))*1.25, 0, 1)
			c = mix(c, mix(Ray.rgb, vec3(1), 0.75), glare*Sun.w*mix(0.06, 1.0, open*open))
		}
		if Moon.w > 0 {
			d := (u - vec2((Moon.x-0.5)*Aspect, Moon.y)) / 0.021
			r := length(d)
			c += vec3(0.42, 0.50, 0.68) * 0.20 * exp(-max(r-1, 0)/2.4) * sin(Moon.z*3.14159) * Moon.w * open
			if r < 1.2 {
				// It is a ball that the sun lights from one side. It leans, as it does
				// away from the poles.
				e := vec2(d.x*0.90-d.y*0.44, d.x*0.44+d.y*0.90)
				deep := sqrt(max(1-r*r, 0))
				lit := smoothstep(-0.06, 0.10, e.x*sin(Moon.z*6.28319)-deep*cos(Moon.z*6.28319))
				seas := 0.86 + 0.14*smoothstep(-0.3, 0.5, sin(e.x*4.1+1.3)*cos(e.y*3.7-0.6)+0.35)
				rim := smoothstep(1+0.024/pixelScale(), 1-0.05/pixelScale(), r)
				c = mix(c, mix(c*1.12+0.008, vec3(1, 0.97, 0.90)*seas, lit), rim*Moon.w*open)
			}
		}
	}
	c += (hash(dst.xy) - 0.5) / 128
	return vec4(clamp(c, 0, 1), 1) * Strength
}
`)
})

var skyCanvasPair = sync.OnceValue(func() [2]*ui.Canvas {
	return [2]*ui.Canvas{ui.NewCanvas(skyW, skyH), ui.NewCanvas(skyW, skyH)}
})

// skyMoment is what a canvas shows: the sky for a wish, so many canvases after it
// began. A canvas stays as it is until its next turn, though the day goes on meanwhile.
type skyMoment struct {
	wish   skyWish
	step   float64
	aspect float32
	still  int64
}

var skyShown [2]skyMoment

// skyPictured is set while Home paints its picture, which the sky then leaves to it.
var skyPictured bool

// skyDimmed is how much of its light the sky keeps on a panel of a dark theme, where
// the text is pale, and skySolid how much of the panel it takes.
const skyDimmed, skySolid = 0.5, 0.86

// skyBehindText is how light the middle of the sky may be behind the pale text of a
// dark theme that lies on the page itself, as Home's does.
const skyBehindText = 0.30

// behindText is how much of its light the sky keeps there.
func (state *skyState) behindText() float32 {
	light := func(i int) float32 {
		c := state.tone.colors[i]
		return 0.299*c[0] + 0.587*c[1] + 0.114*c[2]
	}
	flat := state.clouds.flat
	return min(1, skyBehindText/max((light(skyAir+1)+light(skyAir+2))/2*(1-flat)+light(skyCover+1)*flat, 0.01))
}

func paintSky(p *ui.Painter, r ui.Rect, now sceneMoment, _ [4]s.Color, strength float32) {
	state, dark := now.choice.sky.state(), p.Theme().Dark
	if p.ReduceMotion() && now.choice.sky.hour == "" {
		// Nothing moves, but the day goes on.
		p.RepaintAfter(time.Minute)
	}
	pictured := skyPictured || currentPicture.Load() != nil
	if !pictured {
		dim := float32(1)
		if dark {
			dim = state.behindText()
		}
		if r != now.sheet && dark {
			dim, strength = min(dim, skyDimmed), skySolid
			if now.seconds > 0 {
				strength *= float32(easeIn(now.seconds / sceneComesUp))
			}
		}
		clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
			if shadersRun(p) {
				state.paint(p, r, now, strength, dim)
			} else {
				state.paintSimply(p, now.sheet, strength, dim)
			}
		})
	} else if !shadersRun(p) {
		// The picture was drawn as it is.
		clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
			p.Fill(r, state.tone.color(skyMid).Alpha(0.4*state.tone.numbers[skyGraded]*state.wish.light*strength), 0)
		})
	}
	if wet := state.clouds.wet; wet > 0 {
		now.rainOver(p, r, dark, wet*max(strength, 0.8))
	}
}

// uniforms are those both shaders have.
func (state *skyState) uniforms(now sceneMoment) map[string]any {
	n := &state.tone.numbers
	// Clouds in front of it put the sun out.
	sun := n[skySunOn] * (1 - state.clouds.flat)
	return map[string]any{
		"Seconds": float32(skyBegan() + math.Mod(now.run(), 2*86400)), "Aspect": now.sheet.W / now.sheet.H,
		"Ray": state.tone.values(skyRay, 1), "Sun": []float32{n[skySunX], n[skySunY], n[skySunWide], sun},
	}
}

func (state *skyState) paint(p *ui.Painter, r ui.Rect, now sceneMoment, strength, dim float32) {
	before, on := math.Modf(now.seconds * skyCanvases)
	var skies [2]*ui.Bitmap
	for _, step := range [2]float64{before, before + 1} {
		n := int(math.Mod(step, 2))
		shown := skyMoment{wish: state.wish, step: step, aspect: now.sheet.W / now.sheet.H}
		if now.seconds == 0 {
			shown.still = state.second / 60
		}
		if skyShown[n] != shown {
			skyShown[n] = shown
			then := now
			then.seconds = step / skyCanvases
			values := state.uniforms(then)
			values["Air"], values["Inks"], values["Cover"] = state.tone.values(skyAir, 4), state.tone.values(skyShade, 3), state.tone.values(skyCover, 3)
			values["Low"], values["High"], values["Flat"] = state.clouds.low, state.clouds.high, state.clouds.flat
			values["Wet"] = state.clouds.wet
			skyCanvasPair()[n].Draw(p, safeCanvas(func(cp *ui.Painter) {
				skyShader().Draw(cp, ui.Rect{W: skyW, H: skyH}, shader.Options{Uniforms: values})
			}))
		}
		skies[n] = skyCanvasPair()[n].Bitmap()
	}
	if math.Mod(before, 2) == 1 {
		on = 1 - on
	}
	n := &state.tone.numbers
	values := state.uniforms(now)
	values["Strength"], values["Dim"], values["On"], values["Stars"] = strength, dim, float32(on), n[skyStars]*(1-state.clouds.flat)
	values["Moon"] = []float32{n[skyMoonX], n[skyMoonY], state.moon, n[skyMoonOn] * (1 - state.clouds.flat)}
	// The sun and the moon are not on a panel, where they would lie under the text.
	values["Bodies"] = float32(0)
	if r == now.sheet {
		values["Bodies"] = float32(1)
	}
	skyShow().Draw(p, now.sheet, shader.Options{Images: [4]*ui.Bitmap{skies[0], skies[1]}, Uniforms: values})
}

// paintSimply paints the air alone, where there is no GPU.
func (state *skyState) paintSimply(p *ui.Painter, sheet ui.Rect, strength, dim float32) {
	black := s.RGB(0, 0, 0)
	ink := func(i, cover int) s.Color {
		return state.tone.color(i).Mix(state.tone.color(cover), state.clouds.flat).Mix(black, 1-dim).Alpha(strength)
	}
	p.FillGradient(sheet, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ink(skyAir, skyCover), At: 0}, {Color: ink(skyAir+1, skyCover+1), At: 0.46}, {Color: ink(skyAir+2, skyCover+1), At: 0.8}, {Color: ink(skyAir+3, skyCover+2), At: 1}}}, 0)
}

// skyRainPace is the rain's own, as the clouds have another speed.
var skyRainPace effectPace

// rainOver lets it rain as the user has the rain, of the same name as the effect,
// fall.
func (now sceneMoment) rainOver(p *ui.Painter, r ui.Rect, dark bool, strength float32) {
	ink := s.Hex("#a9bfe0").Alpha(min(0.68*strength, 1))
	if !dark {
		ink = s.Hex("#3f5f92").Alpha(0.6 * strength)
	}
	rain := rainMoment{sheet: now.sheet, seconds: now.seconds, look: currentRippleLook(), slant: float64(rainSlant()), floor: now.floor}
	rain.speed, rain.amount, rain.bounce = rainChoice()
	if now.seconds > 0 {
		skyRainPace.follow(backdropClock.turn, now.seconds, rain.speed, 0)
		rain.pace = &skyRainPace
	}
	if rainMarks.of != rain {
		rainMarks.of, rainMarks.marks = rain, rain.layOut(rainMarks.marks[:0])
	}
	if rainLightning.Load() {
		drawLightning(p, dark, r, now.seconds, strength)
	}
	drawMarks(p, r, rainMarks.marks, ink)
}

var skyGradeShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var Tones [4]vec4
var Graded float
var Toned float
var Keep float
var Low float
var Gloom float
var Wet float
var Shade float
var Seconds float
` + skyNoise + `
func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	k := image0Sample(q * image0Size())
	c := k.rgb / max(k.a, 0.004)
	gray := vec3(0.299, 0.587, 0.114)
	if Graded > 0 {
		l := dot(c, gray)
		tone := mix(mix(Tones[0].rgb, Tones[1].rgb, smoothstep(0, 0.55, l)), Tones[2].rgb, smoothstep(0.45, 1, l))
		high := smoothstep(0.52, 0.0, q.y)
		light := mix(mix(Tones[1].rgb, Tones[2].rgb, 0.35), Tones[3].rgb, high*0.85)
		tone = mix(tone, Tones[3].rgb*(0.30+0.95*l), high*0.85)
		// What color stays takes the light of the hour too.
		own := max(mix(vec3(l), c, Keep), 0) * light / max(dot(light, gray), 0.05) * dot(mix(Tones[2].rgb, Tones[3].rgb*1.35, high*0.7), gray)
		lit := mix(own*mix(0.62, 1.0, l), tone, Toned)
		if Low > 0 {
			d := (q - vec2(0.5, 0.58)) * vec2(1.0, 2.1)
			lit = 1 - (1-lit)*(1-vec3(1.0, 0.52, 0.20)*exp(-dot(d, d)/0.10)*Low)
			lit *= mix(1.0, 0.72, smoothstep(0.35, 0, q.y)*min(Low*2, 1))
		}
		c = mix(c, lit, Graded)
	}
	if Shade > 0 {
		// The shadows of clouds pass over it, wide and slow.
		n := noise(vec2(q.x*2.1-Seconds*0.018, q.y*1.6+Seconds*0.004)+3)*0.7 + noise(vec2(q.x*4.3-Seconds*0.03, q.y*3.4)+9)*0.3
		c *= 1 - 0.30*Shade*smoothstep(0.42, 0.72, n)
	}
	if Gloom > 0 {
		l := dot(c, gray)
		dull := mix(vec3(l), c, 0.52) * vec3(0.80, 0.86, 0.90)
		dull = mix(dull, vec3(0.46, 0.51, 0.54)*(0.25+0.9*l), 0.30)
		c = mix(c, dull, Gloom)
	}
	if Wet > 0 {
		m := fbm(vec2(q.x*2.6-Seconds*0.006, q.y*5.5)+4)
		bank := smoothstep(0.30, 0.62, q.y) * smoothstep(0.98, 0.64, q.y)
		c = mix(c, Tones[2].rgb*vec3(0.50, 0.56, 0.60)+c*0.18, Wet*(0.10+bank*(0.10+0.42*m)))
	}
	c += (hash(dst.xy) - 0.5) / 128
	return vec4(clamp(c, 0, 1), 1) * (k.a * Strength)
}
`)
})

// skyGrades draws a picture of the user in the light of the hour and the weather, and
// reports whether it did.
func skyGrades(p *ui.Painter, picture *ui.Bitmap, box ui.Rect, strength float32) bool {
	choice := currentScene.Load()
	if choice == nil || choice.name != skyEffect || !backdropShows(p.Theme().Dark) || !shadersRun(p) {
		return false
	}
	state, light := choice.sky.state(), choice.sky.light
	n, clouds := &state.tone.numbers, &state.clouds
	skyGradeShader().Draw(p, box, shader.Options{Images: [4]*ui.Bitmap{picture}, Uniforms: map[string]any{
		"Strength": strength, "Tones": state.tone.values(skyDim, 4), "Graded": n[skyGraded] * light, "Toned": n[skyToned], "Keep": n[skyKeep],
		"Low": n[skyLow] * (1 - clouds.flat), "Gloom": clouds.gloom * light, "Wet": clouds.wet * light,
		"Shade": min(max((clouds.high-0.3)*2.5, 0), 1) * (1 - clouds.flat) * light, "Seconds": float32(skyBegan() + backdropClock.seconds*choice.speed)}})
	return true
}

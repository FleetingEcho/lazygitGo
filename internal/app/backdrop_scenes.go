package app

import (
	"math"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The background effects besides stars and rain: snow, petals and leaves that
// fall, bubbles that rise, fireflies that wander, an aurora, power lines and fireworks. Where each thing is follows from its
// number and the time alone, so nothing is kept between pictures.

// backdropScene is what sets one of these effects apart.
type backdropScene struct {
	// windy scenes fall aslant, wind degrees until the user chooses.
	windy bool
	wind  float64
	// lands is set for what comes to rest on the bar at the window's foot.
	lands bool
	// settles is set where the user chooses how long that stays.
	settles bool
	// gathers is set where it piles up, as deep as the user chooses.
	gathers bool
	// shows is set where the user chooses between a program and chance.
	shows bool
	// faint scenes cover more of a panel, so they stay further behind its text.
	faint bool
	// rate is how many pictures show in a second, backdropRate when 0.
	rate       float32
	night, day [4]s.Color
	// A scene is made of sprites, or paints itself.
	layOut func(now sceneMoment, sprites []backdropSprite) []backdropSprite
	paint  func(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32)
}

func sceneTints(a, b, c, d string) [4]s.Color {
	return [4]s.Color{s.Hex(a), s.Hex(b), s.Hex(c), s.Hex(d)}
}

var backdropScenes = map[string]*backdropScene{
	"snow": {windy: true, wind: 6, lands: true, gathers: true, layOut: layOutSnow,
		night: sceneTints("#ffffff", "#e6eefb", "#d3e0f5", "#ffffff"), day: sceneTints("#7f9cc4", "#8fa9cc", "#6d8cb8", "#8fa9cc")},
	"petals": {windy: true, wind: 22, lands: true, settles: true, layOut: layOutPetals,
		night: sceneTints("#ffc6d6", "#ffd6e2", "#ffb1c8", "#ffe6ee"), day: sceneTints("#f79bb8", "#f9aec6", "#f286a8", "#fabdd0")},
	"leaves": {windy: true, wind: 16, lands: true, settles: true, layOut: layOutLeaves,
		night: sceneTints("#d98a3d", "#c9632f", "#e3b34d", "#a9603a"), day: sceneTints("#c4702a", "#b04a22", "#c98f1f", "#8a4a2a")},
	"aurora": {faint: true, rate: auroraRate, paint: paintAurora,
		night: sceneTints("#5dffa0", "#2fe6b0", "#4a8cff", "#b45cff"), day: sceneTints("#1fbf78", "#22b5a0", "#5a86e8", "#a56be0")},
	"circuit": {faint: true, rate: circuitRate, paint: paintCircuit,
		night: sceneTints("#2fe0ff", "#8f7bff", "#ffffff", "#ffffff"), day: sceneTints("#0a94c4", "#6a55e0", "#123a6e", "#123a6e")},
	"fireworks": {faint: true, shows: true, paint: paintFireworks,
		night: sceneTints("#ffc766", "#ff6474", "#6db6ff", "#8ff0b4"), day: sceneTints("#c98a10", "#d8374e", "#2f74d0", "#1f9d62")},
	"bubbles": {layOut: layOutBubbles,
		night: sceneTints("#cfe6ff", "#d9f3ff", "#e2dcff", "#d5fff4"), day: sceneTints("#4f86c0", "#4a9bb8", "#7a76c4", "#4aa091")},
	"fireflies": {layOut: layOutFireflies,
		night: sceneTints("#e8f26b", "#ffd96a", "#c6f07a", "#ffe9a0"), day: sceneTints("#c79a12", "#d08a1a", "#9aa61e", "#c9a02c")},
}

// knownBackdrop reports whether effect is one there is.
func knownBackdrop(effect string) bool {
	return effect == "stars" || effect == "rain" || backdropScenes[effect] != nil
}

// backdropTune is the user's speed, amount and wind for one scene. A zero, or a
// missing wind, is the default: 1, and the scene's own.
type backdropTune struct {
	Speed  float64  `json:"speed,omitempty"`
	Amount float64  `json:"amount,omitempty"`
	Wind   *float64 `json:"wind,omitempty"`
	// Lie is how many seconds what has landed stays, defaultLie when missing.
	Lie *float64 `json:"lie,omitempty"`
	// Deep is how high the snow piles up, in DIPs, defaultDeep when missing.
	Deep *float64 `json:"deep,omitempty"`
	// Random has fireworks come by chance and not in a program.
	Random bool `json:"random,omitempty"`
}

const defaultLie, maxLie = 30.0, 120.0

func (tune backdropTune) lie() float64 {
	if tune.Lie == nil || math.IsNaN(*tune.Lie) {
		return defaultLie
	}
	return min(max(*tune.Lie, 0), maxLie)
}

const defaultDeep, maxDeep = 50.0, 80.0

func (tune backdropTune) deep() float64 {
	if tune.Deep == nil || math.IsNaN(*tune.Deep) {
		return defaultDeep
	}
	return min(max(*tune.Deep, 0), maxDeep)
}

const minTune, maxTune = 0.25, 3.0

func (tune backdropTune) speed() float64  { return normalizeRain(tune.Speed, minTune, maxTune) }
func (tune backdropTune) amount() float64 { return normalizeRain(tune.Amount, minTune, maxTune) }

// wind is the angle the scene falls at, in degrees, to the right when positive.
func (tune backdropTune) wind(scene *backdropScene) float64 {
	if tune.Wind == nil {
		return scene.wind
	}
	return normalizeRainAngle(tune.Wind)
}

// sceneChoice is the scene the user chose and how, nil for none of these.
type sceneChoice struct {
	name          string
	scene         *backdropScene
	speed, amount float64
	slant         float64
	// lie is how long what has landed stays, in seconds.
	lie float64
	// deep is how high the snow piles up.
	deep float64
	// random has fireworks come by chance, and seed sets which there are.
	random bool
	seed   int
	// turn tells one time the scene was chosen from the next.
	turn int64
}

var currentScene atomic.Pointer[sceneChoice]

// sceneTurns counts the times a scene took the place of another effect.
var sceneTurns atomic.Int64

// sceneBegan is when, on the effect's clock, the turn that is drawn began: with
// its first picture.
var sceneBegan struct {
	turn    int64
	seconds float64
}

func setScene(settings appSettings) {
	scene := backdropScenes[settings.BackdropEffect]
	if scene == nil {
		currentScene.Store(nil)
		return
	}
	tune := settings.BackdropTunes[settings.BackdropEffect]
	choice := &sceneChoice{name: settings.BackdropEffect, scene: scene, speed: tune.speed(), amount: tune.amount(), lie: tune.lie(), deep: tune.deep(), random: tune.Random, seed: fireworkSeed}
	if scene.windy {
		choice.slant = math.Tan(tune.wind(scene) * math.Pi / 180)
	}
	// Another speed or amount goes on with the scene that runs.
	if last := currentScene.Load(); last != nil && last.name == choice.name && last.random == choice.random {
		choice.turn = last.turn
	} else {
		choice.turn = sceneTurns.Add(1)
	}
	currentScene.Store(choice)
}

// sceneMoment is all that the look of a scene depends on.
type sceneMoment struct {
	choice  sceneChoice
	sheet   ui.Rect
	seconds float64
	// began is what seconds was when the scene was chosen.
	began float64
	floor backdropFloor
}

// sceneSprites are the things of the moment last drawn, which every panel shows
// a part of.
var sceneSprites struct {
	of      sceneMoment
	sprites []backdropSprite
}

// drawScene paints the part of the scene that shows in r.
func drawScene(p *ui.Painter, dark bool, r ui.Rect, choice *sceneChoice, strength float32) {
	seconds := backdropSeconds(p)
	sheet := backdropSheetOr(r)
	// At zero the effect stands still, and has yet to begin.
	if sceneBegan.turn != choice.turn && seconds > 0 {
		sceneBegan.turn, sceneBegan.seconds = choice.turn, seconds
	}
	now := sceneMoment{choice: *choice, sheet: sheet, seconds: seconds, began: sceneBegan.seconds}
	if choice.scene.lands {
		now.floor = floorNow(sheet, seconds)
	}
	tints := choice.scene.night
	if !dark {
		tints = choice.scene.day
	}
	if choice.scene.faint {
		if r != sheet {
			strength = max(strength*0.75, 0.4)
		}
	} else {
		strength = max(strength, 0.85)
	}
	if choice.scene.paint != nil {
		choice.scene.paint(p, r, now, tints, strength)
		return
	}
	if sceneSprites.of != now {
		sceneSprites.of, sceneSprites.sprites = now, choice.scene.layOut(now, sceneSprites.sprites[:0])
	}
	drawSprites(p, r, sceneSprites.sprites, tints, strength)
}

// perArea is how many things the scene has when each takes area square DIPs.
func (now sceneMoment) perArea(area float64) int {
	return int(float64(now.sheet.W) * float64(now.sheet.H) / area * now.choice.amount)
}

// sceneFall is something on its way down, or at rest where it landed.
type sceneFall struct {
	x, y float64
	// aloft is how long it has fallen, and rest how long it has lain, negative
	// before. above is the height still to fall.
	aloft, rest, above float64
	turn               int
	step               bool
}

// fall is thing i of a scene that comes down at speed DIPs a second and lies
// for lie seconds, before it falls again in another place. swing is how far it
// swings to each side, and beat how fast.
func (now sceneMoment) fall(i int, speed, lie, swing, beat float64) sceneFall {
	const above = 16
	floor, step := now.floor.under(i, now.sheet)
	height := float64(floor-now.sheet.Y) + above
	speed *= now.choice.speed
	cycle := height/speed + lie
	at := now.seconds + cycle*rainNoise(i, 4)
	turn := int(at / cycle)
	at -= float64(turn) * cycle
	f := sceneFall{aloft: min(at, height/speed), rest: at - height/speed, turn: turn, step: step}
	fell := f.aloft * speed
	f.above = height - fell
	drift, width := height*now.choice.slant, float64(now.sheet.W)
	f.x = float64(now.sheet.X) + rainNoise(i, 5+turn)*(width+math.Abs(drift)) - max(drift, 0) + fell*now.choice.slant +
		swing*math.Sin(beat*f.aloft*math.Sqrt(now.choice.speed)+2*math.Pi*rainNoise(i, 8))
	f.y = float64(now.sheet.Y) - above + fell
	return f
}

// lies reports whether there is a floor under what has landed.
func (now sceneMoment) lies(f sceneFall) bool {
	return !f.step || float32(f.x) >= now.floor.left && float32(f.x) <= now.floor.right
}

func layOutSnow(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	// Snow gathers where it lands, in a minute or two. Under the bar at the
	// foot, whose text it would hide, there is only a little.
	deep := now.choice.deep * (1 - math.Exp(-now.seconds/40*now.choice.amount))
	foot := backdropSprite{kind: spriteBank, x: now.sheet.X, y: now.sheet.Y + now.sheet.H, size: float32(deep), angle: now.sheet.W, alpha: 0.9, tint: 1}
	var ledge backdropSprite
	if now.floor.step {
		foot.size = min(foot.size, 4)
		ledge = backdropSprite{kind: spriteBank, x: now.sheet.X, y: now.floor.y + 1, size: float32(deep), angle: now.sheet.W, alpha: 0.9, tint: 1}
	}
	for i := range now.perArea(2300) {
		// Most flakes are far off: small, faint and slow.
		near := rainNoise(i, 1)
		near *= near
		f := now.fall(i, 26+44*near+8*rainNoise(i, 2), 0.7, 6+14*rainNoise(i, 3), 0.5+0.9*rainNoise(i, 6))
		alpha := 0.35 + 0.5*near
		if f.rest > 0 {
			if !now.lies(f) {
				continue
			}
			alpha *= 1 - f.rest/0.7
		}
		// It is lost in the snow that lies there already.
		bank := foot
		if f.step {
			bank = ledge
		}
		if sunk := float32(f.y) - bank.y + bank.top(float32(f.x)); bank.size > 0 && sunk > 0 {
			if alpha *= 1 - float64(sunk)/4; alpha <= 0 {
				continue
			}
		}
		sprites = append(sprites, backdropSprite{kind: spriteFlake, x: float32(f.x), y: float32(f.y), size: float32(1.2 + 3*near), alpha: float32(alpha), tint: i % 4})
	}
	for _, bank := range [...]backdropSprite{foot, ledge} {
		if bank.size > 0 {
			sprites = append(sprites, bank)
		}
	}
	return sprites
}

func layOutPetals(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	return now.flutter(sprites, spritePetal, 12500, 4.6, 7, 34)
}

func layOutLeaves(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	return now.flutter(sprites, spriteLeaf, 20000, 7, 4.5, 42)
}

// maxFlutter bounds how many petals or leaves there are, on the ground and off.
const maxFlutter = 1500

// flutter lays out petals or leaves, which tumble down swinging from side to
// side and lie a while where they land. One is in the air for each area square
// DIPs, however many lie on the ground.
func (now sceneMoment) flutter(sprites []backdropSprite, kind spriteKind, area, small, more, swing float64) []backdropSprite {
	const fade = 2.5
	lie := now.choice.lie + fade
	aloft := float64(now.sheet.H) / (43 * now.choice.speed)
	for i := range min(int(float64(now.perArea(area))*(aloft+lie)/aloft), maxFlutter) {
		beat := 0.7 + 0.6*rainNoise(i, 6)
		near := rainNoise(i, 12)
		if kind == spritePetal {
			// Petals are at all distances, most of them far.
			near *= near
		}
		f := now.fall(i, 28+18*rainNoise(i, 2)+16*near, lie, swing*(0.5+0.5*rainNoise(i, 3)), beat)
		pace := math.Sqrt(now.choice.speed)
		phase := 2 * math.Pi * rainNoise(i, 8)
		// It leans into its swing, turns slowly round and shows now its face
		// and now its edge.
		angle := 0.8*math.Cos(beat*f.aloft*pace+phase) + (0.5+0.7*rainNoise(i, 9))*f.aloft*pace*math.Copysign(1, rainNoise(i, 10)-0.5)
		face := 0.3 + 0.7*math.Abs(math.Cos((0.9+rainNoise(i, 11))*f.aloft*pace+phase))
		size := small + more*near
		alpha := 0.7 + 0.25*rainNoise(i, 13)
		// Near the floor it settles flat.
		if settle := 1 - f.above/36; settle > 0 {
			level := math.Round(angle/math.Pi) * math.Pi
			angle += (level - angle) * settle
			face += (0.34 - face) * settle
		}
		shape, soft := kind, 0.0
		if kind == spritePetal {
			// All sway together as the wind comes and goes, the near ones more.
			f.x += (10 + 22*near) * math.Sin(now.seconds*0.5*pace-f.y*0.006) * min(f.above/140, 1)
			soft = 0.9 * max(0.35-near, 0)
			alpha = 0.8 + 0.18*near
			if i%13 == 4 {
				// A whole flower now and then.
				shape, size, face = spriteBlossom, 8+4*near, max(face, 0.42)
			}
		}
		if f.rest > 0 {
			if !now.lies(f) {
				continue
			}
			alpha *= min(1, (lie-f.rest)/fade)
			// Those on the ground lie each its own way, some on others.
			angle += (rainNoise(i, 14+f.turn) - 0.5) * 0.7 * min(f.rest*3, 1)
			f.y -= 2.5 * rainNoise(i, 15+f.turn) * min(f.rest*3, 1)
		}
		sprites = append(sprites, backdropSprite{kind: shape, soft: float32(soft), x: float32(f.x), y: float32(f.y) - 1, size: float32(size),
			angle: float32(math.Mod(angle, 2*math.Pi)), squash: float32(face), alpha: float32(alpha), tint: i % 4})
	}
	return sprites
}

func layOutBubbles(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	const pop = 0.22
	for i := range now.perArea(24000) {
		big := rainNoise(i, 1)
		big *= big
		size := 2.4 + 7.5*big
		speed := (20 + 26*big + 8*rainNoise(i, 2)) * now.choice.speed
		// Each rises to a height of its own and bursts there.
		tall := float64(now.sheet.H) * (0.35 + 0.6*rainNoise(i, 3))
		cycle := tall/speed + pop + 1.5*rainNoise(i, 7)
		at := now.seconds + cycle*rainNoise(i, 4)
		turn := int(at / cycle)
		at -= float64(turn) * cycle
		aloft := min(at, tall/speed)
		x := float64(now.sheet.X) + rainNoise(i, 20+turn)*float64(now.sheet.W) +
			(4+7*rainNoise(i, 5))*math.Sin((0.9+0.8*rainNoise(i, 6))*aloft+2*math.Pi*rainNoise(i, 8))
		y := float64(now.sheet.Y+now.sheet.H) + size - aloft*speed
		// It swells as it comes up, and fades in from the foot.
		size *= 0.7 + 0.3*aloft*speed/tall
		alpha, whole := (0.4+0.3*rainNoise(i, 9))*min(1, aloft*speed/40), float32(1)
		if burst := (at - tall/speed) / pop; burst > 0 {
			if burst >= 1 {
				continue
			}
			size *= 1 + 0.5*burst
			alpha *= 1 - burst
			whole = 0
		}
		sprites = append(sprites, backdropSprite{kind: spriteBubble, x: float32(x), y: float32(y), size: float32(size), squash: whole, alpha: float32(alpha), tint: i % 4})
	}
	return sprites
}

func layOutFireflies(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	t := now.seconds * now.choice.speed
	for i := range now.perArea(20000) {
		wave := func(k int, slow, fast float64) float64 {
			return math.Sin((slow+(fast-slow)*rainNoise(i, k))*t + 2*math.Pi*rainNoise(i, k+1))
		}
		// Slow loops with quicker ones on them never quite repeat.
		x := float64(now.sheet.X) + rainNoise(i, 1)*float64(now.sheet.W) + 90*wave(10, 0.05, 0.12) + 34*wave(12, 0.2, 0.45) + 7*wave(14, 0.9, 1.6)
		y := float64(now.sheet.Y) + rainNoise(i, 2)*float64(now.sheet.H) + 60*wave(16, 0.05, 0.12) + 26*wave(18, 0.2, 0.45) + 6*wave(20, 0.9, 1.6)
		// It lights up for a while and goes nearly dark for longer.
		lit := max(wave(22, 0.5, 1.1), 0)
		sprites = append(sprites, backdropSprite{kind: spriteGlow, x: float32(x), y: float32(y), size: float32(1.8 + 1.1*rainNoise(i, 3)),
			alpha: float32(0.1 + 0.85*lit), tint: i % 4})
	}
	return sprites
}

// Lightning far off lights up the clouds now and then: at most once in each
// lightningEvery seconds.
const lightningEvery = 16.0

var rainLightning atomic.Bool

// lightningAt is how bright the sky is from it, from 0 to 1, at a moment. It
// swells and dies down twice, slower than a flash that could harm anyone.
func lightningAt(seconds float64) float64 {
	turn := int(seconds / lightningEvery)
	if seconds == 0 || rainNoise(turn, 201) > 0.8 {
		return 0
	}
	at := seconds - float64(turn)*lightningEvery - rainNoise(turn, 200)*(lightningEvery-2)
	swell := func(from, long, bright float64) float64 {
		if at <= from || at >= from+long {
			return 0
		}
		gone := (at - from) / long
		return bright * math.Sin(math.Pi*math.Sqrt(gone))
	}
	return max(swell(0, 0.45, 0.6), swell(0.5, 1.2, 1)) * (0.5 + 0.5*rainNoise(turn, 202))
}

// panelRadius keeps the light on r within its round corners, when it is a panel
// and not the whole sheet.
func panelRadius(p *ui.Painter, r, sheet ui.Rect) float32 {
	if r == sheet {
		return 0
	}
	return chromeRadius(p.Theme().Radius + 4)
}

// drawLightning lights r as part of the whole window's sky, brightest at the
// top.
func drawLightning(p *ui.Painter, dark bool, r ui.Rect, seconds float64, strength float32) {
	bright := lightningAt(seconds)
	if bright < 0.01 {
		return
	}
	ink, most := s.Hex("#c9d8ff"), 0.13
	if !dark {
		ink, most = s.Hex("#5a78b8"), 0.1
	}
	sheet := backdropSheetOr(r)
	fade := sheet.H * 0.85
	light := func(y float32) float32 {
		return float32(bright*most) * strength * max(1-(y-sheet.Y)/fade, 0)
	}
	if light(r.Y) <= 0 {
		return
	}
	end := min((sheet.Y+fade-r.Y)/r.H, 1)
	p.FillGradient(r, ui.LinearGradient{From: ink.Alpha(light(r.Y)), To: ink.Alpha(light(r.Y + r.H)), Angle: 180, Start: 0, End: end}, panelRadius(p, r, sheet))
}

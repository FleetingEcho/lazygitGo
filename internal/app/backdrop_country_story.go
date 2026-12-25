package app

import (
	"cmp"
	"math"
	"slices"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The country has its tales, one each countryRound seconds, and what comes of one
// leads to the next, see countryTale.next.
//
// In the first a wagon of silver leaves the castle under guard. West of the bridge
// robbers run out of the wood. A knight gallops up from the castle and drives them
// off, or the guards do it themselves, or the robbers do not dare, or they make off
// with the wagon before he is there. Then the country is uneasy: few are on the
// roads, the patrols are strong, and a troop marches out to the wood. It comes back
// with the robbers and the silver, or beaten.
//
// In peace a messenger may gallop in from the west and up to the castle. Soon
// the gate opens and a troop marches off to the south: a captain with his banner,
// riders, foot soldiers two by two, and their wagons.
//
// In peace merchants come through too, see backdrop_country_meet.go, which also has
// what else happens beside the tales: the wolf at the sheep, and the thief.
//
// Nobody dies in any of them. Later a patrol comes through from the east. All the
// while peasants go about their work, sheep graze, soldiers keep their camp and
// smoke rises.

const (
	// countryRate is how many pictures of it show in a second.
	countryRate  = 20
	countryRound = 240.0
	// countryStill is the moment it shows where it stands still.
	countryStill = 95.0
	// How fast they go, in units of the country a second.
	countryWalks, countryRides, countryGallops = 22.0, 30.0, 92.0
)

// figureRow is one kind of figure: a row of pictures of its movement.
type figureRow uint8

const (
	figureKnight figureRow = iota
	figureCaptain
	figureRider
	figureSpear
	figureFight
	figureRobber
	figureRobs
	figurePeasant
	figureHoes
	figureSows
	figureGleans
	figureFlees
	figureCaptive
	figureHurt
	figureThief
	// figureSack is the thief with what he took, and at rest the sack on the ground.
	figureSack
	figureChases
	figureShepherd
	figureDrives
	figureWolf
	figureTrots
	figureWares
	figureTrader
	figureAtones
	// figureVillager goes about the village, and figureTalks is he as he speaks.
	// figureAnswers is a peasant whom the watch has stopped.
	figureVillager
	figureTalks
	figureAnswers
	figureWife
	figureWifeTalks
	figureDrinks
	figureLantern
	figureCart
	figureDray
	figureSheep
	figureFlag
	figureFire
	figureCrow
	figureSmoke
	figureRows
	// figureGlow is the light of a torch, which has no picture.
	figureGlow
)

const (
	// figureSteps is how many pictures a movement has; one more shows the figure at rest.
	figureSteps = 8
	// figureCell is how large a picture is, in pixels, and figureUnit a length in it: a
	// man is some 1.6 high. figureWide is how large it shows in the country.
	figureCell, figureUnit, figureWide = 128, 43.0, 62.0
	// figureFootX and figureFootY are where in its picture a figure stands.
	figureFootX, figureFootY = 60.0, 120.0
)

// countryFigure is one of the moment, whose feet are at x and y.
type countryFigure struct {
	row  figureRow
	step int
	x, y float64
	// size is 1 for the usual, and left is set where it faces that way.
	size, alpha float64
	left        bool
}

// The pictures stand in two columns of rows, as one would be higher than a picture may be.
const figuresAcross, figuresDown = 2 * (figureSteps + 1), (int(figureRows) + 1) / 2

// cell is where the picture of a movement is among them.
func (row figureRow) cell(step int) (column, line int) {
	return step + int(row)/figuresDown*(figureSteps+1), int(row) % figuresDown
}

// limb is a leg or an arm through points, in one color with an outline.
func (m *mapPen) limb(width float64, ink s.Color, points ...mapPoint) {
	m.quill(points, width+3.4, m.mapInks.line)
	m.quill(points, width, ink)
}

// figure paints a picture of the atlas.
func (m *mapPen) figure(row figureRow, step int) {
	const u = figureUnit
	column, down := row.cell(step)
	left, foot := float64(column*figureCell)+figureFootX, float64(down*figureCell)+figureFootY
	at := func(x, y float64) mapPoint { return mapPoint{left + x*u, foot + y*u} }
	all := func(points ...mapPoint) []mapPoint {
		out := make([]mapPoint, len(points))
		for i, q := range points {
			out[i] = at(q[0], q[1])
		}
		return out
	}
	rests := step == figureSteps
	switch row {
	case figureFight, figureRobs, figureDrives, figureTalks, figureAnswers, figureWifeTalks:
		// They stand where they are, and only their arms move.
		rests = true
	}
	phase := 2 * math.Pi * float64(step) / figureSteps
	line := m.mapInks.line
	const thin = 2.2

	// leg goes from the hip to a foot that swings, bent at its knee.
	leg := func(hipX, hipY, swing, lift, knee, turn, width float64, ink s.Color) {
		sin, cos := math.Sincos(phase + turn)
		if rests {
			sin, cos = 0.12*math.Copysign(1, math.Sin(turn+0.4)), -1
		}
		fx, fy := hipX+swing*sin, -lift*max(cos, 0)
		m.limb(width*u, ink, at(hipX, hipY), at((hipX+fx)/2+knee*max(cos, 0.15), (hipY+fy)/2), at(fx, fy))
	}
	bob := 0.0
	if !rests {
		bob = -0.035 * math.Abs(math.Sin(phase))
	}

	horse := func(coat s.Color, cloth *s.Color) {
		far := shade(coat, 0.72)
		leg(-0.36, -0.62, 0.24, 0.16, -0.1, math.Pi/2, 0.085, far)
		leg(0.44, -0.62, 0.24, 0.18, 0.1, math.Pi*1.5, 0.08, far)
		sway := 0.05 * math.Sin(phase)
		m.paint(shade(coat, 0.5), thin, m.curve(all(mapPoint{-0.52, -0.98 + bob}, mapPoint{-0.76 - sway, -0.82}, mapPoint{-0.8 - sway, -0.42}, mapPoint{-0.66 - sway, -0.5}, mapPoint{-0.56, -0.78}), true)...)
		leg(-0.42, -0.62, 0.24, 0.16, -0.1, math.Pi*1.5, 0.095, coat)
		leg(0.4, -0.62, 0.24, 0.18, 0.1, math.Pi/2, 0.09, coat)
		nod := bob + 0.03*math.Sin(phase*2)
		m.paint(coat, thin, m.curve(all(mapPoint{1.06, -1.13 + nod}, mapPoint{1.02, -1.27 + nod}, mapPoint{0.88, -1.44 + nod}, mapPoint{0.8, -1.58 + nod}, mapPoint{0.72, -1.46 + nod}, mapPoint{0.54, -1.27 + nod},
			mapPoint{0.34, -1.04 + bob}, mapPoint{0.02, -0.97 + bob}, mapPoint{-0.34, -1.04 + bob}, mapPoint{-0.54, -0.92 + bob}, mapPoint{-0.56, -0.68 + bob}, mapPoint{-0.36, -0.52 + bob}, mapPoint{0.06, -0.46 + bob},
			mapPoint{0.42, -0.52 + bob}, mapPoint{0.6, -0.76 + bob}, mapPoint{0.72, -1.06 + nod}, mapPoint{0.86, -1.13 + nod}, mapPoint{0.98, -1.05 + nod}), true)...)
		if cloth != nil {
			body := m.curve(all(mapPoint{0.74, -1.47 + nod}, mapPoint{0.54, -1.29 + nod}, mapPoint{0.34, -1.06 + bob}, mapPoint{0, -0.99 + bob}, mapPoint{-0.36, -1.06 + bob}, mapPoint{-0.57, -0.92 + bob}, mapPoint{-0.64 - sway, -0.34}), false)
			for i := range 5 {
				x := -0.64 + 0.26*float64(i)
				body = append(body, m.curve(all(mapPoint{x - sway, -0.34}, mapPoint{x + 0.13 - sway, -0.24}, mapPoint{x + 0.26 - sway, -0.34}), false)...)
			}
			body = append(body, m.curve(all(mapPoint{0.66, -0.36}, mapPoint{0.68, -0.8}, mapPoint{0.8, -1.12 + nod}), false)...)
			m.paint(*cloth, thin, body...)
			m.fill(all(mapPoint{-0.63, -0.52}, mapPoint{0.66, -0.52}, mapPoint{0.66, -0.43}, mapPoint{-0.64, -0.43}), m.ochre)
		} else {
			m.quill(m.curve(all(mapPoint{0.76, -1.52 + nod}, mapPoint{0.54, -1.27 + nod}, mapPoint{0.36, -1.06 + bob}), false), 0.12*u, shade(coat, 0.5))
			m.plate(shade(m.red, 0.8), 1.8, all(mapPoint{-0.24, -1.02 + bob}, mapPoint{0.24, -1.02 + bob}, mapPoint{0.2, -0.74 + bob}, mapPoint{-0.2, -0.74 + bob})...)
		}
		m.quill(all(mapPoint{0.96, -1.12 + nod}, mapPoint{0.6, -1.14 + nod}, mapPoint{0.24, -1.26 + bob}), 1.8, line)
		eye := at(0.86, -1.32+nod)
		m.p.Fill(ui.Rect{X: float32(eye[0]-1.6) - m.left, Y: float32(eye[1]-1.6) - m.top, W: 3.2, H: 3.2}, line, 1.6)
	}
	// flag flies from a pole's head.
	flag := func(x, y, long, high float64, ink s.Color) {
		wave := func(t float64) float64 { return 0.055 * t * math.Sin(phase-5*t) }
		var points []mapPoint
		for i := range 7 {
			t := float64(i) / 6
			points = append(points, mapPoint{x - long*t, y + 0.25*high*t + wave(t)*1.6})
		}
		for i := range 7 {
			t := 1 - float64(i)/6
			points = append(points, mapPoint{x - long*t, y + high*(1-0.25*t) + wave(t)*1.6})
		}
		m.paint(ink, thin, all(points...)...)
	}
	head := func(x, y float64, helmet int) {
		m.paint(m.skin, 1.8, m.curve(all(mapPoint{x - 0.1, y}, mapPoint{x, y - 0.13}, mapPoint{x + 0.12, y - 0.02}, mapPoint{x + 0.08, y + 0.13}, mapPoint{x - 0.08, y + 0.12}), true)...)
		switch helmet {
		case 0:
			m.plate(m.steel, thin, all(mapPoint{x - 0.14, y + 0.17}, mapPoint{x - 0.16, y - 0.06}, mapPoint{x - 0.04, y - 0.25}, mapPoint{x + 0.1, y - 0.12}, mapPoint{x + 0.2, y + 0.02}, mapPoint{x + 0.12, y + 0.17})...)
			m.line(2.4, all(mapPoint{x, y - 0.04}, mapPoint{x + 0.17, y - 0.01})...)
		case 1:
			// A kettle hat, with its brim.
			m.paint(m.steel, 1.8, m.curve(all(mapPoint{x - 0.12, y - 0.05}, mapPoint{x - 0.08, y - 0.2}, mapPoint{x + 0.08, y - 0.2}, mapPoint{x + 0.12, y - 0.05}), true)...)
			m.limb(0.05*u, m.steel, at(x-0.2, y-0.02), at(x, y-0.07), at(x+0.2, y-0.02))
		case 2:
			m.paint(shade(m.mapInks.tree, 0.7), 1.8, m.curve(all(mapPoint{x - 0.17, y + 0.16}, mapPoint{x - 0.15, y - 0.12}, mapPoint{x + 0.02, y - 0.2}, mapPoint{x + 0.08, y - 0.08}, mapPoint{x - 0.02, y + 0.06}), true)...)
		case 3:
			m.limb(0.055*u, m.thatch, at(x-0.22, y-0.05), at(x, y-0.11), at(x+0.22, y-0.05))
			m.paint(m.thatch, 1.8, m.curve(all(mapPoint{x - 0.09, y - 0.09}, mapPoint{x, y - 0.24}, mapPoint{x + 0.09, y - 0.09}), true)...)
		case 5:
			// A merchant's cap, which hangs over at the back.
			m.paint(m.blue, 1.8, m.curve(all(mapPoint{x + 0.13, y - 0.05}, mapPoint{x + 0.08, y - 0.2}, mapPoint{x - 0.16, y - 0.22}, mapPoint{x - 0.26, y - 0.04}, mapPoint{x - 0.12, y - 0.06}), true)...)
		}
	}
	shield := func(x, y float64, ink s.Color) {
		m.paint(ink, thin, m.curve(all(mapPoint{x - 0.19, y - 0.24}, mapPoint{x, y - 0.28}, mapPoint{x + 0.19, y - 0.24}, mapPoint{x + 0.17, y + 0.06}, mapPoint{x, y + 0.28}, mapPoint{x - 0.17, y + 0.06}), true)...)
		m.quill(all(mapPoint{x, y - 0.24}, mapPoint{x, y + 0.24}), 2.6, m.steel)
		m.quill(all(mapPoint{x - 0.15, y - 0.06}, mapPoint{x + 0.15, y - 0.06}), 2.6, m.steel)
	}
	// mounted is who sits on the horse.
	mounted := func(coat, targe s.Color, helmet int) {
		m.limb(0.12*u, shade(m.steel, 0.7), at(0.02, -1.02+bob), at(0.2, -0.76+bob), at(0.14, -0.46+bob), at(0.26, -0.43+bob))
		m.paint(coat, thin, m.curve(all(mapPoint{-0.2, -1.58 + bob}, mapPoint{0, -1.64 + bob}, mapPoint{0.17, -1.56 + bob}, mapPoint{0.17, -1.25 + bob}, mapPoint{0.24, -0.92 + bob}, mapPoint{0, -0.86 + bob}, mapPoint{-0.26, -0.94 + bob}, mapPoint{-0.18, -1.25 + bob}), true)...)
		m.limb(0.1*u, coat, at(0.08, -1.5+bob), at(0.2, -1.28+bob), at(0.32, -1.3+bob))
		head(0.01, -1.76+bob, helmet)
		shield(-0.1, -1.3+bob, targe)
	}
	// man is one on foot. reach is how his arm goes, NaN where he only walks.
	man := func(coat, hose s.Color, helmet int) {
		leg(0.02, -0.68, 0.24, 0.1, 0.07, math.Pi, 0.1, shade(hose, 0.75))
		leg(-0.02, -0.68, 0.24, 0.1, 0.07, 0, 0.11, hose)
		m.paint(coat, thin, m.curve(all(mapPoint{-0.17, -1.2 + bob}, mapPoint{0, -1.27 + bob}, mapPoint{0.16, -1.2 + bob}, mapPoint{0.16, -0.9 + bob}, mapPoint{0.23, -0.58 + bob}, mapPoint{0, -0.54 + bob}, mapPoint{-0.23, -0.58 + bob}, mapPoint{-0.16, -0.9 + bob}), true)...)
		m.quill(all(mapPoint{-0.16, -0.86 + bob}, mapPoint{0.16, -0.86 + bob}), 2.6, line)
		head(0.01, -1.4+bob, helmet)
	}
	// strike is the turn of a weapon that is raised slowly and falls fast.
	beat := float64(step%figureSteps) / figureSteps
	// says is how high a hand is raised by one who speaks.
	says := 0.0
	if step < figureSteps {
		says = 0.5 - 0.5*math.Cos(phase)
	}
	strike := -1.9 + 1.0*beat
	if beat > 0.6 {
		strike = -1.3 + 1.7*(beat-0.6)/0.15
		strike = min(strike, 0.4) - 1.6*max(beat-0.75, 0)/0.25
	}
	arm := func(coat s.Color, long float64, blade s.Color, width float64) {
		sin, cos := math.Sincos(strike)
		hx, hy := 0.08+0.32*cos, -1.12+0.32*sin
		m.limb(width*u, blade, at(hx-0.08*cos, hy-0.08*sin), at(hx+long*cos, hy+long*sin))
		m.limb(0.1*u, coat, at(0.04, -1.14), at(hx, hy))
	}

	switch row {
	case figureKnight:
		horse(m.steel, &m.red)
		m.limb(0.035*u, m.thatch, at(0.36, -0.86+bob), at(0.2, -2.62+bob))
		flag(0.2, -2.56+bob, 0.6, 0.26, m.ochre)
		mounted(m.red, m.ochre, 0)
	case figureCaptain:
		horse(shade(m.horse, 0.7), &m.blue)
		m.limb(0.035*u, m.thatch, at(0.3, -0.86+bob), at(0.24, -2.68+bob))
		flag(0.24, -2.64+bob, 0.86, 0.56, m.blue)
		m.quill(all(mapPoint{0.2, -2.32 + bob}, mapPoint{-0.4, -2.2 + bob}), 0.09*u, m.ochre)
		mounted(m.blue, m.blue, 0)
	case figureRider:
		horse(m.horse, nil)
		m.limb(0.03*u, m.thatch, at(0.36, -0.9+bob), at(0.24, -2.42+bob))
		m.plate(m.steel, 1.8, all(mapPoint{0.19, -2.4 + bob}, mapPoint{0.23, -2.66 + bob}, mapPoint{0.29, -2.4 + bob})...)
		mounted(shade(m.wall, 0.9), m.blue, 1)
	case figureSpear:
		m.limb(0.03*u, m.thatch, at(0.28, -0.3+bob), at(0.2, -2.1+bob))
		m.plate(m.steel, 1.8, all(mapPoint{0.15, -2.08 + bob}, mapPoint{0.19, -2.32 + bob}, mapPoint{0.25, -2.08 + bob})...)
		man(m.blue, shade(m.horse, 0.9), 1)
		m.limb(0.1*u, m.blue, at(0.06, -1.14+bob), at(0.16, -0.94+bob), at(0.25, -1.06+bob))
		shield(-0.1, -0.94+bob, m.blue)
	case figureFight:
		man(m.blue, shade(m.horse, 0.9), 1)
		arm(m.blue, 0.72, m.steel, 0.05)
		shield(0.2, -0.86, m.blue)
	case figureRobber:
		man(shade(m.mapInks.tree, 0.85), shade(m.horse, 0.7), 2)
		m.limb(0.055*u, m.thatch, at(0.02, -0.8+bob), at(0.62, -1.3+bob))
		m.limb(0.1*u, shade(m.mapInks.tree, 0.85), at(0.06, -1.12+bob), at(0.12, -0.9+bob), at(0.26, -0.98+bob))
	case figureRobs:
		man(shade(m.mapInks.tree, 0.85), shade(m.horse, 0.7), 2)
		arm(shade(m.mapInks.tree, 0.85), 0.66, m.thatch, 0.075)
	case figurePeasant:
		m.paint(m.thatch, thin, m.curve(all(mapPoint{-0.42, -1.3 + bob}, mapPoint{-0.2, -1.46 + bob}, mapPoint{-0.06, -1.2 + bob}, mapPoint{-0.16, -0.84 + bob}, mapPoint{-0.4, -0.9 + bob}), true)...)
		man(shade(m.ochre, 0.8), shade(m.rock, 0.8), 3)
		m.limb(0.1*u, shade(m.ochre, 0.8), at(0.04, -1.14+bob), at(0.12, -0.92+bob), at(0.02, -0.96+bob))
	case figureHoes, figureSows, figureGleans, figureFlees, figureAtones:
		m.farmer(row, step, at, leg)
	case figureVillager, figureTalks, figureAnswers:
		coat := shade(m.rock, 1.1)
		if row == figureAnswers {
			// It is he who was on his way, with his pack.
			coat = shade(m.ochre, 0.8)
			m.paint(m.thatch, thin, m.curve(all(mapPoint{-0.42, -1.3}, mapPoint{-0.2, -1.46}, mapPoint{-0.06, -1.2}, mapPoint{-0.16, -0.84}, mapPoint{-0.4, -0.9}), true)...)
		}
		man(coat, shade(m.horse, 0.9), 3)
		if row == figureVillager {
			m.limb(0.1*u, coat, at(0.02, -1.13+bob), at(0.05, -0.88+bob), at(0.12, -0.68+bob))
			return
		}
		m.limb(0.1*u, coat, at(0.04, -1.13), at(0.2, -0.95), at(0.38+0.1*says, -1.0-0.24*says))
		m.limb(0.07*u, m.skin, at(0.38+0.1*says, -1.0-0.24*says), at(0.43+0.1*says, -1.03-0.26*says))
	case figureWife, figureWifeTalks:
		leg(0.05, -0.4, 0.13, 0.05, 0.03, math.Pi, 0.09, shade(m.horse, 0.7))
		leg(-0.05, -0.4, 0.13, 0.05, 0.03, 0, 0.09, m.horse)
		dress := shade(m.red, 0.85)
		m.paint(dress, thin, m.curve(all(mapPoint{-0.14, -1.18 + bob}, mapPoint{0, -1.24 + bob}, mapPoint{0.14, -1.18 + bob}, mapPoint{0.13, -0.86 + bob}, mapPoint{0.29, -0.14 + bob}, mapPoint{0, -0.09 + bob}, mapPoint{-0.29, -0.14 + bob}, mapPoint{-0.13, -0.86 + bob}), true)...)
		m.paint(m.wall, 1.6, all(mapPoint{0.0, -0.84 + bob}, mapPoint{0.12, -0.84 + bob}, mapPoint{0.24, -0.26 + bob}, mapPoint{0.02, -0.24 + bob})...)
		// The kerchief, and the basket on her arm.
		m.paint(m.wall, 1.8, m.curve(all(mapPoint{-0.16, -1.2 + bob}, mapPoint{-0.17, -1.42 + bob}, mapPoint{0, -1.55 + bob}, mapPoint{0.12, -1.42 + bob}, mapPoint{0.06, -1.22 + bob}), true)...)
		m.paint(m.skin, 1.6, m.curve(all(mapPoint{0, -1.36 + bob}, mapPoint{0.06, -1.46 + bob}, mapPoint{0.13, -1.36 + bob}, mapPoint{0.07, -1.25 + bob}), true)...)
		m.paint(m.thatch, 1.8, all(mapPoint{-0.3, -0.76 + bob}, mapPoint{-0.02, -0.76 + bob}, mapPoint{-0.06, -0.56 + bob}, mapPoint{-0.26, -0.56 + bob})...)
		m.limb(0.09*u, dress, at(-0.06, -1.1+bob), at(-0.17, -0.8+bob))
		if row == figureWifeTalks {
			m.limb(0.09*u, dress, at(0.05, -1.1), at(0.19, -0.95), at(0.34+0.08*says, -1.02-0.2*says))
			m.limb(0.065*u, m.skin, at(0.34+0.08*says, -1.02-0.2*says), at(0.39+0.08*says, -1.05-0.22*says))
		}
	case figureDrinks:
		// He sits on a log. The mug goes from his knee to his mouth, and back.
		m.limb(0.26*u, m.horse, at(-0.26, -0.2), at(0.08, -0.2))
		coat, hose := shade(m.rock, 0.95), shade(m.horse, 0.75)
		m.limb(0.11*u, hose, at(-0.05, -0.42), at(0.27, -0.44), at(0.27, 0), at(0.36, 0))
		m.paint(coat, thin, m.curve(all(mapPoint{-0.17, -0.96}, mapPoint{0, -1.03}, mapPoint{0.14, -0.95}, mapPoint{0.13, -0.66}, mapPoint{0.1, -0.36}, mapPoint{-0.2, -0.36}, mapPoint{-0.18, -0.68}), true)...)
		head(0.02, -1.16, 3)
		up := 0.0
		if step < figureSteps {
			up = min(1.6*math.Sin(math.Pi*(beat+0.5/figureSteps)), 1)
		}
		hx, hy := 0.3-0.02*up, -0.6-0.5*up
		m.limb(0.1*u, coat, at(0.03, -0.9), at(0.16+0.08*up, -0.68-0.05*up), at(hx, hy))
		m.plate(m.ochre, 1.6, all(mapPoint{hx - 0.04, hy - 0.1}, mapPoint{hx + 0.12, hy - 0.1}, mapPoint{hx + 0.12, hy + 0.1}, mapPoint{hx - 0.04, hy + 0.1})...)
	case figureLantern:
		man(m.blue, shade(m.horse, 0.9), 1)
		// At rest he holds it up, to see who is before him.
		hx, hy := 0.3, -0.95+bob
		if step == figureSteps {
			hx, hy = 0.46, -1.36
		}
		m.limb(0.1*u, m.blue, at(0.05, -1.13+bob), at(0.2, (-1.13+hy)/2-0.02), at(hx, hy))
		m.quill(all(mapPoint{hx, hy}, mapPoint{hx, hy + 0.12}), 2.6, line)
		m.plate(m.steel, 1.8, all(mapPoint{hx - 0.1, hy + 0.36}, mapPoint{hx - 0.09, hy + 0.14}, mapPoint{hx + 0.09, hy + 0.14}, mapPoint{hx + 0.1, hy + 0.36})...)
		m.fill(all(mapPoint{hx - 0.055, hy + 0.32}, mapPoint{hx - 0.05, hy + 0.18}, mapPoint{hx + 0.05, hy + 0.18}, mapPoint{hx + 0.055, hy + 0.32}), m.ochre)
		shield(-0.1, -0.94+bob, m.blue)
	case figureCaptive:
		man(shade(m.mapInks.tree, 0.85), shade(m.horse, 0.7), 2)
		m.limb(0.1*u, shade(m.mapInks.tree, 0.85), at(0.02, -1.12+bob), at(0.1, -0.86+bob), at(0.32, -0.84+bob))
		m.limb(0.09*u, m.wall, at(0.26, -0.94+bob), at(0.27, -0.76+bob))
	case figureHurt:
		man(m.blue, shade(m.horse, 0.9), 4)
		m.limb(0.07*u, m.wall, at(-0.12, -1.47+bob), at(0.13, -1.45+bob))
		m.limb(0.07*u, m.wall, at(-0.12, -1.18+bob), at(0.14, -0.86+bob))
		m.limb(0.045*u, m.horse, at(0.42, 0), at(0.34, -1.08+bob))
		m.limb(0.1*u, m.blue, at(0.08, -1.12+bob), at(0.18, -0.9+bob), at(0.35, -0.98+bob))
	case figureThief:
		man(shade(m.mapInks.tree, 0.85), shade(m.horse, 0.7), 2)
		// On tiptoe, with his hands before him.
		m.limb(0.1*u, shade(m.mapInks.tree, 0.85), at(0.06, -1.12+bob), at(0.2, -0.92+bob), at(0.4, -1.08+bob))
	case figureSack:
		if rests {
			m.paint(m.wall, thin, m.curve(all(mapPoint{-0.3, 0}, mapPoint{-0.34, -0.3}, mapPoint{-0.08, -0.5}, mapPoint{0.02, -0.66}, mapPoint{0.12, -0.5}, mapPoint{0.32, -0.28}, mapPoint{0.28, 0}), true)...)
			m.quill(all(mapPoint{-0.08, -0.5}, mapPoint{0.12, -0.5}), 2.6, line)
			return
		}
		m.paint(m.wall, thin, m.curve(all(mapPoint{0.02, -1.24 + bob}, mapPoint{-0.24, -1.62 + bob}, mapPoint{-0.62, -1.56 + bob}, mapPoint{-0.74, -1.12 + bob}, mapPoint{-0.5, -0.78 + bob}, mapPoint{-0.2, -0.86 + bob}), true)...)
		man(shade(m.mapInks.tree, 0.85), shade(m.horse, 0.7), 2)
		m.limb(0.1*u, shade(m.mapInks.tree, 0.85), at(0.06, -1.1+bob), at(0.2, -1.0+bob), at(0.04, -1.24+bob))
	case figureChases:
		man(shade(m.ochre, 0.8), shade(m.rock, 0.8), 3)
		arm(shade(m.ochre, 0.8), 0.8, m.horse, 0.06)
	case figureShepherd, figureDrives:
		cloak := shade(m.straw, 0.72)
		if row == figureShepherd {
			m.limb(0.045*u, m.horse, at(0.32, 0), at(0.3, -1.6+bob))
			m.limb(0.045*u, m.horse, m.curve(all(mapPoint{0.3, -1.58 + bob}, mapPoint{0.32, -1.78 + bob}, mapPoint{0.46, -1.76 + bob}, mapPoint{0.45, -1.62 + bob}), false)...)
		}
		man(cloak, shade(m.horse, 0.9), 3)
		if row == figureDrives {
			arm(cloak, 0.95, m.horse, 0.05)
		} else {
			m.limb(0.1*u, cloak, at(0.06, -1.12+bob), at(0.18, -0.92+bob), at(0.3, -1.02+bob))
		}
	case figureWolf:
		coat := shade(m.steel, 0.52)
		far := shade(coat, 0.7)
		leg(-0.34, -0.44, 0.24, 0.12, -0.07, math.Pi/2, 0.075, far)
		leg(0.36, -0.44, 0.24, 0.12, 0.07, math.Pi*1.5, 0.075, far)
		m.paint(coat, thin, m.curve(all(mapPoint{-0.5, -0.66 + bob}, mapPoint{-0.76, -0.5}, mapPoint{-1.02, -0.26}, mapPoint{-0.84, -0.3}, mapPoint{-0.52, -0.48 + bob}), true)...)
		leg(-0.4, -0.44, 0.24, 0.12, -0.07, math.Pi*1.5, 0.085, coat)
		leg(0.32, -0.44, 0.24, 0.12, 0.07, math.Pi/2, 0.085, coat)
		m.paint(coat, thin, m.curve(all(mapPoint{-0.56, -0.56 + bob}, mapPoint{-0.4, -0.74 + bob}, mapPoint{0.1, -0.72 + bob}, mapPoint{0.4, -0.86 + bob}, mapPoint{0.62, -0.9 + bob}, mapPoint{0.8, -0.74 + bob}, mapPoint{1.04, -0.62 + bob},
			mapPoint{0.98, -0.52 + bob}, mapPoint{0.72, -0.54 + bob}, mapPoint{0.5, -0.42 + bob}, mapPoint{0, -0.38 + bob}, mapPoint{-0.4, -0.38 + bob}), true)...)
		m.plate(coat, 1.8, all(mapPoint{0.5, -0.88 + bob}, mapPoint{0.52, -1.1 + bob}, mapPoint{0.68, -0.88 + bob})...)
		m.limb(0.05*u, m.wall, at(0.76, -0.55+bob), at(0.96, -0.55+bob))
		eye := at(0.72, -0.76+bob)
		m.p.Fill(ui.Rect{X: float32(eye[0]-1.8) - m.left, Y: float32(eye[1]-1.8) - m.top, W: 3.6, H: 3.6}, m.ochre, 1.8)
	case figureTrader:
		man(shade(m.red, 0.95), shade(m.rock, 0.7), 5)
		m.limb(0.13*u, m.ochre, at(-0.14, -0.72+bob), at(-0.12, -0.64+bob))
		m.limb(0.04*u, m.horse, at(0.36, 0), at(0.3, -1.3+bob))
		m.limb(0.1*u, shade(m.red, 0.95), at(0.06, -1.12+bob), at(0.18, -0.92+bob), at(0.31, -1.0+bob))
	case figureCart, figureWares:
		m.limb(0.05*u, m.horse, at(0.7, -0.5), at(1.45, -0.62))
		wheel := func(x, y float64) {
			var rim []mapPoint
			for i := range 17 {
				sin, cos := math.Sincos(2 * math.Pi * float64(i) / 16)
				rim = append(rim, at(x+0.3*cos, y+0.3*sin))
			}
			m.fill(rim, line.Alpha(0.25))
			m.quill(rim, 0.13*u, line)
			m.quill(rim, 0.055*u, shade(m.horse, 1.3))
			for i := range 4 {
				sin, cos := math.Sincos(phase/8 + math.Pi/4*float64(i))
				m.quill([]mapPoint{at(x-0.27*cos, y-0.27*sin), at(x+0.27*cos, y+0.27*sin)}, 3, line)
			}
		}
		m.plate(m.horse, thin, all(mapPoint{-0.92, -0.42}, mapPoint{0.78, -0.42}, mapPoint{0.86, -0.78}, mapPoint{-1, -0.78})...)
		m.line(1.6, all(mapPoint{-0.95, -0.6}, mapPoint{0.8, -0.6})...)
		cover := m.curve(all(mapPoint{-1, -0.78}, mapPoint{-0.96, -1.3}, mapPoint{-0.7, -1.52}, mapPoint{-0.1, -1.46}, mapPoint{0.5, -1.52}, mapPoint{0.78, -1.3}, mapPoint{0.84, -0.78}), false)
		m.paint(m.wall, thin, cover...)
		if row == figureWares {
			// The merchants' covers are striped, and barrels hang at the side.
			for _, x := range []float64{-0.78, -0.32, 0.16, 0.6} {
				m.quill(m.curve(all(mapPoint{x - 0.04, -0.82}, mapPoint{x + 0.03, -1.12}, mapPoint{x, -1.4}), false), 0.2*u, m.red)
			}
		}
		for _, x := range []float64{-0.6, -0.1, 0.42} {
			m.quill(m.curve(all(mapPoint{x - 0.05, -0.8}, mapPoint{x + 0.03, -1.15}, mapPoint{x, -1.46}), false), 1.8, line.Alpha(0.7))
		}
		wheel(-0.55, -0.3)
		wheel(0.45, -0.3)
	case figureDray:
		horse(shade(m.horse, 1.2), nil)
	case figureSheep, figureTrots:
		graze := 0.1 * math.Sin(phase)
		for i, x := range []float64{-0.24, -0.1, 0.14, 0.26} {
			swing := 0.0
			if row == figureTrots {
				graze = -0.12 + 0.03*math.Sin(phase*2)
				swing = 0.11 * math.Sin(phase+math.Pi*float64(i))
			}
			m.limb(0.05*u, shade(line, 1), at(x, -0.25), at(x+swing, 0))
		}
		m.paint(shade(m.wall, 1.12), thin, m.curve(all(mapPoint{-0.4, -0.4}, mapPoint{-0.3, -0.62}, mapPoint{-0.08, -0.6}, mapPoint{0.1, -0.66}, mapPoint{0.32, -0.56}, mapPoint{0.38, -0.36}, mapPoint{0.2, -0.2}, mapPoint{0, -0.24}, mapPoint{-0.24, -0.18}), true)...)
		m.paint(shade(m.rock, 0.6), 1.8, m.curve(all(mapPoint{0.34, -0.5 + graze}, mapPoint{0.5, -0.44 + graze}, mapPoint{0.6, -0.24 + graze}, mapPoint{0.5, -0.2 + graze}, mapPoint{0.36, -0.32 + graze}), true)...)
	case figureFlag:
		m.limb(0.035*u, m.thatch, at(0.6, 0), at(0.6, -1.5))
		flag(0.6, -1.46, 1.3, 0.62, m.red)
	case figureFire:
		m.limb(0.09*u, m.horse, at(-0.3, 0), at(0.3, -0.12))
		m.limb(0.09*u, m.horse, at(0.3, 0), at(-0.3, -0.12))
		for i, ink := range []s.Color{m.red, s.Hex("#f08a2c"), s.Hex("#ffd769")} {
			k := 1 - 0.3*float64(i)
			lick := 0.08 * math.Sin(phase+float64(i))
			m.fill(m.curve(all(mapPoint{-0.24 * k, -0.12}, mapPoint{-0.2 * k, -0.4 * k}, mapPoint{lick, (-0.85 + lick) * k}, mapPoint{0.18 * k, -0.42 * k}, mapPoint{0.24 * k, -0.12}), true), ink)
		}
	case figureCrow:
		flap := 0.34 * math.Sin(phase)
		m.fill(m.curve(all(mapPoint{-0.4, -1.02}, mapPoint{0, -1.1}, mapPoint{0.36, -1.04}, mapPoint{0, -0.94}), true), line)
		m.fill(m.curve(all(mapPoint{-0.14, -1.05}, mapPoint{-0.34, -1.1 - flap*2}, mapPoint{0.02, -1.08 - flap}, mapPoint{0.16, -1.05}), true), line)
	case figureSmoke:
		m.fill(m.curve(all(mapPoint{-0.4, -0.9}, mapPoint{-0.24, -1.26}, mapPoint{0.12, -1.3}, mapPoint{0.4, -1.02}, mapPoint{0.28, -0.7}, mapPoint{-0.1, -0.6}), true), shade(m.steel, 1.08))
	}
}

// farmer paints one who works in the fields, bent over it, or runs from them. at
// is a place in the picture, and leg paints a leg that walks.
func (m *mapPen) farmer(row figureRow, step int, at func(x, y float64) mapPoint, leg func(hipX, hipY, swing, lift, knee, turn, width float64, ink s.Color)) {
	const u = figureUnit
	coat, hose := shade(m.rock, 0.95), shade(m.horse, 0.9)
	// Who once was a thief still has his hood.
	atones := row == figureAtones
	if atones {
		row, coat = figureSows, shade(m.mapInks.tree, 0.85)
	}
	beat, phase := float64(step)/figureSteps, 2*math.Pi*float64(step)/figureSteps
	rests := step == figureSteps
	// lean is how far the back is bent.
	lean, walks := 0.12, true
	// raised is how high the hoe is: it goes up slowly and falls fast.
	raised := easeIn(beat / 0.5)
	if beat > 0.5 {
		raised = max(1-(beat-0.5)/0.12, 0)
	}
	switch row {
	case figureHoes:
		walks = false
		lean = 0.95 - 1.15*raised
		if rests {
			lean = 0.2
		}
	case figureGleans:
		walks = false
		lean = 1.25 + 0.08*math.Sin(phase)
	case figureFlees:
		lean = 0.42
	}
	if walks {
		swing := 0.2
		if row == figureFlees {
			swing = 0.36
		}
		leg(0.02, -0.66, swing, 0.14, 0.09, math.Pi, 0.1, shade(hose, 0.75))
		leg(-0.02, -0.66, swing, 0.14, 0.09, 0, 0.11, hose)
	} else {
		m.limb(0.1*u, shade(hose, 0.75), at(0.03, -0.66), at(0.22, -0.34), at(0.24, 0))
		m.limb(0.11*u, hose, at(-0.03, -0.66), at(-0.06, -0.34), at(-0.2, 0))
	}
	// on is a place on the back, up from the hip and forward of it.
	sin, cos := math.Sincos(lean)
	on := func(up, fore float64) mapPoint { return at(sin*up+cos*fore, -0.62-cos*up+sin*fore) }
	hoe := func(x, y, turn float64) {
		sin, cos := math.Sincos(turn)
		m.limb(0.05*u, m.horse, at(x-0.3*cos, y-0.3*sin), at(x+0.78*cos, y+0.78*sin))
		// Its iron stands across the end of the shaft.
		sin2, cos2 := math.Sincos(turn + 1.75)
		tx, ty := x+0.78*cos, y+0.78*sin
		m.limb(0.13*u, m.steel, at(tx-0.04*cos2, ty-0.04*sin2), at(tx+0.27*cos2, ty+0.27*sin2))
	}
	if row == figureGleans {
		// The basket on the back, with ears of corn.
		m.paint(m.thatch, 2, m.curve([]mapPoint{on(0.12, -0.16), on(0.1, -0.46), on(0.5, -0.5), on(0.52, -0.16)}, true)...)
		for i := range 4 {
			m.limb(0.03*u, m.ochre, on(0.48, -0.44+0.09*float64(i)), on(0.7, -0.52+0.12*float64(i)))
		}
	}
	if row == figureFlees {
		// The hoe goes over the shoulder.
		hoe(-0.02, -1.24, -2.7)
	}
	m.paint(coat, 2.2, m.curve([]mapPoint{on(0.6, -0.15), on(0.67, 0), on(0.6, 0.15), on(0.28, 0.16), on(-0.04, 0.21), on(-0.08, 0), on(-0.04, -0.21), on(0.28, -0.16)}, true)...)
	m.quill([]mapPoint{on(0.24, -0.16), on(0.24, 0.16)}, 2.6, m.mapInks.line)
	hx, hy := sin*0.8+0.03, -0.62-cos*0.8
	m.paint(m.skin, 1.8, m.curve([]mapPoint{at(hx-0.1, hy), at(hx, hy-0.13), at(hx+0.12, hy-0.02), at(hx+0.08, hy+0.13), at(hx-0.08, hy+0.12)}, true)...)
	if atones {
		m.paint(shade(m.mapInks.tree, 0.7), 1.8, m.curve([]mapPoint{at(hx-0.17, hy+0.16), at(hx-0.15, hy-0.12), at(hx+0.02, hy-0.2), at(hx+0.08, hy-0.08), at(hx-0.02, hy+0.06)}, true)...)
	} else {
		m.limb(0.055*u, m.thatch, at(hx-0.22, hy-0.05), at(hx, hy-0.11), at(hx+0.22, hy-0.03))
		m.paint(m.thatch, 1.8, m.curve([]mapPoint{at(hx-0.09, hy-0.09), at(hx, hy-0.24), at(hx+0.09, hy-0.09)}, true)...)
	}
	shoulder := on(0.52, 0.04)
	switch row {
	case figureHoes:
		if rests {
			// Both hands lie on the end of the shaft, the iron on the ground.
			hoe(0.46, -0.8, math.Pi/2)
			m.limb(0.1*u, coat, shoulder, at(0.3, -0.86), at(0.46, -1.08))
			return
		}
		x, y, turn := 0.62-0.34*raised, -0.62-0.82*raised, 0.86-2.9*raised
		hoe(x, y, turn)
		m.limb(0.1*u, coat, shoulder, at(x-0.04, y))
		if beat > 0.6 && beat < 0.9 {
			// Earth flies up where it struck.
			for i := range 4 {
				m.limb(0.05*u, m.horse, at(1.0+0.13*float64(i), -0.12-0.1*float64(i%2)-0.5*(beat-0.6)), at(1.04+0.13*float64(i), -0.14-0.1*float64(i%2)-0.5*(beat-0.6)))
			}
		}
	case figureSows:
		m.paint(m.wall, 2, m.curve([]mapPoint{on(0.02, 0.08), on(0.26, 0.1), on(0.26, 0.4), on(0, 0.38)}, true)...)
		// The arm goes from the bag out to the front.
		throw := 0.5 - 0.5*math.Cos(phase)
		x, y := 0.3+0.42*throw, -0.8-0.24*throw
		m.limb(0.1*u, coat, shoulder, at(x-0.1, y+0.06), at(x, y))
		if throw > 0.6 {
			for i := range 5 {
				m.limb(0.035*u, m.ochre, at(x+0.12+0.09*float64(i), y+0.04+0.1*float64((i*2)%5)), at(x+0.15+0.09*float64(i), y+0.06+0.1*float64((i*2)%5)))
			}
		}
	case figureGleans:
		reach := 0.5 - 0.5*math.Cos(phase)
		m.limb(0.1*u, coat, shoulder, at(0.62+0.1*reach, -0.5+0.3*reach), at(0.6+0.16*reach, -0.34+0.26*reach))
		m.limb(0.035*u, m.ochre, at(0.6+0.16*reach, -0.3+0.26*reach), at(0.78+0.16*reach, -0.5+0.26*reach))
	case figureFlees:
		m.limb(0.1*u, coat, shoulder, at(0.3, -0.92), at(0.14, -1.16))
	}
}

// countryShader shows figures from their atlas, each with a shadow under it.
var countryShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var Cells vec2

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	alpha := instanceData(3) * Strength
	if instanceData(2) > 1.5 {
		d := length(q-0.5) * 2
		return vec4(1, 0.66, 0.26, 1) * 0.5 * exp(-d*d*4.5) * smoothstep(1, 0.7, d) * alpha
	}
	if instanceData(2) > 0.5 {
		q.x = 1 - q.x
	}
	at := clamp(q, 0.006, 0.994) + vec2(instanceData(0), instanceData(1))
	c := image0Sample(at / Cells * image0Size())
	foot := (q - vec2(0.5, 0.945)) / vec2(0.34, 0.05)
	shadow := 0.3 * smoothstep(1, 0.4, length(foot)) * instanceData(4)
	return (c + vec4(0, 0, 0, shadow)*(1-c.a)) * alpha
}
`)
})

// countryWay is a way measured in its length.
type countryWay struct {
	points []mapPoint
	along  []float64
	// from and to are how long the stretches are at its ends where one comes out of
	// a wood, or is lost in it.
	from, to float64
}

func newCountryWay(points ...[]mapPoint) *countryWay {
	pen, way := &mapPen{}, &countryWay{}
	for _, part := range points {
		way.points = append(way.points, pen.curve(part, false)...)
	}
	return way.measure()
}

func (way *countryWay) measure() *countryWay {
	way.along = make([]float64, len(way.points))
	for i := 1; i < len(way.points); i++ {
		way.along[i] = way.along[i-1] + math.Hypot(way.points[i][0]-way.points[i-1][0], way.points[i][1]-way.points[i-1][1])
	}
	return way
}

// into is the way that leaves this one so far along it for a wood.
func (way *countryWay) into(far float64, points ...mapPoint) *countryWay {
	i, _ := slices.BinarySearch(way.along, far)
	x, y, _ := way.at(far)
	kept := append(slices.Clone(way.points[:i]), (&mapPen{}).curve(append([]mapPoint{{x, y}}, points...), false)...)
	return (&countryWay{points: kept, to: 36}).measure()
}

// back is the way the other way about.
func (way *countryWay) back() *countryWay {
	return (&countryWay{points: backward(way.points), from: way.to, to: way.from}).measure()
}

// shows is how much of one so far along it shows.
func (way *countryWay) shows(far float64) float64 {
	shown := 1.0
	if way.from > 0 {
		shown = min(shown, far/way.from)
	}
	if way.to > 0 {
		shown = min(shown, (way.long()-far)/way.to)
	}
	return max(shown, 0)
}

func (way *countryWay) long() float64 { return way.along[len(way.along)-1] }

// at is the place so far along the way, and whether it leads to the left there.
func (way *countryWay) at(far float64) (x, y float64, left bool) {
	i, _ := slices.BinarySearch(way.along, far)
	i = min(max(i, 1), len(way.along)-1)
	a, b := way.points[i-1], way.points[i]
	t := min(max((far-way.along[i-1])/max(way.along[i]-way.along[i-1], 0.001), 0), 1)
	// Which way it leads is told from further off, for no one to turn about at a bend.
	c, d := way.points[max(i-6, 0)], way.points[min(i+6, len(way.points)-1)]
	return a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, d[0] < c[0]
}

// near is how far along the way it comes closest to x.
func (way *countryWay) near(x float64) float64 {
	best, far := math.Inf(1), 0.0
	for i, at := range way.points {
		if off := math.Abs(at[0] - x); off < best {
			best, far = off, way.along[i]
		}
	}
	return far
}

func backward(points []mapPoint) []mapPoint {
	points = slices.Clone(points)
	slices.Reverse(points)
	return points
}

// countrySpot is how far to the east they stop the wagon.
const countrySpot = 214

// countryWays are where the travelers go.
var countryWays = sync.OnceValue(func() (ways struct{ out, in, war, raid, home, loot, patrol *countryWay }) {
	ways.out, ways.in = newCountryWay(backward(append(slices.Clone(countryRoad), countryClimb[1:]...))), newCountryWay(append(slices.Clone(countryRoad), countryClimb[1:]...))
	// Into the wood of the robbers, back from it, and where they drive the wagon.
	ways.raid = ways.out.into(ways.out.near(268), mapPoint{246, 590}, mapPoint{230, 630}, mapPoint{222, 672})
	ways.home = ways.raid.back()
	ways.loot = ways.out.into(ways.out.near(countrySpot), mapPoint{166, 596}, mapPoint{132, 630}, mapPoint{144, 666}, mapPoint{204, 690})
	// The troop turns off the road where the lane to the south begins.
	ways.war = newCountryWay(append(backward(countryClimb), []mapPoint{{1040, 512}, {880, 492}, {815, 506}, {830, 590}, {800, 700}, {850, 810}, {960, 900}, {1010, 1050}}...))
	ways.patrol = newCountryWay(append(backward(countryEast), []mapPoint{{1040, 512}, {880, 492}, {700, 486}, {520, 512}, {372, 528}, {230, 566}, {90, 628}, {-60, 668}}...))
	return ways
})

// countryCast gathers the figures of a moment.
type countryCast struct {
	figures []countryFigure
	t       float64
	night   bool
	// tale is the one that is told since began, and before the one ahead of it.
	tale, before countryTale
	began        float64
	// turned has those who travel face against their way, as they flee back along it.
	turned bool
	// seed sets what comes by chance.
	seed int
}

func (cast *countryCast) add(f countryFigure) {
	if f.alpha <= 0 {
		return
	}
	if f.size == 0 {
		f.size = 1
	}
	cast.figures = append(cast.figures, f)
}

// torch lights up what is about x and y at night.
func (cast *countryCast) torch(x, y, size float64) {
	if cast.night {
		flicker := 0.9 + 0.07*math.Sin(7.3*cast.t+x*0.1) + 0.03*math.Sin(17*cast.t)
		cast.add(countryFigure{row: figureGlow, x: x, y: y, size: size, alpha: flicker})
	}
}

// step is the picture of a movement far units on, of which one takes stride.
func countryStep(far, stride float64) int {
	return int(math.Floor(math.Mod(far/stride, 1)*figureSteps+figureSteps)) % figureSteps
}

// travels has a figure go along a way. moves is false while it stands. aside is how
// far off the middle of the way it keeps.
func (cast *countryCast) travels(row figureRow, way *countryWay, far, aside float64, moves bool) (x, y float64, shown bool) {
	if far <= 0 || far > way.long() {
		return 0, 0, false
	}
	x, y, left := way.at(far)
	y += aside
	left = left != cast.turned
	stride := 17.0
	switch row {
	case figureKnight, figureCaptain, figureRider, figureDray:
		stride = 34
	case figureCart, figureWares:
		stride = 44
	case figureHurt:
		stride = 14
	}
	step := figureSteps
	if moves {
		step = countryStep(far+aside*3, stride)
	} else if row == figureCart || row == figureWares {
		step = countryStep(far, stride)
	}
	// They come out of the gate, and go in, out of the dark.
	alpha := gateDark(x, y) * way.shows(far)
	cast.add(countryFigure{row: row, step: step, x: x, y: y, alpha: alpha, left: left})
	return x, y, alpha > 0
}

// gateDark is how much of one shows who passes the castle's gate at x and y.
func gateDark(x, y float64) float64 {
	if math.Abs(x-countryPeak[0]) > 30 || y > 275 {
		return 1
	}
	return min(max((y-248)/12, 0), 1)
}

// wagon is a cart with its horse.
func (cast *countryCast) wagon(way *countryWay, far float64, moves bool) {
	cast.travels(figureDray, way, far+34, 0, moves)
	if x, y, ok := cast.travels(figureCart, way, far, 1, moves); ok {
		cast.torch(x, y-16, 1.3*way.shows(far))
	}
}

// goes is how far one has come by t who began at start and goes so fast.
func goes(t, start, speed float64) float64 { return max(t-start, 0) * speed }

// silver is the tale of the wagon that is robbed.
func (cast *countryCast) silver(t float64, count func(int) int) {
	ways, end := countryWays(), cast.tale.end
	out := ways.out
	spot := out.near(countrySpot)
	// It sets out from behind the gate, with all who go before it.
	const sets, stands, behind = 1.0, 25.0, 90.0
	stops := sets + (spot+behind)/countryWalks
	// fled is when the fight is over, and comes when the knight is there.
	fled, comes := stops+15.5, stops+15.5
	switch end {
	case endGuards:
		fled, comes = stops+11, stops+18
	case endRobbed:
		fled, comes = stops+11, stops+21
	case endShy:
		fled = stops + 0.5
	}
	held := end != endShy && t > stops
	far := min(goes(t, sets, countryWalks)-behind, spot) + goes(t, stops+stands, countryWalks)
	way, drives := out, 0.0
	switch end {
	case endShy:
		far = goes(t, sets, countryWalks) - behind
	case endRobbed:
		drives = goes(t, fled+2.5, 38)
		far = min(far, spot) + drives
		if drives > 0 {
			way = ways.loot
		}
	}
	moves := !held || t > stops+stands || drives > 0
	cast.wagon(way, far, moves)
	sx, sy, _ := out.at(spot)
	cx, cy, _ := way.at(min(far, way.long()))

	// fights is how far the guards have left the wagon to meet the robbers.
	fights := easeIn((t-stops)/1.5) * (1 - easeIn((t-fled-3)/2.5))
	if !held {
		fights = 0
	}
	guards := []mapPoint{{66, -9}, {66, 10}, {-34, -9}, {-34, 10}, {-54, 0}, {84, 1}}
	guarding, robbing := min(count(cast.tale.guards()), len(guards)), cast.tale.robbers(count)
	// Each guard has a robber before him. Those of whom there are more help the one
	// beside them, from the other side. i counts from the left, of so many on his side.
	pairs := min(guarding, robbing)
	duel := func(i, all int) (x, y, helps float64) {
		k := i * pairs / all
		helps = float64(i - (k*all+pairs-1)/pairs)
		return sx + 10 + 46*(float64(k)-float64(pairs-1)/2), sy + 28 + 4*float64(k%2) + 9*helps, min(helps, 1)
	}
	for i := range guarding {
		// The road leads to the left: who is further along it stands further left.
		place := 0
		for j, other := range guards[:guarding] {
			if other[0] > guards[i][0] || other[0] == guards[i][0] && j < i {
				place++
			}
		}
		tx, ty, helps := duel(place, guarding)
		tx += 38*helps - 20
		if end == endRobbed && t > fled {
			// They run for the castle.
			at := spot + guards[i][0] - goes(t, fled, 50)
			if at <= 0 {
				continue
			}
			x, y, _ := out.at(at)
			y += guards[i][1]
			on := easeIn((t - fled) / 2)
			cast.add(countryFigure{row: figureSpear, step: countryStep(at+5*float64(i), 26), x: tx + (x-tx)*on, y: ty + (y-ty)*on, alpha: gateDark(x, y)})
			continue
		}
		at := far + guards[i][0]
		x, y, _ := out.at(at)
		if at <= 0 || at >= out.long() {
			continue
		}
		y += guards[i][1]
		if fights > 0 {
			x, y = x+(tx-x)*fights, y+(ty-y)*fights
			row, step := figureFight, countryStep(t+0.37*float64(i), 1.1)
			if fights < 1 {
				row, step = figureSpear, countryStep(t, 0.6)
			} else if t > fled {
				step = figureSteps
				row = figureSpear
			}
			cast.add(countryFigure{row: row, step: step, x: x, y: y, alpha: 1, left: i%2 == 1})
			continue
		}
		cast.travels(figureSpear, out, at, guards[i][1], moves)
	}
	for i := range robbing {
		// dares is how far they come: at a strong guard they think better of it.
		sees, dares := stops-2.5, 1.0
		if end == endShy {
			sees, dares = stops-6, 0.5
		}
		goesBack := easeIn((t - fled - 0.25*float64(i)) / 4)
		if end == endRobbed {
			goesBack = 0
		}
		if t < sees || goesBack >= 1 {
			continue
		}
		hx, hy := 218+26*float64(i%4), 716+9*float64(i/4)
		tx, ty, helps := duel(i, robbing)
		tx -= 38 * helps
		on := dares * easeIn((t-sees)/3.6) * (1 - goesBack)
		x, y, shown := hx+(tx-hx)*on, hy+(ty-hy)*on, min(on*6, 1)
		row, step := figureRobs, countryStep(t+0.61*float64(i), 0.95)
		if on < 0.98 {
			row, step = figureRobber, countryStep(t+0.2*float64(i), 0.42)
			if on == dares {
				step = figureSteps
			}
		}
		left := tx < hx
		if goesBack > 0 {
			left = !left
		} else if on >= 0.98 {
			left = i%2 == 0
		}
		if end == endRobbed && t > fled {
			// They run along with the wagon.
			with := easeIn((t - fled) / 3)
			x += (cx - 62 + 24*float64(i) - x) * with
			y += (cy + 15 - 26*float64(i%2) - y) * with
			shown = way.shows(far)
			row, step, left = figureRobber, countryStep(t+0.2*float64(i), 0.42), drives < 90
		}
		cast.add(countryFigure{row: row, step: step, x: x, y: y, alpha: shown, left: left})
	}
	if end == endShy {
		return
	}
	// The knight, who reaches them at a gallop and then takes the lead.
	halt := spot + 40
	leaves := comes - halt/countryGallops
	if t <= leaves {
		return
	}
	run := min(goes(t, leaves, countryGallops), halt)
	goesOn := stops + stands - 2
	gallops := t < comes
	// He turns on them, off the road.
	charge := 0.0
	if end != endGuards && t > comes-0.6 {
		charge = easeIn((t-comes+0.6)/1.6) * (1 - easeIn((t-comes-4)/3))
	}
	turned := false
	if end == endRobbed {
		// He finds their tracks at the wood, and rides back to tell of it.
		goesOn = comes + 8
		run -= goes(t, goesOn, 1.4*countryRides)
		turned = t > goesOn
	} else {
		run += goes(t, goesOn, countryWalks*1.12)
	}
	if run <= 0 || run >= out.long() {
		return
	}
	x, y, left := out.at(run)
	step := figureSteps
	if gallops || t > goesOn || charge > 0.02 && charge < 0.98 {
		step = countryStep(run+60*charge, 34)
	}
	alpha := gateDark(x, y)
	// He keeps to the far side of all who stand about the wagon.
	past := easeIn((spot+60-math.Abs(run-spot))/120*2 - 1)
	cast.add(countryFigure{row: figureKnight, step: step, x: x + 46*charge, y: y - 12*(1-charge)*past + 46*charge, size: 1.08, alpha: alpha, left: left != turned && charge < 0.5})
	cast.torch(x+46*charge, y-30+46*charge, 1.5*alpha)
	if gallops {
		cast.dust(x, y-8, run, left)
	}
}

// dust is what one at a gallop leaves behind.
func (cast *countryCast) dust(x, y, far float64, left bool) {
	back := 1.0
	if left {
		back = -1
	}
	for i := range 4 {
		gone := math.Mod(far/40+float64(i)/4, 1)
		cast.add(countryFigure{row: figureSmoke, step: i, x: x - back*(18+44*gone), y: y + 14 - 8*gone, size: 0.25 + 0.35*gone, alpha: 0.34 * (1 - gone)})
	}
}

// war is the story of the troop that marches off.
func (cast *countryCast) war(t float64, count func(int) int) {
	ways := countryWays()
	if far := goes(t, 4, countryGallops); far > 0 {
		if x, y, ok := cast.travels(figureRider, ways.in, far, 0, true); ok {
			cast.dust(x, y, far, false)
			cast.torch(x, y-28, 1.3)
		}
	}
	n := func(k int) float64 { return rainNoise(cast.tale.number, 1460+k) }
	column := &countryColumn{cast: cast, way: ways.war, lead: goes(t, 31, countryWalks)}
	column.captain()
	column.pairs(figureRider, count(4+int(5*n(1))), 46, 18)
	column.back += 4
	column.pairs(figureSpear, count(10+int(8*n(2))), 24, 17)
	for range min(count(1+int(3*n(3))), 4) {
		column.wagon()
	}
	column.pairs(figureSpear, count(4), 24, 17)
}

// countryColumn is a troop on its way. back is how far behind the lead the next are.
type countryColumn struct {
	cast       *countryCast
	way        *countryWay
	lead, back float64
}

func (c *countryColumn) captain() {
	if x, y, ok := c.cast.travels(figureCaptain, c.way, c.lead, 0, true); ok {
		c.cast.torch(x, y-28, 1.6)
	}
	c.back = 52
}

// pairs go two by two, apart from the next two and wide from each other.
func (c *countryColumn) pairs(row figureRow, count int, apart, wide float64) {
	for i := range count {
		// They keep in step, but not to a hair.
		aside, late := wide*(float64(i%2)-0.5), 5*float64(i%2)+3*rainNoise(i, 1400+int(row))
		x, y, ok := c.cast.travels(row, c.way, c.lead-c.back-late, aside, true)
		if ok && i%4 == 0 {
			c.cast.torch(x, y-26, 1.2)
		}
		if i%2 == 1 || i == count-1 {
			c.back += apart
		}
	}
}

func (c *countryColumn) wagon() {
	c.back += 62
	c.cast.wagon(c.way, c.lead-c.back, true)
	c.back += 26
}

// hunt is the tale of the troop that goes after the robbers.
func (cast *countryCast) hunt(t float64, count func(int) int) {
	ways := countryWays()
	const sets, outward, homeward = 4.0, 26.0, 24.0
	riders, foot := min(count(4), 6), min(count(8), 14)
	there := sets + ways.raid.long()/outward
	leaves := there + 21
	if t < leaves {
		column := &countryColumn{cast: cast, way: ways.raid, lead: goes(t, sets, outward)}
		column.captain()
		column.pairs(figureRider, riders, 46, 18)
		column.back += 4
		column.pairs(figureSpear, foot, 24, 17)
	}
	// What goes on in the wood is told by the birds and the dust over it.
	if in := t - there - 2; in > 0 && in < 18 {
		for i := range 5 {
			gone := math.Mod(in/2.6+float64(i)/5, 1)
			fades := min(in, 18-in, 1)
			cast.add(countryFigure{row: figureSmoke, step: i, x: 206 + 80*rainNoise(i+5*int(in/2.6+float64(i)/5), 1470), y: 690 - 26*gone, size: 0.4 + 0.6*gone, alpha: 0.5 * fades * (1 - gone) * min(gone*6, 1)})
		}
		for i := range 7 {
			n := func(k int) float64 { return rainNoise(i, 1480+k) }
			if up := (in - 2*n(1)) / 9; up > 0 && up < 1 {
				cast.add(countryFigure{row: figureCrow, step: countryStep(in+n(2), 0.6), x: 220 + 60*n(3) + 520*(n(4)-0.5)*up, y: 690 - 420*up - 60*up*n(5), size: 0.5, alpha: 0.9 * min(up*10, (1-up)*4, 1), left: n(4) < 0.5})
			}
		}
	}
	if t < leaves {
		return
	}
	column := &countryColumn{cast: cast, way: ways.home, lead: goes(t, leaves, homeward)}
	column.captain()
	if cast.tale.end == endWon {
		column.pairs(figureRider, riders, 46, 18)
		column.back += 4
		// Each of them has a guard at his side.
		robbers := cast.tale.robbers(count)
		for range robbers {
			cast.travels(figureCaptive, column.way, column.lead-column.back, 6, true)
			cast.travels(figureSpear, column.way, column.lead-column.back-4, -9, true)
			column.back += 22
		}
		column.wagon()
		column.pairs(figureSpear, max(foot-robbers, 0), 24, 17)
		return
	}
	column.pairs(figureSpear, foot/2, 24, 17)
	column.pairs(figureHurt, foot-foot/2, 24, 15)
	column.back += 14
	column.pairs(figureRider, riders, 46, 18)
	// The robbers come out and look after them.
	for i := range cast.tale.robbers(count) {
		since := t - leaves - 8 - 0.5*float64(i)
		on := easeIn(since/2) * (1 - easeIn((since-13)/2))
		if on <= 0 {
			continue
		}
		step := figureSteps
		if on < 1 {
			step = countryStep(t, 0.5)
		}
		cast.add(countryFigure{row: figureRobber, step: step, x: 206 + 25*float64(i), y: 706 - 50*on - 5*float64(i%2), alpha: min(on*3, 1), left: since > 13})
	}
}

// patrol rides through from the east.
func (cast *countryCast) patrol(t float64, count func(int) int) {
	way := countryWays().patrol
	riders := 3
	if cast.tale.after {
		riders = 7
	}
	for i := range count(riders) {
		row := figureRider
		if i == 0 {
			row = figureCaptain
		}
		far := goes(t, 0, countryRides) - 40*float64((i+1)/2)
		x, y, ok := cast.travels(row, way, far, 16*float64(i%2)*float64(min(i, 1))-8*float64(min(i, 1)), true)
		if ok && i%2 == 0 {
			cast.torch(x, y-28, 1.4)
		}
	}
}

// countryErrands are the ways of those who have something to do elsewhere. Each begins
// at the door of a house, and leads out of the country or, where home is set, to the
// door of another. The first two come from the north, away from where the watch goes.
var countryErrands = sync.OnceValue(func() (errands []*countryWay) {
	for _, errand := range []struct {
		way  []mapPoint
		home bool
	}{
		{[]mapPoint{{642, 447}, {652, 467}, {692, 478}, {716, 466}, {742, 390}, {724, 280}, {770, 160}, {760, 60}, {790, -70}}, false},
		{[]mapPoint{{799, 445}, {794, 470}, {752, 478}, {728, 460}, {742, 390}, {724, 280}, {770, 160}, {760, 60}, {790, -70}}, false},
		{[]mapPoint{{1014, 744}, {1050, 744}, {1064, 704}, {1072, 652}, {1140, 580}, {1168, 536}, {1230, 540}, {1380, 560}, {1500, 530}, {1680, 505}}, false},
		{[]mapPoint{{564, 677}, {600, 686}, {656, 692}, {706, 716}, {790, 728}, {802, 690}, {828, 590}, {812, 520}, {802, 486}, {799, 445}}, true},
		{[]mapPoint{{744, 688}, {752, 724}, {800, 730}, {850, 810}, {960, 900}, {1010, 1070}}, false},
		{[]mapPoint{{990, 465}, {994, 494}, {1050, 508}, {1120, 508}, {1230, 540}, {1380, 560}, {1500, 530}, {1680, 505}}, false},
		{[]mapPoint{{907, 460}, {902, 482}, {850, 492}, {808, 504}, {830, 590}, {802, 690}, {850, 810}, {960, 900}, {1010, 1070}}, false},
	} {
		way := newCountryWay(errand.way)
		way.from = 12
		if errand.home {
			way.to = 12
		}
		errands = append(errands, way)
	}
	return errands
})

// errands has peasants go somewhere and come home again: to the next village, or to a
// neighbor with something they carry. At night some are on their way home still.
func (cast *countryCast) errands(count func(int) int) {
	about, ways := min(count(6), 12), countryErrands()
	if cast.night {
		about, ways = min(count(2), 4), ways[:2]
	}
	for i := range about {
		way := ways[i%len(ways)]
		pace := 12 + 4*rainNoise(i, 1410)
		walk, stays := way.long()/pace, 20+25*rainNoise(i, 1411)
		round := 2*walk + 2*stays
		at := math.Mod(cast.t+round*rainNoise(i, 1412), round)
		// In uneasy times most stay at home, once they are back there.
		if i%3 != 0 && cast.uneasy(cast.t-at) {
			continue
		}
		far, back := at*pace, at > walk+stays
		if back {
			far = way.long() - (at-walk-stays)*pace
		} else if cast.night {
			continue
		}
		cast.turned = back
		if x, y, ok := cast.travels(figurePeasant, way, far, 0, true); ok {
			cast.torch(x, y-14, way.shows(far))
		}
		cast.turned = false
	}
}

// dailyLife is what goes on whatever else happens.
func (cast *countryCast) dailyLife(count func(int) int) {
	t := cast.t
	cast.errands(count)
	for i, at := range []mapPoint{{120, 230}, {196, 300}, {600, 150}, {560, 900}, {890, 150}, {1300, 740}, {1366, 722}, {120, 830}, {90, 110}, {640, 850}} {
		if cast.night || i >= count(7) {
			break
		}
		f := countryFigure{row: figureHoes, x: at[0] + 26*math.Sin(t/47+float64(i)), y: at[1], size: 0.94, alpha: 1, left: i%2 == 0}
		switch i % 5 {
		case 2:
			// This one walks up and down the strip to sow it.
			f.row, f.step = figureSows, countryStep(t, 1.9)
			f.y += 34 * math.Asin(math.Sin(t/7+float64(i))) / (math.Pi / 2)
			f.left = math.Cos(t/47+float64(i)) < 0
		case 4:
			f.row, f.step = figureGleans, countryStep(t+float64(i), 2.6)
		default:
			// They hoe a while, and lean on it a while.
			f.step = figureSteps
			if math.Mod(t/21+rainNoise(i, 1420), 1) < 0.72 {
				f.step = countryStep(t+3*rainNoise(i, 1421), 2.3)
			}
		}
		cast.flees(&f, i)
		cast.add(f)
	}
	cast.chats(count)
	cast.evening(count)
	cast.shepherd()
	cast.wolves()
	cast.atones()
	for i := range min(count(8), 18) {
		if cast.night {
			break // they are in the barn
		}
		n := func(k int) float64 { return rainNoise(i, 1430+k) }
		x, y := countryFold[0]+70*(n(1)-0.5)+7*math.Sin(t*0.05+9*n(2)), countryFold[1]+84*(n(3)-0.5)+4*math.Sin(t*0.04+9*n(4))
		sheep := countryFigure{row: figureSheep, step: countryStep(t+9*n(5), 5+3*n(6)), x: x, y: y, size: 0.82, alpha: 1, left: n(7) > 0.5}
		cast.strays(&sheep, i)
		cast.add(sheep)
	}
	// Sentries at the gate, and the camp with its fire.
	for i, at := range []mapPoint{{1268, 262}, {1332, 262}, {countryCamp[0] - 32, countryCamp[1] + 38}, {countryCamp[0] + 38, countryCamp[1] + 36}, {countryCamp[0] + 74, countryCamp[1] + 52}} {
		cast.add(countryFigure{row: figureSpear, step: figureSteps, x: at[0], y: at[1], alpha: 1, left: i%2 == 1})
		if i < 2 {
			cast.torch(at[0], at[1]-26, 1.3)
		}
	}
	pace := 70 * math.Asin(math.Sin(t*0.12)) / (math.Pi / 2)
	cast.add(countryFigure{row: figureSpear, step: countryStep(math.Abs(pace)+t*0.01, 17), x: countryCamp[0] + pace, y: countryCamp[1] - 52, alpha: 1, left: math.Cos(t*0.12) < 0})
	fx, fy := countryCamp[0]+4, countryCamp[1]+36
	cast.add(countryFigure{row: figureFire, step: countryStep(t, 0.8), x: fx, y: fy, size: 0.95, alpha: 1})
	cast.torch(fx, fy-8, 2.6)
	cast.add(countryFigure{row: figureFlag, step: countryStep(t, 1.6), x: 1230, y: 78, size: 0.8, alpha: 1})
	cast.add(countryFigure{row: figureFlag, step: countryStep(t+0.5, 1.5), x: countryCamp[0] + 4, y: countryCamp[1] - 64, size: 0.55, alpha: 1})
	for i, house := range countryHouses {
		if i%2 == 1 || i%6 == 4 {
			continue
		}
		for puff := range 4 {
			gone := math.Mod(t/7+float64(puff)/4+rainNoise(i, 1440), 1)
			cast.add(countryFigure{row: figureSmoke, step: puff, x: house.x + house.long*0.22 + 30*gone + 4*math.Sin(t+float64(puff)*2), y: house.y - 24 - 48*gone, size: 0.18 + 0.5*gone, alpha: 0.4 * (1 - gone) * min(gone*6, 1)})
		}
	}
	if !cast.night {
		flight := math.Mod(t, 58) / 26
		for i := range 6 {
			if flight < 1 {
				n := func(k int) float64 { return rainNoise(i, 1450+k) }
				cast.add(countryFigure{row: figureCrow, step: countryStep(t+n(1), 0.7+0.2*n(2)), x: -60 + 1720*flight + 90*n(3) - 40*float64(i), y: 190 + 60*n(4) + 40*math.Sin(3*flight+n(5)), size: 0.5 + 0.14*n(6), alpha: 0.9})
			}
		}
	}
}

// flees has one in the fields beside the robbers' wood run off, and come back when
// all is over.
func (cast *countryCast) flees(f *countryFigure, i int) {
	to, ok := map[int]mapPoint{0: {-10, -70}, 1: {40, -70}, 7: {-70, 810}, 8: {-30, -70}}[i]
	in := cast.t - cast.began
	if !ok {
		return
	}
	starts := 0.8 * rainNoise(i, 1490)
	switch {
	case cast.tale.kind == taleSilver:
		starts += 3.5 + countryWays().out.near(countrySpot)/countryWalks
	case cast.tale.end == endChased:
		starts += tradeMeets() - 1.5
	default:
		return
	}
	long := math.Hypot(to[0]-f.x, to[1]-f.y)
	far, runs := min(goes(in, starts, 52), long), in < starts+60
	if !runs {
		far = max(long-goes(in, starts+60, 20), 0)
	}
	if far <= 0 {
		return
	}
	f.row, f.step, f.left = figureFlees, countryStep(far, 24), runs
	f.x, f.y = f.x+(to[0]-f.x)*far/long, f.y+(to[1]-f.y)*far/long
	if far == long {
		f.alpha = 0
	}
}

// duels has those fight who have someone before them to fight with, face to face. The
// others stand: they are early, or theirs has run.
func (cast *countryCast) duels() {
	fighters := make([]int, 0, 16)
	for i, f := range cast.figures {
		if f.row == figureFight || f.row == figureRobs {
			fighters = append(fighters, i)
		}
	}
	idle := make([]bool, len(fighters))
	for n, i := range fighters {
		f, nearest := &cast.figures[i], math.Inf(1)
		for _, j := range fighters {
			foe := cast.figures[j]
			dx, dy := math.Abs(foe.x-f.x), math.Abs(foe.y-f.y)
			if foe.row != f.row && dx <= countryReachX && dy <= countryReachY && dx+dy < nearest {
				nearest, f.left = dx+dy, foe.x < f.x
			}
		}
		idle[n] = math.IsInf(nearest, 1)
	}
	for n, i := range fighters {
		if f := &cast.figures[i]; idle[n] {
			f.step = figureSteps
			if f.row == figureFight {
				f.row = figureSpear
			} else {
				f.row = figureRobber
			}
		}
	}
}

// countryReachX and countryReachY are how far one who fights can reach.
const countryReachX, countryReachY = 26.0, 22.0

// countryFold is where the sheep graze.
var countryFold = mapPoint{1128, 752}

// layOutCountry is who is where at the moment.
func (now sceneMoment) layOutCountry(figures []countryFigure, night bool) []countryFigure {
	t := now.run()
	if now.seconds == 0 {
		t = countryStill
	}
	round := math.Floor(t / countryRound)
	in := t - round*countryRound
	cast := &countryCast{figures: figures, t: t, night: night, began: t - in, seed: now.choice.seed}
	if now.seconds > 0 {
		cast.before, cast.tale = countryTales(now.choice.seed, int(round))
	}
	count := func(n int) int { return max(int(math.Round(float64(n)*now.choice.amount)), 1) }
	cast.dailyLife(count)
	cast.rounds(in)
	switch cast.tale.kind {
	case taleSilver:
		cast.silver(in, count)
		cast.thief(in)
	case taleWar:
		cast.war(in, count)
	case taleHunt:
		cast.hunt(in, count)
	case taleTrade:
		cast.trade(in, count)
	}
	// While the troop is out after the robbers, none is left to ride about, and those
	// who saved the merchants have been.
	if in > countryPatrol && cast.tale.kind != taleHunt && cast.tale.end != endChased {
		cast.patrol(in-countryPatrol, count)
	}
	cast.duels()
	slices.SortStableFunc(cast.figures, func(a, b countryFigure) int {
		// Smoke, birds and light are over all that stand on the ground.
		over := func(f countryFigure) int {
			switch f.row {
			case figureGlow:
				return 2
			case figureSmoke, figureCrow, figureFlag:
				return 1
			}
			return 0
		}
		return cmp.Or(cmp.Compare(over(a), over(b)), cmp.Compare(a.y, b.y))
	})
	return cast.figures
}

// countryMoment is what layOutCountry last laid out, which every panel shows a part of.
var countryMoment struct {
	of      sceneMoment
	night   bool
	figures []countryFigure
}

func paintCountry(p *ui.Painter, r ui.Rect, now sceneMoment, _ [4]s.Color, strength float32) {
	sheet, night := now.sheet, p.Theme().Dark
	if !readyCountry(p, night) {
		return
	}
	night = countryPainted.night
	if countryMoment.figures == nil || countryMoment.of != now || countryMoment.night != night {
		countryMoment.of, countryMoment.night = now, night
		countryMoment.figures = now.layOutCountry(countryMoment.figures[:0], night)
	}
	// It covers the window; what is too much is cut off, more of it on the left.
	k := max(sheet.W/countryW, sheet.H/countryH)
	all := ui.Rect{X: sheet.X + (sheet.W-countryW*k)*0.6, Y: sheet.Y + (sheet.H-countryH*k)*0.45, W: countryW * k, H: countryH * k}
	strength = min(strength, 1)
	fast, faded := shadersRun(p), func(alpha float64) s.Color { return s.RGBA(255, 255, 255, min(float32(alpha)*strength, 1)) }
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	clipPaint(p, r, panelRadius(p, r, sheet), func() {
		if fast {
			inkShow().Draw(p, all, shader.Options{Images: [4]*ui.Bitmap{countryCanvas().Bitmap()}, Uniforms: map[string]any{"Strength": strength}})
		} else {
			p.ImageRegion(countryCanvas().Bitmap(), ui.Rect{W: countryW * countryFine, H: countryH * countryFine}, all, ui.ImageOptions{Tint: faded(1)})
		}
		for _, f := range countryMoment.figures {
			wide := float32(figureWide*f.size) * k
			x, y := all.X+float32(f.x)*k-wide/2, all.Y+float32(f.y)*k-wide*figureFootY/figureCell
			if f.row == figureGlow {
				y = all.Y + float32(f.y)*k - wide/2
			}
			if x+wide < r.X || y+wide < r.Y || x > r.X+r.W || y > r.Y+r.H {
				continue
			}
			if !fast {
				if f.row != figureGlow {
					column, line := f.row.cell(f.step)
					p.ImageRegion(countryPainted.figures, ui.Rect{X: float32(column * figureCell), Y: float32(line * figureCell), W: figureCell, H: figureCell},
						ui.Rect{X: x, Y: y, W: wide, H: wide}, ui.ImageOptions{FlipX: f.left, Tint: faded(f.alpha)})
				}
				continue
			}
			turned, shadow := float32(0), float32(1)
			switch f.row {
			case figureGlow:
				turned = 2
			case figureSmoke, figureCrow, figureFlag, figureFire:
				shadow = 0
			}
			if f.left && f.row != figureGlow {
				turned = 1
			}
			markBatch.rects = append(markBatch.rects, ui.Rect{X: x, Y: y, W: wide, H: wide})
			column, line := f.row.cell(f.step)
			markBatch.data = append(markBatch.data, float32(column), float32(line), turned, float32(f.alpha), shadow)
		}
		if len(markBatch.rects) > 0 {
			countryShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 5},
				shader.Options{Images: [4]*ui.Bitmap{countryPainted.figures}, Uniforms: map[string]any{"Strength": strength, "Cells": [2]float32{float32(figuresAcross), float32(figuresDown)}}})
		}
	})
}

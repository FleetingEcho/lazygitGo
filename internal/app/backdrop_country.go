package app

import (
	"cmp"
	"math"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The medieval country is seen aslant from above: a village along its road, fields,
// woods, a stream and a castle. It never changes, so it is painted once, away from
// the window as it is many shapes (drawApart), and gets its grain on a canvas. Who moves about in it is in backdrop_country_story.go.

// countryW and countryH are the size of the country, in its own units. It covers
// the window, which cuts off what is too much of it.
const countryW, countryH, countryFine = 1600.0, 1000.0, 1.5

var countryCanvas = sync.OnceValue(func() *ui.Canvas {
	return ui.NewCanvas(int(countryW*countryFine), int(countryH*countryFine))
})

// countrySheets are the shapes of the country, and the figures.
type countrySheets struct {
	land, figures *ui.Bitmap
	err           error
}

// countryPainted is what the canvas and figures hold. job is what is being painted, for
// a night if jobNight is set.
var countryPainted struct {
	done, night bool
	figures     *ui.Bitmap
	job         chan countrySheets
	jobNight    bool
}

// countryPatience is how long the window waits for them. Tests wait for all.
var countryPatience = scriptWait

// paintSheets paints what paintCountry shows, on any goroutine.
func paintSheets(night bool) (sheets countrySheets) {
	inks := mapDay
	if night {
		inks = mapNight
	}
	land, err := drawApart(int(countryW*countryFine), int(countryH*countryFine), func(p *ui.Painter, left, top float32, _ ui.Rect) {
		(&mapPen{p: p, scale: countryFine, mapInks: inks, left: -left, top: -top}).paintLand()
	})
	if err != nil {
		return countrySheets{err: err}
	}
	if night {
		// They are easier to tell from the dark ground with a pale outline.
		inks.line = s.Hex("#07090d")
	}
	figures, err := drawApart(figuresAcross*figureCell, figuresDown*figureCell, func(p *ui.Painter, left, top float32, _ ui.Rect) {
		pen := &mapPen{p: p, scale: 1, mapInks: inks, left: -left, top: -top}
		for row := range figureRows {
			for step := range figureSteps + 1 {
				pen.figure(row, step)
			}
		}
	})
	if err != nil {
		return countrySheets{err: err}
	}
	return countrySheets{land: ui.NewBitmap(land), figures: ui.NewBitmap(figures)}
}

// readyCountry has the country painted for the theme, away from the window, and reports
// whether there is one to show. Until it is there, the one before stays.
func readyCountry(p *ui.Painter, night bool) bool {
	c := &countryPainted
	late := time.After(countryPatience)
	for !c.done || c.night != night {
		if c.job == nil {
			job := make(chan countrySheets, 1)
			c.job, c.jobNight = job, night
			go func() {
				var sheets countrySheets
				defer func() {
					if fault := recover(); fault != nil {
						sheets.err = safego.Fault(fault)
					}
					job <- sheets
				}()
				sheets = paintSheets(night)
			}()
		}
		select {
		case sheets := <-c.job:
			c.job = nil
			if sheets.err != nil {
				panic(sheets.err)
			}
			c.done, c.night, c.figures = true, c.jobNight, sheets.figures
			inks := mapDay
			if c.night {
				inks = mapNight
			}
			countryCanvas().Draw(p, safeCanvas(func(cp *ui.Painter) { (&mapPen{p: cp, scale: countryFine, mapInks: inks}).paintCountry(sheets.land) }))
			safeAfterFunc(time.Second, debug.FreeOSMemory) // it took far more than it keeps
		case <-late:
			p.AnimationFrameRate(backdropRate)
			return c.done
		}
	}
	return true
}

// The ways of the country. Whoever travels keeps to them.
var (
	countryRoad = []mapPoint{{-60, 668}, {90, 628}, {230, 566}, {372, 528}, {520, 512}, {700, 486}, {880, 492}, {1040, 512}, {1160, 484}}
	// countryClimb goes on from it, up the mountain to the gate of the castle.
	countryClimb = []mapPoint{{1160, 484}, {1270, 466}, {1390, 442}, {1456, 412}, {1410, 380}, {1300, 366}, {1194, 344}, {1158, 318}, {1204, 298}, {1268, 288}, {1300, 270}, {1300, 246}}
	countryEast  = []mapPoint{{1100, 502}, {1230, 540}, {1380, 560}, {1500, 530}, {1660, 505}}
	countryUp    = []mapPoint{{716, 486}, {742, 390}, {724, 280}, {770, 160}, {760, 60}, {790, -50}}
	countryDown  = []mapPoint{{800, 488}, {830, 590}, {800, 700}, {850, 810}, {960, 900}, {1010, 1050}}
	countryLane  = []mapPoint{{820, 640}, {940, 668}, {1070, 650}, {1140, 580}, {1160, 520}}
	countryBeck  = []mapPoint{{470, -40}, {452, 70}, {390, 170}, {404, 290}, {356, 400}, {372, 530}, {330, 650}, {362, 780}, {310, 900}, {330, 1050}}
)

type countryField struct {
	at     [4]mapPoint
	strips int
}

var countryFields = []countryField{
	{[4]mapPoint{{-20, 40}, {196, -20}, {330, 330}, {150, 440}}, 6},
	{[4]mapPoint{{-20, 470}, {60, 440}, {150, 560}, {-20, 610}}, 3},
	{[4]mapPoint{{500, 40}, {690, 30}, {672, 230}, {500, 260}}, 5},
	{[4]mapPoint{{840, 20}, {1010, 60}, {960, 260}, {812, 230}}, 5},
	{[4]mapPoint{{430, 800}, {640, 740}, {740, 930}, {500, 1010}}, 6},
	{[4]mapPoint{{1180, 660}, {1420, 640}, {1480, 800}, {1210, 840}}, 7},
	{[4]mapPoint{{1450, 610}, {1620, 590}, {1620, 780}, {1520, 790}}, 4},
	{[4]mapPoint{{30, 760}, {210, 720}, {250, 860}, {50, 930}}, 5},
}

// countryHouse is a house about x and y, long along turn.
type countryHouse struct {
	x, y, long, wide, turn float64
	straw                  bool
}

var countryHouses = []countryHouse{
	{470, 452, 74, 40, -0.1, false}, {566, 440, 60, 38, 1.35, true}, {640, 428, 70, 40, -0.15, false}, {800, 424, 84, 44, 0.05, false}, {905, 432, 64, 40, 1.5, true},
	{992, 446, 74, 40, 0.12, false}, {520, 580, 70, 40, -0.12, true}, {606, 572, 62, 40, 1.45, false}, {700, 562, 84, 44, -0.05, false}, {906, 572, 80, 42, 0.05, false},
	{1012, 588, 62, 38, 1.4, true}, {806, 330, 70, 38, 0.1, false}, {742, 660, 60, 36, 1.5, false}, {900, 740, 72, 40, 0.3, true},
	{1010, 726, 64, 38, -0.2, false}, {566, 660, 66, 38, 0.1, true}, {470, 660, 54, 34, 1.4, false},
}

// countryYards are the fences.
var countryYards = [][]mapPoint{
	{{430, 480}, {424, 390}, {520, 376}, {530, 474}}, {{530, 474}, {520, 376}, {610, 362}, {690, 372}, {694, 456}},
	{{766, 460}, {760, 372}, {870, 366}, {872, 462}}, {{872, 462}, {870, 366}, {960, 380}, {1050, 392}, {1060, 480}},
	{{480, 548}, {476, 620}, {560, 616}, {652, 612}, {646, 530}}, {{652, 612}, {770, 604}, {772, 520}},
	{{860, 530}, {866, 622}, {960, 630}, {1070, 616}, {1078, 548}}, {{430, 620}, {424, 710}, {530, 706}, {640, 696}},
	{{862, 690}, {850, 776}, {960, 790}, {1070, 770}, {1080, 690}},
	{{520, 376}, {490, 350}, {488, 290}, {506, 284}}, {{640, 284}, {668, 290}, {672, 340}, {610, 362}}, {{766, 290}, {860, 286}, {868, 366}},
}

// countryWoods are the middle of each wood, how far it spreads and how many
// trees stand there.
var countryWoods = [][5]float64{
	{300, 90, 90, 90, 26}, {250, 690, 76, 46, 16}, {150, 960, 170, 46, 32}, {1480, 250, 130, 120, 60}, {1540, 60, 110, 80, 34}, {1060, 160, 60, 120, 28}, {1400, 920, 200, 70, 54},
	{1090, 880, 70, 70, 20}, {620, 130, 220, 160, 14}, {560, 540, 330, 220, 46}, {950, 540, 300, 260, 50}, {430, 330, 40, 90, 14}, {1330, 600, 220, 50, 22}, {60, 400, 90, 260, 18},
	{420, 760, 70, 60, 14}, {740, 860, 90, 90, 18}, {1100, 420, 60, 40, 10}, {1420, 420, 120, 30, 14}, {250, 480, 60, 40, 10},
}

// flat puts a point of the country, high over the ground, where it is seen.
func flat(x, y, high float64) mapPoint { return mapPoint{x, y - 0.8*high} }

// ribbon is a way through points, wide on the whole.
func (m *mapPen) ribbon(points []mapPoint, wide, rough float64, ink s.Color) (left, right []mapPoint) {
	m.strokes++
	way := m.curve(points, false)
	left, right = make([]mapPoint, len(way)), make([]mapPoint, len(way))
	for i, at := range way {
		a, b := way[max(i-1, 0)], way[min(i+1, len(way)-1)]
		dx, dy := b[0]-a[0], b[1]-a[1]
		long := max(math.Hypot(dx, dy), 0.001)
		one, other := wide/2+rough*m.wave(float64(i)/3, 1), wide/2+rough*m.wave(float64(i)/3, 2)
		left[i] = mapPoint{at[0] - dy/long*one, at[1] + dx/long*one}
		right[i] = mapPoint{at[0] + dy/long*other, at[1] - dx/long*other}
	}
	back := slices.Clone(right)
	slices.Reverse(back)
	m.fill(append(slices.Clone(left), back...), ink)
	return left, right
}

func (m *mapPen) farmland(field countryField, seed int) {
	at := func(u, v float64) mapPoint {
		a, b, c, d := field.at[0], field.at[1], field.at[2], field.at[3]
		var q mapPoint
		for k := range 2 {
			q[k] = (a[k]*(1-u)+b[k]*u)*(1-v) + (d[k]*(1-u)+c[k]*u)*v
		}
		return q
	}
	for i := range field.strips {
		u0, u1 := (float64(i)+0.04)/float64(field.strips), (float64(i)+0.94)/float64(field.strips)
		ink := m.field
		if (i+seed)%3 == 1 {
			ink = m.straw
		}
		ink = shade(ink, 0.94+0.12*rainNoise(i+seed*20, 1310))
		m.fill([]mapPoint{at(u0, 0), at(u1, 0), at(u1, 1), at(u0, 1)}, ink)
		m.quill([]mapPoint{at(u1, 0), at(u1, 0.5), at(u1, 1)}, 1.1, m.mapInks.line.Alpha(0.5))
		for k := 1; k < 4; k++ {
			u := u0 + (u1-u0)*float64(k)/4
			from, to := 0.02+0.1*rainNoise(i*4+k, 1311+seed), 0.98-0.1*rainNoise(i*4+k, 1312+seed)
			m.quill([]mapPoint{at(u, from), at(u, (from+to)/2), at(u, to)}, 0.8, m.mapInks.line.Alpha(0.24))
		}
	}
}

// house is one with a ridge along its length.
func (m *mapPen) house(h countryHouse, seed int) {
	sin, cos := math.Sincos(h.turn)
	at := func(a, b, high float64) mapPoint { return flat(h.x+a*cos-b*sin, h.y+(a*sin+b*cos)*0.85, high) }
	l, w, wall, top := h.long/2, h.wide/2, 17.0, 17+h.wide*0.52
	m.fill([]mapPoint{at(-l, -w, 0), {at(l, -w, 0)[0] + 15, at(l, -w, 0)[1] + 7}, {at(l, w, 0)[0] + 15, at(l, w, 0)[1] + 9}, {at(-l, w, 0)[0] + 12, at(-l, w, 0)[1] + 9}}, m.mapInks.line.Alpha(0.24))
	roof := m.roof
	if h.straw {
		roof = m.thatch
	}
	roof = shade(roof, 0.9+0.2*rainNoise(seed, 1320))
	// Only the sides that face the viewer show.
	for _, end := range [2]float64{-1, 1} {
		if end*sin > 0.02 {
			m.plate(shade(m.wall, 1-0.12*end*cos), 1.3, at(end*l, -w, 0), at(end*l, w, 0), at(end*l, w, wall), at(end*l, 0, top), at(end*l, -w, wall))
			m.lamp(at(end*l, 0, wall*0.8), 4, 6)
		}
	}
	side := 1.0
	if cos < 0 {
		side = -1
	}
	if math.Abs(cos) > 0.1 {
		m.plate(m.wall, 1.3, at(-l, side*w, 0), at(l, side*w, 0), at(l, side*w, wall), at(-l, side*w, wall))
		for _, a := range []float64{-0.62, 0.55} {
			m.lamp(at(a*l, side*w, wall*0.42), 4, 6)
		}
		m.fill([]mapPoint{at(-0.12*l, side*w, 0), at(0.12*l, side*w, 0), at(0.12*l, side*w, wall*0.72), at(-0.12*l, side*w, wall*0.72)}, m.mapInks.line)
	}
	const over = 4
	for _, b := range [2]float64{-side, side} {
		light := 1.12
		if (b*-sin) > 0.3 || b == side && math.Abs(sin) < 0.5 {
			light = 0.92
		}
		eave := wall - 3
		m.plate(shade(roof, light), 1.6, at(-l-over, b*(w+over), eave), at(l+over, b*(w+over), eave), at(l+over, 0, top), at(-l-over, 0, top))
		rows := int(h.long / 7)
		for i := 1; i < rows; i++ {
			a := (2*float64(i)/float64(rows) - 1) * (l + over)
			from, to := 0.1+0.3*rainNoise(seed*40+i, 1321), 0.7+0.3*rainNoise(seed*40+i, 1322)
			down := func(t float64) mapPoint { return at(a, b*(w+over)*t, top+(eave-top)*t) }
			m.quill([]mapPoint{down(from), down(to)}, 0.8, m.mapInks.line.Alpha(0.5))
		}
	}
	m.quill([]mapPoint{at(-l-over, 0, top+0.5), at(l+over, 0, top+0.5)}, 2, m.mapInks.line)
	if seed%2 == 0 {
		q := at(l*0.45, 0, top)
		m.plate(m.rock, 1.1, mapPoint{q[0] - 4, q[1] + 3}, mapPoint{q[0] + 4, q[1] + 3}, mapPoint{q[0] + 4, q[1] - 9}, mapPoint{q[0] - 4, q[1] - 9})
	}
}

// lamp is a window, which is lit at night.
func (m *mapPen) lamp(at mapPoint, w, h float64) {
	ink := m.mapInks.line
	if m.night {
		ink = s.Hex("#ffc35a")
		r := 4 * h
		x0, y0 := m.place(mapPoint{at[0] - r, at[1] - r})
		x1, y1 := m.place(mapPoint{at[0] + r, at[1] + r})
		m.p.FillRadialGradient(ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0},
			ui.RadialGradient{Stops: []ui.GradientStop{{Color: ink.Alpha(0.4), At: 0}, {Color: ink.Alpha(0), At: 0.68}}}, (x1-x0)/2)
	}
	m.fill([]mapPoint{{at[0] - w/2, at[1] + h/2}, {at[0] - w/2, at[1] - h/2}, {at[0] + w/2, at[1] - h/2}, {at[0] + w/2, at[1] + h/2}}, ink)
}

// tree is a crown seen from above, darker away from the light.
func (m *mapPen) tree(x, y, r float64, seed int) {
	ring := func(dx, dy, by float64) []mapPoint {
		var points []mapPoint
		for i := range 11 {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / 11)
			long := r * by * (0.88 + 0.24*rainNoise(seed*11+i, 1330))
			points = append(points, mapPoint{x + dx + cos*long, y - r*0.7 + dy + sin*long*0.92})
		}
		return m.curve(points, true)
	}
	tint := shade(m.mapInks.tree, 0.88+0.26*rainNoise(seed, 1331))
	m.fill(ring(r*0.45, r*0.55, 0.95), m.mapInks.line.Alpha(0.22))
	m.paint(shade(tint, 0.82), 1.5, ring(0, 0, 1)...)
	m.fill(ring(-r*0.14, -r*0.15, 0.76), tint)
	m.fill(ring(-r*0.28, -r*0.3, 0.42), shade(tint, 1.14))
	for i := range 3 {
		a := 2.1*float64(i) + 5*rainNoise(seed, 1332)
		cx, cy := x+math.Cos(a)*r*0.42, y-r*0.7+math.Sin(a)*r*0.4
		m.quill(m.curve([]mapPoint{{cx - r*0.2, cy + r*0.06}, {cx - r*0.05, cy + r*0.17}, {cx + r*0.18, cy + r*0.02}}, false), 1, m.mapInks.line.Alpha(0.65))
	}
}

func (m *mapPen) fenceLine(a, b mapPoint) {
	m.quill([]mapPoint{{a[0] + 2, a[1] + 3}, {b[0] + 2, b[1] + 3}}, 5, m.mapInks.line.Alpha(0.2))
	m.quill([]mapPoint{a, b}, 6, m.mapInks.line)
	m.quill([]mapPoint{{a[0], a[1] - 0.8}, {b[0], b[1] - 0.8}}, 3.6, m.fence)
	parts := int(math.Hypot(b[0]-a[0], b[1]-a[1]) / 7)
	for i := 1; i < parts; i++ {
		t := float64(i) / float64(parts)
		x, y := a[0]+(b[0]-a[0])*t, a[1]+(b[1]-a[1])*t
		m.quill([]mapPoint{{x - 0.6, y - 3}, {x + 0.6, y + 2}}, 0.9, m.mapInks.line.Alpha(0.7))
	}
}

// rampart is a piece of wall from a to b.
func (m *mapPen) rampart(a, b mapPoint, high float64, light float64) {
	up := func(p mapPoint, h float64) mapPoint { return mapPoint{p[0], p[1] - 0.8*h} }
	m.plate(shade(m.wall, light), 1.6, a, b, up(b, high), up(a, high))
	long := math.Hypot(b[0]-a[0], b[1]-a[1])
	on := func(t float64) mapPoint { return mapPoint{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t} }
	for i := range int(long / 9) {
		t, h := 0.04+0.86*rainNoise(i, 1340), high*(0.15+0.7*rainNoise(i, 1341))
		m.quill([]mapPoint{up(on(t), h), up(on(t+7/long), h)}, 0.8, m.mapInks.line.Alpha(0.6))
	}
	teeth := max(int(long/11), 2)
	for i := range teeth {
		p, q := on((float64(i)+0.2)/float64(teeth)), on((float64(i)+0.75)/float64(teeth))
		m.plate(shade(m.wall, light*1.06), 1.1, up(p, high-1), up(q, high-1), up(q, high+8), up(p, high+8))
	}
}

// keep is a round tower at x and y.
func (m *mapPen) keep(x, y, r, high float64, roofed bool) {
	arc := func(cy, r float64, from, to float64) []mapPoint {
		var points []mapPoint
		for i := range 13 {
			sin, cos := math.Sincos(from + (to-from)*float64(i)/12)
			points = append(points, mapPoint{x + cos*r, cy + sin*r*0.42})
		}
		return points
	}
	top := y - high
	m.fill(append(arc(y, r, 0, math.Pi), mapPoint{x + r*2.2, y + r*0.9}), m.mapInks.line.Alpha(0.2))
	m.paint(m.wall, 1.7, append(arc(y, r, 0, math.Pi), arc(top, r, math.Pi, 0)...)...)
	m.fill(append(append([]mapPoint{{x + r*0.35, top + r*0.4}}, mapPoint{x + r, top}), mapPoint{x + r, y}, mapPoint{x + r*0.35, y + r*0.38}), m.mapInks.line.Alpha(0.2))
	for i := range int(high / 7) {
		h, a := top+6+(high-8)*rainNoise(i+int(x), 1342), -r*0.8+r*1.3*rainNoise(i+int(x), 1343)
		m.quill([]mapPoint{{x + a, h + 3}, {x + a + r*0.3, h + 3}}, 0.8, m.mapInks.line.Alpha(0.6))
	}
	m.lamp(mapPoint{x - r*0.15, top + high*0.32}, r*0.24, r*0.5)
	wide := r * 1.18
	m.paint(shade(m.wall, 1.05), 1.4, append(arc(top, wide, 0, math.Pi), arc(top-r*0.4, wide, math.Pi, 0)...)...)
	if roofed {
		m.paint(m.roof, 1.7, append(arc(top-r*0.4, wide*1.08, 0, math.Pi), mapPoint{x, top - r*2.7})...)
		m.fill([]mapPoint{{x, top - r*2.6}, {x + wide, top - r*0.38}, {x + wide*0.45, top}}, m.mapInks.line.Alpha(0.22))
		return
	}
	m.paint(shade(m.wall, 0.62), 1.3, arc(top-r*0.4, wide*0.98, 0, 2*math.Pi)...)
	for i := range 6 {
		a := math.Pi * (0.06 + 0.176*float64(i))
		cx, cy := x+math.Cos(a)*wide*0.94, top-r*0.4+math.Sin(a)*wide*0.4
		w := r * 0.17
		m.plate(shade(m.wall, 1.05), 1, mapPoint{cx - w, cy}, mapPoint{cx + w, cy}, mapPoint{cx + w, cy - r*0.36}, mapPoint{cx - w, cy - r*0.36})
	}
}

func (m *mapPen) crag(x, y, w, h float64) {
	points := []mapPoint{{x - w*0.62, y}, {x - w*0.5, y - h*0.3}, {x - w*0.42, y - h*0.42}, {x - w*0.38, y - h*0.72}, {x - w*0.27, y - h*0.8}, {x - w*0.24, y - h},
		{x + w*0.24, y - h}, {x + w*0.28, y - h*0.82}, {x + w*0.4, y - h*0.66}, {x + w*0.42, y - h*0.4}, {x + w*0.56, y - h*0.26}, {x + w*0.66, y}}
	m.plate(m.rock, 2, points...)
	m.fill([]mapPoint{{x + w*0.08, y - h}, {x + w*0.24, y - h}, points[7], points[8], points[9], points[10], points[11], {x + w*0.1, y}, {x + w*0.18, y - h*0.4}}, m.mapInks.line.Alpha(0.2))
	for i := range 9 {
		n := func(k int) float64 { return rainNoise(i+int(x), 1250+k) }
		t := 0.08 + 0.8*n(1)
		at := x + w*(-0.32+0.62*n(2))
		m.line(1.1, mapPoint{at, y - h*t}, mapPoint{at + w*0.05, y - h*(t-0.09)}, mapPoint{at - w*0.01, y - h*(t-0.17)})
	}
}

// castle stands on the mountain, with a tower on each of two crags.
func (m *mapPen) castle(x, y float64) {
	corners := []mapPoint{{x - 150, y + 14}, {x - 168, y - 50}, {x - 60, y - 96}, {x + 76, y - 96}, {x + 172, y - 48}, {x + 150, y + 14}, {x + 30, y + 46}, {x - 30, y + 46}}
	yard := slices.Clone(corners)
	m.fill(yard, m.road)
	for i := 1; i < 4; i++ {
		m.rampart(corners[i], corners[i+1], 26, 0.86)
	}
	m.keep(corners[2][0], corners[2][1]+2, 13, 40, true)
	m.keep(corners[3][0], corners[3][1]+2, 13, 40, true)
	m.crag(x-84, y-22, 76, 92)
	m.keep(x-84, y-110, 18, 62, false)
	m.crag(x+88, y-26, 68, 116)
	m.keep(x+88, y-138, 14, 72, true)
	m.house(countryHouse{x + 4, y - 40, 86, 42, 0.02, false}, 91)
	m.house(countryHouse{x - 92, y - 2, 52, 28, 0.1, true}, 93)
	m.house(countryHouse{x + 98, y - 2, 52, 28, -0.1, true}, 95)
	m.rampart(corners[1], corners[0], 26, 0.8)
	m.rampart(corners[4], corners[5], 26, 0.8)
	m.keep(corners[1][0], corners[1][1]+2, 15, 42, true)
	m.keep(corners[4][0], corners[4][1]+2, 15, 42, true)
	m.rampart(corners[0], corners[7], 28, 1)
	m.rampart(corners[6], corners[5], 28, 0.94)
	m.keep(corners[0][0], corners[0][1]+4, 16, 44, false)
	m.keep(corners[5][0], corners[5][1]+4, 16, 44, false)
	// The gatehouse, and its dark arch.
	m.plate(m.wall, 1.7, mapPoint{x - 32, y + 52}, mapPoint{x + 32, y + 52}, mapPoint{x + 32, y + 4}, mapPoint{x - 32, y + 4})
	m.fill([]mapPoint{{x - 13, y + 52}, {x - 13, y + 30}, {x - 8, y + 21}, {x, y + 17}, {x + 8, y + 21}, {x + 13, y + 30}, {x + 13, y + 52}}, shade(m.mapInks.line, 0.8))
	m.lamp(mapPoint{x - 21, y + 22}, 4, 7)
	m.lamp(mapPoint{x + 21, y + 22}, 4, 7)
	for i := range 5 {
		left := x - 34 + 14.5*float64(i)
		m.plate(shade(m.wall, 1.05), 1.1, mapPoint{left, y + 5}, mapPoint{left + 9, y + 5}, mapPoint{left + 9, y - 4}, mapPoint{left, y - 4})
	}
}

// countryPeak is where the castle stands.
var countryPeak = mapPoint{1300, 205}

// cliff is a face of rock under an edge, some deep high.
func (m *mapPen) cliff(edge []mapPoint, deep float64, seed int) {
	edge = m.curve(edge, false)
	low := make([]mapPoint, len(edge))
	for i, at := range edge {
		t := float64(i) / float64(len(edge)-1)
		// It runs out at both ends.
		low[i] = mapPoint{at[0] + 3*(rainNoise(i, 1370+seed)-0.5), at[1] + deep*(0.5+0.75*rainNoise(i/2, 1371+seed))*math.Sqrt(math.Sin(math.Pi*min(max(t, 0.02), 0.98)))}
	}
	back := slices.Clone(low)
	slices.Reverse(back)
	m.fill(append(slices.Clone(edge), back...), m.rock)
	for i := 0; i+3 < len(edge); i += 3 {
		// Every other face of it is turned from the light.
		if rainNoise(i, 1372+seed) < 0.55 {
			m.fill([]mapPoint{edge[i], edge[i+2], low[i+3], low[i+1]}, m.mapInks.line.Alpha(0.26))
		}
		m.quill([]mapPoint{edge[i], {(edge[i][0]+low[i][0])/2 + 3, (edge[i][1] + low[i][1]) / 2}, low[i+1]}, 1.4, m.mapInks.line.Alpha(0.85))
	}
	m.quill(edge, 1.5, m.mapInks.line)
	m.quill(low, 1.7, m.mapInks.line)
}

// fades fills a shape whose foot is lost in the plain.
func (m *mapPen) fades(points []mapPoint, ink s.Color, strength float32) {
	var path ui.Path
	for i, q := range points {
		if x, y := m.place(q); i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	m.p.FillPathGradient(path.Close(), ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: ink.Alpha(strength), At: 0}, {Color: ink.Alpha(strength), At: 0.7}, {Color: ink.Alpha(0), At: 0.98}}})
}

// mountain rises over the country, with the way up to the castle on its near side.
func (m *mapPen) mountain() {
	body := m.curve([]mapPoint{{1000, 462}, {1046, 400}, {1084, 330}, {1118, 250}, {1160, 190}, {1230, 150}, {1370, 150}, {1440, 190}, {1484, 250}, {1524, 330}, {1572, 402}, {1630, 462}, {1520, 484}, {1380, 494}, {1240, 482}, {1110, 474}}, true)
	m.fades(body, shade(m.grass, 0.84), 1)
	m.fades(m.curve([]mapPoint{{1440, 190}, {1484, 250}, {1524, 330}, {1572, 402}, {1630, 462}, {1520, 484}, {1500, 400}, {1466, 300}}, true), m.mapInks.line, 0.2)
	// Strokes run down its slopes.
	for i := range 190 {
		n := func(k int) float64 { return rainNoise(i, 1380+k) }
		a := math.Pi * (0.02 + 0.96*n(1))
		far := 0.5 + 0.5*n(2)
		sin, cos := math.Sincos(a)
		x, y := 1300+cos*300*far, 215+sin*262*far
		long := 12 + 16*n(3)
		m.quill([]mapPoint{{x, y}, {x + cos*long, y + long*0.75}}, 1.3, m.mapInks.line.Alpha(0.34))
	}
	m.quill(body[:len(body)*11/16], 2, m.mapInks.line.Alpha(0.8))
	m.cliff([]mapPoint{{1108, 278}, {1128, 232}, {1158, 210}, {1190, 214}}, 74, 1)
	m.cliff([]mapPoint{{1410, 214}, {1446, 210}, {1474, 236}, {1494, 286}}, 78, 2)
	m.cliff([]mapPoint{{1160, 212}, {1210, 226}, {1272, 246}, {1330, 246}, {1390, 226}, {1440, 212}}, 62, 3)
	m.cliff([]mapPoint{{1150, 330}, {1196, 356}, {1300, 378}, {1420, 392}, {1462, 414}}, 44, 4)
	m.cliff([]mapPoint{{1340, 300}, {1390, 296}, {1440, 310}, {1480, 336}}, 50, 5)
	m.cliff([]mapPoint{{1040, 430}, {1070, 396}, {1104, 392}, {1140, 410}}, 36, 6)
	m.cliff([]mapPoint{{1500, 420}, {1540, 408}, {1586, 440}}, 34, 7)
	way := append([]mapPoint{{1070, 508}, {1116, 496}}, countryClimb...)
	m.ribbon(way, 27, 1.6, shade(m.road, 0.7))
	m.ribbon(way, 22, 1.6, m.road)
}

func (m *mapPen) church(x, y float64) {
	m.house(countryHouse{x + 34, y, 84, 42, 0, false}, 97)
	w, h := 15.0, 62.0
	m.plate(m.wall, 1.6, mapPoint{x - 24 - w, y + 16}, mapPoint{x - 24 + w, y + 16}, mapPoint{x - 24 + w, y + 16 - h}, mapPoint{x - 24 - w, y + 16 - h})
	m.fill([]mapPoint{{x - 24 + w*0.3, y + 16}, {x - 24 + w, y + 16}, {x - 24 + w, y + 16 - h}, {x - 24 + w*0.3, y + 16 - h}}, m.mapInks.line.Alpha(0.18))
	m.lamp(mapPoint{x - 25, y - 28}, 5, 9)
	m.plate(m.roof, 1.7, mapPoint{x - 24 - w - 4, y + 17 - h}, mapPoint{x - 24 + w + 4, y + 17 - h}, mapPoint{x - 24, y - 30 - h})
	m.fill([]mapPoint{{x - 24, y - 28 - h}, {x - 24 + w + 3, y + 16 - h}, {x - 20, y + 16 - h}}, m.mapInks.line.Alpha(0.2))
	m.line(1.6, mapPoint{x - 24, y - 30 - h}, mapPoint{x - 24, y - 44 - h})
	m.line(1.6, mapPoint{x - 28, y - 39 - h}, mapPoint{x - 20, y - 39 - h})
}

// paintCountry paints the whole country, whose shapes are on land, with the grain of
// the ground and of the old paper.
func (m *mapPen) paintCountry(land *ui.Bitmap) {
	sheet := ui.Rect{W: float32(countryW * m.scale), H: float32(countryH * m.scale)}
	m.p.Fill(sheet, m.grass, 0)
	countryGround().Draw(m.p, sheet, shader.Options{Uniforms: map[string]any{"Dark": shade(m.grass, 0.78), "Light": shade(m.grass, 1.16)}})
	m.p.ImageRegion(land, sheet, sheet, ui.ImageOptions{})
	dark := float32(0)
	if m.night {
		dark = 1
	}
	countryAge().Draw(m.p, sheet, shader.Options{Uniforms: map[string]any{"Night": dark}})
}

// paintLand paints its shapes.
func (m *mapPen) paintLand() {
	for i, field := range countryFields {
		m.farmland(field, i)
	}
	left, right := m.ribbon(countryBeck, 20, 3, m.water)
	m.quill(left, 1.8, m.mapInks.line)
	m.quill(right, 1.8, m.mapInks.line)
	for _, way := range [][]mapPoint{countryEast, countryUp, countryDown, countryLane} {
		m.ribbon(way, 23, 2.4, shade(m.road, 0.84))
	}
	m.ribbon(countryRoad, 37, 3, shade(m.road, 0.84))
	for _, way := range [][]mapPoint{countryEast, countryUp, countryDown, countryLane} {
		m.ribbon(way, 19, 2.4, m.road)
	}
	m.ribbon(countryRoad, 32, 3, m.road)
	for _, off := range []float64{-5, 5} {
		rut := make([]mapPoint, len(countryRoad))
		for i, at := range countryRoad {
			rut[i] = mapPoint{at[0], at[1] + off}
		}
		m.quill(m.curve(rut, false), 1.2, m.mapInks.line.Alpha(0.16))
	}
	m.mountain()
	// The way up runs into the road without a seam.
	m.ribbon([]mapPoint{{960, 501}, {1040, 512}, {1100, 503}, {1158, 486}}, 23, 1, m.road)
	m.ribbon([]mapPoint{{1070, 508}, {1130, 506}, {1200, 527}}, 15, 1, m.road)
	// The bridge.
	m.fill([]mapPoint{{342, 520}, {404, 508}, {406, 542}, {344, 556}}, m.wall)
	for _, off := range []float64{0, 34} {
		m.quill([]mapPoint{{338, 521 + off}, {372, 511 + off}, {408, 507 + off}}, 6, m.mapInks.line)
		m.quill([]mapPoint{{339, 520 + off}, {372, 510 + off}, {407, 506 + off}}, 3.4, m.rock)
	}
	// Where they sit in the evening there are ashes in a ring of stones, and barrels.
	x, y := countryGreen[0], countryGreen[1]
	m.fill(m.curve([]mapPoint{{x - 17, y + 1}, {x, y - 7}, {x + 17, y + 1}, {x, y + 9}}, true), shade(m.rock, 0.55))
	for i := range 9 {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / 9)
		m.paint(m.rock, 1.1, m.curve([]mapPoint{{x + 17*cos - 3.4, y + 1 + 8*sin}, {x + 17*cos, y - 2 + 8*sin}, {x + 17*cos + 3.4, y + 1 + 8*sin}, {x + 17*cos, y + 3 + 8*sin}}, true)...)
	}
	for _, at := range []mapPoint{{768, 706}, {781, 711}} {
		x, y := at[0], at[1]
		m.paint(m.horse, 1.4, m.curve([]mapPoint{{x - 5, y - 15}, {x + 5, y - 15}, {x + 7, y - 7}, {x + 5, y}, {x - 5, y}, {x - 7, y - 7}}, true)...)
		for _, off := range []float64{-11, -4} {
			m.quill([]mapPoint{{x - 6, y + off}, {x + 6, y + off}}, 1.6, m.steel)
		}
	}
	type thing struct {
		y    float64
		draw func()
	}
	var things []thing
	put := func(y float64, draw func()) { things = append(things, thing{y, draw}) }
	for _, yard := range countryYards {
		for i := 1; i < len(yard); i++ {
			put((yard[i-1][1]+yard[i][1])/2-6, func() { m.fenceLine(yard[i-1], yard[i]) })
		}
	}
	for i, house := range countryHouses {
		put(house.y+10, func() { m.house(house, i) })
	}
	put(290, func() { m.church(560, 300) })
	put(250, func() {
		m.x, m.y, m.zoom = countryPeak[0], countryPeak[1], 0.74
		m.castle(0, 0)
		m.x, m.y, m.zoom = 0, 0, 0
	})
	for i, at := range []mapPoint{{1086, 392}, {1108, 420}, {1072, 432}, {1130, 380}, {1136, 262}, {1118, 300}, {1484, 300}, {1510, 340}, {1494, 372}, {1536, 396}, {1552, 436}, {1512, 440}, {1300, 420}, {1262, 432}, {1330, 330}, {1226, 412}} {
		put(at[1], func() { m.tree(at[0], at[1], 11+4*rainNoise(i, 1361), 5000+i) })
	}
	// Trees stand where nothing else is.
	var taken [][3]float64
	for i, way := range [][]mapPoint{countryRoad, countryBeck, countryEast, countryUp, countryDown, countryLane} {
		for _, at := range m.curve(way, false) {
			taken = append(taken, [3]float64{at[0], at[1], []float64{36, 22, 26, 26, 26, 26}[i]})
		}
	}
	for _, house := range countryHouses {
		taken = append(taken, [3]float64{house.x, house.y - 8, 52})
	}
	for _, chat := range countryChats() {
		for _, way := range chat {
			x, y, _ := way.at(way.long())
			taken = append(taken, [3]float64{x, y, 24})
		}
	}
	taken = append(taken, [3]float64{countryGreen[0], countryGreen[1], 66}, [3]float64{countryFold[0], countryFold[1], 62}, [3]float64{590, 280, 82}, [3]float64{1300, 250, 215}, [3]float64{1150, 400, 125}, [3]float64{1300, 420, 95}, [3]float64{1470, 390, 125}, [3]float64{countryCamp[0], countryCamp[1], 90})
	for wood, at := range countryWoods {
		for i := range int(at[4]) {
			n := func(k int) float64 { return rainNoise(wood*100+i, 1360+k) }
			sin, cos := math.Sincos(2 * math.Pi * n(1))
			far := math.Sqrt(n(2))
			x, y, r := at[0]+cos*far*at[2], at[1]+sin*far*at[3], 13+9*n(3)
			if slices.ContainsFunc(taken, func(t [3]float64) bool { return math.Hypot(t[0]-x, (t[1]-y+r*0.5)*1.1) < t[2]+r*0.4 }) ||
				slices.ContainsFunc(countryFields, func(f countryField) bool { return f.holds(x, y) }) {
				continue
			}
			put(y, func() { m.tree(x, y, r, wood*100+i) })
		}
	}
	for i, at := range []mapPoint{{-46, 6}, {4, -26}, {50, 8}} {
		x, y := countryCamp[0]+at[0], countryCamp[1]+at[1]
		put(y, func() { m.tent(x, y, 1.15, []s.Color{m.blue, m.red, m.blue}[i]) })
	}
	slices.SortStableFunc(things, func(a, b thing) int { return cmp.Compare(a.y, b.y) })
	for _, thing := range things {
		thing.draw()
	}
}

// holds reports whether the field has x and y in it.
func (field countryField) holds(x, y float64) bool {
	in := true
	for i := range 4 {
		a, b := field.at[i], field.at[(i+1)%4]
		in = in && (b[0]-a[0])*(y-a[1])-(b[1]-a[1])*(x-a[0]) > -600
	}
	return in
}

// countryCamp is where soldiers have their tents.
var countryCamp = mapPoint{1300, 905}

func (m *mapPen) tent(x, y, u float64, ink s.Color) {
	m.fill([]mapPoint{{x - 15*u, y}, {x + 18*u, y}, {x + 34*u, y + 6*u}, {x, y + 7*u}}, m.mapInks.line.Alpha(0.22))
	m.plate(m.wall, 1.5, mapPoint{x - 18*u, y}, mapPoint{x + 18*u, y}, mapPoint{x + 13*u, y - 16*u}, mapPoint{x, y - 36*u}, mapPoint{x - 13*u, y - 16*u})
	for _, side := range []float64{-1, 1} {
		m.fill([]mapPoint{{x + side*18*u, y}, {x + side*9*u, y}, {x + side*6*u, y - 16*u}, {x, y - 35*u}, {x + side*13*u, y - 16*u}}, ink)
	}
	m.line(1.2, mapPoint{x - 13*u, y - 16*u}, mapPoint{x + 13*u, y - 16*u})
	m.fill([]mapPoint{{x - 4*u, y}, {x, y - 15*u}, {x + 4*u, y}}, m.mapInks.line)
}

// countryGround varies the grass, as a wash that dried unevenly.
var countryGround = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Dark vec4
var Light vec4
` + inkNoise + `
func Fragment(dst vec4, pos vec2) vec4 {
	p := pos / rectSize() * vec2(16, 10)
	v := noise(turn(p*0.6))*0.5 + noise(turn(p*1.7)+9)*0.3 + noise(turn(turn(p*4.1))+4)*0.2
	// Where a wash ended it left a rim.
	rim := smoothstep(0.02, 0, abs(v-0.55)) * 0.25
	a := smoothstep(0.5, 0.25, v) * 0.75 + rim
	b := smoothstep(0.52, 0.78, v) * 0.8
	return vec4(Dark.rgb, 1)*min(a, 1)*(1-b) + vec4(Light.rgb, 1)*b
}
`)
})

// countryAge lays the paper's grain and its worn edges over all.
var countryAge = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Night float
` + inkNoise + `
func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	p := q * vec2(16, 10)
	cloud := noise(turn(p*0.5))*0.6 + noise(turn(p*1.4)+7)*0.4
	fiber := noise(turn(p*vec2(30, 6))) * noise(turn(p*vec2(9, 40)))
	speck := noise(p*60) * 0.6 + noise(turn(p*28))*0.4
	edge := max(abs(q.x-0.5), abs(q.y-0.5)) * 2
	worn := smoothstep(0.7, 1.1, edge+0.2*(cloud-0.5))
	dark := 0.1*(cloud-0.4) + 0.2*(fiber-0.25) + 0.22*(speck-0.5) + 0.28*worn
	if dark < 0 {
		return vec4(1, 0.96, 0.84, 1) * min(-dark*mix(0.9, 0.2, Night), 1)
	}
	return vec4(mix(vec3(0.33, 0.24, 0.12), vec3(0.01, 0.015, 0.03), Night), 1) * min(dark, 1)
}
`)
})

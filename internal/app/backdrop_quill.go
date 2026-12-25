package app

import (
	"cmp"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The country is painted as on an old map, with a quill and washes of color: no
// line is quite straight or of one width.

type mapPoint = [2]float64

// mapInks are the colors of the country.
type mapInks struct {
	line, grass, road, field, straw, water, tree, roof, thatch, wall, rock, fence s.Color
	red, blue, ochre, skin, steel, horse                                          s.Color
	night                                                                         bool
}

var (
	mapDay = mapInks{line: s.Hex("#4a3222"), grass: s.Hex("#a3a16c"), road: s.Hex("#d8d0b5"), field: s.Hex("#cdbd8a"), straw: s.Hex("#b7ad74"), water: s.Hex("#8c9fa3"),
		tree: s.Hex("#77734a"), roof: s.Hex("#a9573b"), thatch: s.Hex("#cfbf8c"), wall: s.Hex("#d9cba6"), rock: s.Hex("#b3a68a"), fence: s.Hex("#a0583f"),
		red: s.Hex("#b5352a"), blue: s.Hex("#35608f"), ochre: s.Hex("#d9a03c"), skin: s.Hex("#e0b48c"), steel: s.Hex("#c3c6c4"), horse: s.Hex("#7a5236")}
	mapNight = mapInks{line: s.Hex("#0a0d12"), grass: s.Hex("#232e2d"), road: s.Hex("#4c5055"), field: s.Hex("#393b32"), straw: s.Hex("#2f362f"), water: s.Hex("#2b4c66"),
		tree: s.Hex("#1a2826"), roof: s.Hex("#6b372c"), thatch: s.Hex("#5c5440"), wall: s.Hex("#686557"), rock: s.Hex("#4a4d52"), fence: s.Hex("#533630"),
		red: s.Hex("#b8402f"), blue: s.Hex("#3d6ea6"), ochre: s.Hex("#c9953c"), skin: s.Hex("#c79a76"), steel: s.Hex("#9aa3aa"), horse: s.Hex("#6b4a34"), night: true}
)

// mapPen draws, in units of which scale make a pixel's length.
type mapPen struct {
	p     *ui.Painter
	scale float64
	mapInks
	// What is drawn is moved by x and y after it is made zoom times as large, 0 for as it is.
	x, y, zoom float64
	// left and top are how many pixels the corner of p is into the picture.
	left, top float32
	// strokes counts them, for each to tremble in its own way.
	strokes int
}

// curve is a smooth line through points.
func (m *mapPen) curve(points []mapPoint, closed bool) []mapPoint {
	n := len(points)
	at := func(i int) mapPoint {
		if closed {
			return points[(i+n)%n]
		}
		return points[min(max(i, 0), n-1)]
	}
	last := n - 1
	if closed {
		last = n
	}
	var out []mapPoint
	for i := range last {
		a, b, c, d := at(i-1), at(i), at(i+1), at(i+2)
		for step := range 10 {
			t := float64(step) / 10
			var q mapPoint
			for k := range 2 {
				q[k] = 0.5 * (2*b[k] + (c[k]-a[k])*t + (2*a[k]-5*b[k]+4*c[k]-d[k])*t*t + (3*b[k]-a[k]-3*c[k]+d[k])*t*t*t)
			}
			out = append(out, q)
		}
	}
	return append(out, at(last))
}

// wave is a slow tremble along a stroke, from -1 to 1.
func (m *mapPen) wave(at float64, k int) float64 {
	i := math.Floor(at)
	f := at - i
	f = f * f * (3 - 2*f)
	a, b := rainNoise(int(i)+m.strokes*131, k), rainNoise(int(i)+1+m.strokes*131, k)
	return 2*(a+(b-a)*f) - 1
}

// quill draws a line through points, width wide, thin at its ends.
func (m *mapPen) quill(points []mapPoint, width float64, ink s.Color) {
	m.strokes++
	type step struct{ x, y, gone float64 }
	var steps []step
	gone := 0.0
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		long := math.Hypot(b[0]-a[0], b[1]-a[1])
		parts := max(int(long/3.5), 1)
		for part := range parts {
			t := float64(part) / float64(parts)
			steps = append(steps, step{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, gone + long*t})
		}
		gone += long
	}
	end := points[len(points)-1]
	steps = append(steps, step{end[0], end[1], gone})
	if len(steps) < 2 || gone == 0 {
		return
	}
	left, right := make([]mapPoint, len(steps)), make([]mapPoint, len(steps))
	for i, at := range steps {
		a, b := steps[max(i-1, 0)], steps[min(i+1, len(steps)-1)]
		dx, dy := b.x-a.x, b.y-a.y
		long := max(math.Hypot(dx, dy), 0.001)
		nx, ny := -dy/long, dx/long
		off := 0.55 * m.wave(at.gone/17, 1) * min(gone/40, 1)
		tip := min(min(at.gone, gone-at.gone)/(4*width), 1)
		half := width / 2 * (0.78 + 0.32*m.wave(at.gone/11, 2)) * (0.35 + 0.65*tip)
		left[i] = mapPoint{at.x + nx*(off+half), at.y + ny*(off+half)}
		right[len(steps)-1-i] = mapPoint{at.x + nx*(off-half), at.y + ny*(off-half)}
	}
	m.fill(append(left, right...), ink)
}

// line draws straight strokes from point to point.
func (m *mapPen) line(width float64, points ...mapPoint) {
	for i := 1; i < len(points); i++ {
		m.quill(points[i-1:i+1], width, m.mapInks.line)
	}
}

// place is where a point is, in pixels.
func (m *mapPen) place(q mapPoint) (x, y float32) {
	zoom := cmp.Or(m.zoom, 1)
	return float32((q[0]*zoom+m.x)*m.scale) - m.left, float32((q[1]*zoom+m.y)*m.scale) - m.top
}

func (m *mapPen) fill(points []mapPoint, ink s.Color) {
	var path ui.Path
	for i, q := range points {
		x, y := m.place(q)
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	m.p.FillPath(path.Close(), ink)
}

// paint is a shape of one color with its outline.
func (m *mapPen) paint(ink s.Color, width float64, points ...mapPoint) {
	m.fill(points, ink)
	m.quill(append(points[:len(points):len(points)], points[0]), width, m.mapInks.line)
}

// plate is a paint with straight sides, whose corners stay sharp.
func (m *mapPen) plate(ink s.Color, width float64, points ...mapPoint) {
	m.fill(points, ink)
	m.line(width, append(points[:len(points):len(points)], points[0])...)
}

// shade is ink darker where by is under 1, and lighter over it.
func shade(ink s.Color, by float64) s.Color {
	part := func(v uint8) uint8 { return uint8(min(float64(v)*by, 255)) }
	ink.R, ink.G, ink.B = part(ink.R), part(ink.G), part(ink.B)
	return ink
}

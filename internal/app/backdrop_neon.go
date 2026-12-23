package app

import "math"

// layOutNeon lays out a neon city at night: two rows of towers on the floor
// with lit windows and signs, traffic flying over them and a thin bright rain.
func layOutNeon(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	sheet, t := now.sheet, now.seconds*now.choice.speed
	floor := sheet.Y + sheet.H
	if now.floor.step {
		floor = now.floor.y
	}
	tall := float64(sheet.H)
	sprites = append(sprites, backdropSprite{kind: spriteHaze, x: sheet.X, y: floor, size: float32(tall * 0.3), angle: sheet.W, alpha: 0.3, tint: 0})
	// The far row is taller, faint and dark; the near one has the lights.
	for row := range 2 {
		x := float64(sheet.X) - 20
		for i := 0; x < float64(sheet.X+sheet.W); i++ {
			noise := func(k int) float64 { return rainNoise(i, 300+40*row+k) }
			w := math.Round(34 + 44*noise(0))
			h := tall * (0.17 + 0.2*noise(1)*noise(1))
			tower := backdropSprite{kind: spriteTower, x: float32(x), y: floor, size: float32(h), angle: float32(w), alpha: 0.4, tint: 2}
			if row == 1 {
				h = tall * (0.06 + 0.2*noise(1)*noise(1))
				tower.size, tower.squash, tower.alpha, tower.tint = float32(h), float32(1+math.Floor(noise(2)*90)), 0.75, 1
			}
			sprites = append(sprites, tower)
			if row == 1 && noise(3) > 0.55 && h > 60 {
				// Its sign hums: it dims a little now and then, never at once.
				hum := 0.8 + 0.2*math.Sin(t*(1.1+noise(5))+7*noise(6))
				long := 9 + 11*noise(4)
				sprites = append(sprites, backdropSprite{kind: spriteTube, x: float32(x + w*(0.25+0.5*noise(7))), y: floor - float32(h-long-10),
					size: float32(long), angle: math.Pi / 2, squash: 1.1, alpha: float32(0.9 * hum), tint: i % 2})
			}
			x += w + 3 + 14*noise(8)*float64(1-row)
		}
	}
	for i := range max(int(float64(sheet.W)/190*now.choice.amount), 1) {
		// Each lane has its height, way and speed.
		way := math.Copysign(1, rainNoise(i, 401)-0.5)
		long := 14 + 16*rainNoise(i, 402)
		trip := float64(sheet.W) + 300 + 900*rainNoise(i, 403)
		gone := math.Mod(t*(55+80*rainNoise(i, 404))+trip*rainNoise(i, 405), trip) - 60
		x := float64(sheet.X) + gone
		tint := 1
		if way < 0 {
			x, tint = float64(sheet.X+sheet.W)-gone, 0
		}
		y := float64(floor) - tall*(0.2+0.32*rainNoise(i, 406)) + 3*math.Sin(t*0.6+float64(i))
		sprites = append(sprites, backdropSprite{kind: spriteComet, x: float32(x - way*long), y: float32(y), size: float32(long),
			angle: float32(math.Pi * (1 - way) / 2), squash: 0.9, alpha: 0.8, tint: tint})
	}
	lean := math.Atan2(1, now.choice.slant)
	for i := range now.perArea(17000) {
		f := now.fall(i, 330+240*rainNoise(i, 2), 0.01, 0, 1)
		if f.rest > 0 {
			continue
		}
		long := 8 + 9*rainNoise(i, 3)
		sprites = append(sprites, backdropSprite{kind: spriteComet, x: float32(f.x - long*math.Cos(lean)), y: float32(f.y - long*math.Sin(lean)),
			size: float32(long), angle: float32(lean), squash: 0.45, alpha: float32(0.25 + 0.3*rainNoise(i, 7)), tint: i % 3})
	}
	return sprites
}

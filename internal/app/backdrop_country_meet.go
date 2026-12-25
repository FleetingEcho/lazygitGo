package app

import (
	"math"
	"slices"
	"sync"
)

// Those who meet each other in the country: merchants, whom sheep or robbers hold up,
// the shepherd with his flock, the wolf, the thief and who runs after him. As in
// all the tales, what happens in one is settled as it begins, and where each is
// follows from the time alone.

// countryPaths are the ways of these.
var countryPaths = sync.OnceValue(func() (paths struct {
	trade, side, rescue         *countryWay
	stray, herds, wards, prowls *countryWay
	sneak, escape, chase        *countryWay
	watch, visit                *countryWay
	split                       float64
}) {
	patrol := countryWays().patrol
	paths.trade = newCountryWay(append(backward(countryEast), append([]mapPoint{{1040, 512}, {880, 492}, {775, 488}, {726, 455}}, countryUp[1:]...)...))
	// Off the road from the east to the flock, and from there to the robbers.
	paths.split = patrol.near(1230)
	paths.side = patrol.into(paths.split, mapPoint{1214, 600}, mapPoint{1196, 690}, mapPoint{1174, 768}, mapPoint{1112, 800})
	paths.side.to = 0
	i, _ := slices.BinarySearch(patrol.along, paths.split)
	paths.rescue = (&countryWay{points: append(backward(paths.side.points[i:]), patrol.points[i:]...)}).measure()

	paths.stray = newCountryWay([]mapPoint{countryFold, {1166, 690}, {1116, 640}, {1140, 582}, {1162, 528}})
	paths.herds = newCountryWay([]mapPoint{countryShepherd, {1176, 690}, {1126, 640}, {1148, 588}, {1188, 566}})
	paths.wards = newCountryWay([]mapPoint{countryShepherd, {1166, 790}, {1104, 808}})
	paths.prowls = newCountryWay([]mapPoint{{766, 836}, {860, 826}, {950, 818}, {1020, 806}, {1066, 800}})
	paths.prowls.from = 60

	paths.sneak = newCountryWay([]mapPoint{{1190, 600}, {1166, 546}, {1080, 514}, {992, 514}, {964, 560}, {946, 606}, {908, 600}})
	paths.sneak.from, paths.sneak.to = 20, 12
	paths.escape = paths.sneak.back()
	paths.chase = newCountryWay([]mapPoint{{1012, 614}, {984, 604}, {966, 560}, {992, 514}, {1080, 514}, {1166, 546}})
	paths.chase.from = 26
	paths.watch = newCountryWay(append(backward(countryClimb), mapPoint{1122, 510}))
	paths.visit = newCountryWay(append(backward(countryClimb), []mapPoint{{1080, 514}, {992, 514}, {966, 560}, {954, 600}}...))
	return paths
})

// countryShepherd is where the shepherd stands.
var countryShepherd = mapPoint{1178, 742}

// When the sheep leave for the road and when they are driven home, and when the
// merchants go on.
const strayStarts, strayEnds, tradeGoesOn = 4.0, 46.0, 57.0

// tradeMeets is when the robbers stop the merchants.
func tradeMeets() float64 {
	return 5 + (countryWays().patrol.near(240)+90)/countryWalks
}

// trade is the tale of the merchants.
func (cast *countryCast) trade(t float64, count func(int) int) {
	if cast.tale.end == endChased {
		cast.saved(t, count)
		return
	}
	paths := countryPaths()
	const speed = 20.0
	halt, village := paths.trade.near(1280), paths.trade.near(800)
	there := tradeGoesOn + (village-halt)/speed
	leaves := there + 24
	far := min(goes(t, 6, speed)-90, halt) + min(goes(t, tradeGoesOn, speed), village-halt) + goes(t, leaves, speed)
	cast.merchants(paths.trade, far, 0, far != halt && far != village, count)
	// The village comes to see what they have.
	for i, at := range []struct{ door, to mapPoint }{{mapPoint{792, 446}, mapPoint{770, 470}}, {mapPoint{800, 446}, mapPoint{806, 468}}, {mapPoint{905, 455}, mapPoint{868, 468}}, {mapPoint{912, 455}, mapPoint{900, 470}}, {mapPoint{806, 446}, mapPoint{838, 466}}} {
		long := math.Hypot(at.to[0]-at.door[0], at.to[1]-at.door[1])
		comes, back := goes(t, there+1.3*float64(i)-2, 18), goes(t, leaves-1+0.8*float64(i), 18)
		on := min(comes, long) - back
		if on <= 0 {
			continue
		}
		step := figureSteps
		if comes < long || back > 0 {
			step = countryStep(on, 15)
		}
		cast.add(countryFigure{row: figurePeasant, step: step, x: at.door[0] + (at.to[0]-at.door[0])*on/long, y: at.door[1] + (at.to[1]-at.door[1])*on/long, size: 0.94, alpha: min(on/14, 1), left: (at.to[0] < at.door[0]) != (back > 0)})
	}
}

// merchants are two wagons, so far along the way, and who walks with them. turn is
// how far they have turned about, from 0 to 1.
func (cast *countryCast) merchants(way *countryWay, far, turn float64, moves bool, count func(int) int) {
	cast.turned = turn > 0.5
	sin, cos := math.Sincos(math.Pi * turn)
	cast.travels(figureTrader, way, far+66, 5, moves)
	for i := range min(count(2), 3) {
		at := far - 92*float64(i)
		cast.travels(figureDray, way, at+34*cos, 12*sin, moves)
		if x, y, ok := cast.travels(figureWares, way, at, 1, moves); ok {
			cast.torch(x, y-16, 1.3)
		}
		cast.travels(figureTrader, way, at-44, 6-11*float64(i%2), moves)
	}
	cast.turned = false
}

// saved is how robbers stop the merchants while the riders are after a wolf, and what
// comes of it.
func (cast *countryCast) saved(t float64, count func(int) int) {
	paths, patrol, meets := countryPaths(), countryWays().patrol, tradeMeets()
	// They turn about and run for the castle, until the riders are past them.
	const runs = 10.0
	far := min(goes(t, 5, countryWalks)-90, patrol.near(240)) - 44*min(goes(t, meets+1, 1), runs) + goes(t, meets+26, countryWalks)
	turn := easeIn((t-meets)/1.3) - easeIn((t-meets-24)/1.6)
	stands := t > meets && t < meets+1 || t > meets+1+runs && t < meets+26
	cast.merchants(patrol, far, turn, !stands, count)

	// The riders leave the road for the wolf, and hear of it there.
	const called = 2.0
	flock := 2 + paths.split/countryRides
	side := paths.side.long() - paths.split
	halt, goesOn := side+patrol.near(330)-paths.split, meets+36
	for i := range min(count(4), 6) {
		row, off, aside := figureRider, 40*float64(i/2), 16*float64(i%2)-8
		if i == 0 {
			row = figureCaptain
		}
		way, gallops := paths.side, t > flock
		far := min(goes(t, 2, countryRides), paths.split) + goes(t, flock, 75)
		far = min(far, paths.side.long()) - off
		moves := goes(t, flock, 75) < side
		if t > meets+called {
			way = paths.rescue
			ran := goes(t, meets+called, countryGallops)
			gallops = ran < halt
			moves = gallops || t > goesOn
			far = off + min(ran, halt) + goes(t, goesOn, countryWalks)
		}
		x, y, ok := cast.travels(row, way, far, aside, moves)
		if ok && i%2 == 0 {
			cast.torch(x, y-28, 1.4)
			if moves && gallops {
				_, _, left := way.at(far)
				cast.dust(x, y, far, left)
			}
		}
	}

	// The robbers run after the merchants, until they see the riders.
	in := countryWays().in
	sees, fled := meets-2.5, meets+12.5
	for i := range cast.tale.robbers(count) {
		back := easeIn((t - fled - 0.2*float64(i)) / 5)
		if t < sees || back >= 1 {
			continue
		}
		hx, hy := 218+26*float64(i%4), 716+9*float64(i/4)
		run := goes(t, meets+1, 42)
		long := 165 - 20*float64(i)
		tx, ty, _ := in.at(in.near(238) + 18*float64(i%3) + min(run, long))
		ty += 18 - 9*float64(i%3)
		on := easeIn((t-sees)/3.4) * (1 - back)
		f := countryFigure{row: figureRobber, step: countryStep(t+0.2*float64(i), 0.42), x: hx + (tx-hx)*on, y: hy + (ty-hy)*on, alpha: min(on*6, 1), left: back > 0}
		if run >= long && back == 0 {
			// They shake their clubs at them.
			f.row, f.step = figureRobs, countryStep(t+0.61*float64(i), 1.1)
		}
		cast.add(f)
	}
}

// wolfComes is when in the tale a wolf sets out for the flock, and when after that
// it is driven off. ok is false where none comes.
func (cast *countryCast) wolfComes() (starts, driven float64, ok bool) {
	if cast.tale.kind == taleTrade {
		// This one the riders see from the road.
		return 1, 2 + countryPaths().split/countryRides + 2.6 - 1, cast.tale.end == endChased
	}
	if cast.t == countryStill && cast.tale == (countryTale{}) {
		return 0, 0, false
	}
	// By day they seldom dare, and in uneasy times nobody watches out for them.
	chance := 0.25
	if cast.night {
		chance = 0.55
	}
	if cast.tale.uneasy {
		chance += 0.2
	}
	n := cast.tale.number*8191 + cast.seed
	return 15 + 60*rainNoise(n, 1511), 18, rainNoise(n, 1510) < chance
}

func (cast *countryCast) wolves() {
	starts, driven, ok := cast.wolfComes()
	t := cast.t - cast.began - starts
	if !ok || t < 0 {
		return
	}
	way, pack := countryPaths().prowls, 1
	if cast.night {
		pack = 2 + cast.tale.number%2
	}
	for i := range pack {
		late, end := 1.1*float64(i), way.long()-26*float64(i)
		// It trots up, and creeps the last of the way.
		far := min(goes(t, late, 30), end-55)
		far += min(goes(t, late+(end-55)/30, 9), 55)
		row, aside, flees := figureWolf, 11*float64(i%2), t > driven+0.3*float64(i)
		if flees {
			far -= goes(t, driven+0.3*float64(i), 78)
			cast.turned = true
		}
		if far <= 0 {
			cast.turned = false
			continue
		}
		cast.travels(row, way, far, aside, flees || far < end)
		cast.turned = false
	}
}

// strays has a sheep of the flock crowd together before the wolf, or walk off to the
// road and be driven home.
func (cast *countryCast) strays(sheep *countryFigure, i int) {
	in := cast.t - cast.began
	if starts, driven, ok := cast.wolfComes(); ok {
		t := in - starts
		crowds := easeIn((t-driven+6-1.5*rainNoise(i, 1520))/2.6) * (1 - easeIn((t-driven-8-3*rainNoise(i, 1521))/8))
		if crowds > 0 {
			sheep.x += (1138 + 0.45*(sheep.x-countryFold[0]) - sheep.x) * crowds
			sheep.y += (724 + 0.4*(sheep.y-countryFold[1]) - sheep.y) * crowds
			if crowds < 0.98 {
				sheep.row, sheep.step = figureTrots, countryStep(crowds*30, 9)
				sheep.left = t > driven
			}
		}
		return
	}
	if cast.tale.end != endSheep {
		return
	}
	way := countryPaths().stray
	late := 0.22 * float64(i)
	went, back := min(goes(in, strayStarts+late, 13), way.long()), goes(in, strayEnds+late, 22)
	far := went - back
	if far <= 0 {
		return
	}
	x, y, left := way.at(far)
	// They keep closer together on the way.
	near := 1 - 0.4*easeIn(far/60)
	sheep.x, sheep.y = x+(sheep.x-countryFold[0])*near, y+(sheep.y-countryFold[1])*near
	if went < way.long() || back > 0 {
		sheep.row, sheep.step, sheep.left = figureTrots, countryStep(far+float64(3*i), 9), left != (back > 0)
	}
}

// shepherd stands by his flock, and runs to where he is needed.
func (cast *countryCast) shepherd() {
	paths, in := countryPaths(), cast.t-cast.began
	way, starts, ends := paths.wards, math.Inf(1), math.Inf(1)
	if from, driven, ok := cast.wolfComes(); ok {
		starts, ends = from+driven-3, from+driven+8
	} else if cast.tale.end == endSheep {
		way, starts, ends = paths.herds, 34, strayEnds+5
	}
	went := min(goes(in, starts, 42), way.long())
	far := max(went-goes(in, ends, 19), 0)
	x, y, left := way.at(far)
	f := countryFigure{row: figureShepherd, step: figureSteps, x: x, y: y, size: 0.96, alpha: 1, left: true}
	switch {
	case in > starts && in < ends:
		f.row, f.step, f.left = figureDrives, countryStep(in, 0.9), left
		if went == way.long() {
			f.left = true
		}
	case in > ends && far > 0:
		f.step, f.left = countryStep(far, 16), !left
	}
	cast.add(f)
	cast.torch(x, y-22, 1.4)
}

// thief is he who goes into a house while its owner is out.
func (cast *countryCast) thief(in float64) {
	if cast.tale.thief == thiefNone {
		return
	}
	const comes, pace = 108.0, 17.0
	t, paths := in-comes, countryPaths()
	sneak, escape := paths.sneak, paths.escape
	// He stops in the yard to look about.
	yard := sneak.long() - 62
	far := min(goes(t, 0, pace), yard) + goes(t, yard/pace+3, pace)
	inside := sneak.long()/pace + 3
	if cast.tale.thief == thiefOwner {
		cast.mistaken(t, far, inside)
		return
	}
	if t > 0 && t < inside {
		row, looks := figureThief, t > yard/pace && t < yard/pace+3
		cast.turned = looks && math.Mod(t, 1.6) < 0.8
		cast.travels(row, sneak, far, 0, !looks)
		cast.turned = false
	}
	// Out he comes with a sack, and runs once he is seen.
	out := inside + 8
	seen := out + 4
	ran := min(goes(t, out, 19), 76) + goes(t, seen, 32)
	drops := escape.near(1122)
	if cast.tale.thief == thiefAway {
		drops = escape.near(1146)
	}
	caught := seen + (drops-76)/32
	switch {
	case t <= out:
	case t < caught:
		cast.travels(figureSack, escape, ran, 0, true)
	case cast.tale.thief == thiefAway:
		cast.travels(figureThief, escape, ran, 0, true)
	}
	// The owner is at the neighbors', runs after him, and takes the sack home.
	sx, sy, _ := escape.at(drops)
	stop := paths.chase.near(sx - 24)
	owner := goes(t, seen-0.5, 35)
	reached := seen - 0.5 + stop/35
	takes := max(reached, caught) + 3
	switch {
	case owner <= 0:
	case t < takes:
		cast.travels(figureChases, paths.chase, min(owner, stop), 0, true)
	default:
		cast.travels(figurePeasant, sneak, sneak.near(sx-24)+goes(t, takes, 19), 0, true)
	}
	if t > caught && t < takes {
		cast.add(countryFigure{row: figureSack, step: figureSteps, x: sx - 8, y: sy + 9, size: 0.9, alpha: min((takes-t)*2, 1)})
	}
	if cast.tale.thief != thiefCaught {
		return
	}
	// Two of the watch come down from the castle just then, and lead him up there.
	watch := paths.watch
	long := watch.long()
	came := min(goes(t, caught-long/countryWalks, countryWalks), long)
	back := goes(t, caught+5, countryWalks)
	at := came - back
	walks := came < long || back > 0
	cast.turned = back > 0
	cast.travels(figureSpear, watch, at-14, 4, walks)
	if x, y, ok := cast.travels(figureSpear, watch, at-62, 0, walks); ok {
		cast.torch(x, y-26, 1.3)
	}
	cast.turned = false
	if t >= caught {
		led := easeIn((t - caught - 3) / 2.4)
		if place := long - 38*led - back; place > 0 {
			x, y, _ := watch.at(place)
			_, _, left := watch.at(place)
			step := figureSteps
			if led > 0 {
				step = countryStep(place, 17)
			}
			cast.add(countryFigure{row: figureCaptive, step: step, x: sx + (x-sx)*led, y: sy + (y-sy)*led, alpha: gateDark(x, y), left: !left})
		}
	}
}

// mistaken is he who seems a thief, but cannot find the key to his own door.
func (cast *countryCast) mistaken(t, far, inside float64) {
	paths := countryPaths()
	door := paths.sneak.long() - 22
	asked := inside + 12
	goesIn := asked + 7
	if t > 0 {
		row, moves := figureThief, far < door
		if t > asked+2 {
			// He throws back his hood.
			row = figurePeasant
		}
		cast.turned = !moves && t < asked && math.Mod(t, 3) < 1.5
		cast.travels(row, paths.sneak, min(far, door)+goes(t, goesIn, 14), 0, moves || t > goesIn)
		cast.turned = false
	}
	long := paths.visit.long()
	came := min(goes(t, asked-long/countryWalks, countryWalks), long)
	back := goes(t, goesIn, countryWalks)
	cast.turned = back > 0
	for i := range 2 {
		cast.travels(figureSpear, paths.visit, came-back-1-26*float64(i), 5*float64(i), came < long || back > 0)
	}
	cast.turned = false
}

// atones has a thief who was caught sow a field, some tales later.
func (cast *countryCast) atones() {
	tale, in := cast.tale, cast.t-cast.began
	since := tale.number - tale.caught
	if cast.night || tale.caught == 0 || since < paysFrom || since >= paysUntil {
		return
	}
	// He comes over the hill in the first of them, and leaves in the last.
	far := 170.0
	if since == paysFrom {
		far = min(goes(in, 6, 13), far)
	}
	if since == paysUntil-1 {
		far = min(far, 13*(countryRound-20-in))
	}
	if far <= 0 {
		return
	}
	cast.add(countryFigure{row: figureAtones, step: countryStep(cast.t, 1.9), x: 930 + 0.12*far, y: -40 + far + 14*math.Sin(cast.t/6)*far/170, size: 0.94, alpha: 1, left: since == paysFrom && far < 170})
}

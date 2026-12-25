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
	barn                        *countryWay
	sneak, escape, chase        *countryWay
	watch, visit                *countryWay
	split                       float64
	// rounds is the way of the watch at night, passes that of whom they stop, and met
	// and asked how far along these they are then.
	rounds, passes, halts *countryWay
	met, asked            float64
}) {
	patrol := countryWays().patrol
	paths.trade = newCountryWay(append(backward(countryEast), append([]mapPoint{{1040, 512}, {880, 492}, {775, 488}, {726, 455}}, countryUp[1:]...)...))
	// Off the road from the east to the flock, and from there to the robbers.
	paths.split = patrol.near(1230)
	paths.side = patrol.into(paths.split, mapPoint{1214, 600}, mapPoint{1196, 690}, mapPoint{1174, 768}, mapPoint{1112, 800})
	i, _ := slices.BinarySearch(patrol.along, paths.split)
	paths.rescue = (&countryWay{points: append(backward(paths.side.points[i:]), patrol.points[i:]...)}).measure()

	paths.stray = newCountryWay([]mapPoint{countryFold, {1166, 690}, {1116, 640}, {1140, 582}, {1162, 528}})
	paths.herds = newCountryWay([]mapPoint{countryShepherd, {1176, 690}, {1126, 640}, {1148, 588}, {1188, 566}})
	paths.wards = newCountryWay([]mapPoint{countryShepherd, {1166, 790}, {1104, 808}})
	paths.prowls = newCountryWay([]mapPoint{{880, 1060}, {900, 940}, {950, 850}, {1020, 812}, {1066, 800}})

	paths.sneak = newCountryWay([]mapPoint{{1660, 505}, {1500, 530}, {1380, 560}, {1230, 540}, {1160, 520}, {1080, 514}, {992, 514}, {964, 560}, {946, 606}, {908, 600}})
	paths.sneak.to = 12
	paths.escape = paths.sneak.back()
	paths.chase = newCountryWay([]mapPoint{{1012, 614}, {984, 604}, {966, 560}, {992, 514}, {1080, 514}, {1160, 520}})
	paths.chase.from = 26
	paths.watch = newCountryWay(append(backward(countryClimb), mapPoint{1122, 510}))
	paths.visit = newCountryWay(append(backward(countryClimb), []mapPoint{{1080, 514}, {992, 514}, {966, 560}, {954, 600}}...))
	paths.rounds = newCountryWay(append(backward(countryClimb), []mapPoint{{1160, 520}, {1140, 580}, {1070, 650}, {940, 668}, {850, 652}, {808, 680}, {800, 710}, {850, 810}, {960, 900}, {1010, 1050}}...))
	paths.passes = newCountryWay([]mapPoint{{1010, 1050}, {960, 900}, {850, 810}, {800, 710}, {808, 680}, {850, 652}, {940, 668}, {1070, 650}, {1140, 580}, {1172, 540}, {1230, 540}, {1380, 560}, {1500, 530}, {1660, 505}})
	onLane := func(way *countryWay, past func(x float64) bool) float64 {
		i := slices.IndexFunc(way.points, func(at mapPoint) bool { return at[1] > 600 && at[1] < 700 && past(at[0]) })
		return way.along[i]
	}
	paths.met = onLane(paths.rounds, func(x float64) bool { return x < 905 })
	paths.asked = onLane(paths.passes, func(x float64) bool { return x > 870 })
	paths.halts = newCountryWay(append(backward(countryClimb[1:]), mapPoint{1172, 492}, mapPoint{1160, 508}, mapPoint{1188, 525}))
	paths.barn = newCountryWay([]mapPoint{{1014, 744}, {1034, 753}, {1050, 750}})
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
	if cast.night {
		// There are no sheep on the road now, but the watch. And nobody buys at night.
		far := min(goes(t, 6, speed)-90, halt) + goes(t, tradeGoesOn, speed)
		cast.merchants(paths.trade, far, 0, far != halt, count)
		cast.halts(t)
		return
	}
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
	sees, fled := meets+0.9-robbersCome, meets+12.5
	for i := range cast.tale.robbers(count) {
		back := easeIn((t - fled - 0.2*float64(i)) / robbersCome)
		if t < sees || back >= 1 {
			continue
		}
		hx, hy := robbersFrom(i)
		run := goes(t, meets+1, 42)
		long := 165 - 20*float64(i)
		tx, ty, _ := in.at(in.near(130) + 18*float64(i%3) + min(run, long))
		ty += 18 - 9*float64(i%3)
		on := easeIn((t-sees)/robbersCome) * (1 - back)
		f := countryFigure{row: figureRobber, step: countryStep(t+0.2*float64(i), 0.42), x: hx + (tx-hx)*on, y: hy + (ty-hy)*on, alpha: 1, left: back > 0}
		if run >= long && back == 0 {
			// They are too late, and stand there.
			f.step = figureSteps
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

// pack is how many wolves there are.
func (cast *countryCast) pack() int {
	if cast.night {
		return 2 + cast.tale.number%2
	}
	return 1
}

func (cast *countryCast) wolves() {
	starts, driven, ok := cast.wolfComes()
	t := cast.t - cast.began - starts
	if !ok || t < 0 {
		return
	}
	way := countryPaths().prowls
	for i := range cast.pack() {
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

// shepherd stands by his flock, and runs to where he is needed. At night the sheep
// are in the barn and he is at home, until a wolf comes.
func (cast *countryCast) shepherd() {
	paths, in := countryPaths(), cast.t-cast.began
	// waves is until when he shakes his staff: while a wolf is near him, or his sheep
	// are on the road.
	way, starts, waves, ends := paths.wards, math.Inf(1), math.Inf(1), math.Inf(1)
	if from, driven, ok := cast.wolfComes(); ok {
		starts, ends = from+driven-3, from+driven+8
		waves = from + driven + 1.4 + 0.3*float64(cast.pack()-1)
	} else if cast.tale.end == endSheep && !cast.night {
		way, starts, ends = paths.herds, 34, strayEnds+5
	}
	pace := 42.0
	if cast.night {
		way, pace = paths.barn, 22
	}
	went := min(goes(in, starts, pace), way.long())
	far := max(went-goes(in, ends, 19), 0)
	x, y, left := way.at(far)
	f := countryFigure{row: figureShepherd, step: figureSteps, x: x, y: y, size: 0.96, alpha: 1, left: !cast.night}
	if cast.night {
		if f.alpha = min(far/20, 1); far <= 0 {
			return
		}
	}
	switch {
	case in > waves && in < ends:
		// He looks after it.
	case in > starts && in < ends && went < way.long():
		f.step, f.left = countryStep(far, 26), left
	case in > starts && in < ends:
		f.row, f.step = figureDrives, countryStep(in, 0.9)
	case in > ends && far > 0:
		f.step, f.left = countryStep(far, 16), !left
	}
	cast.add(f)
	cast.torch(x, y-22, 1.4)
}

// countryGreen is where the village has its fire in the evening.
var countryGreen = mapPoint{715, 750}

// countryChats are the ways from the doors to where neighbors meet, two or three of
// them at each place, who stand before each other there.
var countryChats = sync.OnceValue(func() (chats [][]*countryWay) {
	for _, chat := range [][][]mapPoint{
		{{{642, 447}, {640, 456}, {632, 464}}, {{574, 468}, {620, 472}, {660, 465}}},
		{{{894, 758}, {920, 768}, {948, 764}}, {{1014, 743}, {1000, 758}, {977, 765}}, {{894, 758}, {930, 756}, {963, 755}}},
		{{{744, 688}, {738, 698}, {726, 706}}, {{744, 688}, {750, 698}, {754, 707}}},
		{{{564, 678}, {562, 684}, {556, 690}}, {{473, 683}, {520, 694}, {528, 691}}},
		{{{472, 471}, {470, 478}, {466, 484}}, {{574, 468}, {530, 482}, {494, 485}}},
		{{{701, 583}, {700, 590}, {690, 595}}, {{701, 583}, {708, 590}, {718, 594}}},
		{{{522, 598}, {520, 602}, {510, 606}}, {{522, 598}, {530, 602}, {538, 605}}},
	} {
		var ways []*countryWay
		for _, way := range chat {
			ways = append(ways, newCountryWay(way))
		}
		chats = append(chats, ways)
	}
	return chats
})

// countrySeats are the ways to the seats about the fire. The first are taken all the
// evening, and whoever has one of the others goes home for a while.
var countrySeats = sync.OnceValue(func() (seats []*countryWay) {
	for _, way := range [][]mapPoint{
		{{744, 688}, {690, 730}, {670, 754}}, {{744, 688}, {762, 730}, {760, 754}}, {{744, 688}, {710, 716}, {686, 734}},
		{{744, 688}, {750, 716}, {745, 734}}, {{564, 678}, {640, 712}, {656, 760}, {682, 772}}, {{744, 688}, {778, 730}, {772, 768}, {749, 773}},
	} {
		seats = append(seats, newCountryWay(way))
	}
	return seats
})

// comes is how far one is along the way who sets out at first, stays there until
// leaves and goes home again. back is set on the way home.
func (way *countryWay) comes(t, first, leaves float64) (far float64, back bool) {
	const pace = 14.0
	return min(goes(t, first, pace), way.long()) - goes(t, leaves, pace), t > leaves
}

// chats has neighbors come out of their houses by day, to talk with each other. One
// speaks at a time, when there is someone to hear it, and the others look at him.
func (cast *countryCast) chats(count func(int) int) {
	for i, ways := range countryChats() {
		if cast.night || i >= count(5) {
			return
		}
		n := func(k int) float64 { return rainNoise(i, 1530+k) }
		round := 95 + 40*n(1)
		at := math.Mod(cast.t+round*n(2), round)
		if cast.uneasy(cast.t - at) {
			continue
		}
		type neighbor struct {
			figure countryFigure
			here   bool
		}
		var all []neighbor
		var here []int
		for k, way := range ways {
			far, back := way.comes(at, 3*float64(k), round-26-3*float64(k))
			if far <= 0 {
				continue
			}
			x, y, left := way.at(far)
			f := countryFigure{row: figureVillager, step: countryStep(far, 15), x: x, y: y, size: 0.94, alpha: min(far/12, 1), left: left != back}
			if (i+k)%2 == 1 {
				f.row = figureWife
			}
			there := far == way.long()
			if there {
				f.step = figureSteps
				here = append(here, len(all))
			}
			all = append(all, neighbor{f, there})
		}
		if len(here) > 1 {
			// Each says a few words, and then another.
			turn := int(cast.t / 3.6)
			speaks := here[min(int(rainNoise(i*977+turn, 1540)*float64(len(here))), len(here)-1)]
			for _, k := range here {
				f, other := &all[k].figure, all[speaks].figure
				if k == speaks {
					other = all[here[0]].figure
					if k == here[0] {
						other = all[here[1]].figure
					}
					f.step = countryStep(cast.t, 1.8)
					if f.row == figureWife {
						f.row = figureWifeTalks
					} else {
						f.row = figureTalks
					}
				}
				f.left = other.x < f.x
			}
		} else if len(here) == 1 {
			// Who is there first looks out for the other.
			f := &all[here[0]].figure
			for _, other := range all {
				if !other.here {
					f.left = other.figure.x < f.x
				}
			}
		}
		for _, one := range all {
			cast.add(one.figure)
		}
	}
}

// evening is the fire in the village at night. One stands and tells of something, the
// others sit about the fire with their mugs, listen, and drink to it when it is told.
func (cast *countryCast) evening(count func(int) int) {
	if !cast.night {
		return
	}
	const round, tells, drinks = 26.0, 16.0, 3.2
	x, y, t := countryGreen[0], countryGreen[1], math.Mod(cast.t, 26)
	cast.add(countryFigure{row: figureFire, step: countryStep(cast.t, 0.8), x: x, y: y, size: 0.95, alpha: 1})
	cast.torch(x, y-8, 3.4)
	teller := countryFigure{row: figureVillager, step: figureSteps, x: x + 2, y: y - 30, size: 0.94, alpha: 1, left: math.Mod(cast.t, 9) < 4.5}
	if t < tells {
		teller.row, teller.step = figureTalks, countryStep(cast.t, 1.8)
	}
	cast.add(teller)
	for i, way := range countrySeats() {
		if i >= max(count(6), 2) {
			break
		}
		far, back := way.long(), false
		if i > 2 {
			// These come for a while, but not while there are robbers about.
			round := 120 + 30*rainNoise(i, 1550)
			at := math.Mod(cast.t+round*rainNoise(i, 1551), round)
			if cast.uneasy(cast.t - at) {
				continue
			}
			far, back = way.comes(at, 0, round-24)
		}
		if far <= 0 {
			continue
		}
		fx, fy, left := way.at(far)
		if far < way.long() {
			cast.add(countryFigure{row: figureVillager, step: countryStep(far, 15), x: fx, y: fy, size: 0.94, alpha: min(far/12, 1), left: left != back})
			continue
		}
		f := countryFigure{row: figureDrinks, step: figureSteps, x: fx, y: fy, size: 0.94, alpha: 1, left: fx > x}
		// They all drink when the tale is told, and one or the other once more after it.
		sips := t - tells
		if sips > drinks && rainNoise(int(cast.t/round)*31+i, 1552) < 0.5 {
			sips -= drinks + 0.4 + 2*rainNoise(i, 1553)
		}
		if sips >= 0 && sips < drinks {
			f.step = int(sips / drinks * figureSteps)
		}
		cast.add(f)
	}
}

// rounds has the watch go about at night when it is out of the way of all who come
// down from the castle. Where no thief is about, it comes once more.
func (cast *countryCast) rounds(in float64) {
	if !cast.night {
		return
	}
	const late = 118.0
	switch {
	case cast.tale.kind == taleWar:
		cast.watch(in - late)
	case cast.tale.kind == taleTrade:
		cast.watch(in - 106)
	default:
		cast.watch(in - 16)
		if cast.tale.thief == thiefNone {
			cast.watch(in - late)
		}
	}
}

// watch are two soldiers, who go through the village at night. On the lane they
// meet one who is still on his way. They hold the lantern up to him and ask where he
// goes, he tells them, and they let him go on.
func (cast *countryCast) watch(in float64) {
	const asks, pace = 11.0, 18.0
	paths := countryPaths()
	t := in - paths.met/countryWalks
	held := t >= 0 && t < asks
	far := min(goes(in, 0, countryWalks), paths.met) + goes(t, asks, countryWalks)
	if x, y, ok := cast.travels(figureLantern, paths.rounds, far, 0, !held); ok {
		cast.torch(x, y-22, 1.7)
	}
	cast.travels(figureSpear, paths.rounds, far-27, -9, !held)
	passed := min(goes(t, -paths.asked/pace, pace), paths.asked) + goes(t, asks, pace)
	row, step := figurePeasant, !held
	if held && (t > 2.5 && t < 5.3 || t > 7 && t < 9.6) {
		row = figureAnswers
	}
	before := len(cast.figures)
	// He goes around them.
	x, y, ok := cast.travels(row, paths.passes, passed, 13*easeIn((t-asks)/1.4), step)
	if ok {
		if row == figureAnswers {
			cast.figures[before].step = countryStep(t, 1.7)
		}
		cast.torch(x, y-14, 0.8)
	}
}

// halts is how the watch stops the merchants at night, where the way to the castle
// leaves the road: one holds up the lantern, and the other looks at what they carry.
func (cast *countryCast) halts(t float64) {
	const looks, stays, lets = 41.0, 5.5, tradeGoesOn + 14
	way := countryPaths().halts
	long := way.long()
	back := goes(t, lets, countryWalks)
	far := min(goes(t, 1, countryWalks), long) - back
	moves := far < long
	// They step off the road for the wagons.
	aside := -15 * easeIn((t-tradeGoesOn+2)/1.5) * (1 - easeIn((t-lets)/1.5))
	cast.turned = back > 0
	if x, y, ok := cast.travels(figureLantern, way, far, aside, moves); ok {
		cast.torch(x, y-22, 1.7)
	}
	const goesFor = 4.5
	on := easeIn((t-looks)/goesFor) * (1 - easeIn((t-looks-goesFor-stays)/goesFor))
	if on == 0 {
		cast.travels(figureSpear, way, far-27, aside, moves)
	} else {
		x, y, _ := way.at(far - 27)
		step := figureSteps
		if on < 1 {
			step = countryStep(on*100, 17)
		}
		cast.add(countryFigure{row: figureSpear, step: step, x: x + (1262-x)*on, y: y + (560-y)*on, alpha: 1, left: t > looks+goesFor+stays})
	}
	cast.turned = false
}

// thief is he who comes by the road from the east, and goes into a house while its
// owner is out.
func (cast *countryCast) thief(in float64) {
	if cast.tale.thief == thiefNone {
		return
	}
	const comes, pace = 78.0, 17.0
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
	case owner < stop:
		cast.travels(figureChases, paths.chase, owner, 0, true)
	case t < takes:
		cast.travels(figurePeasant, paths.chase, stop, 0, false)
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

package app

// countryKind is what a tale of the country is about.
type countryKind uint8

const (
	// taleTrade is the merchants on their way. taleSilver is the wagon of silver, taleHunt the troop that goes after the
	// robbers, and taleWar the one that marches off to the south.
	taleSilver countryKind = iota
	taleHunt
	taleWar
	taleTrade
)

// countryEnd is how a tale ends.
type countryEnd uint8

const (
	// The knight drives the robbers off, the guards do it, the robbers do not dare, or
	// they get the wagon.
	endKnight countryEnd = iota
	endGuards
	endShy
	endRobbed
	// The troop brings the robbers in, or is beaten.
	endWon
	endLost
	// Sheep hold the merchants up, or robbers do while the riders are after a wolf.
	endSheep
	endChased
)

// countryThief is what comes of the thief in the village.
type countryThief uint8

const (
	thiefNone countryThief = iota
	// He is caught and led to the castle, or gets away without the sack, or it is only
	// the owner of the house, who cannot find his key.
	thiefCaught
	thiefAway
	thiefOwner
)

const (
	// countryPatrol is when in a tale the patrol comes.
	countryPatrol = 150.0
	// countryTurns is when in a tale the country hears how it ends.
	countryTurns = 110.0
)

// countryTale is one of the tales, of which one follows from another. The first is
// any of those told in peace.
type countryTale struct {
	number int
	kind   countryKind
	end    countryEnd
	// uneasy is how the country is as it begins, and after as it ends.
	uneasy, after bool
	thief         countryThief
	// night is set where it is told at night, when the robbers are more and bolder.
	night bool
	// joined is set while a thief who got away is with the robbers, and caught is one
	// more than the number of the tale in which the last was caught, 0 for none.
	joined bool
	caught int
}

// tell sets how the tale ends, by chance, and what that does to the country.
func (tale countryTale) tell(seed int) countryTale {
	chance := rainNoise(tale.number*8191+seed, 1500)
	tale.after = tale.uneasy
	switch tale.kind {
	case taleSilver:
		// In uneasy times the wagon is well guarded.
		ends := [...]float64{endKnight: 0.35, endGuards: 0.22, endShy: 0.23, endRobbed: 0.2}
		switch {
		case tale.uneasy && tale.night:
			ends = [...]float64{endKnight: 0.32, endGuards: 0.35, endShy: 0.13, endRobbed: 0.2}
		case tale.uneasy:
			ends = [...]float64{endKnight: 0.28, endGuards: 0.4, endShy: 0.27, endRobbed: 0.05}
		case tale.night:
			ends = [...]float64{endKnight: 0.33, endGuards: 0.15, endShy: 0.07, endRobbed: 0.45}
		}
		for end, share := range ends {
			tale.end = countryEnd(end)
			if chance -= share; chance < 0 {
				break
			}
		}
		switch tale.end {
		case endRobbed:
			tale.after = true
		case endKnight, endGuards:
			tale.after = false
		}
		// No thief comes while the last one is paying for it, nor while the knight
		// and the guards run through the village.
		if tale.end != endRobbed && !tale.pays(tale.number) && rainNoise(tale.number*8191+seed, 1502) < 0.5 {
			away, luck := 0.25, rainNoise(tale.number*8191+seed, 1503)
			if tale.after {
				away = 0.7
			}
			switch {
			case luck < away:
				tale.thief = thiefAway
			case luck < away+0.15:
				tale.thief = thiefOwner
			default:
				tale.thief = thiefCaught
			}
		}
	case taleTrade:
		tale.end = endSheep
		if chance > 0.55 {
			tale.end = endChased
		}
	case taleHunt:
		tale.end, tale.after = endWon, false
		if chance > 0.7 {
			tale.end, tale.after = endLost, true
		}
	}
	return tale
}

// next is the tale that follows. While the robbers are about, the troop goes after
// them; when it was beaten, the silver travels with a strong guard. In peace the
// troop may march off to the south, but not twice in a row.
func (tale countryTale) next(seed int) countryTale {
	then := countryTale{number: tale.number + 1, uneasy: tale.after, joined: tale.joined, caught: tale.caught, night: tale.night}
	switch {
	case tale.thief == thiefAway:
		then.joined = true
	case tale.thief == thiefCaught:
		then.caught = tale.number + 1
	case tale.end == endWon:
		then.joined = false
	}
	chance := rainNoise(then.number*8191+seed, 1501)
	switch {
	case tale.kind == taleSilver && tale.after:
		then.kind = taleHunt
	case tale.after:
	case chance < 0.35 && tale.kind != taleWar:
		then.kind = taleWar
	case chance < 0.75 && tale.kind != taleTrade:
		then.kind = taleTrade
	}
	return then.tell(seed)
}

// firstTale is by chance too, so that each run of the app begins with another.
func firstTale(seed int, night bool) countryTale {
	kinds := [...]countryKind{taleSilver, taleWar, taleTrade}
	return countryTale{kind: kinds[int(rainNoise(seed, 1504)*float64(len(kinds)))], night: night}.tell(seed)
}

// pays reports whether in the tale of the number the last thief caught is held, or
// works in the fields for it.
func (tale countryTale) pays(number int) bool {
	return tale.caught > 0 && number < tale.caught+paysUntil
}

// From paysFrom to paysUntil tales after he was caught a thief works in the fields.
const paysFrom, paysUntil = 2, 5

// countryTales are the tale of a round, and the one before it.
func countryTales(seed, round int, night bool) (before, tale countryTale) {
	tale = firstTale(seed, night)
	for range round {
		before, tale = tale, tale.next(seed)
	}
	return before, tale
}

// guards is how many go with the wagon. Robbers look for one with few.
func (tale countryTale) guards() int {
	switch {
	case tale.uneasy || tale.end == endShy:
		return 6
	case tale.end == endRobbed:
		return 3
	}
	return 4
}

// robbers is how many of them there are, more once they have had their way
// and at night.
func (tale countryTale) robbers(count func(int) int) int {
	all := 4
	if tale.uneasy {
		all++
	}
	if tale.night {
		all++
	}
	if tale.joined {
		all++
	}
	return min(count(all), 7)
}

// uneasy reports whether the country was at t, in this tale or the last.
func (cast *countryCast) uneasy(t float64) bool {
	tale, in := cast.tale, t-cast.began
	if in < 0 {
		tale, in = cast.before, in+countryRound
	}
	turns := countryTurns
	if tale.kind == taleHunt {
		turns = 150 // the troop is not back before
	}
	if in > turns {
		return tale.after
	}
	return tale.uneasy
}

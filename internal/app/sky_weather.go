package app

import (
	"math"
	"slices"
	"time"
)

// The weather is a number from a clear sky, over ever more clouds, to rain, so that it
// never leaps: before it rains the clouds gather, and after it they part.

const (
	weatherClear = iota
	weatherFew
	weatherCloudy
	weatherOvercast
	weatherRain
)

// skyWeathers are the ids of the kinds a user can have stay, in that order.
var skyWeathers = [...]string{"clear", "few", "cloudy", "overcast", "rain"}

// weatherLasts is how long each kind that comes by itself lasts, with the change to
// the next.
const weatherLasts = 40 * time.Minute

// weatherTurn is the kind of the turn-th stretch of time. Fair weather comes most.
func weatherTurn(turn int) float64 {
	switch lot := rainNoise(turn, 2401); {
	case lot < 0.34:
		return weatherClear
	case lot < 0.60:
		return weatherFew
	case lot < 0.78:
		return weatherCloudy
	case lot < 0.88:
		return weatherOvercast
	}
	return weatherRain
}

// weatherAt is the weather of a moment, which follows from the time alone: every
// window has the same, and the next start goes on with it.
func weatherAt(at time.Time) float64 {
	turn, on := math.Modf(float64(at.Unix()) / weatherLasts.Seconds())
	from, to := weatherTurn(int(turn)), weatherTurn(int(turn)+1)
	return from + (to-from)*easeIn((on-0.55)/0.45)
}

// weatherNow is the weather of a choice, "" for the one that changes.
func weatherNow(choice string, at time.Time) float64 {
	if kind := slices.Index(skyWeathers[:], choice); kind >= 0 {
		return float64(kind)
	}
	return weatherAt(at)
}

// skyClouds is what the weather does to the sky.
type skyClouds struct {
	// low and high are how much of the sky the clouds on each level cover.
	low, high float32
	// flat is how far they are one cover, wet how hard it rains, and gloom how much
	// they take from the light.
	flat, wet, gloom float32
}

var weatherClouds = [...]skyClouds{
	{low: -0.10, high: 0.05},
	{low: 0.38, high: 0.44},
	{low: 0.52, high: 0.60, gloom: 0.22},
	{low: 0.60, high: 0.80, flat: 1, gloom: 0.65},
	{low: 0.60, high: 0.80, flat: 1, wet: 1, gloom: 1},
}

// cloudsOf are the clouds of the weather, more or fewer by amount.
func cloudsOf(weather, amount float64) skyClouds {
	weather = min(max(weather, 0), weatherRain)
	i := min(int(weather), weatherRain-1)
	a, b, on := weatherClouds[i], weatherClouds[i+1], float32(weather)-float32(i)
	mix := func(a, b float32) float32 { return a + (b-a)*on }
	more := float32(0.06 * (amount - 1) * min(weather, 1))
	return skyClouds{mix(a.low, b.low) + more, mix(a.high, b.high) + more, mix(a.flat, b.flat), mix(a.wet, b.wet), mix(a.gloom, b.gloom)}
}

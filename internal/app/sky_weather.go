package app

import (
	"math"
	"slices"
	"time"
)

// The weather is a number from a clear sky over a gray one to rain, so that it never
// leaps: before it rains the sky turns gray, and after it clears up.

const (
	weatherClear = iota
	weatherOvercast
	weatherRain
)

// skyWeathers are the ids of the kinds a user can have stay, in that order.
var skyWeathers = [...]string{"clear", "overcast", "rain"}

// weatherLasts is how long each kind that comes by itself lasts, with the change to
// the next.
const weatherLasts = 40 * time.Minute

// weatherTurn is the kind of the turn-th stretch of time. Fair weather comes most.
func weatherTurn(turn int) float64 {
	switch lot := rainNoise(turn, 2401); {
	case lot < 0.58:
		return weatherClear
	case lot < 0.80:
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
	// flat is how gray it is, wet how hard it rains, and gloom how much they take from
	// the light.
	flat, wet, gloom float32
}

// cloudsOf is what the weather does.
func cloudsOf(weather float64) skyClouds {
	gray, wet := float32(min(max(weather, 0), 1)), float32(min(max(weather-weatherOvercast, 0), 1))
	return skyClouds{flat: gray, wet: wet, gloom: 0.65*gray + 0.35*wet}
}

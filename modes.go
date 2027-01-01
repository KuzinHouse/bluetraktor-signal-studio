package main

import "math"

type Stage struct {
	Mode    string
	Seconds int
}

func validMode(mode string) bool {
	switch mode {
	case "normal", "load", "drift", "eco", "pulse", "surge", "thermal", "unstable", "vibration":
		return true
	}
	return false
}

// The same continuous time drives the entire plant. All sensors of a frame
// share the same scheduled instant even when a worker starts later.
func disturbance(mode string, t float64) float64 {
	switch mode {
	case "eco":
		return -0.65 + 0.025*math.Sin(t*.23)
	case "pulse":
		return .58 * math.Sin(t*math.Pi/4)
	case "surge":
		return .85 * math.Exp(-math.Pow((math.Mod(t, 12)-2)/.85, 2))
	case "thermal":
		return .36 + .18*math.Sin(t*.085)
	case "unstable":
		return .25*math.Sin(t*3.7) + .16*math.Cos(t*8.1) + .14*math.Sin(t*13.3)
	case "vibration":
		return .09*math.Sin(t*14.7) + .04*math.Sin(t*21.9)
	}
	return 0
}
func phaseAt(steps []Stage, ms int64) (index int, left int64) {
	var period int64
	for _, v := range steps {
		period += int64(v.Seconds) * 1000
	}
	if period <= 0 {
		return -1, 0
	}
	pos := ms % period
	for i, v := range steps {
		duration := int64(v.Seconds) * 1000
		if pos < duration {
			return i, duration - pos
		}
		pos -= duration
	}
	return -1, 0
}

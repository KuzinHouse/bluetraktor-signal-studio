package main

import "math"

func (c Config) validSchedule() bool {
	if !validMode(c.Mode) || len(c.Cycle) > 24 || len(c.Cycle) == 1 {
		return false
	}
	for _, v := range c.Cycle {
		if !validMode(v.Mode) || v.Seconds < 1 || v.Seconds > 86400 || v.Seconds*1000 < c.Period {
			return false
		}
	}
	return true
}
func (s Signal) scheduled(c Config, reuse bool) func(string, float64) []byte {
	enc := s.stageEncoders(c, reuse)
	if len(c.Cycle) == 0 {
		return enc[0]
	}
	return func(ts string, t float64) []byte {
		return enc[c.stageIndex(int64(math.Round(t*1000)))](ts, t)
	}
}

func (c Config) stageIndex(ms int64) int {
	if len(c.Cycle) == 0 {
		return 0
	}
	i, _ := phaseAt(c.Cycle, ms)
	return i
}
func (s Signal) stageEncoders(c Config, reuse bool) []func(string, float64) []byte {
	if len(c.Cycle) == 0 {
		return []func(string, float64) []byte{s.buildEncoder(c.Mode, reuse)}
	}
	// Compile once per distinct mode. Changing a step never reconnects MQTT.
	enc := make([]func(string, float64) []byte, len(c.Cycle))
	cache := map[string]func(string, float64) []byte{}
	for i, step := range c.Cycle {
		if cache[step.Mode] == nil {
			cache[step.Mode] = s.buildEncoder(step.Mode, reuse)
		}
		enc[i] = cache[step.Mode]
	}
	return enc
}

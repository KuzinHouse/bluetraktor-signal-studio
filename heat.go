package main

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
)

// A consistent synthetic thermal loop. Same t gives identical latent state across topics.
func (s Signal) heat(ts string, t float64, mode string) []byte {
	v := s.heatValue(ts, t, mode)
	// USEPI exposes value nodes individually. Keep sourceTimestamp on the
	// original node for existing consumers and expose the same sample clock.
	b, _ := json.Marshal([]any{
		map[string]any{"@id": s.IRI, "@type": "value", "name": s.Key, "unit": s.Unit, "sourceTimestamp": ts, "sourceId": "signal-studio", "sourceKind": "SYNTHETIC", "isSimulation": true, "quality": "GOOD", "value": v},
		Node{"timestamp", "value", ts},
	})
	return b
}
func (s Signal) heatValue(ts string, t float64, mode string) any {
	p := strings.TrimPrefix(s.Path, "HTS-001/")
	load := math.Sin(t*.094) * .08
	if mode == "load" {
		load += .32 * (1 - math.Cos(t*.075))
	}
	load += disturbance(mode, t)
	q := .32 + .035*load + .002*math.Sin(t*.39)
	thermal := 3.2 + load
	supply := 52 + load*3 + .12*math.Sin(t*.33)
	if mode == "thermal" {
		supply += 12 + 3*math.Sin(t*.085)
	}
	dt := thermal / (4.18 * q)
	fan := 54 + load*19
	drift := 0.
	if mode == "drift" {
		drift = math.Min(t/120, 1.5)
	}
	var v any
	switch p {
	case "TE-101/temperature":
		v = supply + drift
	case "TE-102/temperature":
		v = supply - dt
	case "FT-101/volumeFlow", "FT-102/volumeFlow":
		v = q
	case "FT-101/flow":
		v = q * 3.6
	case "PT-101/pressure":
		v = 2.4 + .11*load
	case "PT-102/pressure":
		v = 2.4 + .11*load - 3.1*q*q
	case "F-101/command", "F-101/speedSetpoint":
		v = fan
	case "F-101/speed", "F-101/speedRpm":
		v = fan * 14.5
	case "F-101/activePower":
		v = .25 * math.Pow(fan/100, 3)
	case "P-101/localSpeedStep":
		v = "II"
	case "P-101/stage":
		v = 2.
	case "P-101/speed", "P-101/speedRpm":
		v = 1860 + load*75
	case "P-101/running", "F-101/running", "E-101/enabled":
		v = true
	case "E-101/temperatureSetpoint":
		v = 52.
	case "E-101/activePower", "E-101/power":
		v = thermal + .08
	case "HTS-001/electrical-power":
		v = thermal + .14 + .25*math.Pow(fan/100, 3)
	case "HTS-001/thermalPower", "R-101/heatRemoval", "R-101/heat-output":
		v = thermal
	case "HTS-001/temperatureDifference":
		v = dt + drift
	case "HTS-001/energy", "HTS-001/energyTotal":
		v = 114.3 + (3.2*t+.08*(1-math.Cos(t*.094))/.094)/3600
	case "R-101/inletAirTemperature":
		v = 21 + .3*math.Sin(t*.05)
	case "heatnode/excess_energy":
		v = .21 + t*.000006
	case "heatnode/deficit_energy":
		v = .14 + t*.000004
	default:
		if s.Kind == "series" {
			start, _ := time.Parse(time.RFC3339Nano, ts)
			var points [6]struct {
				ValidTime string  `json:"validTime"`
				Value     float64 `json:"value"`
			}
			for j := 0; j < 6; j++ {
				weather := -6 + 2*math.Sin(t*.01+float64(j)*.4)
				demand := 2.9 - weather*.05
				var val float64
				switch s.Key {
				case "weather":
					val = weather
				case "demand":
					val = demand
				case "supplied":
					val = thermal
				case "residual":
					val = thermal - demand
				case "supply_schedule":
					val = 49 - weather*.5
				}
				points[j].ValidTime = stamp(start.Add(time.Duration(j) * time.Hour))
				points[j].Value = math.Round(val*10000) / 10000
			}
			v = points
		} else {
			v = map[string]any{"state": "SIMULATION", "channel": p, "elapsedSeconds": math.Floor(t), "activeAlarms": 0, "thermalKW": math.Round(thermal*1000) / 1000}
		}
	}
	if x, ok := v.(float64); ok {
		v = math.Round(x*1e6) / 1e6
	}
	return v
}

// Cache the immutable envelope, retaining encoding/json for arbitrary values.
// Only the dedicated MQTT writer owns and reuses its scratch buffer.
func (s Signal) heatEncoder(mode string, reuse bool) func(string, float64) []byte {
	const marker = "2000-01-01T00:00:00.000Z"
	raw := string(s.heat(marker, 0, mode))
	pre, rest, ok := strings.Cut(raw, marker)
	middle, _, found := strings.Cut(rest, `,"value":`)
	if !ok || !found || !reuse {
		return func(ts string, t float64) []byte { return s.heat(ts, t, mode) }
	}
	middle += `,"value":`
	scratch := make([]byte, 0, len(raw)+128)
	return func(ts string, t float64) []byte {
		v := s.heatValue(ts, t, mode)
		out := append(scratch[:0], pre...)
		out = append(out, ts...)
		out = append(out, middle...)
		switch n := v.(type) {
		case float64:
			if math.Abs(n) >= 1e21 || (n != 0 && math.Abs(n) < 1e-6) {
				return s.heat(ts, t, mode)
			}
			out = strconv.AppendFloat(out, n, 'f', -1, 64)
		case bool:
			out = strconv.AppendBool(out, n)
		default:
			b, _ := json.Marshal(v)
			out = append(out, b...)
		}
		out = append(out, `},{"@id":"timestamp","@type":"value","value":"`...)
		out = append(out, ts...)
		scratch = append(out, '"', '}', ']')
		return scratch
	}
}

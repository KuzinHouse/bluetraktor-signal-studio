package main

import (
	_ "embed"
	"encoding/json"
	"hash/fnv"
	"math"
	"strconv"
	"strings"
	"time"
)

//go:embed catalog.json
var raw []byte

type Signal struct {
	Key, Unit, Kind, Path, Label, IRI string
	Base                              float64
}
type Model struct {
	ID, Title      string
	Linked, Schema bool
	Signals        []Signal
}

var models []Model

func init() {
	if err := json.Unmarshal(raw, &models); err != nil {
		panic(err)
	}
}

type Node struct {
	ID    string `json:"@id"`
	Type  string `json:"@type"`
	Value any    `json:"value"`
}

func (s Signal) phase() float64 {
	h := fnv.New32a()
	h.Write([]byte(s.Path))
	return float64(h.Sum32()%6283) / 1000
}
func (s Signal) sample(t float64, mode string) any { return s.samplePhase(t, mode, s.phase()) }
func (s Signal) samplePhase(t float64, mode string, phase float64) any {
	k := s.Key
	if s.Kind == "boolean" {
		return true
	}
	if s.Kind == "string" {
		switch k {
		case "runState":
			return "RUNNING"
		case "hvState":
			return "ON"
		case "availableMembers":
			return "2"
		default:
			return "GOOD"
		}
	}
	return s.numericPhase(t, mode, phase)
}
func (s Signal) numericPhase(t float64, mode string, phase float64) float64 {
	return s.numericWithCommon(t, mode, phase, commonMotion(t, mode))
}
func commonMotion(t float64, mode string) float64 {
	common := math.Sin(t*.31) + .25*math.Sin(t*.087)
	if mode == "load" {
		common += 3 * (1 - math.Cos(t*.16))
	}
	if mode == "drift" {
		common += math.Min(t/15, 5)
	}

	effect := disturbance(mode, t)
	common += effect * 6
	return common
}
func (s Signal) numericWithCommon(t float64, mode string, phase, common float64) float64 {
	k := s.Key
	if k == "runHours" {
		return math.Round((s.Base+t/3600)*1e5) / 1e5
	}
	if k == "approved" {
		return s.Base
	}
	if s.Unit == "°C" {
		common = math.Sin((t-3)*.18)*.45 + common*.25
	}
	if k == "frequency" || k == "speed" {
		common *= .07
	}
	noise := .0009 * math.Sin(phase+t*71) * math.Cos(phase*3+t*39)
	local := math.Sin(t*.67 + phase)
	if k == "frequency" {
		local *= .08
	}
	if mode == "drift" && k == "vibration" {
		local += math.Min(t*.8, 45)
	}
	v := synthesize(s.Base, common, local, noise)
	if mode == "thermal" && s.Unit == "°C" {
		v += 12 + 3*math.Sin(t*.085)
	}
	if mode == "vibration" && strings.Contains(strings.ToLower(k), "vibration") {
		v *= 2.4 + .25*math.Sin(t*4)
	}
	if mode == "eco" && (k == "flow" || k == "speed" || k == "frequency") {
		v *= .78
	}
	if mode == "unstable" {
		v += math.Abs(s.Base) * .013 * math.Sin(t*11+phase)
	}
	if s.Unit == "%" {
		v = math.Max(0, math.Min(v, 100))
	}
	if strings.HasPrefix(k, "YIELD-") {
		v = s.Base
	}
	return math.Round(v*10000) / 10000
}
func (s Signal) packet(stamp string, elapsed float64, mode string) []byte {
	if s.IRI != "" {
		return s.heat(stamp, elapsed, mode)
	}
	n := []Node{{s.Key, "value", s.sample(elapsed, mode)}, {"timestamp", "value", stamp}}
	if s.Unit != "" {
		n = append(n, Node{s.Key + "_unit", "value", s.Unit})
	}
	n = append(n, Node{"quality", "value", 100})
	b, _ := json.Marshal(n)
	return b
}
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// Keep static JSON fields out of the timing loop. Each MQTT buffer remains immutable.
func (s Signal) encoder(mode string) func(string, float64) []byte {
	return s.buildEncoder(mode, false)
}

// Reuse only for TCP lanes, which copy each payload before the next call.
// Paho publishers retain immutable buffers.
func (s Signal) buildEncoder(mode string, reuse bool) func(string, float64) []byte {
	if s.IRI != "" {
		return s.heatEncoder(mode, reuse)
	}
	const marker = "2000-01-01T00:00:00.000Z"
	raw := string(s.packet(marker, 0, mode))
	head, rest, _ := strings.Cut(raw, "\"value\":")
	_, tail, _ := strings.Cut(rest, "}")
	a, b, _ := strings.Cut(tail, marker)
	head += "\"value\":"
	a = "}" + a
	phase := s.phase()
	var scratch []byte
	if reuse {
		scratch = make([]byte, 0, len(raw)+32)
	}
	buffer := func() []byte {
		if reuse {
			return scratch[:0]
		}
		return make([]byte, 0, len(raw)+32)
	}
	if s.Kind == "string" || s.Kind == "boolean" {
		pre, post, _ := strings.Cut(raw, marker)
		// Boolean and string packets are constant within a mode except for UTC.
		// Dedicated encoders own scratch and copy it into the frame before reuse.
		if reuse && len(pre)+len(marker)+len(post) == len(raw) {
			packet := append(scratch[:0], raw...)
			return func(ts string, _ float64) []byte {
				if len(ts) == len(marker) {
					copy(packet[len(pre):], ts)
					return packet
				}
				return []byte(pre + ts + post)
			}
		}
		return func(ts string, _ float64) []byte {
			out := buffer()
			out = append(out, pre...)
			out = append(out, ts...)
			return append(out, post...)
		}
	}
	return func(stamp string, t float64) []byte {
		out := buffer()
		out = append(out, head...)
		n := s.numericPhase(t, mode, phase)
		if math.Abs(n) < 1e21 && (n == 0 || math.Abs(n) >= 1e-6) {
			out = strconv.AppendFloat(out, n, 'f', -1, 64)
		} else {
			x, _ := json.Marshal(n)
			out = append(out, x...)
		}
		out = append(out, a...)
		out = append(out, stamp...)
		return append(out, b...)
	}
}
